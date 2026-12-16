package gamedata

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testClientJar(t *testing.T, withBlocks bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, data string) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if withBlocks {
		add("assets/minecraft/blockstates/stone.json", `{"variants":{"":{"model":"minecraft:block/stone"}}}`)
		add("assets/minecraft/models/block/stone.json", `{"parent":"minecraft:block/cube_all","textures":{"all":"minecraft:block/stone"}}`)
		add("assets/minecraft/textures/block/stone.png", "not-a-real-png")
		add("assets/minecraft/textures/entity/chest/normal.png", "not-a-real-png")
		add("assets/minecraft/lang/zh_cn.json", `{"block.minecraft.stone":"石头"}`)
		add("assets/minecraft/lang/en_us.json", `{"block.minecraft.stone":"Stone"}`)
	}
	add("assets/minecraft/textures/item/stick.png", "excluded")
	add("assets/minecraft/blockstates/../../evil.json", `{}`)
	add("META-INF/MANIFEST.MF", "Manifest-Version: 1.0")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type testServer struct {
	*httptest.Server
	jar        []byte
	failMirror bool
}

func newTestServer(t *testing.T, withBlocks bool) *testServer {
	t.Helper()
	ts := &testServer{jar: testClientJar(t, withBlocks)}
	mux := http.NewServeMux()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ts.failMirror && strings.HasPrefix(r.URL.Path, "/mirror/") {
			http.Error(w, "mirror down", http.StatusBadGateway)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	ts.Server = srv
	versionJSON := func() []byte {
		data, err := json.Marshal(map[string]any{
			"downloads": map[string]any{"client": map[string]any{"url": srv.URL + "/version/test-1/client"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	mux.HandleFunc("/mc/game/version_manifest_v2.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"latest": map[string]string{"release": "test-1"},
			"versions": []map[string]string{
				{"id": "test-snap", "type": "snapshot", "url": srv.URL + "/version/test-snap/json"},
				{"id": "test-1", "type": "release", "url": srv.URL + "/version/test-1/json"},
			},
		})
	})
	mux.HandleFunc("/mirror/mc/game/version_manifest_v2.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"versions": []map[string]string{{"id": "test-1", "type": "release", "url": srv.URL + "/version/test-1/json"}},
		})
	})
	mux.HandleFunc("/version/test-1/json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(versionJSON())
	})
	mux.HandleFunc("/mirror/version/test-1/json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(versionJSON())
	})
	mux.HandleFunc("/version/test-1/client", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(ts.jar)
	})
	mux.HandleFunc("/mirror/version/test-1/client", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(ts.jar)
	})
	t.Cleanup(srv.Close)
	return ts
}

func testManager(t *testing.T, ts *testServer) *Manager {
	t.Helper()
	m := NewManager(t.TempDir())
	m.HTTP = ts.Client()
	m.MirrorBase = ts.URL + "/mirror"
	m.OfficialManifestURL = ts.URL + "/mc/game/version_manifest_v2.json"
	return m
}

func TestManifestFallsBackToOfficialAndCaches(t *testing.T) {
	ts := newTestServer(t, true)
	m := testManager(t, ts)
	versions, source, err := m.Manifest(context.Background())
	if err != nil {
		t.Fatalf("Manifest: %v", err)
	}
	if source != SourceMirror || len(versions) != 1 || versions[0].ID != "test-1" {
		t.Fatalf("mirror manifest = %v %v", source, versions)
	}
	ts.failMirror = true
	if err := os.Remove(m.manifestCachePath(SourceMirror)); err != nil {
		t.Fatal(err)
	}
	versions, source, err = m.Manifest(context.Background())
	if err != nil {
		t.Fatalf("Manifest after mirror failure: %v", err)
	}
	if source != SourceOfficial || len(versions) != 2 {
		t.Fatalf("fallback manifest = %v %v", source, versions)
	}
	cache, err := os.ReadFile(m.manifestCachePath(SourceOfficial))
	if err != nil || !bytes.Contains(cache, []byte("test-snap")) {
		t.Fatalf("official manifest cache missing: %v", err)
	}
}

