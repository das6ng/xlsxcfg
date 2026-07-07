package value_convert

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/das6ng/xlsxcfg"
	"github.com/das6ng/xlsxcfg/app"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// generateXlsx builds a small xlsx with one comment row, one meta header row,
// and three data rows that all succeed under the default to_bool / to_number
// maps:
//
//	row 1: Flag="TRUE"   → to_bool hit → true
//	row 2: Flag="False"  → to_bool hit → false
//	row 3: Score="true"  → to_number hit → 1   (boolean spell feeds numeric)
//
// Headers in row 2: ID, Flag, Score.
func generateXlsx(t *testing.T) string {
	t.Helper()
	f := excelize.NewFile()
	sheet := "ValueConvert"
	require.NoError(t, f.SetSheetName("Sheet1", sheet))

	headers := []string{"ID", "Flag", "Score"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		require.NoError(t, f.SetCellValue(sheet, cell, h))
	}

	dataRows := [][]string{
		{"1", "TRUE", "10"},
		{"2", "False", "20"},
		{"3", "TRUE", "true"}, // Score="true" → to_number hit → 1
	}
	for i, vals := range dataRows {
		row := i + 3
		for j, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(j+1, row)
			require.NoError(t, f.SetCellValue(sheet, cell, v))
		}
	}

	path := filepath.Join(t.TempDir(), "value_convert.xlsx")
	require.NoError(t, f.SaveAs(path))
	require.NoError(t, f.Close())
	return path
}

// singleRowXlsx builds a minimal xlsx with the given (ID, singleCell) row under
// the "ValueConvert" sheet with a single named header. columnName is the header
// text in row 2; the row's value is placed in that column.
func singleRowXlsx(t *testing.T, columnName, idVal, cellVal string) string {
	t.Helper()
	f := excelize.NewFile()
	sheet := "ValueConvert"
	require.NoError(t, f.SetSheetName("Sheet1", sheet))
	for i, h := range []string{"ID", columnName} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		require.NoError(t, f.SetCellValue(sheet, cell, h))
	}
	cell, _ := excelize.CoordinatesToCellName(1, 3)
	require.NoError(t, f.SetCellValue(sheet, cell, idVal))
	cell, _ = excelize.CoordinatesToCellName(2, 3)
	require.NoError(t, f.SetCellValue(sheet, cell, cellVal))
	path := filepath.Join(t.TempDir(), "vc_single.xlsx")
	require.NoError(t, f.SaveAs(path))
	require.NoError(t, f.Close())
	return path
}

// runPipeline runs the full xlsxcfg pipeline (parse + write all enabled output
// formats) in a hermetic temp directory. The returned jsonPath / bytesPath point
// at the raw JSON and proto-bytes outputs of the named sheet. This exercises the
// cross-format coverage path required by the spec — the same mapped value flows
// through every writer because it lives in the shared OrderedMap.
func runPipeline(t *testing.T, xlsxPath string, vc xlsxcfg.ValueConvert) (jsonPath, bytesPath string) {
	t.Helper()
	ctx := context.Background()
	cwd, err := os.Getwd()
	require.NoError(t, err)
	protoAbsDir := filepath.Join(cwd, "..") // tests/ root holds value_convert.proto

	cfg, err := xlsxcfg.ConfigFromFile(filepath.Join(cwd, "xlsxcfg.yaml"))
	require.NoError(t, err)
	cfg.Proto.ImportPath = []string{protoAbsDir}
	cfg.ValueConvert = vc
	require.NoError(t, cfg.Validate())

	outDir := t.TempDir()
	require.NoError(t, os.Chdir(outDir))
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	require.NoError(t, app.Run(ctx, cfg, []string{xlsxPath}))
	return filepath.Join(outDir, "ValueConvert.json"), filepath.Join(outDir, "ValueConvert.bytes")
}

