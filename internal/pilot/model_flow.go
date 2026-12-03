//go:build play

package pilot

import "net/http"

// newModel in Guide's build for the phone (-tags play): there is no model.
// The code that calls a model's API (model_api.go, claude.go, openai.go,
// responses.go) is not in this build at all; tasks run by fixed steps
// (flowmodel.go).
func newModel(Config, string, *http.Client, string, []tool, *APIs) (model, error) {
	return nil, errFlowNoModel
}
