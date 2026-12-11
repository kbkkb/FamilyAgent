package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/version"
)

func shaHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestGitHubIncrementalUpdaterRangeResumeSHA256AndRollback(t *testing.T) {
	srvBytes := []byte(strings.Repeat("NEW-SERVER-BINARY-V9.9.9-", 200))
	apkBytes := []byte(strings.Repeat("ANDROID-APK-PAYLOAD-V9.9.9-", 150))
	srvAssetName := expectedServerAssetName(runtime.GOOS, runtime.GOARCH)
	srvSHA := shaHex(srvBytes)
	apkSHA := shaHex(apkBytes)

	var rangeSawHeader atomic.Bool
	var apkDownloads atomic.Int32
	var corruptServer atomic.Bool
	var apiBase string

	mockGH := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/kbkkb/FamilyAgent/releases/latest":
			if r.Header.Get("If-None-Match") == `"etag-v999"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"etag-v999"`)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v9.9.9",
				"html_url":     "https://github.com/kbkkb/FamilyAgent/releases/tag/v9.9.9",
				"body":         "新增自动增量更新与回滚支持",
				"published_at": "2026-12-07T08:00:00Z",
				"assets": []map[string]any{
					{"name": srvAssetName, "size": len(srvBytes), "browser_download_url": apiBase + "/dl/" + srvAssetName},
					{"name": "familyagent-android-release.apk", "size": len(apkBytes), "browser_download_url": apiBase + "/dl/apk"},
					{"name": "checksums.txt", "size": 200, "browser_download_url": apiBase + "/dl/checksums.txt"},
				},
			})
		case "/dl/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n%s  familyagent-android-release.apk\n", srvSHA, srvAssetName, apkSHA)
		case "/dl/" + srvAssetName:
			payload := srvBytes
			if corruptServer.Load() {
				payload = []byte("TAMPERED-CORRUPT-BYTES")
			}
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				rangeSawHeader.Store(true)
				startStr := strings.TrimSuffix(strings.TrimPrefix(rng, "bytes="), "-")
				start, _ := strconv.Atoi(startStr)
				if start > 0 && start < len(payload) {
					w.Header().Set("Content-Length", strconv.Itoa(len(payload)-start))
					w.WriteHeader(http.StatusPartialContent)
					_, _ = w.Write(payload[start:])
					return
				}
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
		case "/dl/apk":
			apkDownloads.Add(1)
			w.Header().Set("Content-Length", strconv.Itoa(len(apkBytes)))
			_, _ = w.Write(apkBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockGH.Close()
	apiBase = mockGH.URL

	tmpDir := t.TempDir()
	store, err := db.Open(tmpDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	fakeExe := filepath.Join(tmpDir, "fake-familyagent-server")
	if runtime.GOOS == "windows" {
		fakeExe += ".exe"
	}
	if err := os.WriteFile(fakeExe, []byte("OLD-SERVER-V0.2.0"), 0o755); err != nil {
		t.Fatalf("seed fake exe: %v", err)
	}

	mgr := NewManager(store, tmpDir)
	mgr.apiBaseURL = mockGH.URL
	mgr.exePathFn = func() (string, error) { return fakeExe, nil }
	ctx := context.Background()

	// 1. CheckLatest & ETag 304 incremental metadata hit
	info1, err := mgr.CheckLatest(ctx, false)
	if err != nil || !info1.ServerHasUpdate || info1.LatestTag != "v9.9.9" || info1.ServerAsset == nil || info1.ServerAsset.SHA256 != srvSHA {
		t.Fatalf("CheckLatest failed: %+v err=%v", info1, err)
	}
	mgr.mu.Lock()
	mgr.cachedAt = time.Now().Add(-30 * time.Minute) // expire local TTL so ETag request fires
	mgr.mu.Unlock()
	info2, err := mgr.CheckLatest(ctx, false)
	if err != nil || !info2.ETagHit {
		t.Fatalf("expected ETag 304 hit on incremental re-check, got %+v err=%v", info2, err)
	}

	// 2. Tampered download MUST be rejected by SHA-256 verification without touching fakeExe
	corruptServer.Store(true)
	if _, err := mgr.ApplyServerUpdate(ctx); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("expected SHA-256 rejection on corrupted payload, got err=%v", err)
	}
	stillOld, _ := os.ReadFile(fakeExe)
	if string(stillOld) != "OLD-SERVER-V0.2.0" {
		t.Fatalf("running executable was modified despite SHA-256 failure!")
	}
	corruptServer.Store(false)

	// 3. Pre-seed partial .part file to verify HTTP Range incremental resume + atomic binary swap
	partDir := filepath.Join(tmpDir, "updates", "v9.9.9")
	_ = os.MkdirAll(partDir, 0o700)
	half := len(srvBytes) / 2
	if err := os.WriteFile(filepath.Join(partDir, srvAssetName+".part"), srvBytes[:half], 0o600); err != nil {
		t.Fatalf("seed partial file: %v", err)
	}
	if _, err := mgr.ApplyServerUpdate(ctx); err != nil {
		t.Fatalf("ApplyServerUpdate with Range resume failed: %v", err)
	}
	if !rangeSawHeader.Load() {
		t.Fatalf("expected HTTP Range header for incremental resume")
	}
	updatedExe, _ := os.ReadFile(fakeExe)
	if string(updatedExe) != string(srvBytes) {
		t.Fatalf("executable was not replaced with new verified binary")
	}
	if !mgr.HasRollbackBackup() {
		t.Fatalf("expected .bak rollback backup to exist")
	}

	// 4. One-click rollback restores previous executable cleanly
	if err := mgr.RollbackServerUpdate(); err != nil {
		t.Fatalf("RollbackServerUpdate failed: %v", err)
	}
	rolledBack, _ := os.ReadFile(fakeExe)
	if string(rolledBack) != "OLD-SERVER-V0.2.0" {
		t.Fatalf("expected OLD-SERVER-V0.2.0 after rollback, got %q", string(rolledBack))
	}

	// 5. Android APK cache relay downloads from GitHub ONCE and reuses local verified cache
	apk1, _, err := mgr.EnsureAppAPK(ctx)
	if err != nil {
		t.Fatalf("EnsureAppAPK 1st call failed: %v", err)
	}
	apk2, _, err := mgr.EnsureAppAPK(ctx)
	if err != nil || apk1 != apk2 {
		t.Fatalf("EnsureAppAPK 2nd call failed: %v", err)
	}
	if apkDownloads.Load() != 1 {
		t.Fatalf("expected APK to download from GitHub exactly once, got %d", apkDownloads.Load())
	}
}

