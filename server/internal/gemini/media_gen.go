package gemini

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

const maxGeneratedImageBytes = 16 * 1024 * 1024

var (
	safeFamilyIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	safeGenImgIDRe = regexp.MustCompile(`^img_[0-9a-f]{24}\.(png|jpg|webp)$`)
)

// GeneratedImageMeta is persisted in assistant message media_meta_json and emitted over SSE.
type GeneratedImageMeta struct {
	Kind     string  `json:"kind"` // "generated_image"
	ID       string  `json:"id"`
	URL      string  `json:"url"`
	MIMEType string  `json:"mime_type"`
	Prompt   string  `json:"prompt,omitempty"`
	Model    string  `json:"model,omitempty"`
	Provider string  `json:"provider,omitempty"`
	Size     string  `json:"size,omitempty"`
	CostUSD  float64 `json:"cost_usd,omitempty"`
}

func normalizeImageMIMEAndExt(mimeType string, raw []byte) (string, string, error) {
	mt := strings.ToLower(strings.TrimSpace(strings.Split(mimeType, ";")[0]))
	if mt == "" || mt == "application/octet-stream" {
		mt = strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(raw), ";")[0]))
	}
	switch mt {
	case "image/png":
		return "image/png", ".png", nil
	case "image/jpeg", "image/jpg":
		return "image/jpeg", ".jpg", nil
	case "image/webp":
		return "image/webp", ".webp", nil
	default:
		// Re-sniff bytes in case an upstream proxy lied with text/plain or empty type.
		sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(raw), ";")[0]))
		switch sniffed {
		case "image/png":
			return "image/png", ".png", nil
		case "image/jpeg":
			return "image/jpeg", ".jpg", nil
		case "image/webp":
			return "image/webp", ".webp", nil
		}
		return "", "", fmt.Errorf("unsupported generated image type: %s", mt)
	}
}

// SaveGeneratedImage stores a generated image under <dataDir>/generated/<familyID>/<id>.
func SaveGeneratedImage(dataDir, familyID, mimeType string, raw []byte) (string, string, error) {
	if !safeFamilyIDRe.MatchString(familyID) {
		return "", "", errors.New("invalid family id")
	}
	if len(raw) == 0 {
		return "", "", errors.New("empty image payload")
	}
	if len(raw) > maxGeneratedImageBytes {
		return "", "", errors.New("generated image exceeds 16MB limit")
	}
	normMIME, ext, err := normalizeImageMIMEAndExt(mimeType, raw)
	if err != nil {
		return "", "", err
	}
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	id := "img_" + hex.EncodeToString(buf) + ext
	dir := filepath.Join(dataDir, "generated", familyID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", fmt.Errorf("create generated image dir: %w", err)
	}
	dest := filepath.Join(dir, id)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return "", "", fmt.Errorf("write generated image: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", "", fmt.Errorf("commit generated image: %w", err)
	}
	return id, normMIME, nil
}

// ResolveGeneratedImagePath validates both familyID and image ID strictly to prevent path traversal.
func ResolveGeneratedImagePath(dataDir, familyID, id string) (string, string, error) {
	if !safeFamilyIDRe.MatchString(familyID) || !safeGenImgIDRe.MatchString(id) {
		return "", "", os.ErrNotExist
	}
	full := filepath.Join(dataDir, "generated", familyID, id)
	st, err := os.Stat(full)
	if err != nil || st.IsDir() {
		return "", "", os.ErrNotExist
	}
	mimeType := "image/png"
	switch strings.ToLower(filepath.Ext(id)) {
	case ".jpg":
		mimeType = "image/jpeg"
	case ".webp":
		mimeType = "image/webp"
	}
	return full, mimeType, nil
}

// DeleteGeneratedImages safely removes specific generated image files belonging to familyID.
// Both familyID and every image ID are strictly validated to prevent path traversal.
func DeleteGeneratedImages(dataDir, familyID string, ids []string) int {
	if strings.TrimSpace(dataDir) == "" || !safeFamilyIDRe.MatchString(familyID) || len(ids) == 0 {
		return 0
	}
	removed := 0
	seen := make(map[string]struct{}, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if _, dup := seen[id]; dup || !safeGenImgIDRe.MatchString(id) {
			continue
		}
		seen[id] = struct{}{}
		full := filepath.Join(dataDir, "generated", familyID, id)
		if err := os.Remove(full); err == nil {
			removed++
		}
	}
	return removed
}

// --- Unified TTS Synthesis ---

type TTSRequest struct {
	Text   string  `json:"text"`
	Voice  string  `json:"voice,omitempty"`
	Format string  `json:"format,omitempty"`
	Speed  float64 `json:"speed,omitempty"`
}

