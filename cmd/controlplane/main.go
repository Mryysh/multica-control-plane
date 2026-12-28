package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mryysh/multica-control-plane/internal/api"
	"github.com/mryysh/multica-control-plane/internal/appdb"
	"github.com/mryysh/multica-control-plane/internal/applog"
	"github.com/mryysh/multica-control-plane/internal/config"
	"github.com/mryysh/multica-control-plane/internal/oidc"
	"github.com/mryysh/multica-control-plane/internal/store"
)

//go:embed all:web
var webFS embed.FS

func main() {
	cfg, err := config.Load()
	logger := applog.New(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)
	if err != nil {
		logger.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("process starting",
		"listen", cfg.ListenAddr,
		"demo", cfg.DemoMode,
		"env", cfg.AppEnv,
		"auth", cfg.AuthEnabled(),
		"oidc", cfg.OIDC.Enabled(),
		"session_ttl_hours", int(cfg.SessionTTL.Hours()),
	)
	if cfg.AuthEnabled() && !cfg.SessionSecretExplicit {
		logger.Warn("SESSION_SECRET 未设置：会话密钥由登录配置派生，重启或修改登录配置会让已登录会话失效；生产环境必须设置固定密钥")
	}

	var data store.Store
	var appStore appdb.Store
	if cfg.DemoMode {
		logger.Info("using demo data", "component", "store")
		data = store.DemoStore{}
		appStore = appdb.NewMemory()
	} else {
		pg, err := store.OpenPostgres(ctx, cfg.DatabaseURL, cfg.ReadOnlySession)
		if err != nil {
			logger.Error("connect Multica Postgres failed", "component", "store", "err", err, "target", applog.DSNTarget(cfg.DatabaseURL))
			os.Exit(1)
		}
		defer pg.Close()
		data = pg
		logger.Info("connected to Multica Postgres", "component", "store", "target", applog.DSNTarget(cfg.DatabaseURL))

		appPG, err := appdb.Open(ctx, cfg.AppDatabaseURL)
		if err != nil {
			logger.Error("connect control database failed", "component", "appdb", "err", err, "target", applog.DSNTarget(cfg.AppDatabaseURL))
			os.Exit(1)
		}
		defer appPG.Close()
		appStore = appPG
		logger.Info("connected to control database", "component", "appdb", "target", applog.DSNTarget(cfg.AppDatabaseURL))
	}

	apiSrv := &api.Server{
		Store:         data,
		App:           appStore,
		Token:         cfg.DashboardToken,
		Admins:        cfg.AdminAccounts,
		AdminEmails:   cfg.AdminEmails,
		SessionTTL:    cfg.SessionTTL,
		Secret:        cfg.SessionSecret,
		Demo:          cfg.DemoMode,
		Log:           logger,
		OIDC:          oidc.New(oidc.Config{Issuer: cfg.OIDC.Issuer, ClientID: cfg.OIDC.ClientID, ClientSecret: cfg.OIDC.ClientSecret, RedirectURI: cfg.OIDC.RedirectURI}),
		OIDCAllowed:   cfg.OIDC.EnvAllowedEmails(),
		MulticaAPIURL: cfg.MulticaAPIURL,
	}
	priceCount, priceOK := apiSrv.LoadPriceOverlay(ctx)

	mux := http.NewServeMux()
	mux.Handle("/api/", apiSrv.Handler())
	mux.HandleFunc("POST /login", apiSrv.Login)
	mux.HandleFunc("POST /logout", apiSrv.Logout)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := apiSrv.Store.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("/", staticHandler())

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           applog.HTTP(logger, mux),
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		logger.Error("http server failed", "err", listenHint(cfg.ListenAddr, err))
		os.Exit(1)
	}
	printReady(os.Stderr, cfg, priceCount, priceOK, logger)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "err", err)
			os.Exit(1)
		}
	}()

	if !cfg.DemoMode {
		go runDaemonVersionCollector(ctx, apiSrv, logger)
	}

	<-ctx.Done()
	logger.Info("shutdown signal received")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
		os.Exit(1)
	}
	logger.Info("http server stopped")
}

func runDaemonVersionCollector(ctx context.Context, apiSrv *api.Server, logger *slog.Logger) {
	collect := func() {
		n, err := apiSrv.CollectDaemonVersions(ctx)
		if err != nil {
			logger.Warn("collect daemon versions failed", "component", "daemon_versions", "err", err)
			return
		}
		logger.Info("collected daemon versions", "component", "daemon_versions", "runtimes", n)
	}
	collect()
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			collect()
		}
	}
}

func publicURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func authSummary(cfg config.Config) string {
	if !cfg.AuthEnabled() {
		return "未开启，打开即可进入"
	}
	var parts []string
	if len(cfg.AdminAccounts) > 0 {
		parts = append(parts, "账号密码")
	}
	if cfg.DashboardToken != "" {
		parts = append(parts, "访问令牌")
	}
	if cfg.OIDC.Enabled() {
		parts = append(parts, "OIDC")
	}
	return strings.Join(parts, "、")
}

func dataSummary(cfg config.Config) string {
	if cfg.DemoMode {
		return "演示数据，不连 Multica"
	}
	if cfg.ReadOnlySession {
		return "Multica 库只读 · 控制面库可写"
	}
	return "Multica 库会话可写 · 控制面库可写"
}

func printReady(w io.Writer, cfg config.Config, prices int, priceOK bool, logger *slog.Logger) {
	page := publicURL(cfg.ListenAddr)
	logger.Info("listening", "addr", cfg.ListenAddr, "url", page, "api", page+"/api", "health", page+"/api/health")
	if strings.EqualFold(cfg.LogFormat, "json") {
		return
	}
	fmt.Fprintf(w, "\n  Multica Control Plane\n\n    页面    %s\n    接口    %s/api\n    探活    %s/api/health\n    数据    %s\n    登录    %s\n    价目    %s\n\n",
		page, page, page, dataSummary(cfg), authSummary(cfg), priceSummary(prices, priceOK))
}

func priceSummary(n int, ok bool) string {
	if !ok {
		return "未能从控制面库载入"
	}
	return fmt.Sprintf("已载入 %d 条", n)
}

func listenHint(addr string, err error) error {
	if err == nil || !strings.Contains(err.Error(), "address already in use") {
		return err
	}
	port := strings.TrimPrefix(addr, ":")
	return fmt.Errorf("%w\n端口 %s 已被占用，不是编译失败。结束占用后重试 make run，或 LISTEN_ADDR=:8091 make run。", err, port)
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		slog.Error("embed web assets", "err", err)
		os.Exit(1)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, statErr := fs.Stat(sub, "index.html"); statErr != nil {
			if r.URL.Path == "/" || r.URL.Path == "/index.html" {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				_, _ = w.Write([]byte("Multica Control Plane API is running. Run make web to build the frontend.\n"))
				return
			}
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/" {
			if _, err := fs.Stat(sub, strings.TrimPrefix(r.URL.Path, "/")); err != nil {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
		}
		fileServer.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
