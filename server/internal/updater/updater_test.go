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
