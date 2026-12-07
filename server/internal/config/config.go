package config

import (
	"bufio"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	APIListenAddr   string
	AdminListenAddr string
	TrustedProxies  []netip.Prefix

	DataDir                 string
	BackupDefaultPassphrase string

	JWTSecret          string
	InitAdminUsername  string
	InitAdminPassword  string
	JWTAccessTTLMin    int
	JWTRefreshTTLDays  int

	GeminiAPIKey    string
	GeminiBaseURL   string
	DefaultModel    string
	MaxVideoSeconds int
	MaxImageMB      int
	MaxVideoMB      int
	MaxAudioSeconds int

	DailyBudgetSoftUSD   float64
	DailyBudgetHardUSD   float64
	MonthlyBudgetSoftUSD float64
	MonthlyBudgetHardUSD float64

	ToolWebSearchEnabled      bool
	ToolHKTransitEnabled      bool
	ToolHKWeatherEnabled      bool
	ToolFXRateEnabled         bool
	ToolCN12306ClientEnabled  bool
	ToolCNTransitEnabled      bool
	AmapWebAPIKey             string
}

// Load reads an optional .env file (without overriding existing OS env vars) and populates Config.
func Load(envFile string) (*Config, error) {
	if envFile != "" {
		_ = loadDotEnv(envFile)
	} else {
		// Try ./.env automatically if present
		if _, err := os.Stat(".env"); err == nil {
			_ = loadDotEnv(".env")
		}
	}

	dataDir := getEnv("DATA_DIR", "./dev-data")
	absDataDir, err := filepath.Abs(dataDir)
	if err == nil {
		dataDir = absDataDir
	}

	cfg := &Config{
		APIListenAddr:   getEnv("API_LISTEN_ADDR", "127.0.0.1:8080"),
		AdminListenAddr: getEnv("ADMIN_LISTEN_ADDR", "127.0.0.1:8081"),
		TrustedProxies:  parseTrustedProxies(getEnv("TRUSTED_PROXIES", "127.0.0.1,::1")),

		DataDir:                 dataDir,
		BackupDefaultPassphrase: strings.TrimSpace(os.Getenv("BACKUP_DEFAULT_PASSPHRASE")),

		JWTSecret:         strings.TrimSpace(os.Getenv("JWT_SECRET")),
		InitAdminUsername: getEnv("INIT_ADMIN_USERNAME", "admin"),
		InitAdminPassword: strings.TrimSpace(os.Getenv("INIT_ADMIN_PASSWORD")),
		JWTAccessTTLMin:   getEnvInt("JWT_ACCESS_TTL_MIN", 30),
		JWTRefreshTTLDays: getEnvInt("JWT_REFRESH_TTL_DAYS", 30),

		GeminiAPIKey:    strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiBaseURL:   strings.TrimRight(getEnv("GEMINI_BASE_URL", "https://generativelanguage.googleapis.com"), "/"),
		DefaultModel:    getEnv("DEFAULT_MODEL", "gemini-2.5-flash"),
		MaxVideoSeconds: getEnvInt("MAX_VIDEO_SECONDS", 20),
		MaxImageMB:      getEnvInt("MAX_IMAGE_MB", 4),
		MaxVideoMB:      getEnvInt("MAX_VIDEO_MB", 12),
		MaxAudioSeconds: getEnvInt("MAX_AUDIO_SECONDS", 30),

		DailyBudgetSoftUSD:   getEnvFloat("DAILY_BUDGET_SOFT_USD", 0.35),
		DailyBudgetHardUSD:   getEnvFloat("DAILY_BUDGET_HARD_USD", 0.60),
		MonthlyBudgetSoftUSD: getEnvFloat("MONTHLY_BUDGET_SOFT_USD", 7.00),
		MonthlyBudgetHardUSD: getEnvFloat("MONTHLY_BUDGET_HARD_USD", 8.50),

		ToolWebSearchEnabled:     getEnvBool("TOOL_WEB_SEARCH_ENABLED", true),
		ToolHKTransitEnabled:     getEnvBool("TOOL_HK_TRANSIT_ENABLED", true),
		ToolHKWeatherEnabled:     getEnvBool("TOOL_HK_WEATHER_ENABLED", true),
		ToolFXRateEnabled:        getEnvBool("TOOL_FX_RATE_ENABLED", true),
		ToolCN12306ClientEnabled: getEnvBool("TOOL_CN_12306_CLIENT_ENABLED", true),
		ToolCNTransitEnabled:     getEnvBool("TOOL_CN_TRANSIT_ENABLED", false),
		AmapWebAPIKey:            strings.TrimSpace(os.Getenv("AMAP_WEB_API_KEY")),
	}
	return cfg, nil
}

func (c *Config) IsTrustedProxy(ipStr string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	for _, p := range c.TrustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		val = strings.Trim(val, `"'`)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

func parseTrustedProxies(raw string) []netip.Prefix {
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		s := strings.TrimSpace(item)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			if p, err := netip.ParsePrefix(s); err == nil {
				out = append(out, p)
			}
			continue
		}
		if addr, err := netip.ParseAddr(s); err == nil {
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return out
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvFloat(key string, fallback float64) float64 {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b
		}
	}
	return fallback
}
