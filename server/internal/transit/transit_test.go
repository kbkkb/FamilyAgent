package transit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

func TestGeoHelpers_WGS84ToGCJ02_And_HKDetection(t *testing.T) {
	// Mong Kok, Hong Kong -> true
	if !IsHongKongCoord(22.3193, 114.1694) {
		t.Fatalf("expected Mong Kok to be detected as Hong Kong")
	}
	// Beijing Tiananmen -> false
	if IsHongKongCoord(39.9087, 116.3975) {
		t.Fatalf("expected Beijing not to be Hong Kong")
	}

	// Shenzhen Futian WGS-84 -> GCJ-02 should shift by ~300-650 meters
	gLat, gLng := WGS84ToGCJ02(22.5431, 114.0579)
	shift := HaversineMeters(22.5431, 114.0579, gLat, gLng)
	if shift < 150 || shift > 900 {
		t.Fatalf("unexpected WGS84->GCJ02 shift in China: %d meters", shift)
	}
	// London (outside China) -> unchanged
	lLat, lLng := WGS84ToGCJ02(51.5074, -0.1278)
	if lLat != 51.5074 || lLng != -0.1278 {
		t.Fatalf("expected outside-China coord unchanged")
	}
}

func TestHongKongKMBProvider_Nearby_Arrivals_Search_RouteDetail(t *testing.T) {
	etaSoon := time.Now().Add(90 * time.Second).Format(time.RFC3339)
	etaNext := time.Now().Add(11 * time.Minute).Format(time.RFC3339)

	mockKMB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/transport/kmb/stop":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"stop": "STOP_NEAR_1", "name_sc": "旺角街市", "name_tc": "旺角街市", "name_en": "MONG KOK MARKET", "lat": "22.3195", "long": "114.1695"},
					{"stop": "STOP_FAR_2", "name_sc": "太子站", "name_tc": "太子站", "name_en": "PRINCE EDWARD", "lat": "22.3245", "long": "114.1683"},
				},
			})
		case "/v1/transport/kmb/route/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"route": "1A", "bound": "O", "service_type": "1", "orig_sc": "尖沙咀码头", "dest_sc": "中秀茂坪"},
					{"route": "1A", "bound": "I", "service_type": "1", "orig_sc": "中秀茂坪", "dest_sc": "尖沙咀码头"},
					{"route": "9", "bound": "O", "service_type": "1", "orig_sc": "彩福", "dest_sc": "尖沙咀东"},
				},
			})
		case "/v1/transport/kmb/stop-eta/STOP_NEAR_1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"co": "KMB", "route": "1A", "dir": "O", "service_type": 1, "seq": 8, "dest_sc": "中秀茂坪", "eta_seq": 1, "eta": etaSoon, "rmk_sc": ""},
					{"co": "KMB", "route": "1A", "dir": "O", "service_type": 1, "seq": 8, "dest_sc": "中秀茂坪", "eta_seq": 2, "eta": etaNext, "rmk_sc": ""},
					{"co": "KMB", "route": "9", "dir": "O", "service_type": 1, "seq": 5, "dest_sc": "尖沙咀东", "eta_seq": 1, "eta": etaNext, "rmk_sc": "原定班次"},
				},
			})
		case "/v1/transport/kmb/route-stop/1A/outbound/1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"seq": "1", "stop": "STOP_NEAR_1"},
					{"seq": "2", "stop": "STOP_FAR_2"},
				},
			})
		case "/v1/transport/kmb/route-eta/1A/1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{
					{"dir": "O", "seq": 1, "eta_seq": 1, "eta": etaSoon, "rmk_sc": ""},
					{"dir": "O", "seq": 2, "eta_seq": 1, "eta": etaNext, "rmk_sc": ""},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockKMB.Close()

	svc := NewService(nil, &config.Config{})
	svc.kmbBaseURL = mockKMB.URL
	svc.ctbBaseURL = mockKMB.URL // harmless 404 ignored for CTB

	ctx := context.Background()
	nearby, err := svc.Nearby(ctx, 22.3193, 114.1694, "", "auto")
	if err != nil {
		t.Fatalf("nearby failed: %v", err)
	}
	if nearby.Region != "HK" || !nearby.RealtimeSupported || len(nearby.Stops) != 2 {
		t.Fatalf("unexpected nearby response: %+v", nearby)
	}
	if nearby.Stops[0].StopID != "STOP_NEAR_1" {
		t.Fatalf("expected STOP_NEAR_1 to be closest, got %s", nearby.Stops[0].StopID)
	}

	arr, err := svc.StopArrivals(ctx, "hk_kmb", "STOP_NEAR_1", "", "香港", nil)
	if err != nil {
		t.Fatalf("stop arrivals failed: %v", err)
	}
	if len(arr.Arrivals) != 2 || arr.Arrivals[0].Route != "1A" || len(arr.Arrivals[0].ETAs) != 2 {
		t.Fatalf("unexpected arrivals: %+v", arr.Arrivals)
	}
	if arr.Arrivals[0].ETAs[0].Minutes < 1 || arr.Arrivals[0].ETAs[0].Minutes > 2 {
		t.Fatalf("expected ~2 min ETA for 1A, got %+v", arr.Arrivals[0].ETAs[0])
	}

	sr, err := svc.Search(ctx, "1A", "香港", 22.3193, 114.1694, "auto")
	if err != nil || len(sr.Routes) < 2 {
		t.Fatalf("expected >=2 directions for 1A in search, got %+v err=%v", sr, err)
	}

	det, err := svc.RouteDetail(ctx, "hk_kmb", "1A", "O", "1", "香港")
	if err != nil {
		t.Fatalf("route detail failed: %v", err)
	}
	if len(det.Stops) != 2 || !det.Stops[0].BusApproaching || det.OppositeDirection != "I" {
		t.Fatalf("unexpected route detail: %+v", det)
	}
}

