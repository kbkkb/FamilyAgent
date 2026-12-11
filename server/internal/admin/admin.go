package admin

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/backup"
	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/gemini"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
	"github.com/kbkkb/FamilyAgent/server/internal/updater"
	"github.com/kbkkb/FamilyAgent/server/internal/version"
)

//go:embed web/index.html web/styles.css web/app.js
var webFS embed.FS

type Server struct {
	cfg      *config.Config
	store    *db.Store
	auth     *auth.Manager
	quota    *quota.Guard
	cooldown *gemini.CooldownTracker
	orch     *gemini.Orchestrator
	upd      *updater.Manager
	envPath  string
}

func NewServer(cfg *config.Config, store *db.Store, authMgr *auth.Manager, q *quota.Guard, cooldown *gemini.CooldownTracker, envPath string) *Server {
	if cooldown == nil {
		cooldown = gemini.NewCooldownTracker()
	}
	return &Server{
		cfg:      cfg,
		store:    store,
		auth:     authMgr,
		quota:    q,
		cooldown: cooldown,
		envPath:  envPath,
	}
}

func (s *Server) SetOrchestrator(o *gemini.Orchestrator) {
	s.orch = o
}

func (s *Server) SetUpdater(u *updater.Manager) {
	s.upd = u
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	r.Get("/", s.handleIndex)
	r.Get("/assets/{file}", s.handleAsset)
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "familyagent-admin", "version": version.Version})
	})

	r.Route("/admin/api", func(r chi.Router) {
		r.Post("/login", s.handleLogin)
		r.Post("/logout", s.handleLogout)

		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAdminAuth)

			r.Get("/me", s.handleMe)
			r.Post("/password", s.handleChangePassword)
			r.Post("/totp/setup", s.handleTOTPSetup)
			r.Post("/totp/enable", s.handleTOTPEnable)
			r.Post("/totp/disable", s.handleTOTPDisable)

			r.Get("/dashboard", s.handleDashboard)
			r.Get("/usage", s.handleUsageReport)
			r.Get("/usage/export.csv", s.handleExportUsageCSV)

			// Multi-provider & multi-key priority failover management (chat / tts / image)
			r.Get("/providers", s.handleListProviders)
			r.Post("/providers", s.handleUpsertProvider)
			r.Post("/providers/reorder", s.handleReorderProviders)
			r.Post("/providers/fetch-models", s.handleFetchProviderModels)
			r.Post("/providers/test-draft", s.handleTestDraftProvider)
			r.Post("/providers/migrate-legacy-tts", s.handleMigrateLegacyTTS)
			r.Post("/providers/{id}/activate", s.handleActivateProvider)
			r.Post("/providers/{id}/toggle", s.handleToggleProvider)
			r.Post("/providers/{id}/clear-cooldown", s.handleClearProviderCooldown)
			r.Post("/providers/{id}/test", s.handleTestProvider)
			r.Delete("/providers/{id}", s.handleDeleteProvider)

			// Interactive TTS & image generation chain previews + generated archive viewing
			r.Post("/tts/preview", s.handleTTSPreview)
			r.Post("/image/preview", s.handleImagePreview)
			r.Get("/generated/{id}", s.handleGetGeneratedImage)

			// Global runtime settings, search keys, tool toggles & guardrails
			r.Get("/settings", s.handleGetSettings)
			r.Put("/settings", s.handlePutSettings)

			r.Get("/conversations", s.handleListConversations)
			r.Get("/conversations/{id}/messages", s.handleGetMessages)
			r.Post("/conversations/{id}/restore", s.handleRestoreConversation)
			r.Delete("/conversations/{id}", s.handleHardDeleteConversation)

			// Member habit & personal situation hub
			r.Get("/profiles", s.handleListProfiles)
			r.Put("/profiles/{userId}", s.handleUpdateProfile)
			r.Post("/profiles/{userId}/summarize", s.handleSummarizeProfile)

			r.Get("/users", s.handleListUsers)
			r.Post("/users/{id}/toggle", s.handleToggleUser)
			r.Patch("/users/{id}/permissions", s.handleUpdateUserPermissions)
			r.Delete("/users/{id}", s.handleDeleteUser)
			r.Post("/users/{id}/merge", s.handleMergeUser)

			r.Get("/devices", s.handleListDevices)
			r.Post("/devices/{id}/revoke", s.handleRevokeDevice)
			r.Delete("/devices/{id}", s.handleDeleteDevice)

			r.Get("/invites", s.handleListInvites)
			r.Post("/invites", s.handleCreateInvite)
			r.Delete("/invites/{code}", s.handleRevokeInvite)

			r.Get("/memories", s.handleListMemories)
			r.Post("/memories", s.handleUpsertMemory)
			r.Delete("/memories/{id}", s.handleDeleteMemory)

			r.Get("/trips", s.handleListTrips)
			r.Post("/trips", s.handleUpsertTrip)
			r.Delete("/trips/{id}", s.handleDeleteTrip)

			r.Post("/backup/export", s.handleExportBackup)

			// GitHub incremental update center (server self-update, rollback & Android APK cache)
			r.Get("/update/status", s.handleUpdateStatus)
			r.Put("/update/config", s.handleUpdateConfig)
			r.Post("/update/server/apply", s.handleApplyServerUpdate)
			r.Post("/update/server/rollback", s.handleRollbackServerUpdate)
			r.Post("/update/app/preload", s.handlePreloadAppAPK)
		})
	})

	return r
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "admin ui unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	file := chi.URLParam(r, "file")
	var contentType string
	switch file {
	case "styles.css":
		contentType = "text/css; charset=utf-8"
	case "app.js":
		contentType = "application/javascript; charset=utf-8"
	default:
		http.NotFound(w, r)
		return
	}
	raw, err := webFS.ReadFile("web/" + file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleGetGeneratedImage(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	full, mimeType, err := gemini.ResolveGeneratedImagePath(s.cfg.DataDir, p.FamilyID, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "image not found")
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, full)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	user, err := s.store.GetUserByUsername(r.Context(), strings.TrimSpace(req.Username))
	if err != nil || user.Role != "admin" || user.Disabled || !auth.VerifyPassword(user.PasswordHash, req.Password) {
		writeErr(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if user.TOTPEnabled {
		if !auth.VerifyTOTP(user.TOTPSecret, req.TOTPCode, time.Now()) {
			writeErr(w, http.StatusUnauthorized, "请输入正确的 6 位 2FA 动态验证码")
			return
		}
	}
	tok, exp, err := s.auth.IssueAdminToken(user)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "签发会话失败")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "fa_admin_token",
		Value:    tok,
		Path:     "/",
		Expires:  exp,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"username":     user.Username,
		"display_name": user.DisplayName,
		"totp_enabled": user.TOTPEnabled,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "fa_admin_token",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	u, err := s.store.GetUserByID(r.Context(), p.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":        u.ID,
		"family_id":      u.FamilyID,
		"username":       u.Username,
		"display_name":   u.DisplayName,
		"totp_enabled":   u.TOTPEnabled,
		"server_version": version.Version,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(strings.TrimSpace(req.NewPassword)) < 8 {
		writeErr(w, http.StatusBadRequest, "新密码长度至少 8 位")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), p.UserID)
	if err != nil || !auth.VerifyPassword(u.PasswordHash, req.OldPassword) {
		writeErr(w, http.StatusUnauthorized, "当前密码不正确")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := s.store.SQL.ExecContext(r.Context(), `UPDATE users SET password_hash = ? WHERE id = ?`, hash, u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	u, err := s.store.GetUserByID(r.Context(), p.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.UpdateAdminTOTP(r.Context(), u.ID, secret, false); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	otpURI := fmt.Sprintf("otpauth://totp/FamilyAgent:%s?secret=%s&issuer=FamilyAgent", url.PathEscape(u.Username), secret)
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "otpauth_uri": otpURI})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), p.UserID)
	if err != nil || u.TOTPSecret == "" {
		writeErr(w, http.StatusBadRequest, "请先点击生成 2FA 密钥")
		return
	}
	if !auth.VerifyTOTP(u.TOTPSecret, req.Code, time.Now()) {
		writeErr(w, http.StatusBadRequest, "验证码不正确，请核对手机验证器时间后重试")
		return
	}
	if err := s.store.UpdateAdminTOTP(r.Context(), u.ID, u.TOTPSecret, true); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totp_enabled": true})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	if err := s.store.UpdateAdminTOTP(r.Context(), p.UserID, "", false); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"totp_enabled": false})
}

