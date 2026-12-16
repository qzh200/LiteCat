// Package gamedata downloads Minecraft client block assets (blockstates,
// models, textures and language files) into per-version folders at runtime.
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
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	parallelDownloadStartWorkers = 8
	parallelDownloadMaxWorkers   = 16
	parallelDownloadChunk        = 1 << 20
	parallelMinSize              = 256 << 10
	downloadMaxAttempts          = 4
	adaptiveInterval             = time.Second
	adaptiveImproveRatio         = 1.05
	adaptiveDropRatio            = 0.6
	adaptiveProbeCooldown        = 8
	adaptiveErrorCooldown        = 4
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
	v := int(p.Done * 100 / p.Total)
	if v > 100 {
		v = 100
	}
	return v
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
	return &Manager{
		Dir:                 dir,
		HTTP:                &http.Client{Timeout: 10 * time.Minute},
		MirrorBase:          defaultMirrorBase,
		OfficialManifestURL: defaultOfficialBase,
	}
}

func (m *Manager) client() *http.Client {
	if m.HTTP != nil {
		return m.HTTP
	}
	return http.DefaultClient
}

func validVersionID(id string) bool {
	if id == "" || id == "." || id == ".." || len(id) > 128 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-' || r == '+':
		default:
			return false
		}
	}
	return true
}

func (m *Manager) VersionDir(id string) string { return filepath.Join(m.Dir, id) }

func (m *Manager) IsInstalled(id string) bool {
	if m == nil || !validVersionID(id) {
		return false
	}
	st, err := os.Stat(filepath.Join(m.Dir, id, "assets", "minecraft", "blockstates"))
	return err == nil && st.IsDir()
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
	sort.Strings(out)
	return out
}

func (m *Manager) currentPath() string { return filepath.Join(m.Dir, "current.txt") }