func TestRateLimitWebRedirectFallback(t *testing.T) {
	srvBytes := []byte("FALLBACK-BINARY-DATA")
	srvName := expectedServerAssetName(runtime.GOOS, runtime.GOARCH)
	srvSHA := shaHex(srvBytes)

	var webURL string
	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "API rate limit exceeded", http.StatusForbidden)
	}))
	defer mockAPI.Close()

	mockWeb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/kbkkb/FamilyAgent/releases/latest":
			w.Header().Set("Location", webURL+"/kbkkb/FamilyAgent/releases/tag/v8.8.8")
			w.WriteHeader(http.StatusFound)
		case "/kbkkb/FamilyAgent/releases/download/v8.8.8/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", srvSHA, srvName)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockWeb.Close()
	webURL = mockWeb.URL

	tmpDir := t.TempDir()
	store, err := db.Open(tmpDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	mgr := NewManager(store, tmpDir)
	mgr.apiBaseURL = mockAPI.URL
	mgr.webBaseURL = mockWeb.URL

	info, err := mgr.CheckLatest(context.Background(), true)
	if err != nil {
		t.Fatalf("expected web redirect fallback to succeed on 403 rate limit, got: %v", err)
	}
	if info.LatestTag != "v8.8.8" || !info.ServerHasUpdate || info.ServerAsset == nil || info.ServerAsset.SHA256 != srvSHA {
		t.Fatalf("unexpected fallback release info: %+v", info)
	}
}

