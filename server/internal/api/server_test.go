package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/gemini"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
	"github.com/kbkkb/FamilyAgent/server/internal/tools"
)

func setupTestEnv(t *testing.T, geminiBaseURL string) (*Server, *db.Store, *db.Family, *db.User) {
	t.Helper()
	tmpDir := t.TempDir()
	cfg := &config.Config{
		DataDir:                  tmpDir,
		InitAdminUsername:        "admin",
		InitAdminPassword:        "secret123",
		JWTAccessTTLMin:          30,
		JWTRefreshTTLDays:        30,
		GeminiAPIKey:             "test-key",
		GeminiBaseURL:            geminiBaseURL,
		DefaultModel:             "gemini-2.5-flash",
		MaxImageMB:               4,
		MaxVideoMB:               12,
		MaxVideoSeconds:          20,
		DailyBudgetSoftUSD:       0.35,
		DailyBudgetHardUSD:       0.60,
		MonthlyBudgetSoftUSD:     7.00,
		MonthlyBudgetHardUSD:     8.50,
		ToolWebSearchEnabled:     true,
		ToolHKTransitEnabled:     true,
		ToolHKWeatherEnabled:     true,
		ToolFXRateEnabled:        true,
		ToolCN12306ClientEnabled: true,
	}
	store, err := db.Open(tmpDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	hash, _ := auth.HashPassword(cfg.InitAdminPassword)
	fam, adminUser, _, err := store.EnsureBootstrap(ctx, cfg.InitAdminUsername, hash)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	authMgr, err := auth.NewManager(ctx, store, cfg)
	if err != nil {
		t.Fatalf("auth mgr: %v", err)
	}
	q := quota.NewGuard(store, cfg)
	reg := tools.NewRegistry(store, cfg)
	orch := gemini.NewOrchestrator(store, cfg, q, reg)
	return NewServer(cfg, store, authMgr, q, reg, orch), store, fam, adminUser
}

func TestEndToEndAuthIsolationToolsQuotaAndBackup(t *testing.T) {
	var geminiCallCount atomic.Int32

	// Mock Gemini SSE server supporting:
	// Call 1: returns a client tool call (client_query_12306)
	// Call 2: after receiving client tool result, streams final ticket summary
	mockGemini := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := geminiCallCount.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)

		if n == 1 {
			chunk := map[string]any{
				"candidates": []any{
					map[string]any{
						"content": map[string]any{
							"role": "model",
							"parts": []any{
								map[string]any{
									"functionCall": map[string]any{
										"id":   "fc_12306_1",
										"name": "client_query_12306",
										"args": map[string]any{
											"from_station": "深圳北",
											"to_station":   "香港西九龙",
											"train_date":   "2026-12-03",
										},
									},
								},
							},
						},
					},
				},
				"usageMetadata": map[string]any{"promptTokenCount": 500, "candidatesTokenCount": 40},
			}
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
			return
		}

		// Verify tool response arrived in request body
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "G5669") {
			t.Errorf("expected client tool result G5669 in follow-up request, got: %s", string(body))
		}
		chunk := map[string]any{
			"candidates": []any{
				map[string]any{
					"content": map[string]any{
						"role": "model",
						"parts": []any{
							map[string]any{"text": "明天深圳北到香港西九龙推荐 G5669（06:45→07:00，二等座有票）。"},
						},
					},
					"finishReason": "STOP",
				},
			},
			"usageMetadata": map[string]any{"promptTokenCount": 800, "candidatesTokenCount": 60},
		}
		b, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		fl.Flush()
	}))
	defer mockGemini.Close()

	srv, store, fam, adminUser := setupTestEnv(t, mockGemini.URL)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()

	ctx := context.Background()

	// 1. Invite redeem for Member A (Dad) and Member B (Mom)
	invA, err := store.CreateInviteCode(ctx, fam.ID, "爸", "member", adminUser.ID, 10*time.Minute)
	if err != nil {
		t.Fatalf("create invite A: %v", err)
	}
	invB, err := store.CreateInviteCode(ctx, fam.ID, "妈", "member", adminUser.ID, 10*time.Minute)
	if err != nil {
		t.Fatalf("create invite B: %v", err)
	}

	redeem := func(code, devName string) (access, refresh, devID string) {
		payload, _ := json.Marshal(map[string]string{
			"invite_code":        code,
			"device_name":        devName,
			"device_fingerprint": "fp-" + devName,
		})
		resp, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(payload))
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("redeem failed: status=%d err=%v", resp.StatusCode, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out["access_token"].(string), out["refresh_token"].(string), out["device_id"].(string)
	}

	// Verify redeeming without hyphen works seamlessly!
	tokA, refA, devA := redeem(strings.ReplaceAll(invA.Code, "-", ""), "Pixel-Dad")
	tokB, _, _ := redeem(invB.Code, "Xiaomi-Mom")

	// Update nickname via PATCH /api/v1/me
	nickReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/me", bytes.NewBufferString(`{"display_name":"老爸"}`))
	nickReq.Header.Set("Authorization", "Bearer "+tokA)
	nickResp, _ := http.DefaultClient.Do(nickReq)
	if nickResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on PATCH /api/v1/me, got %d", nickResp.StatusCode)
	}
	_ = nickResp.Body.Close()

	// Reuse of one-time invite must fail
	dupBody, _ := json.Marshal(map[string]string{"invite_code": invA.Code})
	dupResp, _ := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(dupBody))
	if dupResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on reused invite, got %d", dupResp.StatusCode)
	}
	_ = dupResp.Body.Close()

	// 2. Refresh token rotation
	refBody, _ := json.Marshal(map[string]string{"device_id": devA, "refresh_token": refA})
	refResp, _ := http.Post(ts.URL+"/api/v1/auth/refresh", "application/json", bytes.NewReader(refBody))
	if refResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on refresh, got %d", refResp.StatusCode)
	}
	var refOut map[string]any
	_ = json.NewDecoder(refResp.Body).Decode(&refOut)
	_ = refResp.Body.Close()
	tokA = refOut["access_token"].(string)

	// 3. Family shared memory created by A is visible to B
	memReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/family/memories", bytes.NewBufferString(`{"category":"place","region":"HK","title":"香港常住点","content":"旺角朗豪坊附近"}`))
	memReq.Header.Set("Authorization", "Bearer "+tokA)
	memResp, _ := http.DefaultClient.Do(memReq)
	if memResp.StatusCode != http.StatusOK {
		t.Fatalf("create memory status %d", memResp.StatusCode)
	}
	_ = memResp.Body.Close()

	listMemReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/family/memories", nil)
	listMemReq.Header.Set("Authorization", "Bearer "+tokB)
	listMemResp, _ := http.DefaultClient.Do(listMemReq)
	listMemBody, _ := io.ReadAll(listMemResp.Body)
	_ = listMemResp.Body.Close()
	if !strings.Contains(string(listMemBody), "朗豪坊") {
		t.Fatalf("expected Member B to read family shared memory, got: %s", string(listMemBody))
	}

	// 4. Streaming chat triggers client_query_12306 -> suspend -> client submits result -> completes!
	chatReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", bytes.NewBufferString(`{"text":"帮查明天深圳北到香港西九龙的高铁","region":"CN"}`))
	chatReq.Header.Set("Authorization", "Bearer "+tokA)
	chatReq.Header.Set("Content-Type", "application/json")
	chatResp, err := http.DefaultClient.Do(chatReq)
	if err != nil || chatResp.StatusCode != http.StatusOK {
		t.Fatalf("chat stream failed: %v", err)
	}
	sse1Bytes, _ := io.ReadAll(chatResp.Body)
	_ = chatResp.Body.Close()
	sse1 := string(sse1Bytes)
	if !strings.Contains(sse1, "event: client_tool_request") {
		t.Fatalf("expected client_tool_request event, got:\n%s", sse1)
	}

	// Extract turn_token and conversation_id from SSE payload
	var turnToken, convID string
	for _, line := range strings.Split(sse1, "\n") {
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"turn_token"`) {
			var ev map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err == nil {
				turnToken = ev["turn_token"].(string)
				convID = ev["conversation_id"].(string)
			}
		}
	}
	if turnToken == "" || convID == "" {
		t.Fatalf("failed to extract turn_token/conv_id from SSE:\n%s", sse1)
	}

	// Member A resumes with local 12306 query result
	resumePayload := fmt.Sprintf(`{"turn_token":%q,"results":[{"call_id":"fc_12306_1","name":"client_query_12306","result":{"trains":[{"train_no":"G5669","depart":"06:45","arrive":"07:00","second_class":"有"}]}}]}`, turnToken)
	resReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/tool-result", strings.NewReader(resumePayload))
	resReq.Header.Set("Authorization", "Bearer "+tokA)
	resReq.Header.Set("Content-Type", "application/json")
	resResp, err := http.DefaultClient.Do(resReq)
	if err != nil || resResp.StatusCode != http.StatusOK {
		t.Fatalf("tool-result failed: %v", err)
	}
	sse2Bytes, _ := io.ReadAll(resResp.Body)
	_ = resResp.Body.Close()
	sse2 := string(sse2Bytes)
	if !strings.Contains(sse2, "G5669") || !strings.Contains(sse2, "event: done") {
		t.Fatalf("expected final ticket summary + done event, got:\n%s", sse2)
	}

	// 5. Privacy isolation: Member B CANNOT read Member A's conversation messages!
	snoopReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/conversations/"+convID+"/messages", nil)
	snoopReq.Header.Set("Authorization", "Bearer "+tokB)
	snoopResp, _ := http.DefaultClient.Do(snoopReq)
	if snoopResp.StatusCode != http.StatusNotFound {
		t.Fatalf("privacy violation: Member B got %d on Member A's conversation", snoopResp.StatusCode)
	}
	_ = snoopResp.Body.Close()

	// 6. Hard budget fuse blocks new requests when daily limit exceeded
	_ = store.RecordUsage(ctx, fam.ID, adminUser.ID, convID, "gemini-2.5-flash", 1000, 1000, 0.99)
	fuseReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", bytes.NewBufferString(`{"text":"hello"}`))
	fuseReq.Header.Set("Authorization", "Bearer "+tokA)
	fuseResp, _ := http.DefaultClient.Do(fuseReq)
	fuseBody, _ := io.ReadAll(fuseResp.Body)
	_ = fuseResp.Body.Close()
	if !strings.Contains(string(fuseBody), "硬上限") {
		t.Fatalf("expected budget hard fuse block message, got: %s", string(fuseBody))
	}

	// 7. Device revocation takes effect immediately
	if err := store.RevokeDevice(ctx, devA); err != nil {
		t.Fatalf("revoke device: %v", err)
	}
	meReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+tokA)
	meResp, _ := http.DefaultClient.Do(meReq)
	if meResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected immediate 401 after device revoke, got %d", meResp.StatusCode)
	}
	_ = meResp.Body.Close()

	// 8. Online hot backup via SQLite VACUUM INTO succeeds cleanly
	bakPath := filepath.Join(t.TempDir(), "hot-backup.db")
	if err := store.VacuumBackup(ctx, bakPath); err != nil {
		t.Fatalf("vacuum backup failed: %v", err)
	}
}

func TestThreeLevelProviderFailover(t *testing.T) {
	var p1Key1Hits, p1Key2Hits, p1BadModelHits atomic.Int32
	var p1ForceFail atomic.Bool

	// Provider #1 mock (OpenAI-compatible)
	mockProv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p1ForceFail.Load() {
			http.Error(w, "upstream overloaded", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		authHeader := r.Header.Get("Authorization")
		if authHeader == "Bearer sk-p1-rate-limited" {
			p1Key1Hits.Add(1)
			http.Error(w, `{"error":{"message":"rate limit exceeded"}}`, http.StatusTooManyRequests)
			return
		}
		if body.Model == "bad-model-404" {
			p1BadModelHits.Add(1)
			http.Error(w, `{"error":{"message":"model_not_found"}}`, http.StatusNotFound)
			return
		}
		p1Key2Hits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		reply := fmt.Sprintf("P1成功:%s:%s", body.Model, strings.TrimPrefix(authHeader, "Bearer "))
		payload, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": reply}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", payload)
	}))
	defer mockProv1.Close()

	// Provider #2 mock (Backup OpenAI-compatible)
	mockProv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		payload, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": "P2备用供应商接管成功"}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 12, "completion_tokens": 8, "total_tokens": 20},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", payload)
	}))
	defer mockProv2.Close()

	srv, store, fam, adminUser := setupTestEnv(t, mockProv1.URL)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	ctx := context.Background()

	// Configure Provider #1 (priority 1) with 2 keys & 2 models, and Provider #2 (priority 2) as backup
	if err := store.UpsertProvider(ctx, &db.Provider{
		Name:     "Primary-P1",
		Protocol: "openai",
		BaseURL:  mockProv1.URL,
		APIKeys:  []string{"sk-p1-rate-limited", "sk-p1-healthy"},
		Models:   []string{"good-model-1", "good-model-2"},
		Priority: 1,
		IsActive: true,
		Enabled:  true,
	}); err != nil {
		t.Fatalf("upsert P1: %v", err)
	}
	if err := store.UpsertProvider(ctx, &db.Provider{
		Name:     "Backup-P2",
		Protocol: "openai",
		BaseURL:  mockProv2.URL,
		APIKeys:  []string{"sk-p2-ok"},
		Models:   []string{"backup-model"},
		Priority: 2,
		IsActive: false,
		Enabled:  true,
	}); err != nil {
		t.Fatalf("upsert P2: %v", err)
	}

	// Redeem member token
	inv, _ := store.CreateInviteCode(ctx, fam.ID, "测试成员", "member", adminUser.ID, 10*time.Minute)
	redeemBody, _ := json.Marshal(map[string]string{"invite_code": inv.Code, "device_name": "TestPhone", "device_fingerprint": "fp-failover"})
	rResp, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(redeemBody))
	if err != nil || rResp.StatusCode != 200 {
		t.Fatalf("redeem failed: %v", err)
	}
	var rOut map[string]any
	_ = json.NewDecoder(rResp.Body).Decode(&rOut)
	_ = rResp.Body.Close()
	tok := rOut["access_token"].(string)

	callChat := func(prompt string) string {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", bytes.NewBufferString(fmt.Sprintf(`{"text":%q}`, prompt)))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("chat stream failed: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	// Level 1: Key #1 returns 429 -> cools down -> Key #2 succeeds seamlessly!
	sse1 := callChat("测试一级换Key")
	if !strings.Contains(sse1, "P1成功:good-model-1:sk-p1-healthy") || !strings.Contains(sse1, "event: done") {
		t.Fatalf("Level 1 key failover failed, got:\n%s", sse1)
	}
	if p1Key1Hits.Load() != 1 || p1Key2Hits.Load() != 1 {
		t.Fatalf("expected 1 hit on key1 and 1 hit on key2, got k1=%d k2=%d", p1Key1Hits.Load(), p1Key2Hits.Load())
	}

	// Second request should SKIP cooling Key #1 and go straight to Key #2!
	sse1b := callChat("验证冷却跳过Key1")
	if !strings.Contains(sse1b, "P1成功:good-model-1:sk-p1-healthy") {
		t.Fatalf("expected healthy key #2 directly, got:\n%s", sse1b)
	}
	if p1Key1Hits.Load() != 1 {
		t.Fatalf("expected cooling Key #1 to be skipped (still 1 hit), got %d hits", p1Key1Hits.Load())
	}

	// Level 2: Model #1 returns 404 -> skips remaining keys on bad model & falls back to Model #2!
	provs, _ := store.ListProviders(ctx)
	var p1ID string
	for _, p := range provs {
		if p.Name == "Primary-P1" {
			p1ID = p.ID
		}
	}
	if err := store.UpsertProvider(ctx, &db.Provider{
		ID:       p1ID,
		Name:     "Primary-P1",
		Protocol: "openai",
		BaseURL:  mockProv1.URL,
		APIKeys:  []string{"sk-p1-healthy", "sk-p1-healthy-2"},
		Models:   []string{"bad-model-404", "good-model-2"},
		Priority: 1,
		IsActive: true,
		Enabled:  true,
	}); err != nil {
		t.Fatalf("update P1 models: %v", err)
	}
	sse2 := callChat("测试二级换模型")
	if !strings.Contains(sse2, "P1成功:good-model-2:sk-p1-healthy") {
		t.Fatalf("Level 2 model failover failed, got:\n%s", sse2)
	}
	if p1BadModelHits.Load() != 1 {
		t.Fatalf("expected 404 bad-model to jump immediately without retrying key #2 (1 hit), got %d", p1BadModelHits.Load())
	}

	// Level 3: Primary-P1 completely down (503) -> seamlessly falls back to Backup-P2!
	p1ForceFail.Store(true)
	sse3 := callChat("测试三级换供应商")
	if !strings.Contains(sse3, "P2备用供应商接管成功") || !strings.Contains(sse3, `"model":"backup-model"`) {
		t.Fatalf("Level 3 cross-provider failover failed, got:\n%s", sse3)
	}
}

func TestRecordSeparationAndMemberHabitProfiler(t *testing.T) {
	var lastPromptForA, lastPromptForB string
	var callIdx atomic.Int32

	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		bodyStr := string(bodyBytes)
		w.Header().Set("Content-Type", "text/event-stream")

		// If this is the async title refinement call, return a short refined title cleanly
		if strings.Contains(bodyStr, "只输出极简中文标题") {
			payload, _ := json.Marshal(map[string]any{
				"choices": []any{map[string]any{"delta": map[string]any{"content": "深圳天气与高铁出行"}, "finish_reason": "stop"}},
				"usage":   map[string]any{"prompt_tokens": 30, "completion_tokens": 8, "total_tokens": 38},
			})
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", payload)
			return
		}

		// If this is the profiler summarization call, return structured JSON profile
		if strings.Contains(bodyStr, "成员习惯与情况分析师") {
			reply := `{"summary":"成员经常关注深圳天气且偏爱早班高铁出行，提问简洁直接。","habits":["常查深圳实时天气","偏好直接给出行建议"],"preferences":["偏好早班高铁二等座"],"recent_topics":["深圳天气","周末出行"]}`
			payload, _ := json.Marshal(map[string]any{
				"choices": []any{map[string]any{"delta": map[string]any{"content": reply}, "finish_reason": "stop"}},
				"usage":   map[string]any{"prompt_tokens": 120, "completion_tokens": 60, "total_tokens": 180},
			})
			_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", payload)
			return
		}

		n := callIdx.Add(1)
		if strings.Contains(bodyStr, "明天出门要带伞吗") {
			lastPromptForA = bodyStr
		} else if strings.Contains(bodyStr, `"你好"`) && n >= 2 {
			lastPromptForB = bodyStr
		}
		payload, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": "收到，我来帮你看。"}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 40, "completion_tokens": 10, "total_tokens": 50},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", payload)
	}))
	defer mockLLM.Close()

	srv, store, fam, adminUser := setupTestEnv(t, mockLLM.URL)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	ctx := context.Background()

	// Disable auto background summary during deterministic unit test
	_ = store.SetSetting(ctx, "profile_auto_summary_enabled", "false")
	if err := store.UpsertProvider(ctx, &db.Provider{
		Name:     "MockOpenAI",
		Protocol: "openai",
		BaseURL:  mockLLM.URL,
		APIKeys:  []string{"sk-test"},
		Models:   []string{"mock-chat"},
		Priority: 1,
		IsActive: true,
		Enabled:  true,
	}); err != nil {
		t.Fatalf("upsert provider: %v", err)
	}

	redeem := func(hint string) (token, userID string) {
		inv, _ := store.CreateInviteCode(ctx, fam.ID, hint, "member", adminUser.ID, 10*time.Minute)
		b, _ := json.Marshal(map[string]string{"invite_code": inv.Code, "device_name": "Phone-" + hint, "device_fingerprint": "fp-" + hint})
		resp, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(b))
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("redeem %s failed: %v", hint, err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		userObj, _ := out["user"].(map[string]any)
		return out["access_token"].(string), userObj["id"].(string)
	}

	tokA, uidA := redeem("爸")
	tokB, _ := redeem("妈")

	// 1. Member A chats and gets a conversation created
	req1, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", bytes.NewBufferString(`{"text":"查一下深圳今天天气，我明天坐早班高铁"}`))
	req1.Header.Set("Authorization", "Bearer "+tokA)
	req1.Header.Set("Content-Type", "application/json")
	resp1, _ := http.DefaultClient.Do(req1)
	_, _ = io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()

	convsA, _ := store.ListConversationsForUser(ctx, uidA, 10)
	if len(convsA) != 1 {
		t.Fatalf("expected 1 conversation for A, got %d", len(convsA))
	}
	convID := convsA[0].ID

	// 2. Member A deletes the conversation on their mobile phone (frontend soft-delete)
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/conversations/"+convID, nil)
	delReq.Header.Set("Authorization", "Bearer "+tokA)
	delResp, _ := http.DefaultClient.Do(delReq)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on mobile delete, got %d", delResp.StatusCode)
	}
	_ = delResp.Body.Close()

	// Phone list for Member A must now be empty and messages endpoint must return 404
	convsAAfter, _ := store.ListConversationsForUser(ctx, uidA, 10)
	if len(convsAAfter) != 0 {
		t.Fatalf("expected 0 visible phone conversations after delete, got %d", len(convsAAfter))
	}
	msgReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/conversations/"+convID+"/messages", nil)
	msgReq.Header.Set("Authorization", "Bearer "+tokA)
	msgResp, _ := http.DefaultClient.Do(msgReq)
	if msgResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for frontend-deleted conversation on mobile API, got %d", msgResp.StatusCode)
	}
	_ = msgResp.Body.Close()

	// 3. Backend Admin Hub MUST STILL retain the full conversation & messages with user_deleted=true!
	adminConvs, err := store.AdminListConversations(ctx, fam.ID, uidA, "", 20)
	if err != nil || len(adminConvs) != 1 || !adminConvs[0].UserDeleted || adminConvs[0].MessageCount < 2 {
		t.Fatalf("backend archive should retain frontend-deleted conversation, got %+v err=%v", adminConvs, err)
	}

	// 4. Backend Hub summarizes Member A's habits EVEN AFTER phone deleted the chat, and preserves manual notes!
	if err := store.UpdateMemberProfileManual(ctx, uidA, fam.ID, "", "老爸有老花眼，回答尽量简洁分条", true); err != nil {
		t.Fatalf("save manual notes: %v", err)
	}
	prof, err := srv.orch.SummarizeMemberProfile(ctx, uidA)
	if err != nil {
		t.Fatalf("SummarizeMemberProfile failed: %v", err)
	}
	if !strings.Contains(prof.Summary, "深圳天气") || len(prof.Habits) != 2 {
		t.Fatalf("unexpected profile summary: %+v", prof)
	}
	if prof.ManualNotes != "老爸有老花眼，回答尽量简洁分条" {
		t.Fatalf("manual_notes must NOT be overwritten by AI summary, got %q", prof.ManualNotes)
	}

	// 5. Personal profile injects ONLY into Member A's chats, NEVER into Member B's chats!
	req2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", bytes.NewBufferString(`{"text":"明天出门要带伞吗"}`))
	req2.Header.Set("Authorization", "Bearer "+tokA)
	req2.Header.Set("Content-Type", "application/json")
	resp2, _ := http.DefaultClient.Do(req2)
	_, _ = io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()

	req3, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", bytes.NewBufferString(`{"text":"你好"}`))
	req3.Header.Set("Authorization", "Bearer "+tokB)
	req3.Header.Set("Content-Type", "application/json")
	resp3, _ := http.DefaultClient.Do(req3)
	_, _ = io.ReadAll(resp3.Body)
	_ = resp3.Body.Close()

	if !strings.Contains(lastPromptForA, "偏好早班高铁二等座") || !strings.Contains(lastPromptForA, "老花眼") {
		t.Fatalf("expected Member A personal profile & manual notes in A's prompt, got:\n%s", lastPromptForA)
	}
	if strings.Contains(lastPromptForB, "偏好早班高铁二等座") || strings.Contains(lastPromptForB, "老花眼") {
		t.Fatalf("PRIVACY FAILURE: Member A's profile leaked into Member B's prompt!")
	}

	// 6. Admin restore makes the conversation visible on Member A's phone again
	if err := store.AdminRestoreConversationForUser(ctx, convID, fam.ID); err != nil {
		t.Fatalf("admin restore failed: %v", err)
	}
	restoredList, _ := store.ListConversationsForUser(ctx, uidA, 10)
	if len(restoredList) != 2 { // convID restored + new conv from req2
		t.Fatalf("expected 2 phone conversations after restore, got %d", len(restoredList))
	}
}

func TestV02Features_MemorySavedSSE_Reminders_CloudTTS_And_DocUpload(t *testing.T) {
	var geminiTurn atomic.Int32
	var sawTextDoc atomic.Bool
	var sawPDFInline atomic.Bool

	mockGemini := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		bodyStr := string(bodyBytes)
		// Ignore async title refinement calls
		if strings.Contains(bodyStr, "生成极简中文对话标题") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"体检报告与饮食记录"}]}}]}`))
			return
		}
		n := geminiTurn.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)

		if n == 1 {
			if strings.Contains(bodyStr, "空腹血糖 5.4") {
				sawTextDoc.Store(true)
			}
			if strings.Contains(bodyStr, `"mimeType":"application/pdf"`) {
				sawPDFInline.Store(true)
			}
			chunk := map[string]any{
				"candidates": []any{
					map[string]any{
						"content": map[string]any{
							"role": "model",
							"parts": []any{
								map[string]any{
									"functionCall": map[string]any{
										"id":   "fc_mem_1",
										"name": "save_shared_memory",
										"args": map[string]any{
											"category": "preference",
											"title":    "爸爸血糖关注点",
											"content":  "需要控制甜食，定期复查空腹血糖",
										},
									},
								},
							},
						},
					},
				},
			}
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
			return
		}

		chunk := map[string]any{
			"candidates": []any{
				map[string]any{
					"content": map[string]any{
						"role":  "model",
						"parts": []any{map[string]any{"text": "已查看您上传的 PDF 与体检说明，并记入家庭共享记忆。"}},
					},
					"finishReason": "STOP",
				},
			},
		}
		b, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		fl.Flush()
	}))
	defer mockGemini.Close()

	mockTTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/v1/audio/speech") {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-tts-demo" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3-MOCK-MP3-PAYLOAD-FOR-TEST-0123456789"))
	}))
	defer mockTTS.Close()

	srv, store, fam, adminUser := setupTestEnv(t, mockGemini.URL)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()

	ctx := context.Background()
	inv, err := store.CreateInviteCode(ctx, fam.ID, "妈", "member", adminUser.ID, 10*time.Minute)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	redeemBody, _ := json.Marshal(map[string]string{
		"invite_code":        inv.Code,
		"device_name":        "Phone-V02",
		"device_fingerprint": "fp-v02",
	})
	rResp, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(redeemBody))
	if err != nil || rResp.StatusCode != 200 {
		t.Fatalf("redeem failed: %v", err)
	}
	var rOut map[string]any
	_ = json.NewDecoder(rResp.Body).Decode(&rOut)
	_ = rResp.Body.Close()
	token := rOut["access_token"].(string)

	// 1. Cloud TTS defaults to unconfigured (501 fallback) and /api/v1/me reports cloud_tts_enabled=false
	meReq1, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/me", nil)
	meReq1.Header.Set("Authorization", "Bearer "+token)
	meResp1, _ := http.DefaultClient.Do(meReq1)
	var meOut1 map[string]any
	_ = json.NewDecoder(meResp1.Body).Decode(&meOut1)
	_ = meResp1.Body.Close()
	if meOut1["cloud_tts_enabled"] != false {
		t.Fatalf("expected cloud_tts_enabled=false by default, got %v", meOut1["cloud_tts_enabled"])
	}

	ttsReq1, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/tts", bytes.NewBufferString(`{"text":"你好世界","speed":1.0}`))
	ttsReq1.Header.Set("Authorization", "Bearer "+token)
	ttsReq1.Header.Set("Content-Type", "application/json")
	ttsResp1, _ := http.DefaultClient.Do(ttsReq1)
	if ttsResp1.StatusCode != http.StatusNotImplemented {
		t.Fatalf("expected 501 when cloud TTS unconfigured, got %d", ttsResp1.StatusCode)
	}
	_ = ttsResp1.Body.Close()

	// 2. Enable Cloud TTS -> /api/v1/me reports true and /api/v1/tts streams MP3 bytes
	_ = store.SetSetting(ctx, "tts_provider", "openai_compat")
	_ = store.SetSetting(ctx, "tts_base_url", mockTTS.URL)
	_ = store.SetSetting(ctx, "tts_api_key", "sk-tts-demo")
	_ = store.SetSetting(ctx, "tts_model", "tts-1")
	_ = store.SetSetting(ctx, "tts_voice", "alloy")

	ttsReq2, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/tts", bytes.NewBufferString(`{"text":"早上好，今天记得带伞","speed":1.1}`))
	ttsReq2.Header.Set("Authorization", "Bearer "+token)
	ttsReq2.Header.Set("Content-Type", "application/json")
	ttsResp2, err := http.DefaultClient.Do(ttsReq2)
	if err != nil || ttsResp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on configured cloud TTS, got status=%d err=%v", ttsResp2.StatusCode, err)
	}
	mp3Bytes, _ := io.ReadAll(ttsResp2.Body)
	_ = ttsResp2.Body.Close()
	if !strings.Contains(string(mp3Bytes), "ID3-MOCK-MP3") {
		t.Fatalf("unexpected TTS audio payload: %q", string(mp3Bytes))
	}

	// 3. Upcoming reminders endpoint returns ONLY today & tomorrow trips
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	tomorrowStr := now.AddDate(0, 0, 1).Format("2006-01-02")
	farStr := now.AddDate(0, 0, 6).Format("2006-01-02")
	_ = store.UpsertSharedTrip(ctx, &db.SharedTrip{FamilyID: fam.ID, Title: "今天高铁", TripDate: todayStr, Origin: "上海", Destination: "", TrainOrFlight: "G101", CreatedBy: adminUser.ID})
	_ = store.UpsertSharedTrip(ctx, &db.SharedTrip{FamilyID: fam.ID, Title: "明天航班", TripDate: tomorrowStr, Origin: "北京", Destination: "", TrainOrFlight: "CA1234", CreatedBy: adminUser.ID})
	_ = store.UpsertSharedTrip(ctx, &db.SharedTrip{FamilyID: fam.ID, Title: "下周远行", TripDate: farStr, Origin: "广州", Destination: "", TrainOrFlight: "G800", CreatedBy: adminUser.ID})

	remReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/reminders/upcoming", nil)
	remReq.Header.Set("Authorization", "Bearer "+token)
	remResp, err := http.DefaultClient.Do(remReq)
	if err != nil || remResp.StatusCode != http.StatusOK {
		t.Fatalf("upcoming reminders failed: %v", err)
	}
	var remOut struct {
		Items []struct {
			Title     string `json:"title"`
			DaysUntil int    `json:"days_until"`
		} `json:"items"`
	}
	_ = json.NewDecoder(remResp.Body).Decode(&remOut)
	_ = remResp.Body.Close()
	if len(remOut.Items) != 2 {
		t.Fatalf("expected exactly 2 upcoming reminders (today & tomorrow), got %+v", remOut.Items)
	}

	// 4. Multipart PDF + TXT upload triggers inline text + application/pdf part & emits SSE memory_saved event
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("text", "帮我看这两份体检文档并记住血糖注意事项")
	wTxt, _ := mw.CreateFormFile("media", "notes.txt")
	_, _ = wTxt.Write([]byte("空腹血糖 5.4 mmol/L，建议清淡饮食"))
	wPdf, _ := mw.CreateFormFile("media", "report.pdf")
	_, _ = wPdf.Write([]byte("%PDF-1.4\n%MockPDFContent\n"))
	_ = mw.Close()

	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/chat/stream", &mpBuf)
	upReq.Header.Set("Authorization", "Bearer "+token)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upResp, err := http.DefaultClient.Do(upReq)
	if err != nil || upResp.StatusCode != http.StatusOK {
		t.Fatalf("multipart doc upload failed: %v", err)
	}
	sseBytes, _ := io.ReadAll(upResp.Body)
	_ = upResp.Body.Close()
	sseText := string(sseBytes)

	if !sawTextDoc.Load() {
		t.Errorf("expected plain text document content to be forwarded to model")
	}
	if !sawPDFInline.Load() {
		t.Errorf("expected application/pdf inlineData part to be forwarded to model")
	}
	if !strings.Contains(sseText, "event: memory_saved") || !strings.Contains(sseText, "爸爸血糖关注点") {
		t.Errorf("expected SSE memory_saved event in stream, got:\n%s", sseText)
	}
	if !strings.Contains(sseText, "event: done") {
		t.Errorf("expected done event in stream, got:\n%s", sseText)
	}
}

