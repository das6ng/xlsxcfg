package constant

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func testConfig(file string) *Config {
	c := &Config{
		Enabled:  true,
		SkipRows: 1,
		Comment:  "#",
		Files:    []string{file},
	}
	c.RefQuote.L = "["
	c.RefQuote.R = "]"
	return c
}

func requireGet(t *testing.T, data *Data, key, want string) {
	t.Helper()
	got, ok := data.Get(key)
	if !ok {
		t.Fatalf("Get(%q) ok = false", key)
	}
	if got != want {
		t.Fatalf("Get(%q) = %q, want %q", key, got, want)
	}
}

func TestLoadCSV(t *testing.T) {
	file := filepath.Join(t.TempDir(), "constants.csv")
	content := strings.Join([]string{
		"key,value",
		"[HeroHP],100",
		"#Comment,ignored",
		"short",
		"[HeroHP],120",
		"[HeroMP],30,ignored extra",
	}, "\n")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := Load(context.Background(), testConfig(file))
	if err != nil {
		t.Fatal(err)
	}

	requireGet(t, data, "[HeroHP]", "120")
	requireGet(t, data, "[HeroMP]", "30")
	if _, ok := data.Get("[#Comment]"); ok {
		t.Fatal("comment row was loaded")
	}
}

func TestLoadCSVParseErrorIncludesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(file, []byte("key,value\n\"unterminated"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Load(context.Background(), testConfig(file))
	if err == nil {
		t.Fatal("expected csv parse error")
	}
	if !strings.Contains(err.Error(), file) {
		t.Fatalf("error %q does not include file %q", err, file)
	}
}

func TestLoadJSONTupleArray(t *testing.T) {
	file := filepath.Join(t.TempDir(), "constants.json")
	content := `[
		["key", "value"],
		["[HeroHP]", "100"],
		["#Comment", "ignored"],
		["[HeroHP]", "120", "ignored extra"],
		["[HeroMP]", "30"]
	]`
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := Load(context.Background(), testConfig(file))
	if err != nil {
		t.Fatal(err)
	}

	requireGet(t, data, "[HeroHP]", "120")
	requireGet(t, data, "[HeroMP]", "30")
	if _, ok := data.Get("[#Comment]"); ok {
		t.Fatal("comment record was loaded")
	}
}

func TestLoadJSONObjectRecords(t *testing.T) {
	file := filepath.Join(t.TempDir(), "constants.json")
	content := `[
		{"key": "header", "value": "ignored"},
		{"key": "[HeroHP]", "value": "100", "extra": "ignored"},
		{"key": "[HeroHP]", "value": "120"}
	]`
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := Load(context.Background(), testConfig(file))
	if err != nil {
		t.Fatal(err)
	}

	requireGet(t, data, "[HeroHP]", "120")
}

func TestLoadJSONErrorsIncludeFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "malformed", content: `[`},
		{name: "object map", content: `{"key":"value"}`},
		{name: "unsupported top-level", content: `"value"`},
		{name: "short tuple", content: `[["key"]]`},
		{name: "tuple key not string", content: `[[1,"value"]]`},
		{name: "tuple value not string", content: `[["key",1]]`},
		{name: "object missing key", content: `[{"value":"value"}]`},
		{name: "object missing value", content: `[{"key":"key"}]`},
		{name: "object key not string", content: `[{"key":1,"value":"value"}]`},
		{name: "object value not string", content: `[{"key":"key","value":1}]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "bad.json")
			if err := os.WriteFile(file, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}

			cfg := testConfig(file)
			cfg.SkipRows = 0
			_, err := Load(context.Background(), cfg)
			if err == nil {
				t.Fatal("expected json error")
			}
			if !strings.Contains(err.Error(), file) {
				t.Fatalf("error %q does not include file %q", err, file)
			}
		})
	}
}

func TestLoadXLSXCompatibility(t *testing.T) {
	file := filepath.Join(t.TempDir(), "constants.xlsx")
	book := excelize.NewFile()
	defer book.Close()

	if err := book.SetSheetRow("Sheet1", "A1", &[]string{"key", "value"}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetSheetRow("Sheet1", "A2", &[]string{"[HeroHP]", "100"}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetSheetRow("Sheet1", "A3", &[]string{"#Comment", "ignored"}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetSheetRow("Sheet1", "A4", &[]string{"short"}); err != nil {
		t.Fatal(err)
	}
	if _, err := book.NewSheet("Second"); err != nil {
		t.Fatal(err)
	}
	if err := book.SetSheetRow("Second", "A1", &[]string{"key", "value"}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetSheetRow("Second", "A2", &[]string{"[HeroHP]", "120"}); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveAs(file); err != nil {
		t.Fatal(err)
	}

	data, err := Load(context.Background(), testConfig(file))
	if err != nil {
		t.Fatal(err)
	}

	requireGet(t, data, "[HeroHP]", "120")
	if _, ok := data.Get("[#Comment]"); ok {
		t.Fatal("comment row was loaded")
	}
}

func TestUnsupportedExtensionErrorNamesFileAndExtension(t *testing.T) {
	file := filepath.Join(t.TempDir(), "constants.txt")
	_, err := Load(context.Background(), testConfig(file))
	if err == nil {
		t.Fatal("expected unsupported extension error")
	}
	if !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), ".txt") {
		t.Fatalf("error %q does not include file %q and extension .txt", err, file)
	}
}
