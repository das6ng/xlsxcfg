package main

import (
	"log/slog"
	"os"
)

// setupLogger configures the CLI-owned slog default logger that writes text
// diagnostics to stderr. The CLI owns stderr and the process lifecycle, so
// console diagnostics are configured here rather than inside library packages.
//
// Timestamps are deliberately ENABLED via the default text handler: they add
// useful debugging context and existing CLI tests assert on semantic substrings
// (via assert.Contains) rather than exact output, so the leading time= field
// does not destabilize them.
func setupLogger() {
	handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level:     slog.LevelInfo,
		AddSource: false,
	})
	slog.SetDefault(slog.New(handler))
}
