// Package core holds the shared data types, errors, and options of mdl.
// It imports no other internal package and performs no I/O.
package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Protocol describes how a Format's bytes are fetched.
type Protocol string

// Supported media fetch protocols.
const (
	ProtoHTTPS Protocol = "https"
	ProtoHLS   Protocol = "hls"
	ProtoDASH  Protocol = "dash"
)

// MediaType describes which streams a format contains.
type MediaType string

// Supported stream layouts.
const (
	MediaVideoAudio MediaType = "av"
	MediaVideoOnly  MediaType = "video"
	MediaAudioOnly  MediaType = "audio"
	MediaImage      MediaType = "image"
)

// ByteRange identifies a byte interval inside a resource (offset inclusive).
type ByteRange struct {
	Offset int64
	Length int64
}

// Segment is one downloadable piece of an HLS or DASH presentation.
type Segment struct {
	URL       string
	Duration  float64
	ByteRange *ByteRange
	Index     int
	Init      bool
}

// Encryption describes the protection applied to a manifest's segments.
// Any Method other than NONE or AES-128 is reported as ErrDRM.
type Encryption struct {
	Method string
	KeyURL string
	IV     []byte
}

// Format is a single downloadable stream or file variant of a MediaInfo.
// The JSON field names are part of the stable --json output contract.
type Format struct {
	ID             string            `json:"format_id"`
	URL            string            `json:"url"`
	Protocol       Protocol          `json:"protocol"`
	Type           MediaType         `json:"type"`
	Ext            string            `json:"ext"`
	VCodec         string            `json:"vcodec,omitempty"`
	ACodec         string            `json:"acodec,omitempty"`
	Width          int               `json:"width,omitempty"`
	Height         int               `json:"height,omitempty"`
	FPS            float64           `json:"fps,omitempty"`
	VBitrate       int               `json:"vbr,omitempty"`
	ABitrate       int               `json:"abr,omitempty"`
	TBitrate       int               `json:"tbr,omitempty"`
	SampleRate     int               `json:"asr,omitempty"`
	Filesize       int64             `json:"filesize,omitempty"`
	FilesizeApprox int64             `json:"filesize_approx,omitempty"`
	Language       string            `json:"language,omitempty"`
	Note           string            `json:"format_note,omitempty"`
	Headers        map[string]string `json:"http_headers,omitempty"`
	Preference     int               `json:"preference,omitempty"`
	Segments       []Segment         `json:"-"`
	Encryption     *Encryption       `json:"-"`
}

// HasVideo reports whether f carries a video stream (including muxed formats).
func (f Format) HasVideo() bool {
	return f.Type == MediaVideoAudio || f.Type == MediaVideoOnly || f.VCodec != "" && f.VCodec != "none"
}

// HasAudio reports whether f carries an audio stream (including muxed formats).
func (f Format) HasAudio() bool {
	return f.Type == MediaVideoAudio || f.Type == MediaAudioOnly || f.ACodec != "" && f.ACodec != "none"
}

// Subtitle is one subtitle track.
type Subtitle struct {
	Lang string `json:"lang"`
	Ext  string `json:"ext"`
	URL  string `json:"url"`
	Name string `json:"name,omitempty"`
	Auto bool   `json:"auto,omitempty"`
}

