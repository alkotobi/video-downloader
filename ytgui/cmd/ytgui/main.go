// Command ytgui is a native desktop GUI for downloading YouTube media with
// yt-dlp. The Go backend wraps yt-dlp as a child process; the UI is a native
// webview served from an embedded loopback HTTP server.
//
// The window must own the main OS thread for the process lifetime, and Go does
// not run deferred cleanup on SIGTERM, so signal teardown is handled by an
// explicit watcher below.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	nativeview "github.com/GroupMerhab/nativeView/bindings/go"

	"ytgui/internal/bridge"
	"ytgui/internal/config"
	"ytgui/internal/history"
	"ytgui/internal/uiserver"
	"ytgui/internal/yt"
	"ytgui/static"
)

func main() {
	// AppKit runs on the main thread; keep this goroutine pinned so window and
	// event callbacks are dispatched on a stable thread.
	runtime.LockOSThread()

	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "ytgui:", err)
		os.Exit(1)
	}
}

func run(cfg *config.Config) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if cfg.Verbose {
		log.SetFlags(log.LstdFlags | log.Lmicroseconds)
		log.Printf("ytgui: verbose logging enabled (outDir=%s format=%s yt-dlp=%s)",
			cfg.OutDir, cfg.Format, cfg.Bin)
	}

	// Ensure the local yt-dlp binary exists; fetch it on first launch so the
	// app works without a Python runtime.
	yc := cfg.YTConfig()
	if !yc.HasLocal() {
		if cfg.Verbose {
			log.Printf("ytgui: local yt-dlp missing, fetching standalone binary")
		}
		if err := yc.Fetch(ctx); err != nil {
			log.Printf("ytgui: fetching yt-dlp: %v (falling back to PATH)", err)
		}
	}

	// Persistent history lives beside the yt-dlp binary and downloads. A
	// failed open disables persistence but must not prevent downloading.
	var hist *history.Store
	if hdb, err := history.Open(filepath.Join(cfg.DataDir, "history.db")); err != nil {
		log.Printf("ytgui: history disabled: %v", err)
	} else {
		hist = hdb
		defer func() {
			if cerr := hdb.Close(); cerr != nil {
				log.Printf("ytgui: close history: %v", cerr)
			}
		}()
		if n, err := hdb.MarkInterrupted(ctx); err != nil {
			log.Printf("ytgui: mark interrupted history: %v", err)
		} else if n > 0 && cfg.Verbose {
			log.Printf("ytgui: marked %d interrupted download(s)", n)
		}
		if n, err := hdb.BackfillThumbs(ctx, yt.ThumbnailForURL); err != nil {
			log.Printf("ytgui: backfill history thumbnails: %v", err)
		} else if n > 0 && cfg.Verbose {
			log.Printf("ytgui: backfilled %d history thumbnail(s)", n)
		}
	}

	// Serve the UI over a loopback port.
	srv, err := uiserver.Start(static.FS(), cfg.UIPort)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = srv.Close(shutdownCtx)
	}()
	log.Printf("ytgui: UI served at %s", srv.URL())

	// Native app + window.
	app, err := nativeview.NewApp()
	if err != nil {
		return fmt.Errorf("create app: %w", err)
	}
	defer app.Destroy()

	win, err := app.CreateWindow(nativeview.WindowConfig{
		Title:     cfg.Title,
		Width:     cfg.Width,
		Height:    cfg.Height,
		MinWidth:  720,
		MinHeight: 480,
		Resizable: true,
		DevTools:  cfg.DevTools,
	})
	if err != nil {
		return fmt.Errorf("create window: %w", err)
	}

	// The bridge emits JSON onto the native bridge channel via win.Send.
	emitter := func(event string, payload []byte) {
		win.Send(event, string(payload))
	}
	br := bridge.New(*cfg, emitter)
	br.AppWindow = &bridge.AppWindow{
		OpenURL:    openURLInBrowser,
		OpenPath:   openPath,
		RevealPath: revealPath,
		PickFolder: pickFolder,
	}
	br.History = hist

	// nativeView boots with about:blank to trigger the first onReady; load the
	// real UI exactly once, then let it drive everything. In verbose mode the
	// page gets ?debug=1 so the JS layer logs every button and RPC call.
	indexURL := srv.IndexURL()
	if cfg.Verbose {
		indexURL += "?debug=1"
	}
	var loaded sync.Once
	win.OnReady(func(_ *nativeview.Window) {
		loaded.Do(func() {
			if cfg.Verbose {
				log.Printf("ytgui: loading UI %s", indexURL)
			}
			win.LoadURL(indexURL)
		})
	})
	win.OnMessage(func(_ *nativeview.Window, event, payload string) {
		br.HandleIPC(event, []byte(payload))
	})
	win.OnClose(func(_ *nativeview.Window) {
		br.Close()
		cancel()
		app.Quit()
	})

	// Signal-driven teardown (SIGINT/SIGTERM/SIGHUP); app.Quit ends the loop.
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		select {
		case <-sig:
			log.Printf("ytgui: signal received, shutting down")
			br.Close()
			cancel()
			app.Quit()
		case <-ctx.Done():
		}
	}()

	win.Show()
	app.Run() // blocks until app.Quit()
	br.Close()
	cancel()
	return nil
}

// openURLInBrowser and openPath are platform-specific and defined in
// open_unix.go / open_other.go so this file stays platform-agnostic.
