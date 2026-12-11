package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// hub serves body the way Hugging Face does: a redirect that carries the
// file's hash, then the file, with ranges.
func hub(t *testing.T, body []byte, cut int) *httptest.Server {
	sum := sha256.Sum256(body)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/resolve/model.gguf" {
			w.Header().Set("X-Linked-Etag", `"`+hex.EncodeToString(sum[:])+`"`)
			http.Redirect(w, r, srv.URL+"/cdn/model.gguf", http.StatusFound)
			return
		}
		from := 0
		if rg := r.Header.Get("Range"); rg != "" {
			from, _ = strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rg, "bytes="), "-"))
			w.Header().Set("Content-Range", "bytes "+strconv.Itoa(from)+"-"+strconv.Itoa(len(body)-1)+"/"+strconv.Itoa(len(body)))
			w.WriteHeader(http.StatusPartialContent)
		}
		if cut > 0 && from == 0 {
			// The connection drops part way.
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Write(body[:cut])
			return
		}
		w.Write(body[from:])
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchChecksTheHashAndResumes(t *testing.T) {
	body := []byte(strings.Repeat("GGUF model bytes ", 1000))
	srv := hub(t, body, 4000)
	dir := t.TempDir()
	f := File{Name: "model.gguf", URL: srv.URL + "/resolve/model.gguf"}
	if _, err := Fetch(context.Background(), srv.Client(), dir, f, nil); err == nil {
		t.Fatal("a cut-off download was kept")
	}
	if st, err := os.Stat(filepath.Join(dir, "model.gguf.part")); err != nil || st.Size() != 4000 {
		t.Fatalf("part: %v %v", st, err)
	}
	var first, last [2]int64
	path, err := Fetch(context.Background(), srv.Client(), dir, f, func(have, total int64) {
		if first == ([2]int64{}) {
			first = [2]int64{have, total}
		}
		last = [2]int64{have, total}
	})
	if err != nil {
		t.Fatal(err)
	}
	n := int64(len(body))
	if first != [2]int64{4000, n} || last != [2]int64{n, n} {
		t.Errorf("progress: first %v, last %v; want [4000 %d], [%d %d]", first, last, n, n, n)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(body) {
		t.Fatal("the resumed file differs")
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Error("the part file stayed")
	}
}

func TestFetchRefusesAWrongFile(t *testing.T) {
	srv := hub(t, []byte("not the model"), 0)
	f := File{Name: "model.gguf", URL: srv.URL + "/resolve/model.gguf", SHA256: strings.Repeat("ab", 32)}
	dir := t.TempDir()
	if _, err := Fetch(context.Background(), srv.Client(), dir, f, nil); err == nil || !strings.Contains(err.Error(), "changed upstream") {
		t.Fatalf("err: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "model.gguf")); !os.IsNotExist(err) {
		t.Fatal("a wrong file was kept")
	}
}
