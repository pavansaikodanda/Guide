package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pavansaikodanda/Guide/internal/flow"
	"github.com/pavansaikodanda/Guide/internal/llm"
)

// unmetered says the phone is on Wi-Fi or another network that does not
// count against a data plan (Core.kt tells it): the model downloads by
// itself only then. allowMetered is the person's yes to mobile data, from
// the app's Download now.
var (
	unmetered    atomic.Bool
	allowMetered atomic.Bool
	wake         = make(chan struct{}, 1) // the network changed, or Download now
)

func poke() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

func setNetwork(free bool) {
	unmetered.Store(free)
	poke()
}

// downloadNow is the app's Download now: the download tries at once
// rather than waiting out a retry, and metered lets it use mobile data.
func downloadNow(metered bool) {
	if metered {
		allowMetered.Store(true)
	}
	poke()
}

// statusName is the file in the models folder where the core says how the
// model stands, for the app's screens, which run in another process.
const statusName = "status.json"

// modelState is what the app shows of the model.
type modelState struct {
	// State is waiting (for Wi-Fi), downloading, checking (the hash),
	// loading, ready, or failed (it tries again by itself).
	State string `json:"state"`
	Have  int64  `json:"have,omitempty"`  // bytes on the phone while downloading
	Total int64  `json:"total,omitempty"` // the file's size; 0 while unknown
	Error string `json:"error,omitempty"`
	// At is when it was written, in Unix milliseconds. The core writes it
	// again every few seconds until the model is ready, so a state that
	// stays old is a core that stopped.
	At int64 `json:"at"`
}

type status struct {
	path  string
	mu    sync.Mutex
	cur   modelState
	wrote time.Time
}

// heartbeat is how often the state is written again while it is not ready.
const heartbeat = 3 * time.Second

// set writes st; progress within the same state is written once a second.
func (s *status) set(st modelState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	same := st.State == s.cur.State && st.Error == s.cur.Error
	if same && st.State == "downloading" && now.Sub(s.wrote) < time.Second {
		s.cur = st
		return
	}
	s.cur = st
	s.write(now)
}

func (s *status) beat() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur.State != "" && s.cur.State != "ready" {
		s.write(time.Now())
	}
}

func (s *status) write(now time.Time) {
	s.cur.At = now.UnixMilli()
	b, _ := json.Marshal(s.cur)
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, s.path)
	}
	s.wrote = now
}

var modelStarted atomic.Bool

// startModel gets the reading model ready in the background: it downloads
// it once on Wi-Fi (or on mobile data after the person's yes), opens it,
// and gives the ride flows its reader. Until then, and on any failure,
// requests are read by the rules alone.
func startModel(dataDir string, log *slog.Logger) {
	if !llm.Available || !modelStarted.CompareAndSwap(false, true) {
		return
	}
	dir := filepath.Join(dataDir, "models")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Error("reading model: no folder", "err", err)
		return
	}
	st := &status{path: filepath.Join(dir, statusName)}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(heartbeat)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				st.beat()
			case <-done:
				return
			}
		}
	}()
	go func() {
		defer close(done)
		path, err := fetchModel(context.Background(), dir, st, log)
		if err != nil {
			log.Warn("reading model not ready", "err", err)
			st.set(modelState{State: "failed", Error: err.Error()})
			return
		}
		st.set(modelState{State: "loading"})
		threads := min(runtime.NumCPU(), 4)
		m, err := llm.OpenReader(path, threads)
		if err != nil {
			// A file that does not load is downloaded again next start.
			log.Error("reading model did not load", "err", err)
			os.Remove(path)
			st.set(modelState{State: "failed", Error: "the model did not load: " + err.Error()})
			return
		}
		flow.SetModelReader(func(ctx context.Context, text string) (flow.Slots, error) {
			s, err := llm.Read(ctx, m, text)
			return flow.Slots(s), err
		})
		st.set(modelState{State: "ready"})
		log.Info("reading model ready", "file", filepath.Base(path), "threads", threads)
	}()
}

func fetchModel(ctx context.Context, dir string, st *status, log *slog.Logger) (string, error) {
	f := llm.Qwen3
	if _, err := os.Stat(filepath.Join(dir, f.Name)); err == nil {
		return filepath.Join(dir, f.Name), nil
	}
	client := &http.Client{Timeout: 2 * time.Hour}
	for wait := time.Minute; ; wait = min(wait*2, time.Hour) {
		for !unmetered.Load() && !allowMetered.Load() {
			st.set(modelState{State: "waiting"})
			select {
			case <-wake:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		log.Info("downloading the reading model", "file", f.Name, "mobile_data", !unmetered.Load())
		st.set(modelState{State: "downloading"})
		path, err := llm.Fetch(ctx, client, dir, f, func(have, total int64) {
			state := "downloading"
			if total > 0 && have >= total {
				state = "checking"
			}
			st.set(modelState{State: state, Have: have, Total: total})
		})
		if err == nil {
			return path, nil
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		log.Warn("model download stopped; trying again", "err", err, "in", wait)
		st.set(modelState{State: "failed", Error: err.Error()})
		select {
		case <-time.After(wait):
		case <-wake:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}
