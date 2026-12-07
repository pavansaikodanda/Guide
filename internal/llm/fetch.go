package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// File is a model to download once and keep on the phone.
type File struct {
	Name string // the file's name on the phone
	URL  string
	// SHA256 is the file's hash. Empty: Fetch takes the hash that Hugging
	// Face gives for the file (X-Linked-Etag) and checks the download
	// against that.
	SHA256 string
}

// Qwen3 is Qwen3 0.6B (Apache 2.0, Alibaba's Qwen team), in 8-bit, from the
// Qwen team's own repository: about 640 MB, and it reads Telugu.
var Qwen3 = File{
	Name: "Qwen3-0.6B-Q8_0.gguf",
	URL:  "https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q8_0.gguf",
}

var hexHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Fetch returns the model's path in dir, downloading it first when it is
// not there. A download cut off goes on where it stopped next time. The
// file is kept only when its hash matches.
func Fetch(ctx context.Context, client *http.Client, dir string, f File) (string, error) {
	path := filepath.Join(dir, f.Name)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	part, hashFile := path+".part", path+".sha256"
	want := strings.ToLower(f.SHA256)
	if want == "" {
		if b, err := os.ReadFile(hashFile); err == nil {
			want = strings.TrimSpace(string(b))
		}
	}

	var linked string
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.Response != nil && linked == "" {
			linked = etag(req.Response.Header.Get("X-Linked-Etag"))
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return "", err
	}
	var have int64
	if st, err := os.Stat(part); err == nil && want != "" {
		have = st.Size()
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if linked == "" {
		linked = etag(resp.Header.Get("X-Linked-Etag"))
	}
	if want == "" {
		want = linked
	} else if linked != "" && linked != want {
		// The file changed upstream: start again.
		os.Remove(part)
		os.Remove(hashFile)
		return "", fmt.Errorf("llm: %s changed upstream; it will download again", f.Name)
	}
	if want == "" {
		return "", fmt.Errorf("llm: no hash to check %s against", f.Name)
	}
	if err := os.WriteFile(hashFile, []byte(want), 0o600); err != nil {
		return "", err
	}

	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	switch resp.StatusCode {
	case http.StatusPartialContent:
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	case http.StatusOK:
		have = 0
	case http.StatusRequestedRangeNotSatisfiable:
		have = -1 // the part may already be whole: check it
	default:
		return "", fmt.Errorf("llm: downloading %s: %s", f.Name, resp.Status)
	}
	if have >= 0 {
		out, err := os.OpenFile(part, flags, 0o600)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, resp.Body)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", fmt.Errorf("llm: downloading %s: %w", f.Name, err)
		}
	}
	got, err := fileHash(part)
	if err != nil {
		return "", err
	}
	if got != want {
		os.Remove(part)
		return "", fmt.Errorf("llm: %s has hash %s, want %s; removed", f.Name, got, want)
	}
	if err := os.Rename(part, path); err != nil {
		return "", err
	}
	os.Remove(hashFile)
	return path, nil
}

func etag(s string) string {
	s = strings.ToLower(strings.Trim(strings.TrimPrefix(strings.TrimSpace(s), "W/"), `"`))
	if hexHash.MatchString(s) {
		return s
	}
	return ""
}

func fileHash(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	h := sha256.New()
	if _, err := io.Copy(h, in); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
