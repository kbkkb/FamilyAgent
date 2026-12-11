package transit

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type kmbStopRecord struct {
	Stop   string `json:"stop"`
	NameEn string `json:"name_en"`
	NameTc string `json:"name_tc"`
	NameSc string `json:"name_sc"`
	Lat    string `json:"lat"`
	Long   string `json:"long"`
	LatF   float64
	LngF   float64
}

func (k kmbStopRecord) displayName() string {
	if strings.TrimSpace(k.NameSc) != "" {
		return strings.TrimSpace(k.NameSc)
	}
	if strings.TrimSpace(k.NameTc) != "" {
		return strings.TrimSpace(k.NameTc)
	}
	return strings.TrimSpace(k.NameEn)
}

type kmbRouteRecord struct {
	Route       string `json:"route"`
	Bound       string `json:"bound"` // O | I
	ServiceType string `json:"service_type"`
	OrigEn      string `json:"orig_en"`
	OrigTc      string `json:"orig_tc"`
	OrigSc      string `json:"orig_sc"`
	DestEn      string `json:"dest_en"`
	DestTc      string `json:"dest_tc"`
	DestSc      string `json:"dest_sc"`
}

func pickCN(sc, tc, en string) string {
	if s := strings.TrimSpace(sc); s != "" {
		return s
	}
	if s := strings.TrimSpace(tc); s != "" {
		return s
	}
	return strings.TrimSpace(en)
}

type ctbRouteRecord struct {
	Co     string `json:"co"`
	Route  string `json:"route"`
	OrigEn string `json:"orig_en"`
	OrigTc string `json:"orig_tc"`
	OrigSc string `json:"orig_sc"`
	DestEn string `json:"dest_en"`
	DestTc string `json:"dest_tc"`
	DestSc string `json:"dest_sc"`
}

type ctbStopRecord struct {
	Stop   string `json:"stop"`
	NameEn string `json:"name_en"`
	NameTc string `json:"name_tc"`
	NameSc string `json:"name_sc"`
	Lat    string `json:"lat"`
	Long   string `json:"long"`
}

func (s *Service) ensureKMBStatic(ctx context.Context) error {
	s.kmbMu.RLock()
	fresh := len(s.kmbStops) > 0 && len(s.kmbRoutes) > 0 && time.Since(s.kmbLoadedAt) < 12*time.Hour
	s.kmbMu.RUnlock()
	if fresh {
		return nil
	}

	var stopResp struct {
		Data []kmbStopRecord `json:"data"`
	}
	var routeResp struct {
		Data []kmbRouteRecord `json:"data"`
	}

	var wg sync.WaitGroup
	var errStop, errRoute error
	wg.Add(2)
	go func() {
		defer wg.Done()
		errStop = s.getJSON(ctx, s.kmbBaseURL+"/v1/transport/kmb/stop", nil, &stopResp)
	}()
	go func() {
		defer wg.Done()
		errRoute = s.getJSON(ctx, s.kmbBaseURL+"/v1/transport/kmb/route/", nil, &routeResp)
	}()
	wg.Wait()

	if errStop != nil {
		return fmt.Errorf("加载香港九巴站点表失败: %w", errStop)
	}
	if errRoute != nil {
		return fmt.Errorf("加载香港九巴线路表失败: %w", errRoute)
	}

	byID := make(map[string]kmbStopRecord, len(stopResp.Data))
	for i := range stopResp.Data {
		stopResp.Data[i].LatF, _ = strconv.ParseFloat(strings.TrimSpace(stopResp.Data[i].Lat), 64)
		stopResp.Data[i].LngF, _ = strconv.ParseFloat(strings.TrimSpace(stopResp.Data[i].Long), 64)
		byID[stopResp.Data[i].Stop] = stopResp.Data[i]
	}

	s.kmbMu.Lock()
	s.kmbStops = stopResp.Data
	s.kmbStopByID = byID
	s.kmbRoutes = routeResp.Data
	s.kmbLoadedAt = time.Now()
	s.kmbMu.Unlock()
	return nil
}

func (s *Service) ensureCTBRoutes(ctx context.Context) error {
	s.ctbMu.RLock()
	fresh := len(s.ctbRoutes) > 0 && time.Since(s.ctbRoutesAt) < 12*time.Hour
	s.ctbMu.RUnlock()
	if fresh {
		return nil
	}
	var resp struct {
		Data []ctbRouteRecord `json:"data"`
	}
	if err := s.getJSON(ctx, s.ctbBaseURL+"/v2/transport/citybus/route/CTB", nil, &resp); err != nil {
		return err
	}
	s.ctbMu.Lock()
	s.ctbRoutes = resp.Data
	s.ctbRoutesAt = time.Now()
	s.ctbMu.Unlock()
	return nil
}