// --- Multi-Provider Priority & Multi-Key Endpoints ---

type providerView struct {
	db.Provider
	HealthyKeys int                `json:"healthy_keys"`
	CoolingKeys int                `json:"cooling_keys"`
	KeyHealth   []gemini.KeyHealth `json:"key_health"`
}

func (s *Server) handleListProviders(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	var (
		items []db.Provider
		err   error
	)
	if kind != "" {
		items, err = s.store.ListProvidersByKind(r.Context(), kind)
	} else {
		items, err = s.store.ListProviders(r.Context())
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	views := make([]providerView, 0, len(items))
	for _, p := range items {
		hc, cc, details := s.cooldown.Inspect(p.ID, p.APIKeys, db.MaskSecret)
		if details == nil {
			details = []gemini.KeyHealth{}
		}
		views = append(views, providerView{
			Provider:    p,
			HealthyKeys: hc,
			CoolingKeys: cc,
			KeyHealth:   details,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": views})
}

func (s *Server) handleUpsertProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID                string                   `json:"id"`
		Kind              string                   `json:"kind"` // "chat" | "tts" | "image"
		Name              string                   `json:"name"`
		Protocol          string                   `json:"protocol"`
		BaseURL           string                   `json:"base_url"`
		APIKey            string                   `json:"api_key"`
		APIKeys           []string                 `json:"api_keys"`
		KeyMode           string                   `json:"key_mode"` // "preserve" (default if empty) | "append" | "replace"
		DefaultModel      string                   `json:"default_model"`
		Models            []string                 `json:"models"`
		ModelPrices       map[string]db.ModelPrice `json:"model_prices"`
		Extra             map[string]any           `json:"extra"`
		Priority          int                      `json:"priority"`
		InputPricePerM    float64                  `json:"input_price_per_m"`
		OutputPricePerM   float64                  `json:"output_price_per_m"`
		SupportsAudio     bool                     `json:"supports_audio"`
		SupportsVideo     bool                     `json:"supports_video"`
		SupportsWebSearch bool                     `json:"supports_web_search"`
		IsActive          bool                     `json:"is_active"`
		Enabled           *bool                    `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	// Build ordered models list
	models := make([]string, 0, len(req.Models)+1)
	for _, m := range req.Models {
		if sm := strings.TrimSpace(m); sm != "" {
			models = append(models, sm)
		}
	}
	if len(models) == 0 && strings.TrimSpace(req.DefaultModel) != "" {
		models = append(models, strings.TrimSpace(req.DefaultModel))
	}

	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BaseURL) == "" || len(models) == 0 {
		writeErr(w, http.StatusBadRequest, "名称、Base URL 和至少一个模型 ID 均为必填项")
		return
	}

	// Assemble multi-key pool
	var newKeys []string
	for _, k := range req.APIKeys {
		for _, line := range strings.Split(k, "\n") {
			if sk := strings.TrimSpace(line); sk != "" {
				newKeys = append(newKeys, sk)
			}
		}
	}
	if sk := strings.TrimSpace(req.APIKey); sk != "" {
		for _, line := range strings.Split(sk, "\n") {
			if lk := strings.TrimSpace(line); lk != "" {
				newKeys = append(newKeys, lk)
			}
		}
	}

	finalKeys := newKeys
	if strings.TrimSpace(req.ID) != "" {
		if prev, err := s.store.GetProviderByID(r.Context(), req.ID); err == nil {
			switch strings.ToLower(strings.TrimSpace(req.KeyMode)) {
			case "append":
				finalKeys = append(append([]string{}, prev.APIKeys...), newKeys...)
			case "replace":
				finalKeys = newKeys
			default:
				if len(newKeys) == 0 {
					finalKeys = prev.APIKeys
				}
			}
		}
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	p := &db.Provider{
		ID:                strings.TrimSpace(req.ID),
		Kind:              strings.TrimSpace(req.Kind),
		Name:              req.Name,
		Protocol:          req.Protocol,
		BaseURL:           req.BaseURL,
		APIKeys:           finalKeys,
		DefaultModel:      models[0],
		Models:            models,
		ModelPrices:       req.ModelPrices,
		Extra:             req.Extra,
		Priority:          req.Priority,
		InputPricePerM:    req.InputPricePerM,
		OutputPricePerM:   req.OutputPricePerM,
		SupportsAudio:     req.SupportsAudio,
		SupportsVideo:     req.SupportsVideo,
		SupportsWebSearch: req.SupportsWebSearch,
		IsActive:          req.IsActive,
		Enabled:           enabled,
	}
	if err := s.store.UpsertProvider(r.Context(), p); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleReorderProviders(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrderedIDs []string `json:"ordered_ids"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.OrderedIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "ordered_ids is required")
		return
	}
	if err := s.store.ReorderProviders(r.Context(), req.OrderedIDs); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reordered": true})
}

func (s *Server) handleToggleProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := s.store.SetProviderEnabled(r.Context(), id, req.Enabled); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleClearProviderCooldown(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := s.store.GetProviderByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "provider not found")
		return
	}
	s.cooldown.ClearProvider(p.ID, p.APIKeys)
	writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
}

