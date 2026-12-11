package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/kbkkb/FamilyAgent/server/internal/admin"
	"github.com/kbkkb/FamilyAgent/server/internal/api"
	"github.com/kbkkb/FamilyAgent/server/internal/auth"
	"github.com/kbkkb/FamilyAgent/server/internal/backup"
	"github.com/kbkkb/FamilyAgent/server/internal/certgen"
	"github.com/kbkkb/FamilyAgent/server/internal/config"
	"github.com/kbkkb/FamilyAgent/server/internal/db"
	"github.com/kbkkb/FamilyAgent/server/internal/gemini"
	"github.com/kbkkb/FamilyAgent/server/internal/quota"
	"github.com/kbkkb/FamilyAgent/server/internal/tools"
	"github.com/kbkkb/FamilyAgent/server/internal/updater"
	"github.com/kbkkb/FamilyAgent/server/internal/version"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "certgen":
			runCertgen(os.Args[2:])
			return
		case "export":
			runExport(os.Args[2:])
			return
		case "restore":
			runRestore(os.Args[2:])
			return
		case "reset-password":
			runResetPassword(os.Args[2:])
			return
		}
	}
	runServe(os.Args[1:])
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	envFile := fs.String("env", "", "optional path to .env file")
	_ = fs.Parse(args)

	cfg, err := config.Load(*envFile)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	store, err := db.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer store.Close()

	ctx := context.Background()
	initPass := cfg.InitAdminPassword
	if initPass == "" {
		// Auto-generate a readable random password on first launch when none was specified
		initPass = "FA-" + db.NewInviteToken() + "-" + db.NewInviteToken()[:4]
	}
	adminHash, err := auth.HashPassword(initPass)
	if err != nil {
		log.Fatalf("hash initial admin password: %v", err)
	}
	fam, adminUser, createdAdmin, err := store.EnsureBootstrap(ctx, cfg.InitAdminUsername, adminHash)
	if err != nil {
		log.Fatalf("bootstrap database: %v", err)
	}
	// Optional one-time seed if user supplied GEMINI_API_KEY via env; otherwise configure any providers in Admin Web
	_ = store.SeedInitialProvider(ctx, cfg.GeminiBaseURL, cfg.GeminiAPIKey, cfg.DefaultModel)

	authMgr, err := auth.NewManager(ctx, store, cfg)
	if err != nil {
		log.Fatalf("init auth manager: %v", err)
	}

	quotaGuard := quota.NewGuard(store, cfg)
	toolReg := tools.NewRegistry(store, cfg)
	orch := gemini.NewOrchestrator(store, cfg, quotaGuard, toolReg)
	updMgr := updater.NewManager(store, cfg.DataDir)
	updMgr.CleanupTempFiles()

	apiSrv := api.NewServer(cfg, store, authMgr, quotaGuard, toolReg, orch)
	apiSrv.SetUpdater(updMgr)

	resolvedEnv := *envFile
	if resolvedEnv == "" {
		if _, err := os.Stat(".env"); err == nil {
			resolvedEnv, _ = filepath.Abs(".env")
		}
	}
	adminSrv := admin.NewServer(cfg, store, authMgr, quotaGuard, orch.Cooldown, resolvedEnv)
	adminSrv.SetOrchestrator(orch)
	adminSrv.SetUpdater(updMgr)

	restartCh := make(chan struct{}, 1)
	updMgr.SetRestartHandler(func() {
		select {
		case restartCh <- struct{}{}:
		default:
		}
	})
	loopCtx, loopCancel := context.WithCancel(context.Background())
	defer loopCancel()
	go updMgr.StartAutoCheckLoop(loopCtx)

	httpAPI := &http.Server{
		Addr:              cfg.APIListenAddr,
		Handler:           apiSrv.Router(),
		ReadHeaderTimeout: 15 * time.Second,
	}
	httpAdmin := &http.Server{
		Addr:              cfg.AdminListenAddr,
		Handler:           adminSrv.Router(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	log.Printf("FamilyAgent Server %s (%s) starting | family=%s admin=%s db=%s", version.Version, version.Commit, fam.ID, adminUser.Username, store.DBPath)
	log.Printf("App API listening on   http://%s (active model: %s)", cfg.APIListenAddr, orch.ActiveModel(ctx))
	log.Printf("Admin Web listening on http://%s (keep private/loopback!)", cfg.AdminListenAddr)
	if createdAdmin {
		fmt.Println("============================================================")
		fmt.Println("  [首次初始化] 已自动创建管理员账号（请登录后尽快修改密码）")
		fmt.Printf("  管理后台地址 : http://%s\n", cfg.AdminListenAddr)
		fmt.Printf("  管理员账号   : %s\n", adminUser.Username)
		fmt.Printf("  初始密码     : %s\n", initPass)
		fmt.Println("  （后续重启不再显示；若忘记密码可运行 reset-password 子命令）")
		fmt.Println("============================================================")
	}

	errCh := make(chan error, 2)
	go func() {
		if err := httpAPI.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("api server: %w", err)
		}
	}()
	go func() {
		if err := httpAdmin.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("admin server: %w", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	shouldSelfRestart := false
	select {
	case sig := <-sigCh:
		log.Printf("Received signal %v, shutting down gracefully...", sig)
	case <-restartCh:
		log.Printf("Update applied, shutting down to restart into updated binary...")
		shouldSelfRestart = true
	case err := <-errCh:
		log.Fatalf("HTTP server error: %v", err)
	}

	loopCancel()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpAPI.Shutdown(shutdownCtx)
	_ = httpAdmin.Shutdown(shutdownCtx)
	_ = store.Close()

	if shouldSelfRestart {
		if os.Getenv("INVOCATION_ID") != "" {
			// Managed by systemd: exit non-zero so both Restart=always and Restart=on-failure relaunch immediately.
			log.Printf("Running under systemd; exiting to let systemd start the updated binary.")
			os.Exit(42)
		}
		exePath := updMgr.ExecutablePath()
		if exePath != "" {
			time.Sleep(300 * time.Millisecond) // Allow OS to fully release listening ports before relaunch
			log.Printf("Spawning updated binary: %s", exePath)
			cmd := exec.Command(exePath, os.Args[1:]...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			cmd.Stdin = os.Stdin
			if err := cmd.Start(); err != nil {
				log.Printf("Auto-spawn updated binary failed (%v); please restart manually.", err)
			}
		}
	}
	log.Printf("FamilyAgent Server stopped cleanly.")
}

func runCertgen(args []string) {
	fs := flag.NewFlagSet("certgen", flag.ExitOnError)
	action := fs.String("action", "init-ca", "init-ca | issue-client")
	outDir := fs.String("out", "./certs", "output directory")
	cn := fs.String("cn", "FamilyAgent Private Root CA", "common name (CA or client name)")
	caCert := fs.String("ca-cert", "./certs/ca.crt", "CA cert path (for issue-client)")
	caKey := fs.String("ca-key", "./certs/ca.key", "CA key path (for issue-client)")
	pass := fs.String("p12-pass", "", "PKCS#12 (.p12) password for Android import")
	years := fs.Int("years", 5, "validity in years")
	_ = fs.Parse(args)

	switch *action {
	case "init-ca":
		crt, key, err := certgen.InitCA(*outDir, *cn, *years)
		if err != nil {
			log.Fatalf("init-ca failed: %v", err)
		}
		fmt.Printf("Private Root CA created:\n  CA Cert: %s\n  CA Key:  %s (KEEP SECRET)\n", crt, key)
	case "issue-client":
		p12, err := certgen.IssueClientCert(*caCert, *caKey, *outDir, *cn, *pass, *years)
		if err != nil {
			log.Fatalf("issue-client failed: %v", err)
		}
		fmt.Printf("Client mTLS certificate created:\n  Android .p12: %s\n", p12)
	default:
		log.Fatalf("unknown certgen action %q (use init-ca or issue-client)", *action)
	}
}

func runExport(args []string) {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	envFile := fs.String("env", "", "optional path to .env file")
	outFile := fs.String("out", "", "output file path (default auto-named in current directory)")
	pass := fs.String("passphrase", "", "encryption passphrase (strongly recommended)")
	includeEnv := fs.Bool("include-env", false, "also include .env inside backup bundle")
	_ = fs.Parse(args)

	cfg, err := config.Load(*envFile)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	store, err := db.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer store.Close()

	extra := map[string]string{
		"certs/ca.crt": filepath.Join(filepath.Dir(cfg.DataDir), "certs", "ca.crt"),
		"certs/ca.key": filepath.Join(filepath.Dir(cfg.DataDir), "certs", "ca.key"),
	}
	for k, v := range backup.CollectGeneratedImages(cfg.DataDir) {
		extra[k] = v
	}
	if *includeEnv && *envFile != "" {
		extra["config/.env"] = *envFile
	}
	data, defaultName, err := backup.ExportBundle(context.Background(), store, *pass, extra)
	if err != nil {
		log.Fatalf("export failed: %v", err)
	}
	target := *outFile
	if target == "" {
		target = defaultName
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		log.Fatalf("write backup file: %v", err)
	}
	fmt.Printf("Backup exported successfully: %s (%d bytes)\n", target, len(data))
}

func runRestore(args []string) {
	fs := flag.NewFlagSet("restore", flag.ExitOnError)
	inFile := fs.String("in", "", "input .fabak or .tar.gz backup file")
	pass := fs.String("passphrase", "", "decryption passphrase (required for .fabak)")
	targetDir := fs.String("target", ".", "target root directory to restore data/, certs/, config/ into")
	_ = fs.Parse(args)

	if *inFile == "" {
		log.Fatalf("-in backup file path is required")
	}
	raw, err := os.ReadFile(*inFile)
	if err != nil {
		log.Fatalf("read backup file: %v", err)
	}
	manifest, err := backup.RestoreBundle(raw, *pass, *targetDir)
	if err != nil {
		log.Fatalf("restore failed: %v", err)
	}
	fmt.Printf("Backup restored into %s (exported_at=%v, files=%v)\n", *targetDir, manifest.ExportedAt, manifest.Files)
}

func runResetPassword(args []string) {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	envFile := fs.String("env", "", "optional path to .env file")
	username := fs.String("user", "admin", "admin username")
	newPass := fs.String("password", "", "new password (leave empty to auto-generate)")
	_ = fs.Parse(args)

	cfg, err := config.Load(*envFile)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	store, err := db.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer store.Close()

	pass := *newPass
	if pass == "" {
		pass = "FA-" + db.NewInviteToken() + "-" + db.NewInviteToken()[:4]
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}
	res, err := store.SQL.ExecContext(context.Background(),
		`UPDATE users SET password_hash = ?, totp_enabled = 0, totp_secret = '' WHERE username = ? AND role = 'admin'`,
		hash, *username,
	)
	if err != nil {
		log.Fatalf("reset password failed: %v", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		log.Fatalf("admin user %q not found in %s", *username, store.DBPath)
	}
	fmt.Println("============================================================")
	fmt.Printf("  管理员 %s 密码已重置（同时已清除 2FA 绑定）\n", *username)
	fmt.Printf("  新密码 : %s\n", pass)
	fmt.Println("============================================================")
}
