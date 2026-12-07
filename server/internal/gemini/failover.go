package gemini

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

type KeyHealth struct {
	Masked     string `json:"masked"`
	Healthy    bool   `json:"healthy"`
	CooldownS  int    `json:"cooldown_seconds"`
	LastReason string `json:"last_reason,omitempty"`
}

type cooldownEntry struct {
	until  time.Time
	reason string
}

// CooldownTracker tracks temporarily failed/rate-limited API keys in memory so requests automatically skip dead keys.
type CooldownTracker struct {
	mu      sync.RWMutex
	entries map[string]cooldownEntry
}

func NewCooldownTracker() *CooldownTracker {
	return &CooldownTracker{entries: make(map[string]cooldownEntry)}
}

func keySlot(providerID, apiKey string) string {
	sum := sha256.Sum256([]byte(providerID + ":" + strings.TrimSpace(apiKey)))
	return hex.EncodeToString(sum[:12])
}

func classifyCooldown(err error) (time.Duration, bool) {
	if err == nil {
		return 0, false
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, " 401") || strings.Contains(msg, " 403") || strings.Contains(msg, "invalid api key") || strings.Contains(msg, "api_key_invalid") || strings.Contains(msg, "authentication"):
		return 10 * time.Minute, true
	case strings.Contains(msg, " 402") || strings.Contains(msg, "insufficient") || strings.Contains(msg, "quota") || strings.Contains(msg, "billing"):
		return 5 * time.Minute, true
	case strings.Contains(msg, " 429") || strings.Contains(msg, "rate limit") || strings.Contains(msg, "resource_exhausted"):
		return 90 * time.Second, true
	case strings.Contains(msg, " 500") || strings.Contains(msg, " 502") || strings.Contains(msg, " 503") || strings.Contains(msg, " 504") || strings.Contains(msg, "timeout") || strings.Contains(msg, "eof") || strings.Contains(msg, "connection refused"):
		return 30 * time.Second, false // transient error: cooldown briefly, still fail over
	default:
		return 0, false
	}
}

// isModelLevelError returns true when the error is specific to the model (e.g. 404 model not found)
// rather than the API key, so failover should jump directly to the next model instead of retrying all keys on a bad model.
func isModelLevelError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, " 404") ||
		strings.Contains(msg, "model_not_found") ||
		strings.Contains(msg, "is not found for api version") ||
		strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "not supported for generatecontent")
}

func (c *CooldownTracker) MarkFailed(providerID, apiKey string, err error) {
	if apiKey == "" || err == nil || isModelLevelError(err) {
		return
	}
	dur, _ := classifyCooldown(err)
	if dur <= 0 {
		dur = 30 * time.Second
	}
	reason := err.Error()
	if len(reason) > 140 {
		reason = reason[:140] + "…"
	}
	c.mu.Lock()
	c.entries[keySlot(providerID, apiKey)] = cooldownEntry{
		until:  time.Now().Add(dur),
		reason: reason,
	}
	c.mu.Unlock()
}

func (c *CooldownTracker) MarkHealthy(providerID, apiKey string) {
	if apiKey == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, keySlot(providerID, apiKey))
	c.mu.Unlock()
}

func (c *CooldownTracker) ClearProvider(providerID string, keys []string) {
	c.mu.Lock()
	for _, k := range keys {
		delete(c.entries, keySlot(providerID, k))
	}
	c.mu.Unlock()
}

// OrderedKeys returns keys ordered with healthy keys first, followed by cooling keys (soonest-to-expire first) as last resort.
func (c *CooldownTracker) OrderedKeys(providerID string, keys []string) []string {
	if len(keys) == 0 {
		return []string{""} // Keyless local providers like Ollama
	}
	now := time.Now()
	c.mu.RLock()
	defer c.mu.RUnlock()

	var healthy []string
	type coolItem struct {
		key   string
		until time.Time
	}
	var cooling []coolItem
	for _, k := range keys {
		ent, ok := c.entries[keySlot(providerID, k)]
		if !ok || now.After(ent.until) {
			healthy = append(healthy, k)
		} else {
			cooling = append(cooling, coolItem{key: k, until: ent.until})
		}
	}
	// Put healthy keys first; append cooling keys as fallback if everything is in cooldown
	out := make([]string, 0, len(keys))
	out = append(out, healthy...)
	for _, ci := range cooling {
		out = append(out, ci.key)
	}
	return out
}

func (c *CooldownTracker) Inspect(providerID string, keys []string, maskFn func(string) string) (healthyCount int, coolingCount int, details []KeyHealth) {
	now := time.Now()
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, k := range keys {
		ent, ok := c.entries[keySlot(providerID, k)]
		if !ok || now.After(ent.until) {
			healthyCount++
			details = append(details, KeyHealth{Masked: maskFn(k), Healthy: true})
		} else {
			coolingCount++
			details = append(details, KeyHealth{
				Masked:     maskFn(k),
				Healthy:    false,
				CooldownS:  int(time.Until(ent.until).Seconds()) + 1,
				LastReason: ent.reason,
			})
		}
	}
	return
}