type TTSResult struct {
	Audio     []byte
	MIMEType  string
	Provider  string
	Model     string
	Voice     string
	LatencyMS int64
	CostUSD   float64
	Chars     int
}

func openAIEndpoint(baseURL, suffix string) string {
	ep := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	low := strings.ToLower(ep)
	sufLow := strings.ToLower(suffix)
	if strings.HasSuffix(low, sufLow) {
		return ep
	}
	if !strings.HasSuffix(low, "/v1") && !strings.Contains(low, "/v1/") && !strings.HasSuffix(low, "/openai") {
		ep += "/v1"
	}
	return ep + suffix
}

func geminiModelEndpoint(baseURL, model, action string) string {
	ep := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	m := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	if strings.Contains(strings.ToLower(ep), "/v1beta") || strings.Contains(strings.ToLower(ep), "/v1/") {
		return fmt.Sprintf("%s/models/%s:%s", ep, m, action)
	}
	return fmt.Sprintf("%s/v1beta/models/%s:%s", ep, m, action)
}

// IsCloudTTSEnabled returns true when either a dedicated TTS provider is enabled or legacy app_settings TTS is configured.
func IsCloudTTSEnabled(ctx context.Context, store *db.Store) bool {
	if list, err := store.ListEnabledProvidersByKind(ctx, db.ProviderKindTTS); err == nil && len(list) > 0 {
		return true
	}
	return strings.EqualFold(store.GetSettingString(ctx, "tts_provider", "system"), "openai_compat") &&
		strings.TrimSpace(store.GetSettingString(ctx, "tts_base_url", "")) != ""
}

// SynthesizeSpeechChain runs TTS failover across enabled kind='tts' providers (priority -> model -> healthy key pool),
// falling back to legacy app_settings tts_* keys only when no dedicated TTS provider is enabled.
func SynthesizeSpeechChain(ctx context.Context, store *db.Store, cooldown *CooldownTracker, req TTSRequest) (*TTSResult, error) {
	txt := strings.TrimSpace(req.Text)
	if txt == "" {
		return nil, errors.New("text is required")
	}
	runes := []rune(txt)
	if len(runes) > 1500 {
		runes = runes[:1500]
		txt = string(runes)
	}
	chars := len(runes)
	proxyURL := store.GetSettingString(ctx, "http_proxy_url", "")

	providers, err := store.ListEnabledProvidersByKind(ctx, db.ProviderKindTTS)
	if err == nil && len(providers) > 0 {
		var attemptErrs []string
		for _, prov := range providers {
			models := prov.Models
			if len(models) == 0 && prov.DefaultModel != "" {
				models = []string{prov.DefaultModel}
			}
			keys := prov.APIKeys
			if cooldown != nil {
				keys = cooldown.OrderedKeys(prov.ID, prov.APIKeys)
			} else if len(keys) == 0 {
				keys = []string{""}
			}
			voice := strings.TrimSpace(req.Voice)
			if voice == "" {
				defaultVoice := "alloy"
				if prov.Protocol == "gemini" {
					defaultVoice = "Kore"
				}
				voice = prov.ExtraString("voice", defaultVoice)
			}
			format := strings.TrimSpace(req.Format)
			if format == "" {
				format = prov.ExtraString("response_format", "mp3")
			}
			speed := req.Speed
			if speed < 0.25 || speed > 4.0 {
				speed = prov.ExtraFloat("speed", 1.0)
			}
			for _, model := range models {
				modelBad := false
				for _, key := range keys {
					res, callErr := SynthesizeSpeechSingle(ctx, prov.Protocol, prov.BaseURL, key, model, voice, format, speed, txt, proxyURL)
					if callErr == nil {
						if cooldown != nil {
							cooldown.MarkHealthy(prov.ID, key)
						}
						res.Provider = prov.Name
						res.Chars = chars
						res.CostUSD = float64(chars) * prov.EffectiveTTSPricePerMChars(model) / 1_000_000.0
						return res, nil
					}
					attemptErrs = append(attemptErrs, fmt.Sprintf("[%s/%s] %s", prov.Name, model, callErr.Error()))
					if cooldown != nil {
						cooldown.MarkFailed(prov.ID, key, callErr)
					}
					if isModelLevelError(callErr) {
						modelBad = true
						break
					}
				}
				if modelBad {
					continue
				}
			}
		}
		if len(attemptErrs) > 1 {
			return nil, fmt.Errorf("已尝试 %d 个 TTS 通道均失败，最后报错：%s", len(attemptErrs), attemptErrs[len(attemptErrs)-1])
		}
		if len(attemptErrs) == 1 {
			return nil, errors.New(attemptErrs[0])
		}
	}

	// Backward compatibility with legacy app_settings single TTS entry
	if strings.EqualFold(store.GetSettingString(ctx, "tts_provider", "system"), "openai_compat") {
		baseURL := strings.TrimSpace(store.GetSettingString(ctx, "tts_base_url", ""))
		if baseURL != "" {
			apiKey := store.GetSettingString(ctx, "tts_api_key", "")
			model := store.GetSettingString(ctx, "tts_model", "tts-1")
			voice := strings.TrimSpace(req.Voice)
			if voice == "" {
				voice = store.GetSettingString(ctx, "tts_voice", "alloy")
			}
			speed := req.Speed
			if speed < 0.25 || speed > 4.0 {
				speed = 1.0
			}
			res, callErr := SynthesizeSpeechSingle(ctx, "openai", baseURL, apiKey, model, voice, "mp3", speed, txt, proxyURL)
			if callErr != nil {
				return nil, callErr
			}
			res.Provider = "Legacy TTS"
			res.Chars = chars
			return res, nil
		}
	}
	return nil, errors.New("cloud tts not configured")
}

