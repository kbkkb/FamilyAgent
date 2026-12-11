package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
)

type profileSummaryPayload struct {
	Summary      string   `json:"summary"`
	Habits       []string `json:"habits"`
	Preferences  []string `json:"preferences"`
	RecentTopics []string `json:"recent_topics"`
}

const memberProfilerSystemPrompt = `你是家庭 AI 助手后端中枢的「成员习惯与情况分析师」。
你的任务是根据一位家庭成员的真实历史对话（以及他/她此前已有的历史摘要），提炼出客观、克制、实用的个人情况与使用习惯总结，帮助助手未来更贴心、更默契地服务这位成员。

严格要求：
1. 必须仅输出合法 JSON 对象，不要包含任何解释文字或额外文本，字段结构如下：
{
  "summary": "2~4句简明中文，概括该成员的近期情况、沟通风格与常见需求",
  "habits": ["习惯短语1", "习惯短语2"],
  "preferences": ["生活/出行/饮食/交互偏好1"],
  "recent_topics": ["近期常关注的话题1"]
}
2. 严禁臆造、过度推断或贴刻板标签；信息不足的数组可返回空数组 []。
3. 严禁记录身份证号、护照号、银行卡号、密码、验证码或任何敏感隐私凭证。
4. 若提供了旧画像，请融合延续其中仍然有效的长期习惯，同时吸收最新对话中的变化。
5. 每条短语控制在 6~24 字内，habits 最多 8 条，preferences 最多 8 条，recent_topics 最多 6 条。`

// SummarizeMemberProfile runs an on-demand AI summary over a member's backend conversation archive
// (including conversations soft-deleted on the member's phone) and saves it to member_profiles.
func (o *Orchestrator) SummarizeMemberProfile(ctx context.Context, userID string) (*db.MemberProfile, error) {
	u, err := o.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("未找到该成员: %w", err)
	}

	msgs, err := o.store.ListRecentMemberMessages(ctx, u.ID, 48)
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, errors.New("该成员目前还没有任何后端对话记录，暂无法总结习惯")
	}

	totalUserMsgs, _ := o.store.CountUserMessages(ctx, u.ID)
	existing, _ := o.store.GetMemberProfile(ctx, u.ID)

	bst, err := o.quota.CheckBudget(ctx, u.FamilyID)
	if err != nil {
		return nil, err
	}
	if !bst.Allowed {
		return nil, errors.New(bst.BlockReason)
	}

	chain, err := o.ResolveProviderChain(ctx)
	if err != nil {
		return nil, err
	}
	proxyURL := o.store.GetSettingString(ctx, "http_proxy_url", "")

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("成员称呼：%s（角色：%s）\n", u.DisplayName, u.Role))
	if existing != nil && (existing.Summary != "" || len(existing.Habits) > 0 || len(existing.Preferences) > 0) {
		sb.WriteString("\n【已有历史画像（请在此基础上增量更新与融合）】\n")
		if existing.Summary != "" {
			sb.WriteString("旧摘要：" + existing.Summary + "\n")
		}
		if len(existing.Habits) > 0 {
			sb.WriteString("旧习惯：" + strings.Join(existing.Habits, "；") + "\n")
		}
		if len(existing.Preferences) > 0 {
			sb.WriteString("旧偏好：" + strings.Join(existing.Preferences, "；") + "\n")
		}
	}

	sb.WriteString("\n【近期真实对话摘录（按时间从早到晚）】\n")
	for _, m := range msgs {
		who := "成员"
		if m.Role == "assistant" {
			who = "助手"
		}
		txt := truncateRunes(strings.ReplaceAll(strings.TrimSpace(m.Content), "\n", " "), 260)
		sb.WriteString(fmt.Sprintf("[%s] %s: %s\n", m.CreatedAt.Format("01-02 15:04"), who, txt))
	}
	sb.WriteString("\n请基于以上真实记录输出 JSON：")

	contents := []Content{{Role: "user", Parts: []Part{{Text: sb.String()}}}}

	var res *StreamResult
	var chosenProv db.Provider
	var chosenModel string
	var lastErr error

	for _, prov := range chain {
		models := prov.Models
		if len(models) == 0 && prov.DefaultModel != "" {
			models = []string{prov.DefaultModel}
		}
		keys := o.Cooldown.OrderedKeys(prov.ID, prov.APIKeys)
		for _, model := range models {
			modelBad := false
			for _, key := range keys {
				var callErr error
				if prov.Protocol == "openai" {
					oai := NewOpenAIClient(prov.BaseURL, key, proxyURL)
					res, callErr = oai.StreamGenerate(ctx, model, memberProfilerSystemPrompt, contents, nil, nil)
				} else {
					gCli := NewClient(prov.BaseURL, key, proxyURL)
					req := GenerateRequest{
						SystemInstruction: &Content{Parts: []Part{{Text: memberProfilerSystemPrompt}}},
						Contents:          contents,
						GenerationConfig:  map[string]any{"temperature": 0.2},
					}
					res, callErr = gCli.StreamGenerate(ctx, model, req, nil)
				}
				if callErr == nil {
					o.Cooldown.MarkHealthy(prov.ID, key)
					chosenProv = prov
					chosenModel = model
					break
				}
				lastErr = callErr
				if isModelLevelError(callErr) {
					modelBad = true
					break
				}
				o.Cooldown.MarkFailed(prov.ID, key, callErr)
			}
			if res != nil {
				break
			}
			if modelBad {
				continue
			}
		}
		if res != nil {
			break
		}
	}
	if res == nil {
		return nil, fmt.Errorf("总结成员习惯失败: %v", lastErr)
	}

	var costUSD float64
	if inPerM, outPerM, explicit := chosenProv.EffectiveChatPrice(chosenModel); explicit {
		costUSD = (float64(res.Usage.PromptTokenCount)*inPerM + float64(res.Usage.CandidatesTokenCount)*outPerM) / 1_000_000.0
	} else {
		costUSD = quota.EstimateCostUSD(chosenModel, res.Usage.PromptTokenCount, res.Usage.CandidatesTokenCount)
	}
	_ = o.store.RecordUsageDetail(ctx, db.UsageRecord{
		FamilyID:     u.FamilyID,
		UserID:       u.ID,
		Kind:         "profile",
		ProviderName: chosenProv.Name,
		Model:        chosenModel,
		PromptTokens: res.Usage.PromptTokenCount,
		OutputTokens: res.Usage.CandidatesTokenCount,
		EstimatedUSD: costUSD,
	})

	parsed, err := parseProfileSummaryJSON(res.Text)
	if err != nil {
		return nil, fmt.Errorf("解析模型返回的画像 JSON 失败: %w", err)
	}

	prof := &db.MemberProfile{
		UserID:                u.ID,
		FamilyID:              u.FamilyID,
		Summary:               strings.TrimSpace(parsed.Summary),
		Habits:                trimList(parsed.Habits, 8),
		Preferences:           trimList(parsed.Preferences, 8),
		RecentTopics:          trimList(parsed.RecentTopics, 6),
		MessageCountAtSummary: totalUserMsgs,
	}
	if err := o.store.SaveAISummaryProfile(ctx, prof); err != nil {
		return nil, err
	}
	fresh, err := o.store.GetMemberProfile(ctx, u.ID)
	if err != nil {
		return prof, nil
	}
	fresh.UserDisplayName = u.DisplayName
	fresh.UserRole = u.Role
	fresh.TotalUserMessages = totalUserMsgs
	return fresh, nil
}