// Thumbnail is one still image associated with a media item.
type Thumbnail struct {
	URL    string `json:"url"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// MediaInfo is the complete metadata for one playable item.
// Its JSON tags are the stable --json output schema.
type MediaInfo struct {
	ID          string                `json:"id"`
	Extractor   string                `json:"extractor"`
	WebpageURL  string                `json:"webpage_url"`
	Title       string                `json:"title"`
	Description string                `json:"description,omitempty"`
	Uploader    string                `json:"uploader,omitempty"`
	UploaderID  string                `json:"uploader_id,omitempty"`
	UploadDate  string                `json:"upload_date,omitempty"`
	Duration    time.Duration         `json:"duration,omitempty"`
	ViewCount   int64                 `json:"view_count,omitempty"`
	Formats     []Format              `json:"formats"`
	Subtitles   map[string][]Subtitle `json:"subtitles,omitempty"`
	Thumbnails  []Thumbnail           `json:"thumbnails,omitempty"`
	IsLive      bool                  `json:"is_live,omitempty"`
	AgeLimit    int                   `json:"age_limit,omitempty"`
	Extra       map[string]any        `json:"extra,omitempty"`
}

// MarshalJSON serializes Duration as whole seconds so --json stays compatible
// with the seconds-based schema used by the CLI and the `--json` contract.
func (m MediaInfo) MarshalJSON() ([]byte, error) {
	type alias MediaInfo
	return json.Marshal(struct {
		alias
		Duration int64 `json:"duration,omitempty"`
	}{alias(m), int64(m.Duration / time.Second)})
}

// UnmarshalJSON restores Duration from the seconds-based JSON representation.
func (m *MediaInfo) UnmarshalJSON(data []byte) error {
	type alias MediaInfo
	var v struct {
		alias
		Duration int64 `json:"duration,omitempty"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*m = MediaInfo(v.alias)
	m.Duration = time.Duration(v.Duration) * time.Second
	return nil
}

var uploadDateRe = regexp.MustCompile(`^\d{8}$`)

// Validate checks the invariants listed in MEDIA_DL_DESIGN.md §6 and fills in
// a missing title from the ID. It returns a descriptive error on the first
// violation; it never mutates formats.
func (m *MediaInfo) Validate() error {
	if m == nil {
		return fmt.Errorf("nil media info")
	}
	if m.ID == "" {
		return fmt.Errorf("media info has empty id")
	}
	if m.Title == "" {
		m.Title = m.ID
	}
	if len(m.Formats) == 0 {
		if m.IsLive {
			return fmt.Errorf("no formats found for live stream %s", m.ID)
		}
		return fmt.Errorf("no formats found for %s", m.ID)
	}
	if m.UploadDate != "" && !uploadDateRe.MatchString(m.UploadDate) {
		return fmt.Errorf("invalid upload_date %q for %s: want YYYYMMDD", m.UploadDate, m.ID)
	}
	seen := make(map[string]struct{}, len(m.Formats))
	for i := range m.Formats {
		f := &m.Formats[i]
		if f.ID == "" {
			return fmt.Errorf("format %d has empty id", i)
		}
		if _, ok := seen[f.ID]; ok {
			return fmt.Errorf("duplicate format id %q", f.ID)
		}
		seen[f.ID] = struct{}{}
		if err := validateFormatURL(f); err != nil {
			return err
		}
		if err := validateCodecs(f); err != nil {
			return err
		}
	}
	return nil
}

func validateFormatURL(f *Format) error {
	u, err := url.Parse(f.URL)
	if err != nil {
		return fmt.Errorf("format %s has invalid URL %q: %w", f.ID, f.URL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("format %s URL %q is not an absolute http(s) URL", f.ID, f.URL)
	}
	return nil
}

func validateCodecs(f *Format) error {
	switch f.Type {
	case MediaVideoAudio:
		if f.VCodec == "none" || f.ACodec == "none" {
			return fmt.Errorf("muxed format %s must have both video and audio codecs", f.ID)
		}
	case MediaVideoOnly:
		if f.ACodec != "" && f.ACodec != "none" {
			return fmt.Errorf("video-only format %s has an audio codec %q", f.ID, f.ACodec)
		}
	case MediaAudioOnly:
		if f.VCodec != "" && f.VCodec != "none" {
			return fmt.Errorf("audio-only format %s has a video codec %q", f.ID, f.VCodec)
		}
	case MediaImage, "":
	}
	return nil
}

// Result is what an extractor returns: one item or a playlist of items.
type Result struct {
	Single   *MediaInfo
	Playlist *Playlist
}

// Playlist is an ordered list of media items.
type Playlist struct {
	ID      string
	Title   string
	Entries []Entry
}

// Entry is either a ready MediaInfo or a URL that must be routed again.
type Entry struct {
	URL   string
	Info  *MediaInfo
	Index int
}

// HasVideo reports whether e already carries a media item.
func (e Entry) HasVideo() bool { return e.Info != nil }

// String returns a short human-readable description of a protocol.
func (p Protocol) String() string { return strings.ToLower(string(p)) }