// SynthesizeSpeechSingle performs a single TTS request against either an OpenAI-compatible or Gemini native TTS endpoint.
func SynthesizeSpeechSingle(ctx context.Context, protocol, baseURL, apiKey, model, voice, format string, speed float64, text, proxyURL string) (*TTSResult, error) {
	if strings.TrimSpace(baseURL) == "" || strings.TrimSpace(model) == "" {
		return nil, errors.New("base_url and model are required")
	}
	if speed < 0.25 || speed > 4.0 {
		speed = 1.0
	}
	start := time.Now()
	httpCli := NewHTTPClient(proxyURL, 40*time.Second)

	if strings.EqualFold(protocol, "gemini") {
		if strings.TrimSpace(voice) == "" {
			voice = "Kore"
		}
		ep := geminiModelEndpoint(baseURL, model, "generateContent")
		body := map[string]any{
			"contents": []map[string]any{
				{"role": "user", "parts": []map[string]any{{"text": text}}},
			},
			"generationConfig": map[string]any{
				"responseModalities": []string{"AUDIO"},
				"speechConfig": map[string]any{
					"voiceConfig": map[string]any{
						"prebuiltVoiceConfig": map[string]any{
							"voiceName": voice,
						},
					},
				},
			},
		}
		rawBody, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(rawBody))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if strings.TrimSpace(apiKey) != "" {
			req.Header.Set("x-goog-api-key", strings.TrimSpace(apiKey))
		}
		resp, err := httpCli.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(respBytes))
		}
		data, mimeType, err := extractGeminiInlineData(respBytes, "audio/")
		if err != nil {
			return nil, err
		}
		if strings.Contains(strings.ToLower(mimeType), "l16") || strings.Contains(strings.ToLower(mimeType), "pcm") {
			rate := parseSampleRate(mimeType, 24000)
			data = wrapPCM16AsWAV(data, rate, 1)
			mimeType = "audio/wav"
		}
		return &TTSResult{
			Audio:     data,
			MIMEType:  mimeType,
			Model:     model,
			Voice:     voice,
			LatencyMS: time.Since(start).Milliseconds(),
		}, nil
	}

	if strings.TrimSpace(voice) == "" {
		voice = "alloy"
	}
	if strings.TrimSpace(format) == "" {
		format = "mp3"
	}
	ep := openAIEndpoint(baseURL, "/audio/speech")
	payload, _ := json.Marshal(map[string]any{
		"model":           model,
		"input":           text,
		"voice":           voice,
		"response_format": format,
		"speed":           speed,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	resp, err := httpCli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errRaw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(errRaw))
	}
	audioBytes, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
	if err != nil {
		return nil, err
	}
	if len(audioBytes) == 0 {
		return nil, errors.New("empty audio response from upstream")
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" || strings.HasPrefix(strings.ToLower(ct), "application/octet-stream") {
		switch strings.ToLower(format) {
		case "wav":
			ct = "audio/wav"
		case "opus":
			ct = "audio/opus"
		case "ogg":
			ct = "audio/ogg"
		case "flac":
			ct = "audio/flac"
		case "aac":
			ct = "audio/aac"
		default:
			ct = "audio/mpeg"
		}
	}
	return &TTSResult{
		Audio:     audioBytes,
		MIMEType:  ct,
		Model:     model,
		Voice:     voice,
		LatencyMS: time.Since(start).Milliseconds(),
	}, nil
}

func parseSampleRate(mimeType string, fallback int) int {
	for _, part := range strings.Split(mimeType, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "rate") {
			if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil && n >= 8000 && n <= 96000 {
				return n
			}
		}
	}
	return fallback
}

