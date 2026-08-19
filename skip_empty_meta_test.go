package xlsxcfg

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// This file hardens the empty-meta-cell parsing contract described by the
// sheet-column-metadata capability: an empty cell in the configured meta row is
// an explicit instruction to skip the corresponding data column for that sheet.
// The parser already appends a no-op setter slot for empty meta cells (see
// rowParser.Meta); these tests pin that behavior so a future change cannot
// accidentally resolve or parse empty metadata as a field.

// TestRowParserEmptyMetaCellNoOpSetter proves the rowParser-level contract:
// an interior empty meta cell reserves a column slot (preserving alignment for
// following columns) while ignoring any data written under it — including data
// that would be invalid for a numeric or enum field. There is no proto
// descriptor involved here, so the focus is alignment + no error.
func TestRowParserEmptyMetaCellNoOpSetter(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)

	// Meta row: ID, <empty>, Name. The middle column must be skipped.
	rp.Meta(context.Background(), []string{"ID", "", "Name"})

	// Data row: a valid ID, an invalid-for-any-field value under the empty meta
	// cell, and a valid Name. Parsing must succeed and the third cell must map
	// to Name (alignment preserved).
	row, err := rp.Parse(context.Background(), []string{"1", "NOT-A-NUMBER", "Alice"})
	require.NoError(t, err, "invalid data under an empty meta cell must not error")
	require.NotNil(t, row)

	id, ok := row.Get("ID")
	require.True(t, ok, "ID column should be mapped")
	assert.Equal(t, "1", id)

	name, ok := row.Get("Name")
	require.True(t, ok, "Name column should be mapped after the skipped column")
	assert.Equal(t, "Alice", name, "third data cell must map to Name, proving alignment")
}

// TestRowParserEmptyMetaSkipsMultipleColumns proves alignment holds across
// several consecutive empty meta cells while following columns still map.
func TestRowParserEmptyMetaSkipsMultipleColumns(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)

	// Meta row: ID, <empty>, <empty>, Name.
	rp.Meta(context.Background(), []string{"ID", "", "", "Name"})
	row, err := rp.Parse(context.Background(), []string{"7", "junk1", "junk2", "Bob"})
	require.NoError(t, err)
	require.NotNil(t, row)

	id, _ := row.Get("ID")
	assert.Equal(t, "7", id)
	name, _ := row.Get("Name")
	assert.Equal(t, "Bob", name, "fourth data cell must map to Name across two skipped columns")
}

// TestLoadEmptyMetaInteriorSkip is the end-to-end contract test for the
// "Interior empty meta cell skips data column" and "Skipped column value does
// not cause parse errors" scenarios. It uses the flat_fields proto (Count is
// int64) so that an invalid value under the empty meta cell would definitely
// fail if it were ever parsed.
func TestLoadEmptyMetaInteriorSkip(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	// Header: ID, <empty>, Name. Data: valid ID, "not-a-number" under the empty
	// meta cell (which would fail strconv.ParseInt for a numeric field), valid Name.
	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "", "Name"},
		[]string{"1", "not-a-number", "Alice"})

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err, "invalid data under an empty meta cell must not error")

	rows := data["Flat"]
	require.Len(t, rows, 1)
	row := rows[0].(*OrderedMap)

	id, ok := row.Get("ID")
	require.True(t, ok)
	assert.Equal(t, int64(1), id)

	name, ok := row.Get("Name")
	require.True(t, ok, "Name must be mapped after the skipped column")
	assert.Equal(t, "Alice", name)
}

// TestLoadEmptyMetaPreservesAlignment covers the "Columns after an empty meta
// cell keep their mappings" scenario: meta ID, <empty>, Count, Name. The second
// data cell is ignored, the third maps to Count, the fourth to Name.
func TestLoadEmptyMetaPreservesAlignment(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	// Header: ID, <empty>, Count, Name. The skipped column's data is invalid for
	// a numeric field, proving the no-op path (not the empty-value path) skips it.
	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "", "Count", "Name"},
		[]string{"1", "BOGUS", "100", "Alice"})

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err)

	row := data["Flat"][0].(*OrderedMap)
	id, _ := row.Get("ID")
	assert.Equal(t, int64(1), id)
	count, ok := row.Get("Count")
	require.True(t, ok, "Count must map to the third data cell")
	assert.Equal(t, int64(100), count)
	name, ok := row.Get("Name")
	require.True(t, ok, "Name must map to the fourth data cell")
	assert.Equal(t, "Alice", name)
}

