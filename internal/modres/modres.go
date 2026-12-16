package modres

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Report struct {
	Dir                                           string
	Mods, Namespaces, Issues                      []string
	Textures, Models, Blockstates, Names, NamesEn int
}

func (r Report) ModCount() int { return len(r.Mods) }

type textureEntry struct {
	jar  *zip.Reader
	name string
	file *zip.File
	path string
}
type Store struct {
	report     Report
	textures   map[string]textureEntry
	models     map[string][]byte
	states     map[string][]byte
	langs      map[string]map[string]map[string]string
	decoded    sync.Map
	resolved   sync.Map
	generation uint64
	vanilla    bool
}
type decodedTexture struct {
	img image.Image
	ok  bool
}
type resolvedBlock struct {
	model BlockModel
	ok    bool
}

var (
	globalMu   sync.RWMutex
	active     = newStore(0)
	generation uint64
)

func newStore(gen uint64) *Store {
	return &Store{
		textures:   map[string]textureEntry{},
		models:     map[string][]byte{},
		states:     map[string][]byte{},
		langs:      map[string]map[string]map[string]string{},
		generation: gen,
	}
}
func DefaultDir() string {
	if v := strings.TrimSpace(os.Getenv("LITECAT_MODS")); v != "" {
		return v
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return filepath.Join(wd, "mods")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "mods")
	}
	return "mods"
}
func Active() *Store {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return active
}
func Generation() uint64 {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return active.generation
}
func Summary() Report { return Active().report }
func LoadModelFS(fsys fs.FS, root, ns string) *Store {
	s := newStore(0)
	s.vanilla = true
	if fsys == nil || ns == "" {
		return s
	}
	root = strings.Trim(strings.ReplaceAll(root, "\\", "/"), "/")
	_ = fs.WalkDir(fsys, root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		rel := strings.ReplaceAll(path, "\\", "/")
		if root != "" && root != "." {
			rel = strings.TrimPrefix(rel, root+"/")
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil || len(data) > 4<<20 {
			return nil
		}
		switch {
		case strings.HasPrefix(rel, "blockstates/"):
			if b := strings.TrimSuffix(strings.TrimPrefix(rel, "blockstates/"), ".json"); b != "" {
				s.states[ns+":"+b] = data
			}
		case strings.HasPrefix(rel, "models/"):
			if m := strings.TrimSuffix(strings.TrimPrefix(rel, "models/"), ".json"); m != "" {
				s.models[ns+":"+m] = data
			}
		}
		return nil
	})
	return s
}
func Reset() {
	globalMu.Lock()
	generation++
	active = newStore(generation)
	globalMu.Unlock()
}
func LoadDir(dir string) (Report, error) {
	if dir == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Report{Dir: dir}, err
	}
	globalMu.Lock()
	generation++
	store := newStore(generation)
	globalMu.Unlock()
	store.report.Dir = dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		return store.report, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	seenNS := map[string]bool{}
	addNS := func(ns string) {
		if ns != "" {
			seenNS[ns] = true
		}
	}
	for _, name := range names {
		full := filepath.Join(dir, name)
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		if info.IsDir() {
			if st, err := os.Stat(filepath.Join(full, "assets")); err == nil && st.IsDir() {
				if store.scanFolder(full, name, addNS) {
					store.report.Mods = append(store.report.Mods, name)
				}
			}
			continue
		}
		switch strings.ToLower(filepath.Ext(name)) {
		case ".jar", ".zip":
			if store.scanJar(full, name, addNS) {
				store.report.Mods = append(store.report.Mods, name)
			}
		}
	}
	store.finishReport(seenNS)
	globalMu.Lock()
	active = store
	globalMu.Unlock()
	return store.report, nil
}
func (s *Store) finishReport(seenNS map[string]bool) {
	s.report.Textures = len(s.textures)
	s.report.Models = len(s.models)
	s.report.Blockstates = len(s.states)
	for ns := range seenNS {
		s.report.Namespaces = append(s.report.Namespaces, ns)
	}
	sort.Strings(s.report.Namespaces)
	for _, locales := range s.langs {
		for key := range locales["zh_cn"] {
			if strings.HasPrefix(key, "block.") {
				s.report.Names++
			}
		}
		for key := range locales["en_us"] {
			if strings.HasPrefix(key, "block.") {
				s.report.NamesEn++
			}
		}
	}
}
func (s *Store) issue(format string, args ...any) {
	if len(s.report.Issues) < 32 {
		s.report.Issues = append(s.report.Issues, strings.TrimSpace(fmt.Sprintf(format, args...)))
	}
}
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("entry too large")
	}
	return b, err
}
func readZipEntry(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return readLimited(rc, limit)
}
func (s *Store) addEntry(ns, kind, rest, entry string, read func() ([]byte, error), tex textureEntry, addNS func(string)) bool {
	switch kind {
	case "lang":
		if !strings.HasSuffix(rest, ".json") {
			return false
		}
		data, err := read()
		if err != nil || len(data) > 8<<20 {
			return false
		}
		if s.addLang(ns, strings.TrimSuffix(rest, ".json"), data) {
			addNS(ns)
			return true
		}
	case "textures":
		if !strings.HasSuffix(rest, ".png") {
			return false
		}
		p := strings.TrimSuffix(rest, ".png")
		if p != "" {
			s.textures[ns+":"+p] = tex
			addNS(ns)
			return true
		}
	case "models", "blockstates":
		if !strings.HasSuffix(rest, ".json") {
			return false
		}
		data, err := read()
		if err != nil || len(data) > 4<<20 {
			return false
		}
		p := strings.TrimSuffix(rest, ".json")
		if p == "" {
			return false
		}
		if kind == "models" {
			s.models[ns+":"+p] = data
		} else {
			s.states[ns+":"+p] = data
		}
		addNS(ns)
		return true
	}
	return false
}
func (s *Store) scanJar(path, name string, addNS func(string)) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		s.issue("%s: 读取失败: %v", name, err)
		return false
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		s.issue("%s: 不是有效的压缩包: %v", name, err)
		return false
	}
	loaded := false
	for _, f := range zr.File {
		entry := strings.ReplaceAll(f.Name, "\\", "/")
		parts := strings.Split(entry, "/")
		if len(parts) < 4 || parts[0] != "assets" {
			continue
		}
		ns, kind, rest := parts[1], parts[2], strings.Join(parts[3:], "/")
		if kind == "lang" && len(parts) != 4 {
			continue
		}
		if s.addEntry(ns, kind, rest, entry, func() ([]byte, error) { return readZipEntry(f, 4<<20) }, textureEntry{jar: zr, name: name, file: f}, addNS) {
			loaded = true
		}
	}
	return loaded
}
func (s *Store) scanFolder(root, name string, addNS func(string)) bool {
	loaded := false
	_ = filepath.WalkDir(filepath.Join(root, "assets"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 4 || parts[0] != "assets" {
			return nil
		}
		ns, kind, rest := parts[1], parts[2], strings.Join(parts[3:], "/")
		read := func() ([]byte, error) { return os.ReadFile(path) }
		if s.addEntry(ns, kind, rest, filepath.ToSlash(rel), read, textureEntry{path: path}, addNS) {
			loaded = true
		}
		return nil
	})
	return loaded
}
func (s *Store) addLang(ns, locale string, data []byte) bool {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	flat := map[string]string{}
	flattenLang(raw, "", flat)
	if len(flat) == 0 {
		return false
	}
	loc := strings.ToLower(strings.ReplaceAll(locale, "-", "_"))
	byLoc := s.langs[ns]
	if byLoc == nil {
		byLoc = map[string]map[string]string{}
		s.langs[ns] = byLoc
	}
	if byLoc[loc] == nil {
		byLoc[loc] = map[string]string{}
	}
	for k, v := range flat {
		byLoc[loc][k] = v
	}
	return true
}
func flattenLang(in map[string]any, prefix string, out map[string]string) {
	for k, v := range in {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch x := v.(type) {
		case string:
			out[key] = x
		case map[string]any:
			flattenLang(x, key, out)
		}
	}
}
func (s *Store) BlockName(ns, block string) (string, bool) {
	if s == nil || ns == "" || block == "" {
		return "", false
	}
	if strings.ContainsRune(block, ':') {
		ns, block = splitRef(block)
	}
	byLoc := s.langs[ns]
	if byLoc == nil {
		return "", false
	}
	keys := []string{"block." + ns + "." + block, "block." + block, "item." + ns + "." + block}
	locales := []string{"zh_cn", "zh_tw", "en_us"}
	for loc := range byLoc {
		if loc != "zh_cn" && loc != "zh_tw" && loc != "en_us" {
			locales = append(locales, loc)
		}
	}
	sort.Strings(locales[3:])
	for _, loc := range locales {
		m := byLoc[loc]
		for _, key := range keys {
			if v := strings.TrimSpace(m[key]); v != "" {
				return v, true
			}
		}
	}
	return "", false
}
func (s *Store) Texture(ref string) image.Image {
	if s == nil {
		return nil
	}
	ref = normalizeRef(ref)
	if ref == "" {
		return nil
	}
	if v, ok := s.decoded.Load(ref); ok {
		dt := v.(decodedTexture)
		if dt.ok {
			return dt.img
		}
		return nil
	}
	img, ok := s.loadTexture(ref)
	s.decoded.Store(ref, decodedTexture{img: img, ok: ok})
	return img
}
func (s *Store) loadTexture(ref string) (image.Image, bool) {
	entry, ok := s.textures[ref]
	if !ok {
		return nil, false
	}
	var r io.Reader
	switch {
	case entry.jar != nil && entry.file != nil:
		rc, err := entry.file.Open()
		if err != nil {
			return nil, false
		}
		defer rc.Close()
		r = rc
	case entry.path != "":
		f, err := os.Open(entry.path)
		if err != nil {
			return nil, false
		}
		defer f.Close()
		r = f
	default:
		return nil, false
	}
	img, err := png.Decode(r)
	if err != nil {
		return nil, false
	}
	return img, true
}
func normalizeRef(ref string) string {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "#")
	if ref != "" && !strings.ContainsRune(ref, ':') {
		ref = "minecraft:" + ref
	}
	return ref
}
func splitRef(ref string) (ns, path string) {
	ref = normalizeRef(ref)
	if i := strings.IndexByte(ref, ':'); i >= 0 {
		return ref[:i], ref[i+1:]
	}
	return "minecraft", ref
}
