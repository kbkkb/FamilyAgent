package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"

	"github.com/kbkkb/FamilyAgent/server/internal/db"
)

var fileMagic = []byte("FABAK1\x00\x00") // 8-byte header for scrypt + AES-256-GCM bundle

type Manifest struct {
	Version    string    `json:"version"`
	ExportedAt time.Time `json:"exported_at"`
	Files      []string  `json:"files"`
}

// CollectGeneratedImages scans <dataDir>/generated/ and maps archive names
// ("data/generated/<familyID>/<file>") to disk paths for inclusion in ExportBundle.
func CollectGeneratedImages(dataDir string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(dataDir) == "" {
		return out
	}
	genRoot := filepath.Join(dataDir, "generated")
	info, err := os.Stat(genRoot)
	if err != nil || !info.IsDir() {
		return out
	}
	_ = filepath.WalkDir(genRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".tmp") {
			return nil
		}
		rel, err := filepath.Rel(genRoot, path)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil
		}
		archiveName := "data/generated/" + filepath.ToSlash(rel)
		out[archiveName] = path
		return nil
	})
	return out
}

// ExportBundle creates an online consistent SQLite hot backup (VACUUM INTO) plus optional extra files
// (such as .env or certs/ca.crt) and returns either an AES-256-GCM encrypted bundle (when passphrase != "")
// or a plain .tar.gz archive.
func ExportBundle(ctx context.Context, store *db.Store, passphrase string, extraFiles map[string]string) ([]byte, string, error) {
	tmpDir, err := os.MkdirTemp("", "familyagent-export-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmpDir)

	snapPath := filepath.Join(tmpDir, "familyagent.db")
	if err := store.VacuumBackup(ctx, snapPath); err != nil {
		return nil, "", fmt.Errorf("sqlite hot backup failed: %w", err)
	}

	var tarGzBuf bytes.Buffer
	gzw := gzip.NewWriter(&tarGzBuf)
	tw := tar.NewWriter(gzw)

	var recordedFiles []string
	addFile := func(archiveName, diskPath string) error {
		info, err := os.Stat(diskPath)
		if err != nil {
			return err
		}
		f, err := os.Open(diskPath)
		if err != nil {
			return err
		}
		defer f.Close()
		hdr := &tar.Header{
			Name:    archiveName,
			Mode:    0o600,
			Size:    info.Size(),
			ModTime: info.ModTime(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := io.Copy(tw, f); err != nil {
			return err
		}
		recordedFiles = append(recordedFiles, archiveName)
		return nil
	}

	if err := addFile("data/familyagent.db", snapPath); err != nil {
		return nil, "", err
	}

	extraKeys := make([]string, 0, len(extraFiles))
	for archiveName := range extraFiles {
		extraKeys = append(extraKeys, archiveName)
	}
	sort.Strings(extraKeys)
	for _, archiveName := range extraKeys {
		diskPath := extraFiles[archiveName]
		if diskPath == "" {
			continue
		}
		if info, err := os.Stat(diskPath); err == nil && !info.IsDir() {
			if err := addFile(archiveName, diskPath); err != nil {
				return nil, "", err
			}
		}
	}

	manifestBytes, _ := json.MarshalIndent(Manifest{
		Version:    "1",
		ExportedAt: time.Now().UTC(),
		Files:      recordedFiles,
	}, "", "  ")
	if err := tw.WriteHeader(&tar.Header{
		Name:    "manifest.json",
		Mode:    0o600,
		Size:    int64(len(manifestBytes)),
		ModTime: time.Now().UTC(),
	}); err != nil {
		return nil, "", err
	}
	if _, err := tw.Write(manifestBytes); err != nil {
		return nil, "", err
	}

	if err := tw.Close(); err != nil {
		return nil, "", err
	}
	if err := gzw.Close(); err != nil {
		return nil, "", err
	}

	stamp := time.Now().Format("20060102-150405")
	if strings.TrimSpace(passphrase) == "" {
		return tarGzBuf.Bytes(), fmt.Sprintf("familyagent-backup-%s.tar.gz", stamp), nil
	}

	enc, err := encryptBytes(tarGzBuf.Bytes(), passphrase)
	if err != nil {
		return nil, "", err
	}
	return enc, fmt.Sprintf("familyagent-backup-%s.fabak", stamp), nil
}

// RestoreBundle unpacks a plain .tar.gz or encrypted .fabak migration archive into targetRoot.
func RestoreBundle(bundleData []byte, passphrase, targetRoot string) (*Manifest, error) {
	payload := bundleData
	if bytes.HasPrefix(bundleData, fileMagic) {
		if strings.TrimSpace(passphrase) == "" {
			return nil, errors.New("passphrase is required to decrypt .fabak archive")
		}
		plain, err := decryptBytes(bundleData, passphrase)
		if err != nil {
			return nil, fmt.Errorf("decrypt backup failed (check passphrase): %w", err)
		}
		payload = plain
	}

	gzr, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("invalid backup archive: %w", err)
	}
	defer gzr.Close()

	absRoot, err := filepath.Abs(targetRoot)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absRoot, 0o700); err != nil {
		return nil, err
	}

	tr := tar.NewReader(gzr)
	var manifest *Manifest
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		clean := filepath.Clean(hdr.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return nil, fmt.Errorf("unsafe archive path: %s", hdr.Name)
		}

		if clean == "manifest.json" {
			b, err := io.ReadAll(io.LimitReader(tr, 1<<20))
			if err != nil {
				return nil, err
			}
			var m Manifest
			if err := json.Unmarshal(b, &m); err == nil {
				manifest = &m
			}
			continue
		}

		dest := filepath.Join(absRoot, clean)
		if !strings.HasPrefix(dest, absRoot+string(filepath.Separator)) && dest != absRoot {
			return nil, fmt.Errorf("path escape detected: %s", hdr.Name)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return nil, err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(out, tr); err != nil {
			_ = out.Close()
			return nil, err
		}
		if err := out.Close(); err != nil {
			return nil, err
		}
	}
	return manifest, nil
}

func encryptBytes(plaintext []byte, passphrase string) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := scrypt.Key([]byte(passphrase), salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, fileMagic)

	var out bytes.Buffer
	out.Write(fileMagic)
	out.Write(salt)
	out.Write(nonce)
	out.Write(ciphertext)
	return out.Bytes(), nil
}

func decryptBytes(data []byte, passphrase string) ([]byte, error) {
	if len(data) < len(fileMagic)+16+12+16 {
		return nil, errors.New("corrupted encrypted backup")
	}
	salt := data[len(fileMagic) : len(fileMagic)+16]
	key, err := scrypt.Key([]byte(passphrase), salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	nonce := data[len(fileMagic)+16 : len(fileMagic)+16+ns]
	ciphertext := data[len(fileMagic)+16+ns:]
	return gcm.Open(nil, nonce, ciphertext, fileMagic)
}
