package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/gemini"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
	"github.com/kbkkb/FamilyAgent/server/internal/tools"
	"github.com/kbkkb/FamilyAgent/server/internal/transit"
	"github.com/kbkkb/FamilyAgent/server/internal/updater"
	"github.com/kbkkb/FamilyAgent/server/internal/version"
)

type Server struct {
	cfg      *config.Config
	store    *db.Store
	auth     *auth.Manager
	quota    *quota.Guard
	registry *tools.Registry
	orch     *gemini.Orchestrator
	upd      *updater.Manager
	transit  *transit.Service
}

func NewServer(cfg *config.Config, store *db.Store, authMgr *auth.Manager, q *quota.Guard, reg *tools.Registry, orch *gemini.Orchestrator) *Server {
	ts := transit.NewService(store, cfg)
	if reg != nil {
		reg.SetTransitService(ts)
	}
	return &Server{
		cfg:      cfg,
		store:    store,
		auth:     authMgr,
		quota:    q,
		registry: reg,
		orch:     orch,
		transit:  ts,
	}
}

func (s *Server) SetUpdater(u *updater.Manager) {
	s.upd = u
}

func (s *Server) SetTransitService(ts *transit.Service) {
	s.transit = ts
	if s.registry != nil {
		s.registry.SetTransitService(ts)
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "familyagent-server", "version": version.Version})
	})

	r.Route("/api/v1", func(r chi.Router) {
		// Public pairing endpoints (closed registration: valid one-time invite required)
		r.Post("/auth/redeem", s.handleRedeemInvite)
		r.Post("/auth/refresh", s.handleRefresh)

		// Protected App APIs
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAppAuth)

			r.Get("/me", s.handleMe)
			r.Patch("/me", s.handleUpdateMe)
			r.Post("/auth/logout", s.handleLogout)

			// App OTA incremental update relay (cached once on server, Range-resumable for all family phones)
			r.Get("/app/update-check", s.handleAppUpdateCheck)
			r.Get("/app/update-apk", s.handleAppUpdateAPK)

			// Proactive trip + weather reminders, Cloud TTS failover proxy & generated image assets
			r.Get("/reminders/upcoming", s.handleUpcomingReminders)
			r.Get("/usage", s.handleAppUsageReport)
			r.Post("/tts", s.handleCloudTTS)
			r.Get("/generated/{id}", s.handleGetGeneratedImage)

			r.Get("/conversations", s.handleListConversations)
			r.Post("/conversations", s.handleCreateConversation)
			r.Patch("/conversations/{id}", s.handleUpdateConversation)
			r.Delete("/conversations/{id}", s.handleDeleteConversation)
			r.Get("/conversations/{id}/messages", s.handleListMessages)

			r.Post("/chat/stream", s.handleChatStream)
			r.Post("/chat/tool-result", s.handleClientToolResult)

			r.Get("/family/memories", s.handleListMemories)
			r.Post("/family/memories", s.handleUpsertMemory)
			r.Delete("/family/memories/{id}", s.handleDeleteMemory)

			r.Get("/family/trips", s.handleListTrips)
			r.Post("/family/trips", s.handleUpsertTrip)
			r.Delete("/family/trips/{id}", s.handleDeleteTrip)

			// Mobile Invite Issuance (admin OR delegated member with can_invite=true)
			r.Group(func(r chi.Router) {
				r.Use(s.auth.RequireAppCanInvite)
				r.Get("/family/invites", s.handleAppListInvites)
				r.Post("/family/invites", s.handleAppCreateInvite)
				r.Delete("/family/invites/{code}", s.handleAppRevokeInvite)
			})

			// Mobile Family Member Permissions & Device Control (strictly admin only)
			r.Group(func(r chi.Router) {
				r.Use(s.auth.RequireAppAdmin)
				r.Get("/family/members", s.handleAppListMembers)
				r.Patch("/family/members/{id}", s.handleAppUpdateMemberPermissions)
				r.Delete("/family/members/{id}", s.handleAppDeleteMember)
				r.Get("/family/devices", s.handleAppListDevices)
				r.Post("/family/devices/{id}/revoke", s.handleAppRevokeDevice)
				r.Delete("/family/devices/{id}", s.handleAppDeleteDevice)
			})

			// Dedicated Bus Dashboard (HK KMB/Citybus live ETA + Mainland Amap/OSM/Custom pluggable engine)
			r.Get("/transit/nearby", s.handleTransitNearby)
			r.Get("/transit/stop-arrivals", s.handleTransitStopArrivals)
			r.Get("/transit/search", s.handleTransitSearch)
			r.Get("/transit/route-detail", s.handleTransitRouteDetail)
			r.Get("/transit/favorites", s.handleListTransitFavorites)
			r.Post("/transit/favorites", s.handleUpsertTransitFavorite)
			r.Delete("/transit/favorites/{id}", s.handleDeleteTransitFavorite)
		})
	})

	return r
}

