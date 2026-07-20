package tunnelagent

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/danielpaulus/go-ios/ios/tunnel"
)

const defaultPort = 28100

// Config 內嵌 go-ios tunnel agent 的設定。
type Config struct {
	Host           string
	Port           int
	PairRecordPath string
	Userspace      bool
}

// AgentURL 回傳 tunnel agent 的 base URL。
func (c Config) AgentURL() string {
	host := c.Host
	if host == "" {
		host = ios.HttpApiHost()
	}
	port := c.Port
	if port == 0 {
		port = defaultPort
	}
	return fmt.Sprintf("http://%s", net.JoinHostPort(host, strconv.Itoa(port)))
}

// Agent 在 iosgogo 程序內執行 go-ios tunnel HTTP API。
type Agent struct {
	cancel context.CancelFunc
	cfg    Config
}

// Start 在目前程序啟動 tunnel agent（userspace 模式，不需 sudo）。
func Start(parent context.Context, cfg Config) (*Agent, error) {
	if cfg.Host == "" {
		cfg.Host = ios.HttpApiHost()
	}
	if cfg.Port == 0 {
		cfg.Port = defaultPort
	}
	if cfg.PairRecordPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		cfg.PairRecordPath = filepath.Join(home, "Library", "Application Support", "iosgogo", "pair-records")
	}
	if err := os.MkdirAll(cfg.PairRecordPath, 0o755); err != nil {
		return nil, fmt.Errorf("建立 pair-record 目錄失敗: %w", err)
	}

	pm, err := tunnel.NewPairRecordManager(cfg.PairRecordPath)
	if err != nil {
		return nil, fmt.Errorf("pair record manager 失敗: %w", err)
	}

	ctx, cancel := context.WithCancel(parent)
	tm := tunnel.NewTunnelManagerForDevice(pm, cfg.Userspace, "", cfg.Port)

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := tm.UpdateTunnels(ctx); err != nil {
					log.Printf("[tunnel] 更新 tunnel 失敗: %v", err)
				}
			}
		}
	}()

	go func() {
		addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
		log.Printf("[tunnel] 監聽 %s（userspace=%v）", addr, cfg.Userspace)
		if err := tunnel.ServeTunnelInfo(tm, cfg.Host, cfg.Port); err != nil {
			log.Printf("[tunnel] HTTP 伺服器結束: %v", err)
		}
	}()

	if err := waitHealth(cfg.Host, cfg.Port, 30*time.Second); err != nil {
		cancel()
		return nil, err
	}

	return &Agent{cancel: cancel, cfg: cfg}, nil
}

func (a *Agent) Stop() {
	if a != nil && a.cancel != nil {
		a.cancel()
	}
}

func waitHealth(host string, port int, timeout time.Duration) error {
	url := fmt.Sprintf("http://%s/health", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 2 * time.Second}
	for time.Now().Before(deadline) {
		resp, err := client.Get(url)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("tunnel agent 未就緒: %s", url)
}