func wrapPCM16AsWAV(pcm []byte, sampleRate, channels int) []byte {
	byteRate := sampleRate * channels * 2
	blockAlign := channels * 2
	dataLen := uint32(len(pcm))
	out := make([]byte, 44+len(pcm))
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], 36+dataLen)
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(out[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(out[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(out[28:32], uint32(byteRate))
	binary.LittleEndian.PutUint16(out[32:34], uint16(blockAlign))
	binary.LittleEndian.PutUint16(out[34:36], 16)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], dataLen)
	copy(out[44:], pcm)
	return out
}

// --- Unified Multi-Protocol Image Generation & Editing ---

type ReferenceImage struct {
	ID       string `json:"id,omitempty"`
	Data     []byte `json:"-"`
	MIMEType string `json:"mime_type,omitempty"`
	Filename string `json:"filename,omitempty"`
}

type ImageGenRequest struct {
	Prompt                 string           `json:"prompt"`
	Size                   string           `json:"size,omitempty"`
	Quality                string           `json:"quality,omitempty"`
	AspectRatio            string           `json:"aspect_ratio,omitempty"`
	APIMode                string           `json:"api_mode,omitempty"`
	ReferenceImages        []ReferenceImage `json:"-"`
	ReferenceImageDataURLs []string         `json:"reference_images,omitempty"`
}

type ImageGenResult struct {
	Bytes         []byte
	MIMEType      string
	RevisedPrompt string
	Provider      string
	Model         string
	APIMode       string
	Size          string
	EditMode      bool
	LatencyMS     int64
	CostUSD       float64
}

func SupportsImageEditing(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "gemini_generate_content", "openai_chat", "openai_images":
		return true
	default:
		return false
	}
}

func normalizeReferenceImages(in ImageGenRequest) ([]ReferenceImage, error) {
	out := make([]ReferenceImage, 0, len(in.ReferenceImages)+len(in.ReferenceImageDataURLs))
	for _, r := range in.ReferenceImages {
		if len(r.Data) == 0 {
			continue
		}
		if len(r.Data) > maxGeneratedImageBytes {
			return nil, errors.New("参考图片超过 16MB 大小限制")
		}
		mt, _, err := normalizeImageMIMEAndExt(r.MIMEType, r.Data)
		if err != nil {
			continue
		}
		out = append(out, ReferenceImage{
			ID:       r.ID,
			Data:     r.Data,
			MIMEType: mt,
			Filename: r.Filename,
		})
		if len(out) >= 4 {
			break
		}
	}
	for _, rawRef := range in.ReferenceImageDataURLs {
		if len(out) >= 4 {
			break
		}
		s := strings.TrimSpace(rawRef)
		if s == "" {
			continue
		}
		mtHint := ""
		if strings.HasPrefix(strings.ToLower(s), "data:") {
			if semi := strings.Index(s, ";"); semi > 5 {
				mtHint = s[5:semi]
			}
		}
		raw, err := decodeBase64Flexible(s)
		if err != nil || len(raw) == 0 {
			return nil, errors.New("无法解析上传的参考图片数据")
		}
		if len(raw) > maxGeneratedImageBytes {
			return nil, errors.New("参考图片超过 16MB 大小限制")
		}
		mt, _, err := normalizeImageMIMEAndExt(mtHint, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, ReferenceImage{Data: raw, MIMEType: mt, Filename: "reference"})
	}
	return out, nil
}

func ResolveImageAPIMode(protocol, baseURL, model, explicitMode string) string {
	switch strings.ToLower(strings.TrimSpace(explicitMode)) {
	case "openai_images", "openai_chat", "gemini_generate_content", "gemini_imagen":
		return strings.ToLower(strings.TrimSpace(explicitMode))
	}
	m := strings.ToLower(strings.TrimSpace(model))
	b := strings.ToLower(strings.TrimSpace(baseURL))
	if strings.EqualFold(protocol, "gemini") {
		if strings.Contains(m, "imagen") {
			return "gemini_imagen"
		}
		return "gemini_generate_content"
	}
	if strings.Contains(b, "openrouter.ai") || strings.Contains(m, "gemini") {
		return "openai_chat"
	}
	return "openai_images"
}

func IsImageGenEnabled(ctx context.Context, store *db.Store) bool {
	if !store.GetSettingBool(ctx, "tool_image_gen_enabled", true) {
		return false
	}
	list, err := store.ListEnabledProvidersByKind(ctx, db.ProviderKindImage)
	return err == nil && len(list) > 0
}

