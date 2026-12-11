package transit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type amapBusline struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	StartStop  string `json:"start_stop"`
	EndStop    string `json:"end_stop"`
	StartTime  string `json:"start_time"`
	EndTime    string `json:"end_time"`
	BasicPrice string `json:"basic_price"`
	TotalPrice string `json:"total_price"`
	Busstops   []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Location string `json:"location"`
		Sequence any    `json:"sequence"`
	} `json:"busstops"`
}

type amapCachedLine struct {
	lines     []amapBusline
	fetchedAt time.Time
}

func (s *Service) amapNearbyStops(ctx context.Context, lat, lng float64, city string) (*NearbyResponse, error) {
	key := s.amapKey(ctx)
	if key == "" {
		return nil, fmt.Errorf("未配置高德 Web 服务 Key，请前往 Web 管理后台 → 工具与数据源（内附免费申请教程）配置")
	}

	gLat, gLng := WGS84ToGCJ02(lat, lng)
	u := fmt.Sprintf("%s/v3/place/around?key=%s&location=%.6f,%.6f&types=150700&radius=1200&offset=12&sortrule=distance&extensions=all",
		s.amapBaseURL, url.QueryEscape(key), gLng, gLat)

	var resp struct {
		Status string `json:"status"`
		Info   string `json:"info"`
		POIs   []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Address  any    `json:"address"`
			Location string `json:"location"`
			Distance string `json:"distance"`
			CityName string `json:"cityname"`
		} `json:"pois"`
	}
	if err := s.getJSON(ctx, u, nil, &resp); err != nil {
		return nil, fmt.Errorf("高德附近公交站请求失败: %w", err)
	}
	if resp.Status != "1" {
		return nil, fmt.Errorf("高德返回错误: %s", resp.Info)
	}

	detectedCity := city
	stops := make([]Stop, 0, len(resp.POIs))
	for _, p := range resp.POIs {
		if detectedCity == "" && p.CityName != "" {
			detectedCity = p.CityName
		}
		pLng, pLat := parseLngLat(p.Location)
		dist, _ := strconv.Atoi(strings.TrimSpace(p.Distance))
		routes := splitAmapRoutes(fmt.Sprint(p.Address))
		stops = append(stops, Stop{
			StopID:        p.ID,
			Provider:      "amap",
			Name:          cleanStopName(p.Name),
			Lat:           pLat,
			Lng:           pLng,
			DistanceM:     dist,
			City:          nonEmpty(p.CityName, detectedCity),
			RoutesPreview: routes,
		})
	}

	customURL, _ := s.customRealtimeConfig(ctx)
	notice := ""
	if customURL == "" {
		notice = "已显示高德附近公交站与经停线路；点进线路可看站点，如需大陆实时车距可在后台接入自定义实时源或点卡片一键跳高德/车来了"
	}
	return &NearbyResponse{
		Region:            "CN",
		City:              detectedCity,
		Provider:          "amap",
		RealtimeSupported: customURL != "",
		Notice:            notice,
		Stops:             stops,
	}, nil
}

