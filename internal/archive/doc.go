// Package archive implements the download archive described in MEDIA_DL_DESIGN.md §19.
// Entries are plain "<extractor> <id>" lines; blank and malformed lines are ignored.
// Non-Windows builds hold an advisory file lock for the lifetime of an Archive.
package archive
