package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type MemberProfile struct {
	UserID                string     `json:"user_id"`
	FamilyID              string     `json:"family_id"`
	UserDisplayName       string     `json:"user_display_name,omitempty"`
	UserRole              string     `json:"user_role,omitempty"`
	Summary               string     `json:"summary"`
	Habits                []string   `json:"habits"`
	Preferences           []string   `json:"preferences"`
	RecentTopics          []string   `json:"recent_topics"`
	ManualNotes           string     `json:"manual_notes"`
	AutoInject            bool       `json:"auto_inject"`
	MessageCountAtSummary int        `json:"message_count_at_summary"`
	TotalUserMessages     int        `json:"total_user_messages"`
	TotalConversations    int        `json:"total_conversations"`
	LastSummarizedAt      *time.Time `json:"last_summarized_at,omitempty"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

func decodeStringSlice(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	if out == nil {
		return []string{}
	}
	return dedupStrings(out)
}

func (s *Store) GetMemberProfile(ctx context.Context, userID string) (*MemberProfile, error) {
	var p MemberProfile
	var habitsJSON, prefsJSON, topicsJSON string
	var autoInj int
	var lastSum sql.NullTime
	err := s.SQL.QueryRowContext(ctx, `
		SELECT user_id, family_id, summary, habits_json, preferences_json, recent_topics_json,
		       manual_notes, auto_inject, message_count_at_summary, last_summarized_at, updated_at
		FROM member_profiles WHERE user_id = ?
	`, userID).Scan(
		&p.UserID, &p.FamilyID, &p.Summary, &habitsJSON, &prefsJSON, &topicsJSON,
		&p.ManualNotes, &autoInj, &p.MessageCountAtSummary, &lastSum, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Habits = decodeStringSlice(habitsJSON)
	p.Preferences = decodeStringSlice(prefsJSON)
	p.RecentTopics = decodeStringSlice(topicsJSON)
	p.AutoInject = autoInj == 1
	if lastSum.Valid {
		t := lastSum.Time
		p.LastSummarizedAt = &t
	}
	return &p, nil
}

// ListFamilyMemberProfiles lists every family member along with their backend profile summary and total backend archive counts.
func (s *Store) ListFamilyMemberProfiles(ctx context.Context, familyID string) ([]MemberProfile, error) {
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT u.id, u.family_id, u.display_name, u.role,
		       COALESCE(mp.summary, ''), COALESCE(mp.habits_json, '[]'), COALESCE(mp.preferences_json, '[]'),
		       COALESCE(mp.recent_topics_json, '[]'), COALESCE(mp.manual_notes, ''),
		       COALESCE(mp.auto_inject, 1), COALESCE(mp.message_count_at_summary, 0),
		       mp.last_summarized_at, mp.updated_at, u.created_at,
		       (SELECT COUNT(1) FROM messages m WHERE m.user_id = u.id AND m.role = 'user') AS total_user_msgs,
		       (SELECT COUNT(1) FROM conversations c WHERE c.user_id = u.id) AS total_convs
		FROM users u
		LEFT JOIN member_profiles mp ON mp.user_id = u.id
		WHERE u.family_id = ?
		ORDER BY u.created_at ASC
	`, familyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MemberProfile
	for rows.Next() {
		var p MemberProfile
		var habitsJSON, prefsJSON, topicsJSON string
		var autoInj int
		var lastSum, profUpdated, userCreated sql.NullTime
		if err := rows.Scan(
			&p.UserID, &p.FamilyID, &p.UserDisplayName, &p.UserRole,
			&p.Summary, &habitsJSON, &prefsJSON,
			&topicsJSON, &p.ManualNotes,
			&autoInj, &p.MessageCountAtSummary,
			&lastSum, &profUpdated, &userCreated,
			&p.TotalUserMessages, &p.TotalConversations,
		); err != nil {
			return nil, err
		}
		if profUpdated.Valid {
			p.UpdatedAt = profUpdated.Time
		} else if userCreated.Valid {
			p.UpdatedAt = userCreated.Time
		}
		p.Habits = decodeStringSlice(habitsJSON)
		p.Preferences = decodeStringSlice(prefsJSON)
		p.RecentTopics = decodeStringSlice(topicsJSON)
		p.AutoInject = autoInj == 1
		if lastSum.Valid {
			t := lastSum.Time
			p.LastSummarizedAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveAISummaryProfile upserts AI-extracted habits and summary while preserving admin manual_notes and auto_inject.
func (s *Store) SaveAISummaryProfile(ctx context.Context, p *MemberProfile) error {
	now := time.Now().UTC()
	habitsB, _ := json.Marshal(dedupStrings(p.Habits))
	prefsB, _ := json.Marshal(dedupStrings(p.Preferences))
	topicsB, _ := json.Marshal(dedupStrings(p.RecentTopics))
	_, err := s.SQL.ExecContext(ctx, `
		INSERT INTO member_profiles (
			user_id, family_id, summary, habits_json, preferences_json, recent_topics_json,
			manual_notes, auto_inject, message_count_at_summary, last_summarized_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, '', 1, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			summary = excluded.summary,
			habits_json = excluded.habits_json,
			preferences_json = excluded.preferences_json,
			recent_topics_json = excluded.recent_topics_json,
			message_count_at_summary = excluded.message_count_at_summary,
			last_summarized_at = excluded.last_summarized_at,
			updated_at = excluded.updated_at
	`, p.UserID, p.FamilyID, strings.TrimSpace(p.Summary), string(habitsB), string(prefsB), string(topicsB),
		p.MessageCountAtSummary, now, now)
	return err
}

// UpdateMemberProfileManual saves admin-edited notes, optional edited summary, and auto_inject toggle.
func (s *Store) UpdateMemberProfileManual(ctx context.Context, userID, familyID, summary, manualNotes string, autoInject bool) error {
	now := time.Now().UTC()
	ai := 0
	if autoInject {
		ai = 1
	}
	_, err := s.SQL.ExecContext(ctx, `
		INSERT INTO member_profiles (
			user_id, family_id, summary, manual_notes, auto_inject, updated_at
		) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			summary = excluded.summary,
			manual_notes = excluded.manual_notes,
			auto_inject = excluded.auto_inject,
			updated_at = excluded.updated_at
	`, userID, familyID, strings.TrimSpace(summary), strings.TrimSpace(manualNotes), ai, now)
	return err
}

func (s *Store) CountUserMessages(ctx context.Context, userID string) (int, error) {
	var cnt int
	err := s.SQL.QueryRowContext(ctx, `SELECT COUNT(1) FROM messages WHERE user_id = ? AND role = 'user'`, userID).Scan(&cnt)
	return cnt, err
}

// ListRecentMemberMessages returns recent messages across ALL backend conversations of a member
// (including conversations hidden/deleted on the mobile frontend), ordered oldest-to-newest.
func (s *Store) ListRecentMemberMessages(ctx context.Context, userID string, limit int) ([]Message, error) {
	if limit <= 0 || limit > 120 {
		limit = 48
	}
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT id, conversation_id, user_id, family_id, role, content, media_meta_json, tool_calls_json, model, prompt_tokens, output_tokens, cost_usd, created_at
		FROM (
			SELECT id, conversation_id, user_id, family_id, role, content, media_meta_json, tool_calls_json, model, prompt_tokens, output_tokens, cost_usd, created_at
			FROM messages
			WHERE user_id = ? AND role IN ('user', 'assistant') AND TRIM(content) != ''
			ORDER BY created_at DESC
			LIMIT ?
		) ORDER BY created_at ASC
	`, userID, limit)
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
