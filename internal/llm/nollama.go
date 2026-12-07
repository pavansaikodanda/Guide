//go:build !llm || !cgo

package llm

// Available says whether this build runs a model.
const Available = false

// Open says ErrUnavailable in a core built without llama.cpp.
func Open(path, prefix string, threads int) (Model, error) { return nil, ErrUnavailable }
