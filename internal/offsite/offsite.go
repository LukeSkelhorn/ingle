// Package offsite keeps an encrypted copy of this server's photos and
// people's pictures with Ingle Cloud, for a self-hoster with a plan, so a
// server that's lost can get them back (`ingle cloud-photos restore`).
//
// The files stay here too: the copy only adds to them. Each is encrypted
// with the photos key (INGLE_CLOUD_PHOTOS_KEY) before it's sent, and named
// by a keyed hash of its path, so Ingle Cloud holds only ciphertext under
// names that say nothing. Without the photos key nobody can read the copy.
package offsite

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// DefaultURL is Ingle Cloud.
const DefaultURL = "https://home.ingleboard.app"

// filesPath is Ingle Cloud's API for the copies.
const filesPath = "/cloud/v1/files"

// Dirs are the folders in the data folder that are copied: the photos
// uploaded for the screensaver, and people's pictures. They're what the
// nightly backup copies besides the database.
var Dirs = []string{"photos", "avatars"}

// stateFile, in the data folder, is what's been copied.
const stateFile = "offsite.json"

// Every is how often new and removed files are copied.
const Every = 5 * time.Minute

// Config is how to reach Ingle Cloud.
type Config struct {
	// URL is Ingle Cloud; empty is DefaultURL.
	URL string
	// Licence is the self-hoster's licence key, from their Ingle Cloud
	// account.
	Licence string
	// Key is the photos key: 32 bytes only this server (and its owner's
	// password manager) has.
	Key []byte
	// DataDir is the data folder, with Dirs in it.
	DataDir string
	HTTP    *http.Client
	Log     *slog.Logger
	Now     func() time.Time
}

// Client copies files to Ingle Cloud and back.
type Client struct {
	cfg     Config
	aead    cipher.AEAD
	nameKey []byte
	// fullAt is when Ingle Cloud last said the copies were full, so it's
	// logged once a day.
	fullAt time.Time
}

// New returns a client.
func New(cfg Config) (*Client, error) {
	if len(cfg.Key) != 32 {
		return nil, errors.New("offsite: the photos key must be 32 bytes")
	}
	if cfg.URL == "" {
		cfg.URL = DefaultURL
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/")
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 2 * time.Minute}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	block, err := aes.NewCipher(derive(cfg.Key, "ingle offsite: encrypt"))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, aead: aead, nameKey: derive(cfg.Key, "ingle offsite: name")}, nil
}

// derive is a key of its own for purpose, from the photos key.
func derive(key []byte, purpose string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(purpose))
	return m.Sum(nil)
}

// Name is what rel, a path in the data folder such as photos/abc.jpg, is
// called at Ingle Cloud: the same every time, and meaningless without the
// photos key.
func (c *Client) Name(rel string) string {
	m := hmac.New(sha256.New, c.nameKey)
	m.Write([]byte(rel))
	return hex.EncodeToString(m.Sum(nil))
}

// Seal encrypts file rel's data for Ingle Cloud. The path goes inside, so
// a restore knows where it goes, and the name is bound to it.
func (c *Client) Seal(rel string, data []byte) ([]byte, error) {
	plain := make([]byte, 2, 2+len(rel)+len(data))
	binary.BigEndian.PutUint16(plain, uint16(len(rel))) //nolint:gosec // valid paths are short: checked by Open
	plain = append(append(plain, rel...), data...)
	nonce := make([]byte, c.aead.NonceSize(), c.aead.NonceSize()+len(plain)+c.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, plain, []byte(c.Name(rel))), nil
}

// Open decrypts a copy called name: its path in the data folder, and its
// data.
func (c *Client) Open(name string, sealed []byte) (rel string, data []byte, err error) {
	n := c.aead.NonceSize()
	if len(sealed) < n {
		return "", nil, errors.New("offsite: too short")
	}
	plain, err := c.aead.Open(nil, sealed[:n], sealed[n:], []byte(name))
	if err != nil {
		return "", nil, errors.New("offsite: can't decrypt it: is the photos key the one it was copied with?")
	}
	if len(plain) < 2 {
		return "", nil, errors.New("offsite: no path")
	}
	l := int(binary.BigEndian.Uint16(plain))
	if len(plain) < 2+l {
		return "", nil, errors.New("offsite: no path")
	}
	rel = string(plain[2 : 2+l])
	if !validPath(rel) || c.Name(rel) != name {
		return "", nil, fmt.Errorf("offsite: %q isn't a path it copies", rel)
	}
	return rel, plain[2+l:], nil
}

