package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readState(t *testing.T, path string) modelState {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var st modelState
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestStatusWritesStatesAndThrottlesProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), statusName)
	s := &status{path: path}
	s.set(modelState{State: "downloading", Have: 1, Total: 100})
	s.set(modelState{State: "downloading", Have: 50, Total: 100})
	if got := readState(t, path); got.Have != 1 {
		t.Errorf("progress within a second was written: %+v", got)
	}
	s.set(modelState{State: "checking", Have: 100, Total: 100})
	if got := readState(t, path); got.State != "checking" || got.At == 0 {
		t.Errorf("a new state was not written: %+v", got)
	}
	before := readState(t, path).At
	time.Sleep(5 * time.Millisecond)
	s.beat()
	if readState(t, path).At <= before {
		t.Error("the heartbeat did not write")
	}
	s.set(modelState{State: "ready"})
	at := readState(t, path).At
	time.Sleep(5 * time.Millisecond)
	s.beat()
	if readState(t, path).At != at {
		t.Error("a ready model's state was written again")
	}
}

func TestDownloadNowAllowsMobileData(t *testing.T) {
	allowMetered.Store(false)
	t.Cleanup(func() { allowMetered.Store(false) })
	downloadNow(false)
	if allowMetered.Load() {
		t.Fatal("Download now on Wi-Fi allowed mobile data")
	}
	select {
	case <-wake:
	default:
		t.Fatal("Download now did not wake the download")
	}
	downloadNow(true)
	if !allowMetered.Load() {
		t.Fatal("the yes to mobile data was lost")
	}
}