func TestMainlandAmapWithCustomRealtimeOverlay(t *testing.T) {
	mockAmap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/place/around":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "1",
				"pois": []map[string]any{
					{
						"id":       "BV10001",
						"name":     "科技园(公交站)",
						"address":  "19路;M200路;36路",
						"location": "113.946,22.541",
						"distance": "110",
						"cityname": "深圳市",
					},
				},
			})
		case "/v3/bus/linename":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "1",
				"buslines": []map[string]any{
					{
						"id":          "line_m200_o",
						"name":        "M200路(西乡恒生医院--科技园公交总站)",
						"start_stop":  "西乡恒生医院",
						"end_stop":    "科技园公交总站",
						"start_time":  "0630",
						"end_time":    "2230",
						"basic_price": "2.5",
						"total_price": "2.5",
						"busstops": []map[string]any{
							{"id": "S1", "name": "西乡恒生医院", "location": "113.86,22.57", "sequence": "1"},
							{"id": "BV10001", "name": "科技园", "location": "113.946,22.541", "sequence": "2"},
						},
					},
					{
						"id":         "line_m200_i",
						"name":       "M200路(科技园公交总站--西乡恒生医院)",
						"start_stop": "科技园公交总站",
						"end_stop":   "西乡恒生医院",
						"busstops": []map[string]any{
							{"id": "BV10001", "name": "科技园", "location": "113.946,22.541", "sequence": "1"},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockAmap.Close()

	mockCustomRT := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer rt-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/arrivals") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"arrivals": []map[string]any{
					{
						"route":       "M200路",
						"destination": "科技园公交总站",
						"etas": []map[string]any{
							{"minutes": 4, "stops_away": 2, "remark": "实时", "is_realtime": true},
						},
					},
				},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/route") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"stops": []map[string]any{
					{"seq": 2, "name": "科技园", "next_eta_min": 2, "bus_approaching": true},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockCustomRT.Close()

	tmp := t.TempDir()
	store, err := db.Open(tmp)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()
	ctx := context.Background()
	_ = store.SetSetting(ctx, "amap_web_api_key", "mock-amap-key")
	_ = store.SetSetting(ctx, "transit_realtime_api_url", mockCustomRT.URL)
	_ = store.SetSetting(ctx, "transit_realtime_api_key", "rt-secret")

	svc := NewService(store, &config.Config{DataDir: tmp})
	svc.amapBaseURL = mockAmap.URL

	// Note: Shenzhen Nanshan (lat 22.54, lng 113.94) - force provider="amap" to exercise Mainland path cleanly
	nearby, err := svc.Nearby(ctx, 22.541, 113.946, "深圳市", "amap")
	if err != nil {
		t.Fatalf("amap nearby failed: %v", err)
	}
	if len(nearby.Stops) != 1 || nearby.Stops[0].Name != "科技园" || len(nearby.Stops[0].RoutesPreview) != 3 {
		t.Fatalf("unexpected amap nearby stops: %+v", nearby.Stops)
	}

	arr, err := svc.StopArrivals(ctx, "amap", "BV10001", "科技园", "深圳市", nearby.Stops[0].RoutesPreview)
	if err != nil {
		t.Fatalf("amap arrivals failed: %v", err)
	}
	if !arr.RealtimeSupported {
		t.Fatalf("expected custom realtime overlay to enable RealtimeSupported")
	}
	foundLive := false
	for _, a := range arr.Arrivals {
		if a.Route == "M200路" && len(a.ETAs) == 1 && a.ETAs[0].Minutes == 4 && a.ETAs[0].StopsAway == 2 {
			foundLive = true
		}
	}
	if !foundLive {
		t.Fatalf("expected custom realtime overlay for M200路, got %+v", arr.Arrivals)
	}

	det, err := svc.RouteDetail(ctx, "amap", "M200路", "O", "1", "深圳市")
	if err != nil {
		t.Fatalf("amap route detail failed: %v", err)
	}
	if len(det.Stops) != 2 || det.StartTime != "06:30" || det.Fare != "¥2.5" || !det.Stops[1].BusApproaching {
		t.Fatalf("unexpected amap route detail: %+v", det)
	}
}

func TestLiveHongKongKMBRealAPI(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	svc := NewService(nil, &config.Config{})
	// Mong Kok, Hong Kong live lookup (zero API key required!)
	nearby, err := svc.Nearby(ctx, 22.3193, 114.1694, "香港", "hk_kmb")
	if err != nil {
		t.Skipf("live HK KMB API unreachable in current network: %v", err)
	}
	if len(nearby.Stops) == 0 {
		t.Fatalf("expected real HK stops near Mong Kok, got 0")
	}
	first := nearby.Stops[0]
	t.Logf("Live HK nearest stop: %s (%s, %dm)", first.Name, first.StopID, first.DistanceM)

	arr, err := svc.StopArrivals(ctx, "hk_kmb", first.StopID, first.Name, "香港", nil)
	if err != nil {
		t.Fatalf("live KMB stop-eta failed: %v", err)
	}
	t.Logf("Live HK stop %s has %d passing routes at %s", arr.StopName, len(arr.Arrivals), arr.UpdatedAt)

	det, err := svc.RouteDetail(ctx, "hk_kmb", "1A", "O", "1", "香港")
	if err != nil {
		t.Fatalf("live KMB route 1A detail failed: %v", err)
	}
	if len(det.Stops) < 10 {
		t.Fatalf("expected >=10 stops on live KMB 1A, got %d", len(det.Stops))
	}
	t.Logf("Live HK route 1A (%s -> %s): %d stops", det.Origin, det.Destination, len(det.Stops))
	fmt.Printf("") // keep fmt used
}
