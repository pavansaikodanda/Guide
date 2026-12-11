//go:build llm && cgo

package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pavansaikodanda/Guide/internal/llm"
)

// GUIDE_TEST_MODEL stands in for the 4B file: the core opens it once,
// as the reader and as the step picker.
func TestStartModelReadsAndTakesSteps(t *testing.T) {
	src := os.Getenv("GUIDE_TEST_MODEL")
	if src == "" {
		t.Skip("GUIDE_TEST_MODEL not set")
	}
	if memTotal() < bigPhone {
		t.Skip("this machine would get the small model")
	}
	data := t.TempDir()
	dir := filepath.Join(data, "models")
	os.MkdirAll(dir, 0o700)
	if err := os.Symlink(src, filepath.Join(dir, llm.Qwen3x4B.Name)); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	startModel(data, slog.New(slog.NewTextHandler(&logs, nil)))
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if strings.Contains(logs.String(), "reading model ready") {
			break
		}
	}
	if !strings.Contains(logs.String(), "steps=true") {
		t.Fatalf("logs:\n%s", logs.String())
	}
	if st := readState(t, filepath.Join(dir, statusName)); st.State != "ready" {
		t.Fatalf("state %+v", st)
	}
}
