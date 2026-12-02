// Package m3u8 parses HLS playlists (RFC 8216). It performs no I/O.
package m3u8

import (
	"bufio"
	"bytes"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"mdl/internal/core"
)

// Variant is one stream in a master playlist.
type Variant struct {
	URI              string
	Bandwidth        int
	AverageBandwidth int
	Width            int
	Height           int
	Codecs           string
	FrameRate        float64
	Audio            string
	Subtitles        string
}

// Media is one rendition declared by EXT-X-MEDIA.
type Media struct {
	Type       string
	GroupID    string
	Name       string
	Language   string
	URI        string
	Default    bool
	AutoSelect bool
}

// Map is the init segment declared by EXT-X-MAP.
type Map struct {
	URI       string
	ByteRange *core.ByteRange
}

// Playlist is a parsed HLS playlist, either a master or a media playlist.
type Playlist struct {
	Version        int
	TargetDuration float64
	MediaSequence  int
	Variants       []Variant
	Media          []Media
	Segments       []core.Segment
	Keys           []KeyInfo
	Map            *Map
	Encryption     *core.Encryption
	IsLive         bool
}

// KeyInfo is one EXT-X-KEY declaration (kept for future multi-key streams).
type KeyInfo struct {
	Method string
	URI    string
	IV     []byte
}

// Parse parses data into a playlist and resolves relative URIs against baseURL.
func Parse(data []byte, baseURL string) (*Playlist, error) {
	pl := &Playlist{MediaSequence: 0, IsLive: true}
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	var nextDuration float64
	var nextRange *core.ByteRange
	var pending *Variant
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#EXT-X-ENDLIST") {
			pl.IsLive = false
			continue
		}
		if !strings.HasPrefix(line, "#") {
			resolved, err := resolve(baseURL, line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNumber, err)
			}
			if pending != nil {
				pending.URI = resolved
				pl.Variants = append(pl.Variants, *pending)
				pending = nil
				continue
			}
			pl.Segments = append(pl.Segments, core.Segment{
				URL: resolved, Duration: nextDuration, ByteRange: nextRange,
				Index: pl.MediaSequence + len(pl.Segments),
			})
			nextDuration, nextRange = 0, nil
			continue
		}
		tag, value, _ := strings.Cut(line, ":")
		if err := applyTag(pl, tag, value, baseURL, &nextDuration, &nextRange, &pending); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNumber, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read playlist: %w", err)
	}
	if pl.Encryption == nil && len(pl.Keys) > 0 {
		pl.Encryption = &core.Encryption{Method: pl.Keys[0].Method, KeyURL: pl.Keys[0].URI, IV: pl.Keys[0].IV}
	}
	return pl, nil
}

func applyTag(pl *Playlist, tag, value, base string, duration *float64, byteRange **core.ByteRange, pending **Variant) error {
	attrs := parseAttributes(value)
	switch tag {
	case "#EXT-X-VERSION":
		pl.Version, _ = strconv.Atoi(value)
	case "#EXT-X-TARGETDURATION":
		pl.TargetDuration, _ = strconv.ParseFloat(value, 64)
	case "#EXT-X-MEDIA-SEQUENCE":
		pl.MediaSequence, _ = strconv.Atoi(value)
	case "#EXTINF":
		if comma := strings.IndexByte(value, ','); comma >= 0 {
			value = value[:comma]
		}
		*duration, _ = strconv.ParseFloat(value, 64)
	case "#EXT-X-BYTERANGE":
		length, offset, hasOffset := strings.Cut(value, "@")
		size, err := strconv.ParseInt(length, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid BYTERANGE %q: %w", value, err)
		}
		rangeValue := &core.ByteRange{Length: size}
		if hasOffset {
			rangeValue.Offset, _ = strconv.ParseInt(offset, 10, 64)
		} else if len(pl.Segments) > 0 {
			previous := pl.Segments[len(pl.Segments)-1].ByteRange
			if previous != nil {
				rangeValue.Offset = previous.Offset + previous.Length
			}
		}
		*byteRange = rangeValue
	case "#EXT-X-MAP":
		uri, err := resolve(base, removeQuotes(attrs["URI"]))
		if err != nil {
			return err
		}
		pl.Map = &Map{URI: uri}
		if value := attrs["BYTERANGE"]; value != "" {
			length, offset, hasOffset := strings.Cut(value, "@")
			size, _ := strconv.ParseInt(length, 10, 64)
			pl.Map.ByteRange = &core.ByteRange{Length: size}
			if hasOffset {
				pl.Map.ByteRange.Offset, _ = strconv.ParseInt(offset, 10, 64)
			}
		}
		pl.Segments = append(pl.Segments, core.Segment{URL: uri, Init: true, ByteRange: pl.Map.ByteRange})
	case "#EXT-X-KEY":
		key := KeyInfo{Method: attrs["METHOD"], URI: attrs["URI"]}
		if hex := attrs["IV"]; strings.HasPrefix(hex, "0x") {
			key.IV = decodeHex(hex[2:])
		}
		pl.Keys = append(pl.Keys, key)
		if pl.Encryption == nil {
			resolved, err := resolve(base, key.URI)
			if err != nil {
				return err
			}
			pl.Encryption = &core.Encryption{Method: key.Method, KeyURL: resolved, IV: key.IV}
		}
	case "#EXT-X-MEDIA":
		uri, _ := resolve(base, removeQuotes(attrs["URI"]))
		pl.Media = append(pl.Media, Media{
			Type: attrs["TYPE"], GroupID: attrs["GROUP-ID"], Name: attrs["NAME"],
			Language: attrs["LANGUAGE"], URI: uri,
			Default:    strings.EqualFold(attrs["DEFAULT"], "YES"),
			AutoSelect: strings.EqualFold(attrs["AUTOSELECT"], "YES"),
		})
	case "#EXT-X-STREAM-INF":
		variant := &Variant{
			Codecs: attrs["CODECS"], Audio: attrs["AUDIO"], Subtitles: attrs["SUBTITLES"],
		}
		variant.Bandwidth, _ = strconv.Atoi(attrs["BANDWIDTH"])
		variant.AverageBandwidth, _ = strconv.Atoi(attrs["AVERAGE-BANDWIDTH"])
		variant.FrameRate, _ = strconv.ParseFloat(attrs["FRAME-RATE"], 64)
		if resolution := attrs["RESOLUTION"]; resolution != "" {
			if width, height, ok := strings.Cut(resolution, "x"); ok {
				variant.Width, _ = strconv.Atoi(width)
				variant.Height, _ = strconv.Atoi(height)
			}
		}
		*pending = variant
	}
	return nil
}