// --- Auth Handlers ---

func (s *Server) handleRedeemInvite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InviteCode        string `json:"invite_code"`
		DisplayName       string `json:"display_name"`
		DeviceName        string `json:"device_name"`
		DeviceFingerprint string `json:"device_fingerprint"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(req.InviteCode) == "" {
		writeErr(w, http.StatusBadRequest, "invite_code is required")
		return
	}

	refreshPlain, refreshHash, err := auth.GenerateRefreshToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to generate credentials")
		return
	}
	ip := auth.RealIP(r, s.cfg)
	user, dev, err := s.store.RedeemInvite(r.Context(), req.InviteCode, req.DisplayName, req.DeviceName, req.DeviceFingerprint, refreshHash, ip)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, err.Error())
		return
	}
	accessTok, exp, err := s.auth.IssueAppAccessToken(user, dev.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "failed to sign token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessTok,
		"expires_at":    exp,
		"refresh_token": refreshPlain,
		"device_id":     dev.ID,
		"user":          user,
	})
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID     string `json:"device_id"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	dev, err := s.store.GetDeviceByID(r.Context(), strings.TrimSpace(req.DeviceID))
	if err != nil || dev.RevokedAt != nil {
		writeErr(w, http.StatusUnauthorized, "device revoked or unknown")
		return
	}
	if auth.HashToken(req.RefreshToken) != dev.RefreshTokenHash {
		writeErr(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	user, err := s.store.GetUserByID(r.Context(), dev.UserID)
	if err != nil || user.Disabled {
		writeErr(w, http.StatusForbidden, "account disabled")
		return
	}

	newPlain, newHash, err := auth.GenerateRefreshToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token rotation failed")
		return
	}
	ip := auth.RealIP(r, s.cfg)
	if err := s.store.RotateDeviceRefreshToken(r.Context(), dev.ID, newHash, ip); err != nil {
		writeErr(w, http.StatusInternalServerError, "persist refresh token failed")
		return
	}
	accessTok, exp, err := s.auth.IssueAppAccessToken(user, dev.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "sign token failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessTok,
		"expires_at":    exp,
		"refresh_token": newPlain,
		"device_id":     dev.ID,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	bst, _ := s.quota.CheckBudget(r.Context(), p.FamilyID)
	decls := s.registry.ActiveDeclarations(r.Context())
	toolNames := make([]string, 0, len(decls))
	for _, d := range decls {
		toolNames = append(toolNames, d.Name)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":           p.UserID,
		"family_id":         p.FamilyID,
		"device_id":         p.DeviceID,
		"display_name":      p.DisplayName,
		"role":              p.Role,
		"can_invite":        p.CanInvite,
		"can_edit_family":   p.CanEditFamily,
		"server_version":    version.Version,
		"active_provider":   s.orch.ActiveProviderName(r.Context()),
		"active_model":      s.orch.ActiveModel(r.Context()),
		"cloud_tts_enabled": s.isCloudTTSEnabled(r.Context()),
		"image_gen_enabled": gemini.IsImageGenEnabled(r.Context(), s.store),
		"enabled_tools":     toolNames,
		"max_video_seconds": s.store.GetSettingInt(r.Context(), "max_video_seconds", s.cfg.MaxVideoSeconds),
		"max_image_mb":      s.cfg.MaxImageMB,
		"max_video_mb":      s.cfg.MaxVideoMB,
		"budget":            bst,
	})
}

