package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var generatedImgIDPattern = regexp.MustCompile(`img_[0-9a-f]{24}\.(?:png|jpg|webp)`)

var ErrNotFound = errors.New("not found")

type Family struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type User struct {
	ID             string    `json:"id"`
	FamilyID       string    `json:"family_id"`
	Username       string    `json:"username,omitempty"`
	DisplayName    string    `json:"display_name"`
	Role           string    `json:"role"`
	CanInvite      bool      `json:"can_invite"`
	CanEditFamily  bool      `json:"can_edit_family"`
	IsPrimaryAdmin bool      `json:"is_primary_admin"`
	PasswordHash   string    `json:"-"`
	TOTPSecret     string    `json:"-"`
	TOTPEnabled    bool      `json:"totp_enabled"`
	Disabled       bool      `json:"disabled"`
	CreatedAt      time.Time `json:"created_at"`
}

type Device struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	UserDisplayName   string     `json:"user_display_name,omitempty"`
	FamilyID          string     `json:"family_id"`
	DeviceName        string     `json:"device_name"`
	DeviceFingerprint string     `json:"device_fingerprint"`
	RefreshTokenHash  string     `json:"-"`
	LastIP            string     `json:"last_ip"`
	LastSeenAt        time.Time  `json:"last_seen_at"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type InviteCode struct {
	Code            string     `json:"code"`
	FamilyID        string     `json:"family_id"`
	DisplayNameHint string     `json:"display_name_hint"`
	Role            string     `json:"role"`
	TargetUserID    string     `json:"target_user_id,omitempty"`
	TargetUserName  string     `json:"target_user_name,omitempty"`
	CreatedBy       string     `json:"created_by"`
	ExpiresAt       time.Time  `json:"expires_at"`
	UsedBy          string     `json:"used_by,omitempty"`
	UsedAt          *time.Time `json:"used_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type MergeUserResult struct {
	Conversations int64 `json:"conversations"`
	Messages      int64 `json:"messages"`
	UsageLogs     int64 `json:"usage_logs"`
	Favorites     int64 `json:"favorites"`
	ProfileMerged bool  `json:"profile_merged"`
	SourceDeleted bool  `json:"source_deleted"`
}

