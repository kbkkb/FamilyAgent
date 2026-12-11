package tools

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
	"github.com/kbkkb/FamilyAgent/server/internal/transit"
)

type Kind string

const (
	KindCloud  Kind = "cloud"
	KindClient Kind = "client"
)

type Declaration struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ExecContext struct {
	UserID   string
	FamilyID string
	Location string // Optional user city/region context (e.g. "Beijing", "Hong Kong", "Tokyo", or coordinates)
}

type Tool struct {
	Decl      Declaration
	Kind      Kind
	FlagKey   string
	DefaultOn bool
	StatusMsg string
	Run       func(ctx context.Context, ec ExecContext, args map[string]any) (any, error)
}

type Registry struct {
	store        *db.Store
	cfg          *config.Config
	httpClient   *http.Client
	proxyMu      sync.RWMutex
	proxyURL     string
	proxyClient  *http.Client
	mu             sync.RWMutex
	tools          map[string]*Tool
	order          []string
	fxCache        *fxMultiCache
	weatherCache   *weatherMultiCache
	transitSvc     *transit.Service
	nativeSearchFn func(ctx context.Context, query string) (any, error)
}

func NewRegistry(store *db.Store, cfg *config.Config) *Registry {
	r := &Registry{
		store: store,
		cfg:   cfg,
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
		tools:        make(map[string]*Tool),
		fxCache:      newFXMultiCache(),
		weatherCache: newWeatherMultiCache(),
		transitSvc:   transit.NewService(store, cfg),
	}
	r.registerDefaults()
	return r
}

func (r *Registry) SetTransitService(ts *transit.Service) {
	if ts != nil {
		r.transitSvc = ts
	}
}

// SetNativeSearchFunc registers an optional provider-native web search backend
// (such as Gemini Google Search Grounding) used automatically when no dedicated
// Tavily/Brave/SearXNG search key is configured.
func (r *Registry) SetNativeSearchFunc(fn func(ctx context.Context, query string) (any, error)) {
	r.mu.Lock()
	r.nativeSearchFn = fn
	r.mu.Unlock()
}

