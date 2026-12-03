package xlsxcfg

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

// TestIterXlsxFilesStreaming verifies the streaming iterator API (IterXlsxFiles)
// produces correct results when consuming sheets one row at a time.
func TestIterXlsxFilesStreaming(t *testing.T) {
	cfg := &ConfigFile{
		Proto: struct {
			Enabled    bool     `yaml:"enabled"`
			Files      []string `yaml:"files"`
			ImportPath []string `yaml:"import_path"`
		}{
			Enabled:    true,
			Files:      []string{"multi.proto"},
			ImportPath: []string{"tests"},
		},
		Sheet: struct {
			CommentRows                  []int                `yaml:"comment_rows"`
			MetaRow                      int                  `yaml:"meta_row"`
			DataRowStart                 int                  `yaml:"data_row_start"`
			TypeSuffix                   string               `yaml:"type_suffix"`
			ListFieldName                string               `yaml:"list_field_name"`
			ListFieldNameCaseInsensitive bool                 `yaml:"list_field_name_case_insensitive"`
			CellTrimSpace                bool                 `yaml:"cell_trim_space"`
			RepeatedScalarSeparator      string               `yaml:"repeated_scalar_separator"`
			RowTypeSuffix                string               `yaml:"row_type_suffix"`
			Transpose                    TransposeSheetConfig `yaml:"transpose"`
			TransposeMark                string               `yaml:"transpose_mark"`
			IgnoreMark                   string               `yaml:"ignore_mark"`
		}{
			CommentRows:   []int{1},
			MetaRow:       2,
			DataRowStart:  3,
			TypeSuffix:    "Sheet",
			ListFieldName: "List",
			RowTypeSuffix: "SheetRow",
		},
		Output: struct {
			Dir        string           `yaml:"dir"`
			FieldOrder string           `yaml:"field_order"`
			RawJSON    JSONOutputFormat `yaml:"raw_json"`
			RawMsgpack OutputFormat     `yaml:"raw_msgpack"`
			JSON       JSONOutputFormat `yaml:"json"`
			Msgpack    OutputFormat     `yaml:"msgpack"`
			PbBytes    OutputFormat     `yaml:"pb_bytes"`
		}{
			Dir: ".",
			JSON: JSONOutputFormat{
				OutputFormat: OutputFormat{Enabled: true, Dir: "."},
			},
		},
	}
	require.NoError(t, cfg.Validate())

	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	param := NewConfig(cfg, tp)

	sheetCount := 0
	rowCounts := map[string]int{}

	for sr, err := range IterXlsxFiles(context.Background(), param, "tests/multi_sheet/multi.xlsx") {
		require.NoError(t, err)
		sheetCount++

		for row, err := range sr.Rows {
			require.NoError(t, err)
			rowCounts[sr.Name]++
			assert.NotNil(t, row)
			assert.NotEmpty(t, row)
		}
	}

	assert.Equal(t, 2, sheetCount, "expected 2 sheets")
	assert.Equal(t, 3, rowCounts["Hero"], "expected 3 Hero rows")
	assert.Equal(t, 3, rowCounts["Item"], "expected 3 Item rows")
}

// TestIterXlsxFilesRowValues verifies actual row data values from the streaming API.
func TestIterXlsxFilesRowValues(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	param := NewConfig(cfg, tp)

	sheetCount := 0
	var rows []*OrderedMap

	for sr, err := range IterXlsxFiles(context.Background(), param, "tests/flat_fields/flat_fields.xlsx") {
		require.NoError(t, err)
		sheetCount++

		for row, err := range sr.Rows {
			require.NoError(t, err)
			rows = append(rows, row)
		}
	}

	assert.Equal(t, 1, sheetCount)
	require.Equal(t, 7, len(rows), "expected 7 data rows")

	id0, _ := rows[0].Get("ID")
	assert.Equal(t, int64(1), id0)
	count0, _ := rows[0].Get("Count")
	assert.Equal(t, int64(100), count0)
	name0, _ := rows[0].Get("Name")
	assert.Equal(t, "Alice", name0)
	count1, _ := rows[1].Get("Count")
	assert.Equal(t, int64(-50), count1)
	// Row 4: empty numeric cells become int64(0)
	count3, hasCount := rows[3].Get("Count")
	assert.True(t, hasCount, "empty numeric field should be set to 0")
	assert.Equal(t, int64(0), count3)
	name3, _ := rows[3].Get("Name")
	assert.Equal(t, "Diana", name3)
}

