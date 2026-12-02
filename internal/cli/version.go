package cli

import (
	"fmt"
	"io"
	"os/exec"
	"runtime"

	"github.com/spf13/cobra"
)

func newVersionCommand(out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version and build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ffmpeg := "not found"
			if _, err := exec.LookPath("ffmpeg"); err == nil {
				ffmpeg = "found"
			}
			_, err := fmt.Fprintf(out, "mdl %s\ncommit: %s\nbuilt: %s\ngo: %s\nffmpeg: %s\n",
				version, commit, date, runtime.Version(), ffmpeg)
			return err
		},
	}
}
