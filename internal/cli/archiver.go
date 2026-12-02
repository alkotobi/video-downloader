// The download-archive seam used by the CLI to skip already-downloaded items.
package cli

import (
	"log/slog"

	"mdl/internal/archive"
	"mdl/internal/core"
)

// openArchive returns the download archive for o, or nil when archiving is
// disabled or no archive path was configured. It returns an error when the
// archive cannot be opened or locked. The returned archive must be closed.
func openArchive(o *core.Options, log *slog.Logger) (*archive.Archive, error) {
	if o.NoDownloadArchive || o.DownloadArchive == "" {
		return nil, nil
	}
	arch, err := archive.Open(o.DownloadArchive)
	if err != nil {
		return nil, err
	}
	if log != nil {
		log.Debug("opened download archive", "path", o.DownloadArchive)
	}
	return arch, nil
}

// closeQuietly closes a closer, logging any error at debug level.
func closeQuietly(closer interface{ Close() error }, log *slog.Logger) {
	if err := closer.Close(); err != nil && log != nil {
		log.Debug("close archive", "err", err)
	}
}
