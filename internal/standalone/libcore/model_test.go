package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pavansaikodanda/Guide/internal/llm"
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

func TestPickModelByMemory(t *testing.T) {
	for _, c := range []struct {
		kb   int64
		want string
	}{
		{3_700_000, llm.Qwen3x06B.Name}, // sold as 4 GB
		{5_600_000, llm.Qwen3x4B.Name},  // sold as 6 GB
		{7_600_000, llm.Qwen3x4B.Name},
		{0, llm.Qwen3x4B.Name}, // unknown
	} {
		if got := pickModel(c.kb).Name; got != c.want {
			t.Errorf("%d kB: %s, want %s", c.kb, got, c.want)
		}
	}
	if !takesSteps("/x/models/"+llm.Qwen3x4B.Name) || takesSteps("/x/models/"+llm.Qwen3x06B.Name) {
		t.Error("only the 4B takes steps")
	}
	if n := parseMemTotal("MemTotal:        5735092 kB\nMemFree:          219876 kB\n"); n != 5735092 {
		t.Errorf("MemTotal %d", n)
	}
}

func TestDropOthersKeepsOnlyThisPhonesModel(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{llm.Qwen3x06B.Name, llm.Qwen3x06B.Name + ".sha256", llm.Qwen3x4B.Name + ".part", statusName} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	dropOthers(dir, llm.Qwen3x4B)
	var left []string
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		left = append(left, e.Name())
	}
	if want := llm.Qwen3x4B.Name + ".part " + statusName; strings.Join(left, " ") != want {
		t.Errorf("left %v, want %s", left, want)
	}
}
