//go:build !llm || !cgo

package llm

// Available says whether this build runs a model.
const Available = false

// Open says ErrUnavailable in a core built without llama.cpp.
func Open(path, prefix string, threads int) (Model, error) { return nil, ErrUnavailable }

// Weights is a loaded model file; this build has none.
type Weights struct{}

// Load says ErrUnavailable in a core built without llama.cpp.
func Load(path string) (*Weights, error) { return nil, ErrUnavailable }

// Open says ErrUnavailable in a core built without llama.cpp.
func (w *Weights) Open(prefix string, nctx, threads int) (Model, error) { return nil, ErrUnavailable }

// Close does nothing.
func (w *Weights) Close() {}
