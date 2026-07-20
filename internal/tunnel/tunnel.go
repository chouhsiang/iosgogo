package tunnel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// AgentTunnel 是 go-ios tunnel agent（GET /tunnels）回傳的單一 tunnel。
type AgentTunnel struct {
	Address          string `json:"address"`
	RsdPort          int    `json:"rsdPort"`
	Udid             string `json:"udid"`
	UserspaceTUN     bool   `json:"userspaceTun"`
	UserspaceTUNPort int    `json:"userspaceTunPort"`
}

// TunneldEntry 對應 pymobiledevice3 tunneld 格式，供前端 app.js 解析。
type TunneldEntry struct {
	TunnelAddress string `json:"tunnel-address"`
	TunnelPort    int    `json:"tunnel-port"`
	Interface     string `json:"interface,omitempty"`
}

// Client 向 go-ios tunnel agent 查詢裝置 tunnel 資訊。
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: baseURL,
		HTTP: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (c *Client) ListTunnels() (map[string][]TunneldEntry, error) {
	url := c.BaseURL + "/tunnels"
	resp, err := c.HTTP.Get(url)
	if err != nil {
		return nil, fmt.Errorf("無法連線 tunnel agent (%s): %w", url, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("讀取 tunnel agent 回應失敗: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tunnel agent 回傳 %d: %s", resp.StatusCode, string(body))
	}

	var tunnels []AgentTunnel
	if err := json.Unmarshal(body, &tunnels); err != nil {
		return nil, fmt.Errorf("解析 tunnel agent JSON 失敗: %w", err)
	}

	out := make(map[string][]TunneldEntry)
	for _, t := range tunnels {
		if t.Udid == "" || t.Address == "" || t.RsdPort == 0 {
			continue
		}
		iface := ""
		if t.UserspaceTUN {
			iface = "userspace"
		}
		out[t.Udid] = append(out[t.Udid], TunneldEntry{
			TunnelAddress: t.Address,
			TunnelPort:    t.RsdPort,
			Interface:     iface,
		})
	}
	return out, nil
}

// FindByRSD 依 RSD 位址查找完整 tunnel 資訊。
func (c *Client) FindByRSD(host string, port int) (AgentTunnel, error) {
	url := c.BaseURL + "/tunnels"
	resp, err := c.HTTP.Get(url)
	if err != nil {
		return AgentTunnel{}, fmt.Errorf("無法連線 tunnel agent: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return AgentTunnel{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return AgentTunnel{}, fmt.Errorf("tunnel agent 回傳 %d", resp.StatusCode)
	}

	var tunnels []AgentTunnel
	if err := json.Unmarshal(body, &tunnels); err != nil {
		return AgentTunnel{}, err
	}
	for _, t := range tunnels {
		if t.Address == host && t.RsdPort == port {
			return t, nil
		}
	}
	return AgentTunnel{}, fmt.Errorf("找不到 tunnel %s:%d", host, port)
}

// FirstRSD 取 tunnel agent 回傳的第一筆 RSD 位址。
func (c *Client) FirstRSD() (host string, port int, err error) {
	url := c.BaseURL + "/tunnels"
	resp, err := c.HTTP.Get(url)
	if err != nil {
		return "", 0, fmt.Errorf("無法連線 tunnel agent: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, fmt.Errorf("讀取 tunnel agent 回應失敗: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("tunnel agent 回傳 %d: %s", resp.StatusCode, string(body))
	}

	var tunnels []AgentTunnel
	if err := json.Unmarshal(body, &tunnels); err != nil {
		return "", 0, fmt.Errorf("解析 tunnel agent JSON 失敗: %w", err)
	}
	if len(tunnels) == 0 {
		return "", 0, fmt.Errorf("tunnel agent 尚未找到裝置")
	}
	t := tunnels[0]
	if t.Address == "" || t.RsdPort == 0 {
		return "", 0, fmt.Errorf("tunnel 缺少位址或連接埠")
	}
	return t.Address, t.RsdPort, nil
}