type Conversation struct {
	ID            string     `json:"id"`
	UserID        string     `json:"user_id"`
	FamilyID      string     `json:"family_id"`
	Title         string     `json:"title"`
	Pinned        bool       `json:"pinned"`
	UserDeletedAt *time.Time `json:"user_deleted_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Message struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	UserID         string    `json:"user_id"`
	FamilyID       string    `json:"family_id"`
	Role           string    `json:"role"`
	Content        string    `json:"content"`
	MediaMetaJSON  string    `json:"media_meta_json"`
	ToolCallsJSON  string    `json:"tool_calls_json"`
	Model          string    `json:"model"`
	PromptTokens   int       `json:"prompt_tokens"`
	OutputTokens   int       `json:"output_tokens"`
	CostUSD        float64   `json:"cost_usd"`
	CreatedAt      time.Time `json:"created_at"`
}

type SharedMemory struct {
	ID        string    `json:"id"`
	FamilyID  string    `json:"family_id"`
	Category  string    `json:"category"`
	Title     string    `json:"title"`
	Region    string    `json:"region"`
	Content   string    `json:"content"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SharedTrip struct {
	ID            string    `json:"id"`
	FamilyID      string    `json:"family_id"`
	Title         string    `json:"title"`
	TripDate      string    `json:"trip_date"`
	Origin        string    `json:"origin"`
	Destination   string    `json:"destination"`
	TrainOrFlight string    `json:"train_or_flight"`
	PassengerNote string    `json:"passenger_note"`
	Details       string    `json:"details"`
	CreatedBy     string    `json:"created_by"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type UsageSummary struct {
	PromptTokens int     `json:"prompt_tokens"`
	OutputTokens int     `json:"output_tokens"`
	Requests     int     `json:"requests"`
	EstimatedUSD float64 `json:"estimated_usd"`
}

type MemberUsage struct {
	UserID       string  `json:"user_id"`
	DisplayName  string  `json:"display_name"`
	Requests     int     `json:"requests"`
	PromptTokens int     `json:"prompt_tokens"`
	OutputTokens int     `json:"output_tokens"`
	EstimatedUSD float64 `json:"estimated_usd"`
}

type DailyUsage struct {
	Day          string  `json:"day"`
	Requests     int     `json:"requests"`
	PromptTokens int     `json:"prompt_tokens"`
	OutputTokens int     `json:"output_tokens"`
	EstimatedUSD float64 `json:"estimated_usd"`
}

const (
	ProviderKindChat  = "chat"
	ProviderKindTTS   = "tts"
	ProviderKindImage = "image"
)

func NormalizeProviderKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case ProviderKindTTS:
		return ProviderKindTTS
	case ProviderKindImage:
		return ProviderKindImage
	default:
		return ProviderKindChat
	}
}

// ModelPrice holds optional per-model pricing overrides inside a provider.
// Pointer fields distinguish explicit zero pricing (free/local models) from unset (inherit provider default).
type ModelPrice struct {
	InputPerM  *float64 `json:"input_per_m,omitempty"`
	OutputPerM *float64 `json:"output_per_m,omitempty"`
	PerMChars  *float64 `json:"per_m_chars,omitempty"`
	PerImage   *float64 `json:"per_image,omitempty"`
}

type Provider struct {
	ID                string                `json:"id"`
	Kind              string                `json:"kind"` // "chat" | "tts" | "image"
	Name              string                `json:"name"`
	Protocol          string                `json:"protocol"` // "gemini" | "openai"
	BaseURL           string                `json:"base_url"`
	APIKey            string                `json:"-"`
	APIKeys           []string              `json:"-"`
	APIKeyMasked      string                `json:"api_key_masked,omitempty"`
	APIKeysMasked     []string              `json:"api_keys_masked"`
	KeyCount          int                   `json:"key_count"`
	HasAPIKey         bool                  `json:"has_api_key"`
	DefaultModel      string                `json:"default_model"`
	Models            []string              `json:"models"`
	ModelPrices       map[string]ModelPrice `json:"model_prices"`
	Extra             map[string]any        `json:"extra"`
	Priority          int                   `json:"priority"`
	InputPricePerM    float64               `json:"input_price_per_m"`
	OutputPricePerM   float64               `json:"output_price_per_m"`
	SupportsAudio     bool                  `json:"supports_audio"`
	SupportsVideo     bool                  `json:"supports_video"`
	SupportsWebSearch bool                  `json:"supports_web_search"`
	IsActive          bool                  `json:"is_active"`
	Enabled           bool                  `json:"enabled"`
	CreatedAt         time.Time             `json:"created_at"`
	UpdatedAt         time.Time             `json:"updated_at"`
}

func (p Provider) EffectiveChatPrice(model string) (inPerM, outPerM float64, explicit bool) {
	inPerM = p.InputPricePerM
	outPerM = p.OutputPricePerM
	if inPerM < 0 {
		inPerM = 0
	}
	if outPerM < 0 {
		outPerM = 0
	}
	explicit = inPerM > 0 || outPerM > 0
	if mp, ok := p.ModelPrices[strings.TrimSpace(model)]; ok {
		if mp.InputPerM != nil {
			inPerM = *mp.InputPerM
			if inPerM < 0 {
				inPerM = 0
			}
			explicit = true
		}
		if mp.OutputPerM != nil {
			outPerM = *mp.OutputPerM
			if outPerM < 0 {
				outPerM = 0
			}
			explicit = true
		}
	}
	return inPerM, outPerM, explicit
}

func (p Provider) EffectiveTTSPricePerMChars(model string) float64 {
	if mp, ok := p.ModelPrices[strings.TrimSpace(model)]; ok && mp.PerMChars != nil {
		if *mp.PerMChars < 0 {
			return 0
		}
		return *mp.PerMChars
	}
	if p.InputPricePerM < 0 {
		return 0
	}
	return p.InputPricePerM
}

func (p Provider) EffectiveImagePrice(model string) float64 {
	if mp, ok := p.ModelPrices[strings.TrimSpace(model)]; ok && mp.PerImage != nil {
		if *mp.PerImage < 0 {
			return 0
		}
		return *mp.PerImage
	}
	if p.InputPricePerM < 0 {
		return 0
	}
	return p.InputPricePerM
}

func (p Provider) ExtraString(key, def string) string {
	if p.Extra == nil {
		return def
	}
	if raw, ok := p.Extra[key]; ok && raw != nil {
		if s := strings.TrimSpace(fmt.Sprintf("%v", raw)); s != "" && s != "<nil>" {
			return s
		}
	}
	return def
}

func (p Provider) ExtraFloat(key string, def float64) float64 {
	if p.Extra == nil {
		return def
	}
	raw, ok := p.Extra[key]
	if !ok || raw == nil {
		return def
	}
	switch v := raw.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return f
		}
	}
	return def
}

func MaskSecret(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}

func NewID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func NewInviteToken() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	var sb strings.Builder
	for i, v := range b {
		if i == 4 {
			sb.WriteByte('-')
		}
		sb.WriteByte(alphabet[int(v)%len(alphabet)])
	}
	return sb.String()
}

// EnsureBootstrap creates the default family & admin account if the database is empty.
// Returns createdAdmin=true only on the very first initialization.
func (s *Store) EnsureBootstrap(ctx context.Context, adminUsername, adminPasswordHash string) (*Family, *User, bool, error) {
	var fam Family
	err := s.SQL.QueryRowContext(ctx, `SELECT id, name, created_at FROM families ORDER BY created_at ASC LIMIT 1`).
		Scan(&fam.ID, &fam.Name, &fam.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		fam = Family{ID: NewID("fam"), Name: "My Family", CreatedAt: time.Now().UTC()}
		if _, err := s.SQL.ExecContext(ctx, `INSERT INTO families (id, name, created_at) VALUES (?, ?, ?)`, fam.ID, fam.Name, fam.CreatedAt); err != nil {
			return nil, nil, false, fmt.Errorf("create default family: %w", err)
		}
	} else if err != nil {
		return nil, nil, false, err
	}

	var u User
	var totpEnabled, disabled, canInvite, canEditFamily int
	var uname sql.NullString
	err = s.SQL.QueryRowContext(ctx, `SELECT id, family_id, username, display_name, role, password_hash, totp_secret, totp_enabled, disabled, can_invite, can_edit_family, created_at FROM users WHERE role = 'admin' ORDER BY created_at ASC LIMIT 1`).
		Scan(&u.ID, &u.FamilyID, &uname, &u.DisplayName, &u.Role, &u.PasswordHash, &u.TOTPSecret, &totpEnabled, &disabled, &canInvite, &canEditFamily, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		u = User{
			ID:             NewID("usr"),
			FamilyID:       fam.ID,
			Username:       adminUsername,
			DisplayName:    "Admin",
			Role:           "admin",
			CanInvite:      true,
			CanEditFamily:  true,
			IsPrimaryAdmin: true,
			PasswordHash:   adminPasswordHash,
			CreatedAt:      time.Now().UTC(),
		}
		if _, err := s.SQL.ExecContext(ctx,
			`INSERT INTO users (id, family_id, username, display_name, role, password_hash, can_invite, can_edit_family, created_at) VALUES (?, ?, ?, ?, ?, ?, 1, 1, ?)`,
			u.ID, u.FamilyID, u.Username, u.DisplayName, u.Role, u.PasswordHash, u.CreatedAt,
		); err != nil {
			return nil, nil, false, fmt.Errorf("create default admin: %w", err)
		}
		return &fam, &u, true, nil
	} else if err != nil {
		return nil, nil, false, err
	} else {
		u.Username = uname.String
		u.IsPrimaryAdmin = strings.TrimSpace(u.Username) != ""
		u.TOTPEnabled = totpEnabled == 1
		u.Disabled = disabled == 1
		u.CanInvite = u.Role == "admin" || canInvite == 1
		u.CanEditFamily = u.Role == "admin" || canEditFamily == 1
	}
	return &fam, &u, false, nil
}

// --- Settings ---

func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var val string
	err := s.SQL.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO app_settings (key, value, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = CURRENT_TIMESTAMP`,
		key, value,
	)
	return err
}

