package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

type ctxKey string

const principalKey ctxKey = "principal"

type Principal struct {
	UserID        string
	FamilyID      string
	DeviceID      string
	DisplayName   string
	Role          string
	CanInvite     bool
	CanEditFamily bool
	ClientIP      string
}

func (p *Principal) IsAdmin() bool {
	return p != nil && p.Role == "admin"
}

type Claims struct {
	UserID   string `json:"uid"`
	FamilyID string `json:"fid"`
	DeviceID string `json:"did"`
	Role     string `json:"role"`
	Scope    string `json:"scp"` // "app" or "admin"
	jwt.RegisteredClaims
}

type Manager struct {
	store     *db.Store
	cfg       *config.Config
	jwtSecret []byte
}

func NewManager(ctx context.Context, store *db.Store, cfg *config.Config) (*Manager, error) {
	secret := strings.TrimSpace(cfg.JWTSecret)
	if secret == "" {
		v, ok, err := store.GetSetting(ctx, "jwt_secret")
		if err != nil {
			return nil, fmt.Errorf("read jwt_secret: %w", err)
		}
		if ok && len(v) >= 32 {
			secret = v
		} else {
			buf := make([]byte, 32)
			if _, err := rand.Read(buf); err != nil {
				return nil, err
			}
			secret = hex.EncodeToString(buf)
			if err := store.SetSetting(ctx, "jwt_secret", secret); err != nil {
				return nil, fmt.Errorf("persist jwt_secret: %w", err)
			}
		}
	}
	return &Manager{
		store:     store,
		cfg:       cfg,
		jwtSecret: []byte(secret),
	}, nil
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func VerifyPassword(hash, password string) bool {
	if hash == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func GenerateRefreshToken() (plain string, sha256Hex string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(plain))
	return plain, hex.EncodeToString(sum[:]), nil
}

func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(plain)))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) IssueAppAccessToken(user *db.User, deviceID string) (string, time.Time, error) {
	ttl := time.Duration(m.cfg.JWTAccessTTLMin) * time.Minute
	if ttl < 5*time.Minute {
		ttl = 30 * time.Minute
	}
	exp := time.Now().UTC().Add(ttl)
	claims := Claims{
		UserID:   user.ID,
		FamilyID: user.FamilyID,
		DeviceID: deviceID,
		Role:     user.Role,
		Scope:    "app",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(m.jwtSecret)
	return signed, exp, err
}

func (m *Manager) IssueAdminToken(user *db.User) (string, time.Time, error) {
	exp := time.Now().UTC().Add(12 * time.Hour)
	claims := Claims{
		UserID:   user.ID,
		FamilyID: user.FamilyID,
		Role:     user.Role,
		Scope:    "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(m.jwtSecret)
	return signed, exp, err
}

func (m *Manager) ParseToken(tokenStr string, expectedScope string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	if expectedScope != "" && claims.Scope != expectedScope {
		return nil, errors.New("invalid token scope")
	}
	return claims, nil
}

// RealIP extracts client IP while respecting TRUSTED_PROXIES (works with direct, single Caddy, or multi-hop relay).
func RealIP(r *http.Request, cfg *config.Config) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if cfg != nil && cfg.IsTrustedProxy(host) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
				return strings.TrimSpace(parts[0])
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return host
}

func (m *Manager) RequireAppAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authz := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(strings.ToLower(authz), "bearer ") {
			http.Error(w, `{"error":"missing bearer token"}`, http.StatusUnauthorized)
			return
		}
		raw := strings.TrimSpace(authz[7:])
		claims, err := m.ParseToken(raw, "app")
		if err != nil {
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}

		dev, err := m.store.GetDeviceByID(r.Context(), claims.DeviceID)
		if err != nil || dev.RevokedAt != nil || dev.UserID != claims.UserID {
			http.Error(w, `{"error":"device revoked or unknown"}`, http.StatusUnauthorized)
			return
		}
		user, err := m.store.GetUserByID(r.Context(), claims.UserID)
		if err != nil || user.Disabled {
			http.Error(w, `{"error":"account disabled"}`, http.StatusForbidden)
			return
		}

		ip := RealIP(r, m.cfg)
		_ = m.store.TouchDevice(r.Context(), dev.ID, ip)

		p := &Principal{
			UserID:        user.ID,
			FamilyID:      user.FamilyID,
			DeviceID:      dev.ID,
			DisplayName:   user.DisplayName,
			Role:          user.Role,
			CanInvite:     user.Role == "admin" || user.CanInvite,
			CanEditFamily: user.Role == "admin" || user.CanEditFamily,
			ClientIP:      ip,
		}
		ctx := context.WithValue(r.Context(), principalKey, p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *Manager) RequireAdminAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw string
		if c, err := r.Cookie("fa_admin_token"); err == nil && c.Value != "" {
			raw = c.Value
		} else if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
			raw = strings.TrimSpace(authz[7:])
		}
		if raw == "" {
			http.Error(w, `{"error":"admin authentication required"}`, http.StatusUnauthorized)
			return
		}
		claims, err := m.ParseToken(raw, "admin")
		if err != nil || claims.Role != "admin" {
			http.Error(w, `{"error":"invalid admin session"}`, http.StatusUnauthorized)
			return
		}
		user, err := m.store.GetUserByID(r.Context(), claims.UserID)
		if err != nil || user.Disabled || user.Role != "admin" {
			http.Error(w, `{"error":"admin account unavailable"}`, http.StatusForbidden)
			return
		}
		p := &Principal{
			UserID:        user.ID,
			FamilyID:      user.FamilyID,
			DisplayName:   user.DisplayName,
			Role:          user.Role,
			CanInvite:     true,
			CanEditFamily: true,
			ClientIP:      RealIP(r, m.cfg),
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
	})
}

func (m *Manager) RequireAppAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := PrincipalFromContext(r.Context())
		if !p.IsAdmin() {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.Error(w, `{"error":"需要家庭管理员权限"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) RequireAppCanInvite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := PrincipalFromContext(r.Context())
		if p == nil || (!p.IsAdmin() && !p.CanInvite) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			http.Error(w, `{"error":"您没有邀请新成员的权限，请联系家庭管理员开启"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func PrincipalFromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey).(*Principal)
	return p
}

// --- Zero-dependency RFC 6238 TOTP (2FA for Admin Web) ---

func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

func VerifyTOTP(secret, code string, now time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return false
	}
	step := now.UTC().Unix() / 30
	// Allow +-1 time window (30s drift)
	for offset := int64(-1); offset <= 1; offset++ {
		if computeTOTP(key, uint64(step+offset)) == code {
			return true
		}
	}
	return false
}

func computeTOTP(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off]&0x7f) << 24) |
		(uint32(sum[off+1]) << 16) |
		(uint32(sum[off+2]) << 8) |
		uint32(sum[off+3])
	return fmt.Sprintf("%06d", bin%1000000)
}