// --- App OTA Update Relay Handlers ---

func (s *Server) handleAppUpdateCheck(w http.ResponseWriter, r *http.Request) {
	curVer := strings.TrimSpace(r.URL.Query().Get("current_version"))
	force := r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"
	if s.upd == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"has_update":      false,
			"current_version": curVer,
			"server_version":  version.Version,
		})
		return
	}
	info, err := s.upd.CheckLatest(r.Context(), force)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"has_update":      false,
			"current_version": curVer,
			"server_version":  version.Version,
			"error":           err.Error(),
		})
		return
	}
	appLatestTag := strings.TrimSpace(info.AppLatestTag)
	if appLatestTag == "" {
		appLatestTag = info.LatestTag
	}
	hasAppUpdate := info.AppAsset != nil && version.CompareSemver(appLatestTag, curVer) > 0
	var apkSize int64
	var apkSHA string
	if info.AppAsset != nil {
		apkSize = info.AppAsset.Size
		apkSHA = info.AppAsset.SHA256
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"has_update":      hasAppUpdate,
		"current_version": curVer,
		"latest_version":  appLatestTag,
		"published_at":    info.PublishedAt,
		"release_notes":   info.ReleaseNotes,
		"release_url":     info.ReleaseURL,
		"apk_size":        apkSize,
		"apk_sha256":      apkSHA,
		"download_path":   "/api/v1/app/update-apk",
		"server_version":  version.Version,
	})
}

func (s *Server) handleAppUpdateAPK(w http.ResponseWriter, r *http.Request) {
	if s.upd == nil {
		writeErr(w, http.StatusServiceUnavailable, "updater unavailable")
		return
	}
	apkPath, info, err := s.upd.EnsureAppAPK(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	f, err := os.Open(apkPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="familyagent-%s.apk"`, info.LatestTag))
	if info.AppAsset != nil && info.AppAsset.SHA256 != "" {
		w.Header().Set("X-Checksum-SHA256", info.AppAsset.SHA256)
	}
	// http.ServeContent natively supports HTTP Range headers for incremental/resumable APK downloads!
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func (s *Server) isCloudTTSEnabled(ctx context.Context) bool {
	return gemini.IsCloudTTSEnabled(ctx, s.store)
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

// handleUpcomingReminders returns family trips occurring today or tomorrow enriched with cached destination weather.
func (s *Server) handleUpcomingReminders(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	trips, err := s.store.ListSharedTrips(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	items := make([]map[string]any, 0)

	for _, tr := range trips {
		td, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(tr.TripDate), now.Location())
		if err != nil {
			continue
		}
		daysUntil := int(td.Sub(today).Hours() / 24)
		if daysUntil < 0 || daysUntil > 1 {
			continue
		}
		weatherSummary := ""
		dest := strings.TrimSpace(tr.Destination)
		if dest != "" && s.registry != nil {
			wCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			if wData, err := s.registry.FetchWeatherQuick(wCtx, dest); err == nil {
				if wm, ok := wData.(map[string]any); ok {
					if cur, ok := wm["current"].(map[string]any); ok {
						weatherSummary = fmt.Sprintf("%s %v°C（体感 %v°C）", cur["condition"], cur["temp_c"], cur["feels_like_c"])
					}
				}
			}
			cancel()
		}
		items = append(items, map[string]any{
			"trip_id":         tr.ID,
			"title":           tr.Title,
			"trip_date":       tr.TripDate,
			"days_until":      daysUntil,
			"origin":          tr.Origin,
			"destination":     tr.Destination,
			"train_or_flight": tr.TrainOrFlight,
			"passenger_note":  tr.PassengerNote,
			"details":         tr.Details,
			"weather_summary": weatherSummary,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// handleCloudTTS synthesizes speech using the prioritized TTS provider pool (with automatic model & key failover),
// seamlessly falling back to legacy app_settings tts_* entries when no dedicated TTS provider is configured.
func (s *Server) handleCloudTTS(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := auth.PrincipalFromContext(ctx)
	if !s.isCloudTTSEnabled(ctx) {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"error": "cloud tts not configured", "fallback": "system"})
		return
	}
	var req struct {
		Text   string  `json:"text"`
		Voice  string  `json:"voice"`
		Format string  `json:"format"`
		Speed  float64 `json:"speed"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeErr(w, http.StatusBadRequest, "text is required")
		return
	}
	if s.quota != nil && p != nil {
		if bst, err := s.quota.CheckBudget(ctx, p.FamilyID); err == nil && !bst.Allowed {
			writeErr(w, http.StatusPaymentRequired, bst.BlockReason)
			return
		}
	}
	var cd *gemini.CooldownTracker
	if s.orch != nil {
		cd = s.orch.Cooldown
	}
	res, err := gemini.SynthesizeSpeechChain(ctx, s.store, cd, gemini.TTSRequest{
		Text:   req.Text,
		Voice:  req.Voice,
		Format: req.Format,
		Speed:  req.Speed,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "cloud tts failed: "+err.Error())
		return
	}
	if p != nil && res.Model != "" {
		_ = s.store.RecordUsageDetail(ctx, db.UsageRecord{
			FamilyID:     p.FamilyID,
			UserID:       p.UserID,
			Kind:         "tts",
			ProviderName: res.Provider,
			Model:        res.Model,
			PromptTokens: res.Chars,
			EstimatedUSD: res.CostUSD,
		})
	}
	w.Header().Set("Content-Type", res.MIMEType)
	w.Header().Set("X-TTS-Provider", urlHeaderSafe(res.Provider))
	w.Header().Set("X-TTS-Model", urlHeaderSafe(res.Model))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Audio)
}

