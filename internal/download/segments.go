// Package download's segment engine fetches HLS/DASH pieces concurrently and
// writes them to disk in presentation order.
package download

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"mdl/internal/core"
	"mdl/internal/httpx"
)

// SegmentConfig tunes the segmented downloader. Workers bounds parallelism.
type SegmentConfig struct {
	Workers    int
	BufferSize int
}

// SegmentDownloader downloads pre-resolved segments into one file.
type SegmentDownloader struct {
	client *httpx.Client
	cfg    SegmentConfig
}

type segmentResult struct {
	index int
	path  string
	size  int64
	err   error
}

// NewSegments constructs a segment downloader using client and cfg.
func NewSegments(client *httpx.Client, cfg SegmentConfig) *SegmentDownloader {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = copyBufferSize
	}
	return &SegmentDownloader{client: client, cfg: cfg}
}

// Download fetches all f.Segments, decrypts AES-128 HLS pieces when needed,
// concatenates them in order, and atomically renames the result to dst.
func (d *SegmentDownloader) Download(ctx context.Context, f *core.Format, dst string, ev EventSink) (int64, error) {
	if ev == nil {
		ev = NopSink{}
	}
	if f == nil || len(f.Segments) == 0 {
		return 0, fmt.Errorf("download: format %q has no segments", formatID(f))
	}
	key, err := d.segmentKey(ctx, f)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	tempDir, err := os.MkdirTemp(filepath.Dir(dst), ".mdl-segments-")
	if err != nil {
		return 0, fmt.Errorf("create segment directory: %w", err)
	}
	defer os.RemoveAll(tempDir)

	jobs := make(chan int)
	results := make(chan segmentResult, d.cfg.Workers)
	var workers sync.WaitGroup
	for i := 0; i < d.cfg.Workers; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				select {
				case <-ctx.Done():
					results <- segmentResult{index: index, err: ctx.Err()}
					return
				default:
				}
				path, size, fetchErr := d.fetch(ctx, f, index, key, tempDir)
				results <- segmentResult{index: index, path: path, size: size, err: fetchErr}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range f.Segments {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		workers.Wait()
		close(results)
	}()

	ev.Start(-1, f.ID)
	part := dst + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		cancel()
		workers.Wait()
		return 0, fmt.Errorf("open %s: %w", part, err)
	}
	buffer := make([]byte, d.cfg.BufferSize)
	finished := make(map[int]segmentResult)
	var written int64
	for index := 0; index < len(f.Segments); index++ {
		result, ok := receive(results, finished, index)
		if !ok {
			out.Close()
			cancel()
			workers.Wait()
			return written, fmt.Errorf("segment worker stopped before segment %d", index)
		}
		if result.err != nil {
			out.Close()
			cancel()
			workers.Wait()
			return written, fmt.Errorf("segment %d: %w", index, result.err)
		}
		if err := appendFile(out, result.path, buffer); err != nil {
			out.Close()
			cancel()
			workers.Wait()
			return written, fmt.Errorf("append segment %d: %w", index, err)
		}
		if err := os.Remove(result.path); err != nil {
			out.Close()
			cancel()
			workers.Wait()
			return written, fmt.Errorf("remove segment temp file: %w", err)
		}
		written += result.size
		ev.Progress(written, 0, 0)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return written, fmt.Errorf("sync %s: %w", part, err)
	}
	if err := out.Close(); err != nil {
		return written, err
	}
	if err := os.Rename(part, dst); err != nil {
		return written, fmt.Errorf("rename %s to %s: %w", part, dst, err)
	}
	ev.Finish(nil)
	return written, nil
}

func receive(results <-chan segmentResult, pending map[int]segmentResult, want int) (segmentResult, bool) {
	if result, ok := pending[want]; ok {
		delete(pending, want)
		return result, true
	}
	for result := range results {
		if result.err != nil {
			return result, true
		}
		if result.index == want {
			return result, true
		}
		pending[result.index] = result
	}
	return segmentResult{}, false
}

