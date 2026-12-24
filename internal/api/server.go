// Package api exposes the router data as a JSON REST API and serves the
// embedded single-page web dashboard.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"indihome-router-api/internal/huawei"
	"indihome-router-api/internal/web"
)

// Backend is the subset of the Huawei client used by the HTTP API. The demo
// backend implements the same interface so the UI can be previewed without a
// router.
type Backend interface {
	Device(context.Context) (*huawei.DeviceInfo, error)
	Optical(context.Context) (*huawei.OpticalInfo, error)
	WAN(context.Context) ([]huawei.WANConnection, error)
	Clients(context.Context) ([]huawei.Client, error)
	WiFi(context.Context) (*huawei.WiFiInfo, error)
	ONT(context.Context) (*huawei.ONTState, error)
	MacFilter(context.Context) (*huawei.MacFilter, error)
	SetMacFilterToken(context.Context, bool, string, string) error
	AddMacFilterEntry(context.Context, string, string, string) error
	RemoveMacFilterEntry(context.Context, string, string) error
	Raw(context.Context, string) ([]byte, error)
	Login(context.Context, string, string) error
	Logout()
	AuthStatus() huawei.AuthStatus
}

type Server struct {
	backend   Backend
	routerURL string
	demo      bool
	logger    *log.Logger
	mux       *http.ServeMux
	history   *historyStore
	apiKey    string
}

// New creates the HTTP server. routerURL is only used for display in the UI.
func New(backend Backend, routerURL string, demo bool) *Server {
	s := &Server{
		backend:   backend,
		routerURL: routerURL,
		demo:      demo,
		logger:    log.Default(),
		mux:       http.NewServeMux(),
		history:   newHistoryStore("router-history.json", "router-notifications.json"),
		apiKey:    os.Getenv("API_KEY"),
	}
	s.routes()
	// Collect snapshots periodically for history and notifications.
	go func() {
		time.Sleep(1 * time.Second)
		s.collectSnapshot()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			s.collectSnapshot()
		}
	}()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleHealth,
	}))
	s.mux.HandleFunc("/api/v1/session", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleSession,
	}))
	s.mux.HandleFunc("/api/v1/login", s.dispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.handleLogin,
	}))
	s.mux.HandleFunc("/api/v1/logout", s.dispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.handleLogout,
	}))
	s.mux.HandleFunc("/api/v1/status", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleStatus,
	}))
	s.mux.HandleFunc("/api/v1/device", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleDevice,
	}))
	s.mux.HandleFunc("/api/v1/optical", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleOptical,
	}))
	s.mux.HandleFunc("/api/v1/wan", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleWAN,
	}))
	s.mux.HandleFunc("/api/v1/clients", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleClients,
	}))
	s.mux.HandleFunc("/api/v1/devices", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleClients,
	}))
	s.mux.HandleFunc("/api/v1/wifi", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleWiFi,
	}))
	s.mux.HandleFunc("/api/v1/ont", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleONT,
	}))
	s.mux.HandleFunc("/api/v1/macfilter", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleMacFilter,
		http.MethodPut: s.handleMacFilterUpdate,
	}))
	s.mux.HandleFunc("/api/v1/macfilter/entries/delete", s.dispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.handleEntryDelete,
	}))
	s.mux.HandleFunc("/api/v1/devices/block", s.dispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.handleBlock,
	}))
	s.mux.HandleFunc("/api/v1/devices/allow", s.dispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.handleAllow,
	}))
	s.mux.HandleFunc("/api/v1/raw", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleRaw,
	}))
	s.mux.HandleFunc("/api/v1/history", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleHistory,
	}))
	s.mux.HandleFunc("/api/v1/router/ping", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleRouterPing,
	}))
	s.mux.HandleFunc("/api/v1/devices/new", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleNewDevices,
	}))
	s.mux.HandleFunc("/api/v1/alerts", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleAlerts,
	}))
	s.mux.HandleFunc("/api/v1/export", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet: s.handleExport,
	}))
	s.mux.HandleFunc("/api/v1/notifications", s.dispatch(map[string]http.HandlerFunc{
		http.MethodGet:  s.handleNotificationsGet,
		http.MethodPut:  s.handleNotificationsPut,
	}))
	s.mux.HandleFunc("/api/v1/notifications/test", s.dispatch(map[string]http.HandlerFunc{
		http.MethodPost: s.handleNotificationsTest,
	}))
	s.mux.HandleFunc("/", s.handleStatic)
}