// loadRowOnly parses the xlsx through the lower-level LoadXlsxFiles entry
// point and returns the parsed row data as *OrderedMap. Used by tests that only
// need to assert on the in-memory row values without exercising the writer
// pipeline (case-sensitivity, string-bypass, negative-parse, constant-flow).
func loadRowOnly(t *testing.T, xlsxPath string, vc xlsxcfg.ValueConvert) []any {
	t.Helper()
	ctx := context.Background()
	cwd, err := os.Getwd()
	require.NoError(t, err)
	protoAbsDir := filepath.Join(cwd, "..") // tests/ root holds value_convert.proto

	cfg, err := xlsxcfg.ConfigFromFile(filepath.Join(cwd, "xlsxcfg.yaml"))
	require.NoError(t, err)
	cfg.Proto.ImportPath = []string{protoAbsDir}
	cfg.ValueConvert = vc
	require.NoError(t, cfg.Validate())

	tp, err := xlsxcfg.LoadProtoFiles(ctx, cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	data, err := xlsxcfg.LoadXlsxFiles(ctx, xlsxcfg.NewConfig(cfg, tp), xlsxPath)
	require.NoError(t, err)
	return data["ValueConvert"]
}

// defaultVC returns the value_convert config used by the standard scenario tests:
// to_bool covers "TRUE"→true and "False"→false, to_number covers "true"→1.
// Keys match the exact casing used in generateXlsx.
func defaultVC() xlsxcfg.ValueConvert {
	return xlsxcfg.ValueConvert{
		Enabled: true,
		ToBool: map[string]bool{
			"TRUE":  true,
			"False": false,
		},
		ToNumber: map[string]int64{
			"true": 1,
		},
	}
}

// mustGet extracts the value for key from an OrderedMap and fails the test if
// the key is missing. Trivial helper to keep the assertion lines readable.
func mustGet(t *testing.T, m *xlsxcfg.OrderedMap, key string) any {
	t.Helper()
	v, ok := m.Get(key)
	require.True(t, ok, "missing key %q in row", key)
	return v
}

// TestValueConvertToBoolAndToNumberHits verifies the happy-path mapping for both
// scalar numeric and boolean proto fields. Cross-format coverage: raw JSON
// reflects the mapped values, proto bytes output is non-empty (writer-side
// pipeline ran).
func TestValueConvertToBoolAndToNumberHits(t *testing.T) {
	xlsxPath := generateXlsx(t)
	rows := loadRowOnly(t, xlsxPath, defaultVC())
	require.Len(t, rows, 3, "expected 3 data rows")

	// Row 1: Flag="TRUE" → to_bool hit → true; Score=10 (legacy int parse)
	r0 := rows[0].(*xlsxcfg.OrderedMap)
	assert.Equal(t, true, mustGet(t, r0, "Flag"), "TRUE should map to bool true")
	assert.Equal(t, int64(10), mustGet(t, r0, "Score"))

	// Row 2: Flag="False" → to_bool hit → false; Score=20
	r1 := rows[1].(*xlsxcfg.OrderedMap)
	assert.Equal(t, false, mustGet(t, r1, "Flag"), "False should map to bool false")
	assert.Equal(t, int64(20), mustGet(t, r1, "Score"))

	// Row 3: Score="true" → to_number hit → 1; Flag="TRUE" still maps to true
	r2 := rows[2].(*xlsxcfg.OrderedMap)
	assert.Equal(t, int64(1), mustGet(t, r2, "Score"), `"true" should map to int64(1) via to_number`)
	assert.Equal(t, true, mustGet(t, r2, "Flag"))

	// Cross-format coverage: run the full pipeline and confirm the mapped values
	// appear in raw JSON and that proto bytes is non-empty.
	jsonPath, bytesPath := runPipeline(t, xlsxPath, defaultVC())
	jsonBytes, err := os.ReadFile(jsonPath)
	require.NoError(t, err)
	body := string(jsonBytes)
	assert.Contains(t, body, `"Flag": true`, "raw JSON should show bool true from to_bool hit")
	assert.Contains(t, body, `"Flag": false`, "raw JSON should show bool false from to_bool hit")
	assert.Contains(t, body, `"Score": 1`, "raw JSON should show numeric 1 from to_number hit")

	binBytes, err := os.ReadFile(bytesPath)
	require.NoError(t, err)
	assert.True(t, len(binBytes) > 0, "proto bytes output should be non-empty")
}

// TestValueConvertCaseSensitive verifies that "True" (mixed case) does not
// match to_bool entries keyed under "TRUE"/"False" — lookup is exact.
func TestValueConvertCaseSensitive(t *testing.T) {
	xlsxPath := singleRowXlsx(t, "Flag", "1", "True")
	// loadRowOnly uses LoadXlsxFiles which returns the parse error directly.
	_, err := loadRow(t, xlsxPath, defaultVC())
	require.Error(t, err, "case-sensitive miss on to_bool should propagate as a parse error")
	assert.Contains(t, err.Error(), "parse col[Flag] as number failed",
		"expected the legacy ParseInt error for unmapped 'True' on a bool field")
}

// TestValueConvertStringFieldUntouched verifies that a string field containing
// "TRUE" stays the literal string — the maps never fire for string kinds.
func TestValueConvertStringFieldUntouched(t *testing.T) {
	xlsxPath := singleRowXlsx(t, "Label", "1", "TRUE")
	rows := loadRowOnly(t, xlsxPath, defaultVC())
	require.Len(t, rows, 1)
	r := rows[0].(*xlsxcfg.OrderedMap)
	assert.Equal(t, "TRUE", mustGet(t, r, "Label"),
		`Label="TRUE" must stay the literal string "TRUE" — maps do not fire for string fields`)
}

// TestValueConvertNonMappedLiteralErrors verifies that "abc" on a numeric field
// still surfaces the legacy "parse col[...] as number failed" error, unchanged
// by the new feature.
func TestValueConvertNonMappedLiteralErrors(t *testing.T) {
	xlsxPath := singleRowXlsx(t, "Score", "1", "abc")
	_, err := loadRow(t, xlsxPath, defaultVC())
	require.Error(t, err, "non-mapped non-numeric literal on Score should error")
	assert.Contains(t, err.Error(), "parse col[Score] as number failed",
		"expected the same ParseInt error as the pre-feature behavior")
}

// TestValueConvertConstantResolutionFeedsMap verifies that a [KEY] cell whose
// constant value resolves to "true" flows through to_number and yields int64(1).
// app.Run loads constants and attaches them to the Config before parsing, so
// the full pipeline exercises the constant→map→typed-value flow end-to-end.
func TestValueConvertConstantResolutionFeedsMap(t *testing.T) {
	// Build a constant xlsx with one entry: KEY → "true"
	cFile := excelize.NewFile()
	cSheet := "constants"
	require.NoError(t, cFile.SetSheetName("Sheet1", cSheet))
	cell, _ := excelize.CoordinatesToCellName(1, 1)
	require.NoError(t, cFile.SetCellValue(cSheet, cell, "KEY"))
	cell, _ = excelize.CoordinatesToCellName(2, 1)
	require.NoError(t, cFile.SetCellValue(cSheet, cell, "true"))
	constPath := filepath.Join(t.TempDir(), "vc_constants.xlsx")
	require.NoError(t, cFile.SaveAs(constPath))
	require.NoError(t, cFile.Close())

	xlsxPath := singleRowXlsx(t, "Score", "1", "[KEY]")

	ctx := context.Background()
	cwd, err := os.Getwd()
	require.NoError(t, err)
	protoAbsDir := filepath.Join(cwd, "..") // tests/ root holds value_convert.proto
	cfg, err := xlsxcfg.ConfigFromFile(filepath.Join(cwd, "xlsxcfg.yaml"))
	require.NoError(t, err)
	cfg.Proto.ImportPath = []string{protoAbsDir}
	cfg.Constant.Enabled = true
	cfg.Constant.SkipRows = 0
	cfg.Constant.RefQuote.L = "["
	cfg.Constant.RefQuote.R = "]"
	cfg.Constant.Files = []string{constPath}
	cfg.ValueConvert.Enabled = true
	cfg.ValueConvert.ToNumber = map[string]int64{"true": 1}
	require.NoError(t, cfg.Validate())

	outDir := t.TempDir()
	require.NoError(t, os.Chdir(outDir))
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	require.NoError(t, app.Run(ctx, cfg, []string{xlsxPath}))

	jsonBytes, err := os.ReadFile(filepath.Join(outDir, "ValueConvert.json"))
	require.NoError(t, err)
	assert.Contains(t, string(jsonBytes), `"Score": 1`,
		`[KEY] should resolve to "true" via constants, then to_number maps "true" → 1`)
}

// loadRow is a thin wrapper that returns the parse error directly so tests
// asserting on error messages can use a single-line signature.
func loadRow(t *testing.T, xlsxPath string, vc xlsxcfg.ValueConvert) ([]any, error) {
	t.Helper()
	ctx := context.Background()
	cwd, err := os.Getwd()
	require.NoError(t, err)
	protoAbsDir := filepath.Join(cwd, "..")

	cfg, err := xlsxcfg.ConfigFromFile(filepath.Join(cwd, "xlsxcfg.yaml"))
	require.NoError(t, err)
	cfg.Proto.ImportPath = []string{protoAbsDir}
	cfg.ValueConvert = vc
	require.NoError(t, cfg.Validate())

	tp, err := xlsxcfg.LoadProtoFiles(ctx, cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	data, err := xlsxcfg.LoadXlsxFiles(ctx, xlsxcfg.NewConfig(cfg, tp), xlsxPath)
	if err != nil {
		return nil, err
	}
	return data["ValueConvert"], nil
}
