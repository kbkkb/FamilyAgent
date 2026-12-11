package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func dedupStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func clampNonNegPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	val := *v
	if val < 0 {
		val = 0
	}
	return &val
}

func sanitizeModelPrices(in map[string]ModelPrice) map[string]ModelPrice {
	out := make(map[string]ModelPrice)
	for rawKey, mp := range in {
		k := strings.TrimSpace(rawKey)
		if k == "" {
			continue
		}
		clean := ModelPrice{
			InputPerM:  clampNonNegPtr(mp.InputPerM),
			OutputPerM: clampNonNegPtr(mp.OutputPerM),
			PerMChars:  clampNonNegPtr(mp.PerMChars),
			PerImage:   clampNonNegPtr(mp.PerImage),
		}
		if clean.InputPerM == nil && clean.OutputPerM == nil && clean.PerMChars == nil && clean.PerImage == nil {
			continue
		}
		out[k] = clean
	}
	return out
}

func hydrateProvider(p *Provider, keysJSON, modelsJSON, pricesJSON, extraJSON string) {
	p.Kind = NormalizeProviderKind(p.Kind)

	var keys []string
	_ = json.Unmarshal([]byte(keysJSON), &keys)
	if strings.TrimSpace(p.APIKey) != "" {
		keys = append([]string{strings.TrimSpace(p.APIKey)}, keys...)
	}
	p.APIKeys = dedupStrings(keys)
	if len(p.APIKeys) > 0 {
		p.APIKey = p.APIKeys[0]
		p.HasAPIKey = true
		p.APIKeyMasked = MaskSecret(p.APIKeys[0])
	} else {
		p.APIKey = ""
		p.HasAPIKey = false
		p.APIKeyMasked = ""
	}
	p.KeyCount = len(p.APIKeys)
	p.APIKeysMasked = make([]string, 0, len(p.APIKeys))
	for _, k := range p.APIKeys {
		p.APIKeysMasked = append(p.APIKeysMasked, MaskSecret(k))
	}

	var models []string
	_ = json.Unmarshal([]byte(modelsJSON), &models)
	if strings.TrimSpace(p.DefaultModel) != "" {
		models = append([]string{strings.TrimSpace(p.DefaultModel)}, models...)
	}
	p.Models = dedupStrings(models)
	if len(p.Models) > 0 {
		p.DefaultModel = p.Models[0]
	}

	var prices map[string]ModelPrice
	if strings.TrimSpace(pricesJSON) != "" {
		_ = json.Unmarshal([]byte(pricesJSON), &prices)
	}
	p.ModelPrices = sanitizeModelPrices(prices)

	var extra map[string]any
	if strings.TrimSpace(extraJSON) != "" {
		_ = json.Unmarshal([]byte(extraJSON), &extra)
	}
	if extra == nil {
		extra = make(map[string]any)
	}
	p.Extra = extra
}

const providerSelectCols = `id, kind, name, protocol, base_url, api_key, api_keys_json, default_model, models_json, model_prices_json, extra_json, priority,
	input_price_per_m, output_price_per_m,
	supports_audio, supports_video, supports_web_search, is_active, enabled, created_at, updated_at`

func scanProvider(scan func(dest ...any) error) (Provider, error) {
	var p Provider
	var keysJSON, modelsJSON, pricesJSON, extraJSON string
	var sa, sv, sw, act, en int
	if err := scan(
		&p.ID, &p.Kind, &p.Name, &p.Protocol, &p.BaseURL, &p.APIKey, &keysJSON,
		&p.DefaultModel, &modelsJSON, &pricesJSON, &extraJSON, &p.Priority,
		&p.InputPricePerM, &p.OutputPricePerM, &sa, &sv, &sw, &act, &en,
		&p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return Provider{}, err
	}
	p.SupportsAudio = sa == 1
	p.SupportsVideo = sv == 1
	p.SupportsWebSearch = sw == 1
	p.IsActive = act == 1
	p.Enabled = en == 1
	hydrateProvider(&p, keysJSON, modelsJSON, pricesJSON, extraJSON)
	return p, nil
}