// Opt-in live end-to-end test against the real public GitHub Release of kbkkb/FamilyAgent.
// Run with: $env:RUN_LIVE_GITHUB_TEST="1"; go test -count=1 -v -run TestLivePublicGitHubReleaseEndToEnd ./internal/updater
func TestLivePublicGitHubReleaseEndToEnd(t *testing.T) {
	if os.Getenv("RUN_LIVE_GITHUB_TEST") != "1" {
		t.Skip("set RUN_LIVE_GITHUB_TEST=1 to run live GitHub Release verification")
	}

	origVer := version.Version
	version.Version = "v0.1.0"
	defer func() { version.Version = origVer }()

	tmpDir := t.TempDir()
	store, err := db.Open(tmpDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()
	if p := os.Getenv("HTTPS_PROXY"); p != "" {
		_ = store.SetSetting(context.Background(), "http_proxy_url", p)
	}

	fakeExe := filepath.Join(tmpDir, "familyagent-server-live-test.exe")
	if err := os.WriteFile(fakeExe, []byte("SIMULATED-OLD-V0.1.0"), 0o755); err != nil {
		t.Fatalf("seed fake exe: %v", err)
	}

	mgr := NewManager(store, tmpDir)
	mgr.initialExePath = fakeExe
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// 1. Live GitHub API CheckLatest
	info, err := mgr.CheckLatest(ctx, true)
	if err != nil {
		t.Fatalf("live CheckLatest failed: %v", err)
	}
	t.Logf("Live API OK: latest=%s hasUpdate=%v srvAsset=%v appAsset=%v", info.LatestTag, info.ServerHasUpdate, info.ServerAsset != nil, info.AppAsset != nil)
	if !info.ServerHasUpdate || info.ServerAsset == nil || info.ServerAsset.SHA256 == "" || info.AppAsset == nil || info.AppAsset.SHA256 == "" {
		t.Fatalf("incomplete live release metadata: %+v", info)
	}

	// 2. Live ETag 304 incremental metadata hit
	mgr.mu.Lock()
	mgr.cachedAt = time.Now().Add(-30 * time.Minute)
	mgr.mu.Unlock()
	info304, err := mgr.CheckLatest(ctx, false)
	if err != nil || !info304.ETagHit {
		t.Fatalf("expected live ETag 304 hit, got etagHit=%v err=%v", info304 != nil && info304.ETagHit, err)
	}
	t.Logf("Live ETag 304 OK!")

	// 3. Live rate-limit-free web redirect fallback
	fbInfo, err := mgr.checkLatestViaWebRedirect(ctx, info.Repo, "", true)
	if err != nil || fbInfo.LatestTag != info.LatestTag || fbInfo.ServerAsset.SHA256 != info.ServerAsset.SHA256 {
		t.Fatalf("live web redirect fallback mismatch: fb=%+v err=%v", fbInfo, err)
	}
	t.Logf("Live Web Redirect Fallback OK: tag=%s sha=%s", fbInfo.LatestTag, fbInfo.ServerAsset.SHA256[:12])

	// 4. Live Android APK download + SHA-256 verification + true Range resume verification!
	apkPath, _, err := mgr.EnsureAppAPK(ctx)
	if err != nil {
		t.Fatalf("live EnsureAppAPK failed: %v", err)
	}
	fullAPK, err := os.ReadFile(apkPath)
	if err != nil || len(fullAPK) < 100000 || fullAPK[0] != 'P' || fullAPK[1] != 'K' {
		t.Fatalf("downloaded live APK invalid: len=%d err=%v", len(fullAPK), err)
	}
	t.Logf("Live APK Download & SHA-256 OK: %.2f MB", float64(len(fullAPK))/1048576.0)

	// Simulate interrupted APK download at 50% and verify real GitHub CDN HTTP 206 incremental resume!
	_ = os.Remove(apkPath)
	partAPK := apkPath + ".part"
	halfLen := len(fullAPK) / 2
	if err := os.WriteFile(partAPK, fullAPK[:halfLen], 0o600); err != nil {
		t.Fatalf("seed partial apk: %v", err)
	}
	resumedPath, _, err := mgr.EnsureAppAPK(ctx)
	if err != nil {
		t.Fatalf("live APK Range resume failed: %v", err)
	}
	prog := mgr.Progress()
	if prog.ResumedFromBytes != int64(halfLen) {
		t.Fatalf("expected live Range resume from %d bytes, got %+v", halfLen, prog)
	}
	t.Logf("Live GitHub CDN HTTP 206 Range Resume OK: resumed from %d bytes -> %s", prog.ResumedFromBytes, filepath.Base(resumedPath))

	// 5. Live Server Binary download + SHA-256 verification + Atomic Swap + Rollback!
	if _, err := mgr.ApplyServerUpdate(ctx); err != nil {
		t.Fatalf("live ApplyServerUpdate failed: %v", err)
	}
	newBin, err := os.ReadFile(fakeExe)
	if err != nil || len(newBin) < 1_000_000 {
		t.Fatalf("replaced live server binary invalid: len=%d err=%v", len(newBin), err)
	}
	if runtime.GOOS == "windows" && (newBin[0] != 'M' || newBin[1] != 'Z') {
		t.Fatalf("downloaded Windows executable missing MZ header")
	}
	t.Logf("Live Server Self-Update & Atomic Swap OK: %.2f MB", float64(len(newBin))/1048576.0)

	if err := mgr.RollbackServerUpdate(); err != nil {
		t.Fatalf("live RollbackServerUpdate failed: %v", err)
	}
	rolled, _ := os.ReadFile(fakeExe)
	if string(rolled) != "SIMULATED-OLD-V0.1.0" {
		t.Fatalf("rollback mismatch: %q", string(rolled))
	}
	t.Logf("Live Rollback OK!")
}

func TestServerOnlyReleaseFallsBackToPreviousAppAPK(t *testing.T) {
	srvName := expectedServerAssetName(runtime.GOOS, runtime.GOARCH)
	var baseURL string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/demo/app/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v0.3.3",
				"html_url": baseURL + "/demo/app/releases/tag/v0.3.3",
				"assets": []any{
					map[string]any{"name": srvName, "size": 1024, "browser_download_url": baseURL + "/dl/v0.3.3/" + srvName},
					map[string]any{"name": "checksums.txt", "size": 90, "browser_download_url": baseURL + "/dl/v0.3.3/checksums.txt"},
				},
			})
		case r.URL.Path == "/repos/demo/app/releases":
			_ = json.NewEncoder(w).Encode([]any{
				map[string]any{"tag_name": "v0.3.3", "assets": []any{}},
				map[string]any{
					"tag_name": "v0.3.2",
					"assets": []any{
						map[string]any{"name": "familyagent-android-release.apk", "size": 2048, "browser_download_url": baseURL + "/dl/v0.3.2/familyagent-android-release.apk"},
						map[string]any{"name": "checksums.txt", "size": 90, "browser_download_url": baseURL + "/dl/v0.3.2/checksums.txt"},
					},
				},
			})
		case r.URL.Path == "/demo/app/releases/latest":
			w.Header().Set("Location", baseURL+"/demo/app/releases/tag/v0.3.3")
			w.WriteHeader(http.StatusFound)
		case r.URL.Path == "/dl/v0.3.3/checksums.txt" || r.URL.Path == "/demo/app/releases/download/v0.3.3/checksums.txt":
			_, _ = w.Write([]byte(strings.Repeat("a", 64) + "  " + srvName + "\n"))
		case r.URL.Path == "/dl/v0.3.2/checksums.txt":
			_, _ = w.Write([]byte(strings.Repeat("b", 64) + "  familyagent-android-release.apk\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	baseURL = ts.URL

	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_ = store.SetSetting(context.Background(), SettingGitHubRepo, "demo/app")

	mgr := NewManager(store, t.TempDir())
	mgr.apiBaseURL = ts.URL
	mgr.webBaseURL = ts.URL

	info, err := mgr.CheckLatest(context.Background(), true)
	if err != nil {
		t.Fatalf("CheckLatest failed: %v", err)
	}
	if info.LatestTag != "v0.3.3" {
		t.Fatalf("expected LatestTag v0.3.3, got %s", info.LatestTag)
	}
	wantSHA := strings.Repeat("b", 64)
	if info.AppLatestTag != "v0.3.2" || info.AppAsset == nil || info.AppAsset.SHA256 != wantSHA {
		t.Fatalf("expected fallback AppLatestTag v0.3.2 with sha %s, got tag=%s asset=%+v", wantSHA, info.AppLatestTag, info.AppAsset)
	}

	fb, err := mgr.checkLatestViaWebRedirect(context.Background(), "demo/app", "", true)
	if err != nil {
		t.Fatalf("web redirect fallback failed: %v", err)
	}
	if fb.AppAsset != nil {
		t.Fatalf("expected nil AppAsset when server-only checksums.txt omits APK, got %+v", fb.AppAsset)
	}

	// Verify ServerAheadOfRemote when local build version exceeds latest remote tag
	version.Version = "v0.9.0"
	ahead, err := mgr.CheckLatest(context.Background(), true)
	if err != nil {
		t.Fatalf("CheckLatest ahead check failed: %v", err)
	}
	if ahead.ServerHasUpdate || !ahead.ServerAheadOfRemote {
		t.Fatalf("expected ServerHasUpdate=false & ServerAheadOfRemote=true for v0.9.0 vs v0.3.3, got %+v", ahead)
	}
}
