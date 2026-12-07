package admin

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pkcs12 "software.sslmate.com/src/go-pkcs12"

	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/backup"
	"github.com/kbkkb/FamilyAgent/server/internal/certgen"
	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/gemini"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
)

func genTOTPNow(secret string) string {
	key, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().UTC().Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off]&0x7f) << 24) | (uint32(sum[off+1]) << 16) | (uint32(sum[off+2]) << 8) | uint32(sum[off+3])
	return fmt.Sprintf("%06d", bin%1000000)
}

func TestAdminWebProviders2FABackupAndCertgen(t *testing.T) {
	// Mock OpenAI-compatible provider server for "Fetch Models" & "Test Connection" verification
	mockOpenAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-deepseek-secret-9999" {
			http.Error(w, "bad key", http.StatusUnauthorized)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/models") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)
		_, _ = fmt.Fprintf(w, "data: [DONE]\n\n")
	}))
	defer mockOpenAI.Close()

	tmpRoot := t.TempDir()
	dataDir := filepath.Join(tmpRoot, "data")
	cfg := &config.Config{
		DataDir:              dataDir,
		InitAdminUsername:    "admin",
		InitAdminPassword:    "InitPass1234",
		JWTAccessTTLMin:      30,
		JWTRefreshTTLDays:    30,
		MaxVideoSeconds:      20,
		DailyBudgetSoftUSD:   0.35,
		DailyBudgetHardUSD:   0.60,
		MonthlyBudgetSoftUSD: 7.00,
		MonthlyBudgetHardUSD: 8.50,
	}
	store, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	hash, _ := auth.HashPassword(cfg.InitAdminPassword)
	fam, _, _, err := store.EnsureBootstrap(ctx, cfg.InitAdminUsername, hash)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	authMgr, err := auth.NewManager(ctx, store, cfg)
	if err != nil {
		t.Fatalf("auth mgr: %v", err)
	}
	q := quota.NewGuard(store, cfg)
	cooldown := gemini.NewCooldownTracker()
	adminSrv := NewServer(cfg, store, authMgr, q, cooldown, "")
	ts := httptest.NewServer(adminSrv.Router())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	cli := &http.Client{Jar: jar}

	// 1. Embedded index.html serves cleanly
	idxResp, err := cli.Get(ts.URL + "/")
	if err != nil || idxResp.StatusCode != 200 {
		t.Fatalf("index html failed: %v", err)
	}
	_ = idxResp.Body.Close()

	// 2. Login
	loginResp, err := cli.Post(ts.URL+"/admin/api/login", "application/json", bytes.NewBufferString(`{"username":"admin","password":"InitPass1234"}`))
	if err != nil || loginResp.StatusCode != 200 {
		t.Fatalf("login failed: status=%d err=%v", loginResp.StatusCode, err)
	}
	_ = loginResp.Body.Close()

	// 3. Add two providers with multi-key pools & multi-model queues via Web API
	addGemini := `{"name":"Google Gemini","protocol":"gemini","base_url":"https://generativelanguage.googleapis.com","api_keys":["AIza-secret-gemini-1234","AIza-secret-gemini-5678"],"models":["gemini-2.5-flash","gemini-2.5-flash-lite"],"priority":1,"input_price_per_m":0.3,"output_price_per_m":2.5,"supports_audio":true,"supports_video":true,"supports_web_search":true,"is_active":true,"enabled":true}`
	p1Resp, err := cli.Post(ts.URL+"/admin/api/providers", "application/json", strings.NewReader(addGemini))
	if err != nil || p1Resp.StatusCode != 200 {
		t.Fatalf("add gemini provider failed: %v status=%d", err, p1Resp.StatusCode)
	}
	var p1Out map[string]any
	_ = json.NewDecoder(p1Resp.Body).Decode(&p1Out)
	_ = p1Resp.Body.Close()
	geminiID := p1Out["id"].(string)

	// DeepSeek gets [bad-key, good-key] so test endpoint verifies automatic key failover + cooldown tracking!
	addOAI := fmt.Sprintf(`{"name":"DeepSeek","protocol":"openai","base_url":%q,"api_keys":["sk-dead-key-0000","sk-deepseek-secret-9999"],"models":["deepseek-chat","deepseek-reasoner"],"priority":2,"input_price_per_m":0.27,"output_price_per_m":1.10,"is_active":false,"enabled":true}`, mockOpenAI.URL)
	p2Resp, err := cli.Post(ts.URL+"/admin/api/providers", "application/json", strings.NewReader(addOAI))
	if err != nil || p2Resp.StatusCode != 200 {
		t.Fatalf("add openai provider failed: %v status=%d", err, p2Resp.StatusCode)
	}
	var p2Out map[string]any
	_ = json.NewDecoder(p2Resp.Body).Decode(&p2Out)
	_ = p2Resp.Body.Close()
	oaiID := p2Out["id"].(string)

	// 4. List providers and ensure raw API keys are NEVER leaked
	listResp, _ := cli.Get(ts.URL + "/admin/api/providers")
	listBody, _ := io.ReadAll(listResp.Body)
	_ = listResp.Body.Close()
	if strings.Contains(string(listBody), "AIza-secret-gemini-1234") || strings.Contains(string(listBody), "AIza-secret-gemini-5678") ||
		strings.Contains(string(listBody), "sk-deepseek-secret-9999") || strings.Contains(string(listBody), "sk-dead-key-0000") {
		t.Fatalf("SECURITY FAILURE: raw provider api_key leaked in GET /admin/api/providers!")
	}

	// 5. Fetch models + test saved provider (rotates past dead key #1 to healthy key #2!)
	fmResp, err := cli.Post(ts.URL+"/admin/api/providers/fetch-models", "application/json", strings.NewReader(fmt.Sprintf(`{"protocol":"openai","base_url":%q,"api_key":"sk-deepseek-secret-9999"}`, mockOpenAI.URL)))
	if err != nil || fmResp.StatusCode != 200 {
		t.Fatalf("fetch-models failed: %v status=%d", err, fmResp.StatusCode)
	}
	fmBody, _ := io.ReadAll(fmResp.Body)
	_ = fmResp.Body.Close()
	if !strings.Contains(string(fmBody), "deepseek-chat") {
		t.Fatalf("expected deepseek-chat in fetched models, got: %s", string(fmBody))
	}

	testResp, _ := cli.Post(ts.URL+"/admin/api/providers/"+oaiID+"/test", "application/json", nil)
	var testRes map[string]any
	_ = json.NewDecoder(testResp.Body).Decode(&testRes)
	_ = testResp.Body.Close()
	if ok, _ := testRes["ok"].(bool); !ok {
		t.Fatalf("expected provider test ok=true via key #2 failover, got %+v", testRes)
	}
	if int(testRes["key_index"].(float64)) != 2 {
		t.Fatalf("expected key_index=2 after key #1 failed, got %+v", testRes)
	}

	// Verify cooldown status is reported & clear-cooldown restores all keys to healthy
	listAfterTest, _ := cli.Get(ts.URL + "/admin/api/providers")
	var listParsed struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.NewDecoder(listAfterTest.Body).Decode(&listParsed)
	_ = listAfterTest.Body.Close()
	foundCooling := false
	for _, it := range listParsed.Items {
		if it["id"] == oaiID && int(it["cooling_keys"].(float64)) == 1 && int(it["healthy_keys"].(float64)) == 1 {
			foundCooling = true
		}
	}
	if !foundCooling {
		t.Fatalf("expected 1 cooling key & 1 healthy key for %s, got %+v", oaiID, listParsed.Items)
	}

	clearResp, _ := cli.Post(ts.URL+"/admin/api/providers/"+oaiID+"/clear-cooldown", "application/json", nil)
	if clearResp.StatusCode != 200 {
		t.Fatalf("clear-cooldown failed: %d", clearResp.StatusCode)
	}
	_ = clearResp.Body.Close()
	hc, cc, _ := cooldown.Inspect(oaiID, []string{"sk-dead-key-0000", "sk-deepseek-secret-9999"}, db.MaskSecret)
	if hc != 2 || cc != 0 {
		t.Fatalf("expected cooldown cleared (2 healthy, 0 cooling), got hc=%d cc=%d", hc, cc)
	}

	// Append mode adds a 3rd key without losing existing 2 keys
	appendPayload := fmt.Sprintf(`{"id":%q,"name":"DeepSeek","protocol":"openai","base_url":%q,"api_keys":["sk-third-backup-key"],"key_mode":"append","models":["deepseek-chat","deepseek-reasoner"],"enabled":true}`, oaiID, mockOpenAI.URL)
	appResp, _ := cli.Post(ts.URL+"/admin/api/providers", "application/json", strings.NewReader(appendPayload))
	if appResp.StatusCode != 200 {
		t.Fatalf("append key failed: %d", appResp.StatusCode)
	}
	_ = appResp.Body.Close()
	oaiLoaded, _ := store.GetProviderByID(ctx, oaiID)
	if len(oaiLoaded.APIKeys) != 3 {
		t.Fatalf("expected 3 keys after append mode, got %d", len(oaiLoaded.APIKeys))
	}

	// Reorder & Toggle enabled
	reordResp, _ := cli.Post(ts.URL+"/admin/api/providers/reorder", "application/json", strings.NewReader(fmt.Sprintf(`{"ordered_ids":[%q,%q]}`, oaiID, geminiID)))
	if reordResp.StatusCode != 200 {
		t.Fatalf("reorder failed: %d", reordResp.StatusCode)
	}
	_ = reordResp.Body.Close()
	active, err := store.GetActiveProvider(ctx)
	if err != nil || active.ID != oaiID || active.Protocol != "openai" {
		t.Fatalf("expected active provider %s after reorder, got %+v err=%v", oaiID, active, err)
	}

	togOff, _ := cli.Post(ts.URL+"/admin/api/providers/"+oaiID+"/toggle", "application/json", strings.NewReader(`{"enabled":false}`))
	if togOff.StatusCode != 200 {
		t.Fatalf("toggle off failed: %d", togOff.StatusCode)
	}
	_ = togOff.Body.Close()
	enabledChain, _ := store.ListEnabledProvidersByPriority(ctx)
	if len(enabledChain) != 1 || enabledChain[0].ID != geminiID {
		t.Fatalf("expected only gemini enabled after toggling deepseek off, got %+v", enabledChain)
	}
	togOn, _ := cli.Post(ts.URL+"/admin/api/providers/"+oaiID+"/toggle", "application/json", strings.NewReader(`{"enabled":true}`))
	_ = togOn.Body.Close()

	// 6. TOTP 2FA verification
	totpSetupResp, _ := cli.Post(ts.URL+"/admin/api/totp/setup", "application/json", nil)
	var totpData map[string]string
	_ = json.NewDecoder(totpSetupResp.Body).Decode(&totpData)
	_ = totpSetupResp.Body.Close()
	_, _ = cli.Post(ts.URL+"/admin/api/totp/enable", "application/json", bytes.NewBufferString(fmt.Sprintf(`{"code":"%s"}`, genTOTPNow(totpData["secret"]))))
	_, _ = cli.Post(ts.URL+"/admin/api/logout", "application/json", nil)

	okTotpLogin, _ := cli.Post(ts.URL+"/admin/api/login", "application/json", bytes.NewBufferString(fmt.Sprintf(`{"username":"admin","password":"InitPass1234","totp_code":"%s"}`, genTOTPNow(totpData["secret"]))))
	if okTotpLogin.StatusCode != 200 {
		t.Fatalf("expected 200 with valid TOTP, got %d", okTotpLogin.StatusCode)
	}
	_ = okTotpLogin.Body.Close()

	// 7. Encrypted backup export & full restore preserves providers + memories
	_, _ = cli.Post(ts.URL+"/admin/api/memories", "application/json", bytes.NewBufferString(`{"category":"place","title":"常住城市","content":"上海静安区"}`))
	expResp, err := cli.Post(ts.URL+"/admin/api/backup/export", "application/json", bytes.NewBufferString(`{"passphrase":"MyMigrationPassword!2026","include_env":false}`))
	if err != nil || expResp.StatusCode != 200 {
		t.Fatalf("export backup failed: %v status=%d", err, expResp.StatusCode)
	}
	bundleBytes, _ := io.ReadAll(expResp.Body)
	_ = expResp.Body.Close()

	restoreDir := filepath.Join(t.TempDir(), "restored")
	if _, err := backup.RestoreBundle(bundleBytes, "MyMigrationPassword!2026", restoreDir); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	restoredStore, err := db.Open(filepath.Join(restoreDir, "data"))
	if err != nil {
		t.Fatalf("open restored db: %v", err)
	}
	defer restoredStore.Close()
	restoredProvs, _ := restoredStore.ListProviders(ctx)
	if len(restoredProvs) != 2 {
		t.Fatalf("expected 2 restored providers, got %d", len(restoredProvs))
	}
	mems, _ := restoredStore.ListSharedMemories(ctx, fam.ID)
	if len(mems) != 1 || mems[0].Content != "上海静安区" {
		t.Fatalf("restored memory mismatch: %+v", mems)
	}

	// 8. Certgen check
	certDir := filepath.Join(t.TempDir(), "certs")
	caCrt, caKey, err := certgen.InitCA(certDir, "Test Family CA", 5)
	if err != nil {
		t.Fatalf("init ca: %v", err)
	}
	p12Path, err := certgen.IssueClientCert(caCrt, caKey, certDir, "phone-1", "p12pass", 3)
	if err != nil {
		t.Fatalf("issue client cert: %v", err)
	}
	p12Raw, _ := os.ReadFile(p12Path)
	_, leaf, caChain, err := pkcs12.DecodeChain(p12Raw, "p12pass")
	if err != nil || leaf == nil || len(caChain) != 1 {
		t.Fatalf("verify p12 failed: %v", err)
	}
}