// MaybeRefreshMemberProfileAsync incrementally updates a member's habit summary in the background
// after enough new turns have accumulated, adding zero latency to interactive chat.
func (o *Orchestrator) MaybeRefreshMemberProfileAsync(userID, familyID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	bgCheckCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	enabled := o.store.GetSettingBool(bgCheckCtx, "profile_auto_summary_enabled", true)
	interval := o.store.GetSettingInt(bgCheckCtx, "profile_summary_interval_msgs", 6)
	cancel()
	if !enabled {
		return
	}
	if interval < 3 {
		interval = 3
	}

	o.profMu.Lock()
	if o.profBusy[userID] {
		o.profMu.Unlock()
		return
	}
	o.profBusy[userID] = true
	o.profMu.Unlock()

	go func() {
		defer func() {
			o.profMu.Lock()
			delete(o.profBusy, userID)
			o.profMu.Unlock()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		totalUserMsgs, err := o.store.CountUserMessages(ctx, userID)
		if err != nil || totalUserMsgs == 0 {
			return
		}
		existing, err := o.store.GetMemberProfile(ctx, userID)
		if err != nil {
			// First automatic profile triggers once member reaches >= min(4, interval) messages
			firstThreshold := 4
			if interval < firstThreshold {
				firstThreshold = interval
			}
			if totalUserMsgs < firstThreshold {
				return
			}
		} else {
			if totalUserMsgs-existing.MessageCountAtSummary < interval {
				return
			}
			if existing.LastSummarizedAt != nil && time.Since(*existing.LastSummarizedAt) < 10*time.Minute {
				return
			}
		}

		if _, err := o.SummarizeMemberProfile(ctx, userID); err != nil {
			log.Printf("auto member profile summary skipped for %s: %v", userID, err)
		}
	}()
}

func parseProfileSummaryJSON(raw string) (*profileSummaryPayload, error) {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "{"); idx >= 0 {
		s = s[idx:]
	}
	if idx := strings.LastIndex(s, "}"); idx >= 0 {
		s = s[:idx+1]
	}
	var out profileSummaryPayload
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		// Graceful plain-text fallback if a smaller model returns readable prose instead of strict JSON
		plain := strings.TrimSpace(raw)
		if plain != "" {
			return &profileSummaryPayload{Summary: truncateRunes(plain, 300)}, nil
		}
		return nil, err
	}
	return &out, nil
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func trimList(in []string, max int) []string {
	var out []string
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if len(out) >= max {
			break
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}
