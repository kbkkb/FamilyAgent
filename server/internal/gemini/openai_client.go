package gemini

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/tools"
)

// OpenAIClient supports any OpenAI Chat Completions compatible provider:
// OpenAI (GPT-4o/4.1/5), DeepSeek, OpenRouter, Qwen/DashScope, Volcengine Ark, GLM, SiliconFlow, Ollama, vLLM, etc.
type OpenAIClient struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

func NewOpenAIClient(baseURL, apiKey string, proxyURL ...string) *OpenAIClient {
	p := ""
	if len(proxyURL) > 0 {
		p = proxyURL[0]
	}
	return &OpenAIClient{
		BaseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:     strings.TrimSpace(apiKey),
		HTTPClient: NewHTTPClient(p, 120*time.Second),
	}
}

func (c *OpenAIClient) normalizedRoot() string {
	b := strings.TrimRight(c.BaseURL, "/")
	b = strings.TrimSuffix(b, "/chat/completions")
	b = strings.TrimSuffix(b, "/models")
	lower := strings.ToLower(b)
	// Respect endpoints that already carry an API version/compat path (e.g. /v1, /v1beta/openai, /compatible-mode/v1, /api/v3)
	if strings.HasSuffix(lower, "/v1") ||
		strings.HasSuffix(lower, "/openai") ||
		strings.Contains(lower, "/v1/") ||
		strings.Contains(lower, "/v1beta/") ||
		strings.HasSuffix(lower, "/v3") ||
		strings.HasSuffix(lower, "/v4") {
		return b
	}
	return b + "/v1"
}

func (c *OpenAIClient) endpoint() string {
	return c.normalizedRoot() + "/chat/completions"
}

func (c *OpenAIClient) modelsEndpoint() string {
	return c.normalizedRoot() + "/models"
}