func (d *SegmentDownloader) fetch(ctx context.Context, f *core.Format, index int, key []byte, dir string) (string, int64, error) {
	segment := f.Segments[index]
	options := make([]httpx.ReqOpt, 0, 1)
	if len(f.Headers) > 0 {
		options = append(options, httpx.WithHeaders(f.Headers))
	}
	resp, err := d.client.Stream(ctx, segment.URL, segment.ByteRange, options...)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	path := filepath.Join(dir, fmt.Sprintf("segment-%05d", index))
	file, err := os.Create(path)
	if err != nil {
		return "", 0, fmt.Errorf("create segment file: %w", err)
	}
	buffer := make([]byte, d.cfg.BufferSize)
	written, err := io.CopyBuffer(file, resp.Body, buffer)
	if err != nil {
		file.Close()
		return "", written, fmt.Errorf("read segment %d: %w", index, err)
	}
	if err := file.Close(); err != nil {
		return "", written, err
	}
	if len(key) == 0 || segment.Init {
		return path, written, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", 0, fmt.Errorf("create AES cipher: %w", err)
	}
	iv := f.Encryption.IV
	if len(iv) == 0 {
		iv = sequenceIV(segment.Index)
	}
	if len(iv) != aes.BlockSize || written%aes.BlockSize != 0 {
		return "", 0, fmt.Errorf("segment %d has invalid AES alignment", index)
	}
	plainPath := path + ".dec"
	if err := decryptFile(path, plainPath, block, iv); err != nil {
		return "", 0, err
	}
	if err := os.Remove(path); err != nil {
		return "", 0, err
	}
	info, err := os.Stat(plainPath)
	if err != nil {
		return "", 0, err
	}
	return plainPath, info.Size(), nil
}

func decryptFile(source, destination string, block cipher.Block, iv []byte) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(destination)
	if err != nil {
		return err
	}
	defer out.Close()
	mode := cipher.NewCBCDecrypter(block, iv)
	buffer := make([]byte, 16*1024)
	for {
		n, readErr := io.ReadFull(in, buffer)
		if n > 0 {
			if n%aes.BlockSize != 0 {
				return fmt.Errorf("invalid AES block alignment in segment")
			}
			mode.CryptBlocks(buffer[:n], buffer[:n])
			if _, err := out.Write(buffer[:n]); err != nil {
				return fmt.Errorf("write decrypted segment: %w", err)
			}
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read encrypted segment: %w", readErr)
		}
	}
	info, err := out.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 || info.Size()%aes.BlockSize != 0 {
		return fmt.Errorf("decrypted segment has invalid length %d", info.Size())
	}
	last := make([]byte, 1)
	if _, err := out.ReadAt(last, info.Size()-1); err != nil {
		return err
	}
	padding := int(last[0])
	if padding <= 0 || padding > aes.BlockSize || int64(padding) > info.Size() {
		return fmt.Errorf("invalid PKCS#7 padding in decrypted segment")
	}
	return out.Truncate(info.Size() - int64(padding))
}

func sequenceIV(sequence int) []byte {
	iv := make([]byte, aes.BlockSize)
	binary.BigEndian.PutUint64(iv[aes.BlockSize-8:], uint64(sequence))
	return iv
}

func (d *SegmentDownloader) segmentKey(ctx context.Context, f *core.Format) ([]byte, error) {
	if f.Encryption == nil || stringsEqualFold(f.Encryption.Method, "NONE") || f.Encryption.Method == "" {
		return nil, nil
	}
	if !stringsEqualFold(f.Encryption.Method, "AES-128") {
		return nil, fmt.Errorf("%w: unsupported HLS method %q", core.ErrDRM, f.Encryption.Method)
	}
	if f.Encryption.KeyURL == "" {
		return nil, fmt.Errorf("HLS AES-128 key URL is empty")
	}
	data, err := d.client.GetString(ctx, f.Encryption.KeyURL)
	if err != nil {
		return nil, fmt.Errorf("fetch HLS key: %w", err)
	}
	if len(data) != 16 {
		return nil, fmt.Errorf("HLS key has length %d, want 16", len(data))
	}
	return []byte(data), nil
}

func stringsEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func appendFile(out *os.File, path string, buffer []byte) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.CopyBuffer(out, in, buffer)
	return err
}

func formatID(f *core.Format) string {
	if f == nil {
		return ""
	}
	return f.ID
}

var _ Downloader = (*SegmentDownloader)(nil)