func (s *Service) amapStopArrivals(ctx context.Context, stopID, stopName, city string, routesHint []string) (*StopArrivalsResponse, error) {
	key := s.amapKey(ctx)
	routes := dedupStrings(routesHint)

	// If routes weren't passed by caller (e.g., opening a saved favorite stop), fetch stop POI details from Amap
	if len(routes) == 0 && key != "" && (stopID != "" || stopName != "") {
		var u string
		if stopID != "" {
			u = fmt.Sprintf("%s/v3/place/detail?key=%s&id=%s", s.amapBaseURL, url.QueryEscape(key), url.QueryEscape(stopID))
		} else {
			u = fmt.Sprintf("%s/v3/place/text?key=%s&keywords=%s&city=%s&types=150700&offset=3&extensions=all",
				s.amapBaseURL, url.QueryEscape(key), url.QueryEscape(stopName), url.QueryEscape(city))
		}
		var resp struct {
			Status string `json:"status"`
			POIs   []struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Address  any    `json:"address"`
				CityName string `json:"cityname"`
			} `json:"pois"`
		}
		if err := s.getJSON(ctx, u, nil, &resp); err == nil && resp.Status == "1" && len(resp.POIs) > 0 {
			p := resp.POIs[0]
			if stopName == "" {
				stopName = cleanStopName(p.Name)
			}
			if city == "" {
				city = p.CityName
			}
			routes = splitAmapRoutes(fmt.Sprint(p.Address))
		}
	}

	arrivals := make([]ArrivalRoute, 0, len(routes))
	for _, rName := range routes {
		shortName, dirHint := splitRouteLabel(rName)
		ar := ArrivalRoute{
			Route:       shortName,
			Company:     "公交",
			Provider:    "amap",
			Direction:   "O",
			ServiceType: "1",
			Destination: dirHint,
			ETAs:        []ETAItem{},
		}
		// Best-effort enrichment from cached Amap busline cache (zero extra latency if already warm)
		if cached := s.getCachedAmapLine(city, shortName); len(cached) > 0 {
			bl := cached[0]
			ar.Origin = bl.StartStop
			if ar.Destination == "" {
				ar.Destination = bl.EndStop
			}
			ar.StartTime = FormatHHMM(bl.StartTime)
			ar.EndTime = FormatHHMM(bl.EndTime)
			ar.Fare = formatAmapFare(bl.BasicPrice, bl.TotalPrice)
		}
		arrivals = append(arrivals, ar)
	}

	customURL, _ := s.customRealtimeConfig(ctx)
	notice := ""
	if customURL == "" {
		notice = "点击任意线路可查看完整途经站点与首末班，或一键跳高德/车来了看实时车距"
	}
	return &StopArrivalsResponse{
		StopID:            stopID,
		StopName:          stopName,
		Provider:          "amap",
		City:              city,
		RealtimeSupported: customURL != "",
		UpdatedAt:         time.Now().Format("15:04:05"),
		Notice:            notice,
		Arrivals:          arrivals,
	}, nil
}

func (s *Service) amapSearch(ctx context.Context, query, city string) (*SearchResponse, error) {
	key := s.amapKey(ctx)
	if key == "" {
		return nil, fmt.Errorf("未配置高德 Web 服务 Key，请前往 Web 管理后台 → 工具与数据源（内附免费申请教程）配置")
	}

	var stops []Stop
	var routes []RouteSummary
	var wg sync.WaitGroup

	// 1. Search stops via POI text search
	wg.Add(1)
	go func() {
		defer wg.Done()
		u := fmt.Sprintf("%s/v3/place/text?key=%s&keywords=%s&city=%s&types=150700&offset=12&extensions=all",
			s.amapBaseURL, url.QueryEscape(key), url.QueryEscape(query), url.QueryEscape(city))
		var resp struct {
			Status string `json:"status"`
			POIs   []struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Address  any    `json:"address"`
				Location string `json:"location"`
				CityName string `json:"cityname"`
			} `json:"pois"`
		}
		if err := s.getJSON(ctx, u, nil, &resp); err == nil && resp.Status == "1" {
			for _, p := range resp.POIs {
				pLng, pLat := parseLngLat(p.Location)
				stops = append(stops, Stop{
					StopID:        p.ID,
					Provider:      "amap",
					Name:          cleanStopName(p.Name),
					Lat:           pLat,
					Lng:           pLng,
					City:          nonEmpty(p.CityName, city),
					RoutesPreview: splitAmapRoutes(fmt.Sprint(p.Address)),
				})
			}
		}
	}()

	// 2. Search bus lines via Amap bus/linename
	wg.Add(1)
	go func() {
		defer wg.Done()
		lines, err := s.fetchAmapBuslines(ctx, query, city)
		if err != nil {
			return
		}
		for i, bl := range lines {
			if i >= 10 {
				break
			}
			shortName, _ := splitRouteLabel(bl.Name)
			dir := "O"
			if i%2 == 1 {
				dir = "I"
			}
			routes = append(routes, RouteSummary{
				Provider:    "amap",
				Company:     "公交",
				Route:       shortName,
				Direction:   dir,
				ServiceType: "1",
				Origin:      bl.StartStop,
				Destination: bl.EndStop,
				City:        city,
				StartTime:   FormatHHMM(bl.StartTime),
				EndTime:     FormatHHMM(bl.EndTime),
				Fare:        formatAmapFare(bl.BasicPrice, bl.TotalPrice),
			})
		}
	}()
	wg.Wait()

	if stops == nil {
		stops = []Stop{}
	}
	if routes == nil {
		routes = []RouteSummary{}
	}
	return &SearchResponse{
		Query:    query,
		City:     city,
		Provider: "amap",
		Stops:    stops,
		Routes:   routes,
	}, nil
}