func (s *Server) handleActivateProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.SetActiveProvider(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activated": true})
}

func (s *Server) handleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteProvider(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleTestProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := s.store.GetProviderByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "provider not found")
		return
	}
	var req struct {
		Model       string  `json:"model"`
		Text        string  `json:"text"`
		Voice       string  `json:"voice"`
		Speed       float64 `json:"speed"`
		Prompt      string  `json:"prompt"`
		Size        string  `json:"size"`
		AspectRatio string  `json:"aspect_ratio"`
	}
	_ = decodeJSON(r, &req)
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = p.DefaultModel
	}
	proxyURL := s.store.GetSettingString(r.Context(), "http_proxy_url", "")
	keys := s.cooldown.OrderedKeys(p.ID, p.APIKeys)
	var lastErr error
	var lastMs int64
	for idx, k := range keys {
		switch p.Kind {
		case db.ProviderKindTTS:
			txt := strings.TrimSpace(req.Text)
			if txt == "" {
				txt = "你好，这里是 FamilyAgent 语音合成通道测试。"
			}
			voice := strings.TrimSpace(req.Voice)
			if voice == "" {
				defV := "alloy"
				if p.Protocol == "gemini" {
					defV = "Kore"
				}
				voice = p.ExtraString("voice", defV)
			}
			format := p.ExtraString("response_format", "mp3")
			speed := req.Speed
			if speed < 0.25 || speed > 4.0 {
				speed = p.ExtraFloat("speed", 1.0)
			}
			res, callErr := gemini.SynthesizeSpeechSingle(r.Context(), p.Protocol, p.BaseURL, k, model, voice, format, speed, txt, proxyURL)
			if callErr == nil {
				s.cooldown.MarkHealthy(p.ID, k)
				chars := len([]rune(txt))
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":           true,
					"kind":         p.Kind,
					"latency_ms":   res.LatencyMS,
					"mime_type":    res.MIMEType,
					"audio_base64": base64.StdEncoding.EncodeToString(res.Audio),
					"key_index":    idx + 1,
					"model":        model,
					"voice":        voice,
					"cost_usd":     float64(chars) * p.EffectiveTTSPricePerMChars(model) / 1_000_000.0,
				})
				return
			}
			s.cooldown.MarkFailed(p.ID, k, callErr)
			lastErr = callErr
		case db.ProviderKindImage:
			prompt := strings.TrimSpace(req.Prompt)
			if prompt == "" {
				prompt = "A serene sunlit glass teacup on a wooden table, soft watercolor morning light, minimalist"
			}
			size := strings.TrimSpace(req.Size)
			if size == "" {
				size = p.ExtraString("default_size", "1024x1024")
			}
			ratio := strings.TrimSpace(req.AspectRatio)
			if ratio == "" {
				ratio = p.ExtraString("default_aspect_ratio", "")
			}
			res, callErr := gemini.GenerateImageSingle(r.Context(), p.Protocol, p.BaseURL, k, model, gemini.ImageGenRequest{
				Prompt:      prompt,
				Size:        size,
				Quality:     p.ExtraString("default_quality", ""),
				AspectRatio: ratio,
				APIMode:     p.ExtraString("api_mode", "auto"),
			}, proxyURL)
			if callErr == nil {
				s.cooldown.MarkHealthy(p.ID, k)
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":             true,
					"kind":           p.Kind,
					"latency_ms":     res.LatencyMS,
					"mime_type":      res.MIMEType,
					"image_base64":   base64.StdEncoding.EncodeToString(res.Bytes),
					"key_index":      idx + 1,
					"model":          model,
					"api_mode":       res.APIMode,
					"revised_prompt": res.RevisedPrompt,
					"cost_usd":       p.EffectiveImagePrice(model),
				})
				return
			}
			s.cooldown.MarkFailed(p.ID, k, callErr)
			lastErr = callErr
		default:
			reply, ms, callErr := gemini.TestProviderConnection(r.Context(), p.Protocol, p.BaseURL, k, model, proxyURL)
			lastMs = ms
			if callErr == nil {
				s.cooldown.MarkHealthy(p.ID, k)
				writeJSON(w, http.StatusOK, map[string]any{
					"ok":         true,
					"kind":       p.Kind,
					"latency_ms": ms,
					"reply":      reply,
					"key_index":  idx + 1,
					"model":      model,
				})
				return
			}
			s.cooldown.MarkFailed(p.ID, k, callErr)
			lastErr = callErr
		}
	}
	errMsg := "no api key available"
	if lastErr != nil {
		errMsg = lastErr.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": false, "latency_ms": lastMs, "error": errMsg})
}

