package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/hchou/iosgogo/internal/device"
	"github.com/hchou/iosgogo/internal/ioscmd"
	"github.com/hchou/iosgogo/internal/tunnel"
)

type Config struct {
	ListenAddr  string
	TunnelAgent string
	IOSBin      string
}

type locationState struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
	Set bool    `json:"set"`
}

type locationSetRequest struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	RSDHost *string `json:"rsd_host"`
	RSDPort *int    `json:"rsd_port"`
}

type routeStartRequest struct {
	GPX     string  `json:"gpx"`
	RSDHost *string `json:"rsd_host"`
	RSDPort *int    `json:"rsd_port"`
}

type errorResponse struct {
	Detail string `json:"detail"`
}

// Server 提供與 ios-fake-gps Python 後端相同的 HTTP API。
type Server struct {
	cfg    Config
	tunnel *tunnel.Client
	runner *ioscmd.Runner

	mu       sync.RWMutex
	location locationState
}

func New(cfg Config) *Server {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8964"
	}
	if cfg.TunnelAgent == "" {
		cfg.TunnelAgent = "http://127.0.0.1:28100"
	}
	cfg.TunnelAgent = strings.TrimRight(cfg.TunnelAgent, "/")

	return &Server{
		cfg:    cfg,
		tunnel: tunnel.NewClient(cfg.TunnelAgent),
		runner: ioscmd.NewRunner(cfg.IOSBin),
		location: locationState{
			Lat: 40.720638,
			Lng: -74.000816,
			Set: false,
		},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.withCORS(s.handleHealth))
	mux.HandleFunc("/api/tunneld", s.withCORS(s.handleTunneld))
	mux.HandleFunc("/api/location", s.withCORS(s.handleLocation))
	mux.HandleFunc("/api/route/start", s.withCORS(s.handleRouteStart))
	mux.HandleFunc("/api/route/stop", s.withCORS(s.handleRouteStop))
	return mux
}

func (s *Server) Shutdown() {
	s.runner.Shutdown()
}

func (s *Server) withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleTunneld(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	data, err := s.tunnel.ListTunnels()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Detail: "無法取得 tunnel agent: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleLocation(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.RLock()
		loc := s.location
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, loc)
	case http.MethodPost:
		s.postLocation(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) postLocation(w http.ResponseWriter, r *http.Request) {
	var body locationSetRequest
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Detail: err.Error()})
		return
	}
	if body.RSDHost == nil || body.RSDPort == nil || *body.RSDHost == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Detail: "請從前端選擇設備"})
		return
	}

	dev, err := s.resolveDevice(*body.RSDHost, *body.RSDPort)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Detail: err.Error()})
		return
	}

	if err := s.runner.StartLocation(dev, body.Lat, body.Lng); err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Detail: err.Error()})
		return
	}

	s.mu.Lock()
	s.location = locationState{Lat: body.Lat, Lng: body.Lng, Set: true}
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":  true,
		"lat": body.Lat,
		"lng": body.Lng,
	})
}

func (s *Server) handleRouteStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var body routeStartRequest
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Detail: err.Error()})
		return
	}

	raw := strings.TrimSpace(body.GPX)
	if raw == "" || !strings.Contains(raw, "<trkpt") {
		writeJSON(w, http.StatusBadRequest, errorResponse{Detail: "GPX 內容無效或缺少軌跡點"})
		return
	}
	if len(raw) > 20*1024*1024 {
		writeJSON(w, http.StatusBadRequest, errorResponse{Detail: "GPX 超過大小上限"})
		return
	}

	s.runner.StopRoute()

	rsdHost := ""
	rsdPort := 0
	if body.RSDHost != nil && body.RSDPort != nil && *body.RSDHost != "" {
		rsdHost = *body.RSDHost
		rsdPort = *body.RSDPort
	} else {
		host, port, err := s.tunnel.FirstRSD()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, errorResponse{Detail: "無法從 tunnel agent 取得 RSD: " + err.Error()})
			return
		}
		rsdHost, rsdPort = host, port
	}

	tmp, err := os.CreateTemp("", "iosgogo-route-*.gpx")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorResponse{Detail: err.Error()})
		return
	}
	gpxPath := tmp.Name()
	if _, err := tmp.WriteString(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(gpxPath)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Detail: err.Error()})
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(gpxPath)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Detail: err.Error()})
		return
	}

	dev, err := s.resolveDevice(rsdHost, rsdPort)
	if err != nil {
		_ = os.Remove(gpxPath)
		writeJSON(w, http.StatusBadGateway, errorResponse{Detail: err.Error()})
		return
	}

	if err := s.runner.StartRoute(dev, gpxPath); err != nil {
		_ = os.Remove(gpxPath)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Detail: err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRouteStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	s.runner.StopRoute()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func decodeJSON(r *http.Request, dst interface{}) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 25*1024*1024))
	if err != nil {
		return fmt.Errorf("讀取請求失敗")
	}
	if len(body) == 0 {
		return fmt.Errorf("請求內容為空")
	}
	return json.Unmarshal(body, dst)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func methodNotAllowed(w http.ResponseWriter) {
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func (s *Server) resolveDevice(rsdHost string, rsdPort int) (ios.DeviceEntry, error) {
	info, err := s.tunnel.FindByRSD(rsdHost, rsdPort)
	if err != nil {
		return ios.DeviceEntry{}, err
	}
	return device.FromRSD(info.Udid, info.Address, info.RsdPort, info.UserspaceTUN, info.UserspaceTUNPort)
}
