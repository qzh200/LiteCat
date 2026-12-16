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
	"maps"
	"os"
	"path/filepath"
	"slices"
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
type decodedTexture struct{ img image.Image }
type resolvedBlock struct {
	model BlockModel
	ok    bool
}
type nsSet map[string]bool

func (m nsSet) add(ns string) {
	if ns != "" {
		m[ns] = true
	}
}
func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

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
	s.vanilla, s.report.Dir = true, dir
	seen := nsSet{}
	s.scanDir(base, base, seen, func(rel string) (string, string, string, bool) {
		parts := strings.Split(rel, "/")
		return "minecraft", parts[0], strings.Join(parts[1:], "/"), true
	})
	if len(s.states) == 0 {
		return nil, fmt.Errorf("版本 %s 缺少方块数据", filepath.Base(dir))
	}
	s.finishReport(seen)
	return s, nil
}
func (s *Store) BlockIDs() []string {
	if s == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(s.states))
}

func (s *Store) EntityIDs() []string {
	if s == nil {
		return nil
	}
	seen := map[string]struct{}{}
	for ns, locales := range s.langs {
		prefix := "entity." + ns + "."
		for _, m := range locales {
			for key := range m {
				if rest, ok := strings.CutPrefix(key, prefix); ok && rest != "" && !strings.ContainsRune(rest, '.') {
					seen[ns+":"+strings.ToLower(rest)] = struct{}{}
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

var entityTextureAliases = func() map[string]string {
	m := map[string]string{}
	for _, pair := range strings.Fields("armor_stand=armorstand/wood boat=boat/oak chest_boat=chest_boat/oak player=player/wide/steve chest_minecart=chest/normal command_block_minecart=minecart furnace_minecart=minecart hopper_minecart=minecart spawner_minecart=minecart tnt_minecart=minecart elder_guardian=guardian_elder ender_dragon=enderdragon/dragon arrow=projectiles/arrow fishing_bobber=fishing_hook giant=zombie/zombie killer_bunny=rabbit/caerbannog llama_spit=llama/spit magma_cube=slime/magmacube mooshroom=cow/red_mooshroom polar_bear=bear/polarbear shulker_bullet=shulker/shulker skeleton_horse=horse/horse_skeleton tropical_fish=fish/tropical_a wither_skull=wither/wither zombie_horse=horse/horse_zombie") {
		k, v, _ := strings.Cut(pair, "=")
		m[k] = v
	}
	return m
}()

func entityTextureScore(rel, entity string) int {
	base := rel[strings.LastIndexByte(rel, '/')+1:]
	switch {
	case rel == entity:
		return 100
	case rel == entity+"/"+entity:
		return 95
	case base == entity:
		return 90
	case strings.HasPrefix(base, entity+"_"):
		return 70 - len(base)
	case strings.HasPrefix(rel, entity+"/"):
		return 60 - len(rel)
	}
	return 0
}

func (s *Store) EntityTexture(ns, entity string) image.Image {
	if strings.ContainsRune(entity, ':') {
		ns, entity = splitRef(entity)
	} else if ns == "" {
		ns = "minecraft"
	}
	entity = strings.ToLower(strings.TrimSpace(entity))
	if s == nil || entity == "" {
		return nil
	}
	key := ns + ":" + entity
	if v, ok := s.entityTex.Load(key); ok {
		ref, _ := v.(string)
		return s.Texture(ref)
	}
	prefix := ns + ":entity/"
	best := ""
	if alias, ok := entityTextureAliases[entity]; ok {
		if _, ok := s.textures[prefix+alias]; ok {
			best = prefix + alias
		}
	}
	if best == "" {
		bestScore := 0
		for k := range s.textures {
			if !strings.HasPrefix(k, prefix) {
				continue
			}
			score := entityTextureScore(k[len(prefix):], entity)
			if score > bestScore || score == bestScore && score > 0 && k < best {
				best, bestScore = k, score
			}
		}
	}
	s.entityTex.Store(key, best)
	return s.Texture(best)
}

func EntityIcon(id string) image.Image {
	ns, path := splitRef(id)
	if ns == "minecraft" {
		return VanillaStore().EntityTexture(ns, path)
	}
	return Active().EntityTexture(ns, path)
}
func setProp(out map[string]string, k, v string) map[string]string {
	if v == "" {
		return out
	}
	if out == nil {
		out = map[string]string{}
	}
	out[k] = v
	return out
}
func propsFromCond(cond string) map[string]string {
	var out map[string]string
	for part := range strings.SplitSeq(cond, ",") {
		k, vraw, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		vraw, _, _ = strings.Cut(vraw, "|")
		if k = strings.TrimSpace(k); k != "" {
			out = setProp(out, k, strings.TrimSpace(vraw))
		}
	}
	return out
}
func propsFromWhen(raw json.RawMessage) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var cond string
	if json.Unmarshal(raw, &cond) == nil {
		return propsFromCond(cond)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	for _, group := range []string{"OR", "AND"} {
		if g, ok := obj[group]; ok {
			var list []json.RawMessage
			if json.Unmarshal(g, &list) == nil && len(list) > 0 {
				return propsFromWhen(list[0])
			}
			return nil
		}
	}
	out := map[string]string{}
	for k, rv := range obj {
		var want string
		if json.Unmarshal(rv, &want) == nil {
			want, _, _ = strings.Cut(want, "|")
			out = setProp(out, k, strings.TrimSpace(want))
			continue
		}
		var list []string
		if json.Unmarshal(rv, &list) == nil && len(list) > 0 && strings.TrimSpace(list[0]) != "" {
			out = setProp(out, k, list[0])
		}
	}
	if len(out) == 0 {
		return nil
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
	var bs blockState
	if json.Unmarshal(data, &bs) != nil {
		return nil
	}
	if len(bs.Variants) > 0 {
		bestKey, bestScore := "", 1<<30
		for _, k := range sortedKeys(bs.Variants) {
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
	seen := nsSet{}
	for _, e := range entries {
		name := e.Name()
		full := filepath.Join(dir, name)
		info, err := os.Stat(full)
		if err != nil {
			continue
		}
		loaded := false
		if info.IsDir() {
			st, err := os.Stat(filepath.Join(full, "assets"))
			if err == nil && st.IsDir() {
				loaded = store.scanFolder(full, seen)
			}
		} else if ext := strings.ToLower(filepath.Ext(name)); ext == ".jar" || ext == ".zip" {
			loaded = store.scanJar(full, name, seen)
		}
		if loaded {
			store.report.Mods = append(store.report.Mods, name)
		}
	}
	store.finishReport(seen)
	globalMu.Lock()
	active = store
	globalMu.Unlock()
	return store.report, nil
}
func (s *Store) finishReport(seen nsSet) {
	s.report.Textures, s.report.Models, s.report.Blockstates = len(s.textures), len(s.models), len(s.states)
	s.report.Namespaces = slices.Sorted(maps.Keys(seen))
	for _, locales := range s.langs {
		s.report.Names += countPrefixed(locales["zh_cn"], "block.")
		s.report.NamesEn += countPrefixed(locales["en_us"], "block.")
	}
}
func countPrefixed(m map[string]string, prefix string) int {
	n := 0
	for key := range m {
		if strings.HasPrefix(key, prefix) {
			n++
		}
	}
	return n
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
func (s *Store) addEntry(ns, kind, rest string, read func() ([]byte, error), tex textureEntry, seen nsSet) bool {
	switch kind {
	case "textures":
		p, ok := strings.CutSuffix(rest, ".png")
		if !ok || p == "" {
			return false
		}
		s.textures[ns+":"+p] = tex
	case "lang":
		p, ok := strings.CutSuffix(rest, ".json")
		if !ok {
			return false
		}
		data, err := read()
		if err != nil || len(data) > 8<<20 || !s.addLang(ns, p, data) {
			return false
		}
	case "models", "blockstates":
		p, ok := strings.CutSuffix(rest, ".json")
		if !ok || p == "" {
			return false
		}
		data, err := read()
		if err != nil || len(data) > 4<<20 {
			return false
		}
		if kind == "models" {
			s.models[ns+":"+p] = data
		} else {
			s.states[ns+":"+p] = data
		}
	default:
		return false
	}
	seen.add(ns)
	return true
}
func splitAsset(rel string) (ns, kind, rest string, ok bool) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 4 || parts[0] != "assets" {
		return "", "", "", false
	}
	return parts[1], parts[2], strings.Join(parts[3:], "/"), true
}
func (s *Store) scanJar(path, name string, seen nsSet) bool {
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
		ns, kind, rest, ok := splitAsset(strings.ReplaceAll(f.Name, "\\", "/"))
		if !ok || kind == "lang" && strings.ContainsRune(rest, '/') {
			continue
		}
		read := func() ([]byte, error) { return readZipEntry(f, 4<<20) }
		if s.addEntry(ns, kind, rest, read, textureEntry{jar: zr, file: f}, seen) {
			loaded = true
		}
	}
	return loaded
}
func (s *Store) scanDir(base, root string, seen nsSet, parse func(string) (string, string, string, bool)) bool {
	loaded := false
	_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		ns, kind, rest, ok := parse(filepath.ToSlash(rel))
		if !ok {
			return nil
		}
		read := func() ([]byte, error) { return os.ReadFile(path) }
		if s.addEntry(ns, kind, rest, read, textureEntry{path: path}, seen) {
			loaded = true
		}
		return nil
	})
	return loaded
}
func (s *Store) scanFolder(root string, seen nsSet) bool {
	return s.scanDir(filepath.Join(root, "assets"), root, seen, splitAsset)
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
	if s.langs[ns] == nil {
		s.langs[ns] = map[string]map[string]string{}
	}
	if s.langs[ns][loc] == nil {
		s.langs[ns][loc] = map[string]string{}
	}
	maps.Copy(s.langs[ns][loc], flat)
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
func localeOrder(byLoc map[string]map[string]string) []string {
	locales := []string{"zh_cn", "zh_tw", "en_us"}
	for loc := range byLoc {
		if !slices.Contains(locales[:3], loc) {
			locales = append(locales, loc)
		}
	}
	slices.Sort(locales[3:])
	return locales
}
func (s *Store) BlockName(ns, block string) (string, bool) {
	if s == nil || ns == "" || block == "" {
		return "", false
	}
	if strings.ContainsRune(block, ':') {
		ns, block = splitRef(block)
	}
	return s.BlockNameLocale(ns, block, localeOrder(s.langs[ns])...)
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

// BlockNameLocale resolves only the requested locales so English-only stores cannot override localized fallbacks.
func (s *Store) BlockNameLocale(ns, block string, locales ...string) (string, bool) {
	if s == nil || ns == "" || block == "" || len(locales) == 0 {
		return "", false
	}
	if strings.ContainsRune(block, ':') {
		ns, block = splitRef(block)
	}
	return s.langText(ns, locales, "block."+ns+"."+block, "block."+block, "item."+ns+"."+block)
}

func (s *Store) EntityName(ns, entity string) (string, bool) {
	if s == nil || ns == "" || entity == "" {
		return "", false
	}
	if strings.ContainsRune(entity, ':') {
		ns, entity = splitRef(entity)
	}
	return s.langText(ns, localeOrder(s.langs[ns]), "entity."+ns+"."+entity, "entity."+entity)
}
func (s *Store) EntityNameLocale(ns, entity string, locales ...string) (string, bool) {
	if strings.ContainsRune(entity, ':') {
		ns, entity = splitRef(entity)
	}
	return s.langText(ns, locales, "entity."+ns+"."+entity, "entity."+entity)
}

var defaultPropPrefs = map[string]struct {
	want  string
	score int
}{
	"facing": {"north", 2}, "axis": {"y", 2}, "half": {"bottom", 4}, "type": {"bottom", 4},
	"shape": {"straight", 6}, "hinge": {"left", 1},
	"open": {"false", 3}, "powered": {"false", 3}, "lit": {"false", 3}, "waterlogged": {"false", 3},
	"in_wall": {"false", 3}, "attached": {"false", 3}, "hanging": {"false", 3}, "conditional": {"false", 3},
	"locked": {"false", 3}, "signal_fire": {"false", 3}, "persistent": {"false", 3}, "snowy": {"false", 3},
}
var dirProps = map[string]bool{"north": true, "south": true, "east": true, "west": true, "up": true, "down": true}

func defaultVariantScore(props map[string]string) int {
	score := 0
	for k, v := range props {
		if p, ok := defaultPropPrefs[k]; ok {
			if v != p.want {
				score += p.score
			}
		} else if dirProps[k] && v == "true" {
			score += 2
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
		return v.(decodedTexture).img
	}
	img := s.loadTexture(ref)
	s.decoded.Store(ref, decodedTexture{img: img})
	return img
}
func (s *Store) loadTexture(ref string) image.Image {
	entry, ok := s.textures[ref]
	if !ok {
		return nil
	}
	var rc io.ReadCloser
	var err error
	if entry.jar != nil && entry.file != nil {
		rc, err = entry.file.Open()
	} else if entry.path != "" {
		rc, err = os.Open(entry.path)
	} else {
		return nil
	}
	if err != nil {
		return nil
	}
	defer rc.Close()
	img, err := png.Decode(rc)
	if err != nil {
		return nil
	}
	return img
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
