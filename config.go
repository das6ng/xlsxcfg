package xlsxcfg

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/das6ng/xlsxcfg/constant"
	"google.golang.org/protobuf/reflect/protoreflect"
	"gopkg.in/yaml.v3"
)

// OutputFormat configures a single output format.
type OutputFormat struct {
	Enabled   bool   `yaml:"enabled"`
	Dir       string `yaml:"dir"`       // inherits from Output.Dir when empty
	Extension string `yaml:"extension"` // e.g. ".json", ".bytes"; uses format default when empty
}

// JSONOutputFormat adds JSON-specific settings to OutputFormat.
type JSONOutputFormat struct {
	OutputFormat `yaml:",inline"`
	Indent       string `yaml:"indent"` // e.g. "  "; empty produces compact JSON
}

// ValueConvert configures opt-in string→typed mappings for cell values targeting
// scalar numeric and boolean proto fields. Lookup is case-sensitive, runs after
// constant resolution and before strconv.ParseInt, and only fires for fields whose
// proto kind is BoolKind or one of the numeric Kinds. Has no effect when Enabled
// is false or when proto is disabled (the parser falls back to string verbatim).
type ValueConvert struct {
	Enabled  bool             `yaml:"enabled"`   // master switch; false means maps are ignored entirely
	ToNumber map[string]int64 `yaml:"to_number"` // cell text → int64 for numeric proto fields
	ToBool   map[string]bool  `yaml:"to_bool"`   // cell text → bool for proto bool fields
}

// TransposeSheetConfig configures column-per-record parsing for transposed sheets.
type TransposeSheetConfig struct {
	Mark         string `yaml:"mark"`           // prefix/suffix marking transposed sheets; overrides Sheet.TransposeMark when set
	CommentCols  []int  `yaml:"comment_cols"`   // 1-based column indices to skip; falls back to Sheet.CommentRows when nil
	MetaCol      int    `yaml:"meta_col"`       // 1-based metadata column; falls back to Sheet.MetaRow when zero
	DataColStart int    `yaml:"data_col_start"` // 1-based data start column; falls back to Sheet.DataRowStart when zero
	DataColCount int    `yaml:"data_col_count"` // 0 means unbounded; positive limits data columns; negative is invalid
	SkipRows     []int  `yaml:"skip_rows"`      // 1-based Excel row indices to ignore in transposed columns
}

// ConfigFile represents the YAML configuration that controls how xlsx sheets map to
// proto messages and how output is written.
type ConfigFile struct {
	// Proto configures which .proto files to load and where to resolve imports.
	Proto struct {
		Enabled    bool     `yaml:"enabled"`
		Files      []string `yaml:"files"`       // e.g. ["hero.proto"]
		ImportPath []string `yaml:"import_path"` // like protoc's -I flag
	} `yaml:"proto"`

	// Sheet configures row classification and sheet-to-proto name mapping.
	Sheet struct {
		CommentRows                  []int                `yaml:"comment_rows"`                     // 1-based row indices to skip
		MetaRow                      int                  `yaml:"meta_row"`                         // 1-based row index for metadata/type hints
		DataRowStart                 int                  `yaml:"data_row_start"`                   // 1-based; must be > MetaRow
		TypeSuffix                   string               `yaml:"type_suffix"`                      // e.g. "Sheet" → "Hero" maps to "HeroSheet"
		ListFieldName                string               `yaml:"list_field_name"`                  // e.g. "rows" in `repeated HeroSheetRow rows = 1;`
		ListFieldNameCaseInsensitive bool                 `yaml:"list_field_name_case_insensitive"` // opt-in EqualFold fallback after exact list_field_name lookup
		CellTrimSpace                bool                 `yaml:"cell_trim_space"`                  // opt-in: strip leading/trailing Unicode whitespace from every cell at the read boundary
		RepeatedScalarSeparator      string               `yaml:"repeated_scalar_separator"`        // opt-in; "" disables packed-cell parsing for repeated scalar fields without #N
		RowTypeSuffix                string               `yaml:"row_type_suffix"`                  // e.g. "SheetRow" → "Hero" maps to "HeroSheetRow"
		Transpose                    TransposeSheetConfig `yaml:"transpose"`                        // column-per-record parsing config
		TransposeMark                string               `yaml:"transpose_mark"`                   // legacy prefix/suffix marking transposed sheets (e.g. "~")
		IgnoreMark                   string               `yaml:"ignore_mark"`                      // prefix/suffix marking ignored sheets (e.g. "!")
	} `yaml:"sheet"`

	// Constant configures optional key-value constant loading from xlsx files.
	// Cell values matching [Key] are replaced with the corresponding constant value.
	Constant constant.Config `yaml:"constant"`

	// ValueConvert configures opt-in string→typed mappings for scalar numeric
	// and boolean proto fields. See ValueConvert for semantics.
	ValueConvert ValueConvert `yaml:"value_convert"`

	// Output configures where and how converted data is written.
	Output struct {
		Dir        string           `yaml:"dir"`         // default output directory
		FieldOrder string           `yaml:"field_order"` // "schema" (proto field#) or "source" (xlsx column order)
		RawJSON    JSONOutputFormat `yaml:"raw_json"`    // raw JSON without proto validation
		RawMsgpack OutputFormat     `yaml:"raw_msgpack"` // raw msgpack without proto validation
		JSON       JSONOutputFormat `yaml:"json"`        // proto-validated JSON
		Msgpack    OutputFormat     `yaml:"msgpack"`     // proto-validated msgpack
		PbBytes    OutputFormat     `yaml:"pb_bytes"`    // proto-validated protobuf binary
	} `yaml:"output"`
}

