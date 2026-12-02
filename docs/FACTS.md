# Facts

Machine-readable project facts, updated when facts change (`AGENTS.md` §7.12).

- Go: 1.22+ (built and tested with 1.27.2)
- ffmpeg: any recent build; required only for merge/remux/extraction
- Platforms: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64, windows/arm64
- cgo: disabled (`CGO_ENABLED=0`)
- Protocols: https (single file), hls (m3u8), dash (mpd)
- DRM: unsupported (Widevine, PlayReady, FairPlay, SAMPLE-AES)
- Config: TOML at project/user paths; env prefix `MDL_`
- Data output: stdout; logs and progress: stderr
