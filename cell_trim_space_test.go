package xlsxcfg

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// setCellTest writes val into (colIdx,rowIdx) (both 0-based) of sheet as a string cell.
func setCellTest(t *testing.T, f *excelize.File, sheet string, colIdx, rowIdx int, val string) {
	t.Helper()
	colName, err := excelize.ColumnNumberToName(colIdx + 1)
	require.NoError(t, err)
	require.NoError(t, f.SetCellValue(sheet, fmt.Sprintf("%s%d", colName, rowIdx+1), val))
}

// writeCellTrimRowWorkbook builds a row-mode workbook: row 1 = comment,
// row 2 = header (meta), row 3+ = data rows. Each header/data entry is stored
// verbatim (including any whitespace) as a string cell.
func writeCellTrimRowWorkbook(t *testing.T, sheet string, header []string, dataRows ...[]string) string {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	_, err := f.NewSheet(sheet)
	require.NoError(t, err)
	require.NoError(t, f.DeleteSheet("Sheet1"))

	// Row 1: comment row (default CommentRows=[1]).
	setCellTest(t, f, sheet, 0, 0, "# comment")
	// Row 2: header/meta row.
	for i, h := range header {
		setCellTest(t, f, sheet, i, 1, h)
	}
	// Row 3+: data rows.
	for r, row := range dataRows {
		for i, v := range row {
			setCellTest(t, f, sheet, i, 2+r, v)
		}
	}

	path := filepath.Join(t.TempDir(), sheet+".xlsx")
	require.NoError(t, f.SaveAs(path))
	return path
}

// TestCellTrimSpaceDefaultOffNumericError verifies that with the option unset
// (default false), a whitespace-padded numeric cell is passed through verbatim
// and fails strconv.ParseInt exactly as before this capability.
func TestCellTrimSpaceDefaultOffNumericError(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	// CellTrimSpace defaults to false.
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "Count", "Name"},
		[]string{"1", " 100 ", "Alice"})

	_, err = LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.Error(t, err, "padded numeric cell should fail parse when trim is off")
	assert.Contains(t, err.Error(), "Count")
}

// TestCellTrimSpaceOnNumericParsed verifies that with the option enabled, a
// padded numeric cell is trimmed to "100" and parses without error.
func TestCellTrimSpaceOnNumericParsed(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	cfg.Sheet.CellTrimSpace = true
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "Count", "Name"},
		[]string{"1", " 100 ", " Alice "})

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err)

	rows := data["Flat"]
	require.Len(t, rows, 1)
	row := rows[0].(*OrderedMap)
	id, _ := row.Get("ID")
	assert.Equal(t, int64(1), id)
	count, _ := row.Get("Count")
	assert.Equal(t, int64(100), count, "padded numeric cell should parse after trim")
	name, _ := row.Get("Name")
	assert.Equal(t, "Alice", name, "padded string cell should be trimmed")
}

// TestCellTrimSpaceOnHeaderLeadingSpace verifies that a header cell with a
// leading space maps to the proto field once trimming is enabled, and that the
// mapping fails when trimming is off.
func TestCellTrimSpaceOnHeaderLeadingSpace(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	cfg.Sheet.CellTrimSpace = true
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", " Name", "Count"},
		[]string{"1", "Alice", "7"})

	// Trim on: " Name" header maps to proto field Name.
	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err)
	row := data["Flat"][0].(*OrderedMap)
	name, ok := row.Get("Name")
	require.True(t, ok, "Name should be mapped when header is trimmed")
	assert.Equal(t, "Alice", name)

	// Contrast: trim off — the leading-space header does not match proto field
	// "Name", so the parser treats the column as numeric and ParseInt("Alice")
	// errors. This proves the header did not silently map to "Name".
	cfgOff := makeTestConfig("flat_fields.proto")
	_, err = LoadXlsxFiles(context.Background(), NewConfig(cfgOff, tp), path)
	require.Error(t, err, "leading-space header should fail to map when trim is off")
	assert.Contains(t, err.Error(), " Name")
}

