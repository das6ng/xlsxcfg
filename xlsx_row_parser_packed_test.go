package xlsxcfg

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/das6ng/xlsxcfg/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const packedScalarProtoSource = `syntax = "proto3";

message PackedPhone {
    string Number = 1;
}

message PackedSheetRow {
    repeated string Tags = 1;
    repeated PackedPhone Phones = 2;
    repeated int32 Ids = 3;
    int32 Score = 4;
}
`

func newPackedScalarRowParser(t *testing.T, cfg *ConfigFile) *rowParser {
	t.Helper()
	tp := buildTypeProviderFromSource(t, packedScalarProtoSource)
	rp := newRowParser("PackedSheetRow", NewConfig(cfg, tp))
	return rp
}

func parsePackedScalarRow(t *testing.T, cfg *ConfigFile, meta []string, row []string) (*OrderedMap, error) {
	t.Helper()
	rp := newPackedScalarRowParser(t, cfg)
	rp.Meta(context.Background(), meta)
	return rp.Parse(context.Background(), row)
}

func requirePackedField(t *testing.T, row *OrderedMap, field string) any {
	t.Helper()
	require.NotNil(t, row)
	v, ok := row.Get(field)
	require.True(t, ok, "%s should be set", field)
	return v
}

func writePackedConstantsCSV(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "constants.csv")
	content := "key,value\n[A],1\n[B],2\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func constantLoadForPackedTest(t *testing.T, cfg *ConfigFile) (*constant.Data, error) {
	t.Helper()
	return constant.Load(context.Background(), &cfg.Constant)
}

func TestRowParserPackedRepeatedStringSeparatorUnsetBareMetaRemainsScalar(t *testing.T) {
	cfg := DefaultConfig()

	row, err := parsePackedScalarRow(t, cfg, []string{"Tags"}, []string{"a;b;c"})
	require.NoError(t, err)

	assert.Equal(t, "a;b;c", requirePackedField(t, row, "Tags"))
}

func TestRowParserPackedRepeatedStringSeparatorSetBareMetaSplits(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"

	row, err := parsePackedScalarRow(t, cfg, []string{"Tags"}, []string{"a;b;c"})
	require.NoError(t, err)

	assert.Equal(t, []any{"a", "b", "c"}, requirePackedField(t, row, "Tags"))
}

func TestRowParserPackedRepeatedMessageSeparatorSetBareMetaDoesNotSplit(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"

	row, err := parsePackedScalarRow(t, cfg, []string{"Phones"}, []string{"a;b;c"})
	require.Error(t, err)
	assert.Nil(t, row)
	assert.Contains(t, err.Error(), "parse col[Phones] as number failed")
}

func TestRowParserPackedRepeatedInt32IndexedMetaUsesPerIndex(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"

	row, err := parsePackedScalarRow(t, cfg, []string{"Ids#1"}, []string{"7"})
	require.NoError(t, err)

	assert.Equal(t, []any{int64(7)}, requirePackedField(t, row, "Ids"))
}

func TestRowParserEmptyNumericIndexedCellBecomesZero(t *testing.T) {
	cfg := DefaultConfig()

	// Trailing empty cells are trimmed by Parse; keep a non-empty Score so the
	// empty Ids#1 cell remains in-range and is converted to 0.
	row, err := parsePackedScalarRow(t, cfg, []string{"Ids#1", "Ids#2", "Score"}, []string{"", "100", "7"})
	require.NoError(t, err)

	assert.Equal(t, []any{int64(0), int64(100)}, requirePackedField(t, row, "Ids"))
	assert.Equal(t, int64(7), requirePackedField(t, row, "Score"))
}

func TestRowParserEmptyNumericScalarCellBecomesZero(t *testing.T) {
	cfg := DefaultConfig()

	row, err := parsePackedScalarRow(t, cfg, []string{"Score", "Ids#1"}, []string{"", "3"})
	require.NoError(t, err)

	assert.Equal(t, int64(0), requirePackedField(t, row, "Score"))
	assert.Equal(t, []any{int64(3)}, requirePackedField(t, row, "Ids"))
}

func TestRowParserEmptyStringIndexedCellStaysUnsetHole(t *testing.T) {
	cfg := DefaultConfig()

	row, err := parsePackedScalarRow(t, cfg, []string{"Tags#1", "Tags#2"}, []string{"", "go"})
	require.NoError(t, err)

	assert.Equal(t, []any{nil, "go"}, requirePackedField(t, row, "Tags"))
}

func TestRowParserPackedRepeatedScalarTrimDropTrailingAndAllEmpty(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"

	row, err := parsePackedScalarRow(t, cfg, []string{"Tags"}, []string{" a ; ; b ; c ; "})
	require.NoError(t, err)
	assert.Equal(t, []any{"a", "b", "c"}, requirePackedField(t, row, "Tags"))

	row, err = parsePackedScalarRow(t, cfg, []string{"Tags"}, []string{"a;b;"})
	require.NoError(t, err)
	assert.Equal(t, []any{"a", "b"}, requirePackedField(t, row, "Tags"))

	row, err = parsePackedScalarRow(t, cfg, []string{"Tags"}, []string{" ; ; "})
	require.NoError(t, err)
	require.NotNil(t, row)
	_, ok := row.Get("Tags")
	assert.False(t, ok, "all-empty packed elements should not set the field")
}

func TestRowParserPackedRepeatedScalarConstants(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"
	cfg.Constant.Enabled = true
	cfg.Constant.RefQuote.L = "["
	cfg.Constant.RefQuote.R = "]"
	cfg.Constant.Files = []string{writePackedConstantsCSV(t)}
	constData, err := constantLoadForPackedTest(t, cfg)
	require.NoError(t, err)

	tp := buildTypeProviderFromSource(t, packedScalarProtoSource)
	rp := newRowParser("PackedSheetRow", NewConfig(cfg, tp))
	rp.param.ConstData = constData
	rp.Meta(context.Background(), []string{"Tags", "Ids"})
	row, err := rp.Parse(context.Background(), []string{"[A];[B];7", "[A];[B];7"})
	require.NoError(t, err)

	assert.Equal(t, []any{"1", "2", "7"}, requirePackedField(t, row, "Tags"))
	assert.Equal(t, []any{int64(1), int64(2), int64(7)}, requirePackedField(t, row, "Ids"))
}

func TestRowParserPackedRepeatedScalarValueConvert(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"
	cfg.ValueConvert.Enabled = true
	cfg.ValueConvert.ToNumber = map[string]int64{
		"true":  1,
		"false": 0,
	}

	row, err := parsePackedScalarRow(t, cfg, []string{"Ids"}, []string{"true;false;5"})
	require.NoError(t, err)

	assert.Equal(t, []any{int64(1), int64(0), int64(5)}, requirePackedField(t, row, "Ids"))
}

func TestRowParserPackedRepeatedScalarBadElementReturnsParseColumnError(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sheet.RepeatedScalarSeparator = ";"

	row, err := parsePackedScalarRow(t, cfg, []string{"Ids"}, []string{"7;abc"})
	require.Error(t, err)
	assert.Nil(t, row)
	assert.Contains(t, err.Error(), "parse col[Ids] as number failed")
}
