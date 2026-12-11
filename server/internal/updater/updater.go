package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/version"
)

const (
	SettingGitHubRepo   = "update_github_repo"
	SettingMirrorPrefix = "update_mirror_prefix"
	SettingAutoCheck    = "update_auto_check_enabled"
	SettingAutoApplySrv = "update_auto_apply_server"
)

type AssetInfo struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"download_url"`
	SHA256      string `json:"sha256,omitempty"`
}

type ReleaseInfo struct {
	CurrentServerVersion string            `json:"current_server_version"`
	CurrentCommit        string            `json:"current_commit"`
	CurrentBuildTime     string            `json:"current_build_time"`
	OS                   string            `json:"os"`
	Arch                 string            `json:"arch"`
	Repo                 string            `json:"repo"`
	MirrorPrefix         string            `json:"mirror_prefix"`
	AutoCheckEnabled     bool              `json:"auto_check_enabled"`
	LatestTag            string            `json:"latest_tag"`
	AppLatestTag         string            `json:"app_latest_tag,omitempty"`
	PublishedAt          string            `json:"published_at"`
	ReleaseURL           string            `json:"release_url"`
	ReleaseNotes         string            `json:"release_notes"`
	ServerHasUpdate      bool              `json:"server_has_update"`
	ServerAheadOfRemote  bool              `json:"server_ahead_of_remote,omitempty"`
	ServerAsset          *AssetInfo        `json:"server_asset,omitempty"`
	AppAsset             *AssetInfo        `json:"app_asset,omitempty"`
	Checksums            map[string]string `json:"checksums,omitempty"`
	HasRollbackBackup    bool              `json:"has_rollback_backup"`
	CheckedAt            time.Time         `json:"checked_at"`
	ETagHit              bool              `json:"etag_hit"`
}

type DownloadProgress struct {
	State            string `json:"state"` // idle | downloading | verifying | applying | done | error
	Asset            string `json:"asset,omitempty"`
	DownloadedBytes  int64  `json:"downloaded_bytes"`
	TotalBytes       int64  `json:"total_bytes"`
	ResumedFromBytes int64  `json:"resumed_from_bytes"`
	Percent          int    `json:"percent"`
	Message          string `json:"message,omitempty"`
}

type Manager struct {
	store          *db.Store
	dataDir        string
	apiBaseURL     string
	webBaseURL     string
	initialExePath string
	exePathFn      func() (string, error)
	restartFn      func()

	mu         sync.Mutex
	dlMu       sync.Mutex
	cached     *ReleaseInfo
	cachedAt   time.Time
	cachedRepo string
	cachedETag string

	progMu   sync.RWMutex
	progress DownloadProgress
}

func NewManager(store *db.Store, dataDir string) *Manager {
	initExe, _ := resolveSelfExecutable()
	m := &Manager{
		store:          store,
		dataDir:        dataDir,
		apiBaseURL:     "https://api.github.com",
		webBaseURL:     "https://github.com",
		initialExePath: initExe,
		progress:       DownloadProgress{State: "idle"},
	}
	m.exePathFn = func() (string, error) {
		if m.initialExePath != "" {
			return m.initialExePath, nil
		}
		return resolveSelfExecutable()
	}
	return m
}

// ExecutablePath returns the original executable path captured at startup (unaffected by in-place rename to .bak).
func (m *Manager) ExecutablePath() string {
	if p, err := m.exePathFn(); err == nil {
		return p
	}
	return ""
}

func (m *Manager) SetRestartHandler(fn func()) {
	m.restartFn = fn
}

func (m *Manager) TriggerRestart() {
	if m.restartFn != nil {
		go func() {
			time.Sleep(700 * time.Millisecond)
			m.restartFn()
		}()
	}
}

func (m *Manager) Progress() DownloadProgress {
	m.progMu.RLock()
	defer m.progMu.RUnlock()
	return m.progress
}

func (m *Manager) setProgress(p DownloadProgress) {
	m.progMu.Lock()
	m.progress = p
	m.progMu.Unlock()
}

func (m *Manager) Repo(ctx context.Context) string {
	r := strings.TrimSpace(m.store.GetSettingString(ctx, SettingGitHubRepo, version.DefaultGitHubRepo))
	r = strings.TrimPrefix(r, "https://github.com/")
	r = strings.TrimPrefix(r, "http://github.com/")
	r = strings.Trim(r, "/")
	if !strings.Contains(r, "/") {
		return version.DefaultGitHubRepo
	}
	return r
}

func (m *Manager) MirrorPrefix(ctx context.Context) string {
	return strings.TrimSpace(m.store.GetSettingString(ctx, SettingMirrorPrefix, ""))
}

func (m *Manager) applyMirror(rawURL, mirrorPrefix string) string {
	mp := strings.TrimSpace(mirrorPrefix)
	if mp == "" {
		return rawURL
	}
	if !strings.HasSuffix(mp, "/") {
		mp += "/"
	}
	return mp + rawURL
}

func (m *Manager) httpClient(ctx context.Context, timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if m.store != nil {
		if pURL := strings.TrimSpace(m.store.GetSettingString(ctx, "http_proxy_url", "")); pURL != "" {
			if u, err := url.Parse(pURL); err == nil {
				tr.Proxy = http.ProxyURL(u)
			}
		}
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

func expectedServerAssetName(goos, goarch string) string {
	name := fmt.Sprintf("familyagent-server-%s-%s", goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func resolveSelfExecutable() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real, nil
	}
	return p, nil
}

// CleanupTempFiles removes transient rollback swap files left after restart (keeps .bak for rollback).
func (m *Manager) CleanupTempFiles() {
	exe, err := m.exePathFn()
	if err != nil || exe == "" {
		return
	}
	_ = os.Remove(exe + ".rollback_tmp")
	_ = os.Remove(exe + ".new")
}

func (m *Manager) HasRollbackBackup() bool {
	exe, err := m.exePathFn()
	if err != nil || exe == "" {
		return false
	}
	_, err = os.Stat(exe + ".bak")
	return err == nil
}

// CheckLatest fetches the latest GitHub Release with ETag conditional caching (zero wasted quota on 304).
func (m *Manager) CheckLatest(ctx context.Context, force bool) (*ReleaseInfo, error) {
	repo := m.Repo(ctx)
	mirror := m.MirrorPrefix(ctx)
	autoCheck := m.store.GetSettingBool(ctx, SettingAutoCheck, true)

	m.mu.Lock()
	if !force && m.cached != nil && m.cachedRepo == repo && time.Since(m.cachedAt) < 15*time.Minute {
		cp := *m.cached
		cp.MirrorPrefix = mirror
		cp.AutoCheckEnabled = autoCheck
		cp.HasRollbackBackup = m.HasRollbackBackup()
		m.mu.Unlock()
		return &cp, nil
	}
	etag := ""
	if m.cachedRepo == repo {
		etag = m.cachedETag
	}
	m.mu.Unlock()

	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(m.apiBaseURL, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FamilyAgent/"+version.Version)
	if etag != "" && !force {
		req.Header.Set("If-None-Match", etag)
	}

	cli := m.httpClient(ctx, 20*time.Second)
	resp, err := cli.Do(req)
	if err != nil {
		// Fallback to rate-limit-free github.com/{repo}/releases/latest redirect (works with mirror_prefix too!)
		if fb, fbErr := m.checkLatestViaWebRedirect(ctx, repo, mirror, autoCheck); fbErr == nil {
			return fb, nil
		}
		return nil, fmt.Errorf("连接 GitHub Releases 失败（如在境内可配置代理或加速镜像前缀）: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		m.mu.Lock()
		if m.cached != nil {
			m.cachedAt = time.Now().UTC()
			cp := *m.cached
			cp.CheckedAt = m.cachedAt
			cp.ETagHit = true
			cp.MirrorPrefix = mirror
			cp.AutoCheckEnabled = autoCheck
			cp.HasRollbackBackup = m.HasRollbackBackup()
			m.mu.Unlock()
			return &cp, nil
		}
		m.mu.Unlock()
	}

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		// GitHub unauthenticated API rate limit (60/hr) or transient error: fall back cleanly to web redirect!
		if fb, fbErr := m.checkLatestViaWebRedirect(ctx, repo, mirror, autoCheck); fbErr == nil {
			return fb, nil
		}
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("仓库 %s 尚未发布任何 GitHub Release（请先推送 v* 标签或创建 Release）", repo)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("GitHub API 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var gh struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gh); err != nil {
		return nil, fmt.Errorf("解析 GitHub Release 响应失败: %w", err)
	}

	info := &ReleaseInfo{
		CurrentServerVersion: version.Version,
		CurrentCommit:        version.Commit,
		CurrentBuildTime:     version.BuildTime,
		OS:                   runtime.GOOS,
		Arch:                 runtime.GOARCH,
		Repo:                 repo,
		MirrorPrefix:         mirror,
		AutoCheckEnabled:     autoCheck,
		LatestTag:            strings.TrimSpace(gh.TagName),
		PublishedAt:          gh.PublishedAt,
		ReleaseURL:           gh.HTMLURL,
		ReleaseNotes:         gh.Body,
		ServerHasUpdate:      version.CompareSemver(gh.TagName, version.Version) > 0,
		ServerAheadOfRemote:  version.CompareSemver(gh.TagName, version.Version) < 0,
		Checksums:            map[string]string{},
		HasRollbackBackup:    m.HasRollbackBackup(),
		CheckedAt:            time.Now().UTC(),
	}

	targetSrvAsset := expectedServerAssetName(runtime.GOOS, runtime.GOARCH)
	var checksumURL string
	for _, a := range gh.Assets {
		switch a.Name {
		case targetSrvAsset:
			info.ServerAsset = &AssetInfo{Name: a.Name, Size: a.Size, DownloadURL: a.BrowserDownloadURL}
		case "familyagent-android-release.apk":
			info.AppAsset = &AssetInfo{Name: a.Name, Size: a.Size, DownloadURL: a.BrowserDownloadURL}
		case "checksums.txt":
			checksumURL = a.BrowserDownloadURL
		}
	}

	if info.AppAsset != nil {
		info.AppLatestTag = info.LatestTag
	}
	if checksumURL != "" {
		if sums, err := m.fetchChecksums(ctx, m.applyMirror(checksumURL, mirror)); err == nil {
			info.Checksums = sums
			if info.ServerAsset != nil {
				info.ServerAsset.SHA256 = sums[info.ServerAsset.Name]
			}
			if info.AppAsset != nil {
				info.AppAsset.SHA256 = sums[info.AppAsset.Name]
			}
		}
	}
	// If the latest release is server-only (no APK attached because android/ was unchanged),
	// locate the most recent earlier release that shipped an APK so up-to-date phones aren't prompted
	// while older phones can still catch up cleanly.
	if info.AppAsset == nil {
		if appTag, appAsset := m.findLatestAppAsset(ctx, repo, mirror); appAsset != nil {
			info.AppLatestTag = appTag
			info.AppAsset = appAsset
		}
	}

	m.mu.Lock()
	m.cached = info
	m.cachedAt = info.CheckedAt
	m.cachedRepo = repo
	if e := resp.Header.Get("ETag"); e != "" {
		m.cachedETag = e
	}
	cp := *info
	m.mu.Unlock()
	return &cp, nil
}

func (m *Manager) checkLatestViaWebRedirect(ctx context.Context, repo, mirror string, autoCheck bool) (*ReleaseInfo, error) {
	baseWeb := strings.TrimRight(m.webBaseURL, "/")
	latestURL := m.applyMirror(fmt.Sprintf("%s/%s/releases/latest", baseWeb, repo), mirror)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FamilyAgent/"+version.Version)

	cli := m.httpClient(ctx, 15*time.Second)
	cli.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	idx := strings.LastIndex(loc, "/tag/")
	if idx < 0 {
		return nil, fmt.Errorf("no release tag redirect found (status=%d)", resp.StatusCode)
	}
	tag := strings.TrimSpace(loc[idx+len("/tag/"):])
	if qIdx := strings.IndexAny(tag, "?#"); qIdx >= 0 {
		tag = tag[:qIdx]
	}
	if tag == "" {
		return nil, errors.New("empty release tag in redirect")
	}

	dlBase := fmt.Sprintf("%s/%s/releases/download/%s", baseWeb, repo, url.PathEscape(tag))
	srvName := expectedServerAssetName(runtime.GOOS, runtime.GOARCH)
	appName := "familyagent-android-release.apk"
	info := &ReleaseInfo{
		CurrentServerVersion: version.Version,
		CurrentCommit:        version.Commit,
		CurrentBuildTime:     version.BuildTime,
		OS:                   runtime.GOOS,
		Arch:                 runtime.GOARCH,
		Repo:                 repo,
		MirrorPrefix:         mirror,
		AutoCheckEnabled:     autoCheck,
		LatestTag:            tag,
		ReleaseURL:           fmt.Sprintf("%s/%s/releases/tag/%s", baseWeb, repo, url.PathEscape(tag)),
		ReleaseNotes:         "（已通过免限流镜像通道检测到新版本）",
		ServerHasUpdate:      version.CompareSemver(tag, version.Version) > 0,
		ServerAheadOfRemote:  version.CompareSemver(tag, version.Version) < 0,
		ServerAsset:          &AssetInfo{Name: srvName, DownloadURL: dlBase + "/" + srvName},
		AppAsset:             &AssetInfo{Name: appName, DownloadURL: dlBase + "/" + appName},
		Checksums:            map[string]string{},
		HasRollbackBackup:    m.HasRollbackBackup(),
		CheckedAt:            time.Now().UTC(),
	}
	if sums, err := m.fetchChecksums(ctx, m.applyMirror(dlBase+"/checksums.txt", mirror)); err == nil {
		info.Checksums = sums
		info.ServerAsset.SHA256 = sums[srvName]
		if appSum := strings.TrimSpace(sums[appName]); appSum != "" {
			info.AppAsset.SHA256 = appSum
			info.AppLatestTag = tag
		} else {
			// Server-only release omitted APK from checksums.txt
			info.AppAsset = nil
		}
	} else {
		info.AppLatestTag = tag
	}

	m.mu.Lock()
	m.cached = info
	m.cachedAt = info.CheckedAt
	m.cachedRepo = repo
	cp := *info
	m.mu.Unlock()
	return &cp, nil
}

func (m *Manager) fetchChecksums(ctx context.Context, rawURL string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FamilyAgent/"+version.Version)
	resp, err := m.httpClient(ctx, 15*time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("checksums status %d", resp.StatusCode)
	}
	out := make(map[string]string)
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 64*1024))
	for sc.Scan() {
		fields := strings.Fields(strings.TrimSpace(sc.Text()))
		if len(fields) >= 2 && len(fields[0]) == 64 {
			name := strings.TrimPrefix(fields[1], "*")
			out[name] = strings.ToLower(fields[0])
		}
	}
	return out, nil
}

func sanitizeTag(tag string) string {
	var b strings.Builder
	for _, r := range tag {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "latest"
	}
	return b.String()
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// downloadAssetIncremental downloads an asset with HTTP Range incremental resume & SHA-256 verification.
// If the file is already cached locally and matches expectedSHA256, zero bytes are re-downloaded.
func (m *Manager) downloadAssetIncremental(ctx context.Context, tag string, asset *AssetInfo, mirrorPrefix string) (string, error) {
	if asset == nil || asset.DownloadURL == "" {
		return "", errors.New("目标发版资产不存在")
	}
	// Serialize downloads so concurrent phone OTA requests never race on the same .part file.
	m.dlMu.Lock()
	defer m.dlMu.Unlock()

	dir := filepath.Join(m.dataDir, "updates", sanitizeTag(tag))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	finalPath := filepath.Join(dir, asset.Name)

	// Fast path: already downloaded and verified in local cache
	if st, err := os.Stat(finalPath); err == nil && st.Size() > 0 {
		if asset.SHA256 != "" {
			if sum, err := fileSHA256(finalPath); err == nil && strings.EqualFold(sum, asset.SHA256) {
				m.setProgress(DownloadProgress{
					State: "done", Asset: asset.Name, DownloadedBytes: st.Size(), TotalBytes: st.Size(), Percent: 100, Message: "命中本地已校验缓存",
				})
				return finalPath, nil
			}
			_ = os.Remove(finalPath)
		} else if asset.Size == 0 || st.Size() == asset.Size {
			return finalPath, nil
		}
	}

	partPath := finalPath + ".part"
	var existingBytes int64
	if st, err := os.Stat(partPath); err == nil && st.Size() > 0 {
		if asset.Size > 0 && st.Size() > asset.Size {
			_ = os.Remove(partPath)
		} else {
			existingBytes = st.Size()
		}
	}

	dlURL := m.applyMirror(asset.DownloadURL, mirrorPrefix)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "FamilyAgent/"+version.Version)
	if existingBytes > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existingBytes))
	}

	m.setProgress(DownloadProgress{
		State:            "downloading",
		Asset:            asset.Name,
		DownloadedBytes:  existingBytes,
		TotalBytes:       asset.Size,
		ResumedFromBytes: existingBytes,
		Message:          fmt.Sprintf("正在下载 %s…", asset.Name),
	})

	cli := m.httpClient(ctx, 10*time.Minute)
	resp, err := cli.Do(req)
	if err != nil {
		m.setProgress(DownloadProgress{State: "error", Asset: asset.Name, Message: err.Error()})
		return "", fmt.Errorf("下载更新包失败: %w", err)
	}
	defer resp.Body.Close()

	// Handle 416 Range Not Satisfiable (file already complete or changed)
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && existingBytes > 0 {
		_ = os.Remove(partPath)
		existingBytes = 0
		req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
		req2.Header.Set("User-Agent", "FamilyAgent/"+version.Version)
		resp.Body.Close()
		resp, err = cli.Do(req2)
		if err != nil {
			m.setProgress(DownloadProgress{State: "error", Asset: asset.Name, Message: err.Error()})
			return "", err
		}
		defer resp.Body.Close()
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		m.setProgress(DownloadProgress{State: "error", Asset: asset.Name, Message: fmt.Sprintf("HTTP %d", resp.StatusCode)})
		return "", fmt.Errorf("下载更新包返回 HTTP %d", resp.StatusCode)
	}

	var f *os.File
	var totalBytes int64 = asset.Size
	if resp.StatusCode == http.StatusPartialContent && existingBytes > 0 {
		f, err = os.OpenFile(partPath, os.O_WRONLY|os.O_APPEND, 0o600)
		if resp.ContentLength > 0 {
			totalBytes = existingBytes + resp.ContentLength
		}
	} else {
		existingBytes = 0
		f, err = os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if resp.ContentLength > 0 {
			totalBytes = resp.ContentLength
		}
	}
	if err != nil {
		return "", err
	}

	buf := make([]byte, 32*1024)
	downloaded := existingBytes
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				m.setProgress(DownloadProgress{State: "error", Asset: asset.Name, Message: wErr.Error()})
				return "", wErr
			}
			downloaded += int64(n)
			pct := 0
			if totalBytes > 0 {
				pct = int(downloaded * 100 / totalBytes)
				if pct > 99 {
					pct = 99
				}
			}
			m.setProgress(DownloadProgress{
				State:            "downloading",
				Asset:            asset.Name,
				DownloadedBytes:  downloaded,
				TotalBytes:       totalBytes,
				ResumedFromBytes: existingBytes,
				Percent:          pct,
				Message:          fmt.Sprintf("正在下载 %s (%d%%)", asset.Name, pct),
			})
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = f.Close()
			m.setProgress(DownloadProgress{State: "error", Asset: asset.Name, DownloadedBytes: downloaded, TotalBytes: totalBytes, Message: readErr.Error()})
			return "", fmt.Errorf("下载中断（已保留 %.1f KB 断点，重试将继续增量下载）: %w", float64(downloaded)/1024.0, readErr)
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}

	// Verify SHA-256 checksum when provided by release checksums.txt
	if asset.SHA256 != "" {
		m.setProgress(DownloadProgress{
			State: "verifying", Asset: asset.Name, DownloadedBytes: downloaded, TotalBytes: totalBytes, ResumedFromBytes: existingBytes, Percent: 99, Message: "正在校验 SHA-256 完整性…",
		})
		actual, err := fileSHA256(partPath)
		if err != nil {
			return "", err
		}
		if !strings.EqualFold(actual, asset.SHA256) {
			_ = os.Remove(partPath)
			errMsg := fmt.Sprintf("SHA-256 校验不匹配：期望 %s，实际 %s（已删除损坏文件）", asset.SHA256[:12], actual[:12])
			m.setProgress(DownloadProgress{State: "error", Asset: asset.Name, Message: errMsg})
			return "", errors.New(errMsg)
		}
	}

	if err := os.Rename(partPath, finalPath); err != nil {
		return "", err
	}
	doneMsg := "下载并校验完成"
	if existingBytes > 0 {
		doneMsg = fmt.Sprintf("断点续传（自 %.2f MB）并校验完成", float64(existingBytes)/1048576.0)
	}
	m.setProgress(DownloadProgress{
		State: "done", Asset: asset.Name, DownloadedBytes: downloaded, TotalBytes: totalBytes, ResumedFromBytes: existingBytes, Percent: 100, Message: doneMsg,
	})
	return finalPath, nil
}

// ApplyServerUpdate downloads, verifies, and atomically replaces the running server binary,
// preserving the previous executable as <exe>.bak for one-click rollback.
func (m *Manager) ApplyServerUpdate(ctx context.Context) (*ReleaseInfo, error) {
	info, err := m.CheckLatest(ctx, true)
	if err != nil {
		return nil, err
	}
	if !info.ServerHasUpdate {
		return nil, fmt.Errorf("当前服务端已是最新版本 (%s)", version.Version)
	}
	if info.ServerAsset == nil {
		return nil, fmt.Errorf("最新发版 %s 中未找到当前平台 (%s/%s) 的服务端产物", info.LatestTag, runtime.GOOS, runtime.GOARCH)
	}

	cachedBin, err := m.downloadAssetIncremental(ctx, info.LatestTag, info.ServerAsset, info.MirrorPrefix)
	if err != nil {
		return nil, err
	}

	m.setProgress(DownloadProgress{
		State: "applying", Asset: info.ServerAsset.Name, Percent: 100, Message: "正在原子替换服务端可执行文件…",
	})

	exePath, err := m.exePathFn()
	if err != nil {
		return nil, fmt.Errorf("无法定位当前服务端可执行文件: %w", err)
	}
	if err := atomicReplaceExecutable(exePath, cachedBin); err != nil {
		m.setProgress(DownloadProgress{State: "error", Asset: info.ServerAsset.Name, Message: err.Error()})
		return nil, err
	}

	info.HasRollbackBackup = true
	m.setProgress(DownloadProgress{
		State: "done", Asset: info.ServerAsset.Name, Percent: 100, Message: fmt.Sprintf("已升级至 %s，正在重启服务…", info.LatestTag),
	})
	return info, nil
}

// RollbackServerUpdate swaps <exe>.bak back into place so the server returns to the previous binary on restart.
func (m *Manager) RollbackServerUpdate() error {
	exePath, err := m.exePathFn()
	if err != nil {
		return err
	}
	bakPath := exePath + ".bak"
	if _, err := os.Stat(bakPath); err != nil {
		return errors.New("未找到上一版本的备份可执行文件，无法回滚")
	}
	tmpOld := exePath + ".rollback_tmp"
	_ = os.Remove(tmpOld)
	if err := os.Rename(exePath, tmpOld); err != nil {
		return fmt.Errorf("回滚时重命名当前程序失败: %w", err)
	}
	if err := os.Rename(bakPath, exePath); err != nil {
		_ = os.Rename(tmpOld, exePath)
		return fmt.Errorf("恢复备份程序失败: %w", err)
	}
	return nil
}

func atomicReplaceExecutable(exePath, newBinPath string) error {
	stagePath := exePath + ".new"
	bakPath := exePath + ".bak"

	// Copy staged binary onto the same filesystem as exePath so os.Rename is atomic
	src, err := os.Open(newBinPath)
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		_ = src.Close()
		return fmt.Errorf("无权写入程序目录 %s: %w", filepath.Dir(exePath), err)
	}
	_, copyErr := io.Copy(dst, src)
	_ = src.Close()
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(stagePath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(stagePath)
		return closeErr
	}
	_ = os.Chmod(stagePath, 0o755)

	// On Windows and Linux, renaming a running executable to .bak works safely.
	_ = os.Remove(bakPath)
	if err := os.Rename(exePath, bakPath); err != nil {
		_ = os.Remove(stagePath)
		return fmt.Errorf("备份当前程序失败: %w", err)
	}
	if err := os.Rename(stagePath, exePath); err != nil {
		// Restore immediately on failure
		_ = os.Rename(bakPath, exePath)
		return fmt.Errorf("替换新程序失败（已自动恢复原程序）: %w", err)
	}
	return nil
}

// EnsureAppAPK downloads and verifies the Release APK once into server cache so all family phones
// can incrementally download it with HTTP Range resume directly from their own server (no VPN needed on phone!).
func (m *Manager) EnsureAppAPK(ctx context.Context) (apkPath string, info *ReleaseInfo, err error) {
	info, err = m.CheckLatest(ctx, false)
	if err != nil {
		return "", nil, err
	}
	if info.AppAsset == nil {
		return "", info, fmt.Errorf("最新发版 %s 中未包含 Android Release APK", info.LatestTag)
	}
	appTag := strings.TrimSpace(info.AppLatestTag)
	if appTag == "" {
		appTag = info.LatestTag
	}
	apkPath, err = m.downloadAssetIncremental(ctx, appTag, info.AppAsset, info.MirrorPrefix)
	if err != nil {
		return "", info, err
	}
	return apkPath, info, nil
}

func (m *Manager) findLatestAppAsset(ctx context.Context, repo, mirror string) (string, *AssetInfo) {
	listURL := fmt.Sprintf("%s/repos/%s/releases?per_page=12", strings.TrimRight(m.apiBaseURL, "/"), repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return "", nil
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "FamilyAgent/"+version.Version)
	resp, err := m.httpClient(ctx, 15*time.Second).Do(req)
	if err != nil {
		return "", nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil
	}
	var rels []struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rels); err != nil {
		return "", nil
	}
	for _, rel := range rels {
		if rel.Draft || rel.Prerelease {
			continue
		}
		var apk *AssetInfo
		var sumURL string
		for _, a := range rel.Assets {
			switch a.Name {
			case "familyagent-android-release.apk":
				apk = &AssetInfo{Name: a.Name, Size: a.Size, DownloadURL: a.BrowserDownloadURL}
			case "checksums.txt":
				sumURL = a.BrowserDownloadURL
			}
		}
		if apk != nil {
			if sumURL != "" {
				if sums, err := m.fetchChecksums(ctx, m.applyMirror(sumURL, mirror)); err == nil {
					apk.SHA256 = sums[apk.Name]
				}
			}
			return strings.TrimSpace(rel.TagName), apk
		}
	}
	return "", nil
}

// StartAutoCheckLoop periodically warms the GitHub Release ETag cache (zero quota waste on 304).
func (m *Manager) StartAutoCheckLoop(ctx context.Context) {
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if m.store != nil && m.store.GetSettingBool(ctx, SettingAutoCheck, true) {
				checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
				_, _ = m.CheckLatest(checkCtx, false)
				cancel()
			}
			timer.Reset(6 * time.Hour)
		}
	}
}
