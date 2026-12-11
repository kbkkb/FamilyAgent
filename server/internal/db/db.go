package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

type Store struct {
	SQL    *sql.DB
	DBPath string
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS families (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	username TEXT UNIQUE,
	display_name TEXT NOT NULL,
	role TEXT NOT NULL CHECK(role IN ('admin', 'member')),
	password_hash TEXT NOT NULL DEFAULT '',
	totp_secret TEXT NOT NULL DEFAULT '',
	totp_enabled INTEGER NOT NULL DEFAULT 0,
	disabled INTEGER NOT NULL DEFAULT 0,
	can_invite INTEGER NOT NULL DEFAULT 0,
	can_edit_family INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS devices (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	device_name TEXT NOT NULL,
	device_fingerprint TEXT NOT NULL,
	refresh_token_hash TEXT NOT NULL,
	last_ip TEXT NOT NULL DEFAULT '',
	last_seen_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	revoked_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_devices_user ON devices(user_id);
CREATE INDEX IF NOT EXISTS idx_devices_family ON devices(family_id);

CREATE TABLE IF NOT EXISTS invite_codes (
	code TEXT PRIMARY KEY,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	display_name_hint TEXT NOT NULL DEFAULT '',
	role TEXT NOT NULL DEFAULT 'member' CHECK(role IN ('admin', 'member')),
	target_user_id TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL,
	expires_at DATETIME NOT NULL,
	used_by TEXT,
	used_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS conversations (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	pinned INTEGER NOT NULL DEFAULT 0,
	user_deleted_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_conv_user_updated ON conversations(user_id, pinned DESC, updated_at DESC);

CREATE TABLE IF NOT EXISTS messages (
	id TEXT PRIMARY KEY,
	conversation_id TEXT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	role TEXT NOT NULL CHECK(role IN ('user', 'assistant', 'tool')),
	content TEXT NOT NULL DEFAULT '',
	media_meta_json TEXT NOT NULL DEFAULT '[]',
	tool_calls_json TEXT NOT NULL DEFAULT '[]',
	model TEXT NOT NULL DEFAULT '',
	prompt_tokens INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	cost_usd REAL NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_msg_conv_created ON messages(conversation_id, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_msg_family_created ON messages(family_id, created_at DESC);

CREATE TABLE IF NOT EXISTS shared_memories (
	id TEXT PRIMARY KEY,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	category TEXT NOT NULL CHECK(category IN ('place', 'preference', 'note')),
	title TEXT NOT NULL,
	region TEXT NOT NULL DEFAULT 'ALL' CHECK(region IN ('ALL', 'CN', 'HK')),
	content TEXT NOT NULL,
	updated_by TEXT NOT NULL DEFAULT '',
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_mem_family ON shared_memories(family_id, category, updated_at DESC);

CREATE TABLE IF NOT EXISTS shared_trips (
	id TEXT PRIMARY KEY,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	trip_date TEXT NOT NULL,
	origin TEXT NOT NULL DEFAULT '',
	destination TEXT NOT NULL DEFAULT '',
	train_or_flight TEXT NOT NULL DEFAULT '',
	passenger_note TEXT NOT NULL DEFAULT '',
	details TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_trips_family_date ON shared_trips(family_id, trip_date ASC);

CREATE TABLE IF NOT EXISTS usage_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	conversation_id TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT '',
	provider_name TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL,
	prompt_tokens INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	estimated_usd REAL NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_usage_family_date ON usage_logs(family_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_usage_user_date ON usage_logs(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_usage_family_model_date ON usage_logs(family_id, model, created_at DESC);

CREATE TABLE IF NOT EXISTS app_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS providers (
	id TEXT PRIMARY KEY,
	kind TEXT NOT NULL DEFAULT 'chat',
	name TEXT NOT NULL,
	protocol TEXT NOT NULL CHECK(protocol IN ('gemini', 'openai')),
	base_url TEXT NOT NULL,
	api_key TEXT NOT NULL DEFAULT '',
	api_keys_json TEXT NOT NULL DEFAULT '[]',
	default_model TEXT NOT NULL,
	models_json TEXT NOT NULL DEFAULT '[]',
	model_prices_json TEXT NOT NULL DEFAULT '{}',
	extra_json TEXT NOT NULL DEFAULT '{}',
	priority INTEGER NOT NULL DEFAULT 10,
	input_price_per_m REAL NOT NULL DEFAULT 0.30,
	output_price_per_m REAL NOT NULL DEFAULT 2.50,
	supports_audio INTEGER NOT NULL DEFAULT 0,
	supports_video INTEGER NOT NULL DEFAULT 0,
	supports_web_search INTEGER NOT NULL DEFAULT 0,
	is_active INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS member_profiles (
	user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	summary TEXT NOT NULL DEFAULT '',
	habits_json TEXT NOT NULL DEFAULT '[]',
	preferences_json TEXT NOT NULL DEFAULT '[]',
	recent_topics_json TEXT NOT NULL DEFAULT '[]',
	manual_notes TEXT NOT NULL DEFAULT '',
	auto_inject INTEGER NOT NULL DEFAULT 1,
	message_count_at_summary INTEGER NOT NULL DEFAULT 0,
	last_summarized_at DATETIME,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_profiles_family ON member_profiles(family_id);

CREATE TABLE IF NOT EXISTS transit_favorites (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK(kind IN ('stop', 'route_stop', 'route')),
	provider TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	stop_id TEXT NOT NULL DEFAULT '',
	stop_name TEXT NOT NULL DEFAULT '',
	route TEXT NOT NULL DEFAULT '',
	direction TEXT NOT NULL DEFAULT '',
	service_type TEXT NOT NULL DEFAULT '1',
	destination TEXT NOT NULL DEFAULT '',
	label TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_transit_fav_user ON transit_favorites(user_id, created_at DESC);
`

var providerMigrations = []string{
	`ALTER TABLE providers ADD COLUMN api_keys_json TEXT NOT NULL DEFAULT '[]'`,
	`ALTER TABLE providers ADD COLUMN models_json TEXT NOT NULL DEFAULT '[]'`,
	`ALTER TABLE providers ADD COLUMN priority INTEGER NOT NULL DEFAULT 10`,
	`UPDATE providers SET priority = 1 WHERE is_active = 1 AND priority = 10 AND NOT EXISTS (SELECT 1 FROM providers WHERE priority = 1)`,
	`ALTER TABLE conversations ADD COLUMN user_deleted_at DATETIME`,
	`ALTER TABLE users ADD COLUMN can_invite INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE users ADD COLUMN can_edit_family INTEGER NOT NULL DEFAULT 1`,
	`UPDATE users SET can_invite = 1, can_edit_family = 1 WHERE role = 'admin'`,
	`ALTER TABLE providers ADD COLUMN kind TEXT NOT NULL DEFAULT 'chat'`,
	`ALTER TABLE providers ADD COLUMN model_prices_json TEXT NOT NULL DEFAULT '{}'`,
	`ALTER TABLE providers ADD COLUMN extra_json TEXT NOT NULL DEFAULT '{}'`,
	`CREATE INDEX IF NOT EXISTS idx_providers_kind_prio ON providers(kind, enabled DESC, priority ASC)`,
	`ALTER TABLE invite_codes ADD COLUMN target_user_id TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE usage_logs ADD COLUMN kind TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE usage_logs ADD COLUMN provider_name TEXT NOT NULL DEFAULT ''`,
	`CREATE INDEX IF NOT EXISTS idx_usage_family_model_date ON usage_logs(family_id, model, created_at DESC)`,
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "familyagent.db")
	// modernc.org/sqlite supports standard file paths cleanly across Windows & Linux.
	dsn := dbPath + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_pragma=cache_size(-8000)"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite WAL works best with a modest connection pool and serialized writes.
	sqlDB.SetMaxOpenConns(4)
	sqlDB.SetMaxIdleConns(2)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if _, err := sqlDB.Exec(schemaSQL); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	// Idempotent column migrations for existing SQLite databases
	for _, stmt := range providerMigrations {
		_, _ = sqlDB.Exec(stmt)
	}
	return &Store{SQL: sqlDB, DBPath: dbPath}, nil
}

func (s *Store) Close() error {
	if s == nil || s.SQL == nil {
		return nil
	}
	return s.SQL.Close()
}

// VacuumBackup creates a consistent online hot backup snapshot using SQLite's VACUUM INTO.
func (s *Store) VacuumBackup(ctx context.Context, destPath string) error {
	absDest, err := filepath.Abs(destPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(absDest), 0o700); err != nil {
		return err
	}
	_ = os.Remove(absDest)
	escaped := strings.ReplaceAll(absDest, "'", "''")
	_, err = s.SQL.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", escaped))
	return err
}
