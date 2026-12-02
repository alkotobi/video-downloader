// Package cli is the composition root: it defines commands and maps flags to Options.
package cli

import (
	"io"
	"os"

	"github.com/spf13/cobra"

	"mdl/internal/core"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// NewRootCommand builds the cobra root command bound to opts. Writers are
// injected so command output can be tested without touching stdout/stderr.
func NewRootCommand(opts *core.Options, out, errOut io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "mdl [flags] URL...",
		Short:         "Download media from websites",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return runDownload(cmd, args, opts, out, errOut)
		},
	}
	root.SetOut(out)
	root.SetErr(errOut)
	bindFlags(root, opts)
	root.AddCommand(newVersionCommand(out))
	return root
}

// Execute runs the CLI with the real process arguments and returns the exit
// code. It resolves configuration (flag > env > config > default) before
// building the command so config-file and environment overrides take effect.
func Execute() int {
	return buildAndRun(os.Args[1:], os.Stdout, os.Stderr)
}