// Handler returns the root HTTP handler with request logging.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if s.apiKey != "" && strings.HasPrefix(r.URL.Path, "/api/") {
			key := strings.TrimSpace(r.Header.Get("X-API-Key"))
			if key == "" {
				if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
					key = strings.TrimSpace(auth[len("Bearer "):])
				}
			}
			if key != s.apiKey {
				writeError(w, http.StatusUnauthorized, "API key tidak valid atau tidak ada.", "invalid_api_key")
				return
			}
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		s.mux.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" {
			s.logger.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func (s *Server) dispatch(handlers map[string]http.HandlerFunc) http.HandlerFunc {
	methods := make([]string, 0, len(handlers))
	for m := range handlers {
		methods = append(methods, m)
	}
	sort.Strings(methods)
	allow := strings.Join(methods, ", ")
	return func(w http.ResponseWriter, r *http.Request) {
		h, ok := handlers[r.Method]
		if !ok {
			w.Header().Set("Allow", allow)
			writeError(w, http.StatusMethodNotAllowed, "metode tidak didukung", "method_not_allowed")
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg, code string) {
	body := map[string]any{"error": msg}
	if code != "" {
		body["code"] = code
	}
	writeJSON(w, status, body)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid: "+err.Error(), "bad_request")
		return false
	}
	return true
}

// respondErr maps backend errors to HTTP responses.
func respondErr(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var le *huawei.LoginError
	if errors.As(err, &le) {
		if le.Cooldown {
			w.Header().Set("Retry-After", strconv.Itoa(le.RetryAfterSeconds))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":               le.Error(),
				"code":                "login_cooldown",
				"retry_after_seconds": le.RetryAfterSeconds,
			})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": le.Error(),
			"code":  "login_failed",
		})
		return
	}
	if errors.Is(err, huawei.ErrNotAuthenticated) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": "Belum login ke router atau sesi sudah habis. Silakan login kembali.",
			"code":  "not_authenticated",
		})
		return
	}
	var he *huawei.HTTPError
	if errors.As(err, &he) {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":         he.Error(),
			"code":          "router_http_error",
			"router_status": he.Status,
		})
		return
	}
	writeJSON(w, http.StatusBadGateway, map[string]any{
		"error": err.Error(),
		"code":  "upstream_error",
	})
}

func requestContext(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}

// ---------------------------------------------------------------------------
// Session
// ---------------------------------------------------------------------------

type sessionResponse struct {
	RouterURL  string `json:"router_url"`
	Demo       bool   `json:"demo"`
	Configured bool   `json:"configured"`
	huawei.AuthStatus
}

func (s *Server) sessionPayload() sessionResponse {
	st := s.backend.AuthStatus()
	return sessionResponse{
		RouterURL:  s.routerURL,
		Demo:       s.demo,
		Configured: st.HasCredentials || st.Authenticated,
		AuthStatus: st,
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"demo":   s.demo,
		"time":   time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.sessionPayload())
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		writeError(w, http.StatusBadRequest, "username wajib diisi", "invalid_request")
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "password wajib diisi", "invalid_request")
		return
	}
	ctx, cancel := requestContext(r, 25*time.Second)
	defer cancel()

	if err := s.backend.Login(ctx, req.Username, huawei.PasswordB64(req.Password)); err != nil {
		var le *huawei.LoginError
		if errors.As(err, &le) {
			if le.Cooldown {
				w.Header().Set("Retry-After", strconv.Itoa(le.RetryAfterSeconds))
				writeJSON(w, http.StatusTooManyRequests, map[string]any{
					"error":               le.Error(),
					"code":                "login_cooldown",
					"retry_after_seconds": le.RetryAfterSeconds,
				})
				return
			}
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": le.Error(),
				"code":  "login_failed",
			})
			return
		}
		if errors.Is(err, huawei.ErrNotAuthenticated) {
			writeError(w, http.StatusUnauthorized, "Login gagal: kredensial tidak diterima router.", "login_failed")
			return
		}
		writeError(w, http.StatusBadGateway, err.Error(), "upstream_error")
		return
	}
	writeJSON(w, http.StatusOK, s.sessionPayload())
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.backend.Logout()
	writeJSON(w, http.StatusOK, s.sessionPayload())
}

