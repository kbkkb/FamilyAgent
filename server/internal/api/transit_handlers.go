package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

func (s *Server) handleTransitNearby(w http.ResponseWriter, r *http.Request) {
	lat, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lat")), 64)
	lng, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lng")), 64)
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))

	res, err := s.transit.Nearby(r.Context(), lat, lng, city, provider)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTransitStopArrivals(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	stopID := strings.TrimSpace(r.URL.Query().Get("stop_id"))
	stopName := strings.TrimSpace(r.URL.Query().Get("stop_name"))
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	rawRoutes := strings.TrimSpace(r.URL.Query().Get("routes"))
	var routesHint []string
	if rawRoutes != "" {
		for _, item := range strings.Split(rawRoutes, ",") {
			if t := strings.TrimSpace(item); t != "" {
				routesHint = append(routesHint, t)
			}
		}
	}

	res, err := s.transit.StopArrivals(r.Context(), provider, stopID, stopName, city, routesHint)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTransitSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	lat, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lat")), 64)
	lng, _ := strconv.ParseFloat(strings.TrimSpace(r.URL.Query().Get("lng")), 64)

	res, err := s.transit.Search(r.Context(), q, city, lat, lng, provider)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTransitRouteDetail(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSpace(r.URL.Query().Get("provider"))
	route := strings.TrimSpace(r.URL.Query().Get("route"))
	direction := strings.TrimSpace(r.URL.Query().Get("direction"))
	serviceType := strings.TrimSpace(r.URL.Query().Get("service_type"))
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	if route == "" {
		writeErr(w, http.StatusBadRequest, "route is required")
		return
	}

	res, err := s.transit.RouteDetail(r.Context(), provider, route, direction, serviceType, city)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListTransitFavorites(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	items, err := s.store.ListTransitFavorites(r.Context(), p.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleUpsertTransitFavorite(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	var req struct {
		Kind        string `json:"kind"`
		Provider    string `json:"provider"`
		City        string `json:"city"`
		StopID      string `json:"stop_id"`
		StopName    string `json:"stop_name"`
		Route       string `json:"route"`
		Direction   string `json:"direction"`
		ServiceType string `json:"service_type"`
		Destination string `json:"destination"`
		Label       string `json:"label"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.StopID) == "" && strings.TrimSpace(req.StopName) == "" && strings.TrimSpace(req.Route) == "" {
		writeErr(w, http.StatusBadRequest, "stop or route is required")
		return
	}
	fav := &db.TransitFavorite{
		UserID:      p.UserID,
		FamilyID:    p.FamilyID,
		Kind:        req.Kind,
		Provider:    req.Provider,
		City:        req.City,
		StopID:      req.StopID,
		StopName:    req.StopName,
		Route:       req.Route,
		Direction:   req.Direction,
		ServiceType: req.ServiceType,
		Destination: req.Destination,
		Label:       req.Label,
	}
	if err := s.store.UpsertTransitFavorite(r.Context(), fav); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fav)
}

func (s *Server) handleDeleteTransitFavorite(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFromContext(r.Context())
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteTransitFavorite(r.Context(), id, p.UserID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
