package transit

import (
	"fmt"
	"math"
	"strings"
)

type Stop struct {
	StopID        string   `json:"stop_id"`
	Provider      string   `json:"provider"` // hk_kmb | hk_ctb | amap | osm | custom
	Name          string   `json:"name"`
	Lat           float64  `json:"lat"`
	Lng           float64  `json:"lng"`
	DistanceM     int      `json:"distance_m"`
	City          string   `json:"city"`
	RoutesPreview []string `json:"routes_preview"`
}

type ETAItem struct {
	Minutes    int    `json:"minutes"`     // >=0 when known; -1 when unavailable
	ETATime    string `json:"eta_time"`    // HH:MM
	StopsAway  int    `json:"stops_away"`  // >=0 when known; -1 when unknown
	Remark     string `json:"remark"`      // 实时 | 预定班次 | 即将进站 | 暂无班次
	IsRealtime bool   `json:"is_realtime"`
}

type ArrivalRoute struct {
	Route       string    `json:"route"`
	Company     string    `json:"company"`      // KMB | LWB | CTB | BUS
	Provider    string    `json:"provider"`     // hk_kmb | hk_ctb | amap | osm | custom
	Direction   string    `json:"direction"`    // O | I
	ServiceType string    `json:"service_type"` // "1" default
	Origin      string    `json:"origin"`
	Destination string    `json:"destination"`
	StartTime   string    `json:"start_time"` // HH:MM
	EndTime     string    `json:"end_time"`   // HH:MM
	Fare        string    `json:"fare"`
	StopSeq     int       `json:"stop_seq"`
	ETAs        []ETAItem `json:"etas"`
}