func (s *Service) hkNearbyStops(ctx context.Context, lat, lng float64) (*NearbyResponse, error) {
	if err := s.ensureKMBStatic(ctx); err != nil {
		return nil, err
	}
	// If no GPS coordinate provided, default to Mong Kok central landmark for browsing
	if lat == 0 && lng == 0 {
		lat, lng = 22.3193, 114.1694
	}
	s.kmbMu.RLock()
	stops := s.kmbStops
	s.kmbMu.RUnlock()

	type scored struct {
		rec  kmbStopRecord
		dist int
	}
	candidates := make([]scored, 0, 32)
	for _, st := range stops {
		if st.LatF == 0 && st.LngF == 0 {
			continue
		}
		// Quick bounding-box prefilter (~1.2km)
		if absFloat(st.LatF-lat) > 0.012 || absFloat(st.LngF-lng) > 0.012 {
			continue
		}
		d := HaversineMeters(lat, lng, st.LatF, st.LngF)
		if d <= 1000 {
			candidates = append(candidates, scored{rec: st, dist: d})
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].dist < candidates[j].dist })
	if len(candidates) > 12 {
		candidates = candidates[:12]
	}

	out := make([]Stop, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, Stop{
			StopID:        c.rec.Stop,
			Provider:      "hk_kmb",
			Name:          c.rec.displayName(),
			Lat:           c.rec.LatF,
			Lng:           c.rec.LngF,
			DistanceM:     c.dist,
			City:          "香港",
			RoutesPreview: []string{},
		})
	}
	return &NearbyResponse{
		Region:            "HK",
		City:              "香港",
		Provider:          "hk_kmb",
		RealtimeSupported: true,
		Stops:             out,
	}, nil
}

func (s *Service) hkKMBStopArrivals(ctx context.Context, stopID, stopName string) (*StopArrivalsResponse, error) {
	stopID = strings.TrimSpace(stopID)
	if stopID == "" {
		return nil, fmt.Errorf("stop_id is required")
	}
	_ = s.ensureKMBStatic(ctx)

	s.kmbMu.RLock()
	if stopName == "" {
		if st, ok := s.kmbStopByID[stopID]; ok {
			stopName = st.displayName()
		}
	}
	routeOrigin := make(map[string]string)
	for _, rt := range s.kmbRoutes {
		k := rt.Route + "|" + rt.Bound + "|" + rt.ServiceType
		routeOrigin[k] = pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn)
	}
	s.kmbMu.RUnlock()

	var resp struct {
		Data []struct {
			Co          string  `json:"co"`
			Route       string  `json:"route"`
			Dir         string  `json:"dir"`
			ServiceType any     `json:"service_type"`
			Seq         int     `json:"seq"`
			DestEn      string  `json:"dest_en"`
			DestTc      string  `json:"dest_tc"`
			DestSc      string  `json:"dest_sc"`
			ETASeq      int     `json:"eta_seq"`
			ETA         *string `json:"eta"`
			RmkEn       string  `json:"rmk_en"`
			RmkTc       string  `json:"rmk_tc"`
			RmkSc       string  `json:"rmk_sc"`
		} `json:"data"`
	}
	u := fmt.Sprintf("%s/v1/transport/kmb/stop-eta/%s", s.kmbBaseURL, url.PathEscape(stopID))
	if err := s.getJSON(ctx, u, nil, &resp); err != nil {
		return nil, fmt.Errorf("获取香港九巴实时班次失败: %w", err)
	}

	now := time.Now()
	grouped := make(map[string]*ArrivalRoute)
	order := make([]string, 0)

	for _, item := range resp.Data {
		stStr := strings.TrimSpace(fmt.Sprint(item.ServiceType))
		if stStr == "" || stStr == "<nil>" {
			stStr = "1"
		}
		key := fmt.Sprintf("%s|%s|%s|%s", item.Co, item.Route, item.Dir, stStr)
		ar, exists := grouped[key]
		if !exists {
			co := item.Co
			if co == "" {
				co = "KMB"
			}
			ar = &ArrivalRoute{
				Route:       item.Route,
				Company:     co,
				Provider:    "hk_kmb",
				Direction:   item.Dir,
				ServiceType: stStr,
				Origin:      routeOrigin[item.Route+"|"+item.Dir+"|"+stStr],
				Destination: pickCN(item.DestSc, item.DestTc, item.DestEn),
				StopSeq:     item.Seq,
				ETAs:        make([]ETAItem, 0, 3),
			}
			grouped[key] = ar
			order = append(order, key)
		}
		etaObj := parseHKETA(item.ETA, pickCN(item.RmkSc, item.RmkTc, item.RmkEn), now)
		if len(ar.ETAs) < 3 {
			ar.ETAs = append(ar.ETAs, etaObj)
		}
	}

	arrivals := make([]ArrivalRoute, 0, len(order))
	for _, k := range order {
		arrivals = append(arrivals, *grouped[k])
	}
	// Sort so routes with imminent real-time buses float to top, then by route name
	sort.Slice(arrivals, func(i, j int) bool {
		mi := firstValidMin(arrivals[i].ETAs)
		mj := firstValidMin(arrivals[j].ETAs)
		if mi != mj {
			return mi < mj
		}
		return arrivals[i].Route < arrivals[j].Route
	})

	return &StopArrivalsResponse{
		StopID:            stopID,
		StopName:          stopName,
		Provider:          "hk_kmb",
		City:              "香港",
		RealtimeSupported: true,
		UpdatedAt:         now.Format("15:04:05"),
		Arrivals:          arrivals,
	}, nil
}

