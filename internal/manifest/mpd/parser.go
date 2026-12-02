// Package mpd parses MPEG-DASH manifests. It performs no I/O.
package mpd

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mdl/internal/core"
)

type mpdXML struct {
	XMLName  xml.Name    `xml:"MPD"`
	BaseURL  string      `xml:"BaseURL"`
	Duration string      `xml:"mediaPresentationDuration,attr"`
	Periods  []periodXML `xml:"Period"`
}

type periodXML struct {
	BaseURL string   `xml:"BaseURL"`
	Sets    []setXML `xml:"AdaptationSet"`
}

type setXML struct {
	MIME        string          `xml:"mimeType,attr"`
	ContentType string          `xml:"contentType,attr"`
	Codecs      string          `xml:"codecs,attr"`
	Lang        string          `xml:"lang,attr"`
	BaseURL     string          `xml:"BaseURL"`
	Template    *templateXML    `xml:"SegmentTemplate"`
	List        *listXML        `xml:"SegmentList"`
	Protections []protectionXML `xml:"ContentProtection"`
	Reps        []repXML        `xml:"Representation"`
}

type protectionXML struct {
	Scheme string `xml:"schemeIdUri,attr"`
}

type templateXML struct {
	Media       string `xml:"media,attr"`
	Init        string `xml:"initialization,attr"`
	Duration    string `xml:"duration,attr"`
	Timescale   string `xml:"timescale,attr"`
	StartNumber string `xml:"startNumber,attr"`
	Timeline    []sXML `xml:"SegmentTimeline>S"`
}

type sXML struct {
	Time     string `xml:"t,attr"`
	Duration string `xml:"d,attr"`
	Repeat   string `xml:"r,attr"`
}

type listXML struct {
	Init  *segmentURLXML  `xml:"Initialization"`
	Items []segmentURLXML `xml:"SegmentURL"`
}

type segmentURLXML struct {
	Media      string `xml:"media,attr"`
	MediaRange string `xml:"mediaRange,attr"`
}

type repXML struct {
	ID         string       `xml:"id,attr"`
	Bandwidth  string       `xml:"bandwidth,attr"`
	Width      string       `xml:"width,attr"`
	Height     string       `xml:"height,attr"`
	Codecs     string       `xml:"codecs,attr"`
	MIME       string       `xml:"mimeType,attr"`
	FrameRate  string       `xml:"frameRate,attr"`
	SampleRate string       `xml:"audioSamplingRate,attr"`
	Lang       string       `xml:"lang,attr"`
	BaseURL    string       `xml:"BaseURL"`
	Template   *templateXML `xml:"SegmentTemplate"`
	List       *listXML     `xml:"SegmentList"`
}

// Representation is one downloadable DASH stream with resolved segments.
type Representation struct {
	ID         string
	Bandwidth  int
	Width      int
	Height     int
	Codecs     string
	MIME       string
	Language   string
	SampleRate int
	Segments   []core.Segment
}

// MPD is a parsed DASH manifest.
type MPD struct {
	Duration        time.Duration
	Representations []Representation
}

// Parse parses data into an MPD and resolves all segment URLs against baseURL.
func Parse(data []byte, baseURL string) (*MPD, error) {
	var document mpdXML
	if err := xml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("parse MPD: %w", err)
	}
	result := &MPD{Duration: parseDuration(document.Duration)}
	rootBase, err := joinURL(baseURL, document.BaseURL)
	if err != nil {
		return nil, err
	}
	for _, period := range document.Periods {
		periodBase, err := joinURL(rootBase, period.BaseURL)
		if err != nil {
			return nil, err
		}
		for i := range period.Sets {
			set := &period.Sets[i]
			if protected(set.Protections) {
				return nil, core.ErrDRM
			}
			setBase, err := joinURL(periodBase, set.BaseURL)
			if err != nil {
				return nil, err
			}
			for j := range set.Reps {
				rep := &set.Reps[j]
				repBase, err := joinURL(setBase, rep.BaseURL)
				if err != nil {
					return nil, err
				}
				representation, err := buildRepresentation(rep, set, repBase, result.Duration)
				if err != nil {
					return nil, err
				}
				result.Representations = append(result.Representations, representation)
			}
		}
	}
	return result, nil
}

