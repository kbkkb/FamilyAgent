package gemini

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/tools"
)

// Minimal valid 1x1 PNG bytes.
var tinyPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func fptr(v float64) *float64 { return &v }

func TestPerModelPricingAndKindIsolation(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()

	chat := &db.Provider{
		Kind:            db.ProviderKindChat,
		Name:            "MultiChat",
		Protocol:        "gemini",
		BaseURL:         "https://example.com",
		Models:          []string{"gemini-2.5-flash", "gemini-2.5-pro", "gemini-free"},
		InputPricePerM:  0.30,
		OutputPricePerM: 2.50,
		ModelPrices: map[string]db.ModelPrice{
			"gemini-2.5-pro": {InputPerM: fptr(1.25), OutputPerM: fptr(10.0)},
			"gemini-free":    {InputPerM: fptr(0), OutputPerM: fptr(0)},
		},
		IsActive: true,
		Enabled:  true,
	}
	if err := store.UpsertProvider(ctx, chat); err != nil {
		t.Fatal(err)
	}
	tts := &db.Provider{
		Kind:           db.ProviderKindTTS,
		Name:           "VoiceOne",
		Protocol:       "openai",
		BaseURL:        "https://tts.example.com/v1",
		Models:         []string{"tts-1", "tts-1-hd"},
		InputPricePerM: 15.0,
		ModelPrices: map[string]db.ModelPrice{
			"tts-1-hd": {PerMChars: fptr(30.0)},
		},
		IsActive: true,
		Enabled:  true,
	}
	if err := store.UpsertProvider(ctx, tts); err != nil {
		t.Fatal(err)
	}

	// Activating a TTS provider must never hijack chat active provider.
	activeChat, err := store.GetActiveProvider(ctx)
	if err != nil || activeChat.ID != chat.ID {
		t.Fatalf("expected active chat %s, got %+v err=%v", chat.ID, activeChat, err)
	}
	inF, outF, expF := activeChat.EffectiveChatPrice("gemini-2.5-flash")
	if !expF || inF != 0.30 || outF != 2.50 {
		t.Fatalf("unexpected default flash price: %v/%v (%v)", inF, outF, expF)
	}
	inP, outP, expP := activeChat.EffectiveChatPrice("gemini-2.5-pro")
	if !expP || inP != 1.25 || outP != 10.0 {
		t.Fatalf("unexpected override pro price: %v/%v (%v)", inP, outP, expP)
	}
	inZ, outZ, expZ := activeChat.EffectiveChatPrice("gemini-free")
	if !expZ || inZ != 0 || outZ != 0 {
		t.Fatalf("expected explicit free price 0/0 (explicit=true), got %v/%v (%v)", inZ, outZ, expZ)
	}
	loadedTTS, err := store.GetActiveProviderByKind(ctx, db.ProviderKindTTS)
	if err != nil {
		t.Fatal(err)
	}
	if got := loadedTTS.EffectiveTTSPricePerMChars("tts-1"); got != 15.0 {
		t.Fatalf("expected inherited tts-1 price 15.0, got %v", got)
	}
	if got := loadedTTS.EffectiveTTSPricePerMChars("tts-1-hd"); got != 30.0 {
		t.Fatalf("expected overridden tts-1-hd price 30.0, got %v", got)
	}
}

