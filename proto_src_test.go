package xlsxcfg

import (
	"context"
	"testing"

	"github.com/bufbuild/protocompile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// buildTypeProviderFromSource compiles an in-memory proto source into a TypeProvider.
// Used by unit tests to exercise helper behavior without depending on disk files.
func buildTypeProviderFromSource(t *testing.T, src string) TypeProvider {
	t.Helper()
	compiler := protocompile.Compiler{
		Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{
			Accessor: protocompile.SourceAccessorFromMap(map[string]string{
				"fixture.proto": src,
			}),
		}),
	}
	files, err := compiler.Compile(context.Background(), "fixture.proto")
	require.NoError(t, err, "compile fixture.proto")
	tp, err := newTypeProvider(files...)
	require.NoError(t, err, "build TypeProvider")
	return tp
}

// matchingProtoSource defines a wrapper whose list-field message type happens to
// equal sheet + "SheetRow" — i.e., the conventional matching case.
const matchingProtoSource = `syntax = "proto3";

message HeroSheetRow {
    int32 ID = 1;
}

message HeroSheet {
    repeated HeroSheetRow List = 1;
}
`

// divergentProtoSource defines a wrapper whose list-field message type is
// intentionally different from sheet + "SheetRow" — exercises the new behavior.
const divergentProtoSource = `syntax = "proto3";

message HeroEntry {
    int32 ID = 1;
}

message HeroSheet {
    repeated HeroEntry List = 1;
}
`

// wrapperMissingProtoSource omits the wrapper entirely — for the error path.
const wrapperMissingProtoSource = `syntax = "proto3";

message OtherSheet {
    int32 ID = 1;
}
`

// listFieldMissingProtoSource defines the wrapper but renames the list field
// to something other than "List" — for the missing-list-field error path.
const listFieldMissingProtoSource = `syntax = "proto3";

message HeroSheetRow {
    int32 ID = 1;
}

message HeroSheet {
    repeated HeroSheetRow Items = 1;
}
`

// nonListFieldProtoSource has a scalar field named "List" — defensive guard test.
const nonListFieldProtoSource = `syntax = "proto3";

message HeroSheet {
    int32 List = 1;
}
`

const lowerListFieldProtoSource = `syntax = "proto3";

message HeroSheetRow {
    int32 ID = 1;
}

message HeroSheet {
    repeated HeroSheetRow list = 1;
}
`

const exactPrecedenceListFieldProtoSource = `syntax = "proto3";

message ExactRow {
    int32 ID = 1;
}

message FoldRow {
    int32 ID = 1;
}

message HeroSheet {
    repeated ExactRow List = 1;
    repeated FoldRow list = 2;
}
`

const ambiguousListFieldProtoSource = `syntax = "proto3";

message UpperRow {
    int32 ID = 1;
}

message LowerRow {
    int32 ID = 1;
}

message HeroSheet {
    repeated UpperRow LIST = 1;
    repeated LowerRow list = 2;
}
`

func makeRawModeConfig(rowTypeSuffix string) *Config {
	return &Config{
		ConfigFile: &ConfigFile{},
	}
}

func TestResolveRowMessageType_MatchingName(t *testing.T) {
	tp := buildTypeProviderFromSource(t, matchingProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	got, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.NoError(t, err)
	assert.Equal(t, "HeroSheetRow", got)
}

func TestResolveRowMessageType_DivergentName(t *testing.T) {
	tp := buildTypeProviderFromSource(t, divergentProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	got, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.NoError(t, err)
	// The proto's actual row type is HeroEntry, NOT HeroSheetRow — this is the bug
	// the helper fixes.
	assert.Equal(t, "HeroEntry", got)
}

func TestResolveRowMessageType_RawMode(t *testing.T) {
	tp := buildTypeProviderFromSource(t, matchingProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = false
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	got, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.NoError(t, err)
	assert.Equal(t, "HeroSheetRow", got, "raw mode falls back to sheet + row_type_suffix")
}

func TestResolveRowMessageType_RawModeNilProvider(t *testing.T) {
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = false
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	got, err := ResolveRowMessageType(nil, "Hero", cfg)
	require.NoError(t, err)
	assert.Equal(t, "HeroSheetRow", got, "raw mode does not touch the provider")
}

func TestResolveRowMessageType_WrapperMissing(t *testing.T) {
	tp := buildTypeProviderFromSource(t, wrapperMissingProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	_, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sheet[Hero]")
	assert.Contains(t, err.Error(), "HeroSheet")
}

func TestResolveRowMessageType_ListFieldMissing(t *testing.T) {
	tp := buildTypeProviderFromSource(t, listFieldMissingProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	_, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sheet[Hero]")
	assert.Contains(t, err.Error(), `"List"`)
	assert.Contains(t, err.Error(), "HeroSheet")
}

func TestResolveRowMessageType_NonListFieldRejected(t *testing.T) {
	tp := buildTypeProviderFromSource(t, nonListFieldProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	_, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a repeated message field")
}

func TestResolveRowMessageType_ListFieldCaseSensitiveByDefault(t *testing.T) {
	tp := buildTypeProviderFromSource(t, lowerListFieldProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	_, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sheet[Hero]")
	assert.Contains(t, err.Error(), `"List"`)
	assert.Contains(t, err.Error(), "HeroSheet")
	assert.Contains(t, err.Error(), "not found")
	assert.NotContains(t, err.Error(), "ambiguous")
}

func TestResolveRowMessageType_ListFieldCaseInsensitiveFallback(t *testing.T) {
	tp := buildTypeProviderFromSource(t, lowerListFieldProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.ListFieldNameCaseInsensitive = true
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	got, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.NoError(t, err)
	assert.Equal(t, "HeroSheetRow", got)
}

func TestResolveRowMessageType_ListFieldExactMatchPrecedence(t *testing.T) {
	tp := buildTypeProviderFromSource(t, exactPrecedenceListFieldProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.ListFieldNameCaseInsensitive = true
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	got, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.NoError(t, err)
	assert.Equal(t, "ExactRow", got)
}

func TestResolveRowMessageType_ListFieldCaseInsensitiveAmbiguous(t *testing.T) {
	tp := buildTypeProviderFromSource(t, ambiguousListFieldProtoSource)
	cfg := makeRawModeConfig("SheetRow")
	cfg.Proto.Enabled = true
	cfg.Sheet.TypeSuffix = "Sheet"
	cfg.Sheet.ListFieldName = "List"
	cfg.Sheet.ListFieldNameCaseInsensitive = true
	cfg.Sheet.RowTypeSuffix = "SheetRow"

	_, err := ResolveRowMessageType(tp, "Hero", cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sheet[Hero]")
	assert.Contains(t, err.Error(), `"List"`)
	assert.Contains(t, err.Error(), "HeroSheet")
	assert.Contains(t, err.Error(), "ambiguous")
	assert.Contains(t, err.Error(), "LIST")
	assert.Contains(t, err.Error(), "list")
}
