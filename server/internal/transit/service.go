package transit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

type Service struct {
	store *db.Store
	cfg   *config.Config

	httpClient  *http.Client
	proxyMu     sync.RWMutex
	proxyURL    string
	proxyClient *http.Client

	// Configurable upstream base URLs (overridable in unit tests)
	kmbBaseURL      string
	ctbBaseURL      string
	amapBaseURL     string
	overpassBaseURL string

	// Cached HK KMB static data (refreshed every 12h)
	kmbMu          sync.RWMutex
	kmbStops       []kmbStopRecord
	kmbStopByID    map[string]kmbStopRecord
	kmbRoutes      []kmbRouteRecord
	kmbLoadedAt    time.Time
	kmbStopRoutes  map[string][]string // stop_id -> route preview (populated lazily or from route-stop)
	kmbRouteLoaded bool

	// Cached HK Citybus routes & stops
	ctbMu        sync.RWMutex
	ctbRoutes    []ctbRouteRecord
	ctbRoutesAt  time.Time
	ctbStopCache map[string]ctbStopRecord

	// Cached Amap busline details (reduces API quota usage)
	amapLineMu    sync.RWMutex
	amapLineCache map[string]amapCachedLine
}

func NewService(store *db.Store, cfg *config.Config) *Service {
	return &Service{
		store:           store,
		cfg:             cfg,
		httpClient:      &http.Client{Timeout: 12 * time.Second},
		kmbBaseURL:      "https://data.etabus.gov.hk",
		ctbBaseURL:      "https://rt.data.gov.hk",
		amapBaseURL:     "https://restapi.amap.com",
		overpassBaseURL: "https://overpass-api.de/api/interpreter",
		kmbStopByID:     make(map[string]kmbStopRecord),
		kmbStopRoutes:   make(map[string][]string),
		ctbStopCache:    make(map[string]ctbStopRecord),
		amapLineCache:   make(map[string]amapCachedLine),
	}
}

