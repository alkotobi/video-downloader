// Package config resolves mdl settings from TOML files and environment variables.
//
// The parser supports the subset documented in MEDIA_DL_DESIGN.md §18: scalar
// key/value lines, arrays of strings, [paths], [extractor.NAME], comments, and
// ~/$ENV expansion. Keys mirror long flag names with dashes replaced by
// underscores. Load applies defaults, later config files, earlier config
// files, then MDL_<UPPER_SNAKE> environment variables supplied by the caller.
// Unknown keys are returned for the caller to report as warnings.
package config