func TestSynthesizeSpeechChainFailoverAndGeminiWAV(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limit", http.StatusTooManyRequests)
	}))
	defer badSrv.Close()

	pcm := make([]byte, 64)
	gemSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{
				map[string]any{
					"content": map[string]any{
						"parts": []any{
							map[string]any{
								"inlineData": map[string]any{
									"mimeType": "audio/L16;codec=pcm;rate=24000",
									"data":     base64.StdEncoding.EncodeToString(pcm),
								},
							},
						},
					},
				},
			},
		})
	}))
	defer gemSrv.Close()

	_ = store.UpsertProvider(ctx, &db.Provider{
		Kind: db.ProviderKindTTS, Name: "PrimaryFail", Protocol: "openai", BaseURL: badSrv.URL,
		APIKeys: []string{"sk-bad"}, Models: []string{"tts-1"}, Priority: 1, Enabled: true,
	})
	_ = store.UpsertProvider(ctx, &db.Provider{
		Kind: db.ProviderKindTTS, Name: "GeminiBackup", Protocol: "gemini", BaseURL: gemSrv.URL,
		APIKeys: []string{"gk-ok"}, Models: []string{"gemini-2.5-flash-preview-tts"},
		ModelPrices: map[string]db.ModelPrice{"gemini-2.5-flash-preview-tts": {PerMChars: fptr(2.0)}},
		Priority:    2, Enabled: true,
	})

	cd := NewCooldownTracker()
	res, err := SynthesizeSpeechChain(ctx, store, cd, TTSRequest{Text: "你好世界测试"})
	if err != nil {
		t.Fatalf("expected failover success, got %v", err)
	}
	if res.MIMEType != "audio/wav" || !bytes.HasPrefix(res.Audio, []byte("RIFF")) || len(res.Audio) != 44+len(pcm) {
		t.Fatalf("expected wrapped wav header, got mime=%s len=%d", res.MIMEType, len(res.Audio))
	}
	wantCost := 6.0 * 2.0 / 1_000_000.0
	if math.Abs(res.CostUSD-wantCost) > 1e-12 {
		t.Fatalf("expected cost %v, got %v", wantCost, res.CostUSD)
	}
}

func TestGenerateImageProtocolsAndStorageSafety(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString(tinyPNG)
	cases := []struct {
		name     string
		protocol string
		mode     string
		body     map[string]any
	}{
		{
			name: "openai_images", protocol: "openai", mode: "openai_images",
			body: map[string]any{"data": []any{map[string]any{"b64_json": b64, "revised_prompt": "sunlit cup"}}},
		},
		{
			name: "openai_chat", protocol: "openai", mode: "openai_chat",
			body: map[string]any{"choices": []any{map[string]any{"message": map[string]any{"images": []any{map[string]any{"image_url": map[string]any{"url": "data:image/png;base64," + b64}}}}}}},
		},
		{
			name: "gemini_generate_content", protocol: "gemini", mode: "gemini_generate_content",
			body: map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": b64}}}}}}},
		},
		{
			name: "gemini_imagen", protocol: "gemini", mode: "gemini_imagen",
			body: map[string]any{"predictions": []any{map[string]any{"bytesBase64Encoded": b64, "mimeType": "image/png"}}},
		},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(tc.body)
			}))
			defer srv.Close()
			res, err := GenerateImageSingle(context.Background(), tc.protocol, srv.URL, "k", "demo-model", ImageGenRequest{
				Prompt:  "a teacup",
				APIMode: tc.mode,
			}, "")
			if err != nil {
				t.Fatalf("mode %s failed: %v", tc.mode, err)
			}
			if res.MIMEType != "image/png" || !bytes.Equal(res.Bytes, tinyPNG) {
				t.Fatalf("unexpected image payload for %s: mime=%s len=%d", tc.mode, res.MIMEType, len(res.Bytes))
			}
			id, mime, err := SaveGeneratedImage(dir, "fam_test1", res.MIMEType, res.Bytes)
			if err != nil || !strings.HasSuffix(id, ".png") || mime != "image/png" {
				t.Fatalf("save failed: id=%s mime=%s err=%v", id, mime, err)
			}
			if _, _, err := ResolveGeneratedImagePath(dir, "fam_other", id); err == nil {
				t.Fatalf("expected cross-family image isolation failure")
			}
			if _, _, err := ResolveGeneratedImagePath(dir, "fam_test1", "../"+id); err == nil {
				t.Fatalf("expected traversal rejection")
			}
			if _, mt, err := ResolveGeneratedImagePath(dir, "fam_test1", id); err != nil || mt != "image/png" {
				t.Fatalf("expected valid resolve, got mt=%s err=%v", mt, err)
			}
		})
	}

	if got := ResolveImageAPIMode("gemini", "https://generativelanguage.googleapis.com", "imagen-4.0-generate-001", "auto"); got != "gemini_imagen" {
		t.Fatalf("got %s", got)
	}
	if got := ResolveImageAPIMode("gemini", "https://generativelanguage.googleapis.com", "gemini-2.5-flash-image", "auto"); got != "gemini_generate_content" {
		t.Fatalf("got %s", got)
	}
	if got := ResolveImageAPIMode("openai", "https://openrouter.ai/api/v1", "google/gemini-2.5-flash-image", "auto"); got != "openai_chat" {
		t.Fatalf("got %s", got)
	}
	if got := ResolveImageAPIMode("openai", "https://api.openai.com/v1", "gpt-image-1", "auto"); got != "openai_images" {
		t.Fatalf("got %s", got)
	}
}

