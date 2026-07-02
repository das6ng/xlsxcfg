package divergent_row_type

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

// generateDivergentXlsx creates a temporary xlsx whose sheet is named "Hero"
// (mapping to wrapper "HeroSheet" via type_suffix). The proto defines the
// list-field type as "HeroEntry" — divergent from the configured
// row_type_suffix "SheetRow" which would imply "HeroSheetRow".
//
// Layout: row 1 = comment (empty), row 2 = meta headers, row 3+ = data.
func generateDivergentXlsx(t *testing.T) string {
	t.Helper()
	f := excelize.NewFile()
	sheet := "Hero"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{"ID", "Name"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		require.NoError(t, f.SetCellValue(sheet, cell, h))
	}

	dataRows := [][]string{
		{"1", "Alice"},
		{"2", "Bob"},
		{"3", "Carol"},
	}
	for i, vals := range dataRows {
		row := i + 3
		for j, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(j+1, row)
			require.NoError(t, f.SetCellValue(sheet, cell, v))
		}
	}

	path := filepath.Join(t.TempDir(), "divergent.xlsx")
	require.NoError(t, f.SaveAs(path))
	require.NoError(t, f.Close())
	return path
}

// TestDivergentRowType_EndToEnd runs the full pipeline (parse → build → write)
// against a proto whose actual row message type ("HeroEntry") differs from the
// configured row_type_suffix guess ("HeroSheetRow").
//
// Under the old suffix-based derivation, this sheet would fail because
// "HeroSheetRow" does not exist in the proto — only "HeroEntry" does. With
// ResolveRowMessageType, both the parse path and the build path read the
// correct type from the wrapper's list-field descriptor.
func TestDivergentRowType_EndToEnd(t *testing.T) {
	xlsxPath := generateDivergentXlsx(t)
	defer os.Remove(xlsxPath)

	// Resolve absolute paths before chdir: app.Run writes output files into
	// the current directory, so we run from a temp dir to keep the test hermetic.
	cwd, err := os.Getwd()
	require.NoError(t, err)
	protoAbsDir, err := filepath.Abs(".")
	require.NoError(t, err)

	cfg, err := xlsxcfg.ConfigFromFile(filepath.Join(cwd, "xlsxcfg.yaml"))
	require.NoError(t, err)
	cfg.Proto.ImportPath = []string{protoAbsDir} // absolute so it survives chdir
	require.NoError(t, cfg.Validate())

	outDir := t.TempDir()
	require.NoError(t, os.Chdir(outDir))
	defer os.Chdir(cwd)

	ctx := context.Background()
	require.NoError(t, app.Run(ctx, cfg, []string{xlsxPath}),
		"pipeline should resolve HeroEntry via the list field")

	// Hero.json should exist and contain the parsed rows as proto-validated JSON.
	bs, err := os.ReadFile(filepath.Join(outDir, "Hero.json"))
	require.NoError(t, err, "expected proto JSON output")
	body := string(bs)
	assert.Contains(t, body, "Alice")
	assert.Contains(t, body, "Carol")
}