func (s *Server) handleTestDraftProvider(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID           string         `json:"id"`
		Kind         string         `json:"kind"`
		Protocol     string         `json:"protocol"`
		BaseURL      string         `json:"base_url"`
		APIKey       string         `json:"api_key"`
		DefaultModel string         `json:"default_model"`
		Extra        map[string]any `json:"extra"`
		Text         string         `json:"text"`
		Prompt       string         `json:"prompt"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	apiKey := ""
	for _, line := range strings.Split(req.APIKey, "\n") {
		if sv := strings.TrimSpace(line); sv != "" {
			apiKey = sv
			break
		}
	}
	if apiKey == "" && strings.TrimSpace(req.ID) != "" {
		if prev, err := s.store.GetProviderByID(r.Context(), req.ID); err == nil {
			apiKey = prev.APIKey
		}
	}
	if strings.TrimSpace(req.BaseURL) == "" || strings.TrimSpace(req.DefaultModel) == "" {
		writeErr(w, http.StatusBadRequest, "请先填写 Base URL 和至少一个模型 ID")
		return
	}
	tmpProv := db.Provider{Protocol: req.Protocol, Extra: req.Extra}
	kind := db.NormalizeProviderKind(req.Kind)
	proxyURL := s.store.GetSettingString(r.Context(), "http_proxy_url", "")

	switch kind {
	case db.ProviderKindTTS:
		txt := strings.TrimSpace(req.Text)
		if txt == "" {
			txt = "你好，这是 FamilyAgent 语音试听测试。"
		}
		defV := "alloy"
		if req.Protocol == "gemini" {
			defV = "Kore"
		}
		voice := tmpProv.ExtraString("voice", defV)
		res, err := gemini.SynthesizeSpeechSingle(r.Context(), req.Protocol, req.BaseURL, apiKey, req.DefaultModel, voice, tmpProv.ExtraString("response_format", "mp3"), tmpProv.ExtraFloat("speed", 1.0), txt, proxyURL)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"kind":         kind,
			"latency_ms":   res.LatencyMS,
			"mime_type":    res.MIMEType,
			"audio_base64": base64.StdEncoding.EncodeToString(res.Audio),
			"voice":        voice,
			"model":        req.DefaultModel,
		})
	case db.ProviderKindImage:
		prompt := strings.TrimSpace(req.Prompt)
		if prompt == "" {
			prompt = "A cozy sunlit glass cup of jasmine tea on pale oak wood, soft pastel daylight, minimalist photography"
		}
		res, err := gemini.GenerateImageSingle(r.Context(), req.Protocol, req.BaseURL, apiKey, req.DefaultModel, gemini.ImageGenRequest{
			Prompt:      prompt,
			Size:        tmpProv.ExtraString("default_size", "1024x1024"),
			Quality:     tmpProv.ExtraString("default_quality", ""),
			AspectRatio: tmpProv.ExtraString("default_aspect_ratio", ""),
			APIMode:     tmpProv.ExtraString("api_mode", "auto"),
		}, proxyURL)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"kind":         kind,
			"latency_ms":   res.LatencyMS,
			"mime_type":    res.MIMEType,
			"image_base64": base64.StdEncoding.EncodeToString(res.Bytes),
			"api_mode":     res.APIMode,
			"model":        req.DefaultModel,
		})
	default:
		reply, ms, err := gemini.TestProviderConnection(r.Context(), req.Protocol, req.BaseURL, apiKey, req.DefaultModel, proxyURL)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "latency_ms": ms, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "kind": kind, "latency_ms": ms, "reply": reply})
	}
}

func (s *Server) handleTTSPreview(w http.ResponseWriter, r *http.Request) {
	var req gemini.TTSRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		req.Text = "你好，欢迎使用 FamilyAgent，今天天气温和舒适。"
	}
	res, err := gemini.SynthesizeSpeechChain(r.Context(), s.store, s.cooldown, req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if p := auth.PrincipalFromContext(r.Context()); p != nil && res.Model != "" {
		_ = s.store.RecordUsageDetail(r.Context(), db.UsageRecord{
			FamilyID:     p.FamilyID,
			UserID:       p.UserID,
			Kind:         "tts",
			ProviderName: res.Provider,
			Model:        res.Model,
			PromptTokens: res.Chars,
			EstimatedUSD: res.CostUSD,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"mime_type":    res.MIMEType,
		"audio_base64": base64.StdEncoding.EncodeToString(res.Audio),
		"provider":     res.Provider,
		"model":        res.Model,
		"voice":        res.Voice,
		"latency_ms":   res.LatencyMS,
		"cost_usd":     res.CostUSD,
		"chars":        res.Chars,
	})
}

func (s *Server) handleImagePreview(w http.ResponseWriter, r *http.Request) {
	var req gemini.ImageGenRequest
	defer r.Body.Close()
	if err := json.NewDecoder(io.LimitReader(r.Body, 24<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		writeErr(w, http.StatusBadRequest, "请输入画面描述或改图指令")
		return
	}
	res, err := gemini.GenerateImageChain(r.Context(), s.store, s.cooldown, req)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if p := auth.PrincipalFromContext(r.Context()); p != nil && res.Model != "" {
		_ = s.store.RecordUsageDetail(r.Context(), db.UsageRecord{
			FamilyID:     p.FamilyID,
			UserID:       p.UserID,
			Kind:         "image",
			ProviderName: res.Provider,
			Model:        res.Model,
			EstimatedUSD: res.CostUSD,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"mime_type":      res.MIMEType,
		"image_base64":   base64.StdEncoding.EncodeToString(res.Bytes),
		"provider":       res.Provider,
		"model":          res.Model,
		"api_mode":       res.APIMode,
		"edit_mode":      res.EditMode,
		"size":           res.Size,
		"latency_ms":     res.LatencyMS,
		"cost_usd":       res.CostUSD,
		"revised_prompt": res.RevisedPrompt,
	})
}

func (s *Server) handleMigrateLegacyTTS(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	baseURL := strings.TrimSpace(s.store.GetSettingString(ctx, "tts_base_url", ""))
	if baseURL == "" {
		writeErr(w, http.StatusBadRequest, "没有可迁移的旧版 TTS 配置")
		return
	}
	apiKey := strings.TrimSpace(s.store.GetSettingString(ctx, "tts_api_key", ""))
	model := strings.TrimSpace(s.store.GetSettingString(ctx, "tts_model", "tts-1"))
	voice := strings.TrimSpace(s.store.GetSettingString(ctx, "tts_voice", "alloy"))
	var keys []string
	if apiKey != "" {
		keys = []string{apiKey}
	}
	prov := &db.Provider{
		Kind:         db.ProviderKindTTS,
		Name:         "已迁移云端 TTS",
		Protocol:     "openai",
		BaseURL:      baseURL,
		APIKeys:      keys,
		DefaultModel: model,
		Models:       []string{model},
		Extra: map[string]any{
			"voice":           voice,
			"response_format": "mp3",
			"speed":           1.0,
		},
		IsActive: true,
		Enabled:  true,
	}
	if err := s.store.UpsertProvider(ctx, prov); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.SetSetting(ctx, "tts_provider", "system")
	writeJSON(w, http.StatusOK, map[string]any{"migrated": true, "provider": prov})
}

func (s *Server) handleFetchProviderModels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID       string `json:"id"`
		Protocol string `json:"protocol"`
		BaseURL  string `json:"base_url"`
		APIKey   string `json:"api_key"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	apiKey := ""
	for _, line := range strings.Split(req.APIKey, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			apiKey = s
			break
		}
	}
	if apiKey == "" && strings.TrimSpace(req.ID) != "" {
		if prev, err := s.store.GetProviderByID(r.Context(), req.ID); err == nil {
			apiKey = prev.APIKey
		}
	}
	if strings.TrimSpace(req.BaseURL) == "" {
		writeErr(w, http.StatusBadRequest, "请先填写 Base URL")
		return
	}
	proxyURL := s.store.GetSettingString(r.Context(), "http_proxy_url", "")
	models, err := gemini.FetchProviderModels(r.Context(), req.Protocol, req.BaseURL, apiKey, proxyURL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "拉取模型失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "count": len(models)})
}

