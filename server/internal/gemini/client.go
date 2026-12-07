package gemini

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/tools"
)

type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

func NewHTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if p := strings.TrimSpace(proxyURL); p != "" {
		if u, err := url.Parse(p); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}
}

// NormalizeGeminiBaseURL strips accidental trailing /v1beta/openai, /v1beta, /v1, or /models suffixes.
func NormalizeGeminiBaseURL(raw string) string {
	b := strings.TrimRight(strings.TrimSpace(raw), "/")
	if b == "" {
		return "https://generativelanguage.googleapis.com"
	}
	for _, suffix := range []string{"/v1beta/openai", "/v1beta/models", "/v1beta", "/v1/models", "/v1"} {
		if strings.HasSuffix(strings.ToLower(b), suffix) {
			b = b[:len(b)-len(suffix)]
			break
		}
	}
	return strings.TrimRight(b, "/")
}

func NewClient(baseURL, apiKey string, proxyURL ...string) *Client {
	p := ""
	if len(proxyURL) > 0 {
		p = proxyURL[0]
	}
	return &Client{
		BaseURL:    NormalizeGeminiBaseURL(baseURL),
		APIKey:     strings.TrimSpace(apiKey),
		HTTPClient: NewHTTPClient(p, 120*time.Second),
	}
}

type InlineData struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

type FileData struct {
	MIMEType string `json:"mimeType,omitempty"`
	FileURI  string `json:"fileUri"`
}

type FunctionCall struct {
	ID   string         `json:"id,omitempty"`
	Name string         `json:"name"`
	Args map[string]any `json:"args,omitempty"`
}