// StreamGenerate converts our unified Content / FunctionDeclarations into OpenAI Chat Completions SSE format.
func (c *OpenAIClient) StreamGenerate(
	ctx context.Context,
	model string,
	systemPrompt string,
	contents []Content,
	decls []tools.Declaration,
	onTextDelta func(delta string) error,
) (*StreamResult, error) {
	msgs := convertContentsToOpenAI(systemPrompt, contents)
	payload := map[string]any{
		"model":          model,
		"messages":       msgs,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if len(decls) > 0 {
		oaiTools := make([]map[string]any, 0, len(decls))
		for _, d := range decls {
			oaiTools = append(oaiTools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        d.Name,
					"description": d.Description,
					"parameters":  normalizeOpenAISchema(d.Parameters),
				},
			})
		}
		payload["tools"] = oaiTools
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openai-compatible request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("provider API error %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	type accCall struct {
		id   string
		name string
		args strings.Builder
	}
	callMap := make(map[int]*accCall)
	var textBuf strings.Builder
	result := &StreamResult{}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if dataStr == "" || dataStr == "[DONE]" {
			continue
		}

		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
			continue
		}
		if chunk.Usage != nil {
			result.Usage.PromptTokenCount = chunk.Usage.PromptTokens
			result.Usage.CandidatesTokenCount = chunk.Usage.CompletionTokens
			result.Usage.TotalTokenCount = chunk.Usage.TotalTokens
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		ch := chunk.Choices[0]
		if ch.FinishReason != "" {
			result.FinishReason = ch.FinishReason
		}
		if ch.Delta.Content != "" {
			textBuf.WriteString(ch.Delta.Content)
			result.ModelParts = append(result.ModelParts, Part{Text: ch.Delta.Content})
			if onTextDelta != nil {
				if err := onTextDelta(ch.Delta.Content); err != nil {
					return nil, err
				}
			}
		}
		for _, tc := range ch.Delta.ToolCalls {
			acc, ok := callMap[tc.Index]
			if !ok {
				acc = &accCall{}
				callMap[tc.Index] = acc
			}
			if tc.ID != "" {
				acc.id = tc.ID
			}
			if tc.Function.Name != "" {
				acc.name += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				acc.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read openai sse stream: %w", err)
	}

	// Finalize accumulated tool calls in index order
	indices := make([]int, 0, len(callMap))
	for idx := range callMap {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for _, idx := range indices {
		acc := callMap[idx]
		args := map[string]any{}
		if rawArgs := strings.TrimSpace(acc.args.String()); rawArgs != "" {
			_ = json.Unmarshal([]byte(rawArgs), &args)
		}
		cid := acc.id
		if cid == "" {
			cid = fmt.Sprintf("call_%d", idx)
		}
		fc := FunctionCall{ID: cid, Name: acc.name, Args: args}
		result.FunctionCalls = append(result.FunctionCalls, fc)
		result.ModelParts = append(result.ModelParts, Part{FunctionCall: &fc})
	}
	result.Text = textBuf.String()
	return result, nil
}

// TestProviderConnection tests connectivity with a tiny call (supports optional HTTP proxy).
func TestProviderConnection(ctx context.Context, protocol, baseURL, apiKey, model, proxyURL string) (string, int64, error) {
	t0 := time.Now()
	if protocol == "openai" {
		cli := NewOpenAIClient(baseURL, apiKey, proxyURL)
		res, err := cli.StreamGenerate(ctx, model, "Reply with OK.", []Content{{Role: "user", Parts: []Part{{Text: "Say OK"}}}}, nil, nil)
		return strings.TrimSpace(resText(res)), time.Since(t0).Milliseconds(), err
	}
	cli := NewClient(baseURL, apiKey, proxyURL)
	res, err := cli.StreamGenerate(ctx, model, GenerateRequest{
		Contents:         []Content{{Role: "user", Parts: []Part{{Text: "Reply with OK"}}}},
		GenerationConfig: map[string]any{"maxOutputTokens": 16},
	}, nil)
	return strings.TrimSpace(resText(res)), time.Since(t0).Milliseconds(), err
}

// FetchProviderModels queries the provider's /models endpoint (Gemini or OpenAI-compatible) to populate UI model dropdowns.
func FetchProviderModels(ctx context.Context, protocol, baseURL, apiKey, proxyURL string) ([]string, error) {
	httpCli := NewHTTPClient(proxyURL, 20*time.Second)

	if protocol == "gemini" {
		root := NormalizeGeminiBaseURL(baseURL)
		u := fmt.Sprintf("%s/v1beta/models?key=%s&pageSize=100", root, strings.TrimSpace(apiKey))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := httpCli.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		var parsed struct {
			Models []struct {
				Name                       string   `json:"name"`
				SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		var out []string
		for _, m := range parsed.Models {
			supportsGen := len(m.SupportedGenerationMethods) == 0
			for _, meth := range m.SupportedGenerationMethods {
				if meth == "generateContent" {
					supportsGen = true
					break
				}
			}
			if !supportsGen {
				continue
			}
			id := strings.TrimPrefix(m.Name, "models/")
			if id != "" {
				out = append(out, id)
			}
		}
		sort.Strings(out)
		return out, nil
	}

	// OpenAI-compatible /models
	oai := NewOpenAIClient(baseURL, apiKey, proxyURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, oai.modelsEndpoint(), nil)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	resp, err := httpCli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	var out []string
	for _, m := range parsed.Data {
		if strings.TrimSpace(m.ID) != "" {
			out = append(out, strings.TrimSpace(m.ID))
		}
	}
	sort.Strings(out)
	return out, nil
}

func resText(r *StreamResult) string {
	if r == nil {
		return ""
	}
	return r.Text
}

func convertContentsToOpenAI(systemPrompt string, contents []Content) []map[string]any {
	var out []map[string]any
	if strings.TrimSpace(systemPrompt) != "" {
		out = append(out, map[string]any{"role": "system", "content": systemPrompt})
	}
	for _, c := range contents {
		// Check if this turn contains function responses (maps to role="tool" messages in OpenAI)
		hasToolResp := false
		for _, p := range c.Parts {
			if p.FunctionResponse != nil {
				hasToolResp = true
				respJSON, _ := json.Marshal(p.FunctionResponse.Response)
				out = append(out, map[string]any{
					"role":         "tool",
					"tool_call_id": p.FunctionResponse.ID,
					"content":      string(respJSON),
				})
			}
		}
		if hasToolResp {
			continue
		}

		role := "user"
		if c.Role == "model" || c.Role == "assistant" {
			role = "assistant"
		}

		if role == "assistant" {
			var textSb strings.Builder
			var toolCalls []map[string]any
			for i, p := range c.Parts {
				if p.Text != "" {
					textSb.WriteString(p.Text)
				}
				if p.FunctionCall != nil {
					argsJSON, _ := json.Marshal(p.FunctionCall.Args)
					cid := p.FunctionCall.ID
					if cid == "" {
						cid = fmt.Sprintf("call_%d", i)
					}
					toolCalls = append(toolCalls, map[string]any{
						"id":   cid,
						"type": "function",
						"function": map[string]any{
							"name":      p.FunctionCall.Name,
							"arguments": string(argsJSON),
						},
					})
				}
			}
			msg := map[string]any{"role": "assistant"}
			if textSb.Len() > 0 {
				msg["content"] = textSb.String()
			} else if len(toolCalls) > 0 {
				msg["content"] = nil
			}
			if len(toolCalls) > 0 {
				msg["tool_calls"] = toolCalls
			}
			out = append(out, msg)
			continue
		}

		// User message (supports text + inline image/audio)
		var contentParts []map[string]any
		textOnly := true
		var plainText strings.Builder
		for _, p := range c.Parts {
			if p.Text != "" {
				plainText.WriteString(p.Text)
				contentParts = append(contentParts, map[string]any{"type": "text", "text": p.Text})
			}
			if p.InlineData != nil {
				textOnly = false
				mime := strings.ToLower(p.InlineData.MIMEType)
				if strings.HasPrefix(mime, "image/") {
					contentParts = append(contentParts, map[string]any{
						"type": "image_url",
						"image_url": map[string]any{
							"url": fmt.Sprintf("data:%s;base64,%s", p.InlineData.MIMEType, p.InlineData.Data),
						},
					})
				} else if strings.HasPrefix(mime, "audio/") {
					fmtName := "wav"
					if strings.Contains(mime, "mp4") || strings.Contains(mime, "m4a") || strings.Contains(mime, "aac") {
						fmtName = "mp3"
					}
					contentParts = append(contentParts, map[string]any{
						"type": "input_audio",
						"input_audio": map[string]any{
							"data":   p.InlineData.Data,
							"format": fmtName,
						},
					})
				} else if mime == "application/pdf" {
					contentParts = append(contentParts, map[string]any{
						"type": "file",
						"file": map[string]any{
							"filename":  "document.pdf",
							"file_data": fmt.Sprintf("data:application/pdf;base64,%s", p.InlineData.Data),
						},
					})
				}
			}
		}
		if textOnly {
			out = append(out, map[string]any{"role": "user", "content": plainText.String()})
		} else {
			out = append(out, map[string]any{"role": "user", "content": contentParts})
		}
	}
	return out
}

// normalizeOpenAISchema lowercases JSON Schema types ("OBJECT" -> "object", "STRING" -> "string") for OpenAI compatibility.
func normalizeOpenAISchema(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if k == "type" {
			if s, ok := v.(string); ok {
				out[k] = strings.ToLower(s)
				continue
			}
		}
		switch val := v.(type) {
		case map[string]any:
			out[k] = normalizeOpenAISchema(val)
		default:
			out[k] = val
		}
	}
	return out
}
