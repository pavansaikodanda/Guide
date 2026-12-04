package pilot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pavansaikodanda/Guide/internal/flow"
)

// Flow is the provider of tasks done by fixed steps, with no model: the
// flows of internal/flow read each screen, do the app's steps for it and
// ask the person at every choice. It needs no key and sends nothing off
// the phone. The play build has no other.
const Flow = "flow"

// flowSteps is a flow task's step limit: it reads the screen far more
// often than a model does, and waits for a driver by reading it.
const flowSteps = 400

// flowIdle ends a flow whose results stop coming: the task ended
// without telling it.
var flowIdle = 30 * time.Minute

// flowModel stands in for a model: it runs the flow engine and hands the
// task's loop each phone tool the engine calls, as if a model had called
// it, and the finish when the flow ends. So a flow task has everything a
// model's has: the gateway's approvals and ride plan, Stop, take over and
// hand back, the limits and Activity.
type flowModel struct {
	task   string
	device string
	saved  []flow.Saved
	dumps  string // Options.FlowDumps

	mu      sync.Mutex
	eng     *engineRun // the flow now, nil before the first send
	callIDs int
}

// engineRun is one run of the engine, for the task or a continued stretch.
type engineRun struct {
	cancel  context.CancelFunc
	calls   chan call   // the engine's next tool call
	replies chan string // its result
	said    chan string // the person's messages meanwhile
	done    chan flow.Outcome
	waiting bool // a call went out and its result has not come back
}

func newFlowModel(task, device string, notes []string) *flowModel {
	return &flowModel{task: task, device: device, saved: flow.SavedFromNotes(notes)}
}

func (m *flowModel) setKey(string) {}

// continued marks the first message of a continued task (continueMessage).
const continued = "The task had ended."

var messageBody = regexp.MustCompile(`(?s)<message[^>]*>\n(.*?)</message>`)

// saidIn is what the person wrote in the messages of a request
// (personMessages), without the passages they quoted.
func saidIn(text string) []string {
	var out []string
	for _, m := range messageBody.FindAllStringSubmatch(text, -1) {
		body := regexp.MustCompile(`(?s)<quote>.*?</quote>\n?`).ReplaceAllString(m[1], "")
		if s := strings.TrimSpace(body); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (m *flowModel) send(ctx context.Context, results []result, text string) (*turn, error) {
	m.mu.Lock()
	r := m.eng
	switch {
	case strings.HasPrefix(text, continued):
		// The person continued the task: a new run, for what they wrote now,
		// or with it when it says too little alone ("Ola lo").
		if r != nil {
			r.cancel()
		}
		said := strings.Join(saidIn(text), " ")
		task := said
		if flow.ParseIntent(said, m.saved).Kind == "" {
			task = m.task + " " + said
		}
		r = m.start(task)
	case r == nil:
		r = m.start(m.task)
	}
	m.mu.Unlock()

	for _, s := range saidIn(text) {
		select {
		case r.said <- s:
		default:
		}
	}
	if r.waiting {
		reply := "error: not_run\nThe call got no result."
		if len(results) > 0 {
			reply = results[len(results)-1].text
		}
		r.waiting = false
		select {
		case r.replies <- reply:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	select {
	case c := <-r.calls:
		r.waiting = true
		return &turn{calls: []call{c}}, nil
	case out := <-r.done:
		m.mu.Lock()
		m.eng = nil
		m.mu.Unlock()
		outcome := "failed"
		if out.Done {
			outcome = "done"
		}
		return &turn{calls: []call{{id: m.id(), name: finishName, args: map[string]any{"outcome": outcome, "summary": out.Summary}}}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (m *flowModel) id() string {
	m.callIDs++
	return fmt.Sprintf("flow_%d", m.callIDs)
}

// start runs the engine for task. m.mu is held.
func (m *flowModel) start(task string) *engineRun {
	ctx, cancel := context.WithCancel(context.Background())
	r := &engineRun{cancel: cancel, calls: make(chan call), replies: make(chan string), said: make(chan string, 8), done: make(chan flow.Outcome, 1)}
	m.eng = r
	dumps := os.Getenv("GUIDE_FLOW_DUMPS")
	if dumps == "" {
		dumps = m.dumps
	}
	e := &flow.Engine{T: flowTools{m: m, r: r}, Device: m.device, Lib: flowLibrary(), Said: r.said, DumpDir: dumps}
	go func() {
		defer cancel()
		r.done <- e.Run(ctx, task, m.saved)
	}()
	return r
}

// flowTools hands the engine's calls to the task's loop.
type flowTools struct {
	m *flowModel
	r *engineRun
}

var errFlowIdle = errors.New("the task stopped answering")

func (t flowTools) Call(ctx context.Context, name string, args map[string]any) (string, error) {
	t.m.mu.Lock()
	c := call{id: t.m.id(), name: name, args: args}
	t.m.mu.Unlock()
	idle := time.NewTimer(flowIdle)
	defer idle.Stop()
	select {
	case t.r.calls <- c:
	case <-ctx.Done():
		return "", ctx.Err()
	case <-idle.C:
		return "", errFlowIdle
	}
	select {
	case reply := <-t.r.replies:
		return reply, nil
	case <-ctx.Done():
		return "", ctx.Err()
	case <-idle.C:
		return "", errFlowIdle
	}
}

var (
	flowLib     *flow.Library
	flowLibOnce sync.Once
)

// flowLibrary is the flows: those in the folder GUIDE_FLOWS names, so
// that a fixed flow needs no new build, else the ones Guide comes with.
func flowLibrary() *flow.Library {
	flowLibOnce.Do(func() {
		if dir := os.Getenv("GUIDE_FLOWS"); dir != "" {
			lib, err := flow.Load(os.DirFS(dir), ".")
			if err == nil && len(lib.Apps) > 0 {
				flowLib = lib
				return
			}
			slog.Warn("flows: using the built-in ones", "dir", dir, "err", err)
		}
		lib, err := flow.Builtin()
		if err != nil {
			panic("flows: the built-in flows do not load: " + err.Error())
		}
		flowLib = lib
	})
	return flowLib
}
