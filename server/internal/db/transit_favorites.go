package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type TransitFavorite struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	FamilyID    string    `json:"family_id"`
	Kind        string    `json:"kind"` // stop | route_stop | route
	Provider    string    `json:"provider"`
	City        string    `json:"city"`
	StopID      string    `json:"stop_id"`
	StopName    string    `json:"stop_name"`
	Route       string    `json:"route"`
	Direction   string    `json:"direction"`
	ServiceType string    `json:"service_type"`
	Destination string    `json:"destination"`
	Label       string    `json:"label"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *Store) ListTransitFavorites(ctx context.Context, userID string) ([]TransitFavorite, error) {
	rows, err := s.SQL.QueryContext(ctx, `
		SELECT id, user_id, family_id, kind, provider, city, stop_id, stop_name,
		       route, direction, service_type, destination, label, created_at
		FROM transit_favorites
		WHERE user_id = ?
		ORDER BY created_at DESC
		LIMIT 60`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TransitFavorite, 0)
	for rows.Next() {
		var f TransitFavorite
		if err := rows.Scan(
			&f.ID, &f.UserID, &f.FamilyID, &f.Kind, &f.Provider, &f.City,
			&f.StopID, &f.StopName, &f.Route, &f.Direction, &f.ServiceType,
			&f.Destination, &f.Label, &f.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) UpsertTransitFavorite(ctx context.Context, f *TransitFavorite) error {
	f.Kind = strings.TrimSpace(f.Kind)
	if f.Kind != "stop" && f.Kind != "route_stop" && f.Kind != "route" {
		if f.Route != "" && f.StopID != "" {
			f.Kind = "route_stop"
		} else if f.Route != "" {
			f.Kind = "route"
		} else {
			f.Kind = "stop"
		}
	}
	f.Provider = strings.TrimSpace(f.Provider)
	f.City = strings.TrimSpace(f.City)
	f.StopID = strings.TrimSpace(f.StopID)
	f.StopName = strings.TrimSpace(f.StopName)
	f.Route = strings.TrimSpace(f.Route)
	f.Direction = strings.TrimSpace(f.Direction)
	if strings.TrimSpace(f.ServiceType) == "" {
		f.ServiceType = "1"
	}
	f.Destination = strings.TrimSpace(f.Destination)
	f.Label = strings.TrimSpace(f.Label)

	// Deduplicate exact same favorite for this user
	var existingID string
	err := s.SQL.QueryRowContext(ctx, `
		SELECT id FROM transit_favorites
		WHERE user_id = ? AND kind = ? AND provider = ? AND stop_id = ? AND route = ? AND direction = ?
		LIMIT 1`,
		f.UserID, f.Kind, f.Provider, f.StopID, f.Route, f.Direction,
	).Scan(&existingID)
	if err == nil && existingID != "" {
		f.ID = existingID
		_, err = s.SQL.ExecContext(ctx, `
			UPDATE transit_favorites
			SET city = ?, stop_name = ?, service_type = ?, destination = ?, label = ?, created_at = CURRENT_TIMESTAMP
			WHERE id = ? AND user_id = ?`,
			f.City, f.StopName, f.ServiceType, f.Destination, f.Label, f.ID, f.UserID,
		)
		return err
	}
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	if f.ID == "" {
		f.ID = NewID("tfav")
	}
	_, err = s.SQL.ExecContext(ctx, `
		INSERT INTO transit_favorites
			(id, user_id, family_id, kind, provider, city, stop_id, stop_name, route, direction, service_type, destination, label)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.UserID, f.FamilyID, f.Kind, f.Provider, f.City, f.StopID, f.StopName,
		f.Route, f.Direction, f.ServiceType, f.Destination, f.Label,
	)
	if err != nil {
		return fmt.Errorf("insert transit favorite: %w", err)
	}
	return nil
}

func (s *Store) DeleteTransitFavorite(ctx context.Context, id, userID string) error {
	_, err := s.SQL.ExecContext(ctx, `DELETE FROM transit_favorites WHERE id = ? AND user_id = ?`, id, userID)
	return err
}
