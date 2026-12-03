package offsite

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// cloud is Ingle Cloud's /cloud/v1/files, in memory.
type cloud struct {
	mu    sync.Mutex
	files map[string][]byte
	limit int
	// status, if set, is every answer's.
	status int
}

func (c *cloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer ingle_1_key" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if c.status != 0 {
		w.WriteHeader(c.status)
		return
	}
	name, _ := strings.CutPrefix(r.URL.Path, filesPath+"/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == filesPath:
		type file struct {
			Name string `json:"name"`
		}
		var out struct {
			Files []file `json:"files"`
		}
		for n := range c.files {
			out.Files = append(out.Files, file{n})
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		used := len(b)
		for n, f := range c.files {
			if n != name {
				used += len(f)
			}
		}
		if c.limit > 0 && used > c.limit {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = w.Write([]byte(`{"error":"full"}`))
			return
		}
		c.files[name] = b
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet:
		b, ok := c.files[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(b)
	case r.Method == http.MethodDelete:
		delete(c.files, name)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (c *cloud) names() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for n := range c.files {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

var key = bytes.Repeat([]byte{7}, 32)

func newClient(t *testing.T, c *cloud, dir string, k []byte) *Client {
	t.Helper()
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	cl, err := New(Config{URL: srv.URL, Licence: "ingle_1_key", Key: k, DataDir: dir, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

func write(t *testing.T, dir, rel, data string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSealOpen(t *testing.T) {
	cl, err := New(Config{Key: key})
	if err != nil {
		t.Fatal(err)
	}
	name := cl.Name("photos/abc.jpg")
	if len(name) != 64 || name != cl.Name("photos/abc.jpg") || name == cl.Name("photos/abd.jpg") || strings.Contains(name, "abc") {
		t.Errorf("name %q", name)
	}
	sealed, err := cl.Seal("photos/abc.jpg", []byte("a photo"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("a photo")) || bytes.Contains(sealed, []byte("abc")) {
		t.Error("sealed shows what's in it")
	}
	rel, data, err := cl.Open(name, sealed)
	if err != nil || rel != "photos/abc.jpg" || string(data) != "a photo" {
		t.Errorf("Open = %q %q %v", rel, data, err)
	}
	// Under another name, or with another key, it doesn't open.
	if _, _, err := cl.Open(cl.Name("avatars/x.jpg"), sealed); err == nil {
		t.Error("opened under another name")
	}
	other, _ := New(Config{Key: bytes.Repeat([]byte{8}, 32)})
	if _, _, err := other.Open(name, sealed); err == nil {
		t.Error("opened with another key")
	}
	// A path outside the folders it copies is refused.
	bad, _ := cl.Seal("../etc/passwd", []byte("x"))
	if _, _, err := cl.Open(cl.Name("../etc/passwd"), bad); err == nil {
		t.Error("opened a path outside the data folder")
	}
}

func TestValidPath(t *testing.T) {
	for rel, want := range map[string]bool{
		"photos/abc.jpg": true, "avatars/p1.jpg": true,
		"photos": false, "photos/": false, "other/abc.jpg": false, "photos/a/b.jpg": false,
		"/photos/abc.jpg": false, "photos/../ingle.db": false, "photos/.hidden": false, "ingle.db": false,
	} {
		if got := validPath(rel); got != want {
			t.Errorf("validPath(%q) = %v", rel, got)
		}
	}
}

func TestSyncAndRestore(t *testing.T) {
	c := &cloud{files: map[string][]byte{}}
	dir := t.TempDir()
	cl := newClient(t, c, dir, key)
	write(t, dir, "photos/one.jpg", "photo one")
	write(t, dir, "photos/one_t.jpg", "thumb one")
	write(t, dir, "avatars/p1.jpg", "picture")
	write(t, dir, "ingle.db", "not copied")
	write(t, dir, "photo-cache/x.jpg", "not copied")

	res, err := cl.Sync(t.Context())
	if err != nil || res.Copied != 3 {
		t.Fatalf("Sync = %+v, %v", res, err)
	}
	if got := c.names(); len(got) != 3 {
		t.Fatalf("cloud has %v", got)
	}
	// Nothing new: nothing sent.
	if res, err := cl.Sync(t.Context()); err != nil || res != (Result{}) {
		t.Errorf("second Sync = %+v, %v", res, err)
	}
	// One removed here is removed there.
	if err := os.Remove(filepath.Join(dir, "photos", "one_t.jpg")); err != nil {
		t.Fatal(err)
	}
	if res, err := cl.Sync(t.Context()); err != nil || res.Removed != 1 {
		t.Errorf("Sync after removing = %+v, %v", res, err)
	}

	// A new server, with the same keys, gets them back.
	fresh := t.TempDir()
	cl2 := newClient(t, c, fresh, key)
	write(t, fresh, "avatars/p1.jpg", "already here")
	res, err = cl2.Restore(t.Context())
	if err != nil || res.Restored != 1 {
		t.Fatalf("Restore = %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(filepath.Join(fresh, "photos", "one.jpg")); string(b) != "photo one" {
		t.Errorf("restored photo = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(fresh, "avatars", "p1.jpg")); string(b) != "already here" {
		t.Errorf("a file already there was replaced: %q", b)
	}
	// What it put back isn't sent again.
	if res, err := cl2.Sync(t.Context()); err != nil || res.Copied != 1 || res.Removed != 0 {
		t.Errorf("Sync after restore = %+v, %v (only the picture that was already here is new)", res, err)
	}

	// With another photos key, nothing opens.
	cl3 := newClient(t, c, t.TempDir(), bytes.Repeat([]byte{9}, 32))
	if _, err := cl3.Restore(t.Context()); err == nil || !strings.Contains(err.Error(), "photos key") {
		t.Errorf("restore with the wrong key: %v", err)
	}
}

func TestSyncKeepsCopiesWhenFoldersAreLost(t *testing.T) {
	c := &cloud{files: map[string][]byte{}}
	dir := t.TempDir()
	cl := newClient(t, c, dir, key)
	for _, n := range "abcdefghijklmn" {
		write(t, dir, "photos/"+string(n)+".jpg", "photo")
	}
	if _, err := cl.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "photos")); err != nil {
		t.Fatal(err)
	}
	if res, err := cl.Sync(t.Context()); err != nil || res.Removed != 0 {
		t.Errorf("Sync = %+v, %v", res, err)
	}
	if n := len(c.names()); n != 14 {
		t.Errorf("cloud has %d, want all 14 kept", n)
	}
}

func TestSyncErrors(t *testing.T) {
	c := &cloud{files: map[string][]byte{}, limit: 1}
	dir := t.TempDir()
	cl := newClient(t, c, dir, key)
	write(t, dir, "photos/one.jpg", "photo one")
	if _, err := cl.Sync(t.Context()); !errors.Is(err, ErrFull) {
		t.Errorf("full: %v", err)
	}
	c.limit = 0
	c.status = http.StatusPaymentRequired
	if _, err := cl.Sync(t.Context()); !errors.Is(err, ErrPlan) {
		t.Errorf("plan ended: %v", err)
	}
	c.status = 0
	cl.cfg.Licence = "ingle_1_wrong"
	if _, err := cl.Sync(t.Context()); !errors.Is(err, ErrLicence) {
		t.Errorf("wrong key: %v", err)
	}
	cl.cfg.Licence = "ingle_1_key"
	if res, err := cl.Sync(t.Context()); err != nil || res.Copied != 1 {
		t.Errorf("after: %+v, %v", res, err)
	}
}

func TestCheckResendsLostCopies(t *testing.T) {
	c := &cloud{files: map[string][]byte{}}
	dir := t.TempDir()
	cl := newClient(t, c, dir, key)
	write(t, dir, "photos/one.jpg", "photo one")
	if _, err := cl.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	clear(c.files)
	c.mu.Unlock()
	if err := cl.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if res, err := cl.Sync(t.Context()); err != nil || res.Copied != 1 {
		t.Errorf("Sync after Check = %+v, %v", res, err)
	}
}
