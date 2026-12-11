package tools

import (
	"context"
	"testing"

	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

func TestValidatePublicURL_SSRFProtection(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1:8081/admin",
		"http://localhost:8080/api/v1/me",
		"http://192.168.1.1/router",
		"http://10.0.0.5/internal",
		"http://172.16.0.1/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]:8080/",
		"file:///etc/passwd",
		"ftp://example.com/a.txt",
		"http://nas.local/files",
	}
	for _, raw := range blocked {
		if _, err := validatePublicURL(raw); err == nil {
			t.Errorf("expected SSRF URL %q to be blocked, but it passed", raw)
		}
	}

	allowed := []string{
		"https://8.8.8.8/test",
		"http://1.1.1.1/info",
	}
	for _, raw := range allowed {
		if _, err := validatePublicURL(raw); err != nil {
			t.Errorf("expected public URL %q to pass, got error: %v", raw, err)
		}
	}
}

func TestRunSaveSharedMemory_TitleDeduplication(t *testing.T) {
	tmp := t.TempDir()
	store, err := db.Open(tmp)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	fam, adminUser, _, err := store.EnsureBootstrap(ctx, "admin", "hash")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	reg := NewRegistry(store, &config.Config{DataDir: tmp})
	ec := ExecContext{FamilyID: fam.ID, UserID: adminUser.ID}

	res1, err := reg.runSaveSharedMemory(ctx, ec, map[string]any{
		"category": "preference",
		"title":    "妈妈饮食忌口",
		"content":  "不吃海鲜和香菜",
	})
	if err != nil {
		t.Fatalf("first save_shared_memory failed: %v", err)
	}
	m1 := res1.(map[string]any)
	id1 := m1["memory_id"].(string)
	if id1 == "" {
		t.Fatalf("expected non-empty memory_id")
	}

	res2, err := reg.runSaveSharedMemory(ctx, ec, map[string]any{
		"category": "preference",
		"title":    "妈妈饮食忌口",
		"content":  "不吃海鲜、香菜和辣",
	})
	if err != nil {
		t.Fatalf("second save_shared_memory failed: %v", err)
	}
	m2 := res2.(map[string]any)
	id2 := m2["memory_id"].(string)
	if id2 != id1 {
		t.Fatalf("expected title deduplication to update same memory ID %q, got %q", id1, id2)
	}

	mems, err := store.ListSharedMemories(ctx, fam.ID)
	if err != nil {
		t.Fatalf("list memories: %v", err)
	}
	if len(mems) != 1 || mems[0].Content != "不吃海鲜、香菜和辣" {
		t.Fatalf("expected 1 updated memory, got %+v", mems)
	}
}
