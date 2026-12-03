package companion

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../../../../"

// TestTheAppHasNoAPIKey checks the Android app as it is built: its code,
// screens, strings and manifest. Guide does tasks by fixed steps, so
// nothing in it may ask for, keep, send or price an AI model's key.
func TestTheAppHasNoAPIKey(t *testing.T) {
	banned := regexp.MustCompile(`(?i)api[ _-]?key|\bapikey\b|x-api-key|(?-i:\bSecrets\b)|ModelServices|ModelUsage|model_services|` +
		`anthropic|openai|\bclaude\b|US\$|"key" to|"base_url"|"max_cost"|\bphone_(no_key|bad_key|key\w*|model\w*|service\w*|cost\w*|usage\w*|check\w*)\b|` +
		`REQUEST_INSTALL_PACKAGES|UpdateCheck|UpdateInstall`)
	files := []string{root + "android/companion/app/build.gradle.kts"}
	for _, dir := range []string{"android/companion/app/src/main", "android/companion/app/src/debug"} {
		err := filepath.WalkDir(root+dir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && (strings.HasSuffix(p, ".kt") || strings.HasSuffix(p, ".xml") || strings.HasSuffix(p, ".json")) {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) < 40 {
		t.Fatalf("read only %d files of the app", len(files))
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if m := banned.FindString(line); m != "" {
				t.Errorf("%s:%d: %q: %s", strings.TrimPrefix(f, root), i+1, m, strings.TrimSpace(line))
			}
		}
	}
}

// TestThePhoneCoreHasNoModelClient lists the Go files that make the
// phone's core as scripts/androidcore.sh builds it (-tags play, for
// android/arm64): none is a model's client, and none speaks a model
// service's API.
func TestThePhoneCoreHasNoModelClient(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	cmd := exec.Command("go", "list", "-tags", "play", "-deps",
		"-f", `{{if not .Standard}}{{range .GoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{end}}`, "./internal/standalone/libcore")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=android", "GOARCH=arm64", "CGO_ENABLED=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	files := strings.Fields(string(out))
	if len(files) < 50 {
		t.Fatalf("go list gave only %d files", len(files))
	}
	api := regexp.MustCompile(`"(x-api-key|anthropic-version|/v1/messages|/chat/completions)"`)
	pilot := 0
	for _, f := range files {
		if strings.Contains(f, "/internal/pilot/") {
			pilot++
			switch filepath.Base(f) {
			case "claude.go", "openai.go", "responses.go", "model_api.go":
				t.Errorf("the phone's core is built with %s, a model's client", filepath.Base(f))
			}
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := api.Find(b); m != nil {
			t.Errorf("%s speaks a model service's API: %s", f, m)
		}
	}
	if pilot == 0 {
		t.Fatal("no file of internal/pilot in the list: the core is built another way now")
	}
}
