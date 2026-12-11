package db

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestQueryUsageReportMultiDimensional(t *testing.T) {
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	fam, adminUser, _, err := store.EnsureBootstrap(ctx, "admin", "hash-pass")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	inv, err := store.CreateInviteCode(ctx, fam.ID, "妈妈", "member", adminUser.ID, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	momUser, _, err := store.RedeemInvite(ctx, inv.Code, "妈妈", "MomPhone", "fp-mom", "hash-mom", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	convMom, err := store.CreateConversation(ctx, momUser.ID, fam.ID, "晚饭菜谱讨论")
	if err != nil {
		t.Fatal(err)
	}

	// Seed mixed records: chat, image, structured tts, legacy tts: prefix, profile summary
	if err := store.RecordUsageDetail(ctx, UsageRecord{
		FamilyID: fam.ID, UserID: adminUser.ID, Kind: "chat", ProviderName: "Google Gemini",
		Model: "gemini-2.5-flash", PromptTokens: 1200, OutputTokens: 400, EstimatedUSD: 0.00136,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordUsageDetail(ctx, UsageRecord{
		FamilyID: fam.ID, UserID: momUser.ID, ConversationID: convMom.ID, Kind: "chat", ProviderName: "OpenAI",
		Model: "gpt-4.1-mini", PromptTokens: 800, OutputTokens: 300, EstimatedUSD: 0.00080,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordUsageDetail(ctx, UsageRecord{
		FamilyID: fam.ID, UserID: momUser.ID, ConversationID: convMom.ID, Kind: "image", ProviderName: "Google Gemini",
		Model: "gemini-2.5-flash-image", EstimatedUSD: 0.039,
	}); err != nil {
		t.Fatal(err)
	}
	// Legacy tts: prefix record
	if err := store.RecordUsage(ctx, fam.ID, momUser.ID, "", "tts:tts-1", 500, 0, 0.0075); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordUsageDetail(ctx, UsageRecord{
		FamilyID: fam.ID, UserID: adminUser.ID, Kind: "profile", ProviderName: "Google Gemini",
		Model: "gemini-2.5-flash", PromptTokens: 600, OutputTokens: 200, EstimatedUSD: 0.00068,
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Whole-family report
	rep, err := store.QueryUsageReport(ctx, UsageQueryFilter{
		FamilyID:    fam.ID,
		TZOffsetMin: 480,
		Limit:       20,
	})
	if err != nil {
		t.Fatalf("QueryUsageReport failed: %v", err)
	}
	if rep.Totals.Requests != 5 || rep.Totals.ImageRequests != 1 || rep.Totals.TTSChars != 500 {
		t.Fatalf("unexpected totals: %+v", rep.Totals)
	}
	if rep.Totals.PromptTokens != 2600 || rep.Totals.OutputTokens != 900 || rep.Totals.TotalTokens != 3500 {
		t.Fatalf("unexpected token totals (TTS chars must not pollute chat tokens): %+v", rep.Totals)
	}
	wantUSD := 0.00136 + 0.00080 + 0.039 + 0.0075 + 0.00068
	if math.Abs(rep.Totals.EstimatedUSD-wantUSD) > 1e-6 {
		t.Fatalf("expected total USD %.6f, got %.6f", wantUSD, rep.Totals.EstimatedUSD)
	}
	if len(rep.ByUser) != 2 || len(rep.ByModel) != 5 || len(rep.Items) != 5 {
		t.Fatalf("unexpected breakdowns: users=%d models=%d items=%d", len(rep.ByUser), len(rep.ByModel), len(rep.Items))
	}

	// Verify legacy "tts:tts-1" was normalized to kind="tts", model="tts-1"
	foundTTS := false
	for _, m := range rep.ByModel {
		if m.Model == "tts-1" && m.Kind == "tts" && m.PromptTokens == 500 {
			foundTTS = true
		}
	}
	if !foundTTS {
		t.Fatalf("expected normalized tts-1 breakdown, got %+v", rep.ByModel)
	}

	// 2. Filter by user + kind=image
	momImg, err := store.QueryUsageReport(ctx, UsageQueryFilter{
		FamilyID:    fam.ID,
		UserID:      momUser.ID,
		Kind:        "image",
		TZOffsetMin: 480,
	})
	if err != nil || momImg.Totals.Requests != 1 || momImg.Items[0].ConversationTitle != "晚饭菜谱讨论" {
		t.Fatalf("user+kind filter mismatch: rep=%+v err=%v", momImg, err)
	}

	// 3. Filter by model + pagination
	flashRep, err := store.QueryUsageReport(ctx, UsageQueryFilter{
		FamilyID: fam.ID,
		Model:    "gemini-2.5-flash",
		Limit:    1,
		Offset:   1,
	})
	if err != nil || flashRep.TotalCount != 2 || len(flashRep.Items) != 1 {
		t.Fatalf("model+pagination mismatch: total=%d items=%d err=%v", flashRep.TotalCount, len(flashRep.Items), err)
	}

	// 4. Date range filtering (past date excludes today's records)
	fromPast, toPast := ParseUsageDateRange("2020-01-01", "2020-01-02", 480)
	emptyRep, err := store.QueryUsageReport(ctx, UsageQueryFilter{
		FamilyID:    fam.ID,
		FromUTC:     fromPast,
		ToUTC:       toPast,
		TZOffsetMin: 480,
	})
	if err != nil || emptyRep.Totals.Requests != 0 {
		t.Fatalf("expected 0 records for 2020 range, got %+v err=%v", emptyRep, err)
	}
}