func parseAttributes(value string) map[string]string {
	attributes := make(map[string]string)
	runes := []rune(value)
	inQuote := false
	start := 0
	for i, r := range runes {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ',' && !inQuote:
			parseAttribute(strings.TrimSpace(string(runes[start:i])), attributes)
			start = i + 1
		}
	}
	parseAttribute(strings.TrimSpace(string(runes[start:])), attributes)
	return attributes
}

func parseAttribute(part string, out map[string]string) {
	key, value, ok := strings.Cut(part, "=")
	if !ok {
		return
	}
	out[strings.TrimSpace(key)] = removeQuotes(strings.TrimSpace(value))
}

func removeQuotes(value string) string {
	return strings.Trim(value, `"`)
}

func resolve(base, ref string) (string, error) {
	baseURL, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("invalid base URL %q: %w", base, err)
	}
	refURL, err := url.Parse(removeQuotes(ref))
	if err != nil {
		return "", fmt.Errorf("invalid URI %q: %w", ref, err)
	}
	return baseURL.ResolveReference(refURL).String(), nil
}

func decodeHex(value string) []byte {
	result := make([]byte, len(value)/2)
	for i := range result {
		high, err1 := strconv.ParseUint(value[i*2:i*2+1], 16, 4)
		low, err2 := strconv.ParseUint(value[i*2+1:i*2+2], 16, 4)
		if err1 != nil || err2 != nil {
			return nil
		}
		result[i] = byte(high<<4 | low)
	}
	return result
}

// Formats converts master-playlist variants into core formats.
func Formats(pl *Playlist) []core.Format {
	formats := make([]core.Format, 0, len(pl.Variants)+len(pl.Media))
	for i, variant := range pl.Variants {
		vcodec, acodec := splitCodecs(variant.Codecs)
		typ := core.MediaVideoAudio
		if variant.Audio != "" && hasRendition(pl, "AUDIO", variant.Audio) {
			typ = core.MediaVideoOnly
			acodec = "none"
		}
		formats = append(formats, core.Format{
			ID: fmt.Sprintf("hls-%d", i+1), URL: variant.URI, Protocol: core.ProtoHLS,
			Type: typ, Ext: "mp4", Width: variant.Width, Height: variant.Height,
			FPS: variant.FrameRate, TBitrate: variant.Bandwidth / 1000,
			VCodec: vcodec, ACodec: acodec,
		})
	}
	emitted := make(map[string]bool)
	for _, media := range pl.Media {
		if media.Type != "AUDIO" || media.URI == "" || emitted[media.URI] {
			continue
		}
		emitted[media.URI] = true
		formats = append(formats, core.Format{
			ID: "audio-" + media.Language, URL: media.URI, Protocol: core.ProtoHLS,
			Type: core.MediaAudioOnly, Ext: "mp4", Language: media.Language, ACodec: "mp4a",
		})
	}
	return formats
}

func hasRendition(pl *Playlist, typ, group string) bool {
	for _, media := range pl.Media {
		if media.Type == typ && media.GroupID == group {
			return true
		}
	}
	return false
}

func splitCodecs(codecs string) (string, string) {
	parts := strings.Split(codecs, ",")
	video, audio := "", ""
	for _, codec := range parts {
		if strings.HasPrefix(codec, "avc") || strings.HasPrefix(codec, "hvc") ||
			strings.HasPrefix(codec, "hev") || strings.HasPrefix(codec, "vp") || strings.HasPrefix(codec, "av01") {
			video = codec
		} else if strings.HasPrefix(codec, "mp4a") || strings.HasPrefix(codec, "opus") || strings.HasPrefix(codec, "ac-") {
			audio = codec
		}
	}
	return video, audio
}