// TestIterXlsxFilesDuplicateSheet verifies duplicate detection with the streaming API.
func TestIterXlsxFilesDuplicateSheet(t *testing.T) {
	cfg := makeTestConfig("example.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	param := NewConfig(cfg, tp)

	found := false
	for _, err := range IterXlsxFiles(context.Background(), param, "tests/duplicate_sheet/dup1.xlsx", "tests/duplicate_sheet/dup2.xlsx") {
		if err != nil {
			assert.Contains(t, err.Error(), "duplicated sheet")
			found = true
			break
		}
	}
	assert.True(t, found, "expected duplicated sheet error")
}

// TestIterXlsxFilesRepeatedFields verifies repeated fields through the streaming API.
func TestIterXlsxFilesRepeatedFields(t *testing.T) {
	cfg := makeTestConfig("repeated.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	param := NewConfig(cfg, tp)

	for sr, err := range IterXlsxFiles(context.Background(), param, "tests/repeated_fields/repeated.xlsx") {
		require.NoError(t, err)
		assert.Equal(t, "Repeated", sr.Name)

		var rows []*OrderedMap
		for row, err := range sr.Rows {
			require.NoError(t, err)
			rows = append(rows, row)
		}
		require.Equal(t, 4, len(rows))

		tags, _ := rows[0].Get("Tags")
		tagSlice := tags.([]any)
		assert.Equal(t, 3, len(tagSlice))
		assert.Equal(t, "go", tagSlice[0])
		assert.Equal(t, "rust", tagSlice[1])
		assert.Equal(t, "python", tagSlice[2])
	}
}

// TestIterXlsxFilesNestedStructs verifies nested structs through the streaming API.
func TestIterXlsxFilesNestedStructs(t *testing.T) {
	cfg := makeTestConfig("nested.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	param := NewConfig(cfg, tp)

	for sr, err := range IterXlsxFiles(context.Background(), param, "tests/nested_structs/nested.xlsx") {
		require.NoError(t, err)
		assert.Equal(t, "Nested", sr.Name)

		var rows []*OrderedMap
		for row, err := range sr.Rows {
			require.NoError(t, err)
			rows = append(rows, row)
		}
		require.Equal(t, 4, len(rows))

		homeVal, _ := rows[0].Get("Home")
		home := homeVal.(*OrderedMap)
		street, _ := home.Get("Street")
		assert.Equal(t, "123 Main St", street)
		city, _ := home.Get("City")
		assert.Equal(t, "NYC", city)
	}
}

// TestIterXlsxFilesEdgeCases verifies empty-row skipping through the streaming API.
func TestIterXlsxFilesEdgeCases(t *testing.T) {
	cfg := makeTestConfig("edge.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	param := NewConfig(cfg, tp)

	for sr, err := range IterXlsxFiles(context.Background(), param, "tests/edge_cases/edge.xlsx") {
		require.NoError(t, err)
		assert.Equal(t, "Edge", sr.Name)

		var rows []*OrderedMap
		for row, err := range sr.Rows {
			require.NoError(t, err)
			rows = append(rows, row)
		}
		assert.Equal(t, 4, len(rows))
		id0, _ := rows[0].Get("ID")
		assert.Equal(t, int64(1), id0)
		id1, _ := rows[1].Get("ID")
		assert.Equal(t, int64(3), id1)
		id2, _ := rows[2].Get("ID")
		assert.Equal(t, int64(5), id2)
		id3, _ := rows[3].Get("ID")
		assert.Equal(t, int64(6), id3)
	}
}

// makeTestConfig creates a ConfigFile with standard sheet settings for testing.
func makeTestConfig(protoFile string) *ConfigFile {
	return &ConfigFile{
		Proto: struct {
			Enabled    bool     `yaml:"enabled"`
			Files      []string `yaml:"files"`
			ImportPath []string `yaml:"import_path"`
		}{
			Enabled:    true,
			Files:      []string{protoFile},
			ImportPath: []string{"tests"},
		},
		Sheet: struct {
			CommentRows                  []int                `yaml:"comment_rows"`
			MetaRow                      int                  `yaml:"meta_row"`
			DataRowStart                 int                  `yaml:"data_row_start"`
			TypeSuffix                   string               `yaml:"type_suffix"`
			ListFieldName                string               `yaml:"list_field_name"`
			ListFieldNameCaseInsensitive bool                 `yaml:"list_field_name_case_insensitive"`
			CellTrimSpace                bool                 `yaml:"cell_trim_space"`
			RepeatedScalarSeparator      string               `yaml:"repeated_scalar_separator"`
			RowTypeSuffix                string               `yaml:"row_type_suffix"`
			Transpose                    TransposeSheetConfig `yaml:"transpose"`
			TransposeMark                string               `yaml:"transpose_mark"`
			IgnoreMark                   string               `yaml:"ignore_mark"`
		}{
			CommentRows:   []int{1},
			MetaRow:       2,
			DataRowStart:  3,
			TypeSuffix:    "Sheet",
			ListFieldName: "List",
			RowTypeSuffix: "SheetRow",
		},
		Output: struct {
			Dir        string           `yaml:"dir"`
			FieldOrder string           `yaml:"field_order"`
			RawJSON    JSONOutputFormat `yaml:"raw_json"`
			RawMsgpack OutputFormat     `yaml:"raw_msgpack"`
			JSON       JSONOutputFormat `yaml:"json"`
			Msgpack    OutputFormat     `yaml:"msgpack"`
			PbBytes    OutputFormat     `yaml:"pb_bytes"`
		}{
			Dir: ".",
			JSON: JSONOutputFormat{
				OutputFormat: OutputFormat{Enabled: true, Dir: "."},
			},
		},
	}
}

func TestTransposeConfigMarkerPrecedenceAndLegacyFallback(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.TransposeMark = "~"

	assert.Equal(t, "~", cfg.EffectiveTransposeMark())
	assert.True(t, cfg.IsTransposed("Flat~"))
	assert.Equal(t, "Flat", cfg.StripTransposeMark("Flat~"))
	assert.Equal(t, []int{1}, cfg.EffectiveTransposeCommentCols())
	assert.Equal(t, 2, cfg.EffectiveTransposeMetaCol())
	assert.Equal(t, 3, cfg.EffectiveTransposeDataColStart())

	cfg.Sheet.Transpose.Mark = "^"
	assert.Equal(t, "^", cfg.EffectiveTransposeMark())
	assert.True(t, cfg.IsTransposed("^Flat"))
	assert.False(t, cfg.IsTransposed("Flat~"))
	assert.Equal(t, "Flat", cfg.StripTransposeMark("^Flat"))
}

func TestTransposeConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*ConfigFile)
		wantErr string
	}{
		{
			name: "data start before meta",
			mutate: func(cfg *ConfigFile) {
				cfg.Sheet.Transpose.Mark = "~"
				cfg.Sheet.Transpose.MetaCol = 4
				cfg.Sheet.Transpose.DataColStart = 4
			},
			wantErr: "sheet.transpose.data_col_start",
		},
		{
			name: "metadata overlaps comments",
			mutate: func(cfg *ConfigFile) {
				cfg.Sheet.Transpose.Mark = "~"
				cfg.Sheet.Transpose.CommentCols = []int{2}
				cfg.Sheet.Transpose.MetaCol = 2
				cfg.Sheet.Transpose.DataColStart = 3
			},
			wantErr: "sheet.transpose.meta_col",
		},
		{
			name: "negative data count",
			mutate: func(cfg *ConfigFile) {
				cfg.Sheet.Transpose.Mark = "~"
				cfg.Sheet.Transpose.DataColCount = -1
			},
			wantErr: "sheet.transpose.data_col_count",
		},
		{
			name: "non-positive skip row",
			mutate: func(cfg *ConfigFile) {
				cfg.Sheet.Transpose.Mark = "~"
				cfg.Sheet.Transpose.SkipRows = []int{0}
			},
			wantErr: "sheet.transpose.skip_rows",
		},
		{
			name: "negative skip row",
			mutate: func(cfg *ConfigFile) {
				cfg.Sheet.Transpose.Mark = "~"
				cfg.Sheet.Transpose.SkipRows = []int{-1}
			},
			wantErr: "sheet.transpose.skip_rows",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tt.mutate(cfg)
			err := cfg.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestIterXlsxFilesTransposedUsesIndependentLayoutAndDataColCount(t *testing.T) {
	xlsxPath := writeTransposedTestWorkbook(t)
	cfg := DefaultConfig()
	cfg.Sheet.Transpose.Mark = "^"
	cfg.Sheet.Transpose.CommentCols = []int{2}
	cfg.Sheet.Transpose.MetaCol = 3
	cfg.Sheet.Transpose.DataColStart = 4
	cfg.Sheet.Transpose.DataColCount = 2
	require.NoError(t, cfg.Validate())

	rowsBySheet, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, nil), xlsxPath)
	require.NoError(t, err)
	rows := rowsBySheet["^Flat"]
	require.Len(t, rows, 2)

	row0 := rows[0].(*OrderedMap)
	id0, _ := row0.Get("ID")
	name0, _ := row0.Get("Name")
	count0, _ := row0.Get("Count")
	assert.Equal(t, "1", id0)
	assert.Equal(t, "Alice", name0)
	assert.Equal(t, "100", count0)

	row1 := rows[1].(*OrderedMap)
	id1, _ := row1.Get("ID")
	name1, _ := row1.Get("Name")
	count1, _ := row1.Get("Count")
	assert.Equal(t, "2", id1)
	assert.Equal(t, "Bob", name1)
	assert.Equal(t, "200", count1)
}

func TestIterXlsxFilesTransposedUnboundedDataColumns(t *testing.T) {
	xlsxPath := writeTransposedTestWorkbook(t)
	cfg := DefaultConfig()
	cfg.Sheet.Transpose.Mark = "^"
	cfg.Sheet.Transpose.CommentCols = []int{2}
	cfg.Sheet.Transpose.MetaCol = 3
	cfg.Sheet.Transpose.DataColStart = 4
	require.NoError(t, cfg.Validate())

	rowsBySheet, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, nil), xlsxPath)
	require.NoError(t, err)
	rows := rowsBySheet["^Flat"]
	require.Len(t, rows, 3)

	row2 := rows[2].(*OrderedMap)
	id2, _ := row2.Get("ID")
	name2, _ := row2.Get("Name")
	count2, _ := row2.Get("Count")
	assert.Equal(t, "3", id2)
	assert.Equal(t, "Carol", name2)
	assert.Equal(t, "300", count2)
}