// --- Dashboard & Global Settings ---

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	ctx := r.Context()

	bst, err := s.quota.CheckBudget(ctx, p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now().UTC()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	byMember, err := s.store.GetUsageByMemberSince(ctx, p.FamilyID, startOfMonth)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	daily, err := s.store.GetDailyUsage(ctx, p.FamilyID, 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	users, _ := s.store.ListUsersByFamily(ctx, p.FamilyID)
	devices, _ := s.store.ListDevicesByFamily(ctx, p.FamilyID)
	activeDevices := 0
	for _, d := range devices {
		if d.RevokedAt == nil {
			activeDevices++
		}
	}

	activeProvName := "未配置供应商"
	activeModel := "请前往【供应商与Key】添加"
	hasProvider := false
	if prov, err := s.store.GetActiveProvider(ctx); err == nil {
		activeProvName = prov.Name + " (" + prov.Protocol + ")"
		activeModel = prov.DefaultModel
		hasProvider = true
	}

	channelInfo := func(kind string) map[string]any {
		list, _ := s.store.ListEnabledProvidersByKind(ctx, kind)
		if len(list) > 0 {
			return map[string]any{
				"enabled":         true,
				"count":           len(list),
				"active_provider": list[0].Name,
				"active_model":    list[0].DefaultModel,
			}
		}
		return map[string]any{
			"enabled":         false,
			"count":           0,
			"active_provider": "",
			"active_model":    "",
		}
	}
	ttsInfo := channelInfo(db.ProviderKindTTS)
	if en, _ := ttsInfo["enabled"].(bool); !en && gemini.IsCloudTTSEnabled(ctx, s.store) {
		ttsInfo["enabled"] = true
		ttsInfo["legacy"] = true
		ttsInfo["active_provider"] = "旧版单点配置"
		ttsInfo["active_model"] = s.store.GetSettingString(ctx, "tts_model", "tts-1")
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"budget":          bst,
		"has_provider":    hasProvider,
		"active_provider": activeProvName,
		"active_model":    activeModel,
		"channels": map[string]any{
			"chat":  channelInfo(db.ProviderKindChat),
			"tts":   ttsInfo,
			"image": channelInfo(db.ProviderKindImage),
		},
		"member_count":    len(users),
		"active_devices":  activeDevices,
		"usage_by_member": byMember,
		"daily_usage_30d": daily,
	})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	writeJSON(w, http.StatusOK, map[string]any{
		"system_prompt":                 s.store.GetSettingString(ctx, "system_prompt", gemini.DefaultSystemPrompt),
		"voice_call_prompt":             s.store.GetSettingString(ctx, "voice_call_prompt", gemini.DefaultVoiceCallPrompt),
		"default_system_prompt":         gemini.DefaultSystemPrompt,
		"default_voice_call_prompt":     gemini.DefaultVoiceCallPrompt,
		"history_window":                s.store.GetSettingInt(ctx, "history_window", 12),
		"max_video_seconds":             s.store.GetSettingInt(ctx, "max_video_seconds", s.cfg.MaxVideoSeconds),
		"daily_budget_soft_usd":         s.store.GetSettingFloat(ctx, "daily_budget_soft_usd", s.cfg.DailyBudgetSoftUSD),
		"daily_budget_hard_usd":         s.store.GetSettingFloat(ctx, "daily_budget_hard_usd", s.cfg.DailyBudgetHardUSD),
		"monthly_budget_soft_usd":       s.store.GetSettingFloat(ctx, "monthly_budget_soft_usd", s.cfg.MonthlyBudgetSoftUSD),
		"monthly_budget_hard_usd":       s.store.GetSettingFloat(ctx, "monthly_budget_hard_usd", s.cfg.MonthlyBudgetHardUSD),
		"tool_weather_enabled":          s.store.GetSettingBool(ctx, "tool_weather_enabled", true),
		"tool_fx_rate_enabled":          s.store.GetSettingBool(ctx, "tool_fx_rate_enabled", true),
		"tool_web_search_enabled":       s.store.GetSettingBool(ctx, "tool_web_search_enabled", true),
		"tool_webpage_reader_enabled":   s.store.GetSettingBool(ctx, "tool_webpage_reader_enabled", true),
		"tool_memory_auto_save_enabled": s.store.GetSettingBool(ctx, "tool_memory_auto_save_enabled", true),
		"tool_image_gen_enabled":        s.store.GetSettingBool(ctx, "tool_image_gen_enabled", true),
		"tool_cn_12306_client_enabled":  s.store.GetSettingBool(ctx, "tool_cn_12306_client_enabled", true),
		"tool_cn_transit_enabled":       s.store.GetSettingBool(ctx, "tool_cn_transit_enabled", false),
		"tool_bus_dashboard_enabled":    s.store.GetSettingBool(ctx, "tool_bus_dashboard_enabled", true),
		"has_legacy_tts":                strings.EqualFold(s.store.GetSettingString(ctx, "tts_provider", "system"), "openai_compat") && strings.TrimSpace(s.store.GetSettingString(ctx, "tts_base_url", "")) != "",
		"has_tavily_key":                s.store.GetSettingString(ctx, "search_tavily_api_key", "") != "",
		"has_brave_key":                 s.store.GetSettingString(ctx, "search_brave_api_key", "") != "",
		"search_searxng_url":            s.store.GetSettingString(ctx, "search_searxng_url", ""),
		"http_proxy_url":                s.store.GetSettingString(ctx, "http_proxy_url", ""),
		"has_amap_web_api_key":          s.store.GetSettingString(ctx, "amap_web_api_key", s.cfg.AmapWebAPIKey) != "",
		"transit_default_city":          s.store.GetSettingString(ctx, "transit_default_city", ""),
		"transit_realtime_api_url":      s.store.GetSettingString(ctx, "transit_realtime_api_url", ""),
		"has_transit_realtime_api_key":  s.store.GetSettingString(ctx, "transit_realtime_api_key", "") != "",
		"tts_provider":                  s.store.GetSettingString(ctx, "tts_provider", "system"),
		"tts_base_url":                  s.store.GetSettingString(ctx, "tts_base_url", ""),
		"has_tts_api_key":               s.store.GetSettingString(ctx, "tts_api_key", "") != "",
		"tts_model":                     s.store.GetSettingString(ctx, "tts_model", "tts-1"),
		"tts_voice":                     s.store.GetSettingString(ctx, "tts_voice", "alloy"),
		"profile_auto_summary_enabled":  s.store.GetSettingBool(ctx, "profile_auto_summary_enabled", true),
		"profile_summary_interval_msgs": s.store.GetSettingInt(ctx, "profile_summary_interval_msgs", 6),
		"public_app_url":                s.store.GetSettingString(ctx, "public_app_url", ""),
	})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req map[string]any
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	allowed := map[string]bool{
		"system_prompt":                true,
		"voice_call_prompt":            true,
		"history_window":               true,
		"max_video_seconds":            true,
		"daily_budget_soft_usd":        true,
		"daily_budget_hard_usd":        true,
		"monthly_budget_soft_usd":      true,
		"monthly_budget_hard_usd":      true,
		"tool_weather_enabled":          true,
		"tool_fx_rate_enabled":          true,
		"tool_web_search_enabled":       true,
		"tool_webpage_reader_enabled":   true,
		"tool_memory_auto_save_enabled": true,
		"tool_image_gen_enabled":        true,
		"tool_cn_12306_client_enabled":  true,
		"tool_cn_transit_enabled":       true,
		"tool_bus_dashboard_enabled":    true,
		"search_tavily_api_key":         true,
		"search_brave_api_key":          true,
		"search_searxng_url":            true,
		"http_proxy_url":                true,
		"amap_web_api_key":              true,
		"transit_default_city":          true,
		"transit_realtime_api_url":      true,
		"transit_realtime_api_key":      true,
		"tts_provider":                  true,
		"tts_base_url":                  true,
		"tts_api_key":                   true,
		"tts_model":                     true,
		"tts_voice":                     true,
		"profile_auto_summary_enabled":  true,
		"profile_summary_interval_msgs": true,
		"public_app_url":                true,
	}

	secretKeys := map[string]bool{
		"search_tavily_api_key":    true,
		"search_brave_api_key":     true,
		"amap_web_api_key":         true,
		"tts_api_key":              true,
		"transit_realtime_api_key": true,
	}

	for k, v := range req {
		if !allowed[k] {
			continue
		}
		strVal := strings.TrimSpace(fmt.Sprintf("%v", v))
		if secretKeys[k] && strVal == "" {
			continue
		}
		if err := s.store.SetSetting(ctx, k, strVal); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true})
}

