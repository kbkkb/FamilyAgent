package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

// --- 1. Global Weather (Open-Meteo + wttr.in parallel race + 10-min cache, worldwide, zero API key) ---

type weatherCacheEntry struct {
	data      any
	expiresAt time.Time
}

type weatherMultiCache struct {
	mu      sync.RWMutex
	entries map[string]weatherCacheEntry
}

func newWeatherMultiCache() *weatherMultiCache {
	return &weatherMultiCache{entries: make(map[string]weatherCacheEntry)}
}

func (r *Registry) runGlobalWeather(ctx context.Context, _ ExecContext, args map[string]any) (any, error) {
	locName := strings.TrimSpace(strArg(args, "location", ""))
	if locName == "" {
		return nil, fmt.Errorf("location is required")
	}
	includeForecast := boolArg(args, "include_forecast", true)
	cacheKey := fmt.Sprintf("%s|%v", strings.ToLower(locName), includeForecast)

	if r.weatherCache != nil {
		r.weatherCache.mu.RLock()
		ent, ok := r.weatherCache.entries[cacheKey]
		r.weatherCache.mu.RUnlock()
		if ok && time.Now().Before(ent.expiresAt) {
			return ent.data, nil
		}
	}

	// Race Open-Meteo and wttr.in concurrently so whichever responds first wins immediately!
	raceCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()

	type weatherRes struct {
		data any
		err  error
	}
	ch := make(chan weatherRes, 2)
	go func() {
		d, err := r.fetchOpenMeteoWeather(raceCtx, locName, includeForecast)
		ch <- weatherRes{data: d, err: err}
	}()
	go func() {
		d, err := r.fetchWttrFallback(raceCtx, locName, includeForecast)
		ch <- weatherRes{data: d, err: err}
	}()

	var lastErr error
	for i := 0; i < 2; i++ {
		res := <-ch
		if res.err == nil && res.data != nil {
			cancel() // Cancel the slower source immediately
			if r.weatherCache != nil {
				r.weatherCache.mu.Lock()
				r.weatherCache.entries[cacheKey] = weatherCacheEntry{
					data:      res.data,
					expiresAt: time.Now().Add(10 * time.Minute),
				}
				r.weatherCache.mu.Unlock()
			}
			return res.data, nil
		}
		if res.err != nil {
			lastErr = res.err
		}
	}
	return nil, fmt.Errorf("fetch weather failed: %v", lastErr)
}