func (s *Store) GetAllSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.SQL.QueryContext(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) GetSettingString(ctx context.Context, key, fallback string) string {
	if v, ok, err := s.GetSetting(ctx, key); err == nil && ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func (s *Store) GetSettingBool(ctx context.Context, key string, fallback bool) bool {
	if v, ok, err := s.GetSetting(ctx, key); err == nil && ok {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b
		}
	}
	return fallback
}

func (s *Store) GetSettingFloat(ctx context.Context, key string, fallback float64) float64 {
	if v, ok, err := s.GetSetting(ctx, key); err == nil && ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return f
		}
	}
	return fallback
}

func (s *Store) GetSettingInt(ctx context.Context, key string, fallback int) int {
	if v, ok, err := s.GetSetting(ctx, key); err == nil && ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return fallback
}

// --- Users, Invites, Devices ---

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	var totpEnabled, disabled, canInvite, canEditFamily int
	var uname sql.NullString
	err := s.SQL.QueryRowContext(ctx,
		`SELECT id, family_id, username, display_name, role, password_hash, totp_secret, totp_enabled, disabled, can_invite, can_edit_family, created_at FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.FamilyID, &uname, &u.DisplayName, &u.Role, &u.PasswordHash, &u.TOTPSecret, &totpEnabled, &disabled, &canInvite, &canEditFamily, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Username = uname.String
	u.IsPrimaryAdmin = strings.TrimSpace(u.Username) != ""
	u.TOTPEnabled = totpEnabled == 1
	u.Disabled = disabled == 1
	u.CanInvite = u.Role == "admin" || canInvite == 1
	u.CanEditFamily = u.Role == "admin" || canEditFamily == 1
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	var u User
	var totpEnabled, disabled, canInvite, canEditFamily int
	var uname sql.NullString
	err := s.SQL.QueryRowContext(ctx,
		`SELECT id, family_id, username, display_name, role, password_hash, totp_secret, totp_enabled, disabled, can_invite, can_edit_family, created_at FROM users WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.FamilyID, &uname, &u.DisplayName, &u.Role, &u.PasswordHash, &u.TOTPSecret, &totpEnabled, &disabled, &canInvite, &canEditFamily, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Username = uname.String
	u.IsPrimaryAdmin = strings.TrimSpace(u.Username) != ""
	u.TOTPEnabled = totpEnabled == 1
	u.Disabled = disabled == 1
	u.CanInvite = u.Role == "admin" || canInvite == 1
	u.CanEditFamily = u.Role == "admin" || canEditFamily == 1
	return &u, nil
}

func (s *Store) ListUsersByFamily(ctx context.Context, familyID string) ([]User, error) {
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT id, family_id, username, display_name, role, totp_enabled, disabled, can_invite, can_edit_family, created_at FROM users WHERE family_id = ? ORDER BY created_at ASC`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]User, 0)
	for rows.Next() {
		var u User
		var uname sql.NullString
		var totp, dis, canInv, canEdit int
		if err := rows.Scan(&u.ID, &u.FamilyID, &uname, &u.DisplayName, &u.Role, &totp, &dis, &canInv, &canEdit, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.Username = uname.String
		u.IsPrimaryAdmin = strings.TrimSpace(u.Username) != ""
		u.TOTPEnabled = totp == 1
		u.Disabled = dis == 1
		u.CanInvite = u.Role == "admin" || canInv == 1
		u.CanEditFamily = u.Role == "admin" || canEdit == 1
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SetUserDisabled(ctx context.Context, userID string, disabled bool) error {
	val := 0
	if disabled {
		val = 1
	}
	_, err := s.SQL.ExecContext(ctx, `UPDATE users SET disabled = ? WHERE id = ?`, val, userID)
	return err
}

func (s *Store) UpdateUserPermissions(ctx context.Context, familyID, userID, role string, canInvite, canEditFamily, disabled bool) (*User, error) {
	if role != "admin" && role != "member" {
		return nil, errors.New("角色必须是 admin 或 member")
	}
	if role == "admin" {
		canInvite = true
		canEditFamily = true
	}
	boolInt := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	res, err := s.SQL.ExecContext(ctx,
		`UPDATE users SET role = ?, can_invite = ?, can_edit_family = ?, disabled = ? WHERE id = ? AND family_id = ?`,
		role, boolInt(canInvite), boolInt(canEditFamily), boolInt(disabled), userID, familyID,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.GetUserByID(ctx, userID)
}

func (s *Store) CountActiveAdmins(ctx context.Context, familyID string) (int, error) {
	var cnt int
	err := s.SQL.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM users WHERE family_id = ? AND role = 'admin' AND disabled = 0`,
		familyID,
	).Scan(&cnt)
	return cnt, err
}

func (s *Store) RevokeInviteCode(ctx context.Context, familyID, code, onlyCreatedBy string) error {
	clean := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	if clean == "" {
		return ErrNotFound
	}
	var res sql.Result
	var err error
	if strings.TrimSpace(onlyCreatedBy) != "" {
		res, err = s.SQL.ExecContext(ctx,
			`DELETE FROM invite_codes WHERE family_id = ? AND REPLACE(UPPER(code), '-', '') = ? AND created_by = ? AND (used_by IS NULL OR used_by = '')`,
			familyID, clean, onlyCreatedBy,
		)
	} else {
		res, err = s.SQL.ExecContext(ctx,
			`DELETE FROM invite_codes WHERE family_id = ? AND REPLACE(UPPER(code), '-', '') = ? AND (used_by IS NULL OR used_by = '')`,
			familyID, clean,
		)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("邀请码不存在、已被使用或无权撤销")
	}
	return nil
}