// TestLoadEmptyMetaAbsentFromOutput covers the "Skipped column is absent from
// parsed output" scenario: no empty-string key, no placeholder, and the skipped
// value never reaches the parsed row map. It also verifies multiple data rows
// are each consistent.
func TestLoadEmptyMetaAbsentFromOutput(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "", "Name"},
		[]string{"1", "skip-me", "Alice"},
		[]string{"2", "skip-me-too", "Bob"})

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err)

	rows := data["Flat"]
	require.Len(t, rows, 2)

	for i, r := range rows {
		row := r.(*OrderedMap)
		// No empty-string key and no placeholder for the skipped column.
		for _, k := range row.Keys() {
			assert.NotEqual(t, "", k, "row %d: skipped column must not create an empty key", i)
		}
		_, hasEmpty := row.Get("")
		assert.False(t, hasEmpty, "row %d: skipped column must not be reachable via empty key", i)

		// Exactly two keys: ID and Name. The skipped column contributes nothing.
		assert.Equal(t, []string{"ID", "Name"}, row.Keys(), "row %d: only mapped columns appear", i)

		// The skipped value must not leak into any field.
		for _, v := range []any{"skip-me", "skip-me-too"} {
			assert.NotContains(t, row.Keys(), v)
		}
	}
}

// TestLoadEmptyMetaAcrossRows verifies the skipped column is consistently
// ignored across rows where the skipped cell is sometimes empty and sometimes
// populated, and that ID/Name still map correctly in every row.
func TestLoadEmptyMetaAcrossRows(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "", "Name"},
		[]string{"1", "junk", "Alice"},
		[]string{"2", "", "Bob"})

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err)

	rows := data["Flat"]
	require.Len(t, rows, 2)

	id0, _ := rows[0].(*OrderedMap).Get("ID")
	assert.Equal(t, int64(1), id0)
	name0, _ := rows[0].(*OrderedMap).Get("Name")
	assert.Equal(t, "Alice", name0)

	id1, _ := rows[1].(*OrderedMap).Get("ID")
	assert.Equal(t, int64(2), id1)
	name1, _ := rows[1].(*OrderedMap).Get("Name")
	assert.Equal(t, "Bob", name1)
}

// TestLoadNonEmptyMalformedMetaStillErrors covers the "Non-empty malformed meta
// cells remain errors" scenario. A non-empty meta cell naming an unknown field,
// whose data cell requires conversion, must still fail — the empty-meta skip
// rule must not swallow genuine configuration mistakes.
func TestLoadNonEmptyMalformedMetaStillErrors(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	// "BogusField" is not a proto field on FlatSheetRow; a non-empty data cell
	// under it must surface the existing field-resolution/parse error.
	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "BogusField", "Name"},
		[]string{"1", "x", "Alice"})

	_, err = LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.Error(t, err, "non-empty malformed meta cell must not be silently skipped")
}

// TestLoadWhitespaceMetaSkippedWhenTrimOn covers the "Trimmed whitespace-only
// meta cell skips column" scenario: with sheet.cell_trim_space enabled, a
// whitespace-only meta cell is trimmed to empty and the column is skipped.
func TestLoadWhitespaceMetaSkippedWhenTrimOn(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	cfg.Sheet.CellTrimSpace = true
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	// Header: ID, "   " (whitespace-only, trimmed to empty), Name.
	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "   ", "Name"},
		[]string{"1", "not-a-number", "Alice"})

	data, err := LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.NoError(t, err, "whitespace-only meta cell must be treated as empty (skipped) when trim is on")

	row := data["Flat"][0].(*OrderedMap)
	id, _ := row.Get("ID")
	assert.Equal(t, int64(1), id)
	name, ok := row.Get("Name")
	require.True(t, ok, "Name must map after the trimmed-skipped column")
	assert.Equal(t, "Alice", name)
}

// TestLoadWhitespaceMetaNotSkippedWhenTrimOff covers the "Untrimmed
// whitespace-only meta cell is not an empty skip marker" scenario: with
// sheet.cell_trim_space disabled, a whitespace-only meta cell remains non-empty
// metadata and follows the existing non-empty behavior (here it fails to resolve
// as a field, surfacing an error rather than being silently skipped).
func TestLoadWhitespaceMetaNotSkippedWhenTrimOff(t *testing.T) {
	cfg := makeTestConfig("flat_fields.proto")
	// CellTrimSpace defaults to false.
	tp, err := LoadProtoFiles(context.Background(), cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)

	// Header: ID, "   " (whitespace-only, NOT trimmed), Name. The whitespace
	// meta cell is non-empty, so it is NOT an empty-skip marker; it is processed
	// as a field path that does not exist on FlatSheetRow and must error when a
	// non-empty data cell requires conversion.
	path := writeCellTrimRowWorkbook(t, "Flat",
		[]string{"ID", "   ", "Name"},
		[]string{"1", "x", "Alice"})

	_, err = LoadXlsxFiles(context.Background(), NewConfig(cfg, tp), path)
	require.Error(t, err, "whitespace-only meta cell must NOT be skipped when trim is off")
}
