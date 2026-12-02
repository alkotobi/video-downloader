package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"mdl/internal/archive"
	"mdl/internal/core"
	"mdl/internal/download"
	"mdl/internal/extractor"
	_ "mdl/internal/extractors"
	"mdl/internal/jsrt"
	"mdl/internal/mux"
	"mdl/internal/selector"
	"mdl/internal/template"
	"mdl/internal/ui"
)

type logSink struct {
	log  *slog.Logger
	done int64
}

func (s *logSink) Start(total int64, label string) {
	s.log.Info("downloading", "format", label, "bytes", total)
}

func (s *logSink) Progress(done int64, speed float64, eta time.Duration) {
	s.done = done
}

func (s *logSink) Finish(err error) {
	if err != nil {
		s.log.Error("download failed", "err", err)
		return
	}
	s.log.Info("download complete", "bytes", s.done)
}

func runDownload(cmd *cobra.Command, args []string, o *core.Options, out, errOut io.Writer) error {
	return runDownloadWith(cmd, args, o, out, errOut, defaultExecRunner{})
}

func runDownloadWith(cmd *cobra.Command, args []string, o *core.Options, out, errOut io.Writer, runner execRunner) error {
	if o.AllowUnplayableFormats {
		return fmt.Errorf("--allow-unplayable-formats is not implemented")
	}
	client, err := buildClient(o)
	if err != nil {
		return err
	}
	logger := ui.NewLogger(ui.ParseLevel(o.Verbose, o.Quiet), false, errOut)
	deps := &extractor.Deps{HTTP: client, Options: o, Log: logger, JS: jsrt.New()}
	urls, err := inputURLs(o, args)
	if err != nil {
		return err
	}
	archive, err := openArchive(o, logger)
	if err != nil {
		return err
	}
	if archive != nil {
		defer closeQuietly(archive, logger)
	}
	ctx := cmd.Context()
	completed := 0
	var failures []error
	for _, raw := range urls {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if o.MaxDownloads > 0 && completed >= o.MaxDownloads {
			break
		}
		existing, err := processURL(ctx, raw, o, deps, out, errOut, archive, runner)
		if err != nil {
			if o.IgnoreErrors {
				failures = append(failures, err)
				logger.Error("item failed", "url", raw, "err", err)
			} else {
				return err
			}
		}
		if existing && o.BreakOnExisting {
			break
		}
		completed++
	}
	if len(failures) > 0 {
		return &core.BatchError{Items: failures}
	}
	return nil
}

func inputURLs(o *core.Options, args []string) ([]string, error) {
	if o.BatchFile == "" {
		return args, nil
	}
	var reader io.Reader
	if o.BatchFile == "-" {
		reader = os.Stdin
	} else {
		file, err := os.Open(o.BatchFile)
		if err != nil {
			return nil, fmt.Errorf("open batch file: %w", err)
		}
		defer file.Close()
		reader = file
	}
	var urls []string
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, ";") {
			urls = append(urls, line)
		}
	}
	return urls, scanner.Err()
}

func processURL(ctx context.Context, raw string, o *core.Options, deps *extractor.Deps, out, errOut io.Writer, archive *archive.Archive, runner execRunner) (bool, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return false, fmt.Errorf("parse URL %q: %w", raw, err)
	}
	site, err := extractor.Route(u)
	if err != nil {
		return false, err
	}
	if describer, ok := site.(extractor.Describer); ok && !o.Quiet {
		fmt.Fprintf(errOut, "[%s] %s\n", site.Name(), describer.Describe())
	}
	result, err := site.Extract(ctx, raw, deps)
	if err != nil {
		return false, err
	}
	if result == nil {
		return false, fmt.Errorf("%s: extractor returned no result", site.Name())
	}
	if result.Playlist != nil {
		for _, entry := range result.Playlist.Entries {
			if entry.Info != nil {
				if existing, err := processInfo(ctx, entry.Info, o, deps, out, errOut, archive, runner); err != nil {
					return false, err
				} else if existing {
					return true, nil
				}
				continue
			}
			if existing, err := processURL(ctx, entry.URL, o, deps, out, errOut, archive, runner); err != nil {
				return false, err
			} else if existing {
				return true, nil
			}
		}
		return false, nil
	}
	if result.Single == nil {
		return false, fmt.Errorf("%s: extractor returned neither media nor playlist", site.Name())
	}
	return processInfo(ctx, result.Single, o, deps, out, errOut, archive, runner)
}