// validPath reports whether rel is a file in one of Dirs.
func validPath(rel string) bool {
	if rel != path.Clean(rel) || strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") || strings.Contains(rel, "\\") {
		return false
	}
	dir, file, ok := strings.Cut(rel, "/")
	return ok && file != "" && !strings.Contains(file, "/") && !strings.HasPrefix(file, ".") && contains(Dirs, dir)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// copied is one file that's been copied: by its path, its name there,
// and its size and time here when it was.
type copied struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (c *Client) loadState() (map[string]copied, error) {
	st := map[string]copied{}
	b, err := os.ReadFile(filepath.Join(c.cfg.DataDir, stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("offsite: %s: %w", stateFile, err)
	}
	return st, nil
}

func (c *Client) saveState(st map[string]copied) error {
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(c.cfg.DataDir, stateFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(c.cfg.DataDir, stateFile))
}

// local is the files in Dirs now, by path.
func (c *Client) local() (map[string]os.FileInfo, error) {
	out := map[string]os.FileInfo{}
	for _, dir := range Dirs {
		entries, err := os.ReadDir(filepath.Join(c.cfg.DataDir, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			rel := dir + "/" + e.Name()
			if !e.Type().IsRegular() || !validPath(rel) || strings.HasSuffix(e.Name(), ".tmp") {
				continue
			}
			fi, err := e.Info()
			if err != nil {
				continue // gone since
			}
			out[rel] = fi
		}
	}
	return out, nil
}

// Errors from Ingle Cloud that stop a pass.
var (
	// ErrLicence is a licence key Ingle Cloud doesn't know.
	ErrLicence = errors.New("offsite: Ingle Cloud doesn't know this licence key: copy it again from your Ingle Cloud account")
	// ErrPlan is a plan that has ended, so nothing new is kept.
	ErrPlan = errors.New("offsite: your Ingle Cloud plan has ended, so no new copies are kept")
	// ErrFull is copies that are full.
	ErrFull = errors.New("offsite: your Ingle Cloud copies are full")
)

// Sync copies new and changed files to Ingle Cloud and removes the copies
// of files that have gone. If more than half have gone at once it removes
// none, in case a folder has been lost: the copy is what brings it back.
func (c *Client) Sync(ctx context.Context) (Result, error) {
	var res Result
	st, err := c.loadState()
	if err != nil {
		return res, err
	}
	files, err := c.local()
	if err != nil {
		return res, err
	}
	defer func() {
		if err := c.saveState(st); err != nil {
			c.cfg.Log.Warn("offsite.state", slog.Any("err", err))
		}
	}()

	var gone []string
	for rel := range st {
		if _, ok := files[rel]; !ok {
			gone = append(gone, rel)
		}
	}
	if len(gone) > 10 && len(gone)*2 > len(st) {
		c.cfg.Log.Warn("offsite.many_gone", slog.Int("gone", len(gone)), slog.Int("copied", len(st)),
			slog.String("why", "more than half the copied files have gone, so their copies are kept: if the folders were lost, run ingle cloud-photos restore"))
	} else {
		for _, rel := range gone {
			if err := c.do(ctx, http.MethodDelete, st[rel].Name, nil, nil); err != nil {
				return res, err
			}
			delete(st, rel)
			res.Removed++
		}
	}

	for rel, fi := range files {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if was, ok := st[rel]; ok && was.Size == fi.Size() && was.Modified.Equal(fi.ModTime()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(c.cfg.DataDir, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return res, err
		}
		sealed, err := c.Seal(rel, data)
		if err != nil {
			return res, err
		}
		name := c.Name(rel)
		if err := c.do(ctx, http.MethodPut, name, sealed, nil); err != nil {
			return res, err
		}
		st[rel] = copied{Name: name, Size: fi.Size(), Modified: fi.ModTime()}
		res.Copied++
	}
	return res, nil
}

// Result is what a pass did.
type Result struct{ Copied, Removed, Restored int }

// Check forgets copies Ingle Cloud no longer has, so the next Sync sends
// them again.
func (c *Client) Check(ctx context.Context) error {
	there, err := c.List(ctx)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, n := range there {
		names[n] = true
	}
	st, err := c.loadState()
	if err != nil {
		return err
	}
	for rel, cp := range st {
		if !names[cp.Name] {
			delete(st, rel)
		}
	}
	return c.saveState(st)
}

// List is the names of the copies Ingle Cloud has.
func (c *Client) List(ctx context.Context) ([]string, error) {
	var list struct {
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
	}
	if err := c.do(ctx, http.MethodGet, "", nil, &list); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list.Files))
	for _, f := range list.Files {
		out = append(out, f.Name)
	}
	return out, nil
}

// Restore fetches every copy Ingle Cloud has and puts back any file
// that's missing here. Files already here are left as they are.
func (c *Client) Restore(ctx context.Context) (Result, error) {
	var res Result
	names, err := c.List(ctx)
	if err != nil {
		return res, err
	}
	st, err := c.loadState()
	if err != nil {
		return res, err
	}
	defer func() {
		if err := c.saveState(st); err != nil {
			c.cfg.Log.Warn("offsite.state", slog.Any("err", err))
		}
	}()
	for _, name := range names {
		var sealed bytes.Buffer
		if err := c.do(ctx, http.MethodGet, name, nil, &sealed); err != nil {
			return res, err
		}
		rel, data, err := c.Open(name, sealed.Bytes())
		if err != nil {
			return res, err
		}
		dst := filepath.Join(c.cfg.DataDir, filepath.FromSlash(rel))
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return res, err
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return res, err
		}
		if fi, err := os.Stat(dst); err == nil {
			st[rel] = copied{Name: name, Size: fi.Size(), Modified: fi.ModTime()}
		}
		res.Restored++
	}
	return res, nil
}

