package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
	"github.com/kbkkb/FamilyAgent/server/internal/tools"
)

const DefaultSystemPrompt = `你是 FamilyAgent，一个贴心、靠谱、回答简洁清晰的家庭私人 AI 助手。
核心原则：
1. 回答自然亲切、重点突出、适合手机屏幕快速阅读；涉及天气、汇率、交通班次或路线时，先用 1~2 句话给出直接结论和建议，再用简洁条目列出关键数据，避免堆砌多层冗长标题。
2. 优先结合提供的【家庭共享记忆】理解简称（如常用住处、偏好、常去地点等）。
3. 当用户询问全球任意城市的天气、货币汇率、实时公共交通/路线/新闻动态、全国火车余票、设闹钟或地图导航时，主动调用对应工具或联网搜索获取真实最新信息，禁止编造实时数据。
4. 遇到购票需求仅负责查询车次与整理清晰摘要，不要求用户输入银行卡密码或身份证号。`

const DefaultVoiceCallPrompt = `当前处于【免提电话语音对话模式】。请务必用极简、自然、适合直接朗读的口语回答（一般控制在 1~3 句、30~80 字内），禁止使用 Markdown 符号、表格、项目符号或网址链接。`

type MediaUpload struct {
	Filename string
	MIMEType string
	Size     int64
	Bytes    []byte
	Reader   io.Reader
}

type ChatInput struct {
	UserID         string
	FamilyID       string
	ConversationID string
	Text           string
	Region         string
	VoiceCallMode  bool
	WebSearchOnly  bool
	Media          []MediaUpload
}

type EventSink interface {
	SendEvent(event string, data any) error
}