type FunctionResponse struct {
	ID       string         `json:"id,omitempty"`
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type Part struct {
	Text             string            `json:"text,omitempty"`
	InlineData       *InlineData       `json:"inlineData,omitempty"`
	FileData         *FileData         `json:"fileData,omitempty"`
	FunctionCall     *FunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *FunctionResponse `json:"functionResponse,omitempty"`
	ToolCall         map[string]any    `json:"toolCall,omitempty"`
	ToolResponse     map[string]any    `json:"toolResponse,omitempty"`
	Thought          bool              `json:"thought,omitempty"`
	ThoughtSignature string            `json:"thoughtSignature,omitempty"`
}

type Content struct {
	Role  string `json:"role,omitempty"`
	Parts []Part `json:"parts"`
}

type GenerateRequest struct {
	SystemInstruction *Content         `json:"systemInstruction,omitempty"`
	Contents          []Content        `json:"contents"`
	Tools             []map[string]any `json:"tools,omitempty"`
	ToolConfig        map[string]any   `json:"toolConfig,omitempty"`
	GenerationConfig  map[string]any   `json:"generationConfig,omitempty"`
}

type UsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

type StreamResult struct {
	Text          string
	ModelParts    []Part
	FunctionCalls []FunctionCall
	Usage         UsageMetadata
	FinishReason  string
}

type UploadedFile struct {
	Name     string `json:"name"`
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType"`
	State    string `json:"state"`
}

// UploadFileStream streams a media reader (e.g., short video) to Gemini Files API without buffering full file into RAM.
func (c *Client) UploadFileStream(ctx context.Context, mimeType, displayName string, r io.Reader, size int64) (*UploadedFile, error) {
	if c.APIKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is not configured")
	}

	// Step 1: Initiate resumable upload
	initURL := fmt.Sprintf("%s/upload/v1beta/files?key=%s", c.BaseURL, url.QueryEscape(c.APIKey))
	metaBytes, _ := json.Marshal(map[string]any{
		"file": map[string]any{"display_name": displayName},
	})
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, initURL, bytes.NewReader(metaBytes))
	if err != nil {
		return nil, err
	}
	initReq.Header.Set("X-Goog-Upload-Protocol", "resumable")
	initReq.Header.Set("X-Goog-Upload-Command", "start")
	initReq.Header.Set("X-Goog-Upload-Header-Content-Length", fmt.Sprintf("%d", size))
	initReq.Header.Set("X-Goog-Upload-Header-Content-Type", mimeType)
	initReq.Header.Set("Content-Type", "application/json")

	initResp, err := c.HTTPClient.Do(initReq)
	if err != nil {
		return nil, fmt.Errorf("gemini upload start: %w", err)
	}
	defer initResp.Body.Close()
	if initResp.StatusCode < 200 || initResp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(initResp.Body, 2048))
		return nil, fmt.Errorf("gemini upload start status %d: %s", initResp.StatusCode, string(body))
	}
	uploadURL := initResp.Header.Get("X-Goog-Upload-URL")
	if uploadURL == "" {
		return nil, fmt.Errorf("gemini upload missing X-Goog-Upload-URL")
	}

	// Step 2: Stream upload bytes
	upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, r)
	if err != nil {
		return nil, err
	}
	upReq.ContentLength = size
	upReq.Header.Set("X-Goog-Upload-Offset", "0")
	upReq.Header.Set("X-Goog-Upload-Command", "upload, finalize")
	upReq.Header.Set("Content-Type", mimeType)

	upResp, err := c.HTTPClient.Do(upReq)
	if err != nil {
		return nil, fmt.Errorf("gemini upload transfer: %w", err)
	}
	defer upResp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(upResp.Body, 8192))
	if upResp.StatusCode < 200 || upResp.StatusCode >= 300 {
		return nil, fmt.Errorf("gemini upload finalize status %d: %s", upResp.StatusCode, string(raw))
	}

	var parsed struct {
		File UploadedFile `json:"file"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse uploaded file response: %w", err)
	}

	// Step 3: Poll briefly until ACTIVE (required for videos before generation)
	file := parsed.File
	deadline := time.Now().Add(45 * time.Second)
	for file.State == "PROCESSING" && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
		st, err := c.GetFile(ctx, file.Name)
		if err != nil {
			break
		}
		file = *st
		if file.State == "FAILED" {
			return nil, fmt.Errorf("gemini video processing failed")
		}
	}
	return &file, nil
}

func (c *Client) GetFile(ctx context.Context, name string) (*UploadedFile, error) {
	u := fmt.Sprintf("%s/v1beta/%s?key=%s", c.BaseURL, strings.TrimPrefix(name, "/"), url.QueryEscape(c.APIKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var f UploadedFile
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		return nil, err
	}
	return &f, nil
}

// DeleteFile deletes an uploaded media file immediately after inference for privacy ("read once and burn").
func (c *Client) DeleteFile(ctx context.Context, name string) error {
	if name == "" || c.APIKey == "" {
		return nil
	}
	u := fmt.Sprintf("%s/v1beta/%s?key=%s", c.BaseURL, strings.TrimPrefix(name, "/"), url.QueryEscape(c.APIKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

// StreamGenerate invokes Gemini's SSE streaming endpoint and reports text deltas in real time.
func (c *Client) StreamGenerate(
	ctx context.Context,
	model string,
	reqPayload GenerateRequest,
	onTextDelta func(delta string) error,
) (*StreamResult, error) {
	return c.StreamGenerateWithStatus(ctx, model, reqPayload, onTextDelta, nil)
}

// StreamGenerateWithStatus invokes Gemini's SSE streaming endpoint and also emits
// live phase status callbacks (e.g. thinking / built-in Google Search) before text arrives.
func (c *Client) StreamGenerateWithStatus(
	ctx context.Context,
	model string,
	reqPayload GenerateRequest,
	onTextDelta func(delta string) error,
	onStatus func(msg string),
) (*StreamResult, error) {
	if c.APIKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is not configured; please set it in .env or Admin Web")
	}

	// Gemini 3+ requires toolConfig.includeServerSideToolInvocations=true when mixing
	// built-in server-side tools (e.g. googleSearch) with custom functionDeclarations.
	if hasBuiltInAndFunctionTools(reqPayload.Tools) {
		tc := make(map[string]any, len(reqPayload.ToolConfig)+1)
		for k, v := range reqPayload.ToolConfig {
			tc[k] = v
		}
		tc["includeServerSideToolInvocations"] = true
		reqPayload.ToolConfig = tc
	}

	res, err := c.doStreamGenerate(ctx, model, reqPayload, onTextDelta, onStatus)
	if err != nil && isSearchToolConflictErr(err) && len(reqPayload.Tools) > 1 {
		// Graceful fallback: some older Gemini endpoints or third-party relays reject
		// includeServerSideToolInvocations or disallow combining googleSearch with functionDeclarations.
		var funcsOnly []map[string]any
		for _, t := range reqPayload.Tools {
			if _, hasSearch := t["googleSearch"]; !hasSearch {
				funcsOnly = append(funcsOnly, t)
			}
		}
		reqPayload.Tools = funcsOnly
		if reqPayload.ToolConfig != nil {
			delete(reqPayload.ToolConfig, "includeServerSideToolInvocations")
			if len(reqPayload.ToolConfig) == 0 {
				reqPayload.ToolConfig = nil
			}
		}
		return c.doStreamGenerate(ctx, model, reqPayload, onTextDelta, onStatus)
	}
	return res, err
}

func hasBuiltInAndFunctionTools(toolsPayload []map[string]any) bool {
	hasSearch := false
	hasFuncs := false
	for _, t := range toolsPayload {
		if _, ok := t["googleSearch"]; ok {
			hasSearch = true
		}
		if _, ok := t["functionDeclarations"]; ok {
			hasFuncs = true
		}
	}
	return hasSearch && hasFuncs
}

func isSearchToolConflictErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "google_search") ||
		strings.Contains(msg, "googlesearch") ||
		strings.Contains(msg, "tool use with function calling") ||
		strings.Contains(msg, "include_server_side_tool_invocations") ||
		strings.Contains(msg, "includeserversidetoolinvocations") ||
		strings.Contains(msg, "built-in tools")
}

func (c *Client) doStreamGenerate(
	ctx context.Context,
	model string,
	reqPayload GenerateRequest,
	onTextDelta func(delta string) error,
	onStatus func(msg string),
) (*StreamResult, error) {
	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, err
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:streamGenerateContent?alt=sse&key=%s",
		c.BaseURL, url.PathEscape(model), url.QueryEscape(c.APIKey))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gemini stream request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("gemini API error %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	result := &StreamResult{}
	var textBuf strings.Builder
	sentThinking := false
	sentServerTool := false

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
			Candidates []struct {
				Content struct {
					Role  string `json:"role"`
					Parts []Part `json:"parts"`
				} `json:"content"`
				FinishReason string `json:"finishReason"`
			} `json:"candidates"`
			UsageMetadata *UsageMetadata `json:"usageMetadata"`
		}
		if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
			continue
		}
		if chunk.UsageMetadata != nil {
			result.Usage = *chunk.UsageMetadata
		}
		if len(chunk.Candidates) == 0 {
			continue
		}
		cand := chunk.Candidates[0]
		if cand.FinishReason != "" {
			result.FinishReason = cand.FinishReason
		}
		for _, p := range cand.Content.Parts {
			if p.FunctionCall != nil {
				result.FunctionCalls = append(result.FunctionCalls, *p.FunctionCall)
				result.ModelParts = append(result.ModelParts, p)
				continue
			}
			if p.ToolCall != nil || p.ToolResponse != nil {
				// Preserve Gemini 3 server-side tool invocation parts for multi-turn echo without streaming raw JSON to user
				result.ModelParts = append(result.ModelParts, p)
				if p.ToolCall != nil && !sentServerTool && onStatus != nil {
					sentServerTool = true
					onStatus("正在联网检索最新信息…")
				}
				continue
			}
			if p.Thought {
				if !sentThinking && onStatus != nil {
					sentThinking = true
					onStatus("AI 正在思考…")
				}
				// Preserve thought signature if present without streaming internal thinking text to user
				if p.ThoughtSignature != "" {
					result.ModelParts = append(result.ModelParts, p)
				}
				continue
			}
			if p.Text != "" {
				textBuf.WriteString(p.Text)
				result.ModelParts = append(result.ModelParts, p)
				if onTextDelta != nil {
					if err := onTextDelta(p.Text); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read gemini sse stream: %w", err)
	}
	result.Text = textBuf.String()
	return result, nil
}

func BuildToolsPayload(decls []tools.Declaration, enableWebSearch bool, forceWebSearchOnly bool) []map[string]any {
	var out []map[string]any
	if forceWebSearchOnly && enableWebSearch {
		return []map[string]any{{"googleSearch": map[string]any{}}}
	}
	if len(decls) > 0 {
		out = append(out, map[string]any{"functionDeclarations": decls})
	}
	if enableWebSearch {
		out = append(out, map[string]any{"googleSearch": map[string]any{}})
	}
	return out
}

func InlineMediaPart(mimeType string, raw []byte) Part {
	return Part{
		InlineData: &InlineData{
			MIMEType: mimeType,
			Data:     base64.StdEncoding.EncodeToString(raw),
		},
	}
}