func (m *Manager) Current() string {
	if m == nil {
		return ""
	}
	data, err := os.ReadFile(m.currentPath())
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(data))
	if !m.IsInstalled(id) {
		return ""
	}
	return id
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LiteCat")
	resp, err := m.client().Do(req)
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
	var mf struct {
		Versions []VersionInfo `json:"versions"`
	}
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
		var versionURL string
		for _, v := range versions {
			if v.ID == id {
				versionURL = v.URL
				break
			}
		}
		if versionURL == "" {
			return "", fmt.Errorf("官方版本列表中没有 %s", id)
		}
		data, err := m.getBytes(ctx, versionURL, 8<<20)
		if err != nil {
			return "", fmt.Errorf("版本信息: %w", err)
		}
		var vj struct {
			Downloads struct {
				Client struct {
					URL string `json:"url"`
				} `json:"client"`
			} `json:"downloads"`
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
	const prefix = "assets/minecraft/"
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	if strings.Contains(name, "\\") {
		return "", false
	}
	rest := strings.TrimPrefix(name, prefix)
	for _, part := range strings.Split(rest, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	switch {
	case strings.HasPrefix(rest, "blockstates/") && strings.HasSuffix(rest, ".json"):
	case strings.HasPrefix(rest, "models/") && strings.HasSuffix(rest, ".json"):
	case strings.HasPrefix(rest, "textures/block/") && strings.HasSuffix(rest, ".png"):
	case strings.HasPrefix(rest, "textures/entity/") && strings.HasSuffix(rest, ".png"):
	case rest == "lang/zh_cn.json" || rest == "lang/en_us.json":
	default:
		return "", false
	}
	return rest, true
}

type extractStats struct {
	Blockstates int
	Models      int
	Textures    int
	Lang        int
}

func extractClient(jarPath, destDir string, progress func(Progress)) (extractStats, error) {
	var stats extractStats
	zr, err := zip.OpenReader(jarPath)
	if err != nil {
		return stats, fmt.Errorf("不是有效的 client.jar: %w", err)
	}
	defer zr.Close()
	type entry struct {
		file *zip.File
		rel  string
	}
	var entries []entry
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel, ok := keepAsset(strings.ReplaceAll(f.Name, "\\", "/"))
		if !ok {
			continue
		}
		entries = append(entries, entry{f, rel})
		total += int64(f.UncompressedSize64)
	}
	if len(entries) == 0 {
		return stats, errors.New("客户端中未找到方块模型数据（仅支持 1.13 及以上版本）")
	}
	var done int64
	const maxEntry = 64 << 20
	for _, e := range entries {
		if e.file.UncompressedSize64 > maxEntry {
			return stats, fmt.Errorf("资源文件过大: %s", e.file.Name)
		}
		target := filepath.Join(destDir, "assets", "minecraft", filepath.FromSlash(e.rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return stats, err
		}
		rc, err := e.file.Open()
		if err != nil {
			return stats, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxEntry+1))
		rc.Close()
		if err != nil {
			return stats, err
		}
		if int64(len(data)) > maxEntry {
			return stats, fmt.Errorf("资源文件过大: %s", e.file.Name)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return stats, err
		}
		done += int64(len(data))
		switch {
		case strings.HasPrefix(e.rel, "blockstates/"):
			stats.Blockstates++
		case strings.HasPrefix(e.rel, "models/"):
			stats.Models++
		case strings.HasPrefix(e.rel, "textures/"):
			stats.Textures++
		case strings.HasPrefix(e.rel, "lang/"):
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

// downloadClient downloads the client jar. Large files are fetched with
// parallel HTTP range workers sharing one preallocated file; servers without
// range support fall back to a single streaming response.
func (m *Manager) downloadClient(ctx context.Context, rawURL, dest, label string, progress func(Progress)) error {
	if progress == nil {
		progress = func(Progress) {}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LiteCat")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Range", "bytes=0-0")
	resp, err := m.client().Do(req)
	if err != nil {
		return fmt.Errorf("%s下载客户端: %w", label, err)
	}
	if resp.StatusCode == http.StatusOK {
		err := saveStream(resp, dest, progress)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("%s下载客户端: %w", label, err)
		}
		return nil
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return fmt.Errorf("%s下载客户端: HTTP %d", label, resp.StatusCode)
	}
	resolvedURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		resolvedURL = resp.Request.URL.String()
	}
	total, ok := parseContentRangeTotal(resp.Header.Get("Content-Range"))
	resp.Body.Close()
	if !ok || total <= parallelMinSize {
		if err := m.downloadSingle(ctx, rawURL, dest, progress); err != nil {
			return fmt.Errorf("%s下载客户端: %w", label, err)
		}
		return nil
	}
	if err := m.downloadRanges(ctx, rawURL, resolvedURL, dest, total, progress); err != nil {
		return fmt.Errorf("%s下载客户端: %w", label, err)
	}
	return nil
}

func (m *Manager) downloadSingle(ctx context.Context, rawURL, dest string, progress func(Progress)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LiteCat")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := m.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return saveStream(resp, dest, progress)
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
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	return f.Close()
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
	dlCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var done atomic.Int64
	var next atomic.Int64
	var progressMu sync.Mutex
	report := func() {
		progressMu.Lock()
		progress(Progress{Phase: "下载客户端", Done: done.Load(), Total: total})
		progressMu.Unlock()
	}
	chunks := (total + parallelDownloadChunk - 1) / parallelDownloadChunk
	maxWorkers, startWorkers := int64(parallelDownloadMaxWorkers), int64(parallelDownloadStartWorkers)
	if chunks < maxWorkers {
		maxWorkers = chunks
	}
	if startWorkers > maxWorkers {
		startWorkers = maxWorkers
	}
	limiter := newAdaptiveLimiter(int(startWorkers), int(maxWorkers))
	wakeDone := make(chan struct{})
	go func() {
		select {
		case <-dlCtx.Done():
			limiter.wakeAll()
		case <-wakeDone:
		}
	}()
	tickerStop := make(chan struct{})
	tickerDone := make(chan struct{})
	go func() {
		defer close(tickerDone)
		ticker := time.NewTicker(adaptiveInterval)
		defer ticker.Stop()
		lastBytes := int64(0)
		lastTime := time.Now()
		for {
			select {
			case <-tickerStop:
				return
			case now := <-ticker.C:
				if dlCtx.Err() != nil {
					return
				}
				got := done.Load()
				elapsed := now.Sub(lastTime).Seconds()
				delta := got - lastBytes
				lastBytes, lastTime = got, now
				if elapsed <= 0 || delta <= 0 {
					continue
				}
				remaining := total - got
				backlog := remaining > int64(parallelDownloadChunk)*int64(limiter.currentLimit())
				limiter.observe(float64(delta)/elapsed, backlog)
			}
		}
	}()
	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error
	fail := func(err error) {
		errOnce.Do(func() {
			firstErr = err
			cancel()
		})
	}
	for range maxWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 32<<10)
			for {
				if !limiter.acquire(dlCtx) {
					return
				}
				start := next.Add(parallelDownloadChunk) - parallelDownloadChunk
				if start >= total {
					limiter.release()
					return
				}
				end := start + parallelDownloadChunk
				if end > total {
					end = total
				}
				err := m.downloadRange(dlCtx, rawURL, resolvedURL, f, buf, start, end, total, &done, report, limiter)
				limiter.release()
				if err != nil {
					if dlCtx.Err() != nil {
						return
					}
					fail(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(tickerStop)
	<-tickerDone
	close(wakeDone)
	cancel()
	closeErr := f.Close()
	if firstErr != nil {
		return firstErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if got := done.Load(); got != total {
		return fmt.Errorf("下载不完整: %d/%d", got, total)
	}
	return nil
}

func (m *Manager) downloadRange(ctx context.Context, rawURL, resolvedURL string, f *os.File, buf []byte, start, end, total int64, done *atomic.Int64, report func(), limiter *adaptiveLimiter) error {
	size := end - start
	var lastErr error
	var wait time.Duration
	for attempt := range downloadMaxAttempts {
		if wait > 0 {
			if err := sleepContext(ctx, wait); err != nil {
				return err
			}
			wait = 0
		} else if attempt > 0 {
			if err := sleepContext(ctx, time.Duration(attempt)*500*time.Millisecond); err != nil {
				return err
			}
		}
		target := resolvedURL
		if attempt > 0 {
			// Re-request the original URL so expired redirect/signed URLs refresh.
			target = rawURL
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "LiteCat")
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
		resp, err := m.client().Do(req)
		if err != nil {
			limiter.noteRetry(false)
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			wait = retryAfter(resp.Header, time.Duration(attempt+1)*time.Second)
			resp.Body.Close()
			limiter.noteRetry(true)
			lastErr = errors.New("HTTP 429")
			continue
		}
		if resp.StatusCode != http.StatusPartialContent {
			limiter.noteRetry(false)
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			resp.Body.Close()
			continue
		}
		rStart, rEnd, rTotal, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || rStart != start || rEnd != end-1 || rTotal != total {
			limiter.noteRetry(false)
			lastErr = fmt.Errorf("范围响应不匹配: %q", resp.Header.Get("Content-Range"))
			resp.Body.Close()
			continue
		}
		var written int64
		readOK := true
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
				lastErr = rerr
				readOK = false
				break
			}
		}
		resp.Body.Close()
		if readOK && written == size {
			return nil
		}
		done.Add(-written)
		if readOK {
			lastErr = fmt.Errorf("分块不完整: %d/%d", written, size)
		}
		limiter.noteRetry(false)
	}
	if lastErr == nil {
		lastErr = errors.New("未知错误")
	}
	return lastErr
}

// adaptiveLimiter controls in-flight range requests. It probes higher
// concurrency one step at a time, keeps increases only when throughput
// improves, and backs off on throttling or network errors.
type adaptiveLimiter struct {
	mu             sync.Mutex
	cond           *sync.Cond
	active         int
	limit          int
	max            int
	haveBaseline   bool
	justRaised     bool
	lastThroughput float64
	prevLimit      int
	cooldown       int
	lastBackoff    time.Time
}

func newAdaptiveLimiter(start, max int) *adaptiveLimiter {
	if start < 1 {
		start = 1
	}
	if max < start {
		max = start
	}
	l := &adaptiveLimiter{limit: start, max: max}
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

func (l *adaptiveLimiter) release() {
	l.mu.Lock()
	l.active--
	l.cond.Signal()
	l.mu.Unlock()
}

func (l *adaptiveLimiter) wakeAll() {
	l.mu.Lock()
	l.cond.Broadcast()
	l.mu.Unlock()
}

func (l *adaptiveLimiter) currentLimit() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.limit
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
		l.haveBaseline = true
		l.lastThroughput = throughput
		l.prevLimit = l.limit
		if l.limit < l.max {
			l.limit++
			l.justRaised = true
			l.cond.Broadcast()
		}
		return
	}
	if l.justRaised {
		l.justRaised = false
		switch {
		case throughput >= l.lastThroughput*adaptiveImproveRatio:
			l.lastThroughput = throughput
			l.prevLimit = l.limit
			if l.limit < l.max {
				l.limit++
				l.justRaised = true
				l.cond.Broadcast()
			}
		case throughput < l.lastThroughput*adaptiveDropRatio:
			l.limit /= 2
			if l.limit < 1 {
				l.limit = 1
			}
			l.haveBaseline = false
			l.cooldown = adaptiveProbeCooldown
		default:
			l.limit = l.prevLimit
			l.haveBaseline = false
			l.cooldown = adaptiveProbeCooldown
		}
		return
	}
	if throughput < l.lastThroughput*adaptiveDropRatio && l.limit > 1 {
		l.limit--
		l.haveBaseline = false
		l.cooldown = adaptiveProbeCooldown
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
	l.lastBackoff = now
	if rateLimited {
		l.limit /= 2
		if l.limit < 1 {
			l.limit = 1
		}
	} else {
		l.limit--
		if l.limit < 1 {
			l.limit = 1
		}
	}
	l.haveBaseline = false
	l.justRaised = false
	l.cooldown = adaptiveErrorCooldown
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
		d := time.Duration(secs) * time.Second
		if d > 30*time.Second {
			d = 30 * time.Second
		}
		return d
	}
	if when, err := http.ParseTime(raw); err == nil {
		if d := time.Until(when); d > 0 && d <= 30*time.Second {
			return d
		}
	}
	return fallback
}

func parseContentRange(v string) (start, end, total int64, ok bool) {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "bytes ") {
		return 0, 0, 0, false
	}
	v = strings.TrimPrefix(v, "bytes ")
	slash := strings.IndexByte(v, '/')
	if slash < 0 {
		return 0, 0, 0, false
	}
	span, totalPart := v[:slash], v[slash+1:]
	dash := strings.IndexByte(span, '-')
	if dash < 0 {
		return 0, 0, 0, false
	}
	var err error
	if start, err = strconv.ParseInt(span[:dash], 10, 64); err != nil {
		return 0, 0, 0, false
	}
	if end, err = strconv.ParseInt(span[dash+1:], 10, 64); err != nil {
		return 0, 0, 0, false
	}
	if total, err = strconv.ParseInt(totalPart, 10, 64); err != nil || total <= 0 || start < 0 || end < start || end >= total {
		return 0, 0, 0, false
	}
	return start, end, total, true
}

func parseContentRangeTotal(v string) (int64, bool) {
	_, _, total, ok := parseContentRange(v)
	return total, ok
}
