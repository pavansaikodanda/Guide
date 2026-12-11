//go:build llm && cgo

package llm

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include <string.h>
#include "llama.h"

static void guide_quiet(enum ggml_log_level level, const char * text, void * user) {}

static struct llama_model * guide_load(const char * path) {
	llama_backend_init();
	llama_log_set(guide_quiet, NULL);
	struct llama_model_params p = llama_model_default_params();
	p.n_gpu_layers = 0;
	return llama_model_load_from_file(path, p);
}

static struct llama_context * guide_context(struct llama_model * m, int threads, int n_ctx) {
	struct llama_context_params p = llama_context_default_params();
	p.n_ctx = n_ctx;
	p.n_batch = n_ctx;
	p.n_threads = threads;
	p.n_threads_batch = threads;
	p.no_perf = true;
	return llama_init_from_model(m, p);
}

// guide_tokenize: the tokens of text (special tokens such as <|im_start|>
// read as such), or a negative count when out is too small.
static int guide_tokenize(struct llama_model * m, const char * text, llama_token * out, int max) {
	return llama_tokenize(llama_model_get_vocab(m), text, strlen(text), out, max, false, true);
}

// guide_decode evaluates tokens after the first keep tokens of the cache.
static int guide_decode(struct llama_context * c, int keep, llama_token * toks, int n) {
	llama_memory_seq_rm(llama_get_memory(c), 0, keep, -1);
	return llama_decode(c, llama_batch_get_one(toks, n));
}

static struct llama_sampler * guide_sampler(struct llama_model * m, const char * grammar) {
	struct llama_sampler * s = llama_sampler_chain_init(llama_sampler_chain_default_params());
	if (grammar[0]) {
		struct llama_sampler * g = llama_sampler_init_grammar(llama_model_get_vocab(m), grammar, "root");
		if (!g) { llama_sampler_free(s); return NULL; }
		llama_sampler_chain_add(s, g);
	}
	llama_sampler_chain_add(s, llama_sampler_init_greedy());
	return s;
}

// guide_next samples a token and evaluates it; -1 at the end of the text,
// -2 on an error. The token's text goes to piece.
static int guide_next(struct llama_context * c, struct llama_model * m, struct llama_sampler * s, char * piece, int cap, int * len) {
	llama_token t = llama_sampler_sample(s, c, -1);
	const struct llama_vocab * v = llama_model_get_vocab(m);
	if (llama_vocab_is_eog(v, t)) return -1;
	*len = llama_token_to_piece(v, t, piece, cap, 0, false);
	if (*len < 0) return -2;
	if (llama_decode(c, llama_batch_get_one(&t, 1)) != 0) return -2;
	return t;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

// Weights is a model file loaded once; each Open on it is a context of
// its own (its own prompt and cache) that shares the weights.
type Weights struct {
	model *C.struct_llama_model
}

type llama struct {
	mu     sync.Mutex
	w      *Weights
	model  *C.struct_llama_model
	ctx    *C.struct_llama_context
	prefix int  // tokens of the system prompt, kept in the cache
	owns   bool // Close frees the weights too (Open)
}

// Available says whether this build runs a model.
const Available = true

// Load loads the model file at path.
func Load(path string) (*Weights, error) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	m := C.guide_load(cp)
	if m == nil {
		return nil, fmt.Errorf("llm: could not load %s", path)
	}
	return &Weights{model: m}, nil
}

// Close frees the weights; close their contexts first.
func (w *Weights) Close() {
	if w != nil && w.model != nil {
		C.llama_model_free(w.model)
		w.model = nil
	}
}

// Open makes a context of nctx tokens on the weights and evaluates prefix
// (the system prompt and examples, the same for every request) once, so
// that each request only evaluates its own words.
func (w *Weights) Open(prefix string, nctx, threads int) (Model, error) {
	if w == nil || w.model == nil {
		return nil, errors.New("llm: no weights")
	}
	c := C.guide_context(w.model, C.int(threads), C.int(nctx))
	if c == nil {
		return nil, errors.New("llm: could not make a context")
	}
	l := &llama{w: w, model: w.model, ctx: c}
	toks, err := l.tokens(prefix)
	if err == nil && len(toks) > 0 {
		if len(toks) >= nctx || C.guide_decode(c, 0, &toks[0], C.int(len(toks))) != 0 {
			err = errors.New("llm: could not evaluate the system prompt")
		}
	}
	if err != nil {
		l.Close()
		return nil, err
	}
	l.prefix = len(toks)
	return l, nil
}

// Open loads the model at path with one context of 2048 tokens, whose
// Close frees the model too.
func Open(path, prefix string, threads int) (Model, error) {
	w, err := Load(path)
	if err != nil {
		return nil, err
	}
	m, err := w.Open(prefix, 2048, threads)
	if err != nil {
		w.Close()
		return nil, err
	}
	m.(*llama).owns = true
	return m, nil
}

func (l *llama) tokens(text string) ([]C.llama_token, error) {
	ct := C.CString(text)
	defer C.free(unsafe.Pointer(ct))
	toks := make([]C.llama_token, len(text)+16)
	n := C.guide_tokenize(l.model, ct, &toks[0], C.int(len(toks)))
	if n < 0 {
		return nil, errors.New("llm: text too long")
	}
	return toks[:n], nil
}

func (l *llama) Complete(ctx context.Context, prompt, grammar string, max int) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx == nil {
		return "", errors.New("llm: closed")
	}
	toks, err := l.tokens(prompt)
	if err != nil {
		return "", err
	}
	if len(toks) == 0 || l.prefix+len(toks)+max > int(C.llama_n_ctx(l.ctx)) {
		return "", errors.New("llm: request too long")
	}
	cg := C.CString(grammar)
	defer C.free(unsafe.Pointer(cg))
	s := C.guide_sampler(l.model, cg)
	if s == nil {
		return "", errors.New("llm: bad grammar")
	}
	defer C.llama_sampler_free(s)
	if C.guide_decode(l.ctx, C.int(l.prefix), &toks[0], C.int(len(toks))) != 0 {
		return "", errors.New("llm: could not evaluate the request")
	}
	var out strings.Builder
	piece := make([]byte, 256)
	for i := 0; i < max; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		var n C.int
		r := C.guide_next(l.ctx, l.model, s, (*C.char)(unsafe.Pointer(&piece[0])), C.int(len(piece)), &n)
		if r == -1 {
			break
		}
		if r == -2 {
			return "", errors.New("llm: could not generate")
		}
		out.Write(piece[:n])
	}
	return out.String(), nil
}

func (l *llama) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx != nil {
		C.llama_free(l.ctx)
		l.ctx = nil
	}
	if l.owns {
		l.w.Close()
		l.owns = false
	}
}
