package selector

import (
	"sort"
	"strconv"
	"strings"

	"mdl/internal/core"
)

type sortKey struct {
	name string
	asc  bool
	cap  string
}

func applySort(formats []core.Format, keys string) []core.Format {
	if len(formats) < 2 {
		return formats
	}
	parsed := parseSortKeys(keys)
	for _, key := range parsed {
		if key.cap != "" {
			formats = applyCap(formats, key.name, key.cap)
		}
	}
	sort.SliceStable(formats, func(i, j int) bool {
		for _, key := range parsed {
			if cmp := compareKey(formats[i], formats[j], key.name); cmp != 0 {
				if key.asc {
					return cmp < 0
				}
				return cmp > 0
			}
		}
		return formats[i].ID < formats[j].ID
	})
	return formats
}

func parseSortKeys(keys string) []sortKey {
	if strings.TrimSpace(keys) == "" {
		return []sortKey{
			{name: "preference"}, {name: "video"}, {name: "res"}, {name: "fps"},
			{name: "vcodec"}, {name: "br"}, {name: "acodec"}, {name: "abr"}, {name: "ext"},
		}
	}
	var parsed []sortKey
	for _, token := range strings.Split(keys, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		key := sortKey{}
		if strings.HasPrefix(token, "+") {
			key.asc, token = true, strings.TrimPrefix(token, "+")
		} else if strings.HasPrefix(token, "-") {
			token = strings.TrimPrefix(token, "-")
		}
		if name, cap, ok := strings.Cut(token, ":"); ok {
			key.name, key.cap = name, cap
		} else {
			key.name = token
		}
		parsed = append(parsed, key)
	}
	if len(parsed) == 0 {
		return parseSortKeys("")
	}
	return parsed
}

var codecRanks = map[string]int{
	"av1": 50, "av01": 50, "vp9": 45, "vp09": 45, "h265": 40, "hevc": 40,
	"h264": 35, "avc1": 35, "vp8": 20, "mpeg4": 10, "none": 0, "": 0,
}

func codecRank(codec string) int {
	codec = strings.ToLower(codec)
	for prefix, rank := range codecRanks {
		if prefix != "" && strings.HasPrefix(codec, prefix) {
			return rank
		}
	}
	return 1
}

func compareKey(a, b core.Format, name string) int {
	switch name {
	case "preference":
		return a.Preference - b.Preference
	case "video":
		return boolInt(a.HasVideo()) - boolInt(b.HasVideo())
	case "res":
		return a.Height - b.Height
	case "fps":
		if a.FPS < b.FPS {
			return -1
		}
		if a.FPS > b.FPS {
			return 1
		}
		return 0
	case "vcodec":
		return codecRank(a.VCodec) - codecRank(b.VCodec)
	case "acodec":
		return codecRank(a.ACodec) - codecRank(b.ACodec)
	case "br", "tbr":
		return a.TBitrate - b.TBitrate
	case "abr":
		return a.ABitrate - b.ABitrate
	case "size":
		if a.Filesize+a.FilesizeApprox < b.Filesize+b.FilesizeApprox {
			return -1
		}
		if a.Filesize+a.FilesizeApprox > b.Filesize+b.FilesizeApprox {
			return 1
		}
		return 0
	case "ext":
		return strings.Compare(a.Ext, b.Ext)
	case "id", "format_id":
		return strings.Compare(a.ID, b.ID)
	default:
		return 0
	}
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func applyCap(formats []core.Format, name, value string) []core.Format {
	cap, err := parseSize(value)
	if err != nil {
		return formats
	}
	kept := make([]core.Format, 0, len(formats))
	for _, f := range formats {
		var measured float64
		switch name {
		case "res":
			measured = float64(f.Height)
		case "fps":
			measured = f.FPS
		case "size":
			measured = float64(f.Filesize + f.FilesizeApprox)
		case "br", "tbr":
			measured = float64(f.TBitrate)
		default:
			measured, _ = strconv.ParseFloat(value, 64)
		}
		if measured <= cap {
			kept = append(kept, f)
		}
	}
	return kept
}