// ---------------------------------------------------------------------------
// Read endpoints
// ---------------------------------------------------------------------------

type Snapshot struct {
	SampledAt string                 `json:"sampled_at"`
	Device    *huawei.DeviceInfo     `json:"device,omitempty"`
	Optical   *huawei.OpticalInfo    `json:"optical,omitempty"`
	WAN       []huawei.WANConnection `json:"wan,omitempty"`
	Clients   []huawei.Client        `json:"clients,omitempty"`
	WiFi      *huawei.WiFiInfo       `json:"wifi,omitempty"`
	ONT       *huawei.ONTState       `json:"ont,omitempty"`
	MacFilter *huawei.MacFilter      `json:"macfilter,omitempty"`
	Errors    map[string]string      `json:"errors,omitempty"`
}

func applyFilterState(clients []huawei.Client, mf *huawei.MacFilter) {
	if mf == nil {
		return
	}
	in := make(map[string]bool, len(mf.Entries))
	for _, e := range mf.Entries {
		in[huawei.NormalizeMAC(e.MAC)] = true
	}
	for i := range clients {
		key := huawei.NormalizeMAC(clients[i].MAC)
		if key == "" {
			clients[i].InFilter = false
			clients[i].Blocked = false
			continue
		}
		clients[i].InFilter = in[key]
		if mf.Mode == "whitelist" {
			clients[i].Blocked = mf.Enabled && !in[key]
		} else {
			clients[i].Blocked = in[key]
		}
	}
}