func TestImageEditingAllProtocols(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString(tinyPNG)
	ref := ReferenceImage{Data: tinyPNG, MIMEType: "image/png", Filename: "car.png"}

	// 1. gemini_generate_content carries inlineData + prompt and does NOT force aspectRatio
	t.Run("gemini_generate_content_edit", func(t *testing.T) {
		var sawInlineData, sawAspectRatio bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			s := string(raw)
			if strings.Contains(s, `"inlineData"`) && strings.Contains(s, b64) {
				sawInlineData = true
			}
			if strings.Contains(s, `"aspectRatio"`) {
				sawAspectRatio = true
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": b64}}}}}},
			})
		}))
		defer srv.Close()

		res, err := GenerateImageSingle(context.Background(), "gemini", srv.URL, "k", "gemini-2.5-flash-image", ImageGenRequest{
			Prompt:          "在原车引擎盖上加一只睡觉的猫，保持原车与背景不变",
			ReferenceImages: []ReferenceImage{ref},
		}, "")
		if err != nil || !res.EditMode || !sawInlineData || sawAspectRatio {
			t.Fatalf("gemini edit check failed: err=%v edit=%v inline=%v aspect=%v", err, res != nil && res.EditMode, sawInlineData, sawAspectRatio)
		}
	})

	// 2. openai_chat sends multimodal content array with data URI image_url
	t.Run("openai_chat_edit", func(t *testing.T) {
		var sawImageURL bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			if strings.Contains(string(raw), `"image_url"`) && strings.Contains(string(raw), "data:image/png;base64,"+b64) {
				sawImageURL = true
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{"message": map[string]any{"images": []any{map[string]any{"image_url": map[string]any{"url": "data:image/png;base64," + b64}}}}}},
			})
		}))
		defer srv.Close()

		res, err := GenerateImageSingle(context.Background(), "openai", srv.URL, "k", "google/gemini-2.5-flash-image", ImageGenRequest{
			Prompt:          "add a sleeping cat on the hood",
			APIMode:         "openai_chat",
			ReferenceImages: []ReferenceImage{ref},
		}, "")
		if err != nil || !res.EditMode || !sawImageURL {
			t.Fatalf("openai_chat edit failed: err=%v edit=%v sawImg=%v", err, res != nil && res.EditMode, sawImageURL)
		}
	})

	// 3. openai_images hits /images/edits with multipart/form-data and image/png part
	t.Run("openai_images_edit_multipart", func(t *testing.T) {
		var sawPath, sawMultipart, sawImagePart bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/images/edits") {
				sawPath = true
			}
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				sawMultipart = true
			}
			mr, err := r.MultipartReader()
			if err == nil {
				for {
					part, perr := mr.NextPart()
					if perr != nil {
						break
					}
					if part.FormName() == "image" && part.Header.Get("Content-Type") == "image/png" {
						data, _ := io.ReadAll(part)
						if bytes.Equal(data, tinyPNG) {
							sawImagePart = true
						}
					}
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []any{map[string]any{"b64_json": b64}},
			})
		}))
		defer srv.Close()

		res, err := GenerateImageSingle(context.Background(), "openai", srv.URL, "k", "gpt-image-1", ImageGenRequest{
			Prompt:                 "add a sleeping cat on the car",
			APIMode:                "openai_images",
			ReferenceImageDataURLs: []string{"data:image/png;base64," + b64},
		}, "")
		if err != nil || !res.EditMode || !sawPath || !sawMultipart || !sawImagePart {
			t.Fatalf("openai_images edit failed: err=%v path=%v mp=%v img=%v", err, sawPath, sawMultipart, sawImagePart)
		}
	})

	// 4. GenerateImageChain skips text-only gemini_imagen when reference images are supplied
	t.Run("chain_skips_text_only_imagen_for_edit", func(t *testing.T) {
		var imagenHits, editHits int
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, ":predict") {
				imagenHits++
				http.Error(w, "should not call imagen for edit", http.StatusBadRequest)
				return
			}
			editHits++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "image/png", "data": b64}}}}}},
			})
		}))
		defer srv.Close()

		store, err := db.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		ctx := context.Background()

		// Priority 1: text-only Imagen; Priority 2: edit-capable Gemini native image
		_ = store.UpsertProvider(ctx, &db.Provider{
			Kind: db.ProviderKindImage, Name: "Imagen-Only", Protocol: "gemini", BaseURL: srv.URL,
			APIKeys: []string{"k1"}, Models: []string{"imagen-4.0-generate-001"}, Priority: 1, Enabled: true,
		})
		_ = store.UpsertProvider(ctx, &db.Provider{
			Kind: db.ProviderKindImage, Name: "NanoBanana", Protocol: "gemini", BaseURL: srv.URL,
			APIKeys: []string{"k2"}, Models: []string{"gemini-2.5-flash-image"}, Priority: 2, Enabled: true,
		})

		res, err := GenerateImageChain(ctx, store, NewCooldownTracker(), ImageGenRequest{
			Prompt:          "在车上加一只猫",
			ReferenceImages: []ReferenceImage{ref},
		})
		if err != nil || !res.EditMode || res.Provider != "NanoBanana" || imagenHits != 0 || editHits != 1 {
			t.Fatalf("expected skip imagen -> NanoBanana, got err=%v res=%+v imagenHits=%d editHits=%d", err, res, imagenHits, editHits)
		}
	})
}