func (r *Registry) fetchOpenMeteoWeather(ctx context.Context, locName string, includeForecast bool) (any, error) {
	// Geocode city name globally (supports Chinese, English, Japanese, etc.)
	geoURL := fmt.Sprintf("https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&language=zh&format=json", url.QueryEscape(locName))
	var geo struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
			Timezone  string  `json:"timezone"`
		} `json:"results"`
	}
	if err := r.getJSON(ctx, geoURL, &geo); err != nil {
		return nil, fmt.Errorf("geocode failed: %w", err)
	}
	if len(geo.Results) == 0 {
		// Retry in English/default language
		geoURL2 := fmt.Sprintf("https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&format=json", url.QueryEscape(locName))
		if err := r.getJSON(ctx, geoURL2, &geo); err != nil || len(geo.Results) == 0 {
			return nil, fmt.Errorf("location not found in open-meteo: %s", locName)
		}
	}
	place := geo.Results[0]

	fcURL := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,relative_humidity_2m,apparent_temperature,precipitation,weather_code,wind_speed_10m&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max&forecast_days=4&timezone=auto",
		place.Latitude, place.Longitude,
	)
	var fc struct {
		Current struct {
			Time        string  `json:"time"`
			Temp        float64 `json:"temperature_2m"`
			Humidity    float64 `json:"relative_humidity_2m"`
			Apparent    float64 `json:"apparent_temperature"`
			Precip      float64 `json:"precipitation"`
			WeatherCode int     `json:"weather_code"`
			WindSpeed   float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Time       []string  `json:"time"`
			Code       []int     `json:"weather_code"`
			TempMax    []float64 `json:"temperature_2m_max"`
			TempMin    []float64 `json:"temperature_2m_min"`
			PrecipProb []int     `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := r.getJSON(ctx, fcURL, &fc); err != nil {
		return nil, err
	}

	out := map[string]any{
		"source":     "Open-Meteo (Global)",
		"location":   strings.Trim(fmt.Sprintf("%s %s %s", place.Country, place.Admin1, place.Name), " "),
		"local_time": fc.Current.Time,
		"current": map[string]any{
			"condition":    wmoWeatherText(fc.Current.WeatherCode),
			"temp_c":       fc.Current.Temp,
			"feels_like_c": fc.Current.Apparent,
			"humidity_pct": fc.Current.Humidity,
			"precip_mm":    fc.Current.Precip,
			"wind_kmh":     fc.Current.WindSpeed,
		},
	}

	if includeForecast && len(fc.Daily.Time) > 0 {
		var days []map[string]any
		for i := 0; i < len(fc.Daily.Time) && i < 4; i++ {
			day := map[string]any{"date": fc.Daily.Time[i]}
			if i < len(fc.Daily.Code) {
				day["condition"] = wmoWeatherText(fc.Daily.Code[i])
			}
			if i < len(fc.Daily.TempMin) && i < len(fc.Daily.TempMax) {
				day["temp_c"] = fmt.Sprintf("%.0f~%.0f°C", fc.Daily.TempMin[i], fc.Daily.TempMax[i])
			}
			if i < len(fc.Daily.PrecipProb) {
				day["rain_prob_pct"] = fc.Daily.PrecipProb[i]
			}
			days = append(days, day)
		}
		out["forecast_4days"] = days
	}
	return out, nil
}

func (r *Registry) fetchWttrFallback(ctx context.Context, locName string, includeForecast bool) (any, error) {
	u := fmt.Sprintf("https://wttr.in/%s?format=j1&lang=zh", url.PathEscape(locName))
	var raw struct {
		CurrentCondition []struct {
			TempC       string `json:"temp_C"`
			FeelsLikeC  string `json:"FeelsLikeC"`
			Humidity    string `json:"humidity"`
			WindspeedKm string `json:"windspeedKmph"`
			WeatherDesc []struct {
				Value string `json:"value"`
			} `json:"weatherDesc"`
			LangZh []struct {
				Value string `json:"value"`
			} `json:"lang_zh"`
		} `json:"current_condition"`
		Weather []struct {
			Date     string `json:"date"`
			MaxTempC string `json:"maxtempC"`
			MinTempC string `json:"mintempC"`
		} `json:"weather"`
	}
	if err := r.getJSON(ctx, u, &raw); err != nil {
		return nil, err
	}
	if len(raw.CurrentCondition) == 0 {
		return nil, fmt.Errorf("empty wttr response")
	}
	cc := raw.CurrentCondition[0]
	cond := ""
	if len(cc.LangZh) > 0 {
		cond = cc.LangZh[0].Value
	} else if len(cc.WeatherDesc) > 0 {
		cond = cc.WeatherDesc[0].Value
	}
	out := map[string]any{
		"source":   "wttr.in (Global Fallback)",
		"location": locName,
		"current": map[string]any{
			"condition":    cond,
			"temp_c":       cc.TempC,
			"feels_like_c": cc.FeelsLikeC,
			"humidity_pct": cc.Humidity,
			"wind_kmh":     cc.WindspeedKm,
		},
	}
	if includeForecast && len(raw.Weather) > 0 {
		var days []map[string]any
		for _, d := range raw.Weather {
			days = append(days, map[string]any{
				"date":   d.Date,
				"temp_c": fmt.Sprintf("%s~%s°C", d.MinTempC, d.MaxTempC),
			})
		}
		out["forecast_days"] = days
	}
	return out, nil
}

func wmoWeatherText(code int) string {
	switch code {
	case 0:
		return "晴朗"
	case 1, 2:
		return "多云/晴间多云"
	case 3:
		return "阴天"
	case 45, 48:
		return "有雾"
	case 51, 53, 55:
		return "毛毛雨"
	case 61, 63, 65:
		return "小雨/中雨/大雨"
	case 66, 67:
		return "冻雨"
	case 71, 73, 75, 77:
		return "降雪"
	case 80, 81, 82:
		return "阵雨"
	case 85, 86:
		return "阵雪"
	case 95, 96, 99:
		return "雷暴/强对流"
	default:
		return fmt.Sprintf("天气代码(%d)", code)
	}
}

// --- 2. Global Currency Converter (150+ currencies, 30-min cache per base) ---

type fxCacheEntry struct {
	rates      map[string]float64
	updatedUTC string
	expiresAt  time.Time
}

type fxMultiCache struct {
	mu      sync.RWMutex
	entries map[string]fxCacheEntry
}

func newFXMultiCache() *fxMultiCache {
	return &fxMultiCache{entries: make(map[string]fxCacheEntry)}
}

func (r *Registry) runGlobalCurrency(ctx context.Context, _ ExecContext, args map[string]any) (any, error) {
	from := strings.ToUpper(strings.TrimSpace(strArg(args, "from_currency", "USD")))
	to := strings.ToUpper(strings.TrimSpace(strArg(args, "to_currency", "CNY")))
	amount := floatArg(args, "amount", 100)
	if len(from) != 3 || len(to) != 3 {
		return nil, fmt.Errorf("currency codes must be 3-letter ISO codes (e.g. USD, CNY, HKD, JPY)")
	}

	r.fxCache.mu.RLock()
	entry, ok := r.fxCache.entries[from]
	valid := ok && time.Now().Before(entry.expiresAt)
	r.fxCache.mu.RUnlock()

	if !valid {
		var resp struct {
			Result            string             `json:"result"`
			TimeLastUpdateUTC string             `json:"time_last_update_utc"`
			Rates             map[string]float64 `json:"rates"`
		}
		if err := r.getJSON(ctx, "https://open.er-api.com/v6/latest/"+url.PathEscape(from), &resp); err != nil {
			return nil, fmt.Errorf("fetch global fx rate failed: %w", err)
		}
		if resp.Result != "success" || len(resp.Rates) == 0 {
			return nil, fmt.Errorf("unsupported base currency: %s", from)
		}
		entry = fxCacheEntry{
			rates:      resp.Rates,
			updatedUTC: resp.TimeLastUpdateUTC,
			expiresAt:  time.Now().Add(30 * time.Minute),
		}
		r.fxCache.mu.Lock()
		r.fxCache.entries[from] = entry
		r.fxCache.mu.Unlock()
	}

	rate, exists := entry.rates[to]
	if !exists || rate <= 0 {
		return nil, fmt.Errorf("unsupported target currency: %s", to)
	}
	return map[string]any{
		"from":        from,
		"to":          to,
		"rate":        fmt.Sprintf("%.4f", rate),
		"amount":      amount,
		"converted":   fmt.Sprintf("%.2f", amount*rate),
		"updated_utc": entry.updatedUTC,
	}, nil
}

// --- 3. Universal Web Search (Tavily / Brave / SearXNG / Free DuckDuckGo fallback) ---

func (r *Registry) runWebSearch(ctx context.Context, _ ExecContext, args map[string]any) (any, error) {
	query := strings.TrimSpace(strArg(args, "query", ""))
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}

	// Priority 1: Tavily Search API (configured in Admin Web)
	if tavilyKey := r.store.GetSettingString(ctx, "search_tavily_api_key", ""); tavilyKey != "" {
		return r.searchTavily(ctx, tavilyKey, query)
	}
	// Priority 2: Brave Search API (configured in Admin Web)
	if braveKey := r.store.GetSettingString(ctx, "search_brave_api_key", ""); braveKey != "" {
		return r.searchBrave(ctx, braveKey, query)
	}
	// Priority 3: Self-hosted SearXNG URL (configured in Admin Web)
	if searxURL := r.store.GetSettingString(ctx, "search_searxng_url", ""); searxURL != "" {
		return r.searchSearXNG(ctx, searxURL, query)
	}
	// Priority 4: Gemini Native Google Search Grounding (zero extra search API key required!)
	r.mu.RLock()
	nativeFn := r.nativeSearchFn
	r.mu.RUnlock()
	if nativeFn != nil {
		if res, err := nativeFn(ctx, query); err == nil && res != nil {
			return res, nil
		}
	}
	// Fallback: Free zero-key DuckDuckGo HTML lite search
	return r.searchDuckDuckGoLite(ctx, query)
}

func (r *Registry) searchTavily(ctx context.Context, apiKey, query string) (any, error) {
	body, _ := json.Marshal(map[string]any{
		"api_key":        apiKey,
		"query":          query,
		"search_depth":   "basic",
		"max_results":    5,
		"include_answer": true,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.clientFor(ctx).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Answer  string `json:"answer"`
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return map[string]any{"engine": "tavily", "query": query, "answer": out.Answer, "results": out.Results}, nil
}

func (r *Registry) searchBrave(ctx context.Context, apiKey, query string) (any, error) {
	u := "https://api.search.brave.com/res/v1/web/search?count=5&q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", apiKey)
	resp, err := r.clientFor(ctx).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return map[string]any{"engine": "brave", "query": query, "results": out.Web.Results}, nil
}

func (r *Registry) searchSearXNG(ctx context.Context, baseURL, query string) (any, error) {
	u := strings.TrimRight(baseURL, "/") + "/search?format=json&q=" + url.QueryEscape(query)
	var out struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := r.getJSON(ctx, u, &out); err != nil {
		return nil, err
	}
	if len(out.Results) > 5 {
		out.Results = out.Results[:5]
	}
	return map[string]any{"engine": "searxng", "query": query, "results": out.Results}, nil
}

var (
	ddgLinkRe    = regexp.MustCompile(`(?is)<a[^>]*class="result__a"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	ddgSnippetRe = regexp.MustCompile(`(?is)<a[^>]*class="result__snippet"[^>]*>(.*?)</a>`)
	htmlTagRe    = regexp.MustCompile(`<[^>]+>`)
)

func (r *Registry) searchDuckDuckGoLite(ctx context.Context, query string) (any, error) {
	form := url.Values{"q": {query}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://html.duckduckgo.com/html/", strings.NewReader(form))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := r.clientFor(ctx).Do(req)
	if err != nil {
		return nil, fmt.Errorf("web search failed: %w", err)
	}
	defer resp.Body.Close()
	rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	html := string(rawBytes)

	links := ddgLinkRe.FindAllStringSubmatch(html, 5)
	snips := ddgSnippetRe.FindAllStringSubmatch(html, 5)
	var results []map[string]string
	for i, m := range links {
		title := strings.TrimSpace(htmlTagRe.ReplaceAllString(m[2], ""))
		snippet := ""
		if i < len(snips) {
			snippet = strings.TrimSpace(htmlTagRe.ReplaceAllString(snips[i][1], ""))
		}
		results = append(results, map[string]string{
			"title":   title,
			"url":     m[1],
			"snippet": snippet,
		})
	}
	return map[string]any{
		"engine":  "duckduckgo-free",
		"query":   query,
		"results": results,
		"tip":     "如需更稳定搜索，可在管理后台填入 Tavily / Brave / SearXNG 搜索源",
	}, nil
}

// --- 4. Optional China Transit Planning (Amap) ---

func (r *Registry) runCNTransitRoute(ctx context.Context, _ ExecContext, args map[string]any) (any, error) {
	amapKey := r.store.GetSettingString(ctx, "amap_web_api_key", r.cfg.AmapWebAPIKey)
	if amapKey == "" {
		return map[string]any{
			"configured": false,
			"message":    "尚未配置高德 Web 服务 Key。请前往 Web 管理后台 → 工具与数据源（内附免费申请教程，创建 Key 时务必勾选「Web 服务」平台）配置，或改用通用联网搜索。",
		}, nil
	}
	city := strArg(args, "city", "")
	destCity := strArg(args, "destination_city", city)
	origin := strArg(args, "origin", "")
	dest := strArg(args, "destination", "")

	resolveLoc := func(addr, targetCity string) (string, error) {
		// 1. Prefer POI text search (far more accurate for everyday landmarks, hospitals, malls, stations)
		poiURL := fmt.Sprintf("https://restapi.amap.com/v3/place/text?key=%s&keywords=%s&city=%s&citylimit=true&offset=1",
			url.QueryEscape(amapKey), url.QueryEscape(addr), url.QueryEscape(targetCity))
		var poiResp struct {
			Status string `json:"status"`
			POIs   []struct {
				Location string `json:"location"`
			} `json:"pois"`
		}
		if err := r.getJSON(ctx, poiURL, &poiResp); err == nil && poiResp.Status == "1" && len(poiResp.POIs) > 0 && poiResp.POIs[0].Location != "" {
			return poiResp.POIs[0].Location, nil
		}
		// 2. Fallback to structured geocode
		u := fmt.Sprintf("https://restapi.amap.com/v3/geocode/geo?key=%s&address=%s&city=%s",
			url.QueryEscape(amapKey), url.QueryEscape(addr), url.QueryEscape(targetCity))
		var resp struct {
			Status   string `json:"status"`
			Geocodes []struct {
				Location string `json:"location"`
			} `json:"geocodes"`
		}
		if err := r.getJSON(ctx, u, &resp); err != nil {
			return "", err
		}
		if resp.Status != "1" || len(resp.Geocodes) == 0 {
			return "", fmt.Errorf("未找到地址或地标: %s", addr)
		}
		return resp.Geocodes[0].Location, nil
	}

	origLoc, err := resolveLoc(origin, city)
	if err != nil {
		return nil, err
	}
	destLoc, err := resolveLoc(dest, destCity)
	if err != nil {
		return nil, err
	}

	u := fmt.Sprintf("https://restapi.amap.com/v3/direction/transit/integrated?key=%s&origin=%s&destination=%s&city=%s&cityd=%s&strategy=0",
		url.QueryEscape(amapKey), url.QueryEscape(origLoc), url.QueryEscape(destLoc), url.QueryEscape(city), url.QueryEscape(destCity))
	var dir struct {
		Status string `json:"status"`
		Route  struct {
			Transits []struct {
				Cost            any    `json:"cost"`
				Duration        string `json:"duration"`
				WalkingDistance string `json:"walking_distance"`
				Segments        []struct {
					Bus struct {
						Buslines []struct {
							Name          string `json:"name"`
							DepartureStop struct {
								Name string `json:"name"`
							} `json:"departure_stop"`
							ArrivalStop struct {
								Name string `json:"name"`
							} `json:"arrival_stop"`
							ViaNum string `json:"via_num"`
						} `json:"buslines"`
					} `json:"bus"`
				} `json:"segments"`
			} `json:"transits"`
		} `json:"route"`
	}
	if err := r.getJSON(ctx, u, &dir); err != nil {
		return nil, err
	}
	var plans []map[string]any
	for i, tr := range dir.Route.Transits {
		if i >= 2 {
			break
		}
		var legs []string
		for _, seg := range tr.Segments {
			if len(seg.Bus.Buslines) > 0 {
				bl := seg.Bus.Buslines[0]
				legs = append(legs, fmt.Sprintf("%s（%s → %s，约%s站）", bl.Name, bl.DepartureStop.Name, bl.ArrivalStop.Name, bl.ViaNum))
			}
		}
		plans = append(plans, map[string]any{
			"duration_sec": tr.Duration,
			"walking_m":    tr.WalkingDistance,
			"cost_cny":     tr.Cost,
			"legs":         legs,
		})
	}
	return map[string]any{"city": city, "origin": origin, "destination": dest, "plans": plans}, nil
}

// --- 5. Universal Family Trip Archiver ---

func (r *Registry) runSaveFamilyTrip(ctx context.Context, ec ExecContext, args map[string]any) (any, error) {
	t := &db.SharedTrip{
		FamilyID:      ec.FamilyID,
		Title:         strArg(args, "title", "家庭行程"),
		TripDate:      strArg(args, "trip_date", time.Now().Format("2006-01-02")),
		Origin:        strArg(args, "origin", ""),
		Destination:   strArg(args, "destination", ""),
		TrainOrFlight: strArg(args, "train_or_flight", ""),
		PassengerNote: strArg(args, "passenger_note", ""),
		Details:       strArg(args, "details", ""),
		CreatedBy:     ec.UserID,
	}
	if err := r.store.UpsertSharedTrip(ctx, t); err != nil {
		return nil, err
	}
	return map[string]any{"saved": true, "trip_id": t.ID, "title": t.Title, "trip_date": t.TripDate}, nil
}

// --- 6. Safe Webpage Reader (SSRF-protected URL content extractor) ---

var (
	noiseTagRe  = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav|footer|header|iframe)[^>]*>.*?</\s*(script|style|noscript|svg|nav|footer|header|iframe)\s*>`)
	titleTagRe  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	blockBreakRe = regexp.MustCompile(`(?i)</?(p|div|br|li|h[1-6]|tr|section|article)[^>]*>`)
	multiSpaceRe = regexp.MustCompile(`[ \t\r]+`)
	multiLineRe  = regexp.MustCompile(`\n{3,}`)
)

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

func validatePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("无效链接: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("仅支持 http/https 网页链接")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return nil, fmt.Errorf("出于安全限制禁止访问本机或内网地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return nil, fmt.Errorf("出于安全限制禁止访问私网/保留 IP")
		}
		return u, nil
	}
	ips, err := net.LookupIP(host)
	if err == nil {
		for _, ip := range ips {
			if isBlockedIP(ip) {
				return nil, fmt.Errorf("目标域名解析到内网地址，已拦截")
			}
		}
	}
	return u, nil
}

func (r *Registry) runFetchWebpage(ctx context.Context, _ ExecContext, args map[string]any) (any, error) {
	rawURL := strings.TrimSpace(strArg(args, "url", ""))
	if rawURL == "" {
		return nil, fmt.Errorf("url is required")
	}
	u, err := validatePublicURL(rawURL)
	if err != nil {
		return nil, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	baseCli := r.clientFor(fetchCtx)
	cli := *baseCli
	cli.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("网页重定向次数过多")
		}
		if _, err := validatePublicURL(req.URL.String()); err != nil {
			return err
		}
		return nil
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, fmt.Errorf("读取网页失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("网页返回 HTTP %d", resp.StatusCode)
	}

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1536*1024))
	if err != nil {
		return nil, err
	}
	bodyStr := string(rawBytes)
	title := ""
	if m := titleTagRe.FindStringSubmatch(bodyStr); len(m) >= 2 {
		title = strings.TrimSpace(html.UnescapeString(htmlTagRe.ReplaceAllString(m[1], "")))
	}

	cleaned := noiseTagRe.ReplaceAllString(bodyStr, "\n")
	cleaned = blockBreakRe.ReplaceAllString(cleaned, "\n")
	cleaned = htmlTagRe.ReplaceAllString(cleaned, " ")
	cleaned = html.UnescapeString(cleaned)
	cleaned = multiSpaceRe.ReplaceAllString(cleaned, " ")
	lines := strings.Split(cleaned, "\n")
	var kept []string
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			kept = append(kept, ln)
		}
	}
	text := multiLineRe.ReplaceAllString(strings.Join(kept, "\n"), "\n\n")
	runes := []rune(text)
	truncated := false
	if len(runes) > 6500 {
		text = string(runes[:6500]) + "\n…（后续正文已截断）"
		truncated = true
	}
	return map[string]any{
		"url":       u.String(),
		"title":     title,
		"content":   text,
		"truncated": truncated,
	}, nil
}

// --- 7. Auto-Save Shared Family Memory (deduped by title) ---

func (r *Registry) runSaveSharedMemory(ctx context.Context, ec ExecContext, args map[string]any) (any, error) {
	title := strings.TrimSpace(strArg(args, "title", ""))
	content := strings.TrimSpace(strArg(args, "content", ""))
	cat := strings.TrimSpace(strArg(args, "category", "note"))
	if title == "" || content == "" {
		return nil, fmt.Errorf("title and content are required")
	}
	if cat != "place" && cat != "preference" && cat != "note" {
		cat = "note"
	}

	// Deduplicate by matching title within the same family
	var existingID string
	if mems, err := r.store.ListSharedMemories(ctx, ec.FamilyID); err == nil {
		for _, m := range mems {
			if strings.EqualFold(strings.TrimSpace(m.Title), title) {
				existingID = m.ID
				break
			}
		}
	}
	mem := &db.SharedMemory{
		ID:        existingID,
		FamilyID:  ec.FamilyID,
		Category:  cat,
		Title:     title,
		Region:    "ALL",
		Content:   content,
		UpdatedBy: ec.UserID,
	}
	if err := r.store.UpsertSharedMemory(ctx, mem); err != nil {
		return nil, err
	}
	return map[string]any{
		"saved":     true,
		"memory_id": mem.ID,
		"category":  mem.Category,
		"title":     mem.Title,
		"content":   mem.Content,
	}, nil
}

// --- 8. Real-Time Bus Stop & Route Query (backed by multi-provider internal/transit) ---

func (r *Registry) runQueryBusRealtime(ctx context.Context, ec ExecContext, args map[string]any) (any, error) {
	if r.transitSvc == nil {
		return nil, fmt.Errorf("transit service unavailable")
	}
	query := strings.TrimSpace(strArg(args, "query", ""))
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	city := strings.TrimSpace(strArg(args, "city", ec.Location))
	mode := strings.ToLower(strings.TrimSpace(strArg(args, "mode", "route")))

	sr, err := r.transitSvc.Search(ctx, query, city, 0, 0, "auto")
	if err != nil {
		return nil, err
	}

	if mode == "stop" && len(sr.Stops) > 0 {
		st := sr.Stops[0]
		arr, err := r.transitSvc.StopArrivals(ctx, st.Provider, st.StopID, st.Name, st.City, st.RoutesPreview)
		if err != nil {
			return nil, err
		}
		return arr, nil
	}

	if len(sr.Routes) > 0 {
		rt := sr.Routes[0]
		det, err := r.transitSvc.RouteDetail(ctx, rt.Provider, rt.Route, rt.Direction, rt.ServiceType, rt.City)
		if err == nil {
			return det, nil
		}
	}
	if len(sr.Stops) > 0 {
		st := sr.Stops[0]
		if arr, err := r.transitSvc.StopArrivals(ctx, st.Provider, st.StopID, st.Name, st.City, st.RoutesPreview); err == nil {
			return arr, nil
		}
	}
	return sr, nil
}
