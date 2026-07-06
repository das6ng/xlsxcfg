package main

import (
	"context"
	"fmt"
	"os"

	"github.com/das6ng/xlsxcfg/app"
	"github.com/das6ng/xlsxcfg/flagutil"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var rootCmd = &cobra.Command{
	Use:                "xlsxcfg [flags] [xlsx files...]",
	Short:              "xlsxcfg is a config parser",
	Long:               `A parser that converts xlsx sheets to config data in various formats.`,
	RunE:               run,
	SilenceErrors:      true,
	SilenceUsage:       true,
	FParseErrWhitelist: cobra.FParseErrWhitelist{UnknownFlags: true},
}

var (
	configFile string
	configTmpl bool
)

func init() {
	rootCmd.PersistentFlags().StringVarP(&configFile, "config", "c", defaultConfigFileName, "config file")
	rootCmd.PersistentFlags().BoolVar(&configTmpl, "example-config", false, "export an example config file here")
}

// run executes the CLI command and returns any error to the top-level execution
// path, where it is logged once and followed by a non-zero exit. Fatal exits are
// not performed here so the behavior stays testable and consistent.
func run(cmd *cobra.Command, args []string) error {
	if configTmpl {
		exportExampleConfigFile()
		return nil
	}
	if len(args) == 0 {
		return fmt.Errorf("no xlsx files specified")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if err := flagutil.ApplyOverrides(os.Args[1:], knownFlags(cmd), cfg); err != nil {
		return fmt.Errorf("apply flag overrides failed: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	return app.Run(context.Background(), cfg, args)
}

func knownFlags(cmd *cobra.Command) map[string]bool {
	flags := map[string]bool{}
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		flags["--"+f.Name] = true
		if f.Shorthand != "" {
			flags["-"+f.Shorthand] = true
		}
	})
	return flags
}