func processInfo(ctx context.Context, info *core.MediaInfo, o *core.Options, deps *extractor.Deps, out, errOut io.Writer, archive *archive.Archive, runner execRunner) (bool, error) {
	if err := info.Validate(); err != nil {
		return false, err
	}
	if o.ListFormats {
		return false, printFormats(out, info)
	}
	if o.JSON || o.DumpSingleJSON {
		return false, json.NewEncoder(out).Encode(info)
	}
	if o.GetTitle {
		fmt.Fprintln(out, info.Title)
	}
	if o.GetID {
		fmt.Fprintln(out, info.ID)
	}
	if o.Print != "" {
		rendered, err := template.Render(o.Print, template.Fields(info, firstFormat(info)))
		if err != nil {
			return false, err
		}
		fmt.Fprintln(out, rendered)
	}
	if o.GetURL {
		for _, f := range info.Formats {
			fmt.Fprintln(out, f.URL)
		}
	}
	if o.SkipDownload || o.Simulate || o.GetTitle || o.GetID || o.GetURL || o.GetFilename || o.Print != "" {
		return false, nil
	}
	if archive != nil && archive.Has(info.Extractor, info.ID) {
		fmt.Fprintf(errOut, "[download] %s has already been recorded in the archive\n", info.Title)
		return true, nil
	}
	selection, err := selector.Select(info, o.Format, o.FormatSort)
	if err != nil {
		return false, err
	}
	var primaryDst string
	for _, group := range selection.Groups {
		if err := downloadGroup(ctx, group, info, o, deps, out, errOut); err != nil {
			return false, err
		}
		if p, e := groupOutputPath(o, info, group); e == nil {
			if primaryDst == "" {
				primaryDst = p
			}
			if o.Exec != "" {
				if err := runner.Run(ctx, o.ExecShell, o.Exec, p); err != nil {
					return false, err
				}
			}
		}
	}
	if err := writeSidecars(ctx, info, o, deps.HTTP, primaryDst); err != nil {
		return false, err
	}
	if archive != nil {
		if err := archive.Add(info.Extractor, info.ID); err != nil {
			return false, err
		}
	}
	return false, nil
}

// groupOutputPath returns the final written path for a download group,
// applying the merge output format when present.
func groupOutputPath(o *core.Options, info *core.MediaInfo, group []core.Format) (string, error) {
	if len(group) == 0 {
		return "", fmt.Errorf("empty group")
	}
	merged := group[0]
	if len(group) > 1 && o.MergeOutputFormat != "" {
		merged.Ext = o.MergeOutputFormat
	}
	return outputPath(o, info, &merged)
}

func firstFormat(info *core.MediaInfo) *core.Format {
	if len(info.Formats) == 0 {
		return nil
	}
	return &info.Formats[0]
}

func downloadGroup(ctx context.Context, group []core.Format, info *core.MediaInfo, o *core.Options, deps *extractor.Deps, out, errOut io.Writer) error {
	return downloadGroupWith(ctx, group, info, o, deps, out, errOut, mux.New(o.FFmpegLocation, nil))
}

