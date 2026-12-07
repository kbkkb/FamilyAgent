package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestLegacyProvidersSchemaMigration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "familyagent.db")

	// Simulate an older DB before api_keys_json / models_json / priority columns existed
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open legacy sqlite: %v", err)
	}
	_, err = raw.Exec(`
		CREATE TABLE providers (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			protocol TEXT NOT NULL DEFAULT 'gemini',
			base_url TEXT NOT NULL,
			api_key TEXT NOT NULL DEFAULT '',
			default_model TEXT NOT NULL,
			input_price_per_m REAL NOT NULL DEFAULT 0.30,
			output_price_per_m REAL NOT NULL DEFAULT 2.50,
			supports_audio INTEGER NOT NULL DEFAULT 1,
			supports_video INTEGER NOT NULL DEFAULT 1,
			supports_web_search INTEGER NOT NULL DEFAULT 1,
			is_active INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		INSERT INTO providers (id, name, protocol, base_url, api_key, default_model, is_active, enabled)
		VALUES ('prv_legacy_1', 'Legacy Gemini', 'gemini', 'https://generativelanguage.googleapis.com', 'AIza-legacy-key', 'gemini-2.5-flash', 1, 1);
	`)
	if err != nil {
		t.Fatalf("seed legacy table: %v", err)
	}
	_ = raw.Close()

	// Re-open with current db.Open (must execute ALTER TABLE migrations seamlessly)
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("db.Open migration failed: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	list, err := store.ListProviders(ctx)
	if err != nil {
		t.Fatalf("ListProviders failed: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 migrated provider, got %d", len(list))
	}
	p := list[0]
	if len(p.APIKeys) != 1 || p.APIKeys[0] != "AIza-legacy-key" {
		t.Fatalf("expected legacy api_key hydrated into APIKeys, got %+v", p.APIKeys)
	}
	if len(p.Models) != 1 || p.Models[0] != "gemini-2.5-flash" {
		t.Fatalf("expected legacy default_model hydrated into Models, got %+v", p.Models)
	}
	if p.Priority != 1 || !p.Enabled || !p.IsActive {
		t.Fatalf("unexpected migrated flags: priority=%d enabled=%v active=%v", p.Priority, p.Enabled, p.IsActive)
	}
}
