// Package huawei implements a read-mostly client for the undocumented web UI
// of Huawei HG-series GPON ONTs (as used by Telkom IndiHome at 192.168.100.1).
package huawei

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

	// LoginCooldown is enforced locally after a failed login attempt so a
	// wrong password is never retried in a tight loop (the router locks the
	// admin page after a few failed attempts).
	LoginCooldown = 30 * time.Second

	// LoginCooldownUnit is exported for API handlers that report retry hints.
	macFilterPage   = "/html/bbsp/macfilter/macfilter.asp"
	macFilterDir    = "/html/bbsp/macfilter/"
	macFilterDomain = "InternetGatewayDevice.X_HW_Security.MacFilter"
	macFilterQuery  = "RequestFile=html/bbsp/macfilter/macfilter.asp"
)

var (
	// ErrNotAuthenticated means there is no usable router session yet.
	ErrNotAuthenticated = errors.New("belum login ke router")

	tokenRe = regexp.MustCompile(`^[A-Za-z0-9+/=_.-]{1,256}$`)
)

// LoginError describes a failed (or locally throttled) login attempt.
type LoginError struct {
	Reason            string
	Status            int
	IsLoginPage       bool
	Cooldown          bool
	RetryAfterSeconds int
}

func (e *LoginError) Error() string {
	if e.Cooldown {
		return "login ditunda: " + e.Reason
	}
	if e.Status > 0 {
		return fmt.Sprintf("login gagal (HTTP %d): %s", e.Status, e.Reason)
	}
	return "login gagal: " + e.Reason
}

// HTTPError is returned when the router answers with a non-2xx status.
type HTTPError struct {
	Status  int
	Path    string
	Snippet string
}

func (e *HTTPError) Error() string {
	if e.Path != "" {
		return fmt.Sprintf("router mengembalikan HTTP %d untuk %s", e.Status, e.Path)
	}
	return fmt.Sprintf("router mengembalikan HTTP %d", e.Status)
}

// AuthStatus summarizes the in-memory router session.
type AuthStatus struct {
	Authenticated   bool   `json:"authenticated"`
	HasCredentials  bool   `json:"has_credentials"`
	CooldownSeconds int    `json:"cooldown_seconds"`
	LastError       string `json:"last_error,omitempty"`
}

// IsAuthError reports whether err should be surfaced to the API caller as
// "not logged in" (401) rather than as an upstream failure.
func IsAuthError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrNotAuthenticated) {
		return true
	}
	var le *LoginError
	return errors.As(err, &le)
}

// PasswordB64 encodes a plaintext password the way the router login form does.
func PasswordB64(password string) string {
	return base64.StdEncoding.EncodeToString([]byte(password))
}

// RouterClient is a session-aware Huawei ONT web UI client. It is safe for
// concurrent use.
type RouterClient struct {
	base     *url.URL
	baseStr  string
	language string
	timeout  time.Duration
	http     *http.Client

	mu            sync.Mutex
	credUser      string
	credPassB64   string
	cookie        string
	authBroken    bool
	cooldownUntil time.Time
	lastLoginErr  string
}

// NewClient creates a client for baseURL (e.g. http://192.168.100.1).
func NewClient(baseURL, language string, timeout time.Duration) (*RouterClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("URL router tidak valid: %q", baseURL)
	}
	if language == "" {
		language = "english"
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	tr := &http.Transport{
		// Never use a system proxy for the local router.
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, // router uses self-signed certs on https
		ResponseHeaderTimeout: timeout,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConnsPerHost:   2,
	}
	return &RouterClient{
		base:     u,
		baseStr:  baseURL,
		language: language,
		timeout:  timeout,
		http:     &http.Client{Transport: tr, Timeout: timeout},
	}, nil
}

// BaseURL returns the router base URL without a trailing slash.
func (c *RouterClient) BaseURL() string { return c.baseStr }

// SetCredentials stores credentials for lazy/auto login. It does not contact
// the router. A failed automatic login is never retried automatically; the
// user must call Login explicitly.
func (c *RouterClient) SetCredentials(username, passwordB64 string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.credUser = strings.TrimSpace(username)
	c.credPassB64 = passwordB64
	c.cookie = ""
	c.authBroken = false
	c.cooldownUntil = time.Time{}
	c.lastLoginErr = ""
}