func (s *Store) RevokeDeviceInFamily(ctx context.Context, familyID, deviceID string) error {
	res, err := s.SQL.ExecContext(ctx,
		`UPDATE devices SET revoked_at = CURRENT_TIMESTAMP WHERE id = ? AND family_id = ? AND revoked_at IS NULL`,
		deviceID, familyID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteDeviceInFamily(ctx context.Context, familyID, deviceID string) error {
	res, err := s.SQL.ExecContext(ctx,
		`DELETE FROM devices WHERE id = ? AND family_id = ?`,
		deviceID, familyID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteUserInFamily(ctx context.Context, familyID, userID string) error {
	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, _ = tx.ExecContext(ctx, `DELETE FROM invite_codes WHERE family_id = ? AND target_user_id = ? AND used_by IS NULL`, familyID, userID)
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ? AND family_id = ?`, userID, familyID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// ListGeneratedImageIDsByConversation extracts generated image IDs referenced by messages in a conversation.
func (s *Store) ListGeneratedImageIDsByConversation(ctx context.Context, convID, familyID string) ([]string, error) {
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT media_meta_json FROM messages WHERE conversation_id = ? AND family_id = ? AND media_meta_json LIKE '%img_%'`,
		convID, familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGeneratedImageIDs(rows)
}

// ListGeneratedImageIDsByUser extracts generated image IDs referenced by messages owned by a member (or inside their conversations).
func (s *Store) ListGeneratedImageIDsByUser(ctx context.Context, familyID, userID string) ([]string, error) {
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT media_meta_json FROM messages
		WHERE family_id = ? AND media_meta_json LIKE '%img_%'
		  AND (user_id = ? OR conversation_id IN (SELECT id FROM conversations WHERE user_id = ? AND family_id = ?))`,
		familyID, userID, userID, familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanGeneratedImageIDs(rows)
}

// FilterUnreferencedGeneratedImageIDs returns the subset of candidates no longer referenced by any remaining message in familyID.
func (s *Store) FilterUnreferencedGeneratedImageIDs(ctx context.Context, familyID string, candidates []string) ([]string, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT media_meta_json FROM messages WHERE family_id = ? AND media_meta_json LIKE '%img_%'`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stillUsedList, err := scanGeneratedImageIDs(rows)
	if err != nil {
		return nil, err
	}
	stillUsed := make(map[string]struct{}, len(stillUsedList))
	for _, id := range stillUsedList {
		stillUsed[id] = struct{}{}
	}
	orphans := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, id := range candidates {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if _, ok := stillUsed[id]; !ok {
			orphans = append(orphans, id)
		}
	}
	return orphans, nil
}

func scanGeneratedImageIDs(rows *sql.Rows) ([]string, error) {
	seen := map[string]struct{}{}
	out := make([]string, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		for _, m := range generatedImgIDPattern.FindAllString(raw, -1) {
			if _, ok := seen[m]; !ok {
				seen[m] = struct{}{}
				out = append(out, m)
			}
		}
	}
	return out, rows.Err()
}

// MergeUserData atomically transfers conversations, messages, usage logs, transit favorites and habit profile
// from sourceUserID to targetUserID within the same family, optionally deleting the source account afterwards.
func (s *Store) MergeUserData(ctx context.Context, familyID, sourceUserID, targetUserID string, deleteSource bool) (*MergeUserResult, error) {
	sourceUserID = strings.TrimSpace(sourceUserID)
	targetUserID = strings.TrimSpace(targetUserID)
	if sourceUserID == "" || targetUserID == "" || sourceUserID == targetUserID {
		return nil, errors.New("源成员与目标成员必须为两个不同的成员")
	}
	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var srcCnt, dstCnt int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE id = ? AND family_id = ?`, sourceUserID, familyID).Scan(&srcCnt); err != nil || srcCnt == 0 {
		return nil, ErrNotFound
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM users WHERE id = ? AND family_id = ?`, targetUserID, familyID).Scan(&dstCnt); err != nil || dstCnt == 0 {
		return nil, ErrNotFound
	}

	out := &MergeUserResult{}
	if res, err := tx.ExecContext(ctx, `UPDATE conversations SET user_id = ? WHERE user_id = ? AND family_id = ?`, targetUserID, sourceUserID, familyID); err != nil {
		return nil, err
	} else {
		out.Conversations, _ = res.RowsAffected()
	}
	if res, err := tx.ExecContext(ctx, `UPDATE messages SET user_id = ? WHERE user_id = ? AND family_id = ?`, targetUserID, sourceUserID, familyID); err != nil {
		return nil, err
	} else {
		out.Messages, _ = res.RowsAffected()
	}
	if res, err := tx.ExecContext(ctx, `UPDATE usage_logs SET user_id = ? WHERE user_id = ? AND family_id = ?`, targetUserID, sourceUserID, familyID); err != nil {
		return nil, err
	} else {
		out.UsageLogs, _ = res.RowsAffected()
	}
	// Deduplicate transit_favorites that already exist on targetUserID before reassigning.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM transit_favorites
		WHERE user_id = ? AND family_id = ?
		  AND EXISTS (
		    SELECT 1 FROM transit_favorites dst
		    WHERE dst.user_id = ? AND dst.family_id = ?
		      AND dst.kind = transit_favorites.kind
		      AND dst.provider = transit_favorites.provider
		      AND dst.city = transit_favorites.city
		      AND dst.stop_id = transit_favorites.stop_id
		      AND dst.route = transit_favorites.route
		      AND dst.direction = transit_favorites.direction
		      AND dst.service_type = transit_favorites.service_type
		  )`,
		sourceUserID, familyID, targetUserID, familyID,
	); err != nil {
		return nil, err
	}
	if res, err := tx.ExecContext(ctx, `UPDATE transit_favorites SET user_id = ? WHERE user_id = ? AND family_id = ?`, targetUserID, sourceUserID, familyID); err != nil {
		return nil, err
	} else {
		out.Favorites, _ = res.RowsAffected()
	}

	// Merge member_profiles cleanly if source has one
	var srcSummary, srcHabits, srcPrefs, srcTopics, srcNotes string
	var srcMsgCnt int
	var srcLastSum sql.NullTime
	err = tx.QueryRowContext(ctx,
		`SELECT summary, habits_json, preferences_json, recent_topics_json, manual_notes, message_count_at_summary, last_summarized_at FROM member_profiles WHERE user_id = ? AND family_id = ?`,
		sourceUserID, familyID,
	).Scan(&srcSummary, &srcHabits, &srcPrefs, &srcTopics, &srcNotes, &srcMsgCnt, &srcLastSum)
	if err == nil {
		var dstSummary, dstNotes string
		dstErr := tx.QueryRowContext(ctx, `SELECT summary, manual_notes FROM member_profiles WHERE user_id = ? AND family_id = ?`, targetUserID, familyID).Scan(&dstSummary, &dstNotes)
		if errors.Is(dstErr, sql.ErrNoRows) {
			if _, err := tx.ExecContext(ctx, `UPDATE member_profiles SET user_id = ? WHERE user_id = ? AND family_id = ?`, targetUserID, sourceUserID, familyID); err != nil {
				return nil, err
			}
			out.ProfileMerged = true
		} else if dstErr == nil {
			mergedNotes := strings.TrimSpace(dstNotes)
			if sn := strings.TrimSpace(srcNotes); sn != "" && !strings.Contains(mergedNotes, sn) {
				if mergedNotes != "" {
					mergedNotes += "\n" + sn
				} else {
					mergedNotes = sn
				}
			}
			if strings.TrimSpace(dstSummary) == "" && strings.TrimSpace(srcSummary) != "" {
				if _, err := tx.ExecContext(ctx,
					`UPDATE member_profiles SET summary = ?, habits_json = ?, preferences_json = ?, recent_topics_json = ?, manual_notes = ?, message_count_at_summary = ?, last_summarized_at = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ? AND family_id = ?`,
					srcSummary, srcHabits, srcPrefs, srcTopics, mergedNotes, srcMsgCnt, srcLastSum, targetUserID, familyID,
				); err != nil {
					return nil, err
				}
			} else if mergedNotes != strings.TrimSpace(dstNotes) {
				if _, err := tx.ExecContext(ctx, `UPDATE member_profiles SET manual_notes = ?, updated_at = CURRENT_TIMESTAMP WHERE user_id = ? AND family_id = ?`, mergedNotes, targetUserID, familyID); err != nil {
					return nil, err
				}
			}
			_, _ = tx.ExecContext(ctx, `DELETE FROM member_profiles WHERE user_id = ? AND family_id = ?`, sourceUserID, familyID)
			out.ProfileMerged = true
		}
	}

	if deleteSource {
		_, _ = tx.ExecContext(ctx, `DELETE FROM invite_codes WHERE family_id = ? AND target_user_id = ? AND used_by IS NULL`, familyID, sourceUserID)
		if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ? AND family_id = ?`, sourceUserID, familyID); err != nil {
			return nil, err
		}
		out.SourceDeleted = true
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) UpdateUserDisplayName(ctx context.Context, userID, displayName string) error {
	name := strings.TrimSpace(displayName)
	if name == "" {
		return errors.New("display_name cannot be empty")
	}
	_, err := s.SQL.ExecContext(ctx, `UPDATE users SET display_name = ? WHERE id = ?`, name, userID)
	return err
}

func (s *Store) UpdateAdminTOTP(ctx context.Context, userID, secret string, enabled bool) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := s.SQL.ExecContext(ctx, `UPDATE users SET totp_secret = ?, totp_enabled = ? WHERE id = ?`, secret, val, userID)
	return err
}

func (s *Store) CreateInviteCode(ctx context.Context, familyID, displayNameHint, role, createdBy string, ttl time.Duration) (*InviteCode, error) {
	return s.CreateInviteCodeForUser(ctx, familyID, displayNameHint, role, createdBy, "", ttl)
}

func (s *Store) CreateInviteCodeForUser(ctx context.Context, familyID, displayNameHint, role, createdBy, targetUserID string, ttl time.Duration) (*InviteCode, error) {
	targetUserID = strings.TrimSpace(targetUserID)
	targetUserName := ""
	hint := strings.TrimSpace(displayNameHint)
	if targetUserID != "" {
		u, err := s.GetUserByID(ctx, targetUserID)
		if err != nil || u.FamilyID != familyID {
			return nil, errors.New("目标家庭成员不存在")
		}
		if u.Disabled {
			return nil, errors.New("该成员已被禁用，请先启用后再签发换机重登码")
		}
		role = u.Role
		targetUserName = u.DisplayName
		if hint == "" {
			hint = u.DisplayName
		}
	}
	if role != "admin" {
		role = "member"
	}
	inv := &InviteCode{
		Code:            NewInviteToken(),
		FamilyID:        familyID,
		DisplayNameHint: hint,
		Role:            role,
		TargetUserID:    targetUserID,
		TargetUserName:  targetUserName,
		CreatedBy:       createdBy,
		ExpiresAt:       time.Now().UTC().Add(ttl),
		CreatedAt:       time.Now().UTC(),
	}
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO invite_codes (code, family_id, display_name_hint, role, target_user_id, created_by, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		inv.Code, inv.FamilyID, inv.DisplayNameHint, inv.Role, inv.TargetUserID, inv.CreatedBy, inv.ExpiresAt, inv.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (s *Store) ListInviteCodes(ctx context.Context, familyID string) ([]InviteCode, error) {
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT ic.code, ic.family_id, ic.display_name_hint, ic.role, COALESCE(ic.target_user_id, ''), COALESCE(tu.display_name, ''),
		        ic.created_by, ic.expires_at, ic.used_by, ic.used_at, ic.created_at
		 FROM invite_codes ic
		 LEFT JOIN users tu ON tu.id = ic.target_user_id
		 WHERE ic.family_id = ?
		 ORDER BY ic.created_at DESC LIMIT 30`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InviteCode
	for rows.Next() {
		var inv InviteCode
		var usedBy sql.NullString
		var usedAt sql.NullTime
		if err := rows.Scan(&inv.Code, &inv.FamilyID, &inv.DisplayNameHint, &inv.Role, &inv.TargetUserID, &inv.TargetUserName, &inv.CreatedBy, &inv.ExpiresAt, &usedBy, &usedAt, &inv.CreatedAt); err != nil {
			return nil, err
		}
		inv.UsedBy = usedBy.String
		if usedAt.Valid {
			t := usedAt.Time
			inv.UsedAt = &t
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// RedeemInvite atomically validates a one-time invite code, either binding to an existing member (when target_user_id is set)
// or creating a new family user, and attaches the new device.
func (s *Store) RedeemInvite(ctx context.Context, code, displayName, deviceName, deviceFingerprint, refreshHash, ip string) (*User, *Device, error) {
	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var inv InviteCode
	var usedBy sql.NullString
	cleanCode := strings.ToUpper(strings.NewReplacer("-", "", " ", "", "\t", "", "\n", "").Replace(code))
	err = tx.QueryRowContext(ctx,
		`SELECT code, family_id, display_name_hint, role, COALESCE(target_user_id, ''), expires_at, used_by FROM invite_codes WHERE REPLACE(UPPER(code), '-', '') = ?`,
		cleanCode,
	).Scan(&inv.Code, &inv.FamilyID, &inv.DisplayNameHint, &inv.Role, &inv.TargetUserID, &inv.ExpiresAt, &usedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, errors.New("invalid invite code")
	}
	if err != nil {
		return nil, nil, err
	}
	if usedBy.Valid && usedBy.String != "" {
		return nil, nil, errors.New("invite code already used")
	}
	if time.Now().UTC().After(inv.ExpiresAt) {
		return nil, nil, errors.New("invite code expired")
	}

	now := time.Now().UTC()
	var u *User
	if strings.TrimSpace(inv.TargetUserID) != "" {
		var existing User
		var uname sql.NullString
		var dis, canInv, canEdit int
		err = tx.QueryRowContext(ctx,
			`SELECT id, family_id, username, display_name, role, disabled, can_invite, can_edit_family, created_at FROM users WHERE id = ? AND family_id = ?`,
			inv.TargetUserID, inv.FamilyID,
		).Scan(&existing.ID, &existing.FamilyID, &uname, &existing.DisplayName, &existing.Role, &dis, &canInv, &canEdit, &existing.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, errors.New("该重登码关联的原成员已不存在")
		}
		if err != nil {
			return nil, nil, err
		}
		if dis == 1 {
			return nil, nil, errors.New("该成员账号已被禁用，请联系管理员启用后再登录")
		}
		existing.Username = uname.String
		existing.IsPrimaryAdmin = strings.TrimSpace(uname.String) != ""
		existing.CanInvite = canInv == 1 || existing.Role == "admin"
		existing.CanEditFamily = canEdit == 1 || existing.Role == "admin"
		u = &existing
	} else {
		name := strings.TrimSpace(displayName)
		if name == "" {
			name = inv.DisplayNameHint
		}
		if name == "" {
			name = "Family Member"
		}
		isAdmin := inv.Role == "admin"
		canInvInt := 0
		if isAdmin {
			canInvInt = 1
		}
		u = &User{
			ID:            NewID("usr"),
			FamilyID:      inv.FamilyID,
			DisplayName:   name,
			Role:          inv.Role,
			CanInvite:     isAdmin,
			CanEditFamily: true,
			CreatedAt:     now,
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO users (id, family_id, display_name, role, can_invite, can_edit_family, created_at) VALUES (?, ?, ?, ?, ?, 1, ?)`,
			u.ID, u.FamilyID, u.DisplayName, u.Role, canInvInt, u.CreatedAt,
		); err != nil {
			return nil, nil, err
		}
	}

	if strings.TrimSpace(deviceName) == "" {
		deviceName = "Android Device"
	}
	dev := &Device{
		ID:                NewID("dev"),
		UserID:            u.ID,
		FamilyID:          u.FamilyID,
		DeviceName:        strings.TrimSpace(deviceName),
		DeviceFingerprint: strings.TrimSpace(deviceFingerprint),
		RefreshTokenHash:  refreshHash,
		LastIP:            ip,
		LastSeenAt:        now,
		CreatedAt:         now,
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO devices (id, user_id, family_id, device_name, device_fingerprint, refresh_token_hash, last_ip, last_seen_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		dev.ID, dev.UserID, dev.FamilyID, dev.DeviceName, dev.DeviceFingerprint, dev.RefreshTokenHash, dev.LastIP, dev.LastSeenAt, dev.CreatedAt,
	); err != nil {
		return nil, nil, err
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE invite_codes SET used_by = ?, used_at = ? WHERE code = ? AND used_by IS NULL`,
		u.ID, now, inv.Code,
	)
	if err != nil {
		return nil, nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return nil, nil, errors.New("invite code already used")
	}

	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return u, dev, nil
}

func (s *Store) GetDeviceByID(ctx context.Context, deviceID string) (*Device, error) {
	var d Device
	var revoked sql.NullTime
	err := s.SQL.QueryRowContext(ctx,
		`SELECT id, user_id, family_id, device_name, device_fingerprint, refresh_token_hash, last_ip, last_seen_at, revoked_at, created_at FROM devices WHERE id = ?`,
		deviceID,
	).Scan(&d.ID, &d.UserID, &d.FamilyID, &d.DeviceName, &d.DeviceFingerprint, &d.RefreshTokenHash, &d.LastIP, &d.LastSeenAt, &revoked, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if revoked.Valid {
		t := revoked.Time
		d.RevokedAt = &t
	}
	return &d, nil
}

func (s *Store) TouchDevice(ctx context.Context, deviceID, ip string) error {
	_, err := s.SQL.ExecContext(ctx, `UPDATE devices SET last_ip = ?, last_seen_at = CURRENT_TIMESTAMP WHERE id = ?`, ip, deviceID)
	return err
}

func (s *Store) RotateDeviceRefreshToken(ctx context.Context, deviceID, newRefreshHash, ip string) error {
	_, err := s.SQL.ExecContext(ctx, `UPDATE devices SET refresh_token_hash = ?, last_ip = ?, last_seen_at = CURRENT_TIMESTAMP WHERE id = ? AND revoked_at IS NULL`, newRefreshHash, ip, deviceID)
	return err
}

func (s *Store) RevokeDevice(ctx context.Context, deviceID string) error {
	_, err := s.SQL.ExecContext(ctx, `UPDATE devices SET revoked_at = CURRENT_TIMESTAMP WHERE id = ?`, deviceID)
	return err
}

func (s *Store) ListDevicesByFamily(ctx context.Context, familyID string) ([]Device, error) {
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT d.id, d.user_id, u.display_name, d.family_id, d.device_name, d.device_fingerprint, d.last_ip, d.last_seen_at, d.revoked_at, d.created_at
		FROM devices d
		JOIN users u ON u.id = d.user_id
		WHERE d.family_id = ?
		ORDER BY d.last_seen_at DESC
	`, familyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var revoked sql.NullTime
		if err := rows.Scan(&d.ID, &d.UserID, &d.UserDisplayName, &d.FamilyID, &d.DeviceName, &d.DeviceFingerprint, &d.LastIP, &d.LastSeenAt, &revoked, &d.CreatedAt); err != nil {
			return nil, err
		}
		if revoked.Valid {
			t := revoked.Time
			d.RevokedAt = &t
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// --- Conversations & Messages ---

func (s *Store) CreateConversation(ctx context.Context, userID, familyID, title string) (*Conversation, error) {
	if strings.TrimSpace(title) == "" {
		title = "新对话"
	}
	now := time.Now().UTC()
	c := &Conversation{
		ID:        NewID("conv"),
		UserID:    userID,
		FamilyID:  familyID,
		Title:     strings.TrimSpace(title),
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO conversations (id, user_id, family_id, title, pinned, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?)`,
		c.ID, c.UserID, c.FamilyID, c.Title, c.CreatedAt, c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Store) GetConversationForUser(ctx context.Context, convID, userID string) (*Conversation, error) {
	var c Conversation
	var pinned int
	err := s.SQL.QueryRowContext(ctx,
		`SELECT id, user_id, family_id, title, pinned, created_at, updated_at FROM conversations WHERE id = ? AND user_id = ? AND user_deleted_at IS NULL`,
		convID, userID,
	).Scan(&c.ID, &c.UserID, &c.FamilyID, &c.Title, &pinned, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Pinned = pinned == 1
	return &c, nil
}

func (s *Store) ListConversationsForUser(ctx context.Context, userID string, limit int) ([]Conversation, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT id, user_id, family_id, title, pinned, created_at, updated_at FROM conversations WHERE user_id = ? AND user_deleted_at IS NULL ORDER BY pinned DESC, updated_at DESC LIMIT ?`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Conversation
	for rows.Next() {
		var c Conversation
		var pinned int
		if err := rows.Scan(&c.ID, &c.UserID, &c.FamilyID, &c.Title, &pinned, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Pinned = pinned == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) UpdateConversation(ctx context.Context, convID, userID, title string, pinned *bool) error {
	if title != "" {
		if _, err := s.SQL.ExecContext(ctx, `UPDATE conversations SET title = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND user_id = ? AND user_deleted_at IS NULL`, strings.TrimSpace(title), convID, userID); err != nil {
			return err
		}
	}
	if pinned != nil {
		p := 0
		if *pinned {
			p = 1
		}
		if _, err := s.SQL.ExecContext(ctx, `UPDATE conversations SET pinned = ? WHERE id = ? AND user_id = ? AND user_deleted_at IS NULL`, p, convID, userID); err != nil {
			return err
		}
	}
	return nil
}

// DeleteConversation performs a frontend-only soft delete so the conversation disappears from the
// member's mobile app while remaining intact in the backend hub for archive & habit summarization.
func (s *Store) DeleteConversation(ctx context.Context, convID, userID string) error {
	res, err := s.SQL.ExecContext(ctx, `UPDATE conversations SET user_deleted_at = CURRENT_TIMESTAMP WHERE id = ? AND user_id = ? AND user_deleted_at IS NULL`, convID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminRestoreConversationForUser restores a frontend-deleted conversation back to the member's phone list.
func (s *Store) AdminRestoreConversationForUser(ctx context.Context, convID, familyID string) error {
	res, err := s.SQL.ExecContext(ctx, `UPDATE conversations SET user_deleted_at = NULL WHERE id = ? AND family_id = ?`, convID, familyID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminHardDeleteConversation permanently removes a conversation and its messages from the backend database.
func (s *Store) AdminHardDeleteConversation(ctx context.Context, convID, familyID string) error {
	res, err := s.SQL.ExecContext(ctx, `DELETE FROM conversations WHERE id = ? AND family_id = ?`, convID, familyID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AddMessage(ctx context.Context, m *Message) error {
	if m.ID == "" {
		m.ID = NewID("msg")
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	if m.MediaMetaJSON == "" {
		m.MediaMetaJSON = "[]"
	}
	if m.ToolCallsJSON == "" {
		m.ToolCallsJSON = "[]"
	}
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO messages (id, conversation_id, user_id, family_id, role, content, media_meta_json, tool_calls_json, model, prompt_tokens, output_tokens, cost_usd, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ConversationID, m.UserID, m.FamilyID, m.Role, m.Content, m.MediaMetaJSON, m.ToolCallsJSON, m.Model, m.PromptTokens, m.OutputTokens, m.CostUSD, m.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, _ = s.SQL.ExecContext(ctx, `UPDATE conversations SET updated_at = CURRENT_TIMESTAMP WHERE id = ?`, m.ConversationID)
	return nil
}

func (s *Store) ListMessages(ctx context.Context, convID string, limit int) ([]Message, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT id, conversation_id, user_id, family_id, role, content, media_meta_json, tool_calls_json, model, prompt_tokens, output_tokens, cost_usd, created_at
		FROM (
			SELECT id, conversation_id, user_id, family_id, role, content, media_meta_json, tool_calls_json, model, prompt_tokens, output_tokens, cost_usd, created_at
			FROM messages WHERE conversation_id = ? ORDER BY created_at DESC LIMIT ?
		) ORDER BY created_at ASC
	`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.UserID, &m.FamilyID, &m.Role, &m.Content, &m.MediaMetaJSON, &m.ToolCallsJSON, &m.Model, &m.PromptTokens, &m.OutputTokens, &m.CostUSD, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- Admin audit queries ---

type AdminConversationView struct {
	Conversation
	UserDisplayName string `json:"user_display_name"`
	MessageCount    int    `json:"message_count"`
	UserDeleted     bool   `json:"user_deleted"`
}

func (s *Store) AdminListConversations(ctx context.Context, familyID, filterUserID, keyword string, limit int) ([]AdminConversationView, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := `
		SELECT c.id, c.user_id, u.display_name, c.family_id, c.title, c.pinned, c.user_deleted_at, c.created_at, c.updated_at,
		       (SELECT COUNT(1) FROM messages m WHERE m.conversation_id = c.id) AS msg_cnt
		FROM conversations c
		JOIN users u ON u.id = c.user_id
		WHERE c.family_id = ?
	`
	args := []any{familyID}
	if strings.TrimSpace(filterUserID) != "" {
		query += ` AND c.user_id = ?`
		args = append(args, strings.TrimSpace(filterUserID))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		query += ` AND (c.title LIKE ? OR EXISTS (SELECT 1 FROM messages m2 WHERE m2.conversation_id = c.id AND m2.content LIKE ?))`
		args = append(args, like, like)
	}
	query += ` ORDER BY c.updated_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.SQL.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminConversationView
	for rows.Next() {
		var v AdminConversationView
		var pinned int
		var delAt sql.NullTime
		if err := rows.Scan(&v.ID, &v.UserID, &v.UserDisplayName, &v.FamilyID, &v.Title, &pinned, &delAt, &v.CreatedAt, &v.UpdatedAt, &v.MessageCount); err != nil {
			return nil, err
		}
		v.Pinned = pinned == 1
		if delAt.Valid {
			t := delAt.Time
			v.UserDeletedAt = &t
			v.UserDeleted = true
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// --- Shared Memories & Trips ---

func (s *Store) ListSharedMemories(ctx context.Context, familyID string) ([]SharedMemory, error) {
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT id, family_id, category, title, region, content, updated_by, updated_at FROM shared_memories WHERE family_id = ? ORDER BY category ASC, updated_at DESC`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SharedMemory
	for rows.Next() {
		var m SharedMemory
		if err := rows.Scan(&m.ID, &m.FamilyID, &m.Category, &m.Title, &m.Region, &m.Content, &m.UpdatedBy, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpsertSharedMemory(ctx context.Context, m *SharedMemory) error {
	if m.ID == "" {
		m.ID = NewID("mem")
	}
	if m.Region == "" {
		m.Region = "ALL"
	}
	if m.Category == "" {
		m.Category = "note"
	}
	m.UpdatedAt = time.Now().UTC()
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO shared_memories (id, family_id, category, title, region, content, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET category = excluded.category, title = excluded.title, region = excluded.region, content = excluded.content, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		m.ID, m.FamilyID, m.Category, m.Title, m.Region, m.Content, m.UpdatedBy, m.UpdatedAt,
	)
	return err
}

func (s *Store) DeleteSharedMemory(ctx context.Context, familyID, id string) error {
	_, err := s.SQL.ExecContext(ctx, `DELETE FROM shared_memories WHERE id = ? AND family_id = ?`, id, familyID)
	return err
}

func (s *Store) ListSharedTrips(ctx context.Context, familyID string) ([]SharedTrip, error) {
	rows, err := s.SQL.QueryContext(ctx,
		`SELECT id, family_id, title, trip_date, origin, destination, train_or_flight, passenger_note, details, created_by, created_at, updated_at FROM shared_trips WHERE family_id = ? ORDER BY trip_date ASC, created_at DESC`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SharedTrip
	for rows.Next() {
		var t SharedTrip
		if err := rows.Scan(&t.ID, &t.FamilyID, &t.Title, &t.TripDate, &t.Origin, &t.Destination, &t.TrainOrFlight, &t.PassengerNote, &t.Details, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpsertSharedTrip(ctx context.Context, t *SharedTrip) error {
	now := time.Now().UTC()
	if t.ID == "" {
		t.ID = NewID("trip")
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO shared_trips (id, family_id, title, trip_date, origin, destination, train_or_flight, passenger_note, details, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET title = excluded.title, trip_date = excluded.trip_date, origin = excluded.origin, destination = excluded.destination, train_or_flight = excluded.train_or_flight, passenger_note = excluded.passenger_note, details = excluded.details, updated_at = excluded.updated_at`,
		t.ID, t.FamilyID, t.Title, t.TripDate, t.Origin, t.Destination, t.TrainOrFlight, t.PassengerNote, t.Details, t.CreatedBy, t.CreatedAt, t.UpdatedAt,
	)
	return err
}

func (s *Store) DeleteSharedTrip(ctx context.Context, familyID, id string) error {
	_, err := s.SQL.ExecContext(ctx, `DELETE FROM shared_trips WHERE id = ? AND family_id = ?`, id, familyID)
	return err
}

// --- Usage & Quota ---

func (s *Store) RecordUsage(ctx context.Context, familyID, userID, convID, model string, promptTok, outputTok int, estimatedUSD float64) error {
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO usage_logs (family_id, user_id, conversation_id, model, prompt_tokens, output_tokens, estimated_usd, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
		familyID, userID, convID, model, promptTok, outputTok, estimatedUSD,
	)
	return err
}

func (s *Store) GetUsageSince(ctx context.Context, familyID string, since time.Time) (UsageSummary, error) {
	var u UsageSummary
	err := s.SQL.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(prompt_tokens),0), COALESCE(SUM(output_tokens),0), COUNT(1), COALESCE(SUM(estimated_usd),0)
		 FROM usage_logs WHERE family_id = ? AND created_at >= ?`,
		familyID, since.UTC(),
	).Scan(&u.PromptTokens, &u.OutputTokens, &u.Requests, &u.EstimatedUSD)
	return u, err
}

func (s *Store) GetUsageByMemberSince(ctx context.Context, familyID string, since time.Time) ([]MemberUsage, error) {
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT u.id, u.display_name, COUNT(l.id), COALESCE(SUM(l.prompt_tokens),0), COALESCE(SUM(l.output_tokens),0), COALESCE(SUM(l.estimated_usd),0)
		FROM users u
		LEFT JOIN usage_logs l ON l.user_id = u.id AND l.created_at >= ?
		WHERE u.family_id = ?
		GROUP BY u.id, u.display_name
		ORDER BY SUM(l.estimated_usd) DESC
	`, since.UTC(), familyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberUsage
	for rows.Next() {
		var m MemberUsage
		if err := rows.Scan(&m.UserID, &m.DisplayName, &m.Requests, &m.PromptTokens, &m.OutputTokens, &m.EstimatedUSD); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GetDailyUsage(ctx context.Context, familyID string, days int) ([]DailyUsage, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	since := time.Now().UTC().AddDate(0, 0, -days)
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT strftime('%Y-%m-%d', created_at) AS day, COUNT(1), COALESCE(SUM(prompt_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(estimated_usd),0)
		FROM usage_logs
		WHERE family_id = ? AND created_at >= ?
		GROUP BY day
		ORDER BY day ASC
	`, familyID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DailyUsage
	for rows.Next() {
		var d DailyUsage
		if err := rows.Scan(&d.Day, &d.Requests, &d.PromptTokens, &d.OutputTokens, &d.EstimatedUSD); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