func (s *Service) amapRouteDetail(ctx context.Context, route, direction, city string) (*RouteDetailResponse, error) {
	lines, err := s.fetchAmapBuslines(ctx, route, city)
	if err != nil || len(lines) == 0 {
		// Graceful fallback to OSM Overpass if Amap bus/linename isn't enabled on this key
		if osmRes, osmErr := s.osmRouteDetail(ctx, route, direction, city); osmErr == nil && len(osmRes.Stops) > 0 {
			osmRes.Notice = "当前高德 Key 未开通高级公交线路接口，已自动从 OpenStreetMap 获取参考途经站点"
			return osmRes, nil
		}
		if err != nil {
			return nil, fmt.Errorf("查询线路 %s 详情失败（%v），请确认高德 Key 已勾选公交线路权限或点下方一键跳转高德查看", route, err)
		}
		return nil, fmt.Errorf("未在 %s 找到线路 %s", city, route)
	}

	idx := 0
	oppDir := ""
	if len(lines) >= 2 {
		if strings.EqualFold(direction, "I") {
			idx = 1
			oppDir = "O"
		} else {
			idx = 0
			oppDir = "I"
		}
	}
	bl := lines[idx]
	shortName, _ := splitRouteLabel(bl.Name)

	stops := make([]RouteStopPoint, 0, len(bl.Busstops))
	for i, bs := range bl.Busstops {
		seqNum, _ := strconv.Atoi(fmt.Sprint(bs.Sequence))
		if seqNum <= 0 {
			seqNum = i + 1
		}
		bLng, bLat := parseLngLat(bs.Location)
		stops = append(stops, RouteStopPoint{
			Seq:        seqNum,
			StopID:     bs.ID,
			Name:       cleanStopName(bs.Name),
			Lat:        bLat,
			Lng:        bLng,
			NextETAMin: -1,
		})
	}

	customURL, _ := s.customRealtimeConfig(ctx)
	return &RouteDetailResponse{
		Provider:          "amap",
		Company:           "公交",
		Route:             shortName,
		Direction:         nonEmpty(direction, "O"),
		OppositeDirection: oppDir,
		ServiceType:       "1",
		Origin:            bl.StartStop,
		Destination:       bl.EndStop,
		City:              city,
		StartTime:         FormatHHMM(bl.StartTime),
		EndTime:           FormatHHMM(bl.EndTime),
		Fare:              formatAmapFare(bl.BasicPrice, bl.TotalPrice),
		RealtimeSupported: customURL != "",
		UpdatedAt:         time.Now().Format("15:04:05"),
		Stops:             stops,
	}, nil
}

