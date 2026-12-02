// Package core options: the resolved configuration passed to every pipeline stage.
package core

import "time"

// Paths holds the output and temporary directories configured with -P.
type Paths struct {
	Home string
	Temp string
}

// Options is the fully resolved set of settings for one mdl invocation.
// Flags, environment variables, config files, and defaults all map here.
type Options struct {
	Verbose       bool
	Quiet         bool
	NoWarnings    bool
	NoColor       bool
	IgnoreErrors  bool
	AbortOnError  bool
	ConfigFile    string
	NoConfig      bool
	NoInteractive bool
	NoUpdateCheck bool

	BatchFile       string
	PlaylistItems   string
	PlaylistStart   int
	PlaylistEnd     int
	MaxDownloads    int
	NoPlaylist      bool
	YesPlaylist     bool
	BreakOnExisting bool
	MatchTitle      string
	RejectTitle     string
	MinDuration     time.Duration
	MaxDuration     time.Duration
	Date            string
	DateBefore      string
	DateAfter       string

	Proxy              string
	SocketTimeout      time.Duration
	SourceAddress      string
	ForceIPv4          bool
	ForceIPv6          bool
	NoCheckCertificate bool
	UserAgent          string
	Referer            string
	AddHeaders         []string
	Retries            int
	FragmentRetries    int
	SleepRequests      float64
	SleepInterval      float64
	MaxSleepInterval   float64

	Username           string
	Password           string
	Netrc              string
	VideoPassword      string
	Cookies            string
	CookiesFromBrowser string
	CookiesSave        string

	Format                 string
	FormatSort             string
	ListFormats            bool
	MergeOutputFormat      string
	PreferFreeFormats      bool
	AllowUnplayableFormats bool
	CheckFormats           bool

	LimitRate                string
	ConcurrentFragments      int
	ConcurrentChunks         int
	ChunkSize                int
	ReadTimeout              time.Duration
	NoContinue               bool
	NoPart                   bool
	SkipUnavailableFragments bool
	KeepFragments            bool
	LiveFromStart            bool

	Output            string
	Paths             Paths
	RestrictFilenames bool
	WindowsFilenames  bool
	TrimFilenames     int
	NoOverwrites      bool
	ForceOverwrites   bool
	AutoNumber        bool
	NoMtime           bool
	DownloadArchive   string
	NoDownloadArchive bool

	WriteSubs         bool
	WriteAutoSubs     bool
	SubLangs          string
	SubFormat         string
	ConvertSubs       string
	EmbedSubs         bool
	WriteThumbnail    bool
	EmbedThumbnail    bool
	ConvertThumbnails string
	WriteInfoJSON     bool
	WriteDescription  bool
	EmbedMetadata     bool
	EmbedChapters     bool

	ExtractAudio   bool
	AudioFormat    string
	AudioQuality   int
	RecodeVideo    string
	KeepVideo      bool
	FFmpegLocation string
	Exec           string
	ExecShell      bool

	Simulate         bool
	SkipDownload     bool
	Print            string
	GetURL           bool
	GetTitle         bool
	GetID            bool
	GetFilename      bool
	JSON             bool
	DumpSingleJSON   bool
	DumpPages        bool
	DebugHTTP        bool
	ProgressTemplate string
	Newline          bool
	ConsoleTitle     bool

	ParallelURLs     int
	AgeLimit         int
	GeoBypassCountry string

	Extractor map[string]map[string]any
}

// DefaultOptions returns the built-in defaults from MEDIA_DL_DESIGN.md §17.
func DefaultOptions() Options {
	return Options{
		Format:              "bv*+ba/b",
		Output:              "%(title)s [%(id)s].%(ext)s",
		Retries:             10,
		FragmentRetries:     5,
		ConcurrentFragments: 4,
		ConcurrentChunks:    1,
		ChunkSize:           10 << 20,
		SocketTimeout:       30 * time.Second,
		ReadTimeout:         30 * time.Second,
		NoOverwrites:        true,
		SubLangs:            "en",
		SubFormat:           "vtt/best",
		AudioFormat:         "mp3",
		AudioQuality:        5,
		MergeOutputFormat:   "",
		Extractor:           make(map[string]map[string]any),
	}
}
