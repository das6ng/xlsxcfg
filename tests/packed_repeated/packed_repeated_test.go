package packed_repeated

import (
	"context"
	"testing"

	"github.com/das6ng/xlsxcfg"
	"github.com/das6ng/xlsxcfg/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackedRepeated(t *testing.T) {
	data := loadPackedFixture(t)
	rows, ok := data["Packed"]
	require.True(t, ok, "expected 'Packed' sheet in output")
	require.Len(t, rows, 4, "expected 4 data rows")

	row1 := rows[0].(*xlsxcfg.OrderedMap)
	assert.Equal(t, int64(1), mustPackedGet(t, row1, "ID"))
	assert.Equal(t, "Alpha", mustPackedGet(t, row1, "Name"))
	assert.Equal(t, []any{int64(1), int64(2), int64(3)}, mustPackedGet(t, row1, "Ids"))
	assert.Equal(t, []any{"go", "rust", "python"}, mustPackedGet(t, row1, "Tags"))
	assert.Equal(t, []any{int64(100), int64(200)}, mustPackedGet(t, row1, "Scores"))

	row2 := rows[1].(*xlsxcfg.OrderedMap)
	assert.Equal(t, int64(2), mustPackedGet(t, row2, "ID"))
	assert.Equal(t, "Beta", mustPackedGet(t, row2, "Name"))
	assert.Equal(t, []any{int64(10), int64(20), int64(30)}, mustPackedGet(t, row2, "Ids"), "[A] constant and trailing separator should resolve per element")
	assert.Equal(t, []any{"fast", "stable"}, mustPackedGet(t, row2, "Tags"), "per-element whitespace should be trimmed and empty trailing element dropped")
	assert.Equal(t, []any{int64(5), int64(6)}, mustPackedGet(t, row2, "Scores"))

	row3 := rows[2].(*xlsxcfg.OrderedMap)
	assert.Equal(t, int64(3), mustPackedGet(t, row3, "ID"))
	assert.Equal(t, "Gamma", mustPackedGet(t, row3, "Name"))
	_, hasIds := row3.Get("Ids")
	assert.False(t, hasIds, "empty packed int field should not be set")
	_, hasTags := row3.Get("Tags")
	assert.False(t, hasTags, "all-empty packed string field should not be set")
	_, hasScores := row3.Get("Scores")
	assert.False(t, hasScores, "empty packed score field should not be set")

	row4 := rows[3].(*xlsxcfg.OrderedMap)
	assert.Equal(t, int64(4), mustPackedGet(t, row4, "ID"))
	assert.Equal(t, "Delta", mustPackedGet(t, row4, "Name"))
	assert.Equal(t, []any{int64(7), int64(9)}, mustPackedGet(t, row4, "Ids"), "double/trailing separators should drop empty elements")
	assert.Equal(t, []any{"left", "right"}, mustPackedGet(t, row4, "Tags"))
	assert.Equal(t, []any{int64(1000), int64(2000)}, mustPackedGet(t, row4, "Scores"), "per-index repeated field should coexist with packed scalar columns")
}

func loadPackedFixture(t *testing.T) map[string][]any {
	t.Helper()
	ctx := context.Background()
	cfg, err := xlsxcfg.ConfigFromFile("xlsxcfg.yaml")
	require.NoError(t, err)
	require.NoError(t, cfg.Validate())
	tp, err := xlsxcfg.LoadProtoFiles(ctx, cfg.Proto.ImportPath, cfg.Proto.Files...)
	require.NoError(t, err)
	constData, err := constant.Load(ctx, &cfg.Constant)
	require.NoError(t, err)
	param := xlsxcfg.NewConfig(cfg, tp)
	param.ConstData = constData
	data, err := xlsxcfg.LoadXlsxFiles(ctx, param, "packed.xlsx")
	require.NoError(t, err)
	return data
}

func mustPackedGet(t *testing.T, row *xlsxcfg.OrderedMap, key string) any {
	t.Helper()
	v, ok := row.Get(key)
	require.True(t, ok, "missing key %q in row", key)
	return v
}