func (r *Registry) clientFor(ctx context.Context) *http.Client {
	if r.store == nil {
		return r.httpClient
	}
	pURL := strings.TrimSpace(r.store.GetSettingString(ctx, "http_proxy_url", ""))
	if pURL == "" {
		return r.httpClient
	}
	r.proxyMu.RLock()
	if r.proxyClient != nil && r.proxyURL == pURL {
		cli := r.proxyClient
		r.proxyMu.RUnlock()
		return cli
	}
	r.proxyMu.RUnlock()

	u, err := url.Parse(pURL)
	if err != nil {
		return r.httpClient
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(u)
	cli := &http.Client{
		Timeout:   12 * time.Second,
		Transport: tr,
	}
	r.proxyMu.Lock()
	r.proxyURL = pURL
	r.proxyClient = cli
	r.proxyMu.Unlock()
	return cli
}

func (r *Registry) Register(t *Tool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[t.Decl.Name]; !exists {
		r.order = append(r.order, t.Decl.Name)
	}
	r.tools[t.Decl.Name] = t
}

func (r *Registry) IsEnabled(ctx context.Context, t *Tool) bool {
	if t.FlagKey == "" {
		return true
	}
	return r.store.GetSettingBool(ctx, t.FlagKey, t.DefaultOn)
}

func (r *Registry) ActiveDeclarations(ctx context.Context) []Declaration {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Declaration
	for _, name := range r.order {
		t := r.tools[name]
		if r.IsEnabled(ctx, t) {
			out = append(out, t.Decl)
		}
	}
	return out
}

func (r *Registry) Get(name string) (*Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) registerDefaults() {
	// 1. Global Real-Time Weather (Open-Meteo, free, no API key, works worldwide)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "get_weather",
			Description: "查询全世界任意城市或地区的实时天气、温度、湿度、风速与未来4天预报（免费全球覆盖，支持中英文地名）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"location": map[string]any{
						"type":        "STRING",
						"description": "城市或地区名称，例如 北京、上海、深圳、香港、东京、伦敦、New York",
					},
					"include_forecast": map[string]any{
						"type":        "BOOLEAN",
						"description": "是否包含未来4天预报，默认 true",
					},
				},
				"required": []string{"location"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_weather_enabled",
		DefaultOn: true,
		StatusMsg: "正在查询实时天气...",
		Run:       r.runGlobalWeather,
	})

	// 2. Global Currency Converter (150+ currencies worldwide, free, no API key)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "convert_currency",
			Description: "查询全球任意两种货币之间的实时汇率并换算金额（支持 CNY、USD、HKD、JPY、EUR、GBP、SGD、AUD、TWD、KRW 等 150+ 币种）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"amount": map[string]any{
						"type":        "NUMBER",
						"description": "需要换算的金额，默认 100",
					},
					"from_currency": map[string]any{
						"type":        "STRING",
						"description": "源货币 ISO 3字母代码，如 USD、HKD、JPY、EUR、CNY",
					},
					"to_currency": map[string]any{
						"type":        "STRING",
						"description": "目标货币 ISO 3字母代码，默认 CNY",
					},
				},
				"required": []string{"from_currency"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_fx_rate_enabled",
		DefaultOn: true,
		StatusMsg: "正在获取最新实时汇率...",
		Run:       r.runGlobalCurrency,
	})

	// 3. Universal Web Search (works with ANY provider: Tavily / Brave / SearXNG / DuckDuckGo fallback)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "web_search",
			Description: "全球通用实时联网搜索。适用于查询任意国家或城市的公共交通班次、路线攻略、口岸/航班动态、最新新闻、百科与生活信息。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "STRING",
						"description": "清晰的搜索关键词（包含城市、线路或问题重点）",
					},
				},
				"required": []string{"query"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_web_search_enabled",
		DefaultOn: true,
		StatusMsg: "正在联网检索最新信息...",
		Run:       r.runWebSearch,
	})

	// 4. Optional China Transit Planning via Amap (configured in Admin Web)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "cn_transit_route",
			Description: "查询中国大陆任意城市内的公交/地铁路线换乘方案（需在后台配置高德地图 Key 并启用）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"city":             map[string]any{"type": "STRING", "description": "起点城市名称，如 北京、上海、广州、深圳、成都"},
					"destination_city": map[string]any{"type": "STRING", "description": "终点城市名称（跨城公交时填写，同城可省略）"},
					"origin":           map[string]any{"type": "STRING", "description": "起点地标、小区、医院、地铁站或地址"},
					"destination":      map[string]any{"type": "STRING", "description": "终点地标、医院、车站或地址"},
				},
				"required": []string{"city", "origin", "destination"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_cn_transit_enabled",
		DefaultOn: false,
		StatusMsg: "正在规划城市公交地铁路线...",
		Run:       r.runCNTransitRoute,
	})

	// 5. Save Family Trip (worldwide)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "save_family_trip",
			Description: "当用户发来火车票、机票、船票或酒店截图，或明确要求记录一次出行计划时，将行程存入家庭共享行程表，供全家在 App 内随时查看。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"title":           map[string]any{"type": "STRING", "description": "行程标题"},
					"trip_date":       map[string]any{"type": "STRING", "description": "出发日期 YYYY-MM-DD"},
					"origin":          map[string]any{"type": "STRING", "description": "出发地"},
					"destination":     map[string]any{"type": "STRING", "description": "目的地"},
					"train_or_flight": map[string]any{"type": "STRING", "description": "车次/航班号"},
					"passenger_note":  map[string]any{"type": "STRING", "description": "出行人称呼备注（禁止记录证件号）"},
					"details":         map[string]any{"type": "STRING", "description": "时间、座位、检票口/登机口等备注"},
				},
				"required": []string{"title", "trip_date"},
			},
		},
		Kind:      KindCloud,
		StatusMsg: "正在写入家庭共享行程...",
		Run:       r.runSaveFamilyTrip,
	})

	// 6. Optional Client Tool: Nationwide China Railway 12306 query (runs on phone local network)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_query_12306",
			Description: "通过用户手机本地网络实时查询中国铁路 12306 全国任意两站（含跨境高铁站）的车次、时刻与余票。仅查询不下单。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"from_station":    map[string]any{"type": "STRING", "description": "出发站名或城市"},
					"to_station":      map[string]any{"type": "STRING", "description": "到达站名或城市"},
					"train_date":      map[string]any{"type": "STRING", "description": "出发日期 YYYY-MM-DD"},
					"high_speed_only": map[string]any{"type": "BOOLEAN", "description": "是否优先筛选高铁/动车，默认 true"},
				},
				"required": []string{"from_station", "to_station", "train_date"},
			},
		},
		Kind:      KindClient,
		FlagKey:   "tool_cn_12306_client_enabled",
		DefaultOn: true,
		StatusMsg: "正在用手机本地网络查询 12306 余票...",
	})

	// 7. Client Tool: Set local Android alarm
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_set_alarm",
			Description: "在用户手机上创建一个本地系统闹钟提醒（断网也准时响铃）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"hour":    map[string]any{"type": "INTEGER", "description": "小时 (0-23)"},
					"minute":  map[string]any{"type": "INTEGER", "description": "分钟 (0-59)"},
					"message": map[string]any{"type": "STRING", "description": "闹钟标签文字"},
				},
				"required": []string{"hour", "minute", "message"},
			},
		},
		Kind:      KindClient,
		StatusMsg: "正在设置本机系统闹钟...",
	})

	// 8. Client Tool: Universal map navigation or transit app launch
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_open_map",
			Description: "在用户手机上唤起地图导航或出行应用（支持系统默认地图、Google Maps、高德地图、12306），适用于全球任意地点导航。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"destination": map[string]any{"type": "STRING", "description": "目的地名称或地址（可选）"},
					"app":         map[string]any{"type": "STRING", "description": "可选：auto（系统默认地图）| google_maps | amap | 12306，默认 auto"},
				},
			},
		},
		Kind:      KindClient,
		StatusMsg: "正在准备地图/应用跳转...",
	})

	// 9. Cloud Tool: Webpage Reader (fetches & extracts clean text from shared URLs, SSRF-safe)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "fetch_webpage",
			Description: "读取并提取任意公开网页链接（新闻、攻略、公众号/博客文章、商品介绍等）的标题与正文内容，适合用户转发链接要求总结或核查真伪。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"url": map[string]any{"type": "STRING", "description": "完整的 http:// 或 https:// 网页链接"},
				},
				"required": []string{"url"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_webpage_reader_enabled",
		DefaultOn: true,
		StatusMsg: "正在读取网页正文...",
		Run:       r.runFetchWebpage,
	})

	// 10. Cloud Tool: Auto-Save Shared Family Memory (emits undoable toast chip on phone)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "save_shared_memory",
			Description: "当用户在聊天中自然提到值得全家长久记住的重要事实（例如家庭住址、饮食忌口、药物过敏、常去医院/车站、家庭偏好等）时，主动保存到家庭共享记忆。严禁保存证件号、银行卡或密码。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"category": map[string]any{"type": "STRING", "description": "分类：place（常用地点）| preference（习惯与忌口）| note（家庭重要备注）"},
					"title":    map[string]any{"type": "STRING", "description": "简短标题，如：妈妈饮食忌口 / 家庭住址"},
					"content":  map[string]any{"type": "STRING", "description": "简洁准确的具体事实内容"},
				},
				"required": []string{"title", "content"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_memory_auto_save_enabled",
		DefaultOn: true,
		StatusMsg: "正在记入家庭共享记忆...",
		Run:       r.runSaveSharedMemory,
	})

	// 11. Client Tool: Local Countdown Timer
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_set_timer",
			Description: "在用户手机上启动一个系统倒计时定时器（例如 15 分钟后提醒关火、10 分钟后拿快递）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"seconds": map[string]any{"type": "INTEGER", "description": "倒计时总秒数（例如 15 分钟 = 900）"},
					"message": map[string]any{"type": "STRING", "description": "倒计时结束时的提醒文字"},
				},
				"required": []string{"seconds", "message"},
			},
		},
		Kind:      KindClient,
		StatusMsg: "正在手机上启动倒计时...",
	})

	// 12. Client Tool: Add Event to System Calendar
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_add_calendar_event",
			Description: "在用户手机系统日历中创建一条日程提醒（例如医院复查、航班、家庭聚餐、缴费日期），会打开预填好的日历确认页供用户一键保存。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"title":            map[string]any{"type": "STRING", "description": "日程标题"},
					"start_time":       map[string]any{"type": "STRING", "description": "开始时间，格式 YYYY-MM-DD HH:MM（24小时制）"},
					"duration_minutes": map[string]any{"type": "INTEGER", "description": "持续分钟数，默认 60"},
					"location":         map[string]any{"type": "STRING", "description": "地点（可选）"},
					"description":      map[string]any{"type": "STRING", "description": "补充备注（可选）"},
				},
				"required": []string{"title", "start_time"},
			},
		},
		Kind:      KindClient,
		StatusMsg: "正在预填手机系统日历日程...",
	})

	// 13. Client Tool: Safe Dialer or SMS Draft (never auto-calls or auto-sends without human tap)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_dial_or_sms",
			Description: "帮用户打开手机拨号盘（填入号码，不自动拨出）或打开短信草稿（填好号码与正文供确认发送）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"action":       map[string]any{"type": "STRING", "description": "dial（打开拨号盘）或 sms（打开短信草稿）"},
					"phone_number": map[string]any{"type": "STRING", "description": "目标电话号码"},
					"body":         map[string]any{"type": "STRING", "description": "短信正文草稿（action 为 sms 时填写）"},
				},
				"required": []string{"action", "phone_number"},
			},
		},
		Kind:      KindClient,
		StatusMsg: "正在打开手机拨号/短信界面...",
	})

	// 14. Client Tool: Launch Installed App by Common Name
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "client_open_app",
			Description: "帮用户快速打开手机上已安装的常用 App（如微信、支付宝、美团、淘宝、京东、滴滴、高德地图、百度地图、12306、抖音、B站、日历、时钟、系统设置等）。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"app_name": map[string]any{"type": "STRING", "description": "要打开的应用名称"},
				},
				"required": []string{"app_name"},
			},
		},
		Kind:      KindClient,
		StatusMsg: "正在打开手机应用...",
	})

	// 15. Cloud Tool: Real-Time Bus Stop & Route Query (HK KMB/Citybus + Mainland China Amap/Custom)
	r.Register(&Tool{
		Decl: Declaration{
			Name:        "query_bus_realtime",
			Description: "查询中国大陆或香港的公交车站经停班次、实时到站分钟数（香港免 Key 实时，大陆支持高德/自定义实时源）或单条公交线路完整途经站点与首末班时间。",
			Parameters: map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"mode":  map[string]any{"type": "STRING", "description": "查询类型：stop（查车站经过哪些车及实时班次）| route（查某路公交完整沿途站点与实时位置），默认 route"},
					"query": map[string]any{"type": "STRING", "description": "公交线路号（如 1A、968、M191、38路）或公交站名（如 旺角街市、科技园）"},
					"city":  map[string]any{"type": "STRING", "description": "城市名称，如 香港、深圳、广州、北京、上海"},
				},
				"required": []string{"query"},
			},
		},
		Kind:      KindCloud,
		FlagKey:   "tool_bus_dashboard_enabled",
		DefaultOn: true,
		StatusMsg: "正在查询公交班次与线路信息...",
		Run:       r.runQueryBusRealtime,
	})
}

// FetchWeatherQuick exposes the cached dual-race weather lookup for proactive trip reminders.
func (r *Registry) FetchWeatherQuick(ctx context.Context, location string) (any, error) {
	return r.runGlobalWeather(ctx, ExecContext{}, map[string]any{
		"location":         location,
		"include_forecast": false,
	})
}

func (r *Registry) getJSON(ctx context.Context, rawURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "FamilyAgent/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := r.clientFor(ctx).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func strArg(args map[string]any, key, def string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return def
}

func boolArg(args map[string]any, key string, def bool) bool {
	if v, ok := args[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func floatArg(args map[string]any, key string, def float64) float64 {
	if v, ok := args[key]; ok {
		switch n := v.(type) {
		case float64:
			return n
		case int:
			return float64(n)
		}
	}
	return def
}
