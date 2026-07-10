// Package constant loads key-value lookup tables from Excel files.
// Other config sheets reference these values at parse time via quoted delimiters (e.g. [SomeKey]).
package constant

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Config holds the YAML configuration for the constant loader.
type Config struct {
	Enabled bool `yaml:"enabled"`
	// SkipRows is the number of leading rows to skip (e.g. 1 to skip a header row).
	SkipRows int `yaml:"skip_rows"`
	// Comment is the prefix that marks a key as a comment line (e.g. "#").
	Comment string `yaml:"comment"`
	// RefQuote defines delimiters wrapping reference keys in cell values (e.g. L="[" R="]").
	RefQuote struct {
		L string `yaml:"l"`
		R string `yaml:"r"`
	} `yaml:"ref_quote"`
	// Files is the list of .xlsx, .csv, or .json paths. Each source expects two columns/fields: key, value.
	Files []string `yaml:"files"`
}

// Data holds loaded key-value constant pairs and provides lookup via Get.
type Data struct {
	config *Config
	data   map[string]string
}

// Load reads all configured constant files and returns key-value pairs. Later files overwrite earlier keys.
func Load(ctx context.Context, c *Config) (data *Data, err error) {
	data = &Data{config: c, data: map[string]string{}}
	if c == nil || !c.Enabled {
		return
	}
	for _, f := range c.Files {
		err = data.loadFile(ctx, f)
		if err != nil {
			return
		}
	}
	return
}

// Get strips RefQuote delimiters from key and looks up the bare key.
func (d *Data) Get(key string) (string, bool) {
	if d == nil || len(d.data) == 0 {
		return "", false
	}
	if d.config.RefQuote.L == "" {
		return "", false
	}
	if !strings.HasPrefix(key, d.config.RefQuote.L) {
		return "", false
	}
	key = strings.TrimPrefix(key, d.config.RefQuote.L)
	key = strings.TrimSuffix(key, d.config.RefQuote.R)
	v, ok := d.data[key]
	return v, ok
}

// Export converts the loaded data into a protobuf ConstantList message.
func (d *Data) Export(_ context.Context) (data *ConstantList) {
	data = &ConstantList{Data: make([]*ConstantEntry, 0, len(d.data))}
	for k, v := range d.data {
		data.Data = append(data.Data, &ConstantEntry{Key: k, Val: v})
	}
	return
}

// ExportJSON returns the loaded data as JSON using the ConstantList message structure.
func (d *Data) ExportJSON(ctx context.Context) (data []byte, err error) {
	obj := d.Export(ctx)
	data, err = json.Marshal(obj)
	return
}

// loadFile reads a single constants file, extracting key-value pairs.
func (d *Data) loadFile(ctx context.Context, file string) error {
	switch ext := strings.ToLower(filepath.Ext(file)); ext {
	case ".xlsx":
		return d.loadXLSX(ctx, file)
	case ".csv":
		return d.loadCSV(ctx, file)
	case ".json":
		return d.loadJSON(ctx, file)
	default:
		return fmt.Errorf("unsupported constant file extension for %q: %q", file, ext)
	}
}

// loadXLSX reads a single xlsx file, extracting key-value pairs from each sheet.
// Keys wrapped in RefQuote delimiters are stripped to bare form for lookup.
func (d *Data) loadXLSX(_ context.Context, file string) error {
	f, err := excelize.OpenFile(file)
	if err != nil {
		return err
	}
	defer f.Close()

	sheets := f.WorkBook.Sheets.Sheet
	for _, sheet := range sheets {
		rows, err := f.Rows(sheet.Name)
		if err != nil {
			return err
		}
		n := 0
		for rows.Next() {
			n++
			if d.shouldSkipRow(n) {
				continue
			}
			cells, err := rows.Columns()
			if err != nil {
				return err
			}
			if len(cells) < 2 {
				continue
			}
			d.insert(cells[0], cells[1])
		}
	}
	return nil
}

func (d *Data) loadCSV(_ context.Context, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	n := 0
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read constant csv %q: %w", file, err)
		}
		n++
		if d.shouldSkipRow(n) {
			continue
		}
		if len(record) < 2 {
			continue
		}
		d.insert(record[0], record[1])
	}
	return nil
}

func (d *Data) loadJSON(_ context.Context, file string) error {
	content, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	var records []json.RawMessage
	if err := json.Unmarshal(content, &records); err != nil {
		return fmt.Errorf("read constant json %q: %w", file, err)
	}

	for i, record := range records {
		if d.shouldSkipRow(i + 1) {
			continue
		}
		key, value, err := parseJSONRecord(record)
		if err != nil {
			return fmt.Errorf("read constant json %q: record %d: %w", file, i+1, err)
		}
		d.insert(key, value)
	}
	return nil
}

func parseJSONRecord(record json.RawMessage) (string, string, error) {
	var tuple []json.RawMessage
	if err := json.Unmarshal(record, &tuple); err == nil {
		if len(tuple) < 2 {
			return "", "", fmt.Errorf("tuple record requires at least 2 elements")
		}
		var key, value string
		if err := json.Unmarshal(tuple[0], &key); err != nil {
			return "", "", fmt.Errorf("tuple key must be a string")
		}
		if err := json.Unmarshal(tuple[1], &value); err != nil {
			return "", "", fmt.Errorf("tuple value must be a string")
		}
		return key, value, nil
	}

	var object map[string]json.RawMessage
	if err := json.Unmarshal(record, &object); err == nil {
		keyRaw, ok := object["key"]
		if !ok {
			return "", "", fmt.Errorf("object record requires key")
		}
		valueRaw, ok := object["value"]
		if !ok {
			return "", "", fmt.Errorf("object record requires value")
		}
		var key, value string
		if err := json.Unmarshal(keyRaw, &key); err != nil {
			return "", "", fmt.Errorf("object key must be a string")
		}
		if err := json.Unmarshal(valueRaw, &value); err != nil {
			return "", "", fmt.Errorf("object value must be a string")
		}
		return key, value, nil
	}

	return "", "", fmt.Errorf("record must be a tuple array or object")
}

func (d *Data) shouldSkipRow(row int) bool {
	return row <= d.config.SkipRows
}

func (d *Data) insert(key, value string) {
	if d.config.Comment != "" && strings.HasPrefix(key, d.config.Comment) {
		return
	}
	if d.config.RefQuote.L != "" {
		key = strings.TrimPrefix(key, d.config.RefQuote.L)
		key = strings.TrimSuffix(key, d.config.RefQuote.R)
	}
	d.data[key] = value
}