func (s *Service) hkCTBStopArrivals(ctx context.Context, stopID, stopName string, routesHint []string) (*StopArrivalsResponse, error) {
	now := time.Now()
	arrivals := make([]ArrivalRoute, 0, len(routesHint))
	for _, rName := range routesHint {
		rName = strings.TrimSpace(rName)
		if rName == "" {
			continue
		}
		var resp struct {
			Data []struct {
				Co     string  `json:"co"`
				Route  string  `json:"route"`
				Dir    string  `json:"dir"`
				Seq    int     `json:"seq"`
				DestEn string  `json:"dest_en"`
				DestTc string  `json:"dest_tc"`
				DestSc string  `json:"dest_sc"`
				ETA    *string `json:"eta"`
				RmkEn  string  `json:"rmk_en"`
				RmkTc  string  `json:"rmk_tc"`
				RmkSc  string  `json:"rmk_sc"`
			} `json:"data"`
		}
		u := fmt.Sprintf("%s/v2/transport/citybus/eta/CTB/%s/%s", s.ctbBaseURL, url.PathEscape(stopID), url.PathEscape(rName))
		if err := s.getJSON(ctx, u, nil, &resp); err != nil || len(resp.Data) == 0 {
			continue
		}
		first := resp.Data[0]
		etas := make([]ETAItem, 0, 3)
		for _, item := range resp.Data {
			if len(etas) >= 3 {
				break
			}
			etas = append(etas, parseHKETA(item.ETA, pickCN(item.RmkSc, item.RmkTc, item.RmkEn), now))
		}
		arrivals = append(arrivals, ArrivalRoute{
			Route:       first.Route,
			Company:     "CTB",
			Provider:    "hk_ctb",
			Direction:   first.Dir,
			ServiceType: "1",
			Destination: pickCN(first.DestSc, first.DestTc, first.DestEn),
			StopSeq:     first.Seq,
			ETAs:        etas,
		})
	}
	return &StopArrivalsResponse{
		StopID:            stopID,
		StopName:          stopName,
		Provider:          "hk_ctb",
		City:              "香港",
		RealtimeSupported: true,
		UpdatedAt:         now.Format("15:04:05"),
		Arrivals:          arrivals,
	}, nil
}