// ConfigFromFile reads and parses a YAML configuration file.
func ConfigFromFile(f string) (*ConfigFile, error) {
	c := &ConfigFile{}
	if bs, err := os.ReadFile(f); err != nil {
		return nil, err
	} else if err = yaml.Unmarshal(bs, c); err != nil {
		return nil, err
	}
	return c, nil
}

// DefaultConfig returns a ConfigFile with proto disabled and only raw_json enabled.
func DefaultConfig() *ConfigFile {
	c := &ConfigFile{}
	c.Proto.Enabled = false
	c.Sheet.CommentRows = []int{1}
	c.Sheet.MetaRow = 2
	c.Sheet.DataRowStart = 3
	c.Sheet.TypeSuffix = "Sheet"
	c.Sheet.ListFieldName = "List"
	c.Sheet.RowTypeSuffix = "SheetRow"
	c.Output.Dir = "."
	c.Output.RawJSON.Enabled = true
	c.Output.RawJSON.Dir = "."
	c.Output.RawJSON.Indent = "  "
	return c
}

// ResolveDir returns the effective output directory for a format.
// Priority: format's own dir > output.dir > "."
func (c *ConfigFile) ResolveDir(formatDir string) string {
	if formatDir != "" {
		return formatDir
	}
	if c.Output.Dir != "" {
		return c.Output.Dir
	}
	return "."
}

// Config combines ConfigFile with a TypeProvider for runtime proto field lookups.
type Config struct {
	*ConfigFile
	tp        TypeProvider   // proto message descriptors for field type resolution
	ConstData *constant.Data // nil when constant loading is disabled
}

// NewConfig creates a runtime Config from a ConfigFile and TypeProvider.
func NewConfig(cfg *ConfigFile, tp TypeProvider) *Config {
	return &Config{
		ConfigFile: cfg,
		tp:         tp,
	}
}

// TypeProvider returns the proto TypeProvider for this Config, or nil when proto is disabled.
func (p *Config) TypeProvider() TypeProvider {
	return p.tp
}

// IsStrField checks whether the leaf field at the dot-separated fieldPath within
// the named proto message is a string type. Returns true for all fields when proto is disabled.
//
// When the named message cannot be found in the loaded proto schema, it reports a
// structured error and returns true so the unknown field is treated as a string.
// This avoids terminating the process from library code; callers that need an error
// should validate the proto message type earlier in the pipeline. An error-returning
// signature is tracked as a follow-up since the sole caller (the row parser closure)
// treats this as a bool.
func (p *Config) IsStrField(typeName, fieldPath string) bool {
	if p.tp == nil {
		return true
	}
	md := p.tp.MessageByName(typeName)
	if md == nil {
		slog.Error("message type not found in proto schema",
			slog.String("type", typeName),
			slog.String("field_path", fieldPath),
		)
		return true
	}
	return IsStrField(md, strings.Split(fieldPath, ".")...)
}

// GetFieldDescriptor returns the proto FieldDescriptor for the leaf field at the
// dot-separated fieldPath, or nil if not resolvable.
func (p *Config) GetFieldDescriptor(typeName, fieldPath string) protoreflect.FieldDescriptor {
	if p.tp == nil {
		return nil
	}
	md := p.tp.MessageByName(typeName)
	if md == nil {
		return nil
	}
	return GetFieldDescriptor(md, strings.Split(fieldPath, ".")...)
}