func GenerateImageChain(ctx context.Context, store *db.Store, cooldown *CooldownTracker, req ImageGenRequest) (*ImageGenResult, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, errors.New("prompt is required")
	}
	refs, err := normalizeReferenceImages(req)
	if err != nil {
		return nil, err
	}
	isEdit := len(refs) > 0

	providers, err := store.ListEnabledProvidersByKind(ctx, db.ProviderKindImage)
	if err != nil || len(providers) == 0 {
		return nil, errors.New("尚未配置启用的图像生成供应商，请在管理后台 → 模型与路由 → 图像生成中添加")
	}
	proxyURL := store.GetSettingString(ctx, "http_proxy_url", "")
	var attemptErrs []string
	skippedTextOnly := 0

	for _, prov := range providers {
		models := prov.Models
		if len(models) == 0 && prov.DefaultModel != "" {
			models = []string{prov.DefaultModel}
		}
		keys := prov.APIKeys
		if cooldown != nil {
			keys = cooldown.OrderedKeys(prov.ID, prov.APIKeys)
		} else if len(keys) == 0 {
			keys = []string{""}
		}
		// During image-to-image editing, keep original image proportions unless caller explicitly requested a size/aspect ratio.
		size := strings.TrimSpace(req.Size)
		if size == "" && !isEdit {
			size = prov.ExtraString("default_size", "1024x1024")
		}
		quality := strings.TrimSpace(req.Quality)
		if quality == "" {
			quality = prov.ExtraString("default_quality", "")
		}
		ratio := strings.TrimSpace(req.AspectRatio)
		if ratio == "" && !isEdit {
			ratio = prov.ExtraString("default_aspect_ratio", sizeToAspectRatio(size))
		}
		explicitMode := strings.TrimSpace(req.APIMode)
		if explicitMode == "" {
			explicitMode = prov.ExtraString("api_mode", "auto")
		}

		for _, model := range models {
			resolvedMode := ResolveImageAPIMode(prov.Protocol, prov.BaseURL, model, explicitMode)
			if isEdit && !SupportsImageEditing(resolvedMode) {
				skippedTextOnly++
				continue
			}
			modelBad := false
			for _, key := range keys {
				res, callErr := GenerateImageSingle(ctx, prov.Protocol, prov.BaseURL, key, model, ImageGenRequest{
					Prompt:          prompt,
					Size:            size,
					Quality:         quality,
					AspectRatio:     ratio,
					APIMode:         explicitMode,
					ReferenceImages: refs,
				}, proxyURL)
				if callErr == nil {
					if cooldown != nil {
						cooldown.MarkHealthy(prov.ID, key)
					}
					res.Provider = prov.Name
					res.Size = size
					res.EditMode = isEdit
					res.CostUSD = prov.EffectiveImagePrice(model)
					return res, nil
				}
				attemptErrs = append(attemptErrs, fmt.Sprintf("[%s/%s] %s", prov.Name, model, callErr.Error()))
				if cooldown != nil {
					cooldown.MarkFailed(prov.ID, key, callErr)
				}
				if isModelLevelError(callErr) {
					modelBad = true
					break
				}
			}
			if modelBad {
				continue
			}
		}
	}
	if len(attemptErrs) == 0 && skippedTextOnly > 0 {
		return nil, errors.New("当前启用的生图通道均为纯文生图模式（gemini_imagen），不支持保留原图改图；请在管理后台 → 模型与路由 → 图像生成 中启用 Gemini 原生生图（如 gemini-2.5-flash-image / nano-banana）或 OpenAI 兼容改图模型")
	}
	if len(attemptErrs) > 1 {
		return nil, fmt.Errorf("已尝试 %d 个生图通道均失败，最后报错：%s", len(attemptErrs), attemptErrs[len(attemptErrs)-1])
	}
	if len(attemptErrs) == 1 {
		return nil, errors.New(attemptErrs[0])
	}
	return nil, errors.New("未找到可用的生图模型")
}

func sizeToAspectRatio(size string) string {
	switch strings.TrimSpace(strings.ToLower(size)) {
	case "1792x1024", "1536x1024", "1280x720", "1344x768", "1408x768":
		return "16:9"
	case "1024x1792", "1024x1536", "720x1280", "768x1344", "768x1408":
		return "9:16"
	case "1152x896", "1200x900", "1024x768":
		return "4:3"
	case "896x1152", "900x1200", "768x1024":
		return "3:4"
	case "1024x1024", "512x512", "768x768":
		return "1:1"
	default:
		return ""
	}
}

