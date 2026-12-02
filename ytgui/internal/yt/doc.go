// Package yt wraps the yt-dlp command-line tool to browse, search, and download
// media from sites yt-dlp supports (primarily YouTube).
//
// The package never runs a shell: it always invokes the resolved yt-dlp
// executable as an argument vector with the target URL guarded by a
// "--" separator. Browsing and searching use yt-dlp's flat JSON output
// (`-J --flat-playlist`), so no site-specific parsing lives here — that is
// yt-dlp's job, and extractors ship with it.
//
// Downloads run in the background: Download returns a Job handle immediately and
// streams Progress emissions through a caller-supplied sink, which the bridge
// relays to the UI. A cancelled context kills the whole process group so
// yt-dlp and any child it spawns (ffmpeg) do not leak.
package yt