// FieldOrder returns the configured field ordering, defaulting to "schema" (proto field number order).
func (c *ConfigFile) FieldOrder() string {
	if c.Output.FieldOrder == "" {
		return "schema"
	}
	return c.Output.FieldOrder
}

// IsSourceOrder reports whether output should use xlsx column order.
func (c *ConfigFile) IsSourceOrder() bool {
	return c.FieldOrder() == "source"
}

// EffectiveTransposeMark returns the configured transposed sheet marker.
// The nested sheet.transpose.mark takes precedence over legacy sheet.transpose_mark.
func (c *ConfigFile) EffectiveTransposeMark() string {
	if c.Sheet.Transpose.Mark != "" {
		return c.Sheet.Transpose.Mark
	}
	return c.Sheet.TransposeMark
}

// EffectiveRepeatedScalarSeparator returns the configured packed-cell separator.
func (c *ConfigFile) EffectiveRepeatedScalarSeparator() string {
	return c.Sheet.RepeatedScalarSeparator
}

// EffectiveTransposeCommentCols returns comment columns for transposed sheets.
// A nil sheet.transpose.comment_cols falls back to sheet.comment_rows; an empty
// configured list means no comment columns.
func (c *ConfigFile) EffectiveTransposeCommentCols() []int {
	if c.Sheet.Transpose.CommentCols != nil {
		return c.Sheet.Transpose.CommentCols
	}
	return c.Sheet.CommentRows
}

// EffectiveTransposeMetaCol returns the metadata column for transposed sheets.
func (c *ConfigFile) EffectiveTransposeMetaCol() int {
	if c.Sheet.Transpose.MetaCol != 0 {
		return c.Sheet.Transpose.MetaCol
	}
	return c.Sheet.MetaRow
}

// EffectiveTransposeDataColStart returns the first data column for transposed sheets.
func (c *ConfigFile) EffectiveTransposeDataColStart() int {
	if c.Sheet.Transpose.DataColStart != 0 {
		return c.Sheet.Transpose.DataColStart
	}
	return c.Sheet.DataRowStart
}

// EffectiveTransposeDataColCount returns the configured transposed data column limit.
// Zero means unbounded.
func (c *ConfigFile) EffectiveTransposeDataColCount() int {
	return c.Sheet.Transpose.DataColCount
}

// EffectiveTransposeSkipRows returns configured transposed skip rows as a set of
// 1-based Excel row numbers. Duplicate entries collapse harmlessly.
func (c *ConfigFile) EffectiveTransposeSkipRows() map[int]bool {
	skipRows := make(map[int]bool, len(c.Sheet.Transpose.SkipRows))
	for _, row := range c.Sheet.Transpose.SkipRows {
		skipRows[row] = true
	}
	return skipRows
}

// IsTransposed reports whether sheetName should be parsed column-per-record
// instead of row-per-record.
func (c *ConfigFile) IsTransposed(sheetName string) bool {
	mark := c.EffectiveTransposeMark()
	return mark != "" && (strings.HasPrefix(sheetName, mark) || strings.HasSuffix(sheetName, mark))
}

// IsIgnored reports whether sheetName should be skipped.
func (c *ConfigFile) IsIgnored(sheetName string) bool {
	mark := c.Sheet.IgnoreMark
	return mark != "" && (strings.HasPrefix(sheetName, mark) || strings.HasSuffix(sheetName, mark))
}

// StripTransposeMark removes the leading or trailing effective transpose mark from sheetName.
func (c *ConfigFile) StripTransposeMark(sheetName string) string {
	if !c.IsTransposed(sheetName) {
		return sheetName
	}
	mark := c.EffectiveTransposeMark()
	if strings.HasPrefix(sheetName, mark) {
		return sheetName[len(mark):]
	}
	return sheetName[:len(sheetName)-len(mark)]
}

// IsComment reports whether the row at 0-based index i is a comment row.
// Compares against 1-based config values (i+1).
func (p *Config) IsComment(i int, row []string) bool {
	for _, l := range p.ConfigFile.Sheet.CommentRows {
		if l == i+1 {
			return true
		}
	}
	return false
}

