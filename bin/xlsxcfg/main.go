// Package main is the CLI entry point for xlsxcfg.
package main

import (
	"log/slog"
	"os"
)

func main() {
	setupLogger()
	if err := rootCmd.Execute(); err != nil {
		// One final structured error diagnostic on stderr, then non-zero exit.
		slog.Error("command execution failed",
			slog.String("operation", "execute"),
			slog.Any("error", err),
		)
		os.Exit(1)
	}
}