func (s *Service) hkSearch(ctx context.Context, query string) (*SearchResponse, error) {
	if err := s.ensureKMBStatic(ctx); err != nil {
		return nil, err
	}
	_ = s.ensureCTBRoutes(ctx)

	qLower := strings.ToLower(strings.TrimSpace(query))
	qUpper := strings.ToUpper(strings.TrimSpace(query))

	s.kmbMu.RLock()
	kmbStops := s.kmbStops
	kmbRoutes := s.kmbRoutes
	s.kmbMu.RUnlock()

	stops := make([]Stop, 0, 12)
	for _, st := range kmbStops {
		if strings.Contains(strings.ToLower(st.NameSc), qLower) ||
			strings.Contains(strings.ToLower(st.NameTc), qLower) ||
			strings.Contains(strings.ToLower(st.NameEn), qLower) {
			stops = append(stops, Stop{
				StopID:        st.Stop,
				Provider:      "hk_kmb",
				Name:          st.displayName(),
				Lat:           st.LatF,
				Lng:           st.LngF,
				City:          "香港",
				RoutesPreview: []string{},
			})
			if len(stops) >= 12 {
				break
			}
		}
	}

	routes := make([]RouteSummary, 0, 16)
	seen := make(map[string]bool)
	// Exact route matches first
	for _, rt := range kmbRoutes {
		if strings.EqualFold(rt.Route, qUpper) {
			key := "KMB|" + rt.Route + "|" + rt.Bound + "|" + rt.ServiceType
			if !seen[key] {
				seen[key] = true
				routes = append(routes, RouteSummary{
					Provider:    "hk_kmb",
					Company:     "KMB",
					Route:       rt.Route,
					Direction:   rt.Bound,
					ServiceType: rt.ServiceType,
					Origin:      pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn),
					Destination: pickCN(rt.DestSc, rt.DestTc, rt.DestEn),
					City:        "香港",
				})
			}
		}
	}
	// Prefix / substring route or destination matches
	for _, rt := range kmbRoutes {
		if len(routes) >= 16 {
			break
		}
		if strings.HasPrefix(strings.ToUpper(rt.Route), qUpper) ||
			strings.Contains(strings.ToLower(rt.DestSc), qLower) ||
			strings.Contains(strings.ToLower(rt.DestTc), qLower) {
			key := "KMB|" + rt.Route + "|" + rt.Bound + "|" + rt.ServiceType
			if !seen[key] {
				seen[key] = true
				routes = append(routes, RouteSummary{
					Provider:    "hk_kmb",
					Company:     "KMB",
					Route:       rt.Route,
					Direction:   rt.Bound,
					ServiceType: rt.ServiceType,
					Origin:      pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn),
					Destination: pickCN(rt.DestSc, rt.DestTc, rt.DestEn),
					City:        "香港",
				})
			}
		}
	}

	// Include Citybus routes too
	s.ctbMu.RLock()
	ctbRoutes := s.ctbRoutes
	s.ctbMu.RUnlock()
	for _, rt := range ctbRoutes {
		if len(routes) >= 22 {
			break
		}
		if strings.EqualFold(rt.Route, qUpper) || strings.HasPrefix(strings.ToUpper(rt.Route), qUpper) {
			key := "CTB|" + rt.Route + "|O"
			if !seen[key] {
				seen[key] = true
				routes = append(routes, RouteSummary{
					Provider:    "hk_ctb",
					Company:     "CTB",
					Route:       rt.Route,
					Direction:   "O",
					ServiceType: "1",
					Origin:      pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn),
					Destination: pickCN(rt.DestSc, rt.DestTc, rt.DestEn),
					City:        "香港",
				})
			}
		}
	}

	return &SearchResponse{
		Query:    query,
		City:     "香港",
		Provider: "hk_kmb",
		Stops:    stops,
		Routes:   routes,
	}, nil
}