func TestTransitEndpointsAndFavoriteIsolation(t *testing.T) {
	srv, store, fam, adminUser := setupTestEnv(t, "http://127.0.0.1:1")
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	ctx := context.Background()

	redeem := func(hint string) string {
		inv, _ := store.CreateInviteCode(ctx, fam.ID, hint, "member", adminUser.ID, 10*time.Minute)
		b, _ := json.Marshal(map[string]string{"invite_code": inv.Code, "device_name": "Dev-" + hint, "device_fingerprint": "fp-" + hint})
		resp, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(b))
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("redeem %s failed: %v", hint, err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		return out["access_token"].(string)
	}

	tokA := redeem("爸")
	tokB := redeem("妈")

	// Member A saves a favorite stop twice -> deduplicated to 1 record
	favBody := `{"kind":"route_stop","provider":"hk_kmb","city":"香港","stop_id":"STOP_1","stop_name":"旺角街市","route":"1A","direction":"O","destination":"中秀茂坪","label":"1A · 旺角街市"}`
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/transit/favorites", strings.NewReader(favBody))
		req.Header.Set("Authorization", "Bearer "+tokA)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("save favorite #%d failed: %v", i, err)
		}
		_ = resp.Body.Close()
	}

	listA, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/transit/favorites", nil)
	listA.Header.Set("Authorization", "Bearer "+tokA)
	respA, _ := http.DefaultClient.Do(listA)
	var outA struct {
		Items []db.TransitFavorite `json:"items"`
	}
	_ = json.NewDecoder(respA.Body).Decode(&outA)
	_ = respA.Body.Close()
	if len(outA.Items) != 1 || outA.Items[0].Route != "1A" {
		t.Fatalf("expected 1 deduplicated favorite for Member A, got %+v", outA.Items)
	}

	// Member B cannot see or delete Member A's private bus favorites
	listB, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/transit/favorites", nil)
	listB.Header.Set("Authorization", "Bearer "+tokB)
	respB, _ := http.DefaultClient.Do(listB)
	var outB struct {
		Items []db.TransitFavorite `json:"items"`
	}
	_ = json.NewDecoder(respB.Body).Decode(&outB)
	_ = respB.Body.Close()
	if len(outB.Items) != 0 {
		t.Fatalf("expected 0 favorites for Member B, got %+v", outB.Items)
	}

	// Member A deletes own favorite cleanly
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/transit/favorites/"+outA.Items[0].ID, nil)
	delReq.Header.Set("Authorization", "Bearer "+tokA)
	delResp, _ := http.DefaultClient.Do(delReq)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting favorite, got %d", delResp.StatusCode)
	}
	_ = delResp.Body.Close()
}

