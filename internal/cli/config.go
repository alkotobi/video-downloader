// Configuration resolution for the CLI: precedence flag > env > config > default.
package cli

import (
	"io"
	"os"

	"github.com/spf13/pflag"

	"mdl/internal/config"
	"mdl/internal/core"
)

// envLookup reads environment variables; expansion of ${VAR} references inside
// config values reuses the same lookup, matching the behaviour the CLI promises
// in MEDIA_DL_DESIGN.md §18.
func envLookup() func(string) (string, bool) {
	return os.LookupEnv
}

// preParseConfig extracts only the --config/-c and --no-config flags from args
// so that the right config files can be resolved before the remaining flag
// defaults are established. Unknown and malformed arguments are ignored here;
// the real cobra command validates them later.
func preParseConfig(args []string) *core.Options {
	o := core.DefaultOptions()
	fs := pflag.NewFlagSet("config", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVarP(&o.ConfigFile, "config", "c", o.ConfigFile, "configuration file path")
	fs.BoolVar(&o.NoConfig, "no-config", o.NoConfig, "ignore configuration files")
	_ = fs.Parse(args)
	return &o
}

// resolveConfig loads config files and environment overrides in priority order
// (the returned options have config then env applied over the defaults). When
// probe.NoConfig is set, or no files/env apply, the probe itself is returned;
// on a load error a diagnostic is written to errOut and the probe is returned
// unchanged so the command can still run. Unknown keys are reported on errOut.
func resolveConfig(probe *core.Options, errOut io.Writer, lookup func(string) (string, bool)) *core.Options {
	if probe.NoConfig {
		return probe
	}
	paths := config.DefaultPaths()
	if probe.ConfigFile != "" {
		paths = append([]string{probe.ConfigFile}, paths...)
	}
	resolved, unknown, err := config.Load(paths, lookup)
	if err != nil {
		_, _ = errOut.Write([]byte("config: " + err.Error() + "\n"))
		return probe
	}
	for _, key := range unknown {
		_, _ = errOut.Write([]byte("config: unrecognized key " + key + "\n"))
	}
	if probe.ConfigFile != "" {
		resolved.ConfigFile = probe.ConfigFile
	}
	return resolved
}

// buildAndRun resolves configuration (flag > env > config > default) for the
// real process entrypoint and executes the root command. It is the seam the
// production Execute uses; tests call NewRootCommand directly to stay
// filesystem-free.
func buildAndRun(args []string, out, errOut io.Writer) int {
	probe := preParseConfig(args)
	resolved := resolveConfig(probe, errOut, envLookup())
	cmd := NewRootCommand(resolved, out, errOut)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		_, _ = errOut.Write([]byte("error: " + err.Error() + "\n"))
		return core.ExitCode(err)
	}
	return 0
}