func TestIterXlsxFilesTransposedSkipRows(t *testing.T) {
	xlsxPath := writeTransposedSkipRowsTestWorkbook(t)
	cfg := DefaultConfig()
	cfg.Sheet.Transpose.Mark = "^"
	cfg.Sheet.Transpose.CommentCols = []int{1}
	cfg.Sheet.Transpose.MetaCol = 2
	cfg.Sheet.Transpose.DataColStart = 3
	cfg.Sheet.Transpose.SkipRows = []int{1, 2, 2}
	require.NoError(t, cfg.Validate())
	assert.Equal(t, map[int]bool{1: true, 2: true}, cfg.EffectiveTransposeSkipRows())

	rowsBySheet, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, nil), xlsxPath)
	require.NoError(t, err)
	rows := rowsBySheet["^Flat"]
	require.Len(t, rows, 2)

	row0 := rows[0].(*OrderedMap)
	id0, _ := row0.Get("ID")
	name0, _ := row0.Get("Name")
	count0, _ := row0.Get("Count")
	assert.Equal(t, "1", id0)
	assert.Equal(t, "Alice", name0)
	assert.Equal(t, "100", count0)

	row1 := rows[1].(*OrderedMap)
	id1, _ := row1.Get("ID")
	name1, _ := row1.Get("Name")
	count1, _ := row1.Get("Count")
	assert.Equal(t, "2", id1)
	assert.Equal(t, "Bob", name1)
	assert.Equal(t, "200", count1)
}

