package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
		if n == 2 {
			lastPromptForA = bodyStr
		} else if n == 3 {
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