func protected(items []protectionXML) bool {
	for _, item := range items {
		if item.Scheme != "" {
			return true
		}
	}
	return false
}

func buildRepresentation(rep *repXML, set *setXML, base string, duration time.Duration) (Representation, error) {
	result := Representation{
		ID: rep.ID, Codecs: firstNonEmpty(rep.Codecs, set.Codecs),
		MIME:     firstNonEmpty(rep.MIME, set.MIME),
		Language: firstNonEmpty(rep.Lang, set.Lang),
	}
	result.Bandwidth, _ = strconv.Atoi(rep.Bandwidth)
	result.Width, _ = strconv.Atoi(rep.Width)
	result.Height, _ = strconv.Atoi(rep.Height)
	result.SampleRate, _ = strconv.Atoi(rep.SampleRate)
	template, list := rep.Template, rep.List
	if template == nil {
		template = set.Template
	}
	if list == nil {
		list = set.List
	}
	var err error
	switch {
	case template != nil:
		result.Segments, err = segmentsFromTemplate(template, base, duration, rep.ID)
	case list != nil:
		result.Segments, err = segmentsFromList(list, base)
	case rep.BaseURL != "":
		absolute, resolveErr := joinURL(base, rep.BaseURL)
		if resolveErr != nil {
			return result, resolveErr
		}
		result.Segments = []core.Segment{{URL: absolute, Index: 0}}
	default:
		return result, fmt.Errorf("representation %s has no segment addressing", rep.ID)
	}
	return result, err
}

func segmentsFromTemplate(template *templateXML, base string, duration time.Duration, id string) ([]core.Segment, error) {
	timescale := 1
	if template.Timescale != "" {
		timescale, _ = strconv.Atoi(template.Timescale)
	}
	if timescale <= 0 {
		timescale = 1
	}
	start, _ := strconv.Atoi(template.StartNumber)
	if start == 0 {
		start = 1
	}
	segments := []core.Segment{}
	if template.Init != "" {
		initURL, err := joinURL(base, substitute(template.Init, "1", "0", "", id))
		if err != nil {
			return nil, err
		}
		segments = append(segments, core.Segment{URL: initURL, Index: 0, Init: true})
	}
	if len(template.Timeline) > 0 {
		number, timeValue := start, int64(0)
		for _, entry := range template.Timeline {
			if entry.Time != "" {
				timeValue, _ = strconv.ParseInt(entry.Time, 10, 64)
			}
			ticks, _ := strconv.ParseInt(entry.Duration, 10, 64)
			repeat, _ := strconv.Atoi(entry.Repeat)
			if repeat < 0 {
				repeat = 0
			}
			for i := 0; i <= repeat; i++ {
				urlString, err := joinURL(base, substitute(template.Media, strconv.Itoa(number), strconv.FormatInt(timeValue, 10), "", id))
				if err != nil {
					return nil, err
				}
				segments = append(segments, core.Segment{URL: urlString, Duration: float64(ticks) / float64(timescale), Index: number})
				timeValue += ticks
				number++
			}
		}
		return segments, nil
	}
	ticks, _ := strconv.ParseInt(template.Duration, 10, 64)
	if ticks <= 0 || duration <= 0 {
		return segments, nil
	}
	count := int64(duration/time.Second*time.Duration(timescale)) / ticks
	for i := int64(0); i < count; i++ {
		number := start + int(i)
		urlString, err := joinURL(base, substitute(template.Media, strconv.Itoa(number), strconv.FormatInt(i*ticks, 10), "", id))
		if err != nil {
			return nil, err
		}
		segments = append(segments, core.Segment{URL: urlString, Duration: float64(ticks) / float64(timescale), Index: number})
	}
	return segments, nil
}

