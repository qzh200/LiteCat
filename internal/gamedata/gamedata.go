// Package gamedata downloads Minecraft client block assets into per-version folders.
package gamedata

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	parallelDownloadStartWorkers, parallelDownloadMaxWorkers  = 8, 16
	parallelDownloadChunk                                     = 1 << 20
	parallelMinSize, downloadMaxAttempts                      = 256 << 10, 4
	adaptiveInterval, adaptiveImproveRatio, adaptiveDropRatio = time.Second, 1.05, 0.6
	adaptiveProbeCooldown, adaptiveErrorCooldown              = 8, 4
)

type Source string

const (
	SourceMirror   Source = "mirror"
	SourceOfficial Source = "official"
)

func (s Source) Label() string {
	if s == SourceOfficial {
		return "官方源"
	}
	return "镜像源"
}

type VersionInfo struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	URL         string `json:"url"`
	ReleaseTime string `json:"releaseTime"`
}
type Progress struct {
	Phase       string
	Done, Total int64
}

func (p Progress) Percent() int {
	if p.Total <= 0 || p.Done <= 0 {
		return 0
	}
	return min(int(p.Done*100/p.Total), 100)
}

type Manager struct {
	Dir                 string
	HTTP                *http.Client
	MirrorBase          string
	OfficialManifestURL string
}

const (
	defaultMirrorBase   = "https://bmclapi2.bangbang93.com"
	defaultOfficialBase = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
)

