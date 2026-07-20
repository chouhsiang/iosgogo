package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/hchou/iosgogo/internal/server"
	"github.com/hchou/iosgogo/internal/tunnelagent"
)

func main() {
	tunnelAgentURL := envOr("IOSGOGO_TUNNEL_AGENT", "http://127.0.0.1:28100")
	cfg := server.Config{
		ListenAddr:  envOr("IOSGOGO_LISTEN", "127.0.0.1:8964"),
		TunnelAgent: tunnelAgentURL,
		IOSBin:      envOr("IOSGOGO_IOS_BIN", "ios"),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	tunnelCfg := tunnelagent.Config{Userspace: true}
	if host, port, ok := parseAgentURL(tunnelAgentURL); ok {
		tunnelCfg.Host = host
		tunnelCfg.Port = port
	}
	agent, err := tunnelagent.Start(ctx, tunnelCfg)
	if err != nil {
		log.Fatalf("無法啟動 tunnel agent: %v", err)
	}
	defer agent.Stop()

	srv := server.New(cfg)
	httpServer := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: srv.Handler(),
	}

	go func() {
		log.Printf("iosgogo API 監聽 %s（tunnel: %s, ios: %s）", cfg.ListenAddr, cfg.TunnelAgent, cfg.IOSBin)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 伺服器錯誤: %v", err)
		}
	}()

	<-ctx.Done()

	log.Println("正在關閉 iosgogo…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown()
	_ = httpServer.Shutdown(shutdownCtx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseAgentURL(raw string) (host string, port int, ok bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", 0, false
	}
	h, p, err := net.SplitHostPort(u.Host)
	if err != nil {
		return u.Hostname(), 0, false
	}
	portNum, err := strconv.Atoi(p)
	if err != nil {
		return "", 0, false
	}
	return h, portNum, true
}