func (s *Store) ListProviders(ctx context.Context) ([]Provider, error) {
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT `+providerSelectCols+`
		FROM providers
		ORDER BY kind ASC, enabled DESC, priority ASC, is_active DESC, created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Provider
	for rows.Next() {
		p, err := scanProvider(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ListProvidersByKind(ctx context.Context, kind string) ([]Provider, error) {
	k := NormalizeProviderKind(kind)
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT `+providerSelectCols+`
		FROM providers
		WHERE kind = ?
		ORDER BY enabled DESC, priority ASC, is_active DESC, created_at ASC
	`, k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Provider
	for rows.Next() {
		p, err := scanProvider(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListEnabledProvidersByKind returns all enabled providers for the given capability kind ordered by priority ascending (1 = highest).
func (s *Store) ListEnabledProvidersByKind(ctx context.Context, kind string) ([]Provider, error) {
	all, err := s.ListProvidersByKind(ctx, kind)
	if err != nil {
		return nil, err
	}
	var out []Provider
	for _, p := range all {
		if p.Enabled && len(p.Models) > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// ListEnabledProvidersByPriority returns all enabled chat providers ordered by priority ascending (1 = highest).
func (s *Store) ListEnabledProvidersByPriority(ctx context.Context) ([]Provider, error) {
	return s.ListEnabledProvidersByKind(ctx, ProviderKindChat)
}

func (s *Store) GetProviderByID(ctx context.Context, id string) (*Provider, error) {
	p, err := scanProvider(s.SQL.QueryRowContext(ctx, `SELECT `+providerSelectCols+` FROM providers WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetActiveProviderByKind(ctx context.Context, kind string) (*Provider, error) {
	list, err := s.ListEnabledProvidersByKind(ctx, kind)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	p := list[0]
	return &p, nil
}

// GetActiveProvider returns the #1 highest-priority enabled chat provider.
func (s *Store) GetActiveProvider(ctx context.Context) (*Provider, error) {
	return s.GetActiveProviderByKind(ctx, ProviderKindChat)
}

func (s *Store) UpsertProvider(ctx context.Context, p *Provider) error {
	now := time.Now().UTC()
	var prev *Provider
	if strings.TrimSpace(p.ID) == "" {
		p.ID = NewID("prv")
		p.CreatedAt = now
	} else {
		if existing, err := s.GetProviderByID(ctx, p.ID); err == nil {
			prev = existing
			p.CreatedAt = existing.CreatedAt
		} else {
			p.CreatedAt = now
		}
	}

	if strings.TrimSpace(p.Kind) == "" && prev != nil {
		p.Kind = prev.Kind
	}
	p.Kind = NormalizeProviderKind(p.Kind)

	// Merge multi-key pool: if caller left keys empty on edit, preserve previous key pool!
	keys := dedupStrings(append([]string{p.APIKey}, p.APIKeys...))
	if len(keys) == 0 && prev != nil {
		keys = prev.APIKeys
	}
	p.APIKeys = keys
	if len(keys) > 0 {
		p.APIKey = keys[0]
	} else {
		p.APIKey = ""
	}

	// Ordered model list (first model is primary default_model)
	models := dedupStrings(append(p.Models, p.DefaultModel))
	if len(p.Models) > 0 {
		models = dedupStrings(p.Models)
	}
	p.Models = models
	if len(models) > 0 {
		p.DefaultModel = models[0]
	}

	if p.ModelPrices == nil && prev != nil {
		p.ModelPrices = prev.ModelPrices
	}
	p.ModelPrices = sanitizeModelPrices(p.ModelPrices)

	if p.Extra == nil && prev != nil {
		p.Extra = prev.Extra
	}
	if p.Extra == nil {
		p.Extra = make(map[string]any)
	}

	if p.Protocol != "openai" && p.Protocol != "gemini" {
		if p.Kind == ProviderKindTTS || p.Kind == ProviderKindImage {
			p.Protocol = "openai"
		} else {
			p.Protocol = "gemini"
		}
	}
	if p.Priority <= 0 {
		if prev != nil && prev.Priority > 0 && prev.Kind == p.Kind {
			p.Priority = prev.Priority
		} else {
			var maxP int
			_ = s.SQL.QueryRowContext(ctx, `SELECT COALESCE(MAX(priority), 0) FROM providers WHERE kind = ?`, p.Kind).Scan(&maxP)
			p.Priority = maxP + 1
		}
	}

	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	p.UpdatedAt = now

	keysJSON, _ := json.Marshal(p.APIKeys)
	modelsJSON, _ := json.Marshal(p.Models)
	pricesJSON, _ := json.Marshal(p.ModelPrices)
	extraJSON, _ := json.Marshal(p.Extra)

	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}

	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if p.IsActive {
		var minP int
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MIN(priority), 1) FROM providers WHERE kind = ? AND id != ?`, p.Kind, p.ID).Scan(&minP)
		if p.Priority >= minP && minP > 1 {
			p.Priority = minP - 1
		} else if minP <= 1 {
			_, _ = tx.ExecContext(ctx, `UPDATE providers SET priority = priority + 1 WHERE kind = ? AND id != ?`, p.Kind, p.ID)
			p.Priority = 1
		}
		_, _ = tx.ExecContext(ctx, `UPDATE providers SET is_active = 0 WHERE kind = ?`, p.Kind)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO providers (id, kind, name, protocol, base_url, api_key, api_keys_json, default_model, models_json, model_prices_json, extra_json, priority,
		                       input_price_per_m, output_price_per_m,
		                       supports_audio, supports_video, supports_web_search, is_active, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			kind = excluded.kind,
			name = excluded.name,
			protocol = excluded.protocol,
			base_url = excluded.base_url,
			api_key = excluded.api_key,
			api_keys_json = excluded.api_keys_json,
			default_model = excluded.default_model,
			models_json = excluded.models_json,
			model_prices_json = excluded.model_prices_json,
			extra_json = excluded.extra_json,
			priority = excluded.priority,
			input_price_per_m = excluded.input_price_per_m,
			output_price_per_m = excluded.output_price_per_m,
			supports_audio = excluded.supports_audio,
			supports_video = excluded.supports_video,
			supports_web_search = excluded.supports_web_search,
			is_active = excluded.is_active,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, p.ID, p.Kind, strings.TrimSpace(p.Name), p.Protocol, p.BaseURL, p.APIKey, string(keysJSON),
		p.DefaultModel, string(modelsJSON), string(pricesJSON), string(extraJSON), p.Priority,
		p.InputPricePerM, p.OutputPricePerM, b2i(p.SupportsAudio), b2i(p.SupportsVideo), b2i(p.SupportsWebSearch),
		b2i(p.IsActive), b2i(p.Enabled), p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	hydrateProvider(p, string(keysJSON), string(modelsJSON), string(pricesJSON), string(extraJSON))
	return nil
}

// ReorderProviders assigns consecutive priorities 1..N according to the supplied provider ID order.
func (s *Store) ReorderProviders(ctx context.Context, orderedIDs []string) error {
	tx, err := s.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range orderedIDs {
		isAct := 0
		if i == 0 {
			isAct = 1
		}
		if _, err := tx.ExecContext(ctx, `UPDATE providers SET priority = ?, is_active = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, i+1, isAct, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SetProviderEnabled(ctx context.Context, id string, enabled bool) error {
	v := 0
	if enabled {
		v = 1
	}
	_, err := s.SQL.ExecContext(ctx, `UPDATE providers SET enabled = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, v, id)
	return err
}

func (s *Store) SetActiveProvider(ctx context.Context, id string) error {
	target, err := s.GetProviderByID(ctx, id)
	if err != nil {
		return err
	}
	sameKind, err := s.ListProvidersByKind(ctx, target.Kind)
	if err != nil {
		return err
	}
	ordered := []string{id}
	for _, p := range sameKind {
		if p.ID == id {
			continue
		}
		ordered = append(ordered, p.ID)
	}
	if err := s.SetProviderEnabled(ctx, id, true); err != nil {
		return err
	}
	return s.ReorderProviders(ctx, ordered)
}

func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	_, err := s.SQL.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, id)
	return err
}

func (s *Store) SeedInitialProvider(ctx context.Context, geminiBaseURL, geminiKey, defaultModel string) error {
	var cnt int
	if err := s.SQL.QueryRowContext(ctx, `SELECT COUNT(1) FROM providers WHERE kind = ?`, ProviderKindChat).Scan(&cnt); err != nil || cnt > 0 {
		return err
	}
	if strings.TrimSpace(geminiKey) == "" {
		return nil
	}
	if defaultModel == "" {
		defaultModel = "gemini-2.5-flash"
	}
	if geminiBaseURL == "" {
		geminiBaseURL = "https://generativelanguage.googleapis.com"
	}
	return s.UpsertProvider(ctx, &Provider{
		Kind:              ProviderKindChat,
		Name:              "Google Gemini",
		Protocol:          "gemini",
		BaseURL:           geminiBaseURL,
		APIKeys:           []string{geminiKey},
		Models:            []string{defaultModel},
		Priority:          1,
		InputPricePerM:    0.30,
		OutputPricePerM:   2.50,
		SupportsAudio:     true,
		SupportsVideo:     true,
		SupportsWebSearch: true,
		IsActive:          true,
		Enabled:           true,
	})
}