// TestCellTrimSpaceValueConvertComposition verifies that trimming composes with
// value_convert: a padded cell whose trimmed form matches a map key is a hit
// when both options are on, and misses (falling through to a parse error) when
// only value_convert is on.
func TestCellTrimSpaceValueConvertComposition(t *testing.T) {
	path := writeCellTrimRowWorkbook(t, "ValueConvert",
		[]string{"ID", "Flag"},
		[]string{"1", " true "})

	// Trim ON + value_convert ON: " true " trims to "true" which is a ToBool hit.
	cfgOn := makeTestConfig("value_convert.proto")
	cfgOn.Sheet.CellTrimSpace = true
	cfgOn.ValueConvert.Enabled = true
	cfgOn.ValueConvert.ToBool = map[string]bool{"true": true}
	tpOn, err := LoadProtoFiles(context.Background(), cfgOn.Proto.ImportPath, cfgOn.Proto.Files...)
	require.NoError(t, err)
	dataOn, err := LoadXlsxFiles(context.Background(), NewConfig(cfgOn, tpOn), path)
	require.NoError(t, err)
	flagOn, _ := dataOn["ValueConvert"][0].(*OrderedMap).Get("Flag")
	assert.Equal(t, true, flagOn, "padded cell should hit ToBool after trim")

	// Trim OFF + value_convert ON: " true " misses ToBool and errors on ParseInt.
	cfgOff := makeTestConfig("value_convert.proto")
	cfgOff.ValueConvert.Enabled = true
	cfgOff.ValueConvert.ToBool = map[string]bool{"true": true}
	tpOff, err := LoadProtoFiles(context.Background(), cfgOff.Proto.ImportPath, cfgOff.Proto.Files...)
	require.NoError(t, err)
	_, err = LoadXlsxFiles(context.Background(), NewConfig(cfgOff, tpOff), path)
	require.Error(t, err, "padded cell should miss ToBool and fail parse when trim is off")
	assert.Contains(t, err.Error(), "Flag")
}

// TestCellTrimSpaceTransposeMode verifies that a tab-padded string cell in a
// transposed (column-per-record) sheet is trimmed when the option is enabled.
func TestCellTrimSpaceTransposeMode(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "^Trim"
	_, err := f.NewSheet(sheet)
	require.NoError(t, err)
	require.NoError(t, f.DeleteSheet("Sheet1"))

	// Each inner slice is a COLUMN. Layout: col1=ignored, col2=comment,
	// col3=meta (field names down the rows), col4+=data records.
	cols := [][]any{
		{"row setting", "", "", ""},
		{"comment", "skip", "", ""},
		{"ID", "Name", "Count", ""},
		{"1", "\tAlice\t", "100", ""},
	}
	for colIdx, col := range cols {
		colName, err := excelize.ColumnNumberToName(colIdx + 1)
		require.NoError(t, err)
		for rowIdx, val := range col {
			require.NoError(t, f.SetCellValue(sheet, fmt.Sprintf("%s%d", colName, rowIdx+1), val))
		}
	}
	path := filepath.Join(t.TempDir(), "trim_transpose.xlsx")
	require.NoError(t, f.SaveAs(path))

	cfg := DefaultConfig()
	cfg.Sheet.Transpose.Mark = "^"
	cfg.Sheet.Transpose.CommentCols = []int{2}
	cfg.Sheet.Transpose.MetaCol = 3
	cfg.Sheet.Transpose.DataColStart = 4
	cfg.Sheet.CellTrimSpace = true
	require.NoError(t, cfg.Validate())

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, nil), path)
	require.NoError(t, err)
	rows := data["^Trim"]
	require.Len(t, rows, 1)
	name, _ := rows[0].(*OrderedMap).Get("Name")
	assert.Equal(t, "Alice", name, "tab-padded cell should be trimmed in transpose mode")
}
