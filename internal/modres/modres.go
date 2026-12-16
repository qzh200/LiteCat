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
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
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
	entityTex  sync.Map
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
	globalMu          sync.RWMutex
	active            = newStore(0)
	generation        uint64
	vanillaActive     atomic.Pointer[Store]
	vanillaGeneration atomic.Uint64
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
func Reset() {
	globalMu.Lock()
	generation++
	active = newStore(generation)
	globalMu.Unlock()
}
func SetVanillaStore(s *Store) {
	vanillaGeneration.Add(1)
	vanillaActive.Store(s)
}
func VanillaStore() *Store { return vanillaActive.Load() }
func VanillaGeneration() uint64 {
	return vanillaGeneration.Load()
}
func LoadOfficialDir(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("版本目录为空")
	}
	base := filepath.Join(dir, "assets", "minecraft")
	if st, err := os.Stat(filepath.Join(base, "blockstates")); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("版本资源缺失: %s", filepath.Join(base, "blockstates"))
	}
	s := newStore(0)
	s.vanilla = true
	s.report.Dir = dir
	seenNS := map[string]bool{}
	addNS := func(ns string) {
		if ns != "" {
			seenNS[ns] = true
		}
	}
	_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 2 {
			return nil
		}
		kind, rest := parts[0], strings.Join(parts[1:], "/")
		if kind != "blockstates" && kind != "models" && kind != "textures" && kind != "lang" {
			return nil
		}
		read := func() ([]byte, error) { return os.ReadFile(path) }
		s.addEntry("minecraft", kind, rest, filepath.ToSlash(rel), read, textureEntry{path: path}, addNS)
		return nil
	})
	if len(s.states) == 0 {
		return nil, fmt.Errorf("版本 %s 缺少方块数据", filepath.Base(dir))
	}
	s.finishReport(seenNS)
	return s, nil
}
func (s *Store) BlockIDs() []string {
	if s == nil {
		return nil
	}
	ids := make([]string, 0, len(s.states))
	for id := range s.states {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// EntityIDs returns every entity id described by this store's language files
// ("entity.<ns>.<path>"). Vanilla clients ship entity names in lang/en_us.json,
// so official versions and mod jars/folders can both contribute entities.
func (s *Store) EntityIDs() []string {
	if s == nil {
		return nil
	}
	seen := map[string]struct{}{}
	for ns, locales := range s.langs {
		prefix := "entity." + ns + "."
		for _, m := range locales {
			for key := range m {
				rest, ok := strings.CutPrefix(key, prefix)
				if !ok || rest == "" || strings.ContainsRune(rest, '.') {
					continue
				}
				seen[ns+":"+strings.ToLower(rest)] = struct{}{}
			}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

var entityTextureAliases = map[string]string{
	"armor_stand":            "armorstand/wood",
	"arrow":                  "projectiles/arrow",
	"boat":                   "boat/oak",
	"chest_boat":             "chest_boat/oak",
	"chest_minecart":         "chest/normal",
	"command_block_minecart": "minecart",
	"elder_guardian":         "guardian_elder",
	"ender_dragon":           "enderdragon/dragon",
	"fishing_bobber":         "fishing_hook",
	"furnace_minecart":       "minecart",
	"giant":                  "zombie/zombie",
	"hopper_minecart":        "minecart",
	"killer_bunny":           "rabbit/caerbannog",
	"llama_spit":             "llama/spit",
	"magma_cube":             "slime/magmacube",
	"mooshroom":              "cow/red_mooshroom",
	"player":                 "player/wide/steve",
	"polar_bear":             "bear/polarbear",
	"shulker_bullet":         "shulker/shulker",
	"skeleton_horse":         "horse/horse_skeleton",
	"spawner_minecart":       "minecart",
	"tnt_minecart":           "minecart",
	"tropical_fish":          "fish/tropical_a",
	"wither_skull":           "wither/wither",
	"zombie_horse":           "horse/horse_zombie",
}

// EntityTexture resolves a representative entity texture from this store.
// Official assets and mod jars/folders both store entity textures under
// textures/entity/, so exact, folder and alias matches cover both sources.
func (s *Store) EntityTexture(ns, entity string) image.Image {
	if s == nil || entity == "" {
		return nil
	}
	if strings.ContainsRune(entity, ':') {
		ns, entity = splitRef(entity)
	}
	if ns == "" {
		ns = "minecraft"
	}
	entity = strings.ToLower(strings.TrimSpace(entity))
	if entity == "" {
		return nil
	}
	cacheKey := ns + ":" + entity
	if v, ok := s.entityTex.Load(cacheKey); ok {
		ref := v.(string)
		if ref == "" {
			return nil
		}
		return s.Texture(ref)
	}
	best := s.resolveEntityTexture(ns, entity)
	s.entityTex.Store(cacheKey, best)
	if best == "" {
		return nil
	}
	return s.Texture(best)
}

func (s *Store) resolveEntityTexture(ns, entity string) string {
	prefix := ns + ":entity/"
	if alias, ok := entityTextureAliases[entity]; ok {
		if _, exists := s.textures[prefix+alias]; exists {
			return prefix + alias
		}
	}
	best, bestScore := "", 0
	for key := range s.textures {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		rel := strings.TrimPrefix(key, prefix)
		base := rel
		if i := strings.LastIndexByte(rel, '/'); i >= 0 {
			base = rel[i+1:]
		}
		score := 0
		switch {
		case rel == entity:
			score = 100
		case rel == entity+"/"+entity:
			score = 95
		case base == entity:
			score = 90
		case strings.HasPrefix(base, entity+"_"):
			score = 70 - len(base)
		case strings.HasPrefix(rel, entity+"/"):
			score = 60 - len(rel)
		}
		if score > bestScore || (score == bestScore && score > 0 && key < best) {
			best, bestScore = key, score
		}
	}
	return best
}

// EntityIcon resolves the default texture for an entity id, preferring the
// active official version for minecraft:* entities and loaded mods otherwise.
func EntityIcon(id string) image.Image {
	ns, path := splitRef(id)
	st := Active()
	if ns == "minecraft" {
		st = VanillaStore()
	}
	if st == nil {
		return nil
	}
	return st.EntityTexture(ns, path)
}
func propsFromCond(cond string) map[string]string {
	var out map[string]string
	for _, part := range strings.Split(cond, ",") {
		k, vraw, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if i := strings.IndexByte(vraw, '|'); i >= 0 {
			vraw = vraw[:i]
		}
		k, v := strings.TrimSpace(k), strings.TrimSpace(vraw)
		if k == "" || v == "" {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[k] = v
	}
	return out
}
func propsFromWhen(raw json.RawMessage) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var cond string
	if err := json.Unmarshal(raw, &cond); err == nil {
		return propsFromCond(cond)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil
	}
	var out map[string]string
	merge := func(src map[string]string) {
		for k, v := range src {
			if out == nil {
				out = map[string]string{}
			}
			out[k] = v
		}
	}
	for _, group := range []string{"OR", "AND"} {
		if g, ok := obj[group]; ok {
			var list []json.RawMessage
			if json.Unmarshal(g, &list) == nil && len(list) > 0 {
				merge(propsFromWhen(list[0]))
			}
			return out
		}
	}
	for k, rv := range obj {
		var want string
		if json.Unmarshal(rv, &want) == nil {
			if i := strings.IndexByte(want, '|'); i >= 0 {
				want = want[:i]
			}
			if want = strings.TrimSpace(want); want != "" {
				merge(map[string]string{k: want})
			}
			continue
		}
		var list []string
		if json.Unmarshal(rv, &list) == nil && len(list) > 0 && strings.TrimSpace(list[0]) != "" {
			merge(map[string]string{k: list[0]})
		}
	}
	return out
}
func (s *Store) DefaultProps(ns, block string) map[string]string {
	if s == nil {
		return nil
	}
	data, ok := s.states[ns+":"+block]
	if !ok {
		return nil
	}
	var bs struct {
		Variants  map[string]json.RawMessage `json:"variants"`
		Multipart []struct {
			When json.RawMessage `json:"when"`
		} `json:"multipart"`
	}
	if json.Unmarshal(data, &bs) != nil {
		return nil
	}
	if len(bs.Variants) > 0 {
		keys := make([]string, 0, len(bs.Variants))
		for k := range bs.Variants {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		bestKey, bestScore := "", 1<<30
		for _, k := range keys {
			if score := defaultVariantScore(parseVariantKey(k)); score < bestScore {
				bestKey, bestScore = k, score
			}
		}
		if props := parseVariantKey(bestKey); len(props) > 0 {
			return props
		}
		return nil
	}
	for _, part := range bs.Multipart {
		if props := propsFromWhen(part.When); len(props) > 0 {
			return props
		}
	}
	return nil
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
	locales := []string{"zh_cn", "zh_tw", "en_us"}
	if strings.ContainsRune(block, ':') {
		ns, block = splitRef(block)
	}
	byLoc := s.langs[ns]
	for loc := range byLoc {
		if loc != "zh_cn" && loc != "zh_tw" && loc != "en_us" {
			locales = append(locales, loc)
		}
	}
	sort.Strings(locales[3:])
	return s.BlockNameLocale(ns, block, locales...)
}

func (s *Store) langText(ns string, locales []string, keys ...string) (string, bool) {
	if s == nil || ns == "" || len(locales) == 0 {
		return "", false
	}
	byLoc := s.langs[ns]
	if byLoc == nil {
		return "", false
	}
	for _, loc := range locales {
		loc = strings.ToLower(strings.ReplaceAll(loc, "-", "_"))
		m := byLoc[loc]
		for _, key := range keys {
			if v := strings.TrimSpace(m[key]); v != "" {
				return v, true
			}
		}
	}
	return "", false
}

// BlockNameLocale resolves a block name only from the requested locales, in
// order. Runtime version stores may ship English-only language files, so
// callers that need Chinese can avoid overriding their own localized fallback.
func (s *Store) BlockNameLocale(ns, block string, locales ...string) (string, bool) {
	if s == nil || ns == "" || block == "" || len(locales) == 0 {
		return "", false
	}
	if strings.ContainsRune(block, ':') {
		ns, block = splitRef(block)
	}
	return s.langText(ns, locales, "block."+ns+"."+block, "block."+block, "item."+ns+"."+block)
}

// EntityName resolves an entity display name (zh_cn, zh_tw, en_us, then other
// loaded locales).
func (s *Store) EntityName(ns, entity string) (string, bool) {
	if s == nil || ns == "" || entity == "" {
		return "", false
	}
	locales := []string{"zh_cn", "zh_tw", "en_us"}
	if strings.ContainsRune(entity, ':') {
		ns, entity = splitRef(entity)
	}
	byLoc := s.langs[ns]
	for loc := range byLoc {
		if loc != "zh_cn" && loc != "zh_tw" && loc != "en_us" {
			locales = append(locales, loc)
		}
	}
	sort.Strings(locales[3:])
	return s.EntityNameLocale(ns, entity, locales...)
}
func (s *Store) EntityNameLocale(ns, entity string, locales ...string) (string, bool) {
	if s == nil || ns == "" || entity == "" || len(locales) == 0 {
		return "", false
	}
	if strings.ContainsRune(entity, ':') {
		ns, entity = splitRef(entity)
	}
	return s.langText(ns, locales, "entity."+ns+"."+entity, "entity."+entity)
}
func defaultVariantScore(props map[string]string) int {
	score := 0
	for k, v := range props {
		switch k {
		case "facing":
			if v != "north" {
				score += 2
			}
		case "half", "type":
			if v != "bottom" {
				score += 4
			}
		case "shape":
			if v != "straight" {
				score += 6
			}
		case "axis":
			if v != "y" {
				score += 2
			}
		case "hinge":
			if v != "left" {
				score += 1
			}
		case "open", "powered", "lit", "waterlogged", "in_wall", "attached", "hanging", "conditional", "locked", "signal_fire", "persistent", "snowy":
			if v != "false" {
				score += 3
			}
		case "north", "south", "east", "west", "up", "down":
			if v == "true" {
				score += 2
			}
		}
	}
	return score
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