func (s *Server) handleAppUsageReport(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	q := r.URL.Query()
	tzOffset, _ := strconv.Atoi(strings.TrimSpace(q.Get("tz_offset_min")))
	if tzOffset < -720 || tzOffset > 840 {
		tzOffset = 0
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	if limit <= 0 {
		limit = 40
	}
	if limit > 120 {
		limit = 120
	}
	offset, _ := strconv.Atoi(strings.TrimSpace(q.Get("offset")))
	if offset < 0 {
		offset = 0
	}
	targetUserID := p.UserID
	if p.IsAdmin() {
		targetUserID = strings.TrimSpace(q.Get("user_id")) // empty = whole family
	}
	fromUTC, toUTC := db.ParseUsageDateRange(q.Get("from"), q.Get("to"), tzOffset)
	report, err := s.store.QueryUsageReport(r.Context(), db.UsageQueryFilter{
		FamilyID:    p.FamilyID,
		UserID:      targetUserID,
		Model:       strings.TrimSpace(q.Get("model")),
		Kind:        strings.TrimSpace(q.Get("kind")),
		Keyword:     strings.TrimSpace(q.Get("q")),
		FromUTC:     fromUTC,
		ToUTC:       toUTC,
		TZOffsetMin: tzOffset,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	members := make([]map[string]string, 0)
	if p.IsAdmin() {
		if users, err := s.store.ListUsersByFamily(r.Context(), p.FamilyID); err == nil {
			for _, u := range users {
				members = append(members, map[string]string{
					"id":           u.ID,
					"display_name": u.DisplayName,
					"role":         u.Role,
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"can_view_all":     p.IsAdmin(),
		"members":          members,
		"totals":           report.Totals,
		"by_model":         report.ByModel,
		"by_user":          report.ByUser,
		"by_day":           report.ByDay,
		"available_models": report.AvailableModels,
		"items":            report.Items,
		"total_count":      report.TotalCount,
		"limit":            report.Limit,
		"offset":           report.Offset,
	})
}

func urlHeaderSafe(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 0x20 && r <= 0x7e {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(req.DisplayName) == "" {
		writeErr(w, http.StatusBadRequest, "昵称不能为空")
		return
	}
	if err := s.store.UpdateUserDisplayName(r.Context(), p.UserID, req.DisplayName); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"updated":      true,
		"display_name": strings.TrimSpace(req.DisplayName),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	if err := s.store.RevokeDevice(r.Context(), p.DeviceID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

// --- Conversation Handlers (strictly isolated per user_id) ---

func (s *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.store.ListConversationsForUser(r.Context(), p.UserID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []db.Conversation{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		Title string `json:"title"`
	}
	_ = decodeJSON(r, &req)
	c, err := s.store.CreateConversation(r.Context(), p.UserID, p.FamilyID, req.Title)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateConversation(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	var req struct {
		Title  string `json:"title"`
		Pinned *bool  `json:"pinned"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if err := s.store.UpdateConversation(r.Context(), id, p.UserID, req.Title, req.Pinned); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleDeleteConversation(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteConversation(r.Context(), id, p.UserID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "conversation not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if _, err := s.store.GetConversationForUser(r.Context(), id, p.UserID); err != nil {
		writeErr(w, http.StatusNotFound, "conversation not found")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	msgs, err := s.store.ListMessages(r.Context(), id, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if msgs == nil {
		msgs = []db.Message{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": msgs})
}

// --- Chat SSE Stream & Client Tool Resume ---

func (s *Server) handleChatStream(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	maxBodyBytes := int64(s.cfg.MaxVideoMB+2) * 1024 * 1024
	if maxBodyBytes < 4*1024*1024 {
		maxBodyBytes = 14 * 1024 * 1024
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	input := gemini.ChatInput{
		UserID:   p.UserID,
		FamilyID: p.FamilyID,
	}

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		// Keep memory buffer tiny (2MB) so larger short-video uploads spill briefly to OS temp files instead of bloating RAM.
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			writeErr(w, http.StatusRequestEntityTooLarge, "upload too large or malformed multipart form")
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()

		input.ConversationID = r.FormValue("conversation_id")
		input.Text = r.FormValue("text")
		input.Region = r.FormValue("region")
		input.VoiceCallMode = strings.EqualFold(r.FormValue("voice_call_mode"), "true")
		input.WebSearchOnly = strings.EqualFold(r.FormValue("web_search_only"), "true")

		files := r.MultipartForm.File["media"]
		for _, fh := range files {
			mime := strings.TrimSpace(fh.Header.Get("Content-Type"))
			if mime == "" || mime == "application/octet-stream" {
				mime = guessMIMEByExt(fh.Filename)
			}
			isVideo := strings.HasPrefix(strings.ToLower(mime), "video/")
			isDoc := strings.EqualFold(mime, "application/pdf") || strings.HasPrefix(strings.ToLower(mime), "text/") || strings.EqualFold(mime, "application/json")
			maxMB := s.cfg.MaxImageMB
			if isVideo || isDoc {
				maxMB = s.cfg.MaxVideoMB
				if maxMB < 12 {
					maxMB = 12
				}
			}
			if fh.Size > int64(maxMB)*1024*1024 {
				writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file %s exceeds limit of %d MB", fh.Filename, maxMB))
				return
			}
			f, err := fh.Open()
			if err != nil {
				writeErr(w, http.StatusBadRequest, "failed to read uploaded file")
				return
			}
			defer f.Close()

			if isVideo {
				input.Media = append(input.Media, gemini.MediaUpload{
					Filename: fh.Filename,
					MIMEType: mime,
					Size:     fh.Size,
					Reader:   f,
				})
			} else {
				raw, err := io.ReadAll(io.LimitReader(f, int64(maxMB)*1024*1024+1))
				if err != nil {
					writeErr(w, http.StatusBadRequest, "failed to buffer media")
					return
				}
				input.Media = append(input.Media, gemini.MediaUpload{
					Filename: fh.Filename,
					MIMEType: mime,
					Size:     int64(len(raw)),
					Bytes:    raw,
				})
			}
		}
	} else {
		var req struct {
			ConversationID string `json:"conversation_id"`
			Text           string `json:"text"`
			Region         string `json:"region"`
			VoiceCallMode  bool   `json:"voice_call_mode"`
			WebSearchOnly  bool   `json:"web_search_only"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json body")
			return
		}
		input.ConversationID = req.ConversationID
		input.Text = req.Text
		input.Region = req.Region
		input.VoiceCallMode = req.VoiceCallMode
		input.WebSearchOnly = req.WebSearchOnly
	}

	sink, ok := newSSESink(w)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	if err := s.orch.RunTurn(r.Context(), input, sink); err != nil {
		_ = sink.SendEvent("error", map[string]any{"message": err.Error()})
	}
}

func (s *Server) handleClientToolResult(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		TurnToken string                         `json:"turn_token"`
		Results   []gemini.ClientToolResultInput `json:"results"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(req.TurnToken) == "" || len(req.Results) == 0 {
		writeErr(w, http.StatusBadRequest, "turn_token and results are required")
		return
	}

	sink, ok := newSSESink(w)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	if err := s.orch.ResumeClientTool(r.Context(), p.UserID, req.TurnToken, req.Results, sink); err != nil {
		_ = sink.SendEvent("error", map[string]any{"message": err.Error()})
	}
}

// --- Family Shared Memories & Trips ---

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
	if !p.CanEditFamily {
		writeErr(w, http.StatusForbidden, "您当前没有编辑家庭共享记忆的权限，请联系管理员开启")
		return
	}
	var m db.SharedMemory
	if err := decodeJSON(r, &m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.Content) == "" {
		writeErr(w, http.StatusBadRequest, "title and content are required")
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
	if !p.CanEditFamily {
		writeErr(w, http.StatusForbidden, "您当前没有删除家庭共享记忆的权限，请联系管理员开启")
		return
	}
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
	if !p.CanEditFamily {
		writeErr(w, http.StatusForbidden, "您当前没有编辑家庭共享行程的权限，请联系管理员开启")
		return
	}
	var t db.SharedTrip
	if err := decodeJSON(r, &t); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if strings.TrimSpace(t.Title) == "" || strings.TrimSpace(t.TripDate) == "" {
		writeErr(w, http.StatusBadRequest, "title and trip_date are required")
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
	if !p.CanEditFamily {
		writeErr(w, http.StatusForbidden, "您当前没有删除家庭共享行程的权限，请联系管理员开启")
		return
	}
	if err := s.store.DeleteSharedTrip(r.Context(), p.FamilyID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// --- Helpers & Thread-Safe SSE Writer ---

type sseSink struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	flusher http.Flusher
}

func newSSESink(w http.ResponseWriter) (*sseSink, bool) {
	fl, ok := w.(http.Flusher)
	if !ok {
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fl.Flush()
	return &sseSink{w: w, flusher: fl}, true
}

func (s *sseSink) SendEvent(event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var buf bytes.Buffer
	buf.WriteString("event: ")
	buf.WriteString(event)
	buf.WriteString("\ndata: ")
	buf.Write(payload)
	buf.WriteString("\n\n")
	if _, err := s.w.Write(buf.Bytes()); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func guessMIMEByExt(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".mp4"):
		return "video/mp4"
	case strings.HasSuffix(lower, ".webm"):
		return "video/webm"
	case strings.HasSuffix(lower, ".m4a"):
		return "audio/mp4"
	case strings.HasSuffix(lower, ".aac"):
		return "audio/aac"
	case strings.HasSuffix(lower, ".ogg"), strings.HasSuffix(lower, ".opus"):
		return "audio/ogg"
	case strings.HasSuffix(lower, ".mp3"):
		return "audio/mpeg"
	case strings.HasSuffix(lower, ".wav"):
		return "audio/wav"
	case strings.HasSuffix(lower, ".pdf"):
		return "application/pdf"
	case strings.HasSuffix(lower, ".txt"):
		return "text/plain"
	case strings.HasSuffix(lower, ".md"):
		return "text/markdown"
	case strings.HasSuffix(lower, ".csv"):
		return "text/csv"
	case strings.HasSuffix(lower, ".json"):
		return "application/json"
	default:
		return "application/octet-stream"
	}
}