func segmentsFromList(list *listXML, base string) ([]core.Segment, error) {
	segments := []core.Segment{}
	if list.Init != nil && list.Init.Media != "" {
		initURL, err := joinURL(base, list.Init.Media)
		if err != nil {
			return nil, err
		}
		segments = append(segments, core.Segment{URL: initURL, Index: 0, Init: true})
	}
	for i, item := range list.Items {
		absolute, err := joinURL(base, item.Media)
		if err != nil {
			return nil, err
		}
		segment := core.Segment{URL: absolute, Index: i + 1}
		if item.MediaRange != "" {
			if from, to, ok := strings.Cut(item.MediaRange, "-"); ok {
				offset, _ := strconv.ParseInt(from, 10, 64)
				length, _ := strconv.ParseInt(to, 10, 64)
				segment.ByteRange = &core.ByteRange{Offset: offset, Length: length - offset + 1}
			}
		}
		segments = append(segments, segment)
	}
	return segments, nil
}

func substitute(template, number, timeValue, bandwidth, id string) string {
	result := strings.ReplaceAll(template, "$Number$", number)
	result = strings.ReplaceAll(result, "$Time$", timeValue)
	result = strings.ReplaceAll(result, "$Bandwidth$", bandwidth)
	result = strings.ReplaceAll(result, "$RepresentationID$", id)
	if index := strings.Index(result, "%0"); index >= 0 && index+3 < len(result) {
		width, err := strconv.Atoi(result[index+2 : index+3])
		if err == nil {
			format := fmt.Sprintf("%%0%dd", width)
			parsed, _ := strconv.Atoi(number)
			result = result[:index] + fmt.Sprintf(format, parsed) + result[index+3:]
		}
	}
	return result
}

var isoDurationRe = regexp.MustCompile(`^PT(?:(\d+(?:\.\d+)?)H)?(?:(\d+(?:\.\d+)?)M)?(?:(\d+(?:\.\d+)?)S)?$`)

func parseDuration(value string) time.Duration {
	match := isoDurationRe.FindStringSubmatch(value)
	if match == nil {
		return 0
	}
	hours, _ := strconv.ParseFloat(match[1], 64)
	minutes, _ := strconv.ParseFloat(match[2], 64)
	seconds, _ := strconv.ParseFloat(match[3], 64)
	return time.Duration(hours*float64(time.Hour) + minutes*float64(time.Minute) + seconds*float64(time.Second))
}

func joinURL(base, ref string) (string, error) {
	baseURL, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("invalid base URL %q: %w", base, err)
	}
	refURL, err := url.Parse(ref)
	if err != nil {
		return "", fmt.Errorf("invalid reference %q: %w", ref, err)
	}
	return baseURL.ResolveReference(refURL).String(), nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// Formats converts MPD representations into core formats with resolved segments.
func Formats(m *MPD) []core.Format {
	formats := make([]core.Format, 0, len(m.Representations))
	for _, representation := range m.Representations {
		if len(representation.Segments) == 0 {
			continue
		}
		typ := core.MediaVideoAudio
		if strings.HasPrefix(representation.MIME, "audio") {
			typ = core.MediaAudioOnly
		} else if strings.HasPrefix(representation.MIME, "video") {
			typ = core.MediaVideoOnly
		}
		vcodec, acodec := representation.Codecs, ""
		if typ == core.MediaAudioOnly {
			vcodec, acodec = "none", representation.Codecs
		} else if typ == core.MediaVideoOnly {
			acodec = "none"
		}
		formats = append(formats, core.Format{
			ID: representation.ID, URL: representation.Segments[0].URL, Protocol: core.ProtoDASH,
			Type: typ, Ext: "mp4", VCodec: vcodec, ACodec: acodec,
			Width: representation.Width, Height: representation.Height,
			TBitrate: representation.Bandwidth / 1000, SampleRate: representation.SampleRate,
			Language: representation.Language, Segments: representation.Segments,
		})
	}
	return formats
}