func TestIterXlsxFilesNormalSheetsIgnoreTransposeSkipRows(t *testing.T) {
	xlsxPath := writeNormalSkipRowsTestWorkbook(t)
	cfg := DefaultConfig()
	cfg.Sheet.Transpose.SkipRows = []int{1, 2}
	require.NoError(t, cfg.Validate())

	rowsBySheet, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, nil), xlsxPath)
	require.NoError(t, err)
	rows := rowsBySheet["Flat"]
	require.Len(t, rows, 2)

	row0 := rows[0].(*OrderedMap)
	id0, _ := row0.Get("ID")
	name0, _ := row0.Get("Name")
	count0, _ := row0.Get("Count")
	assert.Equal(t, "1", id0)
	assert.Equal(t, "Alice", name0)
	assert.Equal(t, "100", count0)

	row1 := rows[1].(*OrderedMap)
	id1, _ := row1.Get("ID")
	name1, _ := row1.Get("Name")
	count1, _ := row1.Get("Count")
	assert.Equal(t, "2", id1)
	assert.Equal(t, "Bob", name1)
	assert.Equal(t, "200", count1)
}

func TestIterXlsxFilesTransposedMetaVisualLineBreaks(t *testing.T) {
	xlsxPath := writeTransposedMetaVisualLineBreaksWorkbook(t)
	cfg := DefaultConfig()
	cfg.Sheet.Transpose.Mark = "^"
	cfg.Sheet.Transpose.CommentCols = []int{2}
	cfg.Sheet.Transpose.MetaCol = 3
	cfg.Sheet.Transpose.DataColStart = 4
	require.NoError(t, cfg.Validate())

	rowsBySheet, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, nil), xlsxPath)
	require.NoError(t, err)
	rows := rowsBySheet["^MetaBreak"]
	require.Len(t, rows, 1)

	row := rows[0].(*OrderedMap)
	a, _ := row.Get("A")
	aMap := a.(*OrderedMap)
	b, _ := aMap.Get("B")
	bMap := b.(*OrderedMap)
	c, _ := bMap.Get("C")
	assert.Equal(t, "X", c)
}