// --- Records, Users, Devices, Invites, Memories, Trips, Backup ---

func (s *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	userID := r.URL.Query().Get("user_id")
	keyword := r.URL.Query().Get("q")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.AdminListConversations(r.Context(), p.FamilyID, userID, keyword, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.AdminConversationView{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetMessages(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	msgs, err := s.store.ListMessages(r.Context(), id, 500)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if msgs == nil {
		msgs = []db.Message{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": msgs})
}

func (s *Server) handleRestoreConversation(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := s.store.AdminRestoreConversationForUser(r.Context(), id, p.FamilyID); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"restored": true})
}

func (s *Server) handleHardDeleteConversation(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	candidateImgs, _ := s.store.ListGeneratedImageIDsByConversation(r.Context(), id, p.FamilyID)
	if err := s.store.AdminHardDeleteConversation(r.Context(), id, p.FamilyID); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if len(candidateImgs) > 0 {
		if orphans, err := s.store.FilterUnreferencedGeneratedImageIDs(r.Context(), p.FamilyID, candidateImgs); err == nil && len(orphans) > 0 {
			gemini.DeleteGeneratedImages(s.cfg.DataDir, p.FamilyID, orphans)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	ctx := r.Context()
	items, err := s.store.ListFamilyMemberProfiles(ctx, p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.MemberProfile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":                         items,
		"profile_auto_summary_enabled":  s.store.GetSettingBool(ctx, "profile_auto_summary_enabled", true),
		"profile_summary_interval_msgs": s.store.GetSettingInt(ctx, "profile_summary_interval_msgs", 6),
		"public_app_url":                s.store.GetSettingString(ctx, "public_app_url", ""),
	})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	targetUID := chi.URLParam(r, "userId")
	u, err := s.store.GetUserByID(r.Context(), targetUID)
	if err != nil || u.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "未找到该家庭成员")
		return
	}
	var req struct {
		Summary     string `json:"summary"`
		ManualNotes string `json:"manual_notes"`
		AutoInject  bool   `json:"auto_inject"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := s.store.UpdateMemberProfileManual(r.Context(), u.ID, p.FamilyID, req.Summary, req.ManualNotes, req.AutoInject); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleSummarizeProfile(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	targetUID := chi.URLParam(r, "userId")
	u, err := s.store.GetUserByID(r.Context(), targetUID)
	if err != nil || u.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "未找到该家庭成员")
		return
	}
	if s.orch == nil {
		writeErr(w, http.StatusServiceUnavailable, "AI 总结引擎尚未初始化")
		return
	}
	prof, err := s.orch.SummarizeMemberProfile(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, prof)
}

// --- GitHub Auto / Incremental Update Center ---

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.URL.Query().Get("progress_only") == "1" {
		prog := updater.DownloadProgress{State: "idle"}
		if s.upd != nil {
			prog = s.upd.Progress()
		}
		writeJSON(w, http.StatusOK, map[string]any{"progress": prog})
		return
	}
	force := r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"
	resp := map[string]any{
		"current_server_version": version.Version,
		"current_commit":         version.Commit,
		"current_build_time":     version.BuildTime,
		"os":                     runtime.GOOS,
		"arch":                   runtime.GOARCH,
		"repo":                   s.store.GetSettingString(ctx, updater.SettingGitHubRepo, version.DefaultGitHubRepo),
		"mirror_prefix":          s.store.GetSettingString(ctx, updater.SettingMirrorPrefix, ""),
		"auto_check_enabled":     s.store.GetSettingBool(ctx, updater.SettingAutoCheck, true),
		"has_rollback_backup":    false,
		"progress":               updater.DownloadProgress{State: "idle"},
	}
	if s.upd != nil {
		resp["repo"] = s.upd.Repo(ctx)
		resp["mirror_prefix"] = s.upd.MirrorPrefix(ctx)
		resp["has_rollback_backup"] = s.upd.HasRollbackBackup()
		resp["progress"] = s.upd.Progress()
		info, err := s.upd.CheckLatest(ctx, force)
		if err != nil {
			resp["check_error"] = err.Error()
		} else {
			resp["release"] = info
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo             string `json:"repo"`
		MirrorPrefix     string `json:"mirror_prefix"`
		AutoCheckEnabled bool   `json:"auto_check_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	repo := strings.TrimSpace(req.Repo)
	repo = strings.TrimPrefix(repo, "https://github.com/")
	repo = strings.TrimPrefix(repo, "http://github.com/")
	repo = strings.Trim(repo, "/")
	if repo == "" || !strings.Contains(repo, "/") {
		writeErr(w, http.StatusBadRequest, "仓库格式应为 owner/repo（例如 kbkkb/FamilyAgent）")
		return
	}
	_ = s.store.SetSetting(r.Context(), updater.SettingGitHubRepo, repo)
	_ = s.store.SetSetting(r.Context(), updater.SettingMirrorPrefix, strings.TrimSpace(req.MirrorPrefix))
	_ = s.store.SetSetting(r.Context(), updater.SettingAutoCheck, strconv.FormatBool(req.AutoCheckEnabled))
	writeJSON(w, http.StatusOK, map[string]any{"saved": true, "repo": repo})
}

func (s *Server) handleApplyServerUpdate(w http.ResponseWriter, r *http.Request) {
	if s.upd == nil {
		writeErr(w, http.StatusServiceUnavailable, "更新引擎未启用")
		return
	}
	info, err := s.upd.ApplyServerUpdate(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"updated":    true,
		"restarting": true,
		"new_tag":    info.LatestTag,
		"message":    fmt.Sprintf("已校验并替换至 %s，服务端正在优雅重启…", info.LatestTag),
	})
	s.upd.TriggerRestart()
}

func (s *Server) handleRollbackServerUpdate(w http.ResponseWriter, r *http.Request) {
	if s.upd == nil {
		writeErr(w, http.StatusServiceUnavailable, "更新引擎未启用")
		return
	}
	if err := s.upd.RollbackServerUpdate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rolled_back": true,
		"restarting":  true,
		"message":     "已切换回上一版本备份，服务端正在重启…",
	})
	s.upd.TriggerRestart()
}

