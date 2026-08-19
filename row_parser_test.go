package xlsxcfg

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRowParserDeepNesting covers the panic site in rowParser.metaStruct's getter
// when a column header is deeper than two levels (e.g. "A.B.C"). Prior to the
// fix, the getter's `.(*OrderedMap)` assertion on the parent's getter result
// panicked with "interface is nil, not *OrderedMap" because metaStruct only
// created intermediate maps lazily on the setter path.
func TestRowParserDeepNesting(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)
	rp.Meta(context.Background(), []string{"A.B.C"})
	row, err := rp.Parse(context.Background(), []string{"X"})
	require.NoError(t, err)
	require.NotNil(t, row)

	a, _ := row.Get("A")
	aMap := a.(*OrderedMap)
	b, _ := aMap.Get("B")
	bMap := b.(*OrderedMap)
	c, _ := bMap.Get("C")
	assert.Equal(t, "X", c)
}

// TestRowParserListOfNestedStructs covers the same panic triggered through a
// repeated-message field followed by nested sub-fields (e.g. "Items#1.Sub.Name").
// The list-element getter returns a nil interface until the slice slot is
// populated; downstream metaStruct / metaField closures assumed it was an
// *OrderedMap.
func TestRowParserListOfNestedStructs(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)
	rp.Meta(context.Background(), []string{"Items#1.Sub.Name"})
	row, err := rp.Parse(context.Background(), []string{"X"})
	require.NoError(t, err)
	require.NotNil(t, row)

	items, _ := row.Get("Items")
	itemsList := items.([]any)
	require.Len(t, itemsList, 1)

	item0 := itemsList[0].(*OrderedMap)
	sub, _ := item0.Get("Sub")
	subMap := sub.(*OrderedMap)
	name, _ := subMap.Get("Name")
	assert.Equal(t, "X", name)
}

// TestRowParserChainedLists covers nested repeated fields ("Items#1.SubItems#1.Name"),
// exercising the metaList setter's identical nil-parent bug.
func TestRowParserChainedLists(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)
	rp.Meta(context.Background(), []string{"Items#1.SubItems#1.Name"})
	row, err := rp.Parse(context.Background(), []string{"X"})
	require.NoError(t, err)
	require.NotNil(t, row)

	items, _ := row.Get("Items")
	itemsList := items.([]any)
	require.Len(t, itemsList, 1)
	item0 := itemsList[0].(*OrderedMap)
	subs, _ := item0.Get("SubItems")
	subsList := subs.([]any)
	require.Len(t, subsList, 1)
	sub0 := subsList[0].(*OrderedMap)
	name, _ := sub0.Get("Name")
	assert.Equal(t, "X", name)
}

// TestRowParserShallowNestingStillWorks is a regression guard: existing
// 2-level nesting must continue to round-trip through the refactored
// ensureParent path with identical behavior.
func TestRowParserShallowNestingStillWorks(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)
	rp.Meta(context.Background(), []string{"A.B"})
	row, err := rp.Parse(context.Background(), []string{"X"})
	require.NoError(t, err)
	require.NotNil(t, row)
	a, _ := row.Get("A")
	aMap := a.(*OrderedMap)
	b, _ := aMap.Get("B")
	assert.Equal(t, "X", b)
}

func TestRowParserNormalizesMetaVisualLineBreaks(t *testing.T) {
	tests := []struct {
		name string
		meta string
	}{
		{name: "LF", meta: "A.B.\nC"},
		{name: "CRLF", meta: "A.B.\r\nC"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			param := NewConfig(cfg, nil)
			rp := newRowParser("AnyType", param)
			rp.Meta(context.Background(), []string{tt.meta})
			row, err := rp.Parse(context.Background(), []string{"X"})
			require.NoError(t, err)
			require.NotNil(t, row)

			a, _ := row.Get("A")
			aMap := a.(*OrderedMap)
			b, _ := aMap.Get("B")
			bMap := b.(*OrderedMap)
			c, _ := bMap.Get("C")
			assert.Equal(t, "X", c)
		})
	}
}

func TestRowParserNormalizesRepeatedMetaVisualLineBreaks(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)
	rp.Meta(context.Background(), []string{"Items#1.Sub.\nName"})
	row, err := rp.Parse(context.Background(), []string{"X"})
	require.NoError(t, err)
	require.NotNil(t, row)

	items, _ := row.Get("Items")
	itemsList := items.([]any)
	require.Len(t, itemsList, 1)
	item0 := itemsList[0].(*OrderedMap)
	sub, _ := item0.Get("Sub")
	subMap := sub.(*OrderedMap)
	name, _ := subMap.Get("Name")
	assert.Equal(t, "X", name)
}

func TestRowParserMetaNormalizationPreservesDataCellNewlines(t *testing.T) {
	cfg := DefaultConfig()
	param := NewConfig(cfg, nil)
	rp := newRowParser("AnyType", param)
	rp.Meta(context.Background(), []string{"Name"})
	row, err := rp.Parse(context.Background(), []string{"Line 1\nLine 2\r\nLine 3"})
	require.NoError(t, err)
	require.NotNil(t, row)

	name, _ := row.Get("Name")
	assert.Equal(t, "Line 1\nLine 2\r\nLine 3", name)
}
