package flow

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// A run's trace: with DumpDir set, every screen the flow told apart (or
// did not) and every action with the phone's answer, saved as
// <time>-trace.txt at the end of the run. It is how a flow that fails on a
// real phone gets fixed: the person sends it from Settings (Send app
// screens). The folder keeps the newest keepDumps files.

const (
	maxTrace  = 400 << 10
	keepDumps = 30
)

type tracer struct {
	b     strings.Builder
	start time.Time
	last  string // the last screen written: a screen read again is one line
	full  bool
}

func (t *tracer) add(format string, a ...any) {
	if t == nil || t.full {
		return
	}
	line := fmt.Sprintf("%s ", time.Since(t.start).Round(100*time.Millisecond)) + fmt.Sprintf(format, a...)
	if t.b.Len()+len(line) > maxTrace {
		t.b.WriteString("… the trace is cut here.\n")
		t.full = true
		return
	}
	t.b.WriteString(line)
	if !strings.HasSuffix(line, "\n") {
		t.b.WriteByte('\n')
	}
}

func (e *Engine) startTrace(task string) {
	if e.DumpDir == "" {
		e.trace = nil
		return
	}
	e.trace = &tracer{start: time.Now()}
	e.trace.add("task %q", task)
}

func (e *Engine) endTrace(out Outcome) {
	t := e.trace
	e.trace = nil
	if t == nil {
		return
	}
	t.full = false
	t.add("end: done=%v %q", out.Done, out.Summary)
	e.saveTrace(t)
}

// saveTrace writes the trace so far. A run that hands the phone over
// writes it then too, as the person may send the screens before handing
// it back.
func (e *Engine) saveTrace(t *tracer) {
	if t == nil || e.DumpDir == "" {
		return
	}
	if err := os.MkdirAll(e.DumpDir, 0o700); err != nil {
		return
	}
	f := filepath.Join(e.DumpDir, t.start.Format("20060102-150405")+"-trace.txt")
	if os.WriteFile(f, []byte(t.b.String()), 0o600) == nil {
		pruneDumps(e.DumpDir, keepDumps)
	}
}

// traceScreen writes a screen as the flow read it, once until it changes.
func (e *Engine) traceScreen(a *App, s *Screen, def *ScreenDef, goals []string) {
	t := e.trace
	if t == nil {
		return
	}
	name := "(none: a screen the flow does not know)"
	if def != nil {
		name = def.Name
	}
	text := dumpText(s)
	if text == t.last {
		t.add("%s: same screen, %s", a.Name, name)
		return
	}
	t.last = text
	t.add("%s: screen %s, goal %s\n%s", a.Name, name, strings.Join(goals, "/"), text)
}

// traceCall writes an action and the phone's answer; reading the screen
// is left out, as traceScreen writes what it read.
func (e *Engine) traceCall(name string, args map[string]any, s *Screen, err error) {
	t := e.trace
	if t == nil || name == "phone_observe" || name == "phone_screen" {
		return
	}
	shown := map[string]any{}
	for k, v := range args {
		if k != "device" && k != "approval_id" {
			shown[k] = v
		}
	}
	j, _ := json.Marshal(shown)
	switch {
	case err != nil:
		t.add("%s %s -> error %v", name, j, err)
	case s.Error != "":
		t.add("%s %s -> %s: %s", name, j, s.Error, firstLine(s.Message))
	default:
		t.add("%s %s -> %s %s", name, j, s.Status, firstLine(s.Message))
	}
}

// pruneDumps keeps a folder's newest n files.
func pruneDumps(dir string, n int) {
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) <= n {
		return
	}
	names := make([]string, 0, len(ents))
	for _, d := range ents {
		if !d.IsDir() {
			names = append(names, d.Name())
		}
	}
	sort.Strings(names) // they start with the time
	for _, name := range names[:max(0, len(names)-n)] {
		os.Remove(filepath.Join(dir, name))
	}
}
