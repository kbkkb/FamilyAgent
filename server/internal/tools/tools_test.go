package tools

import (
	"context"
	"testing"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

func TestLiveGlobalTools(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	cfg := &config.Config{
		ToolWebSearchEnabled: true,
		ToolFXRateEnabled:    true,
	}
	reg := NewRegistry(store, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	// 1. Global weather (works worldwide without API key)
	wTool, ok := reg.Get("get_weather")
	if !ok {
		t.Fatal("missing get_weather")
	}
	for _, city := range []string{"北京", "Tokyo"} {
		res, err := wTool.Run(ctx, ExecContext{}, map[string]any{"location": city, "include_forecast": true})
		if err != nil {
			t.Fatalf("get_weather(%s) failed: %v", city, err)
		}
		t.Logf("get_weather(%s) ok: %+v", city, res)
	}

	// 2. Global currency converter (USD -> CNY and JPY -> HKD)
	fxTool, ok := reg.Get("convert_currency")
	if !ok {
		t.Fatal("missing convert_currency")
	}
	fx1, err := fxTool.Run(ctx, ExecContext{}, map[string]any{"amount": 100.0, "from_currency": "USD", "to_currency": "CNY"})
	if err != nil {
		t.Fatalf("convert_currency USD->CNY failed: %v", err)
	}
	t.Logf("convert_currency USD->CNY ok: %+v", fx1)

	fx2, err := fxTool.Run(ctx, ExecContext{}, map[string]any{"amount": 10000.0, "from_currency": "JPY", "to_currency": "HKD"})
	if err != nil {
		t.Fatalf("convert_currency JPY->HKD failed: %v", err)
	}
	t.Logf("convert_currency JPY->HKD ok: %+v", fx2)
}