// IsMeta reports whether the row at 0-based index i is the metadata row (compares i+1 against 1-based MetaRow).
func (p *Config) IsMeta(i int, row []string) bool {
	return i+1 == p.ConfigFile.Sheet.MetaRow
}

// IsData reports whether the row at 0-based index i is a data row (i+1 >= DataRowStart).
func (p *Config) IsData(i int, row []string) bool {
	return i+1 >= p.Sheet.DataRowStart
}

// IsTransposeComment reports whether the column at 0-based index i is a comment column.
func (p *Config) IsTransposeComment(i int, col []string) bool {
	for _, l := range p.ConfigFile.EffectiveTransposeCommentCols() {
		if l == i+1 {
			return true
		}
	}
	return false
}

// IsTransposeMeta reports whether the column at 0-based index i is the metadata column.
func (p *Config) IsTransposeMeta(i int, col []string) bool {
	return i+1 == p.ConfigFile.EffectiveTransposeMetaCol()
}

// IsTransposeData reports whether the column at 0-based index i is a data column.
func (p *Config) IsTransposeData(i int, col []string) bool {
	colNum := i + 1
	start := p.ConfigFile.EffectiveTransposeDataColStart()
	if colNum < start {
		return false
	}
	count := p.ConfigFile.EffectiveTransposeDataColCount()
	return count == 0 || colNum < start+count
}

// Validate checks that the configuration is well-formed: data_row_start > meta_row,
// no comment/meta overlap, suffixes and proto files set when proto is enabled,
// and at least one output format enabled.
func (c *ConfigFile) Validate() error {
	if c.Sheet.MetaRow > 0 && c.Sheet.DataRowStart > 0 && c.Sheet.DataRowStart <= c.Sheet.MetaRow {
		return fmt.Errorf("sheet.data_row_start (%d) must be greater than sheet.meta_row (%d)", c.Sheet.DataRowStart, c.Sheet.MetaRow)
	}
	for _, cr := range c.Sheet.CommentRows {
		if cr == c.Sheet.MetaRow {
			return fmt.Errorf("sheet.meta_row (%d) must not overlap with sheet.comment_rows", c.Sheet.MetaRow)
		}
	}
	if c.EffectiveTransposeDataColCount() < 0 {
		return fmt.Errorf("sheet.transpose.data_col_count (%d) must be non-negative", c.EffectiveTransposeDataColCount())
	}
	for _, row := range c.Sheet.Transpose.SkipRows {
		if row <= 0 {
			return fmt.Errorf("sheet.transpose.skip_rows contains non-positive row (%d)", row)
		}
	}
	if c.EffectiveTransposeMark() != "" {
		metaCol := c.EffectiveTransposeMetaCol()
		dataColStart := c.EffectiveTransposeDataColStart()
		if metaCol <= 0 {
			return fmt.Errorf("sheet.transpose.meta_col (%d) must be positive", metaCol)
		}
		if dataColStart <= 0 {
			return fmt.Errorf("sheet.transpose.data_col_start (%d) must be positive", dataColStart)
		}
		if dataColStart <= metaCol {
			return fmt.Errorf("sheet.transpose.data_col_start (%d) must be greater than sheet.transpose.meta_col (%d)", dataColStart, metaCol)
		}
		for _, cc := range c.EffectiveTransposeCommentCols() {
			if cc <= 0 {
				return fmt.Errorf("sheet.transpose.comment_cols contains non-positive column (%d)", cc)
			}
			if cc == metaCol {
				return fmt.Errorf("sheet.transpose.meta_col (%d) must not overlap with sheet.transpose.comment_cols", metaCol)
			}
		}
	}
	// Proto-required validation
	if c.Proto.Enabled {
		if c.Sheet.TypeSuffix == "" {
			return fmt.Errorf("sheet.type_suffix must not be empty when proto is enabled")
		}
		if c.Sheet.RowTypeSuffix == "" {
			return fmt.Errorf("sheet.row_type_suffix must not be empty when proto is enabled")
		}
		if len(c.Proto.Files) == 0 {
			return fmt.Errorf("proto.files must not be empty when proto is enabled")
		}
	}
	// At least one output format must be enabled
	anyEnabled := c.Output.RawJSON.Enabled || c.Output.RawMsgpack.Enabled ||
		c.Output.JSON.Enabled || c.Output.Msgpack.Enabled || c.Output.PbBytes.Enabled
	if !anyEnabled {
		return fmt.Errorf("at least one output format must be enabled")
	}
	return nil
}
