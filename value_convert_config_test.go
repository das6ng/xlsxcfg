package xlsxcfg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestValueConvertDefaultsAbsent verifies that a config without a value_convert
// section leaves Enabled false and both maps nil — so the parser never consults
// the maps and existing configs behave byte-identically to before the feature.
// It also confirms DefaultConfig() has the same disabled+empty defaults.
func TestValueConvertDefaultsAbsent(t *testing.T) {
	// DefaultConfig() must keep value_convert disabled with nil maps.
	def := DefaultConfig()
	assert.False(t, def.ValueConvert.Enabled, "default config should have value_convert disabled")
	assert.Nil(t, def.ValueConvert.ToNumber, "default config should have nil to_number map")
	assert.Nil(t, def.ValueConvert.ToBool, "default config should have nil to_bool map")

	// ConfigFromFile on a YAML without value_convert must parse unchanged.
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "xlsxcfg.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`
proto:
  enabled: false
output:
  raw_json:
    enabled: true
`), 0o644))

	cfg, err := ConfigFromFile(cfgPath)
	require.NoError(t, err)
	assert.False(t, cfg.ValueConvert.Enabled, "absent section should leave Enabled false")
	assert.Nil(t, cfg.ValueConvert.ToNumber, "absent section should leave ToNumber nil")
	assert.Nil(t, cfg.ValueConvert.ToBool, "absent section should leave ToBool nil")
}
