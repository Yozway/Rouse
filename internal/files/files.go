// Package files implements the agent's file browser: list, download (folders
// as streamed zip), resumable chunked upload, mkdir, rename, move, delete.
// Every path is checked against the allowed roots; symlinks may not escape.
package files

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrOutside is returned for any path outside the roots.
var ErrOutside = errors.New("That location is outside the folders Rouse is allowed to use on this device.")

// Sandbox resolves paths within a set of roots.
type Sandbox struct {
	Roots []string
	// Home returns the home folder of the person using this device. Files
	// pasted into remote control land in its Downloads folder.
	Home func() (string, error)
}

// DefaultRoots: the user's home on desktops (plus all drives on Windows if
// running as a service is configured by the person in device settings).
func DefaultRoots(home string) []string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home == "" {
		return []string{string(filepath.Separator)}
	}
	return []string{home}
}

func clean(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" && len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	return p
}

func within(root, p string) bool {
	if runtime.GOOS == "windows" {
		root, p = strings.ToLower(root), strings.ToLower(p)
	}
	if root == p {
		return true
	}
	if !strings.HasSuffix(root, string(filepath.Separator)) {
		root += string(filepath.Separator)
	}
	return strings.HasPrefix(p, root)
}

// realPath resolves symlinks for the longest existing prefix of p.
func realPath(p string) (string, error) {
	cur := p
	var rest []string
	for {
		r, err := resolveLinks(cur)
		if err == nil {
			for i := len(rest) - 1; i >= 0; i-- {
				r = filepath.Join(r, rest[i])
			}
			return r, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		rest = append(rest, filepath.Base(cur))
		cur = parent
	}
}

// Resolve validates p (absolute) and returns the cleaned path.
func (s *Sandbox) Resolve(p string) (string, error) {
	if p == "" {
		return "", ErrOutside
	}
	if strings.ContainsRune(p, 0) {
		return "", ErrOutside
	}
	if !filepath.IsAbs(p) {
		return "", ErrOutside
	}
	cp := clean(p)
	rp, err := realPath(cp)
	if err != nil {
		return "", err
	}
	for _, r := range s.Roots {
		cr := clean(r)
		rr, err := realPath(cr)
		if err != nil {
			continue
		}
		if within(cr, cp) && within(rr, rp) {
			return cp, nil
		}
	}
	return "", ErrOutside
}

// Entry is one row in a listing.
type Entry struct {
	Name   string `json:"name"`
	Type   string `json:"type"` // file, dir, link
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime"`
	Hidden bool   `json:"hidden"`
}

// List returns the entries of dir, folders first.
func (s *Sandbox) List(dir string) ([]Entry, error) {
	p, err := s.Resolve(dir)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(p)
	if err != nil {
		return nil, friendly(err)
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue
		}
		e := Entry{Name: de.Name(), Size: info.Size(), MTime: info.ModTime().UnixMilli(), Hidden: isHidden(p, de.Name(), info)}
		switch {
		case de.Type()&fs.ModeSymlink != 0:
			e.Type = "link"
			if st, err := os.Stat(filepath.Join(p, de.Name())); err == nil && st.IsDir() {
				e.Type = "dir"
			}
		case de.IsDir():
			e.Type = "dir"
		default:
			e.Type = "file"
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Type == "dir") != (out[j].Type == "dir") {
			return out[i].Type == "dir"
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func friendly(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("That file or folder doesn't exist anymore.")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("Rouse doesn't have permission to open that on this device.")
	case errors.Is(err, fs.ErrExist):
		return errors.New("Something with that name already exists here.")
	}
	return err
}

func validName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, `/\`+"\x00") && len(n) < 256
}

// Op is a mutation request.
type Op struct {
	Op    string   `json:"op"` // mkdir, rename, delete, move, copy
	Path  string   `json:"path"`
	Name  string   `json:"name,omitempty"`
	To    string   `json:"to,omitempty"`
	Paths []string `json:"paths,omitempty"`
}

// Apply performs an Op.
func (s *Sandbox) Apply(o Op) error {
	switch o.Op {
	case "mkdir":
		if !validName(o.Name) {
			return errors.New("That name can't be used.")
		}
		p, err := s.Resolve(filepath.Join(o.Path, o.Name))
		if err != nil {
			return err
		}
		return friendly(os.Mkdir(p, 0o755))
	case "rename":
		if !validName(o.Name) {
			return errors.New("That name can't be used.")
		}
		src, err := s.Resolve(o.Path)
		if err != nil {
			return err
		}
		dst, err := s.Resolve(filepath.Join(filepath.Dir(src), o.Name))
		if err != nil {
			return err
		}
		if _, err := os.Lstat(dst); err == nil {
			return friendly(fs.ErrExist)
		}
		return friendly(os.Rename(src, dst))
	case "move":
		dir, err := s.Resolve(o.To)
		if err != nil {
			return err
		}
		for _, p := range append(o.Paths, o.Path) {
			if p == "" {
				continue
			}
			src, err := s.Resolve(p)
			if err != nil {
				return err
			}
			dst, err := s.Resolve(filepath.Join(dir, filepath.Base(src)))
			if err != nil {
				return err
			}
			if err := os.Rename(src, dst); err != nil {
				return friendly(err)
			}
		}
		return nil
	case "delete":
		for _, p := range append(o.Paths, o.Path) {
			if p == "" {
				continue
			}
			rp, err := s.Resolve(p)
			if err != nil {
				return err
			}
			for _, r := range s.Roots {
				if clean(r) == rp {
					return errors.New("You can't delete a top-level folder.")
				}
			}
			if err := trash(rp); err != nil {
				return friendly(err)
			}
		}
		return nil
	}
	return fmt.Errorf("unknown operation %q", o.Op)
}

// ---- HTTP ----

// Handler serves /files/* for an already-authorised request.
// ro forbids mutations.
func (s *Sandbox) Handler(ro bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /roots", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"roots": s.Roots, "sep": string(filepath.Separator)})
	})
	mux.HandleFunc("GET /list", func(w http.ResponseWriter, r *http.Request) {
		es, err := s.List(r.URL.Query().Get("path"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"entries": es})
	})
	mux.HandleFunc("GET /download", func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Resolve(r.URL.Query().Get("path"))
		if err != nil {
			writeErr(w, err)
			return
		}
		st, err := os.Stat(p)
		if err != nil {
			writeErr(w, friendly(err))
			return
		}
		if st.IsDir() {
			name := filepath.Base(p) + ".zip"
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", disposition(name))
			s.zipDir(w, p)
			return
		}
		f, err := os.Open(p)
		if err != nil {
			writeErr(w, friendly(err))
			return
		}
		defer f.Close()
		w.Header().Set("Content-Disposition", disposition(filepath.Base(p)))
		http.ServeContent(w, r, filepath.Base(p), st.ModTime(), f) // supports Range → resumable downloads
	})
	mux.HandleFunc("GET /upload", func(w http.ResponseWriter, r *http.Request) {
		// Resume query: how many bytes of this upload do we already have?
		part, _, err := s.partPath(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		var off int64
		if st, err := os.Stat(part); err == nil {
			off = st.Size()
		}
		writeJSON(w, 200, map[string]any{"offset": off})
	})
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		if ro {
			writeErr(w, errors.New("You only have permission to view files on this device."))
			return
		}
		s.upload(w, r)
	})
	mux.HandleFunc("POST /paste", func(w http.ResponseWriter, r *http.Request) {
		if ro {
			writeErr(w, errors.New("You only have permission to view files on this device."))
			return
		}
		dir, err := s.pasteDir()
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"path": dir})
	})
	mux.HandleFunc("POST /op", func(w http.ResponseWriter, r *http.Request) {
		if ro {
			writeErr(w, errors.New("You only have permission to view files on this device."))
			return
		}
		var o Op
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&o); err != nil {
			writeErr(w, err)
			return
		}
		if err := s.Apply(o); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	return mux
}

func disposition(name string) string {
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, strings.Map(func(r rune) rune {
		if r < 32 || r == '"' || r > 126 {
			return '_'
		}
		return r
	}, name), urlEscape(name))
}

func urlEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (s *Sandbox) partPath(r *http.Request) (part, final string, err error) {
	q := r.URL.Query()
	name := q.Get("name")
	if !validName(name) {
		return "", "", errors.New("That file name can't be used.")
	}
	dir, err := s.Resolve(q.Get("path"))
	if err != nil {
		return "", "", err
	}
	final, err = s.Resolve(filepath.Join(dir, name))
	if err != nil {
		return "", "", err
	}
	id := q.Get("id")
	if id == "" || len(id) > 64 || strings.ContainsAny(id, `/\.`) {
		return "", "", errors.New("missing upload id")
	}
	return filepath.Join(dir, ".rouse-upload-"+id+".part"), final, nil
}

// upload appends one chunk. Headers: Upload-Offset (where this chunk starts),
// Upload-Length (total size). The final chunk renames the part file.
func (s *Sandbox) upload(w http.ResponseWriter, r *http.Request) {
	part, final, err := s.partPath(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	off, err1 := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
	total, err2 := strconv.ParseInt(r.Header.Get("Upload-Length"), 10, 64)
	if err1 != nil || err2 != nil || off < 0 || total < 0 {
		writeErr(w, errors.New("bad upload headers"))
		return
	}
	var have int64
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
	}
	if off != have {
		writeJSON(w, 409, map[string]any{"offset": have, "error": map[string]string{"code": "offset", "message": "Upload offset mismatch."}})
		return
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		writeErr(w, friendly(err))
		return
	}
	n, err := io.Copy(f, io.LimitReader(r.Body, 16<<20))
	f.Close()
	have += n
	if err != nil {
		writeJSON(w, 200, map[string]any{"offset": have})
		return
	}
	if have >= total {
		if _, err := os.Stat(final); err == nil {
			final = uniqueName(final)
		}
		if err := os.Rename(part, final); err != nil {
			writeErr(w, friendly(err))
			return
		}
		writeJSON(w, 200, map[string]any{"offset": have, "done": true, "path": final})
		return
	}
	writeJSON(w, 200, map[string]any{"offset": have})
}

func uniqueName(p string) string {
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; i < 1000; i++ {
		c := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(c); errors.Is(err, fs.ErrNotExist) {
			return c
		}
	}
	return fmt.Sprintf("%s-%d%s", base, time.Now().Unix(), ext)
}

func (s *Sandbox) zipDir(w io.Writer, dir string) {
	zw := zip.NewWriter(w)
	defer zw.Close()
	base := filepath.Dir(dir)
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil // never follow links out of the sandbox
		}
		if _, err := s.Resolve(p); err != nil {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return nil
		}
		hdr, _ := zip.FileInfoHeader(info)
		hdr.Name = rel
		if d.IsDir() {
			hdr.Name += "/"
			_, _ = zw.CreateHeader(hdr)
			return nil
		}
		hdr.Method = zip.Deflate
		zf, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		_, err = io.Copy(zf, f)
		f.Close()
		return err
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := 400
	if errors.Is(err, ErrOutside) {
		code = 403
	}
	writeJSON(w, code, map[string]any{"error": map[string]string{"code": "files", "message": err.Error()}})
}