func TestGeminiNativeSearchFallback(t *testing.T) {
	var sawGoogleSearch bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), `"googleSearch"`) {
			sawGoogleSearch = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{
				map[string]any{
					"content": map[string]any{
						"parts": []any{map[string]any{"text": "2026年12月最新测试搜索结论：Gemini 原生搜索正常生效。"}},
					},
					"groundingMetadata": map[string]any{
						"groundingChunks": []any{
							map[string]any{"web": map[string]any{"title": "官方参考", "uri": "https://example.com/news"}},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	store, err := db.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	_ = store.UpsertProvider(ctx, &db.Provider{
		Kind: db.ProviderKindChat, Name: "Gemini-Main", Protocol: "gemini", BaseURL: srv.URL,
		APIKeys: []string{"g-key"}, Models: []string{"gemini-2.5-flash"}, Priority: 1,
		SupportsWebSearch: true, Enabled: true, IsActive: true,
	})

	cfg := &config.Config{DataDir: dataDir, ToolWebSearchEnabled: true}
	reg := tools.NewRegistry(store, cfg)
	_ = NewOrchestrator(store, cfg, nil, reg)

	tool, ok := reg.Get("web_search")
	if !ok {
		t.Fatal("web_search tool not registered")
	}
	out, err := tool.Run(ctx, tools.ExecContext{}, map[string]any{"query": "今天重要新闻"})
	if err != nil {
		t.Fatalf("web_search via Gemini native failed: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok || m["engine"] != "gemini_google_search" || !sawGoogleSearch {
		t.Fatalf("expected gemini_google_search result, got saw=%v out=%#v", sawGoogleSearch, out)
	}
}
