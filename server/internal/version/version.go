package version

import (
	"strconv"
	"strings"
)

// Build-time metadata injected via -ldflags "-X github.com/kbkkb/FamilyAgent/server/internal/version.Version=..."
var (
	Version           = "v0.2.0"
	Commit            = "dev"
	BuildTime         = "local"
	DefaultGitHubRepo = "kbkkb/FamilyAgent"
)

// NormalizeTag strips leading "v"/"V" and whitespace.
func NormalizeTag(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// CompareSemver compares two semantic version strings (e.g. "v0.2.0" vs "0.3.1").
// Returns 1 if a > b, -1 if a < b, 0 if equal.
func CompareSemver(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemverParts(v string) [3]int {
	var out [3]int
	clean := NormalizeTag(v)
	if idx := strings.IndexAny(clean, "-+"); idx >= 0 {
		clean = clean[:idx]
	}
	segs := strings.Split(clean, ".")
	for i := 0; i < len(segs) && i < 3; i++ {
		if n, err := strconv.Atoi(strings.TrimSpace(segs[i])); err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}