func (s *Server) buildSnapshot(ctx context.Context) (*Snapshot, error) {
	snap := &Snapshot{
		SampledAt: time.Now().Format(time.RFC3339),
		Errors:    map[string]string{},
	}
	note := func(name string, err error) bool {
		if err == nil {
			return true
		}
		if huawei.IsAuthError(err) {
			return false
		}
		snap.Errors[name] = err.Error()
		return true
	}

	if mf, err := s.backend.MacFilter(ctx); err == nil {
		snap.MacFilter = mf
	} else if !note("macfilter", err) {
		return nil, err
	}
	if v, err := s.backend.Device(ctx); err == nil {
		snap.Device = v
	} else if !note("device", err) {
		return nil, err
	}
	if v, err := s.backend.Optical(ctx); err == nil {
		snap.Optical = v
	} else if !note("optical", err) {
		return nil, err
	}
	if v, err := s.backend.WAN(ctx); err == nil {
		snap.WAN = v
	} else if !note("wan", err) {
		return nil, err
	}
	if v, err := s.backend.Clients(ctx); err == nil {
		applyFilterState(v, snap.MacFilter)
		snap.Clients = v
	} else if !note("clients", err) {
		return nil, err
	}
	if v, err := s.backend.WiFi(ctx); err == nil {
		snap.WiFi = v
	} else if !note("wifi", err) {
		return nil, err
	}
	if v, err := s.backend.ONT(ctx); err == nil {
		snap.ONT = v
	} else if !note("ont", err) {
		return nil, err
	}
	if len(snap.Errors) == 0 {
		snap.Errors = nil
	}
	return snap, nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 60*time.Second)
	defer cancel()
	snap, err := s.buildSnapshot(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) collectSnapshot() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	snap, err := s.buildSnapshot(ctx)
	if err != nil || snap == nil {
		return
	}
	newDevices := s.history.Add(snap)
	s.dispatchNotifications(newDevices, snap)
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 20*time.Second)
	defer cancel()
	v, err := s.backend.Device(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleOptical(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 20*time.Second)
	defer cancel()
	v, err := s.backend.Optical(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleWAN(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 25*time.Second)
	defer cancel()
	v, err := s.backend.WAN(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": v, "count": len(v)})
}

func (s *Server) handleClients(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 25*time.Second)
	defer cancel()
	clients, err := s.backend.Clients(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	if mf, merr := s.backend.MacFilter(ctx); merr == nil {
		applyFilterState(clients, mf)
	}
	writeJSON(w, http.StatusOK, map[string]any{"clients": clients, "count": len(clients)})
}

func (s *Server) handleWiFi(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 25*time.Second)
	defer cancel()
	v, err := s.backend.WiFi(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleONT(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 20*time.Second)
	defer cancel()
	v, err := s.backend.ONT(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleMacFilter(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestContext(r, 20*time.Second)
	defer cancel()
	mf, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mf)
}

func (s *Server) handleRaw(w http.ResponseWriter, r *http.Request) {
	rawPath := r.URL.Query().Get("path")
	if !validRawPath(rawPath) {
		writeError(w, http.StatusBadRequest, "parameter path tidak valid (gunakan path /html/... atau /CustomApp/... tanpa '..')", "invalid_path")
		return
	}
	ctx, cancel := requestContext(r, 20*time.Second)
	defer cancel()
	body, err := s.backend.Raw(ctx, rawPath)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  rawPath,
		"bytes": len(body),
		"body":  string(body),
	})
}

func validRawPath(p string) bool {
	if p == "" || len(p) > 512 {
		return false
	}
	if !strings.HasPrefix(p, "/html/") && !strings.HasPrefix(p, "/CustomApp/") {
		return false
	}
	if strings.Contains(p, "..") || strings.Contains(p, "//") || strings.Contains(p, "\\") || strings.Contains(p, "://") {
		return false
	}
	for _, c := range p {
		if c <= 0x20 || c == 0x7f || c == '#' || c == '@' {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// MAC filter mutations
// ---------------------------------------------------------------------------

func normDomain(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func findEntryByMAC(mf *huawei.MacFilter, mac string) *huawei.MacFilterEntry {
	want := huawei.NormalizeMAC(mac)
	for i := range mf.Entries {
		if huawei.NormalizeMAC(mf.Entries[i].MAC) == want {
			return &mf.Entries[i]
		}
	}
	return nil
}

func findEntryByDomain(mf *huawei.MacFilter, domain string) *huawei.MacFilterEntry {
	want := normDomain(domain)
	for i := range mf.Entries {
		if normDomain(mf.Entries[i].Domain) == want {
			return &mf.Entries[i]
		}
	}
	return nil
}

type macFilterUpdateRequest struct {
	Enabled *bool  `json:"enabled"`
	Mode    string `json:"mode"`
	Confirm bool   `json:"confirm"`
}

func (s *Server) handleMacFilterUpdate(w http.ResponseWriter, r *http.Request) {
	var req macFilterUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "" && mode != "blacklist" && mode != "whitelist" {
		writeError(w, http.StatusBadRequest, "mode harus \"blacklist\" atau \"whitelist\"", "invalid_mode")
		return
	}
	if req.Enabled == nil && mode == "" {
		writeError(w, http.StatusBadRequest, "sertakan field enabled dan/atau mode", "invalid_request")
		return
	}
	ctx, cancel := requestContext(r, 25*time.Second)
	defer cancel()

	cur, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	enabled := cur.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	newMode := cur.Mode
	if mode != "" {
		newMode = mode
	}
	alreadyWhitelistOn := cur.Enabled && cur.Mode == "whitelist"
	if enabled && newMode == "whitelist" && !alreadyWhitelistOn && !req.Confirm {
		writeError(w, http.StatusConflict,
			"Mengaktifkan mode whitelist akan memblokir semua perangkat yang tidak ada di daftar. Kirim ulang dengan confirm=true bila yakin.",
			"confirmation_required")
		return
	}
	if enabled == cur.Enabled && newMode == cur.Mode {
		writeJSON(w, http.StatusOK, cur)
		return
	}
	if err := s.backend.SetMacFilterToken(ctx, enabled, newMode, cur.Token); err != nil {
		respondErr(w, err)
		return
	}
	updated, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	if updated.Enabled != enabled || updated.Mode != newMode {
		writeError(w, http.StatusBadGateway, "Router tidak menerapkan perubahan pengaturan MAC filter. Cek halaman MAC filter di UI router.", "not_applied")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

type entryDeleteRequest struct {
	Domain string `json:"domain"`
}

func (s *Server) handleEntryDelete(w http.ResponseWriter, r *http.Request) {
	var req entryDeleteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Domain = strings.TrimSpace(req.Domain)
	if req.Domain == "" {
		writeError(w, http.StatusBadRequest, "domain entri wajib diisi", "invalid_request")
		return
	}
	ctx, cancel := requestContext(r, 25*time.Second)
	defer cancel()

	mf, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	entry := findEntryByDomain(mf, req.Domain)
	if entry == nil {
		writeJSON(w, http.StatusOK, map[string]any{"removed": false, "filter": mf})
		return
	}
	if err := s.backend.RemoveMacFilterEntry(ctx, entry.Domain, mf.Token); err != nil {
		respondErr(w, err)
		return
	}
	updated, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	if findEntryByDomain(updated, req.Domain) != nil {
		writeError(w, http.StatusBadGateway, "Router tidak menghapus entri MAC filter tersebut.", "not_applied")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "filter": updated})
}

type deviceActionRequest struct {
	MAC   string `json:"mac"`
	IP    string `json:"ip"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
}

// resolveDeviceTarget returns the MAC and display name for an action request,
// looking the device up in the connected-client list when only IP/name is set.
// It writes the error response itself and returns ok=false on failure.
func (s *Server) resolveDeviceTarget(w http.ResponseWriter, r *http.Request, ctx context.Context, req *deviceActionRequest) (mac, name string, ok bool) {
	if req.MAC != "" {
		mac = huawei.NormalizeMAC(req.MAC)
		if !huawei.IsValidMAC(mac) {
			writeError(w, http.StatusBadRequest, "format MAC tidak valid (contoh: AA:BB:CC:DD:EE:FF)", "invalid_mac")
			return "", "", false
		}
		name = strings.TrimSpace(req.Alias)
		if name == "" {
			name = strings.TrimSpace(req.Name)
		}
		return mac, name, true
	}
	reqIP := strings.TrimSpace(req.IP)
	reqName := strings.TrimSpace(req.Name)
	if reqIP == "" && reqName == "" {
		writeError(w, http.StatusBadRequest, "sertakan mac, ip, atau name perangkat", "invalid_request")
		return "", "", false
	}
	clients, err := s.backend.Clients(ctx)
	if err != nil {
		respondErr(w, err)
		return "", "", false
	}
	for _, c := range clients {
		matchIP := reqIP != "" && strings.EqualFold(strings.TrimSpace(c.IP), reqIP)
		matchName := reqName != "" && strings.EqualFold(strings.TrimSpace(c.Name), reqName)
		if (matchIP || matchName) && huawei.IsValidMAC(c.MAC) {
			return huawei.NormalizeMAC(c.MAC), c.Name, true
		}
	}
	writeError(w, http.StatusNotFound, "perangkat tidak ditemukan di daftar perangkat terhubung", "device_not_found")
	return "", "", false
}

type actionResponse struct {
	Action  string            `json:"action"`
	Changed bool              `json:"changed"`
	MAC     string            `json:"mac"`
	Name    string            `json:"name,omitempty"`
	Message string            `json:"message,omitempty"`
	Filter  *huawei.MacFilter `json:"filter,omitempty"`
}

func (s *Server) handleBlock(w http.ResponseWriter, r *http.Request) {
	var req deviceActionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx, cancel := requestContext(r, 30*time.Second)
	defer cancel()
	mac, name, ok := s.resolveDeviceTarget(w, r, ctx, &req)
	if !ok {
		return
	}
	alias := strings.TrimSpace(req.Alias)
	if alias == "" {
		alias = name
	}

	mf, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	resp := actionResponse{Action: "block", MAC: mac, Name: name}

	if mf.Mode == "whitelist" {
		if !mf.Enabled {
			writeError(w, http.StatusConflict,
				"MAC filter dalam mode whitelist tetapi nonaktif. Aktifkan dulu (berisiko memblokir perangkat lain) atau ubah ke mode blacklist lewat /api/v1/macfilter.",
				"mode_conflict")
			return
		}
		// Whitelist mode: blocking means removing the device from the allow list.
		if entry := findEntryByMAC(mf, mac); entry != nil {
			if err := s.backend.RemoveMacFilterEntry(ctx, entry.Domain, mf.Token); err != nil {
				respondErr(w, err)
				return
			}
			resp.Changed = true
		} else {
			resp.Message = "Perangkat sudah terblokir (tidak ada di daftar whitelist)."
		}
	} else {
		// Blacklist mode: enable filtering if needed, then add the MAC.
		if !mf.Enabled {
			if err := s.backend.SetMacFilterToken(ctx, true, "blacklist", mf.Token); err != nil {
				respondErr(w, err)
				return
			}
			resp.Changed = true
			// Re-read the page so the follow-up add uses a fresh token and
			// reflects the router's real state.
			fresh, ferr := s.backend.MacFilter(ctx)
			if ferr != nil {
				respondErr(w, ferr)
				return
			}
			mf = fresh
		}
		if findEntryByMAC(mf, mac) == nil {
			if err := s.backend.AddMacFilterEntry(ctx, mac, alias, mf.Token); err != nil {
				respondErr(w, err)
				return
			}
			resp.Changed = true
		} else {
			resp.Message = "Perangkat sudah ada di daftar blokir."
		}
	}

	updated, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	// Verify the router actually applied the change we made.
	if resp.Changed {
		entry := findEntryByMAC(updated, mac)
		if updated.Mode == "whitelist" && entry != nil {
			writeError(w, http.StatusBadGateway, "Router tidak menghapus perangkat dari daftar whitelist. Cek halaman MAC filter di UI router.", "not_applied")
			return
		}
		if updated.Mode == "blacklist" && entry == nil {
			writeError(w, http.StatusBadGateway, "Router tidak menambahkan perangkat ke daftar blokir. Cek halaman MAC filter di UI router.", "not_applied")
			return
		}
	}
	resp.Filter = updated
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAllow(w http.ResponseWriter, r *http.Request) {
	var req deviceActionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx, cancel := requestContext(r, 30*time.Second)
	defer cancel()
	mac, name, ok := s.resolveDeviceTarget(w, r, ctx, &req)
	if !ok {
		return
	}
	alias := strings.TrimSpace(req.Alias)
	if alias == "" {
		alias = name
	}

	mf, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	resp := actionResponse{Action: "allow", MAC: mac, Name: name}

	if mf.Mode == "whitelist" {
		if !mf.Enabled {
			writeError(w, http.StatusConflict,
				"MAC filter dalam mode whitelist tetapi nonaktif. Mengaktifkannya akan memblokir semua perangkat yang tidak ada di daftar; kelola lewat /api/v1/macfilter dengan konfirmasi.",
				"mode_conflict")
			return
		}
		// Whitelist mode: allowing means adding the device to the allow list.
		if findEntryByMAC(mf, mac) == nil {
			if err := s.backend.AddMacFilterEntry(ctx, mac, alias, mf.Token); err != nil {
				respondErr(w, err)
				return
			}
			resp.Changed = true
		} else {
			resp.Message = "Perangkat sudah ada di daftar whitelist."
		}
	} else {
		// Blacklist mode: allowing means removing the device from the block list.
		if entry := findEntryByMAC(mf, mac); entry != nil {
			if err := s.backend.RemoveMacFilterEntry(ctx, entry.Domain, mf.Token); err != nil {
				respondErr(w, err)
				return
			}
			resp.Changed = true
		} else {
			resp.Message = "Perangkat tidak ada di daftar blokir (sudah diizinkan)."
		}
	}

	updated, err := s.backend.MacFilter(ctx)
	if err != nil {
		respondErr(w, err)
		return
	}
	if resp.Changed {
		entry := findEntryByMAC(updated, mac)
		if updated.Mode == "whitelist" && entry == nil {
			writeError(w, http.StatusBadGateway, "Router tidak menambahkan perangkat ke daftar whitelist. Cek halaman MAC filter di UI router.", "not_applied")
			return
		}
		if updated.Mode == "blacklist" && entry != nil {
			writeError(w, http.StatusBadGateway, "Router tidak menghapus perangkat dari daftar blokir. Cek halaman MAC filter di UI router.", "not_applied")
			return
		}
	}
	resp.Filter = updated
	writeJSON(w, http.StatusOK, resp)
}

// ---------------------------------------------------------------------------
// History, alerts, export, notifications (Phase 1 & 2)
// ---------------------------------------------------------------------------

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	since := strings.TrimSpace(r.URL.Query().Get("since"))
	if since == "" {
		since = strings.TrimSpace(r.URL.Query().Get("from"))
	}
	samples := s.history.List(limit, since)
	writeJSON(w, http.StatusOK, map[string]any{"samples": samples, "count": len(samples)})
}

func (s *Server) handleNewDevices(w http.ResponseWriter, r *http.Request) {
	since := strings.TrimSpace(r.URL.Query().Get("since"))
	if since == "" {
		since = strings.TrimSpace(r.URL.Query().Get("from"))
	}
	entries := s.history.FirstSeenList(since)
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{
			"mac":        e.MAC,
			"name":       e.Name,
			"first_seen": e.FirstSeen.Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out, "count": len(out)})
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	snap := s.history.Latest()
	if snap == nil {
		ctx, cancel := requestContext(r, 60*time.Second)
		defer cancel()
		if s2, err := s.buildSnapshot(ctx); err == nil {
			snap = s2
		}
	}
	alerts := s.history.Alerts(snap)
	writeJSON(w, http.StatusOK, map[string]any{"alerts": alerts, "count": len(alerts)})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	resource := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("resource")))
	if resource == "" {
		resource = "clients"
	}
	switch resource {
	case "clients":
		snap := s.history.Latest()
		if snap == nil {
			ctx, cancel := requestContext(r, 60*time.Second)
			defer cancel()
			if s2, err := s.buildSnapshot(ctx); err == nil {
				snap = s2
			}
		}
		csvData := s.history.ClientsCSV(snap)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"clients.csv\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(csvData))
	case "history":
		samples := s.history.List(1000, "")
		data, _ := json.MarshalIndent(samples, "", "  ")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"history.json\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	default:
		writeError(w, http.StatusBadRequest, "resource tidak dikenal (clients atau history)", "invalid_request")
	}
}

type notificationUpdateRequest struct {
	Enabled    *bool    `json:"enabled"`
	WebhookURL  string   `json:"webhook_url"`
	Events     []string `json:"events"`
	QuietStart string   `json:"quiet_start"`
	QuietEnd   string   `json:"quiet_end"`
}

func (s *Server) handleNotificationsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.history.GetNotify())
}

func (s *Server) handleNotificationsPut(w http.ResponseWriter, r *http.Request) {
	var req notificationUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	cfg := s.history.GetNotify()
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if strings.TrimSpace(req.WebhookURL) != "" {
		cfg.WebhookURL = strings.TrimSpace(req.WebhookURL)
	}
	if req.Events != nil {
		cfg.Events = req.Events
	}
	if req.QuietStart != "" {
		cfg.QuietStart = strings.TrimSpace(req.QuietStart)
	}
	if req.QuietEnd != "" {
		cfg.QuietEnd = strings.TrimSpace(req.QuietEnd)
	}
	if err := cfg.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "invalid_request")
		return
	}
	s.history.SetNotify(cfg)
	// Persist.
	go s.history.persist()
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleNotificationsTest(w http.ResponseWriter, r *http.Request) {
	cfg := s.history.GetNotify()
	if !cfg.Enabled {
		writeError(w, http.StatusBadRequest, "notifikasi belum aktif", "invalid_request")
		return
	}
	if err := cfg.validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "invalid_request")
		return
	}
	sendWebhook(cfg, map[string]any{
		"event":   "test",
		"message": "Tes notifikasi dari IndiHome Router API.",
		"at":      time.Now().Format(time.RFC3339),
	})
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}

func (s *Server) handleRouterPing(w http.ResponseWriter, r *http.Request) {
	if s.demo {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "demo": true, "latency_ms": 0})
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.routerURL, nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "upstream_error")
		return
	}
	resp, err := http.DefaultClient.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error(), "router_unreachable")
		return
	}
	defer resp.Body.Close()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         resp.StatusCode < 400,
		"status":      resp.StatusCode,
		"latency_ms": latency,
	})
}

// ---------------------------------------------------------------------------
// Static web UI
// ---------------------------------------------------------------------------

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'"

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "metode tidak didukung", http.StatusMethodNotAllowed)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "endpoint tidak ditemukan", "not_found")
		return
	}
	file := strings.TrimPrefix(clean, "/")
	if file == "" || file == "." {
		file = "index.html"
	}
	staticFS := web.Static()
	data, err := fs.ReadFile(staticFS, file)
	if err != nil {
		// SPA fallback for client-side routes without a file extension.
		if path.Ext(file) == "" {
			file = "index.html"
			data, err = fs.ReadFile(staticFS, file)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	ct := mime.TypeByExtension(path.Ext(file))
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	cache := "no-cache"
	if strings.HasPrefix(file, "assets/") && path.Ext(file) != "" {
		// Vite emits content-hashed filenames under assets/.
		cache = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", cache)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", csp)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