func (s *Server) handlePreloadAppAPK(w http.ResponseWriter, r *http.Request) {
	if s.upd == nil {
		writeErr(w, http.StatusServiceUnavailable, "更新引擎未启用")
		return
	}
	apkPath, info, err := s.upd.EnsureAppAPK(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cached":      true,
		"latest_tag":  info.LatestTag,
		"apk_path":    filepath.Base(apkPath),
		"apk_size":    info.AppAsset.Size,
		"apk_sha256":  info.AppAsset.SHA256,
	})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	items, err := s.store.ListUsersByFamily(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleToggleUser(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if id == p.UserID {
		writeErr(w, http.StatusBadRequest, "不能禁用当前管理员自己")
		return
	}
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil || target.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "未找到该成员")
		return
	}
	if target.Role == "admin" && !target.Disabled && req.Disabled {
		if cnt, err := s.store.CountActiveAdmins(r.Context(), p.FamilyID); err == nil && cnt <= 1 {
			writeErr(w, http.StatusBadRequest, "至少需要保留一位可用管理员")
			return
		}
	}
	if err := s.store.SetUserDisabled(r.Context(), id, req.Disabled); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleUpdateUserPermissions(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if id == p.UserID {
		writeErr(w, http.StatusBadRequest, "不能修改当前登录管理员自己的角色或状态")
		return
	}
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil || target.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "未找到该成员")
		return
	}
	var req struct {
		Role          *string `json:"role"`
		CanInvite     *bool   `json:"can_invite"`
		CanEditFamily *bool   `json:"can_edit_family"`
		Disabled      *bool   `json:"disabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	nextRole := target.Role
	if req.Role != nil {
		nextRole = strings.ToLower(strings.TrimSpace(*req.Role))
	}
	nextCanInvite := target.CanInvite
	if req.CanInvite != nil {
		nextCanInvite = *req.CanInvite
	}
	nextCanEdit := target.CanEditFamily
	if req.CanEditFamily != nil {
		nextCanEdit = *req.CanEditFamily
	}
	nextDisabled := target.Disabled
	if req.Disabled != nil {
		nextDisabled = *req.Disabled
	}
	if target.Role == "admin" && !target.Disabled && (nextRole != "admin" || nextDisabled) {
		if cnt, err := s.store.CountActiveAdmins(r.Context(), p.FamilyID); err == nil && cnt <= 1 {
			writeErr(w, http.StatusBadRequest, "至少需要保留一位可用管理员")
			return
		}
	}
	updated, err := s.store.UpdateUserPermissions(r.Context(), p.FamilyID, id, nextRole, nextCanInvite, nextCanEdit, nextDisabled)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	items, err := s.store.ListDevicesByFamily(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.Device{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := s.store.RevokeDeviceInFamily(r.Context(), p.FamilyID, id); err != nil {
		writeErr(w, http.StatusBadRequest, "设备不存在或已吊销")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteDeviceInFamily(r.Context(), p.FamilyID, id); err != nil {
		writeErr(w, http.StatusNotFound, "设备不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == p.UserID {
		writeErr(w, http.StatusBadRequest, "不能删除当前登录管理员自己")
		return
	}
	target, err := s.store.GetUserByID(r.Context(), id)
	if err != nil || target.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "未找到该成员")
		return
	}
	if target.IsPrimaryAdmin {
		writeErr(w, http.StatusForbidden, "初始主管理员账号受保护，不能删除")
		return
	}
	if target.Role == "admin" && !target.Disabled {
		if cnt, err := s.store.CountActiveAdmins(r.Context(), p.FamilyID); err == nil && cnt <= 1 {
			writeErr(w, http.StatusBadRequest, "至少需要保留一位可用管理员")
			return
		}
	}
	candidateImgs, _ := s.store.ListGeneratedImageIDsByUser(r.Context(), p.FamilyID, id)
	if err := s.store.DeleteUserInFamily(r.Context(), p.FamilyID, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(candidateImgs) > 0 {
		if orphans, err := s.store.FilterUnreferencedGeneratedImageIDs(r.Context(), p.FamilyID, candidateImgs); err == nil && len(orphans) > 0 {
			gemini.DeleteGeneratedImages(s.cfg.DataDir, p.FamilyID, orphans)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleMergeUser(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	sourceID := strings.TrimSpace(chi.URLParam(r, "id"))
	var req struct {
		TargetUserID string `json:"target_user_id"`
		DeleteSource bool   `json:"delete_source"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	targetID := strings.TrimSpace(req.TargetUserID)
	if sourceID == "" || targetID == "" || sourceID == targetID {
		writeErr(w, http.StatusBadRequest, "请选择不同的目标成员")
		return
	}
	src, err := s.store.GetUserByID(r.Context(), sourceID)
	if err != nil || src.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "源成员不存在")
		return
	}
	dst, err := s.store.GetUserByID(r.Context(), targetID)
	if err != nil || dst.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "目标成员不存在")
		return
	}
	if req.DeleteSource {
		if sourceID == p.UserID {
			writeErr(w, http.StatusBadRequest, "不能在合并后删除当前登录管理员自己")
			return
		}
		if src.IsPrimaryAdmin {
			writeErr(w, http.StatusForbidden, "初始主管理员账号受保护，不能删除（可仅迁移数据）")
			return
		}
		if src.Role == "admin" && !src.Disabled {
			if cnt, err := s.store.CountActiveAdmins(r.Context(), p.FamilyID); err == nil && cnt <= 1 {
				writeErr(w, http.StatusBadRequest, "至少需要保留一位可用管理员")
				return
			}
		}
	}
	res, err := s.store.MergeUserData(r.Context(), p.FamilyID, sourceID, targetID, req.DeleteSource)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListInvites(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	items, err := s.store.ListInviteCodes(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.InviteCode{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		DisplayNameHint string `json:"display_name_hint"`
		Role            string `json:"role"`
		TargetUserID    string `json:"target_user_id"`
		TTLMinutes      int    `json:"ttl_minutes"`
	}
	_ = decodeJSON(r, &req)
	if req.TTLMinutes <= 0 || req.TTLMinutes > 1440 {
		req.TTLMinutes = 10
	}
	inv, err := s.store.CreateInviteCodeForUser(r.Context(), p.FamilyID, req.DisplayNameHint, req.Role, p.UserID, req.TargetUserID, time.Duration(req.TTLMinutes)*time.Minute)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	code := chi.URLParam(r, "code")
	if err := s.store.RevokeInviteCode(r.Context(), p.FamilyID, code, ""); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) handleListMemories(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	items, err := s.store.ListSharedMemories(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.SharedMemory{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUpsertMemory(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var m db.SharedMemory
	if err := decodeJSON(r, &m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	m.FamilyID = p.FamilyID
	m.UpdatedBy = p.DisplayName
	if err := s.store.UpsertSharedMemory(r.Context(), &m); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteMemory(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	if err := s.store.DeleteSharedMemory(r.Context(), p.FamilyID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListTrips(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	items, err := s.store.ListSharedTrips(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.SharedTrip{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUpsertTrip(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var t db.SharedTrip
	if err := decodeJSON(r, &t); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	t.FamilyID = p.FamilyID
	t.CreatedBy = p.DisplayName
	if err := s.store.UpsertSharedTrip(r.Context(), &t); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleDeleteTrip(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	if err := s.store.DeleteSharedTrip(r.Context(), p.FamilyID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleExportBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Passphrase string `json:"passphrase"`
		IncludeEnv bool   `json:"include_env"`
	}
	_ = decodeJSON(r, &req)
	pass := strings.TrimSpace(req.Passphrase)
	if pass == "" {
		pass = s.cfg.BackupDefaultPassphrase
	}
	extra := map[string]string{
		"certs/ca.crt": filepath.Join(filepath.Dir(s.cfg.DataDir), "certs", "ca.crt"),
		"certs/ca.key": filepath.Join(filepath.Dir(s.cfg.DataDir), "certs", "ca.key"),
	}
	for k, v := range backup.CollectGeneratedImages(s.cfg.DataDir) {
		extra[k] = v
	}
	if req.IncludeEnv && s.envPath != "" {
		extra["config/.env"] = s.envPath
	}
	data, filename, err := backup.ExportBundle(r.Context(), s.store, pass, extra)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) parseAdminUsageFilter(r *http.Request, familyID string, defaultLimit, maxLimit int) db.UsageQueryFilter {
	q := r.URL.Query()
	tzOffset, _ := strconv.Atoi(strings.TrimSpace(q.Get("tz_offset_min")))
	if tzOffset < -720 || tzOffset > 840 {
		tzOffset = 0
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	offset, _ := strconv.Atoi(strings.TrimSpace(q.Get("offset")))
	if offset < 0 {
		offset = 0
	}
	fromUTC, toUTC := db.ParseUsageDateRange(q.Get("from"), q.Get("to"), tzOffset)
	return db.UsageQueryFilter{
		FamilyID:    familyID,
		UserID:      strings.TrimSpace(q.Get("user_id")),
		Model:       strings.TrimSpace(q.Get("model")),
		Kind:        strings.TrimSpace(q.Get("kind")),
		Keyword:     strings.TrimSpace(q.Get("q")),
		FromUTC:     fromUTC,
		ToUTC:       toUTC,
		TZOffsetMin: tzOffset,
		Limit:       limit,
		Offset:      offset,
	}
}

func (s *Server) handleUsageReport(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	filter := s.parseAdminUsageFilter(r, p.FamilyID, 50, 200)
	report, err := s.store.QueryUsageReport(r.Context(), filter)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	users, _ := s.store.ListUsersByFamily(r.Context(), p.FamilyID)
	if users == nil {
		users = []db.User{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totals":           report.Totals,
		"by_model":         report.ByModel,
		"by_user":          report.ByUser,
		"by_day":           report.ByDay,
		"available_models": report.AvailableModels,
		"items":            report.Items,
		"total_count":      report.TotalCount,
		"limit":            report.Limit,
		"offset":           report.Offset,
		"users":            users,
	})
}

func (s *Server) handleExportUsageCSV(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	filter := s.parseAdminUsageFilter(r, p.FamilyID, 10000, 10000)
	filter.Offset = 0
	report, err := s.store.QueryUsageReport(r.Context(), filter)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	loc := time.FixedZone("client", filter.TZOffsetMin*60)
	var buf bytes.Buffer
	// UTF-8 BOM so Excel opens Chinese characters cleanly without garbling.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"时间", "使用者", "类型", "通道", "模型", "输入Tokens/字符", "输出Tokens", "估算费用(USD)", "所属会话"})
	kindLabel := func(k string) string {
		switch k {
		case "image":
			return "图像生成"
		case "tts":
			return "语音合成"
		case "profile":
			return "画像总结"
		default:
			return "对话"
		}
	}
	for _, it := range report.Items {
		ts := it.CreatedAt
		if parsed, err := time.Parse(time.RFC3339, it.CreatedAt); err == nil {
			ts = parsed.In(loc).Format("2006-01-02 15:04:05")
		}
		_ = cw.Write([]string{
			ts,
			it.UserDisplayName,
			kindLabel(it.Kind),
			it.ProviderName,
			it.Model,
			strconv.Itoa(it.PromptTokens),
			strconv.Itoa(it.OutputTokens),
			fmt.Sprintf("%.6f", it.EstimatedUSD),
			it.ConversationTitle,
		})
	}
	cw.Flush()
	fname := fmt.Sprintf("familyagent-usage-%s.csv", time.Now().In(loc).Format("20060102-1504"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