func TestInstallMirrorExtractsOnlyBlockAssets(t *testing.T) {
	ts := newTestServer(t, true)
	m := testManager(t, ts)
	var phases []string
	err := m.Install(context.Background(), "test-1", SourceMirror, func(p Progress) {
		if len(phases) == 0 || phases[len(phases)-1] != p.Phase {
			phases = append(phases, p.Phase)
		}
	})
	if err != nil {
		t.Fatalf("Install mirror: %v", err)
	}
	if !m.IsInstalled("test-1") || m.Installed()[0] != "test-1" {
		t.Fatalf("installed = %v", m.Installed())
	}
	base := filepath.Join(m.VersionDir("test-1"), "assets", "minecraft")
	for _, rel := range []string{
		"blockstates/stone.json", "models/block/stone.json", "textures/block/stone.png",
		"textures/entity/chest/normal.png", "lang/zh_cn.json", "lang/en_us.json",
	} {
		if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing extracted %s: %v", rel, err)
		}
	}
	for _, rel := range []string{"textures/item/stick.png", "blockstates/../../evil.json"} {
		if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(rel))); err == nil {
			t.Fatalf("unexpected extracted %s", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(m.VersionDir("test-1"), "client.jar")); err == nil {
		t.Fatal("client.jar should be removed after extraction")
	}
	if len(phases) < 2 || phases[0] != "获取版本信息" {
		t.Fatalf("progress phases = %v", phases)
	}
	if err := m.SetCurrent("test-1"); err != nil {
		t.Fatal(err)
	}
	if m.Current() != "test-1" {
		t.Fatalf("Current = %q", m.Current())
	}
	if err := m.SetCurrent(""); err != nil {
		t.Fatal(err)
	}
	if m.Current() != "" {
		t.Fatalf("Current after clear = %q", m.Current())
	}
}

func TestInstallOfficialUsesVersionJSONClientURL(t *testing.T) {
	ts := newTestServer(t, true)
	ts.failMirror = true
	m := testManager(t, ts)
	if err := m.Install(context.Background(), "test-1", SourceOfficial, nil); err != nil {
		t.Fatalf("Install official: %v", err)
	}
	if !m.IsInstalled("test-1") {
		t.Fatal("official install not installed")
	}
}