type ToolLogEntry struct {
	Name   string         `json:"name"`
	Kind   string         `json:"kind"`
	Args   map[string]any `json:"args,omitempty"`
	Result any            `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
}

type ClientToolCallPayload struct {
	CallID string         `json:"call_id"`
	Name   string         `json:"name"`
	Args   map[string]any `json:"args"`
}

type ClientToolResultInput struct {
	CallID string         `json:"call_id"`
	Name   string         `json:"name"`
	Result map[string]any `json:"result"`
	Error  string         `json:"error,omitempty"`
}

type pendingTurn struct {
	Token          string
	UserID         string
	FamilyID       string
	ConversationID string
	IsNewConv      bool
	FirstUserText  string
	Providers      []db.Provider // Ordered failover chain
	ChosenProvider db.Provider   // Winner that succeeded
	ChosenModel    string
	ChosenKey      string
	HasVideo       bool
	SystemPrompt   string
	Location       string
	WebSearchOnly  bool
	Contents       []Content
	ExpectedCalls  []FunctionCall
	ToolLogs        []ToolLogEntry
	mediaMu         sync.Mutex
	GeneratedImages []GeneratedImageMeta
	PromptTokens    int
	OutputTokens    int
	ExpiresAt       time.Time
}

type Orchestrator struct {
	store    *db.Store
	cfg      *config.Config
	quota    *quota.Guard
	registry *tools.Registry
	Cooldown *CooldownTracker

	mu       sync.Mutex
	pending  map[string]*pendingTurn
	profMu   sync.Mutex
	profBusy map[string]bool
}

func NewOrchestrator(store *db.Store, cfg *config.Config, q *quota.Guard, reg *tools.Registry) *Orchestrator {
	return &Orchestrator{
		store:    store,
		cfg:      cfg,
		quota:    q,
		registry: reg,
		Cooldown: NewCooldownTracker(),
		pending:  make(map[string]*pendingTurn),
		profBusy: make(map[string]bool),
	}
}

func (o *Orchestrator) ResolveProviderChain(ctx context.Context) ([]db.Provider, error) {
	list, err := o.store.ListEnabledProvidersByPriority(ctx)
	if err == nil && len(list) > 0 {
		return list, nil
	}
	if k := o.store.GetSettingString(ctx, "gemini_api_key", o.cfg.GeminiAPIKey); k != "" {
		m := o.store.GetSettingString(ctx, "default_model", o.cfg.DefaultModel)
		return []db.Provider{{
			ID:                "env_default",
			Name:              "Google Gemini (Env)",
			Protocol:          "gemini",
			BaseURL:           o.store.GetSettingString(ctx, "gemini_base_url", o.cfg.GeminiBaseURL),
			APIKey:            k,
			APIKeys:           []string{k},
			DefaultModel:      m,
			Models:            []string{m},
			Priority:          1,
			InputPricePerM:    0.30,
			OutputPricePerM:   2.50,
			SupportsAudio:     true,
			SupportsVideo:     true,
			SupportsWebSearch: true,
			IsActive:          true,
			Enabled:           true,
		}}, nil
	}
	return nil, errors.New("尚未配置任何启用的 AI 供应商，请打开 Web 管理后台 →【供应商切换】添加一个供应商")
}

func (o *Orchestrator) ActiveModel(ctx context.Context) string {
	if list, err := o.ResolveProviderChain(ctx); err == nil && len(list) > 0 {
		p := list[0]
		if len(p.Models) > 1 {
			return fmt.Sprintf("%s (+%d备用)", p.DefaultModel, len(p.Models)-1)
		}
		return p.DefaultModel
	}
	return "未配置"
}

func (o *Orchestrator) ActiveProviderName(ctx context.Context) string {
	if list, err := o.ResolveProviderChain(ctx); err == nil && len(list) > 0 {
		if len(list) > 1 {
			return fmt.Sprintf("%s (+%d个备用供应商)", list[0].Name, len(list)-1)
		}
		return list[0].Name
	}
	return "未配置供应商"
}

func (o *Orchestrator) RunTurn(ctx context.Context, in ChatInput, sink EventSink) error {
	// 1. Resolve ordered priority chain of enabled providers
	chain, err := o.ResolveProviderChain(ctx)
	if err != nil {
		return err
	}

	// 2. Check daily/monthly budget guardrail
	bst, err := o.quota.CheckBudget(ctx, in.FamilyID)
	if err != nil {
		return err
	}
	if !bst.Allowed {
		return errors.New(bst.BlockReason)
	}
	if bst.SoftWarning {
		_ = sink.SendEvent("budget_warning", map[string]any{"message": bst.WarningMessage})
	}

	// 3. Ensure conversation belongs to user or auto-create
	convID := strings.TrimSpace(in.ConversationID)
	isNewConv := false
	if convID == "" {
		isNewConv = true
		title := deriveTitle(in.Text, len(in.Media))
		conv, err := o.store.CreateConversation(ctx, in.UserID, in.FamilyID, title)
		if err != nil {
			return err
		}
		convID = conv.ID
		_ = sink.SendEvent("conversation", map[string]any{"id": conv.ID, "title": conv.Title})
	} else {
		if _, err := o.store.GetConversationForUser(ctx, convID, in.UserID); err != nil {
			return fmt.Errorf("conversation not found")
		}
	}

	// 4. Sliding window history
	windowSize := o.store.GetSettingInt(ctx, "history_window", 12)
	if windowSize < 2 || windowSize > 40 {
		windowSize = 12
	}
	histMsgs, err := o.store.ListMessages(ctx, convID, windowSize)
	if err != nil {
		return err
	}
	var contents []Content
	for _, m := range histMsgs {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		contents = append(contents, Content{
			Role:  role,
			Parts: []Part{{Text: m.Content}},
		})
	}

	// 5. Prepare multimodal parts
	proxyURL := o.store.GetSettingString(ctx, "http_proxy_url", "")
	hasVideo := false
	for _, med := range in.Media {
		if strings.HasPrefix(strings.ToLower(med.MIMEType), "video/") {
			hasVideo = true
			break
		}
	}

	var videoProvider *db.Provider
	var videoKey string
	var videoCli *Client
	var uploadedFileNames []string
	defer func() {
		if videoCli != nil && len(uploadedFileNames) > 0 {
			bg, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			for _, fn := range uploadedFileNames {
				_ = videoCli.DeleteFile(bg, fn)
			}
		}
	}()

	if hasVideo {
		// Find highest-priority Gemini provider for native video Files API upload
		for i := range chain {
			if chain[i].Protocol == "gemini" {
				videoProvider = &chain[i]
				break
			}
		}
		if videoProvider == nil {
			return errors.New("当前启用的供应商均非 Gemini 原生协议，无法直传解析短视频；请在管理后台启用一个 Gemini 供应商")
		}
		keys := o.Cooldown.OrderedKeys(videoProvider.ID, videoProvider.APIKeys)
		videoKey = keys[0]
		videoCli = NewClient(videoProvider.BaseURL, videoKey, proxyURL)
	}

	var userParts []Part
	mediaMeta := make([]map[string]any, 0, len(in.Media))
	for _, med := range in.Media {
		mediaMeta = append(mediaMeta, map[string]any{
			"filename":  med.Filename,
			"mime_type": med.MIMEType,
			"size":      med.Size,
		})
		if strings.HasPrefix(strings.ToLower(med.MIMEType), "video/") {
			_ = sink.SendEvent("status", map[string]any{"message": "正在上传并解析短视频，请稍候..."})
			up, err := videoCli.UploadFileStream(ctx, med.MIMEType, med.Filename, med.Reader, med.Size)
			if err != nil {
				o.Cooldown.MarkFailed(videoProvider.ID, videoKey, err)
				return fmt.Errorf("upload video failed: %w", err)
			}
			uploadedFileNames = append(uploadedFileNames, up.Name)
			userParts = append(userParts, Part{
				FileData: &FileData{MIMEType: up.MIMEType, FileURI: up.URI},
			})
		} else if strings.HasPrefix(strings.ToLower(med.MIMEType), "text/") || strings.EqualFold(med.MIMEType, "application/json") {
			docText := truncateRunes(string(med.Bytes), 18000)
			userParts = append(userParts, Part{
				Text: fmt.Sprintf("【附件文档：%s】\n%s", med.Filename, docText),
			})
		} else {
			userParts = append(userParts, InlineMediaPart(med.MIMEType, med.Bytes))
		}
	}

	text := strings.TrimSpace(in.Text)
	if text == "" && len(userParts) > 0 {
		text = "请听/看我发送的内容并直接帮我解答。"
	}
	if text != "" {
		userParts = append(userParts, Part{Text: text})
	}
	if len(userParts) == 0 {
		return errors.New("empty message")
	}

	metaJSON, _ := json.Marshal(mediaMeta)
	userMsg := &db.Message{
		ConversationID: convID,
		UserID:         in.UserID,
		FamilyID:       in.FamilyID,
		Role:           "user",
		Content:        in.Text,
		MediaMetaJSON:  string(metaJSON),
	}
	if err := o.store.AddMessage(ctx, userMsg); err != nil {
		return err
	}

	contents = append(contents, Content{Role: "user", Parts: userParts})
	sysPrompt := o.buildSystemPrompt(ctx, in.FamilyID, in.UserID, in.Region, in.VoiceCallMode)

	pt := &pendingTurn{
		UserID:         in.UserID,
		FamilyID:       in.FamilyID,
		ConversationID: convID,
		IsNewConv:      isNewConv,
		FirstUserText:  text,
		Providers:      chain,
		HasVideo:       hasVideo,
		SystemPrompt:   sysPrompt,
		Location:       in.Region,
		WebSearchOnly:  in.WebSearchOnly,
		Contents:       contents,
	}
	if videoProvider != nil {
		// Pin to the Gemini provider/key that owns the uploaded fileUri
		pt.Providers = []db.Provider{*videoProvider}
		pt.ChosenProvider = *videoProvider
		pt.ChosenKey = videoKey
	}
	return o.runToolLoop(ctx, pt, sink)
}

func (o *Orchestrator) ResumeClientTool(ctx context.Context, userID, turnToken string, results []ClientToolResultInput, sink EventSink) error {
	o.mu.Lock()
	pt, ok := o.pending[turnToken]
	if ok {
		delete(o.pending, turnToken)
	}
	o.mu.Unlock()

	if !ok || time.Now().After(pt.ExpiresAt) {
		return errors.New("pending tool session expired or not found")
	}
	if pt.UserID != userID {
		return errors.New("forbidden tool session")
	}

	var respParts []Part
	for _, r := range results {
		payload := r.Result
		if payload == nil {
			payload = map[string]any{}
		}
		if r.Error != "" {
			payload["error"] = r.Error
		}
		pt.ToolLogs = append(pt.ToolLogs, ToolLogEntry{
			Name:   r.Name,
			Kind:   string(tools.KindClient),
			Result: payload,
			Error:  r.Error,
		})
		respParts = append(respParts, Part{
			FunctionResponse: &FunctionResponse{
				ID:       r.CallID,
				Name:     r.Name,
				Response: payload,
			},
		})
	}
	pt.Contents = append(pt.Contents, Content{Role: "user", Parts: respParts})
	return o.runToolLoop(ctx, pt, sink)
}

func (o *Orchestrator) runToolLoop(ctx context.Context, pt *pendingTurn, sink EventSink) error {
	webSearchOn := o.store.GetSettingBool(ctx, "tool_web_search_enabled", o.cfg.ToolWebSearchEnabled)
	decls := o.registry.ActiveDeclarations(ctx)
	if IsImageGenEnabled(ctx, o.store) {
		decls = append(decls, tools.Declaration{
			Name:        "generate_image",
			Description: "根据用户描述生成一张原创图片或插画（仅当用户明确要求画图、生成图片、做海报/头像/示意图时调用）。建议将 prompt 润色为清晰具体的画面描述。",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"prompt": map[string]any{
						"type":        "string",
						"description": "详细的画面描述提示词，包含主体、风格、光线、构图等细节。",
					},
					"aspect_ratio": map[string]any{
						"type":        "string",
						"description": "可选画幅比例，例如 1:1、16:9、9:16、4:3、3:4。",
					},
					"size": map[string]any{
						"type":        "string",
						"description": "可选像素尺寸，例如 1024x1024、1536x1024、1024x1536。",
					},
				},
				"required": []string{"prompt"},
			},
		})
	}
	proxyURL := o.store.GetSettingString(ctx, "http_proxy_url", "")

	const maxRounds = 4
	var finalText strings.Builder

	for round := 0; round < maxRounds; round++ {
		if round == 0 {
			_ = sink.SendEvent("status", map[string]any{"message": "正在理解问题…"})
		}
		res, err := o.streamWithFailover(ctx, pt, decls, webSearchOn, proxyURL, sink)
		if err != nil {
			return err
		}

		pt.PromptTokens += res.Usage.PromptTokenCount
		pt.OutputTokens += res.Usage.CandidatesTokenCount
		if res.Text != "" {
			finalText.WriteString(res.Text)
		}

		if len(res.FunctionCalls) == 0 {
			return o.finishTurn(ctx, pt, finalText.String(), sink)
		}

		pt.Contents = append(pt.Contents, Content{
			Role:  "model",
			Parts: res.ModelParts,
		})

		var cloudCalls, clientCalls []FunctionCall
		for _, fc := range res.FunctionCalls {
			t, ok := o.registry.Get(fc.Name)
			if !ok {
				cloudCalls = append(cloudCalls, fc)
				continue
			}
			if t.Kind == tools.KindClient {
				clientCalls = append(clientCalls, fc)
			} else {
				cloudCalls = append(cloudCalls, fc)
			}
		}

		var cloudRespParts []Part
		if len(cloudCalls) > 0 {
			cloudRespParts = o.execCloudTools(ctx, pt, cloudCalls, sink)
		}

		if len(clientCalls) > 0 {
			if len(cloudRespParts) > 0 {
				pt.Contents = append(pt.Contents, Content{Role: "user", Parts: cloudRespParts})
			}
			turnToken := db.NewID("turn")
			pt.Token = turnToken
			pt.ExpectedCalls = clientCalls
			pt.ExpiresAt = time.Now().Add(5 * time.Minute)
			o.storePending(pt)

			var reqList []ClientToolCallPayload
			for i, cc := range clientCalls {
				cid := cc.ID
				if cid == "" {
					cid = fmt.Sprintf("call_%d_%d", round, i)
				}
				if t, ok := o.registry.Get(cc.Name); ok && t.StatusMsg != "" {
					_ = sink.SendEvent("tool_status", map[string]any{"tool": cc.Name, "message": t.StatusMsg})
				}
				reqList = append(reqList, ClientToolCallPayload{
					CallID: cid,
					Name:   cc.Name,
					Args:   cc.Args,
				})
			}
			return sink.SendEvent("client_tool_request", map[string]any{
				"turn_token":      turnToken,
				"conversation_id": pt.ConversationID,
				"calls":           reqList,
			})
		}

		pt.Contents = append(pt.Contents, Content{Role: "user", Parts: cloudRespParts})
		_ = sink.SendEvent("status", map[string]any{"message": "已获取数据，正在整理回复…"})
	}

	return o.finishTurn(ctx, pt, finalText.String(), sink)
}

// streamWithFailover implements 3-level automatic failover:
//   Level 1: Rotate across healthy API keys within the same provider
//   Level 2: Fall back through the provider's ordered models list
//   Level 3: Fail over to the next enabled provider by priority
// Failover is only attempted while zero text tokens have been emitted to the client.
func (o *Orchestrator) streamWithFailover(
	ctx context.Context,
	pt *pendingTurn,
	decls []tools.Declaration,
	webSearchOn bool,
	proxyURL string,
	sink EventSink,
) (*StreamResult, error) {
	// If a provider+model+key already succeeded in an earlier tool round of this turn, try it first.
	onStatus := func(msg string) {
		_ = sink.SendEvent("status", map[string]any{"message": msg})
	}
	if pt.ChosenModel != "" && pt.ChosenProvider.ID != "" {
		emitted := false
		res, err := o.invokeSingle(ctx, pt.ChosenProvider, pt.ChosenModel, pt.ChosenKey, pt, decls, webSearchOn, proxyURL, func(delta string) error {
			emitted = true
			return sink.SendEvent("delta", map[string]any{"text": delta})
		}, onStatus)
		if err == nil {
			o.Cooldown.MarkHealthy(pt.ChosenProvider.ID, pt.ChosenKey)
			return res, nil
		}
		if emitted {
			return nil, err
		}
		o.Cooldown.MarkFailed(pt.ChosenProvider.ID, pt.ChosenKey, err)
	}

	var attemptErrs []string
	attempts := 0

	for _, prov := range pt.Providers {
		models := prov.Models
		if len(models) == 0 && prov.DefaultModel != "" {
			models = []string{prov.DefaultModel}
		}
		keys := o.Cooldown.OrderedKeys(prov.ID, prov.APIKeys)
		if pt.HasVideo && pt.ChosenKey != "" {
			keys = []string{pt.ChosenKey}
		}

		for _, model := range models {
			modelBad := false
			for _, key := range keys {
				attempts++
				if attempts > 1 {
					_ = sink.SendEvent("status", map[string]any{
						"message": fmt.Sprintf("主通道异常，正在自动切换备用通道 (%s / %s)…", prov.Name, model),
					})
				}

				emitted := false
				res, err := o.invokeSingle(ctx, prov, model, key, pt, decls, webSearchOn, proxyURL, func(delta string) error {
					emitted = true
					return sink.SendEvent("delta", map[string]any{"text": delta})
				}, onStatus)
				if err == nil {
					o.Cooldown.MarkHealthy(prov.ID, key)
					pt.ChosenProvider = prov
					pt.ChosenModel = model
					pt.ChosenKey = key
					return res, nil
				}
				// Never switch mid-stream after text has already reached the user
				if emitted || ctx.Err() != nil {
					return nil, err
				}

				attemptErrs = append(attemptErrs, fmt.Sprintf("[%s/%s] %s", prov.Name, model, err.Error()))
				if isModelLevelError(err) {
					modelBad = true
					break // Skip remaining keys on a nonexistent/unsupported model; jump directly to next model
				}
				o.Cooldown.MarkFailed(prov.ID, key, err)
			}
			if modelBad {
				continue
			}
		}
	}

	if len(attemptErrs) == 0 {
		return nil, errors.New("没有可用的供应商或模型，请在管理后台检查配置")
	}
	summary := attemptErrs[len(attemptErrs)-1]
	if len(attemptErrs) > 1 {
		summary = fmt.Sprintf("已依次尝试 %d 个备用通道均失败，最后报错：%s", len(attemptErrs), attemptErrs[len(attemptErrs)-1])
	}
	return nil, errors.New(summary)
}

func (o *Orchestrator) invokeSingle(
	ctx context.Context,
	prov db.Provider,
	model string,
	apiKey string,
	pt *pendingTurn,
	decls []tools.Declaration,
	webSearchOn bool,
	proxyURL string,
	onDelta func(string) error,
	onStatus func(string),
) (*StreamResult, error) {
	if prov.Protocol == "openai" {
		oai := NewOpenAIClient(prov.BaseURL, apiKey, proxyURL)
		return oai.StreamGenerate(ctx, model, pt.SystemPrompt, pt.Contents, decls, onDelta)
	}
	gCli := NewClient(prov.BaseURL, apiKey, proxyURL)
	toolsPayload := BuildToolsPayload(decls, webSearchOn && prov.SupportsWebSearch, pt.WebSearchOnly)
	req := GenerateRequest{
		SystemInstruction: &Content{Parts: []Part{{Text: pt.SystemPrompt}}},
		Contents:          pt.Contents,
		Tools:             toolsPayload,
	}
	return gCli.StreamGenerateWithStatus(ctx, model, req, onDelta, onStatus)
}

func formatToolStatus(toolName, fallback string, args map[string]any) string {
	switch toolName {
	case "get_weather":
		if loc, ok := args["location"].(string); ok && strings.TrimSpace(loc) != "" {
			return fmt.Sprintf("正在查询「%s」实时天气…", strings.TrimSpace(loc))
		}
	case "web_search":
		if q, ok := args["query"].(string); ok && strings.TrimSpace(q) != "" {
			r := []rune(strings.TrimSpace(q))
			if len(r) > 18 {
				q = string(r[:18]) + "…"
			}
			return fmt.Sprintf("正在联网搜索「%s」…", q)
		}
	case "convert_currency":
		from, _ := args["from_currency"].(string)
		to, _ := args["to_currency"].(string)
		if from != "" && to != "" {
			return fmt.Sprintf("正在查询 %s → %s 实时汇率…", strings.ToUpper(from), strings.ToUpper(to))
		}
	case "fetch_webpage":
		return "正在读取网页正文内容…"
	case "save_shared_memory":
		if title, ok := args["title"].(string); ok && strings.TrimSpace(title) != "" {
			return fmt.Sprintf("正在记住「%s」…", strings.TrimSpace(title))
		}
	case "generate_image":
		return "正在绘制图片，请稍候…"
	}
	return fallback
}

func (o *Orchestrator) execCloudTools(ctx context.Context, pt *pendingTurn, calls []FunctionCall, sink EventSink) []Part {
	parts := make([]Part, len(calls))
	logs := make([]ToolLogEntry, len(calls))
	var wg sync.WaitGroup

	for i, fc := range calls {
		wg.Add(1)
		go func(idx int, call FunctionCall) {
			defer wg.Done()
			if call.Name == "generate_image" {
				_ = sink.SendEvent("tool_status", map[string]any{"tool": "generate_image", "message": "正在绘制图片，请稍候…"})
				if o.quota != nil {
					if bst, berr := o.quota.CheckBudget(ctx, pt.FamilyID); berr == nil && !bst.Allowed {
						logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Error: bst.BlockReason}
						parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: map[string]any{"error": bst.BlockReason}}}
						return
					}
				}
				prompt, _ := call.Args["prompt"].(string)
				size, _ := call.Args["size"].(string)
				ratio, _ := call.Args["aspect_ratio"].(string)
				imgRes, err := GenerateImageChain(ctx, o.store, o.Cooldown, ImageGenRequest{
					Prompt:      prompt,
					Size:        size,
					AspectRatio: ratio,
				})
				if err != nil {
					logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Error: err.Error()}
					parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: map[string]any{"error": err.Error()}}}
					return
				}
				imgID, normMIME, err := SaveGeneratedImage(o.cfg.DataDir, pt.FamilyID, imgRes.MIMEType, imgRes.Bytes)
				if err != nil {
					logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Error: err.Error()}
					parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: map[string]any{"error": err.Error()}}}
					return
				}
				_ = o.store.RecordUsageDetail(ctx, db.UsageRecord{
					FamilyID:       pt.FamilyID,
					UserID:         pt.UserID,
					ConversationID: pt.ConversationID,
					Kind:           "image",
					ProviderName:   imgRes.Provider,
					Model:          imgRes.Model,
					EstimatedUSD:   imgRes.CostUSD,
				})
				meta := GeneratedImageMeta{
					Kind:     "generated_image",
					ID:       imgID,
					URL:      "/api/v1/generated/" + imgID,
					MIMEType: normMIME,
					Prompt:   strings.TrimSpace(prompt),
					Model:    imgRes.Model,
					Provider: imgRes.Provider,
					Size:     imgRes.Size,
					CostUSD:  imgRes.CostUSD,
				}
				pt.mediaMu.Lock()
				pt.GeneratedImages = append(pt.GeneratedImages, meta)
				pt.mediaMu.Unlock()
				_ = sink.SendEvent("image_generated", meta)
				respMap := map[string]any{
					"generated": true,
					"id":        imgID,
					"model":     imgRes.Model,
					"provider":  imgRes.Provider,
					"cost_usd":  imgRes.CostUSD,
					"note":      "图片已直接展示在用户的聊天气泡中，请用 1~2 句亲切简短的话介绍画面即可，不要输出图片 URL、Markdown 图片链接或 base64。",
				}
				if imgRes.RevisedPrompt != "" {
					respMap["revised_prompt"] = imgRes.RevisedPrompt
				}
				logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Result: respMap}
				parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: respMap}}
				return
			}
			t, ok := o.registry.Get(call.Name)
			if !ok || t.Run == nil {
				errMsg := "unknown tool: " + call.Name
				logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Error: errMsg}
				parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: map[string]any{"error": errMsg}}}
				return
			}
			if msg := formatToolStatus(call.Name, t.StatusMsg, call.Args); msg != "" {
				_ = sink.SendEvent("tool_status", map[string]any{"tool": call.Name, "message": msg})
			}
			out, err := t.Run(ctx, tools.ExecContext{
				UserID:   pt.UserID,
				FamilyID: pt.FamilyID,
				Location: pt.Location,
			}, call.Args)
			if err != nil {
				logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Error: err.Error()}
				parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: map[string]any{"error": err.Error()}}}
				return
			}
			respMap, ok := out.(map[string]any)
			if !ok {
				respMap = map[string]any{"data": out}
			}
			logs[idx] = ToolLogEntry{Name: call.Name, Kind: "cloud", Args: call.Args, Result: respMap}
			parts[idx] = Part{FunctionResponse: &FunctionResponse{ID: call.ID, Name: call.Name, Response: respMap}}
			if call.Name == "save_shared_memory" {
				if saved, _ := respMap["saved"].(bool); saved {
					_ = sink.SendEvent("memory_saved", map[string]any{
						"id":      respMap["memory_id"],
						"title":   respMap["title"],
						"content": respMap["content"],
					})
				}
			}
		}(i, fc)
	}
	wg.Wait()
	pt.ToolLogs = append(pt.ToolLogs, logs...)
	return parts
}

func (o *Orchestrator) finishTurn(ctx context.Context, pt *pendingTurn, reply string, sink EventSink) error {
	prov := pt.ChosenProvider
	modelLabel := pt.ChosenModel
	if modelLabel == "" {
		modelLabel = prov.DefaultModel
	}

	var costUSD float64
	if inPerM, outPerM, explicit := prov.EffectiveChatPrice(modelLabel); explicit {
		costUSD = (float64(pt.PromptTokens)*inPerM + float64(pt.OutputTokens)*outPerM) / 1_000_000.0
	} else {
		costUSD = quota.EstimateCostUSD(modelLabel, pt.PromptTokens, pt.OutputTokens)
	}
	toolJSON, _ := json.Marshal(pt.ToolLogs)
	mediaJSON := "[]"
	if len(pt.GeneratedImages) > 0 {
		if raw, err := json.Marshal(pt.GeneratedImages); err == nil {
			mediaJSON = string(raw)
		}
	}

	msg := &db.Message{
		ConversationID: pt.ConversationID,
		UserID:         pt.UserID,
		FamilyID:       pt.FamilyID,
		Role:           "assistant",
		Content:        reply,
		MediaMetaJSON:  mediaJSON,
		ToolCallsJSON:  string(toolJSON),
		Model:          modelLabel,
		PromptTokens:   pt.PromptTokens,
		OutputTokens:   pt.OutputTokens,
		CostUSD:        costUSD,
	}
	if err := o.store.AddMessage(ctx, msg); err != nil {
		return err
	}
	_ = o.store.RecordUsageDetail(ctx, db.UsageRecord{
		FamilyID:       pt.FamilyID,
		UserID:         pt.UserID,
		ConversationID: pt.ConversationID,
		Kind:           "chat",
		ProviderName:   prov.Name,
		Model:          modelLabel,
		PromptTokens:   pt.PromptTokens,
		OutputTokens:   pt.OutputTokens,
		EstimatedUSD:   costUSD,
	})

	donePayload := map[string]any{
		"conversation_id": pt.ConversationID,
		"message_id":      msg.ID,
		"provider":        prov.Name,
		"model":           modelLabel,
		"prompt_tokens":   pt.PromptTokens,
		"output_tokens":   pt.OutputTokens,
		"estimated_usd":   costUSD,
	}
	if len(pt.GeneratedImages) > 0 {
		donePayload["media"] = pt.GeneratedImages
	}
	if err := sink.SendEvent("done", donePayload); err != nil {
		return err
	}
	o.MaybeRefreshMemberProfileAsync(pt.UserID, pt.FamilyID)
	if pt.IsNewConv && strings.TrimSpace(pt.FirstUserText) != "" && strings.TrimSpace(reply) != "" {
		o.maybeRefineTitleAsync(pt.ConversationID, pt.UserID, pt.FamilyID, pt.FirstUserText, reply)
	}
	return nil
}

// maybeRefineTitleAsync generates a concise 6-12 char title after the first turn of a brand-new conversation.
func (o *Orchestrator) maybeRefineTitleAsync(convID, userID, familyID, userText, assistantReply string) {
	if len([]rune(strings.TrimSpace(userText))) <= 12 {
		return // Already short and crisp
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if bst, err := o.quota.CheckBudget(ctx, familyID); err != nil || !bst.Allowed {
			return
		}
		chain, err := o.ResolveProviderChain(ctx)
		if err != nil || len(chain) == 0 {
			return
		}
		prov := chain[0]
		model := prov.DefaultModel
		if len(prov.Models) > 0 {
			model = prov.Models[0]
		}
		keys := o.Cooldown.OrderedKeys(prov.ID, prov.APIKeys)
		key := ""
		if len(keys) > 0 {
			key = keys[0]
		}
		proxyURL := o.store.GetSettingString(ctx, "http_proxy_url", "")
		prompt := fmt.Sprintf("请把下面这段对话总结为一个 6~12 字的简短中文标题，只输出标题本身，不要引号、句号或任何多余解释：\n用户：%s\n助手：%s",
			truncateRunes(userText, 120), truncateRunes(assistantReply, 160))
		contents := []Content{{Role: "user", Parts: []Part{{Text: prompt}}}}

		var res *StreamResult
		if prov.Protocol == "openai" {
			res, err = NewOpenAIClient(prov.BaseURL, key, proxyURL).StreamGenerate(ctx, model, "只输出极简中文标题。", contents, nil, nil)
		} else {
			res, err = NewClient(prov.BaseURL, key, proxyURL).StreamGenerate(ctx, model, GenerateRequest{
				Contents:         contents,
				GenerationConfig: map[string]any{"maxOutputTokens": 32, "temperature": 0.2},
			}, nil)
		}
		if err != nil || res == nil {
			return
		}
		title := strings.TrimSpace(res.Text)
		title = strings.Trim(title, "\"'“”《》【】。.!！?？\n\r ")
		if title == "" {
			return
		}
		title = truncateRunes(title, 18)
		_ = o.store.UpdateConversation(ctx, convID, userID, title, nil)
	}()
}

func (o *Orchestrator) buildSystemPrompt(ctx context.Context, familyID, userID, location string, voiceCallMode bool) string {
	base := o.store.GetSettingString(ctx, "system_prompt", DefaultSystemPrompt)
	var sb strings.Builder
	sb.WriteString(base)
	sb.WriteString("\n\n当前服务器时间(UTC): ")
	sb.WriteString(time.Now().UTC().Format("2006-01-02 15:04 (Monday)"))

	if loc := strings.TrimSpace(location); loc != "" {
		sb.WriteString("\n当前用户位置参考：")
		sb.WriteString(loc)
		sb.WriteString("（请自动按当地语言习惯、时区、常用交通方式和当地货币提供帮助）")
	}

	if voiceCallMode {
		vp := o.store.GetSettingString(ctx, "voice_call_prompt", DefaultVoiceCallPrompt)
		sb.WriteString("\n\n")
		sb.WriteString(vp)
	}

	// Inject this member's personal habit profile ONLY into their own sessions (strict per-member isolation)
	if prof, err := o.store.GetMemberProfile(ctx, userID); err == nil && prof.AutoInject {
		hasContent := strings.TrimSpace(prof.Summary) != "" ||
			len(prof.Habits) > 0 ||
			len(prof.Preferences) > 0 ||
			strings.TrimSpace(prof.ManualNotes) != ""
		if hasContent {
			sb.WriteString("\n\n【当前成员个人习惯与情况（仅对该成员本人生效，回答时自然贴合即可，无需刻意提及“画像”二字）】\n")
			if s := strings.TrimSpace(prof.Summary); s != "" {
				sb.WriteString("- 情况概览：" + s + "\n")
			}
			if len(prof.Habits) > 0 {
				sb.WriteString("- 常见习惯：" + strings.Join(prof.Habits, "；") + "\n")
			}
			if len(prof.Preferences) > 0 {
				sb.WriteString("- 个人偏好：" + strings.Join(prof.Preferences, "；") + "\n")
			}
			if n := strings.TrimSpace(prof.ManualNotes); n != "" {
				sb.WriteString("- 补充备注：" + n + "\n")
			}
		}
	}

	if mems, err := o.store.ListSharedMemories(ctx, familyID); err == nil && len(mems) > 0 {
		sb.WriteString("\n\n【家庭共享记忆】\n")
		for i, m := range mems {
			if i >= 25 {
				break
			}
			sb.WriteString(fmt.Sprintf("- [%s] %s: %s\n", m.Category, m.Title, m.Content))
		}
	}
	return sb.String()
}

func (o *Orchestrator) storePending(pt *pendingTurn) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	for k, v := range o.pending {
		if now.After(v.ExpiresAt) {
			delete(o.pending, k)
		}
	}
	o.pending[pt.Token] = pt
}

func deriveTitle(text string, mediaCount int) string {
	s := strings.TrimSpace(text)
	if s == "" {
		if mediaCount > 0 {
			return "多模态提问"
		}
		return "新对话"
	}
	runes := []rune(s)
	if len(runes) > 20 {
		return string(runes[:20]) + "…"
	}
	return s
}