func (s *Service) fetchAmapBuslines(ctx context.Context, keyword, city string) ([]amapBusline, error) {
	key := s.amapKey(ctx)
	if key == "" {
		return nil, fmt.Errorf("未配置高德 Key")
	}
	cacheKey := strings.ToLower(strings.TrimSpace(city) + "|" + strings.TrimSpace(keyword))
	if cached := s.getCachedAmapLine(city, keyword); len(cached) > 0 {
		return cached, nil
	}

	u := fmt.Sprintf("%s/v3/bus/linename?key=%s&keywords=%s&city=%s&extensions=all&output=JSON",
		s.amapBaseURL, url.QueryEscape(key), url.QueryEscape(keyword), url.QueryEscape(city))
	var resp struct {
		Status   string        `json:"status"`
		Info     string        `json:"info"`
		Buslines []amapBusline `json:"buslines"`
	}
	if err := s.getJSON(ctx, u, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "1" {
		return nil, fmt.Errorf("%s", resp.Info)
	}
	if len(resp.Buslines) > 0 {
		s.amapLineMu.Lock()
		s.amapLineCache[cacheKey] = amapCachedLine{lines: resp.Buslines, fetchedAt: time.Now()}
		s.amapLineMu.Unlock()
	}
	return resp.Buslines, nil
}

func (s *Service) getCachedAmapLine(city, keyword string) []amapBusline {
	cacheKey := strings.ToLower(strings.TrimSpace(city) + "|" + strings.TrimSpace(keyword))
	s.amapLineMu.RLock()
	entry, ok := s.amapLineCache[cacheKey]
	s.amapLineMu.RUnlock()
	if ok && time.Since(entry.fetchedAt) < 12*time.Hour {
		return entry.lines
	}
	return nil
}

// --- Zero-Key OpenStreetMap Overpass Fallback ---

func (s *Service) osmNearbyStops(ctx context.Context, lat, lng float64, city string) (*NearbyResponse, error) {
	if lat == 0 && lng == 0 {
		return &NearbyResponse{
			Region:            "CN",
			City:              city,
			Provider:          "osm",
			RealtimeSupported: false,
			Notice:            "未获取到定位；请在管理后台填入免费高德 Web Key，或开启手机定位权限",
			Stops:             []Stop{},
		}, nil
	}

	q := fmt.Sprintf(`[out:json][timeout:8];(node["highway"="bus_stop"](around:900,%.5f,%.5f);node["public_transport"="platform"]["bus"="yes"](around:900,%.5f,%.5f);)->.stops;.stops out body;rel(bn.stops)["type"="route"]["route"="bus"];out tags;`,
		lat, lng, lat, lng)
	form := url.Values{"data": {q}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.overpassBaseURL, strings.NewReader(form))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "FamilyAgent/0.3")
	resp, err := s.clientFor(ctx).Do(req)
	if err != nil {
		return &NearbyResponse{
			Region:            "CN",
			City:              city,
			Provider:          "osm",
			RealtimeSupported: false,
			Notice:            "免费开放地图暂不可达；建议在管理后台配置免费高德地图 Web Key 获得极速稳定的全国公交数据",
			Stops:             []Stop{},
		}, nil
	}
	defer resp.Body.Close()

	var raw struct {
		Elements []struct {
			Type string            `json:"type"`
			ID   int64             `json:"id"`
			Lat  float64           `json:"lat"`
			Lon  float64           `json:"lon"`
			Tags map[string]string `json:"tags"`
		} `json:"elements"`
	}
	if err := decodeHTTPJSON(resp, &raw); err != nil {
		return &NearbyResponse{Region: "CN", City: city, Provider: "osm", Stops: []Stop{}, Notice: "解析免费开放地图数据失败，建议配置高德 Web Key"}, nil
	}

	areaRoutes := make([]string, 0)
	seenRoute := make(map[string]bool)
	stops := make([]Stop, 0, 12)
	for _, el := range raw.Elements {
		if el.Type == "relation" {
			ref := strings.TrimSpace(el.Tags["ref"])
			if ref == "" {
				ref = strings.TrimSpace(el.Tags["name"])
			}
			if ref != "" && !seenRoute[ref] {
				seenRoute[ref] = true
				areaRoutes = append(areaRoutes, ref)
			}
		}
	}
	for _, el := range raw.Elements {
		if el.Type != "node" {
			continue
		}
		name := nonEmpty(el.Tags["name:zh"], el.Tags["name"])
		if name == "" {
			continue
		}
		rList := splitAmapRoutes(el.Tags["route_ref"])
		if len(rList) == 0 && len(areaRoutes) > 0 {
			limit := len(areaRoutes)
			if limit > 8 {
				limit = 8
			}
			rList = areaRoutes[:limit]
		}
		stops = append(stops, Stop{
			StopID:        fmt.Sprintf("osm_%d", el.ID),
			Provider:      "osm",
			Name:          name,
			Lat:           el.Lat,
			Lng:           el.Lon,
			DistanceM:     HaversineMeters(lat, lng, el.Lat, el.Lon),
			City:          city,
			RoutesPreview: rList,
		})
	}
	sort.Slice(stops, func(i, j int) bool { return stops[i].DistanceM < stops[j].DistanceM })
	if len(stops) > 12 {
		stops = stops[:12]
	}

	return &NearbyResponse{
		Region:            "CN",
		City:              city,
		Provider:          "osm",
		RealtimeSupported: false,
		Notice:            "当前使用零 Key 开放地图兜底；在管理后台填入免费高德 Key（或自定义实时公交源）可解锁更完整的全国车站与线路数据",
		Stops:             stops,
	}, nil
}

func (s *Service) osmStopArrivals(_ context.Context, stopID, stopName, city string, routesHint []string) *StopArrivalsResponse {
	arrivals := make([]ArrivalRoute, 0, len(routesHint))
	for _, r := range dedupStrings(routesHint) {
		shortName, dir := splitRouteLabel(r)
		arrivals = append(arrivals, ArrivalRoute{
			Route:       shortName,
			Company:     "公交",
			Provider:    "osm",
			Direction:   "O",
			ServiceType: "1",
			Destination: dir,
			ETAs:        []ETAItem{},
		})
	}
	return &StopArrivalsResponse{
		StopID:            stopID,
		StopName:          stopName,
		Provider:          "osm",
		City:              city,
		RealtimeSupported: false,
		UpdatedAt:         time.Now().Format("15:04:05"),
		Notice:            "配置高德 Key 或自定义实时公交源后可显示完整首末班与实时车距；也可直接点击卡片跳转高德/车来了",
		Arrivals:          arrivals,
	}
}