func (s *Service) clientFor(ctx context.Context) *http.Client {
	pURL := ""
	if s.store != nil {
		pURL = strings.TrimSpace(s.store.GetSettingString(ctx, "http_proxy_url", ""))
	}
	if pURL == "" {
		return s.httpClient
	}
	s.proxyMu.RLock()
	if s.proxyClient != nil && s.proxyURL == pURL {
		cli := s.proxyClient
		s.proxyMu.RUnlock()
		return cli
	}
	s.proxyMu.RUnlock()

	u, err := url.Parse(pURL)
	if err != nil {
		return s.httpClient
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(u)
	cli := &http.Client{Timeout: 12 * time.Second, Transport: tr}
	s.proxyMu.Lock()
	s.proxyURL = pURL
	s.proxyClient = cli
	s.proxyMu.Unlock()
	return cli
}

func (s *Service) getJSON(ctx context.Context, rawURL string, headers map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "FamilyAgent/0.3")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.clientFor(ctx).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (s *Service) amapKey(ctx context.Context) string {
	fallback := ""
	if s.cfg != nil {
		fallback = s.cfg.AmapWebAPIKey
	}
	if s.store == nil {
		return strings.TrimSpace(fallback)
	}
	return strings.TrimSpace(s.store.GetSettingString(ctx, "amap_web_api_key", fallback))
}

func (s *Service) customRealtimeConfig(ctx context.Context) (baseURL, apiKey string) {
	if s.store == nil {
		return "", ""
	}
	return strings.TrimRight(strings.TrimSpace(s.store.GetSettingString(ctx, "transit_realtime_api_url", "")), "/"),
		strings.TrimSpace(s.store.GetSettingString(ctx, "transit_realtime_api_key", ""))
}

func (s *Service) defaultCity(ctx context.Context) string {
	if s.store == nil {
		return ""
	}
	return strings.TrimSpace(s.store.GetSettingString(ctx, "transit_default_city", ""))
}

// Nearby resolves the nearest bus stops around (lat, lng) using the best provider for the region.
func (s *Service) Nearby(ctx context.Context, lat, lng float64, city, provider string) (*NearbyResponse, error) {
	city = strings.TrimSpace(city)
	if city == "" {
		city = s.defaultCity(ctx)
	}
	prov := strings.ToLower(strings.TrimSpace(provider))

	// Explicit or auto-detected Hong Kong
	if prov == "hk_kmb" || prov == "hk" || (prov == "" || prov == "auto") && (IsHongKongCoord(lat, lng) || (lat == 0 && lng == 0 && IsHongKongCity(city))) {
		return s.hkNearbyStops(ctx, lat, lng)
	}

	// Mainland China: Custom realtime provider -> Amap -> OSM zero-key fallback
	if lat == 0 && lng == 0 && city == "" {
		return &NearbyResponse{
			Region:            "CN",
			City:              "",
			Provider:          "none",
			RealtimeSupported: false,
			Notice:            "未获取到手机定位，请开启定位权限或在上方搜索车站/线路名称",
			Stops:             []Stop{},
		}, nil
	}

	if s.amapKey(ctx) != "" && prov != "osm" {
		res, err := s.amapNearbyStops(ctx, lat, lng, city)
		if err == nil {
			if customURL, _ := s.customRealtimeConfig(ctx); customURL != "" {
				res.RealtimeSupported = true
			}
			return res, nil
		}
		// Fallback to OSM if Amap fails temporarily
		if osmRes, osmErr := s.osmNearbyStops(ctx, lat, lng, city); osmErr == nil {
			osmRes.Notice = "高德接口暂不可用，已切换 OpenStreetMap 免费站点兜底（" + err.Error() + "）"
			return osmRes, nil
		}
		return nil, err
	}

	return s.osmNearbyStops(ctx, lat, lng, city)
}

// StopArrivals returns all bus routes passing a specific stop along with live ETAs where available.
func (s *Service) StopArrivals(ctx context.Context, provider, stopID, stopName, city string, routesHint []string) (*StopArrivalsResponse, error) {
	prov := strings.ToLower(strings.TrimSpace(provider))
	if prov == "hk_kmb" || prov == "hk" {
		return s.hkKMBStopArrivals(ctx, stopID, stopName)
	}
	if prov == "hk_ctb" {
		return s.hkCTBStopArrivals(ctx, stopID, stopName, routesHint)
	}
	if prov == "amap" || (prov == "" && s.amapKey(ctx) != "") {
		res, err := s.amapStopArrivals(ctx, stopID, stopName, city, routesHint)
		if err != nil {
			return nil, err
		}
		s.overlayCustomStopArrivals(ctx, res)
		return res, nil
	}
	res := s.osmStopArrivals(ctx, stopID, stopName, city, routesHint)
	s.overlayCustomStopArrivals(ctx, res)
	return res, nil
}

// Search searches both stops and bus routes by keyword across HK and Mainland China providers.
func (s *Service) Search(ctx context.Context, query, city string, lat, lng float64, provider string) (*SearchResponse, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return &SearchResponse{Query: q, City: city, Stops: []Stop{}, Routes: []RouteSummary{}}, nil
	}
	city = strings.TrimSpace(city)
	if city == "" {
		city = s.defaultCity(ctx)
	}
	prov := strings.ToLower(strings.TrimSpace(provider))

	useHK := prov == "hk_kmb" || prov == "hk_ctb" || prov == "hk" ||
		((prov == "" || prov == "auto") && (IsHongKongCoord(lat, lng) || IsHongKongCity(city)))

	if useHK {
		return s.hkSearch(ctx, q)
	}

	if s.amapKey(ctx) != "" && prov != "osm" {
		res, err := s.amapSearch(ctx, q, city)
		if err == nil {
			return res, nil
		}
	}

	// Zero-key fallback: try OSM + HK search if query looks like a Hong Kong route/place or no Amap key
	res, err := s.osmSearch(ctx, q, city, lat, lng)
	if err != nil {
		return &SearchResponse{
			Query:    q,
			City:     city,
			Provider: "osm",
			Notice:   "暂未配置高德 Web Key，搜索覆盖范围有限；可在管理后台填入免费高德 Key 解锁全国车站与线路搜索",
			Stops:    []Stop{},
			Routes:   []RouteSummary{},
		}, nil
	}
	return res, nil
}

// RouteDetail returns the complete ordered stop list, direction toggle, operating hours, and live bus positions.
func (s *Service) RouteDetail(ctx context.Context, provider, route, direction, serviceType, city string) (*RouteDetailResponse, error) {
	prov := strings.ToLower(strings.TrimSpace(provider))
	route = strings.TrimSpace(route)
	if route == "" {
		return nil, fmt.Errorf("route is required")
	}
	if direction == "" {
		direction = "O"
	}
	if serviceType == "" {
		serviceType = "1"
	}
	if city == "" {
		city = s.defaultCity(ctx)
	}

	switch prov {
	case "hk_kmb", "hk":
		return s.hkKMBRouteDetail(ctx, route, direction, serviceType)
	case "hk_ctb":
		return s.hkCTBRouteDetail(ctx, route, direction)
	case "amap":
		res, err := s.amapRouteDetail(ctx, route, direction, city)
		if err != nil {
			return nil, err
		}
		s.overlayCustomRouteDetail(ctx, res)
		return res, nil
	default:
		if IsHongKongCity(city) {
			return s.hkKMBRouteDetail(ctx, route, direction, serviceType)
		}
		if s.amapKey(ctx) != "" {
			res, err := s.amapRouteDetail(ctx, route, direction, city)
			if err == nil {
				s.overlayCustomRouteDetail(ctx, res)
				return res, nil
			}
		}
		return s.osmRouteDetail(ctx, route, direction, city)
	}
}
