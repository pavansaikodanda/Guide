package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/pavansaikodanda/Guide/internal/flow"
	"github.com/pavansaikodanda/Guide/internal/llm"
)

// unmetered says the phone is on Wi-Fi or another network that does not
// count against a data plan (Core.kt tells it): the model downloads only
// then.
var (
	unmetered atomic.Bool
	netChange = make(chan struct{}, 1)
)

func setNetwork(free bool) {
	unmetered.Store(free)
	select {
	case netChange <- struct{}{}:
	default:
	}
}

var modelStarted atomic.Bool

// startModel gets the reading model ready in the background: it downloads
// it once on Wi-Fi, opens it, and gives the ride flows its reader. Until
// then, and on any failure, requests are read by the rules alone.
func startModel(dataDir string, log *slog.Logger) {
	if !llm.Available || !modelStarted.CompareAndSwap(false, true) {
		return
	}
	go func() {
		dir := filepath.Join(dataDir, "models")
		path, err := fetchModel(context.Background(), dir, log)
		if err != nil {
			log.Warn("reading model not ready", "err", err)
			return
		}
		threads := min(runtime.NumCPU(), 4)
		m, err := llm.OpenReader(path, threads)
		if err != nil {
			// A file that does not load is downloaded again next start.
			log.Error("reading model did not load", "err", err)
			os.Remove(path)
			return
		}
		flow.SetModelReader(func(ctx context.Context, text string) (flow.Slots, error) {
			s, err := llm.Read(ctx, m, text)
			return flow.Slots(s), err
		})
		log.Info("reading model ready", "file", filepath.Base(path), "threads", threads)
	}()
}

func fetchModel(ctx context.Context, dir string, log *slog.Logger) (string, error) {
	f := llm.Qwen3
	if _, err := os.Stat(filepath.Join(dir, f.Name)); err == nil {
		return filepath.Join(dir, f.Name), nil
	}
	client := &http.Client{Timeout: 2 * time.Hour}
	for wait := time.Minute; ; wait = min(wait*2, time.Hour) {
		for !unmetered.Load() {
			select {
			case <-netChange:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		log.Info("downloading the reading model", "file", f.Name)
		path, err := llm.Fetch(ctx, client, dir, f)
		if err == nil {
			return path, nil
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		log.Warn("model download stopped; trying again", "err", err, "in", wait)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}
