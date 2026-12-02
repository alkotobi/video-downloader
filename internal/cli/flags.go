package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"mdl/internal/core"
)

func bindFlags(cmd *cobra.Command, o *core.Options) {
	f := cmd.Flags()
	var paths []string
	f.BoolVarP(&o.Verbose, "verbose", "v", o.Verbose, "print debug information")
	f.BoolVarP(&o.Quiet, "quiet", "q", o.Quiet, "suppress non-error output")
	f.BoolVar(&o.NoWarnings, "no-warnings", o.NoWarnings, "suppress warnings")
	f.BoolVar(&o.NoColor, "no-color", o.NoColor, "disable colors")
	f.BoolVarP(&o.IgnoreErrors, "ignore-errors", "i", o.IgnoreErrors, "continue on errors in batches")
	f.BoolVar(&o.AbortOnError, "abort-on-error", o.AbortOnError, "stop at the first error")
	f.StringVarP(&o.ConfigFile, "config", "c", o.ConfigFile, "configuration file path")
	f.BoolVar(&o.NoConfig, "no-config", o.NoConfig, "ignore configuration files")
	f.BoolVar(&o.NoInteractive, "no-interactive", o.NoInteractive, "never prompt")
	f.BoolVar(&o.NoUpdateCheck, "no-update-check", o.NoUpdateCheck, "disable update notices")

	f.StringVarP(&o.BatchFile, "batch-file", "a", o.BatchFile, "file containing URLs")
	f.StringVar(&o.PlaylistItems, "playlist-items", o.PlaylistItems, "playlist item selection")
	f.IntVar(&o.PlaylistStart, "playlist-start", o.PlaylistStart, "first playlist item")
	f.IntVar(&o.PlaylistEnd, "playlist-end", o.PlaylistEnd, "last playlist item")
	f.IntVar(&o.MaxDownloads, "max-downloads", o.MaxDownloads, "maximum number of items")
	f.BoolVar(&o.NoPlaylist, "no-playlist", o.NoPlaylist, "download only the video URL")
	f.BoolVar(&o.YesPlaylist, "yes-playlist", o.YesPlaylist, "always treat URL as a playlist")
	f.BoolVar(&o.BreakOnExisting, "break-on-existing", o.BreakOnExisting, "stop at already-downloaded items")
	f.StringVar(&o.MatchTitle, "match-title", o.MatchTitle, "only download matching titles")
	f.StringVar(&o.RejectTitle, "reject-title", o.RejectTitle, "skip matching titles")
	f.DurationVar(&o.MinDuration, "min-duration", o.MinDuration, "skip shorter items")
	f.DurationVar(&o.MaxDuration, "max-duration", o.MaxDuration, "skip longer items")

	f.StringVar(&o.Proxy, "proxy", o.Proxy, "HTTP/SOCKS proxy URL")
	f.DurationVar(&o.SocketTimeout, "socket-timeout", o.SocketTimeout, "socket timeout")
	f.StringVar(&o.SourceAddress, "source-address", o.SourceAddress, "local source address")
	f.BoolVarP(&o.ForceIPv4, "force-ipv4", "4", o.ForceIPv4, "use IPv4 only")
	f.BoolVarP(&o.ForceIPv6, "force-ipv6", "6", o.ForceIPv6, "use IPv6 only")
	f.BoolVar(&o.NoCheckCertificate, "no-check-certificate", o.NoCheckCertificate, "skip TLS verification")
	f.StringVar(&o.UserAgent, "user-agent", o.UserAgent, "User-Agent header")
	f.StringVar(&o.Referer, "referer", o.Referer, "Referer header")
	f.StringArrayVar(&o.AddHeaders, "add-header", o.AddHeaders, "additional header (repeatable)")
	f.IntVar(&o.Retries, "retries", o.Retries, "number of retries (or infinite)")
	f.IntVar(&o.FragmentRetries, "fragment-retries", o.FragmentRetries, "segment retries")
	f.Float64Var(&o.SleepRequests, "sleep-requests", o.SleepRequests, "seconds between requests")
	f.Float64Var(&o.SleepInterval, "sleep-interval", o.SleepInterval, "seconds between downloads")
	f.Float64Var(&o.MaxSleepInterval, "max-sleep-interval", o.MaxSleepInterval, "maximum randomized sleep")

	f.StringVarP(&o.Username, "username", "u", o.Username, "login username")
	f.StringVarP(&o.Password, "password", "p", o.Password, "login password")
	f.StringVar(&o.Netrc, "netrc", o.Netrc, "use .netrc credentials")
	f.StringVar(&o.VideoPassword, "video-password", o.VideoPassword, "video password")
	f.StringVar(&o.Cookies, "cookies", o.Cookies, "Netscape cookie file")
	f.StringVar(&o.CookiesFromBrowser, "cookies-from-browser", o.CookiesFromBrowser, "import cookies from browser")
	f.StringVar(&o.CookiesSave, "cookies-save", o.CookiesSave, "save cookies on exit")

	f.StringVarP(&o.Format, "format", "f", o.Format, "format expression")
	f.StringVarP(&o.FormatSort, "format-sort", "S", o.FormatSort, "format sort keys")
	f.BoolVarP(&o.ListFormats, "list-formats", "F", o.ListFormats, "list formats and exit")
	f.StringVar(&o.MergeOutputFormat, "merge-output-format", o.MergeOutputFormat, "container for merged streams")
	f.BoolVar(&o.PreferFreeFormats, "prefer-free-formats", o.PreferFreeFormats, "prefer open codecs")
	f.BoolVar(&o.AllowUnplayableFormats, "allow-unplayable-formats", o.AllowUnplayableFormats, "rejected in v1")
	f.BoolVar(&o.CheckFormats, "check-formats", o.CheckFormats, "probe formats before choosing")

	f.StringVarP(&o.LimitRate, "limit-rate", "r", o.LimitRate, "bandwidth limit, e.g. 2M")
	f.IntVar(&o.ConcurrentFragments, "concurrent-fragments", o.ConcurrentFragments, "parallel segments")
	f.IntVar(&o.ConcurrentChunks, "concurrent-chunks", o.ConcurrentChunks, "parallel byte-range chunks")
	f.IntVar(&o.ChunkSize, "chunk-size", o.ChunkSize, "chunk size in bytes")
	f.DurationVar(&o.ReadTimeout, "read-timeout", o.ReadTimeout, "stall timeout")
	f.BoolVar(&o.NoContinue, "no-continue", o.NoContinue, "do not resume partial files")
	f.BoolVar(&o.NoPart, "no-part", o.NoPart, "write directly to final name")
	f.BoolVar(&o.SkipUnavailableFragments, "skip-unavailable-fragments", o.SkipUnavailableFragments, "skip missing segments")
	f.BoolVar(&o.KeepFragments, "keep-fragments", o.KeepFragments, "keep downloaded segments")
	f.BoolVar(&o.LiveFromStart, "live-from-start", o.LiveFromStart, "record live stream from start")

	f.StringVarP(&o.Output, "output", "o", o.Output, "output filename template")
	f.BoolVar(&o.RestrictFilenames, "restrict-filenames", o.RestrictFilenames, "ASCII-only filenames")
	f.BoolVar(&o.WindowsFilenames, "windows-filenames", o.WindowsFilenames, "Windows-safe filenames")
	f.IntVar(&o.TrimFilenames, "trim-filenames", o.TrimFilenames, "maximum filename length")
	f.BoolVar(&o.NoOverwrites, "no-overwrites", o.NoOverwrites, "never overwrite files")
	f.BoolVar(&o.ForceOverwrites, "force-overwrites", o.ForceOverwrites, "always overwrite files")
	f.BoolVar(&o.AutoNumber, "auto-number", o.AutoNumber, "number duplicate filenames")
	f.BoolVar(&o.NoMtime, "no-mtime", o.NoMtime, "do not set mtime from upload date")
	f.StringVar(&o.DownloadArchive, "download-archive", o.DownloadArchive, "archive file")
	f.BoolVar(&o.NoDownloadArchive, "no-download-archive", o.NoDownloadArchive, "disable archive")

	f.BoolVar(&o.WriteSubs, "write-subs", o.WriteSubs, "download subtitles")
	f.BoolVar(&o.WriteAutoSubs, "write-auto-subs", o.WriteAutoSubs, "download auto-generated subtitles")
	f.StringVar(&o.SubLangs, "sub-langs", o.SubLangs, "subtitle languages")
	f.StringVar(&o.SubFormat, "sub-format", o.SubFormat, "subtitle format preference")
	f.StringVar(&o.ConvertSubs, "convert-subs", o.ConvertSubs, "convert subtitles")
	f.BoolVar(&o.EmbedSubs, "embed-subs", o.EmbedSubs, "embed subtitles in media")
	f.BoolVar(&o.WriteThumbnail, "write-thumbnail", o.WriteThumbnail, "download thumbnail")
	f.BoolVar(&o.EmbedThumbnail, "embed-thumbnail", o.EmbedThumbnail, "embed thumbnail in media")
	f.StringVar(&o.ConvertThumbnails, "convert-thumbnails", o.ConvertThumbnails, "convert thumbnail format")
	f.BoolVar(&o.WriteInfoJSON, "write-info-json", o.WriteInfoJSON, "write metadata JSON")
	f.BoolVar(&o.WriteDescription, "write-description", o.WriteDescription, "write description file")
	f.BoolVar(&o.EmbedMetadata, "embed-metadata", o.EmbedMetadata, "embed metadata")
	f.BoolVar(&o.EmbedChapters, "embed-chapters", o.EmbedChapters, "embed chapters")

	f.BoolVarP(&o.ExtractAudio, "extract-audio", "x", o.ExtractAudio, "extract audio only")
	f.StringVar(&o.AudioFormat, "audio-format", o.AudioFormat, "audio output format")
	f.IntVar(&o.AudioQuality, "audio-quality", o.AudioQuality, "audio quality")
	f.StringVar(&o.RecodeVideo, "recode-video", o.RecodeVideo, "re-encode video")
	f.BoolVarP(&o.KeepVideo, "keep-video", "k", o.KeepVideo, "keep original video after post-processing")
	f.StringVar(&o.FFmpegLocation, "ffmpeg-location", o.FFmpegLocation, "ffmpeg executable path")
	f.StringVar(&o.Exec, "exec", o.Exec, "run command after download")
	f.BoolVar(&o.ExecShell, "exec-shell", o.ExecShell, "run --exec via shell")

	f.BoolVarP(&o.Simulate, "simulate", "s", o.Simulate, "simulate without downloading")
	f.BoolVar(&o.SkipDownload, "skip-download", o.SkipDownload, "extract metadata only")
	f.StringVar(&o.Print, "print", o.Print, "print a template per item")
	f.BoolVarP(&o.GetURL, "get-url", "g", o.GetURL, "print final media URLs")
	f.BoolVarP(&o.GetTitle, "get-title", "e", o.GetTitle, "print titles")
	f.BoolVar(&o.GetID, "get-id", o.GetID, "print IDs")
	f.BoolVar(&o.GetFilename, "get-filename", o.GetFilename, "print output filenames")
	f.BoolVarP(&o.JSON, "json", "j", o.JSON, "print JSON per item")
	f.BoolVarP(&o.DumpSingleJSON, "dump-single-json", "J", o.DumpSingleJSON, "print one JSON object")
	f.BoolVar(&o.DumpPages, "dump-pages", o.DumpPages, "save raw responses for fixtures")
	f.BoolVar(&o.DebugHTTP, "debug-http", o.DebugHTTP, "log HTTP requests with redaction")
	f.StringVar(&o.ProgressTemplate, "progress-template", o.ProgressTemplate, "progress line template")
	f.BoolVar(&o.Newline, "newline", o.Newline, "one progress line per update")
	f.BoolVar(&o.ConsoleTitle, "console-title", o.ConsoleTitle, "update console title")

	f.IntVar(&o.ParallelURLs, "parallel-urls", o.ParallelURLs, "concurrent URL pipelines")
	f.IntVar(&o.AgeLimit, "age-limit", o.AgeLimit, "skip content above this age")
	f.StringVar(&o.GeoBypassCountry, "geo-bypass-country", o.GeoBypassCountry, "country code for geo bypass")
	f.StringArrayVar(&paths, "paths", nil, "path override, e.g. home:~/Videos")
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		return applyPaths(o, paths)
	}
}

func applyPaths(o *core.Options, values []string) error {
	for _, value := range values {
		kind, path, ok := strings.Cut(value, ":")
		if !ok {
			return fmt.Errorf("invalid -P value %q: want TYPE:PATH", value)
		}
		switch kind {
		case "home":
			o.Paths.Home = path
		case "temp":
			o.Paths.Temp = path
		default:
			return fmt.Errorf("unknown path type %q", kind)
		}
	}
	return nil
}