func DefaultDir() string {
	if v := strings.TrimSpace(os.Getenv("LITECAT_VERSIONS")); v != "" {
		return v
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return filepath.Join(wd, "versions")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "versions")
	}
	return "versions"
}
func NewManager(dir string) *Manager {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &Manager{Dir: dir, HTTP: &http.Client{Timeout: 10 * time.Minute}, MirrorBase: defaultMirrorBase, OfficialManifestURL: defaultOfficialBase}
}
func (m *Manager) client() *http.Client {
	if m.HTTP != nil {
		return m.HTTP
	}
	return http.DefaultClient
}
func (m *Manager) doGet(ctx context.Context, rawURL string, headers ...string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LiteCat")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return m.client().Do(req)
}
func wrapDownload(label string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s下载客户端: %w", label, err)
}
func validVersionID(id string) bool {
	return id != "" && id != "." && id != ".." && len(id) <= 128 &&
		strings.Trim(id, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-+") == ""
}
func (m *Manager) VersionDir(id string) string { return filepath.Join(m.Dir, id) }
func isDir(path string) bool                   { st, err := os.Stat(path); return err == nil && st.IsDir() }
func (m *Manager) IsInstalled(id string) bool {
	return m != nil && validVersionID(id) && isDir(filepath.Join(m.Dir, id, "assets", "minecraft", "blockstates"))
}
func (m *Manager) Installed() []string {
	if m == nil {
		return nil
	}
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && m.IsInstalled(e.Name()) {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out
}
func (m *Manager) currentPath() string { return filepath.Join(m.Dir, "current.txt") }
func (m *Manager) Current() string {
	if m == nil {
		return ""
	}
	if data, err := os.ReadFile(m.currentPath()); err == nil {
		id := strings.TrimSpace(string(data))
		if m.IsInstalled(id) {
			return id
		}
	}
	return ""
}
func (m *Manager) SetCurrent(id string) error {
	if m == nil {
		return errors.New("版本管理器为空")
	}
	if id == "" {
		if err := os.Remove(m.currentPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if !m.IsInstalled(id) {
		return fmt.Errorf("版本 %s 尚未安装", id)
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.currentPath(), []byte(id+"\n"), 0o644)
}
func (m *Manager) manifestURL(source Source) (string, error) {
	if source == SourceOfficial {
		if strings.TrimSpace(m.OfficialManifestURL) == "" {
			return "", errors.New("缺少官方版本清单地址")
		}
		return m.OfficialManifestURL, nil
	}
	if strings.TrimSpace(m.MirrorBase) == "" {
		return "", errors.New("缺少镜像地址")
	}
	return strings.TrimRight(m.MirrorBase, "/") + "/mc/game/version_manifest_v2.json", nil
}
func (m *Manager) manifestCachePath(source Source) string {
	return filepath.Join(m.Dir, "manifest-"+string(source)+".json")
}
func (m *Manager) getBytes(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	resp, err := m.doGet(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("响应数据过大")
	}
	return data, nil
}
func parseManifest(data []byte) ([]VersionInfo, error) {
	var mf struct{ Versions []VersionInfo }
	if err := json.Unmarshal(data, &mf); err != nil {
		return nil, fmt.Errorf("解析版本列表失败: %w", err)
	}
	if len(mf.Versions) == 0 {
		return nil, errors.New("版本列表为空")
	}
	return mf.Versions, nil
}
func (m *Manager) FetchManifest(ctx context.Context, source Source) ([]VersionInfo, error) {
	rawURL, err := m.manifestURL(source)
	if err != nil {
		return nil, err
	}
	data, err := m.getBytes(ctx, rawURL, 16<<20)
	if err != nil {
		if cached, cerr := os.ReadFile(m.manifestCachePath(source)); cerr == nil {
			if versions, perr := parseManifest(cached); perr == nil {
				return versions, nil
			}
		}
		return nil, fmt.Errorf("%s版本列表: %w", source.Label(), err)
	}
	versions, err := parseManifest(data)
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(m.Dir, 0o755)
	_ = os.WriteFile(m.manifestCachePath(source), data, 0o644)
	return versions, nil
}

// Manifest tries the mirror first and falls back to the official source.
func (m *Manager) Manifest(ctx context.Context) ([]VersionInfo, Source, error) {
	var errs []string
	for _, source := range []Source{SourceMirror, SourceOfficial} {
		versions, err := m.FetchManifest(ctx, source)
		if err == nil && len(versions) > 0 {
			return versions, source, nil
		}
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	return nil, SourceMirror, fmt.Errorf("无法获取版本列表：%s", strings.Join(errs, "；"))
}
func (m *Manager) clientURL(ctx context.Context, id string, source Source) (string, error) {
	switch source {
	case SourceOfficial:
		versions, err := m.FetchManifest(ctx, SourceOfficial)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(versions, func(v VersionInfo) bool { return v.ID == id })
		if i < 0 || versions[i].URL == "" {
			return "", fmt.Errorf("官方版本列表中没有 %s", id)
		}
		data, err := m.getBytes(ctx, versions[i].URL, 8<<20)
		if err != nil {
			return "", fmt.Errorf("版本信息: %w", err)
		}
		var vj struct {
			Downloads struct{ Client struct{ URL string } }
		}
		if err := json.Unmarshal(data, &vj); err != nil {
			return "", fmt.Errorf("解析版本信息失败: %w", err)
		}
		if vj.Downloads.Client.URL == "" {
			return "", errors.New("版本信息缺少客户端下载地址")
		}
		return vj.Downloads.Client.URL, nil
	case SourceMirror:
		base := strings.TrimRight(m.MirrorBase, "/")
		if base == "" {
			return "", errors.New("缺少镜像地址")
		}
		escaped := url.PathEscape(id)
		if _, err := m.getBytes(ctx, base+"/version/"+escaped+"/json", 8<<20); err != nil {
			return "", fmt.Errorf("镜像版本信息: %w", err)
		}
		return base + "/version/" + escaped + "/client", nil
	default:
		return "", fmt.Errorf("未知下载源 %q", source)
	}
}
func keepAsset(name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, "assets/minecraft/")
	if !ok || strings.Contains(name, "\\") {
		return "", false
	}
	for _, part := range strings.Split(rest, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	switch {
	case strings.HasSuffix(rest, ".json") && (strings.HasPrefix(rest, "blockstates/") || strings.HasPrefix(rest, "models/")):
	case strings.HasSuffix(rest, ".png") && (strings.HasPrefix(rest, "textures/block/") || strings.HasPrefix(rest, "textures/entity/")):
	case rest == "lang/zh_cn.json" || rest == "lang/en_us.json":
	default:
		return "", false
	}
	return rest, true
}

type extractStats struct{ Blockstates, Models, Textures, Lang int }

func extractClient(jarPath, destDir string, progress func(Progress)) (extractStats, error) {
	var stats extractStats
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return stats, fmt.Errorf("不是有效的 client.jar: %w", err)
	}
	defer zr.Close()
	var total int64
	matched := 0
	for _, f := range zr.File {
		if _, ok := keepAsset(strings.ReplaceAll(f.Name, "\\", "/")); ok {
			matched++
			total += int64(f.UncompressedSize64)
		}
	}
	if matched == 0 {
		return stats, errors.New("客户端中未找到方块模型数据（仅支持 1.13 及以上版本）")
	}
	var done int64
	const maxEntry = 64 << 20
	for _, f := range zr.File {
		rel, ok := keepAsset(strings.ReplaceAll(f.Name, "\\", "/"))
		if !ok {
			continue
		}
		if f.UncompressedSize64 > maxEntry {
			return stats, fmt.Errorf("资源文件过大: %s", f.Name)
		}
		target := filepath.Join(destDir, "assets", "minecraft", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return stats, err
		}
		rc, err := f.Open()
		if err != nil {
			return stats, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxEntry+1))
		rc.Close()
		if err != nil {
			return stats, err
		}
		if int64(len(data)) > maxEntry {
			return stats, fmt.Errorf("资源文件过大: %s", f.Name)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return stats, err
		}
		done += int64(len(data))
		switch {
		case strings.HasPrefix(rel, "blockstates/"):
			stats.Blockstates++
		case strings.HasPrefix(rel, "models/"):
			stats.Models++
		case strings.HasPrefix(rel, "textures/"):
			stats.Textures++
		case strings.HasPrefix(rel, "lang/"):
			stats.Lang++
		}
		if progress != nil {
			progress(Progress{Phase: "解压模型资源", Done: done, Total: total})
		}
	}
	if stats.Blockstates == 0 {
		return stats, errors.New("客户端中未找到方块状态数据")
	}
	return stats, nil
}
func (m *Manager) Install(ctx context.Context, id string, source Source, progress func(Progress)) error {
	if !validVersionID(id) {
		return fmt.Errorf("无效的版本号: %q", id)
	}
	if strings.TrimSpace(m.Dir) == "" {
		return errors.New("版本目录为空")
	}
	if progress == nil {
		progress = func(Progress) {}
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	progress(Progress{Phase: "获取版本信息"})
	clientURL, err := m.clientURL(ctx, id, source)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(m.Dir, ".download-"+id+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	jarPath := filepath.Join(tmp, "client.jar")
	if err := m.downloadClient(ctx, clientURL, jarPath, source.Label(), progress); err != nil {
		return err
	}
	progress(Progress{Phase: "解压模型资源"})
	if _, err := extractClient(jarPath, tmp, progress); err != nil {
		return err
	}
	_ = os.Remove(jarPath)
	dest := filepath.Join(m.Dir, id)
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return fmt.Errorf("保存版本资源失败: %w", err)
	}
	return nil
}

// downloadClient downloads the client jar with parallel range workers when supported.
func (m *Manager) downloadClient(ctx context.Context, rawURL, dest, label string, progress func(Progress)) error {
	if progress == nil {
		progress = func(Progress) {}
	}
	resp, err := m.doGet(ctx, rawURL, "Accept-Encoding", "identity", "Range", "bytes=0-0")
	if err != nil {
		return wrapDownload(label, err)
	}
	if resp.StatusCode == http.StatusOK {
		err := saveStream(resp, dest, progress)
		resp.Body.Close()
		return wrapDownload(label, err)
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return fmt.Errorf("%s下载客户端: HTTP %d", label, resp.StatusCode)
	}
	resolvedURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		resolvedURL = resp.Request.URL.String()
	}
	_, _, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
	resp.Body.Close()
	if !ok || total <= parallelMinSize {
		resp, err := m.doGet(ctx, rawURL, "Accept-Encoding", "identity")
		if err != nil {
			return wrapDownload(label, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("%s下载客户端: HTTP %d", label, resp.StatusCode)
		}
		return wrapDownload(label, saveStream(resp, dest, progress))
	}
	return wrapDownload(label, m.downloadRanges(ctx, rawURL, resolvedURL, dest, total, progress))
}
func saveStream(resp *http.Response, dest string, progress func(Progress)) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	var done int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			done += int64(n)
			progress(Progress{Phase: "下载客户端", Done: done, Total: resp.ContentLength})
		}
		if rerr == io.EOF {
			return f.Close()
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
}
func (m *Manager) downloadRanges(ctx context.Context, rawURL, resolvedURL, dest string, total int64, progress func(Progress)) error {
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if err := f.Truncate(total); err != nil {
		f.Close()
		return err
	}
	dlCtx, cancel := context.WithCancelCause(ctx)
	var done, next atomic.Int64
	var progressMu sync.Mutex
	report := func() {
		progressMu.Lock()
		progress(Progress{Phase: "下载客户端", Done: done.Load(), Total: total})
		progressMu.Unlock()
	}
	chunks := (total + parallelDownloadChunk - 1) / parallelDownloadChunk
	limit := min(int64(parallelDownloadMaxWorkers), chunks)
	limiter := newAdaptiveLimiter(int(min(int64(parallelDownloadStartWorkers), limit)), int(limit))
	go func() { <-dlCtx.Done(); limiter.wakeAll() }()
	var wg sync.WaitGroup
	for range limit {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 32<<10)
			for limiter.acquire(dlCtx) {
				start := next.Add(parallelDownloadChunk) - parallelDownloadChunk
				if start >= total {
					limiter.release()
					return
				}
				end := min(start+parallelDownloadChunk, total)
				err := m.downloadRange(dlCtx, rawURL, resolvedURL, f, buf, start, end, total, &done, report, limiter)
				limiter.release()
				if err != nil {
					cancel(err)
					return
				}
			}
		}()
	}
	workerDone := make(chan struct{})
	go func() { wg.Wait(); close(workerDone) }()
	ticker := time.NewTicker(adaptiveInterval)
	defer ticker.Stop()
	lastBytes, lastTime := int64(0), time.Now()
observe:
	for {
		select {
		case <-workerDone:
			break observe
		case now := <-ticker.C:
			got := done.Load()
			delta := got - lastBytes
			elapsed := now.Sub(lastTime).Seconds()
			lastBytes, lastTime = got, now
			if elapsed <= 0 || delta <= 0 {
				continue
			}
			backlog := total-got > int64(parallelDownloadChunk)*int64(limiter.currentLimit())
			limiter.observe(float64(delta)/elapsed, backlog)
		}
	}
	cause := context.Cause(dlCtx)
	cancel(nil)
	closeErr := f.Close()
	if cause != nil && cause != context.Cause(ctx) {
		return cause
	}
	if err := ctx.Err(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	if got := done.Load(); got != total {
		return fmt.Errorf("下载不完整: %d/%d", got, total)
	}
	return nil
}
func (m *Manager) downloadRange(ctx context.Context, rawURL, resolvedURL string, f *os.File, buf []byte, start, end, total int64, done *atomic.Int64, report func(), limiter *adaptiveLimiter) error {
	var lastErr error
	var wait time.Duration
	retry := func(err error, rateLimited bool) { limiter.noteRetry(rateLimited); lastErr = err }
attempts:
	for attempt := range downloadMaxAttempts {
		if wait > 0 || attempt > 0 {
			if wait == 0 {
				wait = time.Duration(attempt) * 500 * time.Millisecond
			}
			if err := sleepContext(ctx, wait); err != nil {
				return err
			}
			wait = 0
		}
		target := resolvedURL
		if attempt > 0 {
			target = rawURL // refresh expired redirect/signed URLs
		}
		resp, err := m.doGet(ctx, target, "Accept-Encoding", "identity", "Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
		if err != nil {
			retry(err, false)
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			wait = retryAfter(resp.Header, time.Duration(attempt+1)*time.Second)
			resp.Body.Close()
			retry(errors.New("HTTP 429"), true)
			continue
		}
		if resp.StatusCode != http.StatusPartialContent {
			resp.Body.Close()
			retry(fmt.Errorf("HTTP %d", resp.StatusCode), false)
			continue
		}
		dataRange := resp.Header.Get("Content-Range")
		rStart, rEnd, rTotal, ok := parseContentRange(dataRange)
		if !ok || rStart != start || rEnd != end-1 || rTotal != total {
			resp.Body.Close()
			retry(fmt.Errorf("范围响应不匹配: %q", dataRange), false)
			continue
		}
		var written int64
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.WriteAt(buf[:n], start+written); werr != nil {
					resp.Body.Close()
					return werr
				}
				written += int64(n)
				done.Add(int64(n))
				report()
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				resp.Body.Close()
				done.Add(-written)
				retry(rerr, false)
				continue attempts
			}
		}
		resp.Body.Close()
		if written == end-start {
			return nil
		}
		done.Add(-written)
		retry(fmt.Errorf("分块不完整: %d/%d", written, end-start), false)
	}
	return lastErr
}

// adaptiveLimiter adjusts in-flight range requests to observed throughput and retries.
type adaptiveLimiter struct {
	mu                                      sync.Mutex
	cond                                    *sync.Cond
	active, limit, max, prevLimit, cooldown int
	haveBaseline, justRaised                bool
	lastThroughput                          float64
	lastBackoff                             time.Time
}

func newAdaptiveLimiter(start, maxLimit int) *adaptiveLimiter {
	start = max(start, 1)
	l := &adaptiveLimiter{limit: start, max: max(maxLimit, start)}
	l.cond = sync.NewCond(&l.mu)
	return l
}
func (l *adaptiveLimiter) acquire(ctx context.Context) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for l.active >= l.limit && ctx.Err() == nil {
		l.cond.Wait()
	}
	if ctx.Err() != nil {
		return false
	}
	l.active++
	return true
}
func (l *adaptiveLimiter) release()          { l.mu.Lock(); l.active--; l.cond.Signal(); l.mu.Unlock() }
func (l *adaptiveLimiter) wakeAll()          { l.mu.Lock(); l.cond.Broadcast(); l.mu.Unlock() }
func (l *adaptiveLimiter) currentLimit() int { l.mu.Lock(); defer l.mu.Unlock(); return l.limit }
func (l *adaptiveLimiter) raise() {
	if l.limit < l.max {
		l.limit++
		l.justRaised = true
		l.cond.Broadcast()
	}
}
func (l *adaptiveLimiter) observe(throughput float64, backlog bool) {
	if throughput <= 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cooldown > 0 {
		if backlog {
			l.cooldown--
		}
		return
	}
	if !backlog {
		return
	}
	if !l.haveBaseline {
		l.haveBaseline, l.lastThroughput, l.prevLimit = true, throughput, l.limit
		l.raise()
		return
	}
	if l.justRaised {
		l.justRaised = false
		switch {
		case throughput >= l.lastThroughput*adaptiveImproveRatio:
			l.lastThroughput, l.prevLimit = throughput, l.limit
			l.raise()
		case throughput < l.lastThroughput*adaptiveDropRatio:
			l.limit = max(l.limit/2, 1)
			l.haveBaseline, l.cooldown = false, adaptiveProbeCooldown
		default:
			l.limit = l.prevLimit
			l.haveBaseline, l.cooldown = false, adaptiveProbeCooldown
		}
		return
	}
	if throughput < l.lastThroughput*adaptiveDropRatio && l.limit > 1 {
		l.limit--
		l.haveBaseline, l.cooldown = false, adaptiveProbeCooldown
		return
	}
	l.lastThroughput = throughput
}
func (l *adaptiveLimiter) noteRetry(rateLimited bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !l.lastBackoff.IsZero() && now.Sub(l.lastBackoff) < time.Second {
		return
	}
	next := l.limit - 1
	if rateLimited {
		next = l.limit / 2
	}
	l.limit = max(next, 1)
	l.lastBackoff, l.haveBaseline, l.justRaised, l.cooldown = now, false, false, adaptiveErrorCooldown
}
func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func retryAfter(h http.Header, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		raw = strings.TrimSpace(h.Get("X-RateLimit-Reset-short"))
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return min(time.Duration(secs)*time.Second, 30*time.Second)
	}
	if when, err := http.ParseTime(raw); err == nil {
		if d := time.Until(when); d > 0 && d <= 30*time.Second {
			return d
		}
	}
	return fallback
}
func parseContentRange(v string) (start, end, total int64, ok bool) {
	rest, prefixOK := strings.CutPrefix(strings.TrimSpace(v), "bytes ")
	span, totalPart, slashOK := strings.Cut(rest, "/")
	startPart, endPart, dashOK := strings.Cut(span, "-")
	if !prefixOK || !slashOK || !dashOK {
		return 0, 0, 0, false
	}
	start, errStart := strconv.ParseInt(startPart, 10, 64)
	end, errEnd := strconv.ParseInt(endPart, 10, 64)
	total, errTotal := strconv.ParseInt(totalPart, 10, 64)
	if errStart != nil || errEnd != nil || errTotal != nil || total <= 0 || start < 0 || end < start || end >= total {
		return 0, 0, 0, false
	}
	return start, end, total, true
}
