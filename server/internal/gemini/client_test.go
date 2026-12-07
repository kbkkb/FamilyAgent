package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kbkkb/FamilyAgent/server/internal/tools"
)

func TestGemini3BuiltInAndFunctionToolsToolConfig(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		tc, _ := payload["toolConfig"].(map[string]any)
		inc, _ := tc["includeServerSideToolInvocations"].(bool)
		if !inc {
			http.Error(w, `{"error":{"code":400,"message":"Please enable tool_config.include_server_side_tool_invocations to use Built-in tools with Function calling.","status":"INVALID_ARGUMENT"}}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := `{"candidates":[{"content":{"role":"model","parts":[{"toolCall":{"id":"srv_1","name":"google_search"}},{"text":"已通过 Gemini 3 联合工具回复"}]},"finishReason":"STOP"}]}`
		_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk)
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "AIza-test")
	req := GenerateRequest{
		Contents: []Content{{Role: "user", Parts: []Part{{Text: "查天气"}}}},
		Tools: BuildToolsPayload([]tools.Declaration{
			{Name: "get_weather", Description: "Get weather"},
		}, true, false),
	}
	res, err := cli.StreamGenerate(context.Background(), "gemini-3.0-flash", req, nil)
	if err != nil {
		t.Fatalf("StreamGenerate failed: %v", err)
	}
	if res.Text != "已通过 Gemini 3 联合工具回复" {
		t.Fatalf("unexpected reply: %q", res.Text)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected success on 1st attempt with toolConfig set, got %d hits", hits.Load())
	}
	if len(res.ModelParts) != 2 || res.ModelParts[0].ToolCall == nil {
		t.Fatalf("expected server-side toolCall part preserved in ModelParts, got %+v", res.ModelParts)
	}
}

func TestLegacyGeminiEndpointFallbackWhenToolConfigRejected(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if n == 1 {
			http.Error(w, `{"error":{"code":400,"message":"Invalid JSON payload received. Unknown name \"includeServerSideToolInvocations\" at 'tool_config'"}}`, http.StatusBadRequest)
			return
		}
		if _, hasTC := payload["toolConfig"]; hasTC {
			http.Error(w, "toolConfig should have been stripped on retry", http.StatusBadRequest)
			return
		}
		toolsList, _ := payload["tools"].([]any)
		if len(toolsList) != 1 {
			http.Error(w, "googleSearch should have been stripped on retry", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: %s\n\n", `{"candidates":[{"content":{"role":"model","parts":[{"text":"兼容兜底成功"}]},"finishReason":"STOP"}]}`)
	}))
	defer srv.Close()

	cli := NewClient(srv.URL, "AIza-test")
	req := GenerateRequest{
		Contents: []Content{{Role: "user", Parts: []Part{{Text: "hello"}}}},
		Tools: BuildToolsPayload([]tools.Declaration{
			{Name: "get_weather", Description: "Get weather"},
		}, true, false),
	}
	res, err := cli.StreamGenerate(context.Background(), "gemini-2.5-flash", req, nil)
	if err != nil {
		t.Fatalf("expected graceful fallback to succeed, got: %v", err)
	}
	if res.Text != "兼容兜底成功" || hits.Load() != 2 {
		t.Fatalf("unexpected fallback result: text=%q hits=%d", res.Text, hits.Load())
	}
}