// AuthStatus returns a snapshot of the current session state.
func (c *RouterClient) AuthStatus() AuthStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := AuthStatus{
		Authenticated:  c.cookie != "",
		HasCredentials: c.credUser != "" && c.credPassB64 != "",
		LastError:      c.lastLoginErr,
	}
	if rem := time.Until(c.cooldownUntil); rem > 0 {
		st.CooldownSeconds = int(math.Ceil(rem.Seconds()))
	}
	return st
}

// Login performs a single login attempt. It never retries. After a failed
// attempt further attempts are refused for LoginCooldown.
func (c *RouterClient) Login(ctx context.Context, username, passwordB64 string) error {
	username = strings.TrimSpace(username)
	if username == "" || passwordB64 == "" {
		return &LoginError{Reason: "username dan password wajib diisi"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.loginLocked(ctx, username, passwordB64)
	return err
}

// Logout clears the local session (the router-side session expires on its own).
func (c *RouterClient) Logout() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.credUser = ""
	c.credPassB64 = ""
	c.cookie = ""
	c.authBroken = false
	c.cooldownUntil = time.Time{}
	c.lastLoginErr = ""
}

func (c *RouterClient) loginLocked(ctx context.Context, username, passwordB64 string) (string, error) {
	if rem := time.Until(c.cooldownUntil); rem > 0 {
		secs := int(math.Ceil(rem.Seconds()))
		return "", &LoginError{
			Reason:            fmt.Sprintf("tunggu %d detik sebelum mencoba login lagi", secs),
			Cooldown:          true,
			RetryAfterSeconds: secs,
		}
	}
	cookie, err := c.loginRaw(ctx, username, passwordB64)
	if err != nil {
		// Do not keep credentials that just failed, and never auto-retry.
		c.cookie = ""
		c.credUser = ""
		c.credPassB64 = ""
		c.authBroken = true
		c.cooldownUntil = time.Now().Add(LoginCooldown)
		c.lastLoginErr = err.Error()
		return "", err
	}
	c.cookie = cookie
	c.credUser = username
	c.credPassB64 = passwordB64
	c.authBroken = false
	c.cooldownUntil = time.Time{}
	c.lastLoginErr = ""
	return cookie, nil
}

func (c *RouterClient) getCookie(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cookie != "" {
		return c.cookie, nil
	}
	if c.authBroken || c.credUser == "" || c.credPassB64 == "" {
		return "", ErrNotAuthenticated
	}
	return c.loginLocked(ctx, c.credUser, c.credPassB64)
}

func (c *RouterClient) refreshCookie(ctx context.Context, stale string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cookie != "" && c.cookie != stale {
		return c.cookie, nil
	}
	if c.authBroken || c.credUser == "" || c.credPassB64 == "" {
		return "", ErrNotAuthenticated
	}
	return c.loginLocked(ctx, c.credUser, c.credPassB64)
}

// loginRaw performs the two-step Huawei login on a single TCP connection:
// POST /asp/GetRandCount.asp to obtain a one-time token, then POST /login.cgi
// with UserName, base64 PassWord, Language and x.X_HW_Token. Some firmware
// binds the token to the connection it was issued on, so both requests must
// not be split across sockets.
func (c *RouterClient) loginRaw(ctx context.Context, username, passwordB64 string) (string, error) {
	conn, err := c.dialLogin(ctx)
	if err != nil {
		return "", &LoginError{Reason: "tidak dapat terhubung ke router: " + err.Error()}
	}
	defer conn.Close()

	deadline := time.Now().Add(2 * c.timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	br := bufio.NewReaderSize(conn, 64*1024)
	host := c.base.Host
	origin := c.base.Scheme + "://" + c.base.Host

	// Step 1: one-time token.
	if _, err := io.WriteString(conn, fmt.Sprintf(
		"POST /asp/GetRandCount.asp HTTP/1.1\r\nHost: %s\r\nUser-Agent: %s\r\nAccept: */*\r\nAccept-Encoding: identity\r\nReferer: %s/\r\nOrigin: %s\r\nX-Requested-With: XMLHttpRequest\r\nContent-Length: 0\r\nConnection: keep-alive\r\n\r\n",
		host, userAgent, origin, origin,
	)); err != nil {
		return "", &LoginError{Reason: "gagal mengirim permintaan token: " + err.Error()}
	}
	resp1, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
	if err != nil {
		return "", &LoginError{Reason: "gagal membaca respons token: " + err.Error()}
	}
	tokenBody, _ := io.ReadAll(io.LimitReader(resp1.Body, 4096))
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		return "", &LoginError{Reason: "GetRandCount.asp tidak mengembalikan HTTP 200", Status: resp1.StatusCode}
	}
	token := strings.Trim(string(tokenBody), "\ufeff \t\r\n\x00")
	if !tokenRe.MatchString(token) {
		return "", &LoginError{
			Reason:      "token dari GetRandCount.asp tidak valid (router mengembalikan halaman lain)",
			Status:      resp1.StatusCode,
			IsLoginPage: isLoginInterstitial(tokenBody),
		}
	}

	// Step 2: submit the login form on the same connection.
	form := url.Values{
		"UserName":     {username},
		"PassWord":     {passwordB64},
		"Language":     {c.language},
		"x.X_HW_Token": {token},
	}.Encode()
	var req strings.Builder
	fmt.Fprintf(&req, "POST /login.cgi HTTP/1.1\r\nHost: %s\r\n", host)
	fmt.Fprintf(&req, "User-Agent: %s\r\n", userAgent)
	req.WriteString("Accept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8\r\n")
	req.WriteString("Accept-Encoding: identity\r\n")
	req.WriteString("Content-Type: application/x-www-form-urlencoded\r\n")
	fmt.Fprintf(&req, "Content-Length: %d\r\n", len(form))
	fmt.Fprintf(&req, "Origin: %s\r\n", origin)
	fmt.Fprintf(&req, "Referer: %s/\r\n", origin)
	req.WriteString("Upgrade-Insecure-Requests: 1\r\n")
	fmt.Fprintf(&req, "Cookie: Cookie=body:Language:%s:id=-1\r\n", c.language)
	req.WriteString("Connection: keep-alive\r\n\r\n")
	req.WriteString(form)
	if _, err := io.WriteString(conn, req.String()); err != nil {
		return "", &LoginError{Reason: "gagal mengirim kredensial: " + err.Error()}
	}
	resp2, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
	if err != nil {
		return "", &LoginError{Reason: "gagal membaca respons login: " + err.Error()}
	}
	body2, _ := io.ReadAll(io.LimitReader(resp2.Body, 128*1024))
	resp2.Body.Close()

	if cookie := sessionCookieFrom(resp2.Header); cookie != "" {
		return cookie, nil
	}
	page := isLoginInterstitial(body2)
	reason := "router tidak mengirim cookie sesi"
	if page {
		reason = "kredensial ditolak atau halaman admin sedang terkunci sementara"
	}
	return "", &LoginError{Reason: reason, Status: resp2.StatusCode, IsLoginPage: page}
}

func (c *RouterClient) dialLogin(ctx context.Context) (net.Conn, error) {
	host := c.base.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		if c.base.Scheme == "https" {
			host = net.JoinHostPort(host, "443")
		} else {
			host = net.JoinHostPort(host, "80")
		}
	}
	d := &net.Dialer{Timeout: c.timeout, KeepAlive: 15 * time.Second}
	if c.base.Scheme == "https" {
		td := &tls.Dialer{
			NetDialer: d,
			Config:    &tls.Config{InsecureSkipVerify: true, ServerName: c.base.Hostname()}, // self-signed router cert
		}
		return td.DialContext(ctx, "tcp", host)
	}
	return d.DialContext(ctx, "tcp", host)
}

