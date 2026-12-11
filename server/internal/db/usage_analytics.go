package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type UsageRecord struct {
	FamilyID       string
	UserID         string
	ConversationID string
	Kind           string // "chat" | "image" | "tts" | "profile"
	ProviderName   string
	Model          string
	PromptTokens   int
	OutputTokens   int
	EstimatedUSD   float64
}

type UsageQueryFilter struct {
	FamilyID    string
	UserID      string
	Model       string
	Kind        string // "" | "chat" | "image" | "tts" | "profile"
	Keyword     string
	FromUTC     *time.Time
	ToUTC       *time.Time // exclusive upper bound
	TZOffsetMin int
	Limit       int
	Offset      int
}

type UsageTotals struct {
	Requests      int     `json:"requests"`
	PromptTokens  int64   `json:"prompt_tokens"`
	OutputTokens  int64   `json:"output_tokens"`
	TotalTokens   int64   `json:"total_tokens"`
	ImageRequests int     `json:"image_requests"`
	TTSChars      int64   `json:"tts_chars"`
	EstimatedUSD  float64 `json:"estimated_usd"`
}

type ModelUsageBreakdown struct {
	Model        string  `json:"model"`
	Kind         string  `json:"kind"`
	ProviderName string  `json:"provider_name"`
	Requests     int     `json:"requests"`
	PromptTokens int64   `json:"prompt_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	EstimatedUSD float64 `json:"estimated_usd"`
	LastUsedAt   string  `json:"last_used_at"`
}

type UsageLogEntry struct {
	ID                int64   `json:"id"`
	CreatedAt         string  `json:"created_at"`
	UserID            string  `json:"user_id"`
	UserDisplayName   string  `json:"user_display_name"`
	ConversationID    string  `json:"conversation_id,omitempty"`
	ConversationTitle string  `json:"conversation_title,omitempty"`
	Kind              string  `json:"kind"`
	ProviderName      string  `json:"provider_name,omitempty"`
	Model             string  `json:"model"`
	PromptTokens      int     `json:"prompt_tokens"`
	OutputTokens      int     `json:"output_tokens"`
	EstimatedUSD      float64 `json:"estimated_usd"`
}

type UsageReport struct {
	Totals          UsageTotals           `json:"totals"`
	ByModel         []ModelUsageBreakdown `json:"by_model"`
	ByUser          []MemberUsage         `json:"by_user"`
	ByDay           []DailyUsage          `json:"by_day"`
	AvailableModels []string              `json:"available_models"`
	Items           []UsageLogEntry       `json:"items"`
	TotalCount      int                   `json:"total_count"`
	Limit           int                   `json:"limit"`
	Offset          int                   `json:"offset"`
}

const (
	sqlNormUsageKind = `CASE
		WHEN TRIM(l.kind) != '' THEN LOWER(TRIM(l.kind))
		WHEN LOWER(l.model) LIKE 'tts:%' THEN 'tts'
		WHEN l.prompt_tokens = 0 AND l.output_tokens = 0 THEN 'image'
		ELSE 'chat'
	END`

	sqlNormUsageModel = `CASE
		WHEN LOWER(l.model) LIKE 'tts:%' THEN SUBSTR(l.model, 5)
		ELSE l.model
	END`
)

// RecordUsageDetail writes a structured usage record including kind and provider name.
func (s *Store) RecordUsageDetail(ctx context.Context, rec UsageRecord) error {
	kind := strings.ToLower(strings.TrimSpace(rec.Kind))
	model := strings.TrimSpace(rec.Model)
	if kind == "" {
		if strings.HasPrefix(strings.ToLower(model), "tts:") {
			kind = "tts"
			model = strings.TrimSpace(model[4:])
		} else if rec.PromptTokens == 0 && rec.OutputTokens == 0 {
			kind = "image"
		} else {
			kind = "chat"
		}
	} else if kind == "tts" && strings.HasPrefix(strings.ToLower(model), "tts:") {
		model = strings.TrimSpace(model[4:])
	}
	_, err := s.SQL.ExecContext(ctx,
		`INSERT INTO usage_logs (family_id, user_id, conversation_id, kind, provider_name, model, prompt_tokens, output_tokens, estimated_usd, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`,
		rec.FamilyID, rec.UserID, strings.TrimSpace(rec.ConversationID), kind, strings.TrimSpace(rec.ProviderName),
		model, rec.PromptTokens, rec.OutputTokens, rec.EstimatedUSD,
	)
	return err
}

// ParseUsageDateRange converts YYYY-MM-DD local dates with tzOffsetMin into UTC [from, to) bounds.
func ParseUsageDateRange(fromStr, toStr string, tzOffsetMin int) (fromUTC *time.Time, toUTC *time.Time) {
	if tzOffsetMin < -720 || tzOffsetMin > 840 {
		tzOffsetMin = 0
	}
	loc := time.FixedZone("client", tzOffsetMin*60)
	if s := strings.TrimSpace(fromStr); s != "" {
		if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
			u := t.UTC()
			fromUTC = &u
		}
	}
	if s := strings.TrimSpace(toStr); s != "" {
		if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
			u := t.AddDate(0, 0, 1).UTC()
			toUTC = &u
		}
	}
	return fromUTC, toUTC
}

func formatSQLiteTimestampRFC3339(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return s
}

func buildUsageWhere(f UsageQueryFilter) (string, []any) {
	clauses := []string{"l.family_id = ?"}
	args := []any{f.FamilyID}

	if uid := strings.TrimSpace(f.UserID); uid != "" {
		clauses = append(clauses, "l.user_id = ?")
		args = append(args, uid)
	}
	if m := strings.TrimSpace(f.Model); m != "" {
		clauses = append(clauses, "LOWER("+sqlNormUsageModel+") = LOWER(?)")
		args = append(args, m)
	}
	if k := strings.ToLower(strings.TrimSpace(f.Kind)); k != "" && k != "all" {
		clauses = append(clauses, "("+sqlNormUsageKind+") = ?")
		args = append(args, k)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + strings.ToLower(kw) + "%"
		clauses = append(clauses, "(LOWER("+sqlNormUsageModel+") LIKE ? OR LOWER(l.provider_name) LIKE ? OR LOWER(COALESCE(u.display_name,'')) LIKE ? OR LOWER(COALESCE(c.title,'')) LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if f.FromUTC != nil {
		clauses = append(clauses, "l.created_at >= ?")
		args = append(args, f.FromUTC.UTC().Format("2006-01-02 15:04:05"))
	}
	if f.ToUTC != nil {
		clauses = append(clauses, "l.created_at < ?")
		args = append(args, f.ToUTC.UTC().Format("2006-01-02 15:04:05"))
	}
	return strings.Join(clauses, " AND "), args
}

// QueryUsageReport executes a comprehensive multi-dimensional usage analytics & log query.
func (s *Store) QueryUsageReport(ctx context.Context, f UsageQueryFilter) (*UsageReport, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 10000 {
		f.Limit = 10000
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	if f.TZOffsetMin < -720 || f.TZOffsetMin > 840 {
		f.TZOffsetMin = 0
	}
	tzMod := fmt.Sprintf("%+d minutes", f.TZOffsetMin)

	whereSQL, baseArgs := buildUsageWhere(f)
	joinSQL := `
		FROM usage_logs l
		LEFT JOIN users u ON u.id = l.user_id
		LEFT JOIN conversations c ON c.id = l.conversation_id
		WHERE ` + whereSQL

	report := &UsageReport{
		ByModel:         make([]ModelUsageBreakdown, 0),
		ByUser:          make([]MemberUsage, 0),
		ByDay:           make([]DailyUsage, 0),
		AvailableModels: make([]string, 0),
		Items:           make([]UsageLogEntry, 0),
		Limit:           f.Limit,
		Offset:          f.Offset,
	}

	// 1. Totals
	totalsSQL := fmt.Sprintf(`
		SELECT
			COUNT(1),
			COALESCE(SUM(CASE WHEN (%s) = 'tts' THEN 0 ELSE l.prompt_tokens END), 0),
			COALESCE(SUM(l.output_tokens), 0),
			COALESCE(SUM(CASE WHEN (%s) = 'image' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN (%s) = 'tts' THEN l.prompt_tokens ELSE 0 END), 0),
			COALESCE(SUM(l.estimated_usd), 0)
		%s`, sqlNormUsageKind, sqlNormUsageKind, sqlNormUsageKind, joinSQL)
	if err := s.SQL.QueryRowContext(ctx, totalsSQL, baseArgs...).Scan(
		&report.Totals.Requests,
		&report.Totals.PromptTokens,
		&report.Totals.OutputTokens,
		&report.Totals.ImageRequests,
		&report.Totals.TTSChars,
		&report.Totals.EstimatedUSD,
	); err != nil {
		return nil, err
	}
	report.Totals.TotalTokens = report.Totals.PromptTokens + report.Totals.OutputTokens
	report.TotalCount = report.Totals.Requests

	// 2. Breakdown by model + kind
	byModelSQL := fmt.Sprintf(`
		SELECT
			(%s) AS norm_model,
			(%s) AS norm_kind,
			COALESCE(MAX(NULLIF(TRIM(l.provider_name), '')), '') AS prov_name,
			COUNT(1),
			COALESCE(SUM(l.prompt_tokens), 0),
			COALESCE(SUM(l.output_tokens), 0),
			COALESCE(SUM(l.estimated_usd), 0),
			COALESCE(MAX(l.created_at), '')
		%s
		GROUP BY norm_model, norm_kind
		ORDER BY SUM(l.estimated_usd) DESC, COUNT(1) DESC`, sqlNormUsageModel, sqlNormUsageKind, joinSQL)
	rows, err := s.SQL.QueryContext(ctx, byModelSQL, baseArgs...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m ModelUsageBreakdown
		var lastRaw sql.NullString
		if err := rows.Scan(&m.Model, &m.Kind, &m.ProviderName, &m.Requests, &m.PromptTokens, &m.OutputTokens, &m.EstimatedUSD, &lastRaw); err != nil {
			rows.Close()
			return nil, err
		}
		m.LastUsedAt = formatSQLiteTimestampRFC3339(lastRaw.String)
		report.ByModel = append(report.ByModel, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	// 3. Breakdown by member
	byUserSQL := `
		SELECT
			l.user_id,
			COALESCE(NULLIF(TRIM(u.display_name), ''), l.user_id) AS uname,
			COUNT(1),
			COALESCE(SUM(CASE WHEN (` + sqlNormUsageKind + `) = 'tts' THEN 0 ELSE l.prompt_tokens END), 0),
			COALESCE(SUM(l.output_tokens), 0),
			COALESCE(SUM(l.estimated_usd), 0)
		` + joinSQL + `
		GROUP BY l.user_id, uname
		ORDER BY SUM(l.estimated_usd) DESC, COUNT(1) DESC`
	uRows, err := s.SQL.QueryContext(ctx, byUserSQL, baseArgs...)
	if err != nil {
		return nil, err
	}
	for uRows.Next() {
		var mu MemberUsage
		if err := uRows.Scan(&mu.UserID, &mu.DisplayName, &mu.Requests, &mu.PromptTokens, &mu.OutputTokens, &mu.EstimatedUSD); err != nil {
			uRows.Close()
			return nil, err
		}
		report.ByUser = append(report.ByUser, mu)
	}
	if err := uRows.Err(); err != nil {
		uRows.Close()
		return nil, err
	}
	uRows.Close()

	// 4. Breakdown by local calendar day
	byDaySQL := `
		SELECT
			strftime('%Y-%m-%d', datetime(l.created_at, ?)) AS day,
			COUNT(1),
			COALESCE(SUM(CASE WHEN (` + sqlNormUsageKind + `) = 'tts' THEN 0 ELSE l.prompt_tokens END), 0),
			COALESCE(SUM(l.output_tokens), 0),
			COALESCE(SUM(l.estimated_usd), 0)
		` + joinSQL + `
		GROUP BY day
		ORDER BY day ASC`
	dayArgs := append([]any{tzMod}, baseArgs...)
	dRows, err := s.SQL.QueryContext(ctx, byDaySQL, dayArgs...)
	if err != nil {
		return nil, err
	}
	for dRows.Next() {
		var d DailyUsage
		var dayStr sql.NullString
		if err := dRows.Scan(&dayStr, &d.Requests, &d.PromptTokens, &d.OutputTokens, &d.EstimatedUSD); err != nil {
			dRows.Close()
			return nil, err
		}
		d.Day = dayStr.String
		report.ByDay = append(report.ByDay, d)
	}
	if err := dRows.Err(); err != nil {
		dRows.Close()
		return nil, err
	}
	dRows.Close()

	// 5. Distinct available models across family (for filter dropdown)
	mQuery := `SELECT DISTINCT (` + sqlNormUsageModel + `) AS norm_model FROM usage_logs l WHERE l.family_id = ?`
	mArgs := []any{f.FamilyID}
	if uid := strings.TrimSpace(f.UserID); uid != "" && f.Model == "" {
		// Still keep full family/member model list clean
		mQuery += ` AND l.user_id = ?`
		mArgs = append(mArgs, uid)
	}
	mQuery += ` ORDER BY norm_model ASC`
	mRows, err := s.SQL.QueryContext(ctx, mQuery, mArgs...)
	if err != nil {
		return nil, err
	}
	for mRows.Next() {
		var mn string
		if err := mRows.Scan(&mn); err == nil && strings.TrimSpace(mn) != "" {
			report.AvailableModels = append(report.AvailableModels, mn)
		}
	}
	mRows.Close()

	// 6. Paginated detailed log entries (exact timestamp + user + model + tokens + cost)
	itemsSQL := fmt.Sprintf(`
		SELECT
			l.id,
			COALESCE(CAST(l.created_at AS TEXT), ''),
			l.user_id,
			COALESCE(NULLIF(TRIM(u.display_name), ''), l.user_id),
			l.conversation_id,
			COALESCE(c.title, ''),
			(%s) AS norm_kind,
			l.provider_name,
			(%s) AS norm_model,
			l.prompt_tokens,
			l.output_tokens,
			l.estimated_usd
		%s
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT ? OFFSET ?`, sqlNormUsageKind, sqlNormUsageModel, joinSQL)
	itemArgs := append(append([]any{}, baseArgs...), f.Limit, f.Offset)
	iRows, err := s.SQL.QueryContext(ctx, itemsSQL, itemArgs...)
	if err != nil {
		return nil, err
	}
	for iRows.Next() {
		var e UsageLogEntry
		var createdRaw sql.NullString
		if err := iRows.Scan(
			&e.ID, &createdRaw, &e.UserID, &e.UserDisplayName, &e.ConversationID, &e.ConversationTitle,
			&e.Kind, &e.ProviderName, &e.Model, &e.PromptTokens, &e.OutputTokens, &e.EstimatedUSD,
		); err != nil {
			iRows.Close()
			return nil, err
		}
		e.CreatedAt = formatSQLiteTimestampRFC3339(createdRaw.String)
		report.Items = append(report.Items, e)
	}
	if err := iRows.Err(); err != nil {
		iRows.Close()
		return nil, err
	}
	iRows.Close()

	return report, nil
}