func GenerateImageSingle(ctx context.Context, protocol, baseURL, apiKey, model string, req ImageGenRequest, proxyURL string) (*ImageGenResult, error) {
	if strings.TrimSpace(baseURL) == "" || strings.TrimSpace(model) == "" {
		return nil, errors.New("base_url and model are required")
	}
	refs, err := normalizeReferenceImages(req)
	if err != nil {
		return nil, err
	}
	req.ReferenceImages = refs
	mode := ResolveImageAPIMode(protocol, baseURL, model, req.APIMode)
	if len(refs) > 0 && !SupportsImageEditing(mode) {
		return nil, fmt.Errorf("生图模式 %s 仅支持纯文生图，不支持参考原图编辑", mode)
	}
	start := time.Now()
	httpCli := NewHTTPClient(proxyURL, 90*time.Second)

	var (
		rawImg  []byte
		imgMIME string
		revised string
	)
	switch mode {
	case "gemini_generate_content":
		rawImg, imgMIME, revised, err = callGeminiGenerateImage(ctx, httpCli, baseURL, apiKey, model, req)
	case "gemini_imagen":
		rawImg, imgMIME, err = callGeminiImagen(ctx, httpCli, baseURL, apiKey, model, req)
	case "openai_chat":
		rawImg, imgMIME, revised, err = callOpenAIChatImage(ctx, httpCli, baseURL, apiKey, model, req)
	default:
		if len(refs) > 0 {
			rawImg, imgMIME, revised, err = callOpenAIImageEdit(ctx, httpCli, baseURL, apiKey, model, req)
		} else {
			rawImg, imgMIME, revised, err = callOpenAIImages(ctx, httpCli, baseURL, apiKey, model, req)
		}
	}
	if err != nil {
		return nil, err
	}
	normMIME, _, err := normalizeImageMIMEAndExt(imgMIME, rawImg)
	if err != nil {
		return nil, err
	}
	return &ImageGenResult{
		Bytes:         rawImg,
		MIMEType:      normMIME,
		RevisedPrompt: revised,
		Model:         model,
		APIMode:       mode,
		Size:          req.Size,
		EditMode:      len(refs) > 0,
		LatencyMS:     time.Since(start).Milliseconds(),
	}, nil
}

