// Package yt wraps the yt-dlp command-line tool: it resolves and optionally
// fetches the binary, lists and searches media (including playlists), and
// downloads media while streaming progress. It performs all I/O through a
// resolved yt-dlp executable and never invokes a shell.
package yt

// Item is one browsable media entry: a search result, a channel video, or an
// entry inside a playlist. Fields mirror yt-dlp's flat JSON output
// (`yt-dlp -J --flat-playlist`).
type Item struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	URL           string `json:"url"`
	Thumbnail     string `json:"thumbnail"`
	Duration      int    `json:"duration"` // seconds; 0 when unknown
	Channel       string `json:"channel"`
	Uploader      string `json:"uploader"`
	Description   string `json:"description"`
	IsPlaylist    bool   `json:"isPlaylist"`
	PlaylistTitle string `json:"playlistTitle,omitempty"`
	Entries       int    `json:"entries,omitempty"`
}

// Format is one selectable download format, parsed from a format's entry in the
// full JSON info output (`yt-dlp -J`).
type Format struct {
	ID         string  `json:"id"`
	Ext        string  `json:"ext"`
	Height     int     `json:"height"`
	Width      int     `json:"width"`
	HasVideo   bool    `json:"hasVideo"`
	HasAudio   bool    `json:"hasAudio"`
	Language   string  `json:"language,omitempty"`
	VBR        string  `json:"vbr,omitempty"`
	Note       string  `json:"formatNote,omitempty"`
	Manifest   string  `json:"manifest,omitempty"` // protocol, e.g. "dash", "m3u8"
	VCodec     string  `json:"vCodec,omitempty"`
	ABitrate   float64 `json:"audioBitrate,omitempty"`
	Preferable string  `json:"preference,omitempty"`
}

// DownloadRequest describes a single download job.
type DownloadRequest struct {
	URL       string `json:"url"`
	Format    string `json:"format,omitempty"` // e.g. "bestvideo+bestaudio/best"
	OutDir    string `json:"outDir,omitempty"` // "-" writes to stdout; empty means yt-dlp default
	Overwrite bool   `json:"overwrite"`        // re-download even if present
	// Playlist controls playlist handling: true forces downloading every entry,
	// false forces exactly one item (a single link). Zero value downloads
	// whatever the URL is (one item for a video, the whole list for a playlist).
	Playlist    *bool  `json:"playlist,omitempty"`
	OutTemplate string `json:"outTemplate,omitempty"` // overrides the default -o template
}

// Result is the terminal outcome of a download job.
type Result struct {
	JobID  string `json:"jobId"`
	Status string `json:"status"` // "done" | "error" | "cancelled"
	File   string `json:"file,omitempty"`
	Title  string `json:"title,omitempty"`
	Error  string `json:"error,omitempty"`
}
