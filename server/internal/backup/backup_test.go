package backup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

func TestExportRestoreIncludesGeneratedImages(t *testing.T) {
	ctx := context.Background()
	dataDir := filepath.Join(t.TempDir(), "data")
	store, err := db.Open(dataDir)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	fam, _, _, err := store.EnsureBootstrap(ctx, "admin", "hash-pass")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	genDir := filepath.Join(dataDir, "generated", fam.ID)
	if err := os.MkdirAll(genDir, 0o700); err != nil {
		t.Fatalf("mkdir generated: %v", err)
	}
	imgBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3, 4}
	imgName := "img_0123456789abcdef01234567.png"
	if err := os.WriteFile(filepath.Join(genDir, imgName), imgBytes, 0o600); err != nil {
		t.Fatalf("write generated img: %v", err)
	}
	// Scratch .tmp file must NOT be backed up.
	if err := os.WriteFile(filepath.Join(genDir, imgName+".tmp"), []byte("partial"), 0o600); err != nil {
		t.Fatalf("write tmp: %v", err)
	}

	extra := CollectGeneratedImages(dataDir)
	wantKey := "data/generated/" + fam.ID + "/" + imgName
	if len(extra) != 1 || extra[wantKey] == "" {
		t.Fatalf("unexpected CollectGeneratedImages result: %+v", extra)
	}

	raw, filename, err := ExportBundle(ctx, store, "secret-pass", extra)
	if err != nil {
		t.Fatalf("ExportBundle failed: %v", err)
	}
	if filepath.Ext(filename) != ".fabak" {
		t.Fatalf("expected .fabak filename, got %s", filename)
	}

	restoreRoot := t.TempDir()
	manifest, err := RestoreBundle(raw, "secret-pass", restoreRoot)
	if err != nil {
		t.Fatalf("RestoreBundle failed: %v", err)
	}
	if manifest == nil || len(manifest.Files) < 2 {
		t.Fatalf("expected manifest with db + generated image, got %+v", manifest)
	}

	restoredImgPath := filepath.Join(restoreRoot, "data", "generated", fam.ID, imgName)
	gotBytes, err := os.ReadFile(restoredImgPath)
	if err != nil {
		t.Fatalf("restored generated image missing: %v", err)
	}
	if !bytes.Equal(gotBytes, imgBytes) {
		t.Fatalf("restored image bytes mismatch")
	}
	if _, err := os.Stat(restoredImgPath + ".tmp"); err == nil {
		t.Fatalf("scratch .tmp file must not be restored")
	}

	restoredStore, err := db.Open(filepath.Join(restoreRoot, "data"))
	if err != nil {
		t.Fatalf("reopen restored db: %v", err)
	}
	defer restoredStore.Close()
	users, err := restoredStore.ListUsersByFamily(ctx, fam.ID)
	if err != nil || len(users) != 1 {
		t.Fatalf("expected restored family users=1, got len=%d err=%v", len(users), err)
	}
}