func parseOpenAIImageResponse(ctx context.Context, cli *http.Client, respBytes []byte) ([]byte, string, string, error) {
	var parsed struct {
		Data []struct {
			B64JSON       string `json:"b64_json"`
			URL           string `json:"url"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
		Images []struct {
			URL string `json:"url"`
		} `json:"images"` // SiliconFlow alternate key fallback
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, "", "", fmt.Errorf("parse image response: %w", err)
	}
	if len(parsed.Data) > 0 {
		item := parsed.Data[0]
		if strings.TrimSpace(item.B64JSON) != "" {
			raw, err := decodeBase64Flexible(item.B64JSON)
			return raw, "", strings.TrimSpace(item.RevisedPrompt), err
		}
		if strings.TrimSpace(item.URL) != "" {
			raw, mt, err := fetchImageRef(ctx, cli, item.URL)
			return raw, mt, strings.TrimSpace(item.RevisedPrompt), err
		}
	}
	if len(parsed.Images) > 0 && strings.TrimSpace(parsed.Images[0].URL) != "" {
		raw, mt, err := fetchImageRef(ctx, cli, parsed.Images[0].URL)
		return raw, mt, "", err
	}
	return nil, "", "", errors.New("upstream returned no image data")
}

func callOpenAIImages(ctx context.Context, cli *http.Client, baseURL, apiKey, model string, in ImageGenRequest) ([]byte, string, string, error) {
	ep := openAIEndpoint(baseURL, "/images/generations")
	body := map[string]any{
		"model":  model,
		"prompt": in.Prompt,
		"n":      1,
	}
	if strings.TrimSpace(in.Size) != "" {
		body["size"] = strings.TrimSpace(in.Size)
	}
	if strings.TrimSpace(in.Quality) != "" {
		body["quality"] = strings.TrimSpace(in.Quality)
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(rawBody))
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 24*1024*1024))
	if err != nil {
		return nil, "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(respBytes))
	}
	return parseOpenAIImageResponse(ctx, cli, respBytes)
}

func callOpenAIImageEdit(ctx context.Context, cli *http.Client, baseURL, apiKey, model string, in ImageGenRequest) ([]byte, string, string, error) {
	ep := openAIEndpoint(baseURL, "/images/edits")
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", model)
	_ = mw.WriteField("prompt", in.Prompt)
	_ = mw.WriteField("n", "1")
	if strings.TrimSpace(in.Size) != "" {
		_ = mw.WriteField("size", strings.TrimSpace(in.Size))
	}
	if strings.TrimSpace(in.Quality) != "" {
		_ = mw.WriteField("quality", strings.TrimSpace(in.Quality))
	}
	fieldName := "image"
	if len(in.ReferenceImages) > 1 {
		fieldName = "image[]"
	}
	for i, ref := range in.ReferenceImages {
		ext := ".png"
		switch ref.MIMEType {
		case "image/jpeg":
			ext = ".jpg"
		case "image/webp":
			ext = ".webp"
		}
		fname := fmt.Sprintf("ref_%d%s", i+1, ext)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, fname))
		h.Set("Content-Type", ref.MIMEType)
		part, err := mw.CreatePart(h)
		if err != nil {
			return nil, "", "", err
		}
		if _, err := part.Write(ref.Data); err != nil {
			return nil, "", "", err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, &buf)
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 24*1024*1024))
	if err != nil {
		return nil, "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(respBytes))
	}
	return parseOpenAIImageResponse(ctx, cli, respBytes)
}

func callOpenAIChatImage(ctx context.Context, cli *http.Client, baseURL, apiKey, model string, in ImageGenRequest) ([]byte, string, string, error) {
	ep := openAIEndpoint(baseURL, "/chat/completions")
	prompt := in.Prompt
	if strings.TrimSpace(in.AspectRatio) != "" {
		prompt = fmt.Sprintf("%s (aspect ratio %s)", prompt, strings.TrimSpace(in.AspectRatio))
	}
	var msgContent any = prompt
	if len(in.ReferenceImages) > 0 {
		parts := make([]map[string]any, 0, len(in.ReferenceImages)+1)
		for _, ref := range in.ReferenceImages {
			dataURL := fmt.Sprintf("data:%s;base64,%s", ref.MIMEType, base64.StdEncoding.EncodeToString(ref.Data))
			parts = append(parts, map[string]any{
				"type":      "image_url",
				"image_url": map[string]any{"url": dataURL},
			})
		}
		parts = append(parts, map[string]any{"type": "text", "text": prompt})
		msgContent = parts
	}
	body := map[string]any{
		"model":      model,
		"modalities": []string{"image", "text"},
		"messages": []map[string]any{
			{"role": "user", "content": msgContent},
		},
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(rawBody))
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 24*1024*1024))
	if err != nil {
		return nil, "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(respBytes))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content any `json:"content"`
				Images  []struct {
					ImageURL struct {
						URL string `json:"url"`
					} `json:"image_url"`
					URL string `json:"url"`
				} `json:"images"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, "", "", fmt.Errorf("parse chat image response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return nil, "", "", errors.New("upstream returned empty choices")
	}
	msg := parsed.Choices[0].Message
	var caption string
	if s, ok := msg.Content.(string); ok {
		caption = strings.TrimSpace(s)
	}
	for _, im := range msg.Images {
		ref := strings.TrimSpace(im.ImageURL.URL)
		if ref == "" {
			ref = strings.TrimSpace(im.URL)
		}
		if ref != "" {
			raw, mt, err := fetchImageRef(ctx, cli, ref)
			return raw, mt, caption, err
		}
	}
	if parts, ok := msg.Content.([]any); ok {
		for _, rawPart := range parts {
			pm, ok := rawPart.(map[string]any)
			if !ok {
				continue
			}
			if iu, ok := pm["image_url"].(map[string]any); ok {
				if ref, ok := iu["url"].(string); ok && strings.TrimSpace(ref) != "" {
					raw, mt, err := fetchImageRef(ctx, cli, ref)
					return raw, mt, "", err
				}
			}
			if b64, ok := pm["b64_json"].(string); ok && strings.TrimSpace(b64) != "" {
				raw, err := decodeBase64Flexible(b64)
				return raw, "", "", err
			}
		}
	}
	// Fallback: markdown data URI or image URL embedded in string content
	if caption != "" {
		if ref := extractMarkdownImageRef(caption); ref != "" {
			raw, mt, err := fetchImageRef(ctx, cli, ref)
			return raw, mt, "", err
		}
	}
	return nil, "", "", errors.New("upstream chat response contained no image")
}

var mdImgRefRe = regexp.MustCompile(`!\[[^\]]*\]\((data:image/[^)\s]+|https?://[^)\s]+)\)`)

func extractMarkdownImageRef(s string) string {
	m := mdImgRefRe.FindStringSubmatch(s)
	if len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	if strings.HasPrefix(strings.TrimSpace(s), "data:image/") {
		return strings.Fields(strings.TrimSpace(s))[0]
	}
	return ""
}

func callGeminiGenerateImage(ctx context.Context, cli *http.Client, baseURL, apiKey, model string, in ImageGenRequest) ([]byte, string, string, error) {
	ep := geminiModelEndpoint(baseURL, model, "generateContent")
	genCfg := map[string]any{
		"responseModalities": []string{"IMAGE", "TEXT"},
	}
	if ar := strings.TrimSpace(in.AspectRatio); ar != "" {
		genCfg["imageConfig"] = map[string]any{"aspectRatio": ar}
	}
	parts := make([]map[string]any, 0, len(in.ReferenceImages)+1)
	for _, ref := range in.ReferenceImages {
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{
				"mimeType": ref.MIMEType,
				"data":     base64.StdEncoding.EncodeToString(ref.Data),
			},
		})
	}
	parts = append(parts, map[string]any{"text": in.Prompt})
	body := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": parts},
		},
		"generationConfig": genCfg,
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(rawBody))
	if err != nil {
		return nil, "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("x-goog-api-key", strings.TrimSpace(apiKey))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 24*1024*1024))
	if err != nil {
		return nil, "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(respBytes))
	}
	data, mimeType, err := extractGeminiInlineData(respBytes, "image/")
	if err != nil {
		return nil, "", "", err
	}
	return data, mimeType, "", nil
}

