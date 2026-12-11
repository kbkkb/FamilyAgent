package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

// --- Mobile Family Invites (allowed for admin OR member with can_invite=true) ---

func (s *Server) handleAppListInvites(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	all, err := s.store.ListInviteCodes(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]db.InviteCode, 0, len(all))
	for _, inv := range all {
		// Delegated non-admin inviters may only inspect codes they issued (never view admin invites created by owner).
		if !p.IsAdmin() && inv.CreatedBy != p.UserID {
			continue
		}
		items = append(items, inv)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAppCreateInvite(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		DisplayNameHint string `json:"display_name_hint"`
		Role            string `json:"role"`
		TTLMinutes      int    `json:"ttl_minutes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
		return
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role == "" {
		role = "member"
	}
	if role != "member" && role != "admin" {
		writeErr(w, http.StatusBadRequest, "角色仅支持 member 或 admin")
		return
	}
	// Prevent privilege escalation by delegated non-admin inviters.
	if role == "admin" && !p.IsAdmin() {
		writeErr(w, http.StatusForbidden, "仅家庭管理员可签发管理员邀请码")
		return
	}
	ttl := req.TTLMinutes
	if ttl <= 0 {
		ttl = 10
	}
	if ttl > 1440 {
		ttl = 1440
	}
	inv, err := s.store.CreateInviteCode(
		r.Context(),
		p.FamilyID,
		req.DisplayNameHint,
		role,
		p.UserID,
		time.Duration(ttl)*time.Minute,
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) handleAppRevokeInvite(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	code := chi.URLParam(r, "code")
	onlyCreator := ""
	if !p.IsAdmin() {
		onlyCreator = p.UserID
	}
	if err := s.store.RevokeInviteCode(r.Context(), p.FamilyID, code, onlyCreator); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// --- Mobile Family Member & Device Management (strictly admin only) ---

func (s *Server) handleAppListMembers(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	users, err := s.store.ListUsersByFamily(r.Context(), p.FamilyID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": users})
}

func (s *Server) handleAppUpdateMemberPermissions(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	targetID := strings.TrimSpace(chi.URLParam(r, "id"))
	if targetID == "" {
		writeErr(w, http.StatusBadRequest, "missing member id")
		return
	}
	if targetID == p.UserID {
		writeErr(w, http.StatusBadRequest, "不能修改或禁用当前自己的权限，以防锁死")
		return
	}
	target, err := s.store.GetUserByID(r.Context(), targetID)
	if err != nil || target.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "未找到该家庭成员")
		return
	}
	if target.IsPrimaryAdmin {
		writeErr(w, http.StatusForbidden, "初始主管理员账号受保护，仅可在 Web 管理后台修改")
		return
	}

	var req struct {
		Role          *string `json:"role"`
		CanInvite     *bool   `json:"can_invite"`
		CanEditFamily *bool   `json:"can_edit_family"`
		Disabled      *bool   `json:"disabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json body")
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

	// Ensure at least one active admin always remains.
	if target.Role == "admin" && !target.Disabled && (nextRole != "admin" || nextDisabled) {
		cnt, err := s.store.CountActiveAdmins(r.Context(), p.FamilyID)
		if err == nil && cnt <= 1 {
			writeErr(w, http.StatusBadRequest, "家庭至少需要保留一位可用管理员")
			return
		}
	}

	updated, err := s.store.UpdateUserPermissions(r.Context(), p.FamilyID, targetID, nextRole, nextCanInvite, nextCanEdit, nextDisabled)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "未找到该家庭成员")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAppListDevices(w http.ResponseWriter, r *http.Request) {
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

func (s *Server) handleAppRevokeDevice(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	devID := strings.TrimSpace(chi.URLParam(r, "id"))
	if devID == p.DeviceID {
		writeErr(w, http.StatusBadRequest, "不能踢出当前正在使用的设备，如需退出请使用设置页解绑功能")
		return
	}
	dev, err := s.store.GetDeviceByID(r.Context(), devID)
	if err != nil || dev.FamilyID != p.FamilyID {
		writeErr(w, http.StatusNotFound, "设备不存在")
		return
	}
	if owner, err := s.store.GetUserByID(r.Context(), dev.UserID); err == nil && owner.IsPrimaryAdmin && owner.ID != p.UserID {
		writeErr(w, http.StatusForbidden, "不能在手机端踢出初始主管理员的设备")
		return
	}
	if err := s.store.RevokeDeviceInFamily(r.Context(), p.FamilyID, devID); err != nil {
		writeErr(w, http.StatusBadRequest, "设备已吊销或不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}
