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

// The models, both Apache 2.0 (Alibaba's Qwen team), from the Qwen team's
// own repositories; both read Telugu.
var (
	// Qwen3x4B is Qwen3 4B in 4-bit: about 2.5 GB. It reads requests and
	// takes steps in the ride apps (Step).
	Qwen3x4B = File{
		Name: "Qwen3-4B-Q4_K_M.gguf",
		URL:  "https://huggingface.co/Qwen/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-Q4_K_M.gguf",
	}
	// Qwen3x06B is Qwen3 0.6B in 8-bit: about 640 MB. It only reads
	// requests, on a phone with too little memory for the 4B.
	Qwen3x06B = File{
		Name: "Qwen3-0.6B-Q8_0.gguf",
		URL:  "https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q8_0.gguf",
	}
)

var hexHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Fetch returns the model's path in dir, downloading it first when it is
// not there. A download cut off goes on where it stopped next time. The
// file is kept only when its hash matches. progress, when not nil, hears
// how many bytes are on the phone and the file's size (0 while unknown) as
// the download goes; at have == total the file is being checked.
func Fetch(ctx context.Context, client *http.Client, dir string, f File, progress func(have, total int64)) (string, error) {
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
		total := size(resp)
		var w io.Writer = out
		if progress != nil {
			progress(have, total)
			w = &counter{w: out, have: have, total: total, report: progress}
		}
		_, err = io.Copy(w, resp.Body)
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

// size is the whole file's size from a reply: Content-Range's total for a
// part, else Content-Length; 0 when the reply does not say.
func size(resp *http.Response) int64 {
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndexByte(cr, '/'); i >= 0 {
			if n, err := strconv.ParseInt(cr[i+1:], 10, 64); err == nil {
				return n
			}
		}
	}
	if resp.StatusCode == http.StatusOK && resp.ContentLength > 0 {
		return resp.ContentLength
	}
	return 0
}

// counter tells report how much is on the phone as the download writes it.
type counter struct {
	w           io.Writer
	have, total int64
	report      func(have, total int64)
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.have += int64(n)
	c.report(c.have, c.total)
	return n, err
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
