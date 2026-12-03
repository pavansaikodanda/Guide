//go:build !play

package pilot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// newModel starts a conversation with the model of cfg. apis says which
// OpenAI-compatible services and models use the Responses API, and learns
// of more (newOpenAIModel); nil is none.
func newModel(cfg Config, key string, hc *http.Client, system string, tools []tool, apis *APIs) (model, error) {
	if cfg.Provider == Flow {
		return nil, errFlowNoModel
	}
	if cfg.Provider == OpenAI {
		return newOpenAIModel(cfg, key, hc, system, tools, apis), nil
	}
	return newClaude(cfg, key, hc, system, tools), nil
}

// post sends a request's body to an API and returns the answer's body,
// trying twice more after a rate limit, a server's error or a dropped
// connection.
func post(ctx context.Context, hc *http.Client, url string, header http.Header, body []byte) ([]byte, error) {
	wait := time.Second
	for try := 0; ; try++ {
		data, retry, err := postOnce(ctx, hc, url, header, body)
		if err == nil || !retry || try == 2 {
			return data, err
		}
		var ae *apiError
		if errors.As(err, &ae) && ae.retryAfter > 0 && ae.retryAfter <= 30*time.Second {
			wait = ae.retryAfter
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait *= 3
	}
}

func postOnce(ctx context.Context, hc *http.Client, url string, header http.Header, body []byte) ([]byte, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	req.Header = header.Clone()
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, ctx.Err() == nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, true, err
	}
	if resp.StatusCode/100 != 2 {
		ae := &apiError{status: resp.StatusCode, message: errorMessage(data)}
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			ae.retryAfter = time.Duration(s) * time.Second
		}
		return nil, resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500, ae
	}
	return data, false, nil
}

// errorMessage is the message of an error's body: error.message, or the
// start of the body.
func errorMessage(data []byte) string {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && len(e.Error) > 0 {
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &m) == nil && m.Message != "" {
			return m.Message
		}
		var s string
		if json.Unmarshal(e.Error, &s) == nil && s != "" {
			return s
		}
	}
	s := strings.TrimSpace(string(data))
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + "…"
	}
	return s
}

// newOpenAIModel starts a conversation with an OpenAI-compatible service:
// on the Responses API for the models usesResponses names and for a
// service and model apis remembers, else on Chat Completions, which moves
// to Responses as the comment above says.
func newOpenAIModel(cfg Config, key string, hc *http.Client, system string, tools []tool, apis *APIs) model {
	if usesResponses(cfg) || apis.responses(cfg) {
		return newResponses(cfg, key, hc, system, tools)
	}
	return &chatFirst{m: newOpenAI(cfg, key, hc, system, tools), chat: true,
		cfg: cfg, key: key, hc: hc, system: system, tools: tools, apis: apis}
}

// chatFirst is a conversation on Chat Completions that moves to the
// Responses API when Chat Completions refuses the model's tools and
// points there, before any turn was answered.
type chatFirst struct {
	m    model
	chat bool // m is Chat Completions and has answered no turn yet
	cfg  Config
	key  string
	hc   *http.Client
	// system and tools start the Responses conversation.
	system string
	tools  []tool
	apis   *APIs
	// texts and images are the person's turn the model has not answered,
	// which Responses gets whole.
	texts  []string
	images []image
}

func (c *chatFirst) setKey(key string) {
	c.key = key
	c.m.setKey(key)
}

func (c *chatFirst) attach(images []image) {
	if a, ok := c.m.(attacher); ok {
		a.attach(images)
	}
	if c.chat {
		c.images = append(c.images, images...)
	}
}

func (c *chatFirst) send(ctx context.Context, results []result, text string) (*turn, error) {
	if !c.chat {
		return c.m.send(ctx, results, text)
	}
	if text != "" {
		c.texts = append(c.texts, text)
	}
	t, err := c.m.send(ctx, results, text)
	if err == nil {
		c.chat, c.texts, c.images = false, nil, nil
		return t, nil
	}
	if !needsResponses(err) || len(results) > 0 {
		return nil, err
	}
	r := newResponses(c.cfg, c.key, c.hc, c.system, c.tools)
	r.attach(c.images)
	t, rerr := r.send(ctx, nil, strings.Join(c.texts, "\n\n"))
	switch {
	case rerr == nil:
		c.m, c.chat, c.texts, c.images = r, false, nil, nil
		c.apis.setResponses(c.cfg)
		return t, nil
	case noEndpoint(rerr):
		// No Responses API at this address: what Chat Completions said
		// is what the person can act on.
		return nil, err
	}
	return nil, rerr
}
