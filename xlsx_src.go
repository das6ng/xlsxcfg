package xlsxcfg

import (
	"context"
	"fmt"
	"iter"
	"log/slog"
	"strings"

	"github.com/xuri/excelize/v2"
)

// SheetResult holds a sheet name and a row iterator.
// Rows must be fully consumed before advancing to the next sheet
// because the underlying xlsx reader is shared.
type SheetResult struct {
	Name string                        // xlsx sheet name (e.g., "Hero", "Item")
	Rows iter.Seq2[*OrderedMap, error] // yields parsed data rows; empty rows are skipped
}

// IterXlsxFiles returns an iterator yielding one SheetResult per sheet across all xlsx files.
// Only one sheet's rows are in memory at a time. Duplicate sheet names produce an error.
//
//	for sr, err := range xlsxcfg.IterXlsxFiles(ctx, param, "data.xlsx") {
//	    if err != nil { ... }
//	    for row, err := range sr.Rows { ... }
//	}
func IterXlsxFiles(ctx context.Context, param *Config, files ...string) iter.Seq2[*SheetResult, error] {
	return func(yield func(*SheetResult, error) bool) {
		seen := map[string]bool{}
		for _, xlsFile := range files {
			select {
			case <-ctx.Done():
				yield(nil, ctx.Err())
				return
			default:
			}

			f, err := excelize.OpenFile(xlsFile)
			if err != nil {
				yield(nil, err)
				return
			}

			sheets := f.WorkBook.Sheets.Sheet
			for _, sh := range sheets {
				if param.IsIgnored(sh.Name) {
					continue
				}
				if seen[sh.Name] {
					f.Close()
					yield(nil, fmt.Errorf("duplicated sheet[%s] in file: %s", sh.Name, xlsFile))
					return
				}
				seen[sh.Name] = true

				typeName, err := ResolveRowMessageType(param.TypeProvider(), sh.Name, param)
				if err != nil {
					slog.Warn("sheet skipped due to resolve row type failure",
						slog.String("sheet", sh.Name),
						slog.Any("error", err),
					)
					continue
				}

				var rowIter iter.Seq2[*OrderedMap, error]
				if param.IsTransposed(sh.Name) {
					cols, err := f.Cols(sh.Name)
					if err != nil {
						f.Close()
						yield(nil, err)
						return
					}
					rowIter = makeColIter(ctx, param, cols, typeName)
				} else {
					rows, err := f.Rows(sh.Name)
					if err != nil {
						f.Close()
						yield(nil, err)
						return
					}
					rowIter = makeRowIter(ctx, param, rows, typeName)
				}

				sr := &SheetResult{
					Name: sh.Name,
					Rows: rowIter,
				}
				if !yield(sr, nil) {
					f.Close()
					return
				}
			}
			f.Close()
		}
	}
}

// makeRowIter creates a row iterator that classifies rows (meta/comment/data),
// processes the meta row, then yields parsed data rows. Each call gets its own
// rowParser with isolated state.
func makeRowIter(ctx context.Context, param *Config, rows *excelize.Rows, typeName string) iter.Seq2[*OrderedMap, error] {
	rp := newRowParser(typeName, param)
	rowNum := 0
	hasMeta := false

	return func(yield func(*OrderedMap, error) bool) {
		for rows.Next() {
			cells, err := rows.Columns()
			if err != nil {
				yield(nil, err)
				return
			}
			trimCellsInPlace(cells, param.Sheet.CellTrimSpace)
			n := rowNum
			rowNum++

			if param.IsMeta(n, cells) {
				rp.Meta(ctx, cells)
				hasMeta = true
			} else if param.IsComment(n, cells) {
			} else if param.IsData(n, cells) && hasMeta {
				rowData, err := rp.Parse(ctx, cells)
				if err != nil {
					yield(nil, err)
					return
				}
				if rowData != nil {
					if !yield(rowData, nil) {
						return
					}
				}
			}
		}
	}
}

// makeColIter creates a column iterator for transposed sheets, where each column
// is one logical row. Transpose layout settings apply to column indices in this mode.
func makeColIter(ctx context.Context, param *Config, cols *excelize.Cols, typeName string) iter.Seq2[*OrderedMap, error] {
	rp := newRowParser(typeName, param)
	colNum := 0
	hasMeta := false
	skipRows := param.ConfigFile.EffectiveTransposeSkipRows()

	return func(yield func(*OrderedMap, error) bool) {
		for cols.Next() {
			cells, err := cols.Rows()
			if err != nil {
				yield(nil, err)
				return
			}
			trimCellsInPlace(cells, param.Sheet.CellTrimSpace)
			cells = filterTransposeSkippedRows(cells, skipRows)
			n := colNum
			colNum++

			if param.IsTransposeMeta(n, cells) {
				rp.Meta(ctx, cells)
				hasMeta = true
			} else if param.IsTransposeComment(n, cells) {
			} else if param.IsTransposeData(n, cells) && hasMeta {
				rowData, err := rp.Parse(ctx, cells)
				if err != nil {
					yield(nil, err)
					return
				}
				if rowData != nil {
					if !yield(rowData, nil) {
						return
					}
				}
			}
		}
	}
}

func filterTransposeSkippedRows(cells []string, skipRows map[int]bool) []string {
	if len(skipRows) == 0 {
		return cells
	}
	filtered := cells[:0]
	for i, cell := range cells {
		if !skipRows[i+1] {
			filtered = append(filtered, cell)
		}
	}
	return filtered
}

// trimCellsInPlace strips leading and trailing Unicode whitespace from every cell
// string when sheet.cell_trim_space is enabled. The slice is mutated in place
// because excelize allocates a fresh []string per Columns()/Rows() call, so the
// trimmed slice becomes the single source of truth for header tokenization, row
// classification, constant resolution, value_convert lookup, and type conversion.
// When enabled is false the slice is returned untouched.
func trimCellsInPlace(cells []string, enabled bool) {
	if !enabled {
		return
	}
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
}

// LoadXlsxFiles eagerly loads all sheets from multiple xlsx files into a map keyed
// by sheet name. For streaming, use IterXlsxFiles instead.
func LoadXlsxFiles(ctx context.Context, param *Config, files ...string) (map[string][]any, error) {
	data := map[string][]any{}
	for sr, err := range IterXlsxFiles(ctx, param, files...) {
		if err != nil {
			return nil, err
		}
		rows := make([]any, 0)
		for row, err := range sr.Rows {
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
		data[sr.Name] = rows
	}
	return data, nil
}