func sessionCookieFrom(h http.Header) string {
	var fallback string
	for _, sc := range h.Values("Set-Cookie") {
		first := strings.TrimSpace(strings.SplitN(sc, ";", 2)[0])
		lower := strings.ToLower(first)
		if strings.Contains(lower, "sid=") {
			return first
		}
		if fallback == "" && (strings.HasPrefix(lower, "session=") || strings.HasPrefix(lower, "sessionid=")) {
			fallback = first
		}
	}
	return fallback
}

func isLoginInterstitial(body []byte) bool {
	n := len(body)
	if n > 4096 {
		n = 4096
	}
	head := string(body[:n])
	if strings.Contains(head, "txt_Username") {
		return true
	}
	if strings.Contains(head, "top.location.replace") &&
		(strings.Contains(head, "Waiting") || strings.Contains(head, "pageName")) {
		return true
	}
	return false
}

func snippet(body []byte) string {
	s := strings.Join(strings.Fields(string(body)), " ")
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

func (c *RouterClient) request(ctx context.Context, method, path string, form url.Values, cookie string) ([]byte, int, error) {
	var bodyReader io.Reader
	if form != nil {
		bodyReader = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseStr+path, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("permintaan %s %s tidak valid: %w", method, path, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")
	referer := c.baseStr + "/"
	if strings.HasPrefix(path, "/html/bbsp/macfilter/") {
		referer = c.baseStr + macFilterPage
	}
	req.Header.Set("Referer", referer)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if method == http.MethodPost {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Origin", c.baseStr)
	}
	req.Header.Set("Cookie", cookie)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal menghubungi router (%s %s): %w", method, path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("gagal membaca respons router (%s %s): %w", method, path, err)
	}
	return body, resp.StatusCode, nil
}

// do performs an authenticated request, transparently re-logging in once when
// the router reports an expired session (403 or login interstitial).
func (c *RouterClient) do(ctx context.Context, method, path string, form url.Values) ([]byte, error) {
	cookie, err := c.getCookie(ctx)
	if err != nil {
		return nil, err
	}
	body, status, err := c.request(ctx, method, path, form, cookie)
	if err != nil {
		return nil, err
	}
	if status == http.StatusForbidden || isLoginInterstitial(body) {
		newCookie, rerr := c.refreshCookie(ctx, cookie)
		if rerr != nil {
			return nil, rerr
		}
		body, status, err = c.request(ctx, method, path, form, newCookie)
		if err != nil {
			return nil, err
		}
		// Even after a fresh login the router still answers with a login
		// page: treat as "not authenticated" instead of returning HTML to
		// the parsers. Never loop further.
		if isLoginInterstitial(body) {
			return nil, ErrNotAuthenticated
		}
	}
	if status < 200 || status >= 300 {
		return nil, &HTTPError{Status: status, Path: path, Snippet: snippet(body)}
	}
	return body, nil
}

// Get fetches a router page with the current session.
func (c *RouterClient) Get(ctx context.Context, path string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, nil)
}

// Post submits an urlencoded form (or an empty body when form is nil).
func (c *RouterClient) Post(ctx context.Context, path string, form url.Values) ([]byte, error) {
	if form == nil {
		form = url.Values{}
	}
	return c.do(ctx, http.MethodPost, path, form)
}

// Raw fetches an arbitrary page path with the current session.
func (c *RouterClient) Raw(ctx context.Context, path string) ([]byte, error) {
	return c.Get(ctx, path)
}

// ---------------------------------------------------------------------------
// High-level read endpoints
// ---------------------------------------------------------------------------

// Device reads device info, CPU/memory usage and uptime.
func (c *RouterClient) Device(ctx context.Context) (*DeviceInfo, error) {
	body, err := c.Get(ctx, "/html/ssmp/deviceinfo/deviceinfo.asp")
	if err != nil {
		return nil, err
	}
	return ParseDeviceInfo(string(body)), nil
}

// Optical reads optical transceiver readings and PON statistics.
func (c *RouterClient) Optical(ctx context.Context) (*OpticalInfo, error) {
	paths := []string{
		"/html/amp/opticinfo/opticinfo.asp",
		"/html/ssmp/opticinfo/opticinfo.asp",
	}
	var lastErr error
	for _, p := range paths {
		body, err := c.Get(ctx, p)
		if err != nil {
			if IsAuthError(err) {
				return nil, err
			}
			lastErr = err
			continue
		}
		info := ParseOptical(string(body))
		if len(info.Records) > 0 || len(info.Stats) > 0 {
			return info, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("data optik tidak ditemukan di halaman router")
}

// WAN reads WAN connections from the cache page and the token-protected
// getwanlist endpoint, merging the results.
func (c *RouterClient) WAN(ctx context.Context) ([]WANConnection, error) {
	var lists [][]WANConnection
	var errs []string

	if body, err := c.Get(ctx, "/html/bbsp/common/wan_list_cache_wan.asp"); err == nil {
		lists = append(lists, ParseWANCache(string(body)))
	} else {
		if IsAuthError(err) {
			return nil, err
		}
		errs = append(errs, err.Error())
	}

	if mainBody, err := c.Get(ctx, "/CustomApp/mainpage.asp"); err == nil {
		token := mainPageToken(string(mainBody))
		if token == "" {
			errs = append(errs, "token MainPageToken tidak ditemukan di mainpage.asp")
		} else if body, err := c.Post(ctx, "/html/bbsp/common/getwanlist.asp", url.Values{"x.X_HW_Token": {token}}); err == nil {
			lists = append(lists, ParseWANList(string(body)))
		} else {
			if IsAuthError(err) {
				return nil, err
			}
			errs = append(errs, err.Error())
		}
	} else {
		if IsAuthError(err) {
			return nil, err
		}
		errs = append(errs, err.Error())
	}

	out := MergeWAN(lists...)
	if len(out) > 0 {
		return out, nil
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("gagal membaca data WAN: %s", strings.Join(errs, "; "))
	}
	return out, nil
}

// Clients reads connected/known LAN devices. It tries the PTVDF user-device
// endpoint first, then the classic GetLanUserDevInfo endpoint.
func (c *RouterClient) Clients(ctx context.Context) ([]Client, error) {
	var errs []string

	body, err := c.Post(ctx, "/html/bbsp/userdevinfo/getuserdevinfo.asp", nil)
	if err == nil {
		if list := ParseClientsPTVDF(string(body)); len(list) > 0 {
			return DedupeClients(list), nil
		}
	} else {
		if IsAuthError(err) {
			return nil, err
		}
		errs = append(errs, err.Error())
	}

	body, err = c.Post(ctx, "/html/bbsp/common/GetLanUserDevInfo.asp", nil)
	if err == nil {
		return DedupeClients(ParseClientsLan(string(body))), nil
	}
	if IsAuthError(err) {
		return nil, err
	}
	errs = append(errs, err.Error())
	return nil, fmt.Errorf("gagal membaca daftar perangkat: %s", strings.Join(errs, "; "))
}

// WiFi reads SSIDs, per-SSID counters and associated stations.
func (c *RouterClient) WiFi(ctx context.Context) (*WiFiInfo, error) {
	info := &WiFiInfo{SSIDs: []WiFiSSID{}, Stations: []WiFiStation{}}

	body, err := c.Get(ctx, "/html/amp/common/wlan_list.asp")
	if err != nil {
		return nil, err
	}
	merged := map[int]WiFiSSID{}
	order := []int{}
	addSSIDs := func(list []WiFiSSID) {
		for _, s := range list {
			cur, ok := merged[s.Index]
			if !ok {
				merged[s.Index] = s
				order = append(order, s.Index)
				continue
			}
			merged[s.Index] = mergeSSID(cur, s)
		}
	}
	addSSIDs(ParseWiFiList(string(body)))

	if wbody, werr := c.Get(ctx, "/html/amp/wlaninfo/wlaninfo.asp"); werr == nil {
		addSSIDs(ParseWiFiList(string(wbody)))
		for idx, counters := range ParseWlanCounters(string(wbody)) {
			s, ok := merged[idx]
			if !ok {
				s = WiFiSSID{Index: idx}
				order = append(order, idx)
			}
			s.BytesSent = counters.BytesSent
			s.PacketsSent = counters.PacketsSent
			s.BytesReceived = counters.BytesReceived
			s.PacketsReceived = counters.PacketsReceived
			merged[idx] = s
		}
	} else {
		if IsAuthError(werr) {
			return nil, werr
		}
		info.Warnings = append(info.Warnings, "Counter WiFi tidak tersedia: "+werr.Error())
	}

	ssids := make([]WiFiSSID, 0, len(order))
	for _, idx := range order {
		ssids = append(ssids, merged[idx])
	}
	sortSSIDs(ssids)
	info.SSIDs = ssids

	sbody, serr := c.Get(ctx, "/html/amp/wlaninfo/getassociateddeviceinfo.asp")
	if serr != nil {
		if IsAuthError(serr) {
			return nil, serr
		}
		sbody, serr = c.Post(ctx, "/html/amp/wlaninfo/getassociateddeviceinfo.asp", nil)
	}
	if serr != nil {
		if IsAuthError(serr) {
			return nil, serr
		}
		info.Warnings = append(info.Warnings, "Daftar klien WiFi tidak tersedia: "+serr.Error())
	} else {
		stations := ParseAssociatedDevices(string(sbody))
		for i := range stations {
			if s, ok := merged[stations[i].WLANIndex]; ok {
				stations[i].SSID = s.SSID
				stations[i].Band = s.Band
			}
		}
		info.Stations = stations
	}
	return info, nil
}

// ONT reads the PON/ONT registration state (O5 = online).
func (c *RouterClient) ONT(ctx context.Context) (*ONTState, error) {
	body, err := c.Get(ctx, "/html/bbsp/common/ontstate.asp")
	if err != nil {
		return nil, err
	}
	return ParseONTState(string(body)), nil
}

// ---------------------------------------------------------------------------
// MAC filter (block / allow devices)
// ---------------------------------------------------------------------------

// MacFilter reads the current MAC filtering configuration.
func (c *RouterClient) MacFilter(ctx context.Context) (*MacFilter, error) {
	body, err := c.Get(ctx, macFilterPage)
	if err != nil {
		return nil, err
	}
	return ParseMacFilter(string(body)), nil
}

// SetMacFilter turns MAC filtering on/off and chooses blacklist/whitelist mode.
func (c *RouterClient) SetMacFilter(ctx context.Context, enabled bool, mode string) error {
	return c.SetMacFilterToken(ctx, enabled, mode, "")
}

// SetMacFilterToken is SetMacFilter with a pre-fetched page token.
func (c *RouterClient) SetMacFilterToken(ctx context.Context, enabled bool, mode, token string) error {
	if mode != "blacklist" && mode != "whitelist" {
		return fmt.Errorf("mode MAC filter tidak valid: %q (pakai \"blacklist\" atau \"whitelist\")", mode)
	}
	if token == "" {
		mf, err := c.MacFilter(ctx)
		if err != nil {
			return err
		}
		token = mf.Token
	}
	if token == "" {
		return fmt.Errorf("token halaman MAC filter tidak ditemukan")
	}
	right, policy := "0", "0"
	if enabled {
		right = "1"
	}
	if mode == "whitelist" {
		policy = "1"
	}
	form := url.Values{
		"x.MacFilterRight":  {right},
		"x.MacFilterPolicy": {policy},
		"x.X_HW_Token":      {token},
	}
	// The router's CGI expects a literal RequestFile path (a percent-encoded
	// "/" makes it 404), so the query string is built by hand.
	_, err := c.Post(ctx, macFilterDir+"set.cgi?x=InternetGatewayDevice.X_HW_Security&"+macFilterQuery, form)
	return err
}

// AddMacFilterEntry adds a MAC address to the filter list. With a pre-fetched
// token the extra page read is skipped.
func (c *RouterClient) AddMacFilterEntry(ctx context.Context, mac, alias, token string) error {
	mac = NormalizeMAC(mac)
	if !IsValidMAC(mac) {
		return fmt.Errorf("format MAC tidak valid: %q", mac)
	}
	if token == "" {
		mf, err := c.MacFilter(ctx)
		if err != nil {
			return err
		}
		token = mf.Token
	}
	if token == "" {
		return fmt.Errorf("token halaman MAC filter tidak ditemukan")
	}
	form := url.Values{
		"x.SourceMACAddress": {mac},
		"x.DeviceAlias":      {strings.TrimSpace(alias)},
		"x.X_HW_Token":       {token},
	}
	_, err := c.Post(ctx, macFilterDir+"add.cgi?x="+macFilterDomain+"&"+macFilterQuery, form)
	return err
}

// RemoveMacFilterEntry removes one filter entry, identified by its domain
// (e.g. InternetGatewayDevice.X_HW_Security.MacFilter.1).
func (c *RouterClient) RemoveMacFilterEntry(ctx context.Context, domain, token string) error {
	domain = strings.TrimSpace(domain)
	if domain == "" || strings.ContainsAny(domain, "\r\n&") {
		return fmt.Errorf("domain entri MAC filter tidak valid: %q", domain)
	}
	if token == "" {
		mf, err := c.MacFilter(ctx)
		if err != nil {
			return err
		}
		token = mf.Token
	}
	if token == "" {
		return fmt.Errorf("token halaman MAC filter tidak ditemukan")
	}
	form := url.Values{
		domain:         {""},
		"x.X_HW_Token": {token},
	}
	_, err := c.Post(ctx, macFilterDir+"del.cgi?x="+macFilterDomain+"&"+macFilterQuery, form)
	return err
}