func writeTransposedTestWorkbook(t *testing.T) string {
	t.Helper()

	return writeWorkbookCols(t, "^Flat", "transpose.xlsx", [][]any{
		{"ignored normal row setting", "", "", ""},
		{"comment", "do not parse", "", ""},
		{"ID", "Name", "Count", ""},
		{"1", "Alice", "100", ""},
		{"2", "Bob", "200", ""},
		{"3", "Carol", "300", ""},
	})
}

func writeTransposedMetaVisualLineBreaksWorkbook(t *testing.T) string {
	t.Helper()

	return writeWorkbookCols(t, "^MetaBreak", "transpose-meta-breaks.xlsx", [][]any{
		{"ignored normal row setting", "", "", ""},
		{"comment", "do not parse", "", ""},
		{"A.B.\nC", "", "", ""},
		{"X", "", "", ""},
	})
}

func writeTransposedSkipRowsTestWorkbook(t *testing.T) string {
	t.Helper()

	return writeWorkbookCols(t, "^Flat", "transpose-skip-rows.xlsx", [][]any{
		{"annotation row 1", "annotation row 2", "comment", "do not parse", ""},
		{"annotation row 1", "annotation row 2", "ID", "Name", "Count"},
		{"annotation row 1", "annotation row 2", "1", "Alice", "100"},
		{"annotation row 1", "annotation row 2", "2", "Bob", "200"},
	})
}

func writeNormalSkipRowsTestWorkbook(t *testing.T) string {
	t.Helper()

	return writeWorkbookRows(t, "Flat", "normal-skip-rows.xlsx", [][]any{
		{"comment", "do not parse", "", ""},
		{"ID", "Name", "Count", ""},
		{"1", "Alice", "100", ""},
		{"2", "Bob", "200", ""},
	})
}

func writeWorkbookRows(t *testing.T, sheet string, filename string, rows [][]any) string {
	t.Helper()

	return writeWorkbookGrid(t, sheet, filename, rows, false)
}

func writeWorkbookCols(t *testing.T, sheet string, filename string, cols [][]any) string {
	t.Helper()

	return writeWorkbookGrid(t, sheet, filename, cols, true)
}

func writeWorkbookGrid(t *testing.T, sheet string, filename string, grid [][]any, transpose bool) string {
	t.Helper()

	f := excelize.NewFile()
	defer f.Close()
	_, err := f.NewSheet(sheet)
	require.NoError(t, err)
	require.NoError(t, f.DeleteSheet("Sheet1"))

	for majorIdx, values := range grid {
		for minorIdx, val := range values {
			colNum := minorIdx + 1
			rowNum := majorIdx + 1
			if transpose {
				colNum = majorIdx + 1
				rowNum = minorIdx + 1
			}
			cell, err := excelize.CoordinatesToCellName(colNum, rowNum)
			require.NoError(t, err)
			require.NoError(t, f.SetCellValue(sheet, cell, val))
		}
	}

	path := filepath.Join(t.TempDir(), filename)
	require.NoError(t, f.SaveAs(path))
	return path
}
