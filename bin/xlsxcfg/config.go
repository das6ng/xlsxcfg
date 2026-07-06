package main

import (
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/das6ng/xlsxcfg"
)

//go:embed xlsxcfg.yaml
var configExampleContent []byte

const defaultConfigFileName = "xlsxcfg.yaml"

// exportExampleConfigFile writes the embedded example config to the current
// directory. Write failures are reported as a structured warning but do not
// terminate the command, preserving the previous non-fatal behavior.
func exportExampleConfigFile() {
	if err := os.WriteFile(defaultConfigFileName, configExampleContent, 0644); err != nil {
		slog.Warn("write example config failed",
			slog.String("path", defaultConfigFileName),
			slog.String("operation", "write_example_config"),
			slog.Any("error", err),
		)
	}
}

// loadConfig reads the config file, falling back to defaults when no file is
// present and -c was not explicitly set. Read errors and explicitly-requested
// missing files are returned to the caller for centralized CLI error handling.
func loadConfig() (*xlsxcfg.ConfigFile, error) {
	_, err := os.Stat(configFile)
	if err == nil {
		cfg, err := xlsxcfg.ConfigFromFile(configFile)
		if err != nil {
			return nil, fmt.Errorf("read config file %q failed: %w", configFile, err)
		}
		return cfg, nil
	}
	if configFlagSet() {
		return nil, fmt.Errorf("config file not found: %s", configFile)
	}
	return xlsxcfg.DefaultConfig(), nil
}

func configFlagSet() bool {
	for _, arg := range os.Args[1:] {
		if arg == "-c" || arg == "--config" || strings.HasPrefix(arg, "-c=") || strings.HasPrefix(arg, "--config=") {
			return true
		}
	}
	return false
}