func downloadGroupWith(ctx context.Context, group []core.Format, info *core.MediaInfo, o *core.Options, deps *extractor.Deps, out, errOut io.Writer, post mux.PostProcessor) error {
	if len(group) == 0 {
		return nil
	}
	if o.GetFilename {
		for i := range group {
			path, err := outputPath(o, info, &group[i])
			if err != nil {
				return err
			}
			fmt.Fprintln(out, path)
		}
		return nil
	}
	merged := group[0]
	if len(group) > 1 && o.MergeOutputFormat != "" {
		merged.Ext = o.MergeOutputFormat
	}
	dst, err := outputPath(o, info, &merged)
	if err != nil {
		return err
	}
	if exists(dst) && o.NoOverwrites && !o.ForceOverwrites {
		fmt.Fprintf(errOut, "[download] %s has already been downloaded\n", dst)
		return nil
	}
	if o.Simulate {
		fmt.Fprintf(errOut, "[download] would download %s\n", dst)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create output directory for %s: %w", dst, err)
	}
	logger := ui.NewLogger(ui.ParseLevel(o.Verbose, o.Quiet), false, errOut)
	inputs := make([]string, 0, len(group))
	for i := range group {
		f := &group[i]
		target := dst
		if len(group) > 1 {
			id := template.SanitizeFilename(f.ID, template.SanitizeOptions{MaxBytes: o.TrimFilenames})
			target = fmt.Sprintf("%s.%s.part", dst, id)
		}
		if exists(target) && o.NoOverwrites && !o.ForceOverwrites {
			fmt.Fprintf(errOut, "[download] %s has already been downloaded\n", target)
			inputs = append(inputs, target)
			continue
		}
		downloader := download.ForWithWorkers(f.Protocol, deps.HTTP, o.ConcurrentFragments)
		if _, err := downloader.Download(ctx, f, target, &logSink{log: logger}); err != nil {
			return err
		}
		inputs = append(inputs, target)
	}
	if len(inputs) == 0 {
		return fmt.Errorf("no files were downloaded for %s", info.ID)
	}
	if len(inputs) == 1 {
		if inputs[0] != dst {
			if err := os.Rename(inputs[0], dst); err != nil {
				return fmt.Errorf("rename %s to %s: %w", inputs[0], dst, err)
			}
		}
		return nil
	}
	if o.ExtractAudio {
		source := inputs[0]
		if len(inputs) > 1 {
			source = dst + ".merge.tmp"
			if err := post.Merge(ctx, inputs, source); err != nil {
				return err
			}
		}
		if err := post.ExtractAudio(ctx, source, dst, o.AudioFormat, o.AudioQuality); err != nil {
			return err
		}
		if source != inputs[0] && !o.KeepVideo {
			if err := os.Remove(source); err != nil {
				return fmt.Errorf("remove temporary merge %s: %w", source, err)
			}
		}
	} else if err := post.Merge(ctx, inputs, dst); err != nil {
		return err
	}
	if !o.KeepVideo {
		for _, input := range inputs {
			if err := os.Remove(input); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove input %s: %w", input, err)
			}
		}
	}
	return nil
}

func outputPath(o *core.Options, info *core.MediaInfo, f *core.Format) (string, error) {
	rendered, err := template.Render(o.Output, template.Fields(info, f))
	if err != nil {
		return "", err
	}
	absolute := filepath.IsAbs(rendered)
	parts := strings.FieldsFunc(rendered, func(r rune) bool { return r == '/' || r == '\\' })
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		clean = append(clean, template.SanitizeFilename(part, template.SanitizeOptions{
			Windows:   o.WindowsFilenames,
			ASCIIOnly: o.RestrictFilenames,
			MaxBytes:  o.TrimFilenames,
		}))
	}
	if len(clean) == 0 {
		return "", fmt.Errorf("empty output path from template %q", o.Output)
	}
	path := filepath.Join(clean...)
	if absolute {
		path = filepath.Join(string(filepath.Separator), path)
	}
	if !filepath.IsAbs(path) && o.Paths.Home != "" {
		path = filepath.Join(o.Paths.Home, path)
	}
	return path, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