func TestDownloadClientParallelRangesReassemblesFile(t *testing.T) {
	data := make([]byte, 3*parallelDownloadChunk+12345)
	for i := range data {
		data[i] = byte(i*31 + i>>8)
	}
	var redirects atomic.Int32
	var rangeRequests atomic.Int32
	var mutex sync.Mutex
	paths := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		paths[r.URL.Path]++
		mutex.Unlock()
		switch r.URL.Path {
		case "/redirect/client.jar":
			redirects.Add(1)
			http.Redirect(w, r, "/cdn/client.jar", http.StatusFound)
		case "/cdn/client.jar":
			if r.Header.Get("Range") != "" {
				rangeRequests.Add(1)
			}
			http.ServeContent(w, r, "client.jar", time.Time{}, bytes.NewReader(data))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	m := NewManager(t.TempDir())
	m.HTTP = srv.Client()
	dest := filepath.Join(t.TempDir(), "client.jar")
	var maxDone, totalSeen atomic.Int64
	err := m.downloadClient(context.Background(), srv.URL+"/redirect/client.jar", dest, "镜像", func(p Progress) {
		if p.Total > 0 {
			totalSeen.Store(p.Total)
		}
		for {
			old := maxDone.Load()
			if p.Done <= old || maxDone.CompareAndSwap(old, p.Done) {
				break
			}
		}
	})
	if err != nil {
		t.Fatalf("downloadClient: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("downloaded bytes differ: got %d want %d", len(got), len(data))
	}
	if redirects.Load() != 1 {
		t.Fatalf("redirect resolved %d times, want 1", redirects.Load())
	}
	if gotRanges := rangeRequests.Load(); gotRanges < 2 {
		t.Fatalf("range requests = %d, want parallel chunks", gotRanges)
	}
	if totalSeen.Load() != int64(len(data)) || maxDone.Load() != int64(len(data)) {
		t.Fatalf("progress total=%d done=%d want %d", totalSeen.Load(), maxDone.Load(), len(data))
	}
	mutex.Lock()
	cdnHits := paths["/cdn/client.jar"]
	redirectHits := paths["/redirect/client.jar"]
	mutex.Unlock()
	if cdnHits != int(rangeRequests.Load()) || redirectHits != 1 {
		t.Fatalf("path hits cdn=%d ranges=%d redirect=%d", cdnHits, rangeRequests.Load(), redirectHits)
	}
}

func TestDownloadClientFallsBackWithoutRangeSupport(t *testing.T) {
	data := bytes.Repeat([]byte("lakeside-"), 40<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	m := NewManager(t.TempDir())
	m.HTTP = srv.Client()
	dest := filepath.Join(t.TempDir(), "client.jar")
	if err := m.downloadClient(context.Background(), srv.URL+"/client.jar", dest, "官方源", nil); err != nil {
		t.Fatalf("downloadClient: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("fallback bytes differ: got %d want %d", len(got), len(data))
	}
}

func TestAdaptiveLimiterRaisesBacksOffAndRecovers(t *testing.T) {
	l := newAdaptiveLimiter(4, 8)
	l.observe(1000, true) // baseline -> probe 5
	if got := l.currentLimit(); got != 5 {
		t.Fatalf("after baseline limit = %d, want 5", got)
	}
	l.observe(1100, true) // +10% accepted -> probe 6
	if got := l.currentLimit(); got != 6 {
		t.Fatalf("after improvement limit = %d, want 6", got)
	}
	l.observe(1050, true) // below +5% -> revert to 5 and cool down
	if got := l.currentLimit(); got != 5 {
		t.Fatalf("after plateau limit = %d, want 5", got)
	}
	l.observe(9000, true) // ignored during cooldown
	if got := l.currentLimit(); got != 5 {
		t.Fatalf("during cooldown limit = %d, want 5", got)
	}
	for range adaptiveProbeCooldown - 1 {
		l.observe(9000, true)
	}
	l.observe(2000, true) // cooldown over: new baseline -> probe 6
	if got := l.currentLimit(); got != 6 {
		t.Fatalf("after cooldown limit = %d, want 6", got)
	}
	l.noteRetry(true)
	if got := l.currentLimit(); got != 3 {
		t.Fatalf("after rate limit limit = %d, want 3", got)
	}
	fresh := newAdaptiveLimiter(4, 8)
	fresh.noteRetry(false)
	if got := fresh.currentLimit(); got != 3 {
		t.Fatalf("after network error limit = %d, want 3", got)
	}
	fresh.noteRetry(false)
	if got := fresh.currentLimit(); got != 3 {
		t.Fatalf("backoff guard failed: limit = %d, want 3", got)
	}
	drop := newAdaptiveLimiter(4, 8)
	drop.observe(1000, true)
	drop.observe(1100, true) // limit 6, prevLimit 5
	drop.observe(100, true)  // severe drop -> halve from 6 to 3
	if got := drop.currentLimit(); got != 3 {
		t.Fatalf("after severe drop limit = %d, want 3", got)
	}
}

func TestParseContentRange(t *testing.T) {
	start, end, total, ok := parseContentRange("bytes 10-19/100")
	if !ok || start != 10 || end != 19 || total != 100 {
		t.Fatalf("parse = %d %d %d %v", start, end, total, ok)
	}
	for _, bad := range []string{"", "items 0-1/2", "bytes 0-1/*", "bytes 5-2/10", "bytes 0-10/10"} {
		if _, _, _, ok := parseContentRange(bad); ok {
			t.Fatalf("accepted invalid range %q", bad)
		}
	}
}

func TestInstallRejectsInvalidVersionAndIncompleteJar(t *testing.T) {
	ts := newTestServer(t, false)
	m := testManager(t, ts)
	for _, id := range []string{"", "../x", "a/b", "a b"} {
		if err := m.Install(context.Background(), id, SourceMirror, nil); err == nil {
			t.Fatalf("Install accepted invalid id %q", id)
		}
	}
	if err := m.Install(context.Background(), "test-1", SourceMirror, nil); err == nil {
		t.Fatal("Install accepted a jar without blockstates")
	}
	if m.IsInstalled("test-1") {
		t.Fatal("failed install left version installed")
	}
}