type RouteSummary struct {
	Provider    string `json:"provider"`
	Company     string `json:"company"`
	Route       string `json:"route"`
	Direction   string `json:"direction"`
	ServiceType string `json:"service_type"`
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	City        string `json:"city"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	Fare        string `json:"fare"`
}

type RouteStopPoint struct {
	Seq            int     `json:"seq"`
	StopID         string  `json:"stop_id"`
	Name           string  `json:"name"`
	Lat            float64 `json:"lat"`
	Lng            float64 `json:"lng"`
	NextETAMin     int     `json:"next_eta_min"` // -1 if unknown
	NextETAText    string  `json:"next_eta_text"`
	BusApproaching bool    `json:"bus_approaching"`
}

type NearbyResponse struct {
	Region            string `json:"region"` // HK | CN | GLOBAL
	City              string `json:"city"`
	Provider          string `json:"provider"`
	RealtimeSupported bool   `json:"realtime_supported"`
	Notice            string `json:"notice,omitempty"`
	Stops             []Stop `json:"stops"`
}

type StopArrivalsResponse struct {
	StopID            string         `json:"stop_id"`
	StopName          string         `json:"stop_name"`
	Provider          string         `json:"provider"`
	City              string         `json:"city"`
	RealtimeSupported bool           `json:"realtime_supported"`
	UpdatedAt         string         `json:"updated_at"`
	Notice            string         `json:"notice,omitempty"`
	Arrivals          []ArrivalRoute `json:"arrivals"`
}

type SearchResponse struct {
	Query    string         `json:"query"`
	City     string         `json:"city"`
	Provider string         `json:"provider"`
	Notice   string         `json:"notice,omitempty"`
	Stops    []Stop         `json:"stops"`
	Routes   []RouteSummary `json:"routes"`
}

type RouteDetailResponse struct {
	Provider          string           `json:"provider"`
	Company           string           `json:"company"`
	Route             string           `json:"route"`
	Direction         string           `json:"direction"`
	OppositeDirection string           `json:"opposite_direction"`
	ServiceType       string           `json:"service_type"`
	Origin            string           `json:"origin"`
	Destination       string           `json:"destination"`
	City              string           `json:"city"`
	StartTime         string           `json:"start_time"`
	EndTime           string           `json:"end_time"`
	Fare              string           `json:"fare"`
	RealtimeSupported bool             `json:"realtime_supported"`
	UpdatedAt         string           `json:"updated_at"`
	Notice            string           `json:"notice,omitempty"`
	Stops             []RouteStopPoint `json:"stops"`
}

// --- Geo Helpers ---

// IsHongKongCoord detects coordinates inside Hong Kong SAR (including New Territories, Kowloon, HK Island, Lantau).
func IsHongKongCoord(lat, lng float64) bool {
	if lat == 0 && lng == 0 {
		return false
	}
	return lat >= 22.13 && lat <= 22.57 && lng >= 113.82 && lng <= 114.44
}

func IsHongKongCity(city string) bool {
	c := strings.ToLower(strings.TrimSpace(city))
	return strings.Contains(c, "香港") || strings.Contains(c, "hong kong") || c == "hk" ||
		strings.Contains(c, "九龙") || strings.Contains(c, "九龍") || strings.Contains(c, "新界")
}

// HaversineMeters returns surface distance in meters between two WGS-84 coordinates.
func HaversineMeters(lat1, lng1, lat2, lng2 float64) int {
	const earthR = 6371000.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180.0)*math.Cos(lat2*math.Pi/180.0)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return int(math.Round(earthR * c))
}

func outOfChina(lat, lng float64) bool {
	return lng < 72.004 || lng > 137.8347 || lat < 0.8293 || lat > 55.8271
}

func transformLat(x, y float64) float64 {
	ret := -100.0 + 2.0*x + 3.0*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x))
	ret += (20.0*math.Sin(6.0*x*math.Pi) + 20.0*math.Sin(2.0*x*math.Pi)) * 2.0 / 3.0
	ret += (20.0*math.Sin(y*math.Pi) + 40.0*math.Sin(y/3.0*math.Pi)) * 2.0 / 3.0
	ret += (160.0*math.Sin(y/12.0*math.Pi) + 320.0*math.Sin(y*math.Pi/30.0)) * 2.0 / 3.0
	return ret
}

func transformLng(x, y float64) float64 {
	ret := 300.0 + x + 2.0*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x))
	ret += (20.0*math.Sin(6.0*x*math.Pi) + 20.0*math.Sin(2.0*x*math.Pi)) * 2.0 / 3.0
	ret += (20.0*math.Sin(x*math.Pi) + 40.0*math.Sin(x/3.0*math.Pi)) * 2.0 / 3.0
	ret += (150.0*math.Sin(x/12.0*math.Pi) + 300.0*math.Sin(x/30.0*math.Pi)) * 2.0 / 3.0
	return ret
}

// WGS84ToGCJ02 converts GPS WGS-84 coordinates into China GCJ-02 coordinates required by Amap (Gaode).
func WGS84ToGCJ02(lat, lng float64) (float64, float64) {
	if outOfChina(lat, lng) {
		return lat, lng
	}
	const a = 6378245.0
	const ee = 0.00669342162296594323
	dLat := transformLat(lng-105.0, lat-35.0)
	dLng := transformLng(lng-105.0, lat-35.0)
	radLat := lat / 180.0 * math.Pi
	magic := math.Sin(radLat)
	magic = 1 - ee*magic*magic
	sqrtMagic := math.Sqrt(magic)
	dLat = (dLat * 180.0) / ((a * (1 - ee)) / (magic * sqrtMagic) * math.Pi)
	dLng = (dLng * 180.0) / (a / sqrtMagic * math.Cos(radLat) * math.Pi)
	return lat + dLat, lng + dLng
}

func FormatHHMM(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 4 && !strings.Contains(s, ":") {
		return s[:2] + ":" + s[2:]
	}
	return s
}

func FormatMinutesLabel(mins int) string {
	if mins < 0 {
		return ""
	}
	if mins == 0 {
		return "即将进站"
	}
	return fmt.Sprintf("%d 分钟", mins)
}