func (s *Service) osmSearch(ctx context.Context, query, city string, lat, lng float64) (*SearchResponse, error) {
	if lat == 0 && lng == 0 {
		return &SearchResponse{
			Query:    query,
			City:     city,
			Provider: "osm",
			Notice:   "请在管理后台配置免费高德地图 Web Key 以支持全国站名与线路精准搜索",
			Stops:    []Stop{},
			Routes:   []RouteSummary{},
		}, nil
	}
	nearby, err := s.osmNearbyStops(ctx, lat, lng, city)
	if err != nil {
		return nil, err
	}
	ql := strings.ToLower(query)
	var matchedStops []Stop
	var matchedRoutes []RouteSummary
	seenR := make(map[string]bool)
	for _, st := range nearby.Stops {
		if strings.Contains(strings.ToLower(st.Name), ql) {
			matchedStops = append(matchedStops, st)
		}
		for _, r := range st.RoutesPreview {
			if strings.Contains(strings.ToLower(r), ql) && !seenR[r] {
				seenR[r] = true
				matchedRoutes = append(matchedRoutes, RouteSummary{
					Provider:    "osm",
					Company:     "公交",
					Route:       r,
					Direction:   "O",
					ServiceType: "1",
					City:        city,
				})
			}
		}
	}
	if matchedStops == nil {
		matchedStops = []Stop{}
	}
	if matchedRoutes == nil {
		matchedRoutes = []RouteSummary{}
	}
	return &SearchResponse{
		Query:    query,
		City:     city,
		Provider: "osm",
		Notice:   "当前仅在周边范围检索；在管理后台填入免费高德 Web Key 即可解锁全城搜站/搜车",
		Stops:    matchedStops,
		Routes:   matchedRoutes,
	}, nil
}

func (s *Service) osmRouteDetail(_ context.Context, route, direction, city string) (*RouteDetailResponse, error) {
	return &RouteDetailResponse{
		Provider:          "osm",
		Company:           "公交",
		Route:             route,
		Direction:         nonEmpty(direction, "O"),
		ServiceType:       "1",
		City:              city,
		RealtimeSupported: false,
		UpdatedAt:         time.Now().Format("15:04:05"),
		Notice:            "请在管理后台配置高德地图 Web Key（开启公交线路服务）查看完整沿途站点，或点下方按钮一键跳转高德/车来了",
		Stops:             []RouteStopPoint{},
	}, nil
}

// --- Pluggable Custom Mainland Real-Time Bus Provider Overlay ---
// Contract for user-configured `transit_realtime_api_url`:
//   GET {base}/arrivals?city=...&stop_id=...&stop_name=...&routes=...
//   Returns: { "arrivals": [ { "route": "M191", "destination": "...", "etas": [ { "minutes": 4, "stops_away": 2, "remark": "实时", "is_realtime": true } ] } ] }
//   GET {base}/route?city=...&route=...&direction=O
//   Returns: { "stops": [ { "seq": 1, "name": "...", "next_eta_min": 2, "bus_approaching": true } ] }

func (s *Service) overlayCustomStopArrivals(ctx context.Context, res *StopArrivalsResponse) {
	baseURL, apiKey := s.customRealtimeConfig(ctx)
	if baseURL == "" || res == nil {
		return
	}
	routeNames := make([]string, 0, len(res.Arrivals))
	for _, a := range res.Arrivals {
		routeNames = append(routeNames, a.Route)
	}
	u := fmt.Sprintf("%s/arrivals?city=%s&stop_id=%s&stop_name=%s&routes=%s",
		baseURL,
		url.QueryEscape(res.City),
		url.QueryEscape(res.StopID),
		url.QueryEscape(res.StopName),
		url.QueryEscape(strings.Join(routeNames, ",")),
	)
	headers := map[string]string{}
	if apiKey != "" {
		headers["Authorization"] = "Bearer " + apiKey
	}
	var payload struct {
		Arrivals []ArrivalRoute `json:"arrivals"`
	}
	if err := s.getJSON(ctx, u, headers, &payload); err != nil || len(payload.Arrivals) == 0 {
		return
	}

	byRoute := make(map[string]ArrivalRoute, len(payload.Arrivals))
	for _, a := range payload.Arrivals {
		byRoute[strings.ToUpper(strings.TrimSpace(a.Route))] = a
	}
	merged := make([]ArrivalRoute, 0, len(res.Arrivals))
	seen := make(map[string]bool)
	for _, orig := range res.Arrivals {
		k := strings.ToUpper(strings.TrimSpace(orig.Route))
		seen[k] = true
		if live, ok := byRoute[k]; ok {
			if len(live.ETAs) > 0 {
				orig.ETAs = live.ETAs
			}
			if live.Destination != "" {
				orig.Destination = live.Destination
			}
			if live.StartTime != "" {
				orig.StartTime = live.StartTime
			}
			if live.EndTime != "" {
				orig.EndTime = live.EndTime
			}
		}
		merged = append(merged, orig)
	}
	for _, live := range payload.Arrivals {
		k := strings.ToUpper(strings.TrimSpace(live.Route))
		if !seen[k] {
			if live.Provider == "" {
				live.Provider = "custom"
			}
			merged = append(merged, live)
		}
	}
	res.Arrivals = merged
	res.RealtimeSupported = true
	res.Notice = ""
}