// do calls Ingle Cloud: a file by name, or the list with name empty. A
// JSON answer goes in out, a *bytes.Buffer gets the bytes.
func (c *Client) do(ctx context.Context, method, name string, body []byte, out any) error {
	u := c.cfg.URL + filesPath
	if name != "" {
		u += "/" + name
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Licence)
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("offsite: %s: %w", method, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound && method == http.MethodDelete:
		return nil
	case res.StatusCode == http.StatusUnauthorized:
		return ErrLicence
	case res.StatusCode == http.StatusPaymentRequired:
		return ErrPlan
	case res.StatusCode == http.StatusRequestEntityTooLarge:
		var e struct{ Error string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&e)
		if e.Error == "full" {
			return ErrFull
		}
		return fmt.Errorf("offsite: %s is too big for Ingle Cloud", name)
	case res.StatusCode/100 != 2:
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("offsite: %s %s: %s: %s", method, filesPath, res.Status, bytes.TrimSpace(msg))
	}
	switch o := out.(type) {
	case nil:
		return nil
	case *bytes.Buffer:
		_, err = io.Copy(o, res.Body)
		return err
	default:
		return json.NewDecoder(res.Body).Decode(out)
	}
}

// Run copies new files every Every until ctx is done, and checks against
// what Ingle Cloud has once a day. Errors are logged; a licence or plan
// problem waits an hour, and full copies are logged once a day.
func (c *Client) Run(ctx context.Context) {
	c.cfg.Log.Info("offsite.on", slog.String("url", c.cfg.URL))
	var checked time.Time
	for {
		wait := Every
		if c.cfg.Now().Sub(checked) >= 24*time.Hour {
			if err := c.Check(ctx); err != nil {
				wait = c.logErr(ctx, "offsite.check", err)
			} else {
				checked = c.cfg.Now()
			}
		}
		res, err := c.Sync(ctx)
		if err != nil {
			wait = max(wait, c.logErr(ctx, "offsite.sync", err))
		}
		if res.Copied+res.Removed > 0 {
			c.cfg.Log.Info("offsite.synced", slog.Int("copied", res.Copied), slog.Int("removed", res.Removed))
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// logErr logs err as it deserves, and says how long to wait.
func (c *Client) logErr(ctx context.Context, msg string, err error) time.Duration {
	switch {
	case ctx.Err() != nil:
		return Every
	case errors.Is(err, ErrFull):
		if c.cfg.Now().Sub(c.fullAt) >= 24*time.Hour {
			c.fullAt = c.cfg.Now()
			c.cfg.Log.Warn("offsite.full", slog.String("why", "new photos aren't copied to Ingle Cloud until some are removed"))
		}
		return time.Hour
	case errors.Is(err, ErrLicence), errors.Is(err, ErrPlan):
		c.cfg.Log.Warn(msg, slog.Any("err", err))
		return time.Hour
	default:
		c.cfg.Log.Error(msg, slog.Any("err", err))
		return Every
	}
}