func (s *Service) hkKMBRouteDetail(ctx context.Context, route, direction, serviceType string) (*RouteDetailResponse, error) {
	if err := s.ensureKMBStatic(ctx); err != nil {
		return nil, err
	}
	route = strings.ToUpper(strings.TrimSpace(route))
	dirCode := "O"
	dirWord := "outbound"
	oppCode := "I"
	if strings.EqualFold(direction, "I") || strings.EqualFold(direction, "inbound") {
		dirCode = "I"
		dirWord = "inbound"
		oppCode = "O"
	}
	if serviceType == "" {
		serviceType = "1"
	}

	// Fetch ordered route-stops + entire route live ETAs in parallel!
	var rsResp struct {
		Data []struct {
			Seq  any    `json:"seq"`
			Stop string `json:"stop"`
		} `json:"data"`
	}
	var etaResp struct {
		Data []struct {
			Dir    string  `json:"dir"`
			Seq    int     `json:"seq"`
			ETASeq int     `json:"eta_seq"`
			ETA    *string `json:"eta"`
			RmkSc  string  `json:"rmk_sc"`
		} `json:"data"`
	}

	var wg sync.WaitGroup
	var errRS error
	wg.Add(2)
	go func() {
		defer wg.Done()
		u := fmt.Sprintf("%s/v1/transport/kmb/route-stop/%s/%s/%s", s.kmbBaseURL, url.PathEscape(route), dirWord, url.PathEscape(serviceType))
		errRS = s.getJSON(ctx, u, nil, &rsResp)
	}()
	go func() {
		defer wg.Done()
		u := fmt.Sprintf("%s/v1/transport/kmb/route-eta/%s/%s", s.kmbBaseURL, url.PathEscape(route), url.PathEscape(serviceType))
		_ = s.getJSON(ctx, u, nil, &etaResp)
	}()
	wg.Wait()

	if errRS != nil {
		return nil, fmt.Errorf("查询九巴线路 %s 站点失败: %w", route, errRS)
	}
	// If requested direction has no stops (e.g., circular route only has Outbound), fallback to opposite
	if len(rsResp.Data) == 0 && dirCode == "I" {
		dirCode = "O"
		dirWord = "outbound"
		oppCode = ""
		u := fmt.Sprintf("%s/v1/transport/kmb/route-stop/%s/outbound/%s", s.kmbBaseURL, url.PathEscape(route), url.PathEscape(serviceType))
		_ = s.getJSON(ctx, u, nil, &rsResp)
	}

	now := time.Now()
	seqMinETA := make(map[int]int)
	for _, e := range etaResp.Data {
		if !strings.EqualFold(e.Dir, dirCode) {
			continue
		}
		parsed := parseHKETA(e.ETA, e.RmkSc, now)
		if parsed.Minutes >= 0 {
			if prev, ok := seqMinETA[e.Seq]; !ok || parsed.Minutes < prev {
				seqMinETA[e.Seq] = parsed.Minutes
			}
		}
	}

	s.kmbMu.RLock()
	stopByID := s.kmbStopByID
	var origin, dest string
	hasOpposite := false
	for _, rt := range s.kmbRoutes {
		if strings.EqualFold(rt.Route, route) && rt.ServiceType == serviceType {
			if rt.Bound == dirCode {
				origin = pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn)
				dest = pickCN(rt.DestSc, rt.DestTc, rt.DestEn)
			}
			if rt.Bound == oppCode {
				hasOpposite = true
			}
		}
	}
	s.kmbMu.RUnlock()
	if !hasOpposite {
		oppCode = ""
	}

	stops := make([]RouteStopPoint, 0, len(rsResp.Data))
	for i, item := range rsResp.Data {
		seqNum, _ := strconv.Atoi(fmt.Sprint(item.Seq))
		if seqNum <= 0 {
			seqNum = i + 1
		}
		stRec := stopByID[item.Stop]
		name := stRec.displayName()
		if name == "" {
			name = item.Stop
		}
		nextMin := -1
		nextText := ""
		approaching := false
		if m, ok := seqMinETA[seqNum]; ok {
			nextMin = m
			nextText = FormatMinutesLabel(m)
			approaching = m <= 2
		}
		stops = append(stops, RouteStopPoint{
			Seq:            seqNum,
			StopID:         item.Stop,
			Name:           name,
			Lat:            stRec.LatF,
			Lng:            stRec.LngF,
			NextETAMin:     nextMin,
			NextETAText:    nextText,
			BusApproaching: approaching,
		})
	}

	return &RouteDetailResponse{
		Provider:          "hk_kmb",
		Company:           "KMB",
		Route:             route,
		Direction:         dirCode,
		OppositeDirection: oppCode,
		ServiceType:       serviceType,
		Origin:            origin,
		Destination:       dest,
		City:              "香港",
		RealtimeSupported: true,
		UpdatedAt:         now.Format("15:04:05"),
		Stops:             stops,
	}, nil
}