func (s *Service) overlayCustomRouteDetail(ctx context.Context, res *RouteDetailResponse) {
	baseURL, apiKey := s.customRealtimeConfig(ctx)
	if baseURL == "" || res == nil {
		return
	}
	u := fmt.Sprintf("%s/route?city=%s&route=%s&direction=%s",
		baseURL,
		url.QueryEscape(res.City),
		url.QueryEscape(res.Route),
		url.QueryEscape(res.Direction),
	)
	headers := map[string]string{}
	if apiKey != "" {
		headers["Authorization"] = "Bearer " + apiKey
	}
	var payload struct {
		Stops []RouteStopPoint `json:"stops"`
	}
	if err := s.getJSON(ctx, u, headers, &payload); err != nil || len(payload.Stops) == 0 {
		return
	}
	if len(res.Stops) == 0 {
		res.Stops = payload.Stops
		res.RealtimeSupported = true
		return
	}
	bySeq := make(map[int]RouteStopPoint, len(payload.Stops))
	byName := make(map[string]RouteStopPoint, len(payload.Stops))
	for _, st := range payload.Stops {
		if st.Seq > 0 {
			bySeq[st.Seq] = st
		}
		if st.Name != "" {
			byName[cleanStopName(st.Name)] = st
		}
	}
	for i := range res.Stops {
		if live, ok := bySeq[res.Stops[i].Seq]; ok {
			res.Stops[i].NextETAMin = live.NextETAMin
			res.Stops[i].NextETAText = nonEmpty(live.NextETAText, FormatMinutesLabel(live.NextETAMin))
			res.Stops[i].BusApproaching = live.BusApproaching
		} else if live, ok := byName[cleanStopName(res.Stops[i].Name)]; ok {
			res.Stops[i].NextETAMin = live.NextETAMin
			res.Stops[i].NextETAText = nonEmpty(live.NextETAText, FormatMinutesLabel(live.NextETAMin))
			res.Stops[i].BusApproaching = live.BusApproaching
		}
	}
	res.RealtimeSupported = true
}

// --- Utilities ---

func decodeHTTPJSON(resp *http.Response, out any) error {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func parseLngLat(raw string) (float64, float64) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 2 {
		return 0, 0
	}
	lng, _ := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lat, _ := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	return lng, lat
}

func cleanStopName(name string) string {
	s := strings.TrimSpace(name)
	s = strings.TrimSuffix(s, "(公交站)")
	s = strings.TrimSuffix(s, "（公交站）")
	return strings.TrimSpace(s)
}

func splitAmapRoutes(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "[]" {
		return []string{}
	}
	f := strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == '；' || r == ',' || r == '、' || r == '/'
	})
	return dedupStrings(f)
}

func splitRouteLabel(raw string) (routeName, dirHint string) {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexAny(s, "(（"); idx > 0 {
		routeName = strings.TrimSpace(s[:idx])
		rest := strings.TrimSpace(s[idx+1:])
		rest = strings.TrimRight(rest, ")）")
		return routeName, rest
	}
	return s, ""
}

func formatAmapFare(basic, total string) string {
	b := strings.TrimSpace(basic)
	t := strings.TrimSpace(total)
	if b == "" && t == "" {
		return ""
	}
	if b != "" && t != "" && b != t {
		return fmt.Sprintf("¥%s~%s", b, t)
	}
	v := nonEmpty(b, t)
	return "¥" + v
}

func dedupStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func nonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
