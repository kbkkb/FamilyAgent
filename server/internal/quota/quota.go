package quota

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

type Status struct {
	Allowed          bool    `json:"allowed"`
	SoftWarning      bool    `json:"soft_warning"`
	WarningMessage   string  `json:"warning_message,omitempty"`
	BlockReason      string  `json:"block_reason,omitempty"`
	DailyUsedUSD     float64 `json:"daily_used_usd"`
	DailySoftUSD     float64 `json:"daily_soft_usd"`
	DailyHardUSD     float64 `json:"daily_hard_usd"`
	MonthlyUsedUSD   float64 `json:"monthly_used_usd"`
	MonthlySoftUSD   float64 `json:"monthly_soft_usd"`
	MonthlyHardUSD   float64 `json:"monthly_hard_usd"`
}

type Guard struct {
	store *db.Store
	cfg   *config.Config
}

func NewGuard(store *db.Store, cfg *config.Config) *Guard {
	return &Guard{store: store, cfg: cfg}
}

// EstimateCostUSD estimates USD cost for Gemini models (conservative upper-bound estimate for budget safety).
func EstimateCostUSD(model string, promptTokens, outputTokens int) float64 {
	m := strings.ToLower(strings.TrimSpace(model))
	// Conservative per-1M token estimates (USD)
	inRate := 0.30
	outRate := 2.50
	switch {
	case strings.Contains(m, "flash-lite"):
		inRate = 0.10
		outRate = 0.40
	case strings.Contains(m, "flash"):
		inRate = 0.30
		outRate = 2.50
	case strings.Contains(m, "pro"):
		inRate = 1.25
		outRate = 10.00
	}
	return (float64(promptTokens)*inRate + float64(outputTokens)*outRate) / 1_000_000.0
}

func (g *Guard) CheckBudget(ctx context.Context, familyID string) (*Status, error) {
	now := time.Now().UTC()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	dayUsage, err := g.store.GetUsageSince(ctx, familyID, startOfDay)
	if err != nil {
		return nil, err
	}
	monthUsage, err := g.store.GetUsageSince(ctx, familyID, startOfMonth)
	if err != nil {
		return nil, err
	}

	dailySoft := g.store.GetSettingFloat(ctx, "daily_budget_soft_usd", g.cfg.DailyBudgetSoftUSD)
	dailyHard := g.store.GetSettingFloat(ctx, "daily_budget_hard_usd", g.cfg.DailyBudgetHardUSD)
	monthlySoft := g.store.GetSettingFloat(ctx, "monthly_budget_soft_usd", g.cfg.MonthlyBudgetSoftUSD)
	monthlyHard := g.store.GetSettingFloat(ctx, "monthly_budget_hard_usd", g.cfg.MonthlyBudgetHardUSD)

	st := &Status{
		Allowed:        true,
		DailyUsedUSD:   dayUsage.EstimatedUSD,
		DailySoftUSD:   dailySoft,
		DailyHardUSD:   dailyHard,
		MonthlyUsedUSD: monthUsage.EstimatedUSD,
		MonthlySoftUSD: monthlySoft,
		MonthlyHardUSD: monthlyHard,
	}

	if monthlyHard > 0 && monthUsage.EstimatedUSD >= monthlyHard {
		st.Allowed = false
		st.BlockReason = fmt.Sprintf("本月家庭 AI 预算已达硬上限 ($%.2f / $%.2f)，已自动暂停以保护额度，可在管理后台调整", monthUsage.EstimatedUSD, monthlyHard)
		return st, nil
	}
	if dailyHard > 0 && dayUsage.EstimatedUSD >= dailyHard {
		st.Allowed = false
		st.BlockReason = fmt.Sprintf("今日家庭 AI 预算已达硬上限 ($%.2f / $%.2f)，已自动暂停以保护额度，明天自动恢复", dayUsage.EstimatedUSD, dailyHard)
		return st, nil
	}

	if monthlySoft > 0 && monthUsage.EstimatedUSD >= monthlySoft {
		st.SoftWarning = true
		st.WarningMessage = fmt.Sprintf("本月额度已用 $%.2f（软提醒线 $%.2f）", monthUsage.EstimatedUSD, monthlySoft)
	} else if dailySoft > 0 && dayUsage.EstimatedUSD >= dailySoft {
		st.SoftWarning = true
		st.WarningMessage = fmt.Sprintf("今日额度已用 $%.2f（软提醒线 $%.2f）", dayUsage.EstimatedUSD, dailySoft)
	}
	return st, nil
}