func (s *Service) hkCTBRouteDetail(ctx context.Context, route, direction string) (*RouteDetailResponse, error) {
	_ = s.ensureCTBRoutes(ctx)
	route = strings.ToUpper(strings.TrimSpace(route))
	dirCode := "O"
	dirWord := "outbound"
	oppCode := "I"
	if strings.EqualFold(direction, "I") || strings.EqualFold(direction, "inbound") {
		dirCode = "I"
		dirWord = "inbound"
		oppCode = "O"
	}

	var rsResp struct {
		Data []struct {
			Seq  int    `json:"seq"`
			Stop string `json:"stop"`
		} `json:"data"`
	}
	u := fmt.Sprintf("%s/v2/transport/citybus/route-stop/CTB/%s/%s", s.ctbBaseURL, url.PathEscape(route), dirWord)
	if err := s.getJSON(ctx, u, nil, &rsResp); err != nil {
		return nil, fmt.Errorf("查询城巴线路 %s 站点失败: %w", route, err)
	}

	// Resolve CTB stop names concurrently (cached in memory, cap concurrency to 8)
	stops := make([]RouteStopPoint, len(rsResp.Data))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, item := range rsResp.Data {
		idx := i
		stID := item.Stop
		seqNum := item.Seq
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rec := s.getCTBStop(ctx, stID)
			latF, _ := strconv.ParseFloat(rec.Lat, 64)
			lngF, _ := strconv.ParseFloat(rec.Long, 64)
			name := pickCN(rec.NameSc, rec.NameTc, rec.NameEn)
			if name == "" {
				name = stID
			}
			stops[idx] = RouteStopPoint{
				Seq:        seqNum,
				StopID:     stID,
				Name:       name,
				Lat:        latF,
				Lng:        lngF,
				NextETAMin: -1,
			}
		}()
	}
	wg.Wait()

	var origin, dest string
	s.ctbMu.RLock()
	for _, rt := range s.ctbRoutes {
		if strings.EqualFold(rt.Route, route) {
			if dirCode == "O" {
				origin = pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn)
				dest = pickCN(rt.DestSc, rt.DestTc, rt.DestEn)
			} else {
				origin = pickCN(rt.DestSc, rt.DestTc, rt.DestEn)
				dest = pickCN(rt.OrigSc, rt.OrigTc, rt.OrigEn)
			}
			break
		}
	}
	s.ctbMu.RUnlock()

	return &RouteDetailResponse{
		Provider:          "hk_ctb",
		Company:           "CTB",
		Route:             route,
		Direction:         dirCode,
		OppositeDirection: oppCode,
		ServiceType:       "1",
		Origin:            origin,
		Destination:       dest,
		City:              "香港",
		RealtimeSupported: true,
		UpdatedAt:         time.Now().Format("15:04:05"),
		Stops:             stops,
	}, nil
}

func (s *Service) getCTBStop(ctx context.Context, stopID string) ctbStopRecord {
	s.ctbMu.RLock()
	if rec, ok := s.ctbStopCache[stopID]; ok {
		s.ctbMu.RUnlock()
		return rec
	}
	s.ctbMu.RUnlock()

	var resp struct {
		Data ctbStopRecord `json:"data"`
	}
	u := fmt.Sprintf("%s/v2/transport/citybus/stop/%s", s.ctbBaseURL, url.PathEscape(stopID))
	if err := s.getJSON(ctx, u, nil, &resp); err == nil && resp.Data.Stop != "" {
		s.ctbMu.Lock()
		s.ctbStopCache[stopID] = resp.Data
		s.ctbMu.Unlock()
		return resp.Data
	}
	return ctbStopRecord{Stop: stopID}
}

func parseHKETA(etaPtr *string, remark string, now time.Time) ETAItem {
	if etaPtr == nil || strings.TrimSpace(*etaPtr) == "" {
		rmk := strings.TrimSpace(remark)
		if rmk == "" {
			rmk = "暂无实时班次"
		}
		return ETAItem{Minutes: -1, StopsAway: -1, Remark: rmk, IsRealtime: false}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(*etaPtr))
	if err != nil {
		return ETAItem{Minutes: -1, StopsAway: -1, Remark: strings.TrimSpace(remark), IsRealtime: false}
	}
	mins := int(t.Sub(now).Minutes() + 0.5)
	if mins < 0 {
		mins = 0
	}
	isReal := !strings.Contains(remark, "原定") && !strings.Contains(strings.ToLower(remark), "scheduled")
	rmk := strings.TrimSpace(remark)
	if rmk == "" {
		if mins == 0 {
			rmk = "即将进站"
		} else {
			rmk = "实时"
		}
	}
	return ETAItem{
		Minutes:    mins,
		ETATime:    t.In(now.Location()).Format("15:04"),
		StopsAway:  -1,
		Remark:     rmk,
		IsRealtime: isReal,
	}
}

func firstValidMin(etas []ETAItem) int {
	for _, e := range etas {
		if e.Minutes >= 0 {
			return e.Minutes
		}
	}
	return 99999
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
