// Default configuration search paths.
package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// DefaultPaths returns config file candidates in priority order.
// The current-directory mdl.toml comes first; platform user config paths
// follow. Callers should skip paths that do not exist.
func DefaultPaths() []string {
	paths := []string{"mdl.toml"}
	switch runtime.GOOS {
	case "windows":
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			paths = append(paths, filepath.Join(appdata, "mdl", "config.toml"))
		}
	case "darwin":
		if base := userConfigBase(); base != "" {
			paths = append(paths, filepath.Join(base, "mdl", "config.toml"))
		}
		if home := homeDirectory(); home != "" {
			paths = append(paths, filepath.Join(home, "Library", "Application Support", "mdl", "config.toml"))
		}
	default:
		if base := userConfigBase(); base != "" {
			paths = append(paths, filepath.Join(base, "mdl", "config.toml"))
		}
	}
	return paths
}

func userConfigBase() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return xdg
	}
	if home := homeDirectory(); home != "" {
		return filepath.Join(home, ".config")
	}
	return ""
}

func homeDirectory() string {
	if home := os.Getenv("HOME"); home != "" {
		return home
	}
	return os.Getenv("USERPROFILE")
}