func callGeminiImagen(ctx context.Context, cli *http.Client, baseURL, apiKey, model string, in ImageGenRequest) ([]byte, string, error) {
	ep := geminiModelEndpoint(baseURL, model, "predict")
	params := map[string]any{"sampleCount": 1}
	if ar := strings.TrimSpace(in.AspectRatio); ar != "" {
		params["aspectRatio"] = ar
	}
	body := map[string]any{
		"instances":  []map[string]any{{"prompt": in.Prompt}},
		"parameters": params,
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(rawBody))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("x-goog-api-key", strings.TrimSpace(apiKey))
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 24*1024*1024))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, trimErrText(respBytes))
	}
	var parsed struct {
		Predictions []struct {
			BytesBase64Encoded string `json:"bytesBase64Encoded"`
			MIMEType           string `json:"mimeType"`
		} `json:"predictions"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, "", fmt.Errorf("parse imagen response: %w", err)
	}
	if len(parsed.Predictions) == 0 || strings.TrimSpace(parsed.Predictions[0].BytesBase64Encoded) == "" {
		return nil, "", errors.New("imagen returned no predictions")
	}
	raw, err := decodeBase64Flexible(parsed.Predictions[0].BytesBase64Encoded)
	return raw, parsed.Predictions[0].MIMEType, err
}

func extractGeminiInlineData(respBytes []byte, mimePrefix string) ([]byte, string, error) {
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MIMEType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
					InlineDataSnake *struct {
						MIMEType string `json:"mime_type"`
						Data     string `json:"data"`
					} `json:"inline_data"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, "", fmt.Errorf("parse gemini media response: %w", err)
	}
	var textHint string
	for _, c := range parsed.Candidates {
		for _, p := range c.Content.Parts {
			if p.InlineData != nil && p.InlineData.Data != "" {
				mt := p.InlineData.MIMEType
				if mimePrefix == "" || strings.HasPrefix(strings.ToLower(mt), mimePrefix) {
					raw, err := decodeBase64Flexible(p.InlineData.Data)
					return raw, mt, err
				}
			}
			if p.InlineDataSnake != nil && p.InlineDataSnake.Data != "" {
				mt := p.InlineDataSnake.MIMEType
				if mimePrefix == "" || strings.HasPrefix(strings.ToLower(mt), mimePrefix) {
					raw, err := decodeBase64Flexible(p.InlineDataSnake.Data)
					return raw, mt, err
				}
			}
			if strings.TrimSpace(p.Text) != "" && textHint == "" {
				textHint = strings.TrimSpace(p.Text)
			}
		}
	}
	if textHint != "" {
		if len(textHint) > 160 {
			textHint = textHint[:160] + "…"
		}
		return nil, "", fmt.Errorf("模型未返回媒体数据（仅返回文本：%s）", textHint)
	}
	return nil, "", errors.New("模型未返回任何媒体数据")
}

func decodeBase64Flexible(s string) ([]byte, error) {
	clean := strings.TrimSpace(s)
	if idx := strings.Index(clean, ","); strings.HasPrefix(strings.ToLower(clean), "data:") && idx > 0 {
		clean = clean[idx+1:]
	}
	clean = strings.ReplaceAll(clean, "\n", "")
	clean = strings.ReplaceAll(clean, "\r", "")
	if raw, err := base64.StdEncoding.DecodeString(clean); err == nil {
		return raw, nil
	}
	return base64.RawStdEncoding.DecodeString(clean)
}

func fetchImageRef(ctx context.Context, cli *http.Client, ref string) ([]byte, string, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(strings.ToLower(ref), "data:") {
		semi := strings.Index(ref, ";")
		comma := strings.Index(ref, ",")
		if comma < 0 {
			return nil, "", errors.New("malformed data uri")
		}
		mt := ""
		if semi > 5 && semi < comma {
			mt = ref[5:semi]
		}
		raw, err := decodeBase64Flexible(ref[comma+1:])
		return raw, mt, err
	}
	u, err := url.Parse(ref)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, "", errors.New("unsupported image url scheme")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("download generated image HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxGeneratedImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) > maxGeneratedImageBytes {
		return nil, "", errors.New("downloaded generated image exceeds 16MB limit")
	}
	return raw, resp.Header.Get("Content-Type"), nil
}

func trimErrText(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 260 {
		return s[:260] + "…"
	}
	return s
}