func TestMobileAdminInvitesAndPermissionGuardrails(t *testing.T) {
	srv, store, fam, primaryAdmin := setupTestEnv(t, "http://127.0.0.1:1")
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	ctx := context.Background()

	redeemRole := func(hint, role string) (token, uid, devID string) {
		inv, err := store.CreateInviteCode(ctx, fam.ID, hint, role, primaryAdmin.ID, 10*time.Minute)
		if err != nil {
			t.Fatalf("create invite %s: %v", hint, err)
		}
		b, _ := json.Marshal(map[string]string{
			"invite_code":        inv.Code,
			"device_name":        "Phone-" + hint,
			"device_fingerprint": "fp-" + hint,
		})
		resp, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", bytes.NewReader(b))
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("redeem %s failed: status=%d err=%v", hint, resp.StatusCode, err)
		}
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		u := out["user"].(map[string]any)
		return out["access_token"].(string), u["id"].(string), out["device_id"].(string)
	}

	doReq := func(method, path, token, body string) *http.Response {
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s err: %v", method, path, err)
		}
		return resp
	}

	admTok, admUID, admDevID := redeemRole("手机管理员", "admin")
	memTok, memUID, memDevID := redeemRole("普通成员", "member")

	// 1. Plain member is forbidden from inviting or viewing members
	for _, tc := range []struct{ m, p, b string }{
		{http.MethodGet, "/api/v1/family/invites", ""},
		{http.MethodPost, "/api/v1/family/invites", `{"display_name_hint":"朋友","role":"member"}`},
		{http.MethodGet, "/api/v1/family/members", ""},
		{http.MethodGet, "/api/v1/family/devices", ""},
	} {
		resp := doReq(tc.m, tc.p, memTok, tc.b)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 for plain member on %s %s, got %d", tc.m, tc.p, resp.StatusCode)
		}
	}

	// 2. Mobile admin creates an admin invite & revokes a disposable member invite
	rAdmInv := doReq(http.MethodPost, "/api/v1/family/invites", admTok, `{"display_name_hint":"副管","role":"admin","ttl_minutes":30}`)
	if rAdmInv.StatusCode != http.StatusOK {
		t.Fatalf("mobile admin create admin invite failed: %d", rAdmInv.StatusCode)
	}
	var admInv db.InviteCode
	_ = json.NewDecoder(rAdmInv.Body).Decode(&admInv)
	_ = rAdmInv.Body.Close()

	rDisp := doReq(http.MethodPost, "/api/v1/family/invites", admTok, `{"display_name_hint":"撤销测试","role":"member","ttl_minutes":10}`)
	var dispInv db.InviteCode
	_ = json.NewDecoder(rDisp.Body).Decode(&dispInv)
	_ = rDisp.Body.Close()

	rRev := doReq(http.MethodDelete, "/api/v1/family/invites/"+dispInv.Code, admTok, "")
	_ = rRev.Body.Close()
	if rRev.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 revoking unused invite, got %d", rRev.StatusCode)
	}
	// Redeeming revoked invite must fail
	redeemRev, _ := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json", strings.NewReader(fmt.Sprintf(`{"invite_code":%q}`, dispInv.Code)))
	_ = redeemRev.Body.Close()
	if redeemRev.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 redeeming revoked invite, got %d", redeemRev.StatusCode)
	}

	// 3. Guardrails: mobile admin cannot modify self (400) or primary Web admin (403)
	rSelf := doReq(http.MethodPatch, "/api/v1/family/members/"+admUID, admTok, `{"role":"member"}`)
	_ = rSelf.Body.Close()
	if rSelf.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 modifying self, got %d", rSelf.StatusCode)
	}
	rPrim := doReq(http.MethodPatch, "/api/v1/family/members/"+primaryAdmin.ID, admTok, `{"disabled":true}`)
	_ = rPrim.Body.Close()
	if rPrim.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 modifying primary bootstrap admin, got %d", rPrim.StatusCode)
	}

	// 4. Mobile admin delegates can_invite=true and revokes can_edit_family=false on Member
	rPatch := doReq(http.MethodPatch, "/api/v1/family/members/"+memUID, admTok, `{"can_invite":true,"can_edit_family":false}`)
	_ = rPatch.Body.Close()
	if rPatch.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating member perms, got %d", rPatch.StatusCode)
	}

	// Verify /api/v1/me reflects updated live permissions immediately
	rMe := doReq(http.MethodGet, "/api/v1/me", memTok, "")
	var meOut map[string]any
	_ = json.NewDecoder(rMe.Body).Decode(&meOut)
	_ = rMe.Body.Close()
	if meOut["can_invite"] != true || meOut["can_edit_family"] != false {
		t.Fatalf("expected live me perms can_invite=true can_edit_family=false, got %+v", meOut)
	}

	// 5. Delegated member cannot escalate to admin invite, cannot see admin's invite, and cannot edit shared memories
	rEsc := doReq(http.MethodPost, "/api/v1/family/invites", memTok, `{"role":"admin"}`)
	_ = rEsc.Body.Close()
	if rEsc.StatusCode != http.StatusForbidden {
		t.Fatalf("privilege escalation blocked failed: got %d", rEsc.StatusCode)
	}
	rMemInv := doReq(http.MethodPost, "/api/v1/family/invites", memTok, `{"display_name_hint":"表弟","role":"member","ttl_minutes":15}`)
	if rMemInv.StatusCode != http.StatusOK {
		t.Fatalf("delegated member should issue member invite, got %d", rMemInv.StatusCode)
	}
	_ = rMemInv.Body.Close()

	rListMemInv := doReq(http.MethodGet, "/api/v1/family/invites", memTok, "")
	listBody, _ := io.ReadAll(rListMemInv.Body)
	_ = rListMemInv.Body.Close()
	if strings.Contains(string(listBody), admInv.Code) {
		t.Fatalf("delegated non-admin must NOT see admin invite created by owner")
	}

	rEditMem := doReq(http.MethodPost, "/api/v1/family/memories", memTok, `{"category":"note","title":"t","content":"c"}`)
	_ = rEditMem.Body.Close()
	if rEditMem.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 editing family memory when can_edit_family=false, got %d", rEditMem.StatusCode)
	}
	rReadMem := doReq(http.MethodGet, "/api/v1/family/memories", memTok, "")
	_ = rReadMem.Body.Close()
	if rReadMem.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 reading family memory, got %d", rReadMem.StatusCode)
	}

	// 6. Mobile admin kicks member's device -> immediate 401
	rKick := doReq(http.MethodPost, "/api/v1/family/devices/"+memDevID+"/revoke", admTok, "{}")
	_ = rKick.Body.Close()
	if rKick.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 revoking member device, got %d", rKick.StatusCode)
	}
	rAfterKick := doReq(http.MethodGet, "/api/v1/me", memTok, "")
	_ = rAfterKick.Body.Close()
	if rAfterKick.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected immediate 401 after device kick, got %d", rAfterKick.StatusCode)
	}

	// 7. Re-login invite for existing member restores conversations & preserves same user_id
	memConv, err := store.CreateConversation(ctx, memUID, fam.ID, "重装前的老对话")
	if err != nil {
		t.Fatalf("seed conversation failed: %v", err)
	}
	rRelogin := doReq(http.MethodPost, "/api/v1/family/invites", admTok, fmt.Sprintf(`{"target_user_id":%q,"ttl_minutes":10}`, memUID))
	if rRelogin.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 creating relogin invite, got %d", rRelogin.StatusCode)
	}
	var reloginInv db.InviteCode
	_ = json.NewDecoder(rRelogin.Body).Decode(&reloginInv)
	_ = rRelogin.Body.Close()
	if reloginInv.TargetUserID != memUID {
		t.Fatalf("expected target_user_id=%s, got %+v", memUID, reloginInv)
	}

	redeemRelogin, err := http.Post(ts.URL+"/api/v1/auth/redeem", "application/json",
		strings.NewReader(fmt.Sprintf(`{"invite_code":%q,"display_name":"新机误填","device_name":"NewPhone"}`, reloginInv.Code)))
	if err != nil || redeemRelogin.StatusCode != http.StatusOK {
		t.Fatalf("relogin redeem failed: err=%v status=%v", err, redeemRelogin)
	}
	var reloginAuth struct {
		AccessToken string  `json:"access_token"`
		DeviceID    string  `json:"device_id"`
		User        db.User `json:"user"`
	}
	_ = json.NewDecoder(redeemRelogin.Body).Decode(&reloginAuth)
	_ = redeemRelogin.Body.Close()
	if reloginAuth.User.ID != memUID {
		t.Fatalf("relogin must bind existing user %s, got new user %s", memUID, reloginAuth.User.ID)
	}

	rConvs := doReq(http.MethodGet, "/api/v1/conversations", reloginAuth.AccessToken, "")
	convsRaw, _ := io.ReadAll(rConvs.Body)
	_ = rConvs.Body.Close()
	if !strings.Contains(string(convsRaw), memConv.ID) {
		t.Fatalf("expected relogged-in device to see existing conversation %s, got %s", memConv.ID, string(convsRaw))
	}

	// Delegated non-admin member (can_invite=true) must NOT issue a relogin invite for another user
	rReloginForbid := doReq(http.MethodPost, "/api/v1/family/invites", reloginAuth.AccessToken, fmt.Sprintf(`{"target_user_id":%q}`, admUID))
	_ = rReloginForbid.Body.Close()
	if rReloginForbid.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for delegated non-admin issuing relogin code, got %d", rReloginForbid.StatusCode)
	}

	// 8. Merge duplicate member's conversation into memUID & delete source atomically
	dupInv, err := store.CreateInviteCode(ctx, fam.ID, "重复旧号", "member", primaryAdmin.ID, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	dupUser, _, err := store.RedeemInvite(ctx, dupInv.Code, "重复旧号", "OldPhone", "fp-old", "hash-old", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	dupConv, err := store.CreateConversation(ctx, dupUser.ID, fam.ID, "重复号里的记录")
	if err != nil {
		t.Fatal(err)
	}
	// Seed overlapping + unique transit favorites to verify deduplication during MergeUserData
	if err := store.UpsertTransitFavorite(ctx, &db.TransitFavorite{
		UserID: memUID, FamilyID: fam.ID, Kind: "stop", Provider: "kmb", City: "Hong Kong",
		StopID: "STOP-1", StopName: "旺角站", Route: "1A", Direction: "O", ServiceType: "1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertTransitFavorite(ctx, &db.TransitFavorite{
		UserID: dupUser.ID, FamilyID: fam.ID, Kind: "stop", Provider: "kmb", City: "Hong Kong",
		StopID: "STOP-1", StopName: "旺角站", Route: "1A", Direction: "O", ServiceType: "1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertTransitFavorite(ctx, &db.TransitFavorite{
		UserID: dupUser.ID, FamilyID: fam.ID, Kind: "stop", Provider: "kmb", City: "Hong Kong",
		StopID: "STOP-2", StopName: "尖沙咀", Route: "2", Direction: "I", ServiceType: "1",
	}); err != nil {
		t.Fatal(err)
	}

	mRes, err := store.MergeUserData(ctx, fam.ID, dupUser.ID, memUID, true)
	if err != nil || mRes.Conversations != 1 || mRes.Favorites != 1 || !mRes.SourceDeleted {
		t.Fatalf("merge failed (expected 1 unique favorite transferred): res=%+v err=%v", mRes, err)
	}
	mergedFavs, err := store.ListTransitFavorites(ctx, memUID)
	if err != nil || len(mergedFavs) != 2 {
		t.Fatalf("expected 2 deduplicated favorites on %s, got len=%d err=%v", memUID, len(mergedFavs), err)
	}
	if _, err := store.GetUserByID(ctx, dupUser.ID); err == nil {
		t.Fatalf("expected merged source user %s to be deleted", dupUser.ID)
	}
	mergedConvs, err := store.ListConversationsForUser(ctx, memUID, 20)
	if err != nil || len(mergedConvs) != 2 {
		t.Fatalf("expected 2 merged conversations on %s (including %s), got %+v err=%v", memUID, dupConv.ID, mergedConvs, err)
	}

	// 9. Hard delete guardrails, physical deletion, and orphan generated-image cleanup
	rDelSelf := doReq(http.MethodDelete, "/api/v1/family/members/"+admUID, admTok, "")
	_ = rDelSelf.Body.Close()
	if rDelSelf.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting self, got %d", rDelSelf.StatusCode)
	}
	rDelPrim := doReq(http.MethodDelete, "/api/v1/family/members/"+primaryAdmin.ID, admTok, "")
	_ = rDelPrim.Body.Close()
	if rDelPrim.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 deleting primary admin, got %d", rDelPrim.StatusCode)
	}
	rDelSelfDev := doReq(http.MethodDelete, "/api/v1/family/devices/"+admDevID, admTok, "")
	_ = rDelSelfDev.Body.Close()
	if rDelSelfDev.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting current active device, got %d", rDelSelfDev.StatusCode)
	}

	rDelOldDev := doReq(http.MethodDelete, "/api/v1/family/devices/"+memDevID, admTok, "")
	_ = rDelOldDev.Body.Close()
	if rDelOldDev.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 physically deleting old device, got %d", rDelOldDev.StatusCode)
	}
	if _, err := store.GetDeviceByID(ctx, memDevID); err == nil {
		t.Fatalf("expected deleted device %s to be removed from DB", memDevID)
	}

	// Seed 3 generated images: (1) owned by memUID, (2) owned by admUID, (3) in-flight unreferenced
	tinyPNG := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 1}
	memImgID, _, err := gemini.SaveGeneratedImage(srv.cfg.DataDir, fam.ID, "image/png", tinyPNG)
	if err != nil {
		t.Fatal(err)
	}
	admImgID, _, err := gemini.SaveGeneratedImage(srv.cfg.DataDir, fam.ID, "image/png", tinyPNG)
	if err != nil {
		t.Fatal(err)
	}
	inflightImgID, _, err := gemini.SaveGeneratedImage(srv.cfg.DataDir, fam.ID, "image/png", tinyPNG)
	if err != nil {
		t.Fatal(err)
	}
	admConv, err := store.CreateConversation(ctx, admUID, fam.ID, "管理员图片会话")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddMessage(ctx, &db.Message{
		ConversationID: memConv.ID, UserID: memUID, FamilyID: fam.ID, Role: "assistant", Content: "画好了",
		MediaMetaJSON: fmt.Sprintf(`[{"kind":"generated_image","id":%q,"url":"/api/v1/generated/%s"}]`, memImgID, memImgID),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMessage(ctx, &db.Message{
		ConversationID: admConv.ID, UserID: admUID, FamilyID: fam.ID, Role: "assistant", Content: "管理员的图",
		MediaMetaJSON: fmt.Sprintf(`[{"kind":"generated_image","id":%q,"url":"/api/v1/generated/%s"}]`, admImgID, admImgID),
	}); err != nil {
		t.Fatal(err)
	}

	rDelMem := doReq(http.MethodDelete, "/api/v1/family/members/"+memUID, admTok, "")
	_ = rDelMem.Body.Close()
	if rDelMem.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 physically deleting member, got %d", rDelMem.StatusCode)
	}
	if _, err := store.GetUserByID(ctx, memUID); err == nil {
		t.Fatalf("expected deleted member %s to be removed from DB", memUID)
	}
	if _, _, err := gemini.ResolveGeneratedImagePath(srv.cfg.DataDir, fam.ID, memImgID); err == nil {
		t.Fatalf("expected orphan image %s of deleted member to be removed from disk", memImgID)
	}
	if _, _, err := gemini.ResolveGeneratedImagePath(srv.cfg.DataDir, fam.ID, admImgID); err != nil {
		t.Fatalf("active image %s of remaining admin must NOT be removed: %v", admImgID, err)
	}
	if _, _, err := gemini.ResolveGeneratedImagePath(srv.cfg.DataDir, fam.ID, inflightImgID); err != nil {
		t.Fatalf("in-flight image %s must NOT be removed: %v", inflightImgID, err)
	}

	// 10. App /api/v1/usage: admin can inspect whole family, regular member is strictly isolated to self
	mem2Inv, err := store.CreateInviteCode(ctx, fam.ID, "孩子", "member", primaryAdmin.ID, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	childAuthResp := doReq(http.MethodPost, "/api/v1/auth/redeem", "", fmt.Sprintf(`{"invite_code":%q,"device_name":"ChildPhone","device_fingerprint":"fp-child"}`, mem2Inv.Code))
	var childAuth struct {
		AccessToken string  `json:"access_token"`
		User        db.User `json:"user"`
	}
	_ = json.NewDecoder(childAuthResp.Body).Decode(&childAuth)
	_ = childAuthResp.Body.Close()

	_ = store.RecordUsageDetail(ctx, db.UsageRecord{
		FamilyID: fam.ID, UserID: admUID, Kind: "chat", ProviderName: "Gemini", Model: "gemini-2.5-pro",
		PromptTokens: 2000, OutputTokens: 500, EstimatedUSD: 0.0075,
	})
	_ = store.RecordUsageDetail(ctx, db.UsageRecord{
		FamilyID: fam.ID, UserID: childAuth.User.ID, Kind: "chat", ProviderName: "Gemini", Model: "gemini-2.5-flash",
		PromptTokens: 300, OutputTokens: 100, EstimatedUSD: 0.00034,
	})

	// Regular member attempting to query admin's user_id must only see own records
	childUsageResp := doReq(http.MethodGet, "/api/v1/usage?user_id="+admUID, childAuth.AccessToken, "")
	var childUsage struct {
		CanViewAll bool                 `json:"can_view_all"`
		Totals     db.UsageTotals       `json:"totals"`
		Items      []db.UsageLogEntry   `json:"items"`
	}
	_ = json.NewDecoder(childUsageResp.Body).Decode(&childUsage)
	_ = childUsageResp.Body.Close()
	if childUsageResp.StatusCode != http.StatusOK || childUsage.CanViewAll || childUsage.Totals.Requests != 1 || childUsage.Items[0].Model != "gemini-2.5-flash" {
		t.Fatalf("expected non-admin member to see only own 1 usage record, got status=%d body=%+v", childUsageResp.StatusCode, childUsage)
	}

	// Admin can see whole family + filter by model
	admUsageResp := doReq(http.MethodGet, "/api/v1/usage?model=gemini-2.5-pro", admTok, "")
	var admUsage struct {
		CanViewAll bool               `json:"can_view_all"`
		Totals     db.UsageTotals     `json:"totals"`
		Items      []db.UsageLogEntry `json:"items"`
	}
	_ = json.NewDecoder(admUsageResp.Body).Decode(&admUsage)
	_ = admUsageResp.Body.Close()
	if admUsageResp.StatusCode != http.StatusOK || !admUsage.CanViewAll || admUsage.Totals.Requests != 1 || admUsage.Items[0].UserID != admUID {
		t.Fatalf("expected admin model-filtered usage to return 1 pro record, got status=%d body=%+v", admUsageResp.StatusCode, admUsage)
	}
}
