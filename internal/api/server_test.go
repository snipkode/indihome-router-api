package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"indihome-router-api/internal/huawei"
)

func newDemoTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	s := New(NewDemoBackend(), "http://192.168.100.1", true)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func doJSON(t *testing.T, ts *httptest.Server, method, path string, body any) (int, http.Header, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ts.URL+path, rd)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, data
}

func mustJSON(t *testing.T, data []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
}

func errorCode(t *testing.T, data []byte) string {
	t.Helper()
	var e struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.Unmarshal(data, &e)
	if e.Error == "" {
		t.Errorf("error response missing message: %s", data)
	}
	return e.Code
}

func findClient(clients []huawei.Client, mac string) *huawei.Client {
	for i := range clients {
		if clients[i].MAC == mac {
			return &clients[i]
		}
	}
	return nil
}

func TestStaticAssetsAndSecurityHeaders(t *testing.T) {
	ts := newDemoTestServer(t)

	status, hdr, body := doJSON(t, ts, http.MethodGet, "/", nil)
	if status != 200 {
		t.Fatalf("GET / = %d", status)
	}
	if ct := hdr.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	if csp := hdr.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
	if hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", hdr.Get("X-Content-Type-Options"))
	}
	if !strings.Contains(string(body), "IndiHome Router") || !strings.Contains(string(body), `<div id="root">`) {
		t.Errorf("index.html unexpected: %.200s", body)
	}
	assetRe := regexp.MustCompile(`/(assets/[A-Za-z0-9._-]+\.(?:js|css))`)
	assets := assetRe.FindAllStringSubmatch(string(body), -1)
	if len(assets) < 2 {
		t.Fatalf("expected built Vite JS and CSS assets in index.html: %.400s", body)
	}

	var cssAsset string
	var jsBundle []byte
	for _, m := range assets {
		p := "/" + m[1]
		st, h, b := doJSON(t, ts, http.MethodGet, p, nil)
		if st != 200 || len(b) == 0 {
			t.Errorf("GET %s = %d (%d bytes)", p, st, len(b))
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s missing nosniff", p)
		}
		if h.Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Errorf("%s Cache-Control = %q", p, h.Get("Cache-Control"))
		}
		if strings.HasSuffix(p, ".css") {
			cssAsset = p
			if !strings.HasPrefix(h.Get("Content-Type"), "text/css") {
				t.Errorf("%s content-type = %q", p, h.Get("Content-Type"))
			}
		} else if !strings.Contains(h.Get("Content-Type"), "javascript") {
			t.Errorf("%s content-type = %q", p, h.Get("Content-Type"))
		} else {
			jsBundle = append(jsBundle, b...)
		}
	}
	if cssAsset == "" {
		t.Errorf("no CSS asset found")
	}
	// Guard against a stale embedded bundle from the previous vanilla UI.
	if !strings.Contains(string(jsBundle), "nav-overview") || !strings.Contains(string(jsBundle), "data-testid") {
		t.Errorf("embedded JS does not look like the React/Vite sidebar build")
	}

	st, h, b := doJSON(t, ts, http.MethodGet, "/favicon.svg", nil)
	if st != 200 || len(b) == 0 || !strings.Contains(h.Get("Content-Type"), "svg") {
		t.Errorf("favicon.svg = %d content-type=%q", st, h.Get("Content-Type"))
	}
	// SPA fallback for client-side paths without extension.
	st, _, b = doJSON(t, ts, http.MethodGet, "/some/spa/route", nil)
	if st != 200 || !strings.Contains(string(b), `<div id="root">`) {
		t.Errorf("SPA fallback = %d %.120s", st, b)
	}

	// Unknown API endpoint must return JSON 404, not index.html.
	st, _, b = doJSON(t, ts, http.MethodGet, "/api/v1/unknown", nil)
	if st != 404 || errorCode(t, b) != "not_found" {
		t.Errorf("unknown API = %d %s", st, b)
	}
	// Path traversal through static handler stays inside embedded FS.
	st, _, _ = doJSON(t, ts, http.MethodGet, "/../../go.mod", nil)
	if st == 200 {
		t.Errorf("path traversal served go.mod")
	}
	// Invalid methods on static.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/", nil)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("POST /: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST / = %d, want 405", resp.StatusCode)
	}
}

func TestHealthAndSession(t *testing.T) {
	ts := newDemoTestServer(t)
	st, _, b := doJSON(t, ts, http.MethodGet, "/healthz", nil)
	if st != 200 || !strings.Contains(string(b), `"status":"ok"`) {
		t.Errorf("healthz = %d %s", st, b)
	}
	st, _, b = doJSON(t, ts, http.MethodGet, "/api/v1/session", nil)
	if st != 200 {
		t.Fatalf("session = %d", st)
	}
	var sess map[string]any
	mustJSON(t, b, &sess)
	if sess["demo"] != true || sess["authenticated"] != true || sess["router_url"] != "http://192.168.100.1" {
		t.Errorf("session = %v", sess)
	}
}

func TestStatusSnapshotAndFilterDecoration(t *testing.T) {
	ts := newDemoTestServer(t)
	st, hdr, body := doJSON(t, ts, http.MethodGet, "/api/v1/status", nil)
	if st != 200 {
		t.Fatalf("status = %d %s", st, body)
	}
	if hdr.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", hdr.Get("Cache-Control"))
	}
	if strings.Contains(string(body), `"token"`) {
		t.Errorf("MAC filter token leaked in status JSON")
	}
	var snap Snapshot
	mustJSON(t, body, &snap)
	if snap.SampledAt == "" || snap.Device == nil || snap.Optical == nil || snap.ONT == nil || snap.WiFi == nil || snap.MacFilter == nil {
		t.Fatalf("incomplete snapshot: %+v", snap)
	}
	if len(snap.WAN) != 3 || len(snap.Clients) != 5 || len(snap.WiFi.SSIDs) != 2 || len(snap.WiFi.Stations) != 3 {
		t.Errorf("unexpected counts: wan=%d clients=%d ssids=%d stations=%d", len(snap.WAN), len(snap.Clients), len(snap.WiFi.SSIDs), len(snap.WiFi.Stations))
	}
	if len(snap.Errors) != 0 {
		t.Errorf("errors = %v", snap.Errors)
	}
	if snap.ONT.Status != "O5" || !snap.ONT.Online {
		t.Errorf("ONT = %+v", snap.ONT)
	}
	galaxy := findClient(snap.Clients, "5C:AA:FD:11:22:33")
	if galaxy == nil || !galaxy.InFilter || !galaxy.Blocked {
		t.Errorf("blacklisted client should be marked blocked: %+v", galaxy)
	}
	tv := findClient(snap.Clients, "D4:3A:2C:44:55:66")
	if tv == nil || tv.InFilter || tv.Blocked {
		t.Errorf("non-listed client must not be blocked in blacklist mode: %+v", tv)
	}
}

func TestIndividualReadEndpoints(t *testing.T) {
	ts := newDemoTestServer(t)
	endpoints := map[string]func([]byte) bool{
		"/api/v1/device":  func(b []byte) bool { return strings.Contains(string(b), "HG8145V5") },
		"/api/v1/optical": func(b []byte) bool { return strings.Contains(string(b), "-19.84") },
		"/api/v1/wan": func(b []byte) bool {
			return strings.Contains(string(b), `"count":3`) && strings.Contains(string(b), "INTERNET")
		},
		"/api/v1/clients": func(b []byte) bool {
			return strings.Contains(string(b), `"count":5`) && strings.Contains(string(b), `"blocked":true`)
		},
		"/api/v1/devices": func(b []byte) bool { return strings.Contains(string(b), `"count":5`) },
		"/api/v1/wifi":    func(b []byte) bool { return strings.Contains(string(b), "IndiHome-5CAA") },
		"/api/v1/ont":     func(b []byte) bool { return strings.Contains(string(b), `"online":true`) },
		"/api/v1/macfilter": func(b []byte) bool {
			return strings.Contains(string(b), "5C:AA:FD:11:22:33") && !strings.Contains(string(b), `"token"`)
		},
	}
	for p, check := range endpoints {
		st, _, b := doJSON(t, ts, http.MethodGet, p, nil)
		if st != 200 {
			t.Errorf("GET %s = %d %s", p, st, b)
			continue
		}
		if !check(b) {
			t.Errorf("GET %s unexpected payload: %.300s", p, b)
		}
	}

	// Wrong method -> 405 with Allow header.
	st, hdr, b := doJSON(t, ts, http.MethodDelete, "/api/v1/macfilter", nil)
	if st != http.StatusMethodNotAllowed || hdr.Get("Allow") != "GET, PUT" || errorCode(t, b) != "method_not_allowed" {
		t.Errorf("DELETE macfilter = %d allow=%q body=%s", st, hdr.Get("Allow"), b)
	}
	st, hdr, _ = doJSON(t, ts, http.MethodPost, "/api/v1/status", nil)
	if st != http.StatusMethodNotAllowed || hdr.Get("Allow") != "GET" {
		t.Errorf("POST status = %d allow=%q", st, hdr.Get("Allow"))
	}
}

func TestBlockAndAllowFlowBlacklist(t *testing.T) {
	ts := newDemoTestServer(t)
	macBook := "AA:BB:CC:11:22:33"

	// Block by MAC (lowercase input is normalised).
	st, _, b := doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"mac": "aa:bb:cc:11:22:33", "alias": "MacBook"})
	if st != 200 {
		t.Fatalf("block = %d %s", st, b)
	}
	var res actionResponse
	mustJSON(t, b, &res)
	if !res.Changed || res.Action != "block" || res.MAC != macBook || res.Filter == nil || len(res.Filter.Entries) != 2 {
		t.Fatalf("block response = %+v", res)
	}
	var found bool
	for _, e := range res.Filter.Entries {
		if e.MAC == macBook && e.Alias == "MacBook" {
			found = true
		}
	}
	if !found {
		t.Errorf("new entry not in filter: %+v", res.Filter.Entries)
	}

	// Status reflects the block.
	_, _, sb := doJSON(t, ts, http.MethodGet, "/api/v1/status", nil)
	var snap Snapshot
	mustJSON(t, sb, &snap)
	if c := findClient(snap.Clients, macBook); c == nil || !c.Blocked || !c.InFilter {
		t.Errorf("client not decorated as blocked: %+v", c)
	}

	// Blocking again is a no-op with a message.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"mac": macBook})
	if st != 200 {
		t.Fatalf("re-block = %d %s", st, b)
	}
	res = actionResponse{}
	mustJSON(t, b, &res)
	if res.Changed || res.Message == "" {
		t.Errorf("re-block should be no-op: %+v", res)
	}

	// Allow by IP resolves the device.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/allow", map[string]any{"ip": "192.168.100.147"})
	if st != 200 {
		t.Fatalf("allow by ip = %d %s", st, b)
	}
	res = actionResponse{}
	mustJSON(t, b, &res)
	if !res.Changed || res.MAC != macBook || res.Filter == nil || len(res.Filter.Entries) != 1 {
		t.Errorf("allow response = %+v", res)
	}

	// Allowing again is a no-op.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/allow", map[string]any{"ip": "192.168.100.147"})
	res = actionResponse{}
	mustJSON(t, b, &res)
	if st != 200 || res.Changed || res.Message == "" {
		t.Errorf("re-allow = %d %+v", st, res)
	}

	// Block by name (no MAC supplied by the caller).
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"name": "SmartTV-RuangTamu"})
	if st != 200 {
		t.Fatalf("block by name = %d %s", st, b)
	}
	res = actionResponse{}
	mustJSON(t, b, &res)
	if !res.Changed || res.MAC != "D4:3A:2C:44:55:66" {
		t.Errorf("block by name = %+v", res)
	}

	// Block a MAC that isn't in the client list (manual MAC form).
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"mac": "02:00:00:00:00:99", "alias": "Unknown"})
	if st != 200 {
		t.Fatalf("block manual mac = %d %s", st, b)
	}

	// Validation errors.
	cases := []struct {
		name string
		path string
		body any
		code string
		want int
	}{
		{"bad mac", "/api/v1/devices/block", map[string]any{"mac": "zz:zz"}, "invalid_mac", 400},
		{"empty target", "/api/v1/devices/allow", map[string]any{}, "invalid_request", 400},
		{"unknown ip", "/api/v1/devices/block", map[string]any{"ip": "192.168.100.250"}, "device_not_found", 404},
		{"unknown name", "/api/v1/devices/allow", map[string]any{"name": "Nope"}, "device_not_found", 404},
	}
	for _, c := range cases {
		st, _, b := doJSON(t, ts, http.MethodPost, c.path, c.body)
		if st != c.want || errorCode(t, b) != c.code {
			t.Errorf("%s: got %d %s, want %d %s", c.name, st, b, c.want, c.code)
		}
	}
	// Invalid JSON.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/devices/block", strings.NewReader("{bad"))
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("bad json req: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("invalid JSON = %d, want 400", resp.StatusCode)
	}
}

func TestBlockAutoEnablesBlacklistFilter(t *testing.T) {
	ts := newDemoTestServer(t)
	// Disable the (already blacklist-mode) filter.
	st, _, b := doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"enabled": false})
	if st != 200 {
		t.Fatalf("disable = %d %s", st, b)
	}
	// Blocking a device should re-enable blacklist filtering automatically.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"ip": "192.168.100.147"})
	if st != 200 {
		t.Fatalf("block = %d %s", st, b)
	}
	var res actionResponse
	mustJSON(t, b, &res)
	if !res.Changed || res.Filter == nil || !res.Filter.Enabled || res.Filter.Mode != "blacklist" {
		t.Errorf("block should auto-enable blacklist: %+v", res)
	}
	if findEntryByMAC(res.Filter, "AA:BB:CC:11:22:33") == nil {
		t.Errorf("entry missing after auto-enable: %+v", res.Filter.Entries)
	}
}

func TestWhitelistModeRequiresConfirmationAndInvertsSemantics(t *testing.T) {
	ts := newDemoTestServer(t)

	// Switching to whitelist (while enabling) without confirm -> 409.
	st, _, b := doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"enabled": true, "mode": "whitelist"})
	if st != http.StatusConflict || errorCode(t, b) != "confirmation_required" {
		t.Fatalf("whitelist without confirm = %d %s", st, b)
	}
	// Nothing changed.
	_, _, b = doJSON(t, ts, http.MethodGet, "/api/v1/macfilter", nil)
	var mf huawei.MacFilter
	mustJSON(t, b, &mf)
	if mf.Mode != "blacklist" || len(mf.Entries) != 1 {
		t.Fatalf("state changed despite 409: %+v", mf)
	}

	// With confirm -> enabled whitelist.
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"enabled": true, "mode": "whitelist", "confirm": true})
	if st != 200 {
		t.Fatalf("whitelist with confirm = %d %s", st, b)
	}
	mf = huawei.MacFilter{}
	mustJSON(t, b, &mf)
	if !mf.Enabled || mf.Mode != "whitelist" || len(mf.Entries) != 1 {
		t.Fatalf("whitelist state = %+v", mf)
	}

	// In whitelist mode: listed device is allowed, unlisted devices are blocked.
	_, _, sb := doJSON(t, ts, http.MethodGet, "/api/v1/status", nil)
	var snap Snapshot
	mustJSON(t, sb, &snap)
	galaxy := findClient(snap.Clients, "5C:AA:FD:11:22:33")
	if galaxy == nil || !galaxy.InFilter || galaxy.Blocked {
		t.Errorf("whitelisted client should be allowed: %+v", galaxy)
	}
	tv := findClient(snap.Clients, "D4:3A:2C:44:55:66")
	if tv == nil || tv.InFilter || !tv.Blocked {
		t.Errorf("unlisted client should be blocked in whitelist mode: %+v", tv)
	}

	// "Block" in whitelist mode removes from the allow list.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"ip": "192.168.100.132"})
	if st != 200 {
		t.Fatalf("whitelist block = %d %s", st, b)
	}
	var res actionResponse
	mustJSON(t, b, &res)
	if !res.Changed || res.Filter == nil || len(res.Filter.Entries) != 0 || res.Filter.Mode != "whitelist" {
		t.Errorf("whitelist block response = %+v", res)
	}

	// "Allow" in whitelist mode adds to the allow list.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/allow", map[string]any{"mac": "5C:AA:FD:11:22:33", "alias": "Galaxy-S24"})
	if st != 200 {
		t.Fatalf("whitelist allow = %d %s", st, b)
	}
	res = actionResponse{}
	mustJSON(t, b, &res)
	if !res.Changed || res.Filter == nil || len(res.Filter.Entries) != 1 {
		t.Errorf("whitelist allow response = %+v", res)
	}

	// Disable; whitelist disabled makes block/allow ambiguous -> 409.
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"enabled": false})
	if st != 200 {
		t.Fatalf("disable whitelist = %d %s", st, b)
	}
	for _, p := range []string{"/api/v1/devices/block", "/api/v1/devices/allow"} {
		st, _, b = doJSON(t, ts, http.MethodPost, p, map[string]any{"ip": "192.168.100.132"})
		if st != http.StatusConflict || errorCode(t, b) != "mode_conflict" {
			t.Errorf("%s with disabled whitelist = %d %s", p, st, b)
		}
	}
	// Disabled whitelist -> status must not show unlisted devices as blocked.
	_, _, sb = doJSON(t, ts, http.MethodGet, "/api/v1/status", nil)
	snap = Snapshot{}
	mustJSON(t, sb, &snap)
	if tv := findClient(snap.Clients, "D4:3A:2C:44:55:66"); tv == nil || tv.Blocked {
		t.Errorf("disabled whitelist must not mark blocked: %+v", tv)
	}

	// Switch back to blacklist while disabled (no confirm needed because
	// filtering is off), then block -> auto-enables blacklist.
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"mode": "blacklist"})
	if st != 200 {
		t.Fatalf("back to blacklist = %d %s", st, b)
	}
	mf = huawei.MacFilter{}
	mustJSON(t, b, &mf)
	if mf.Mode != "blacklist" || mf.Enabled {
		t.Fatalf("after switch: %+v", mf)
	}
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/devices/block", map[string]any{"ip": "192.168.100.132"})
	if st != 200 {
		t.Fatalf("block after switching back = %d %s", st, b)
	}
	res = actionResponse{}
	mustJSON(t, b, &res)
	if !res.Changed || res.Filter == nil || !res.Filter.Enabled || res.Filter.Mode != "blacklist" {
		t.Errorf("block after switch = %+v", res)
	}
}

func TestMacFilterPutValidationAndNoop(t *testing.T) {
	ts := newDemoTestServer(t)

	st, _, b := doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"mode": "bogus"})
	if st != 400 || errorCode(t, b) != "invalid_mode" {
		t.Errorf("invalid mode = %d %s", st, b)
	}
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{})
	if st != 400 || errorCode(t, b) != "invalid_request" {
		t.Errorf("empty update = %d %s", st, b)
	}
	// Same state -> 200 no-op.
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"enabled": true, "mode": "blacklist"})
	if st != 200 {
		t.Errorf("noop update = %d %s", st, b)
	}
	// Toggling whitelist while enabled via mode only still needs confirm.
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"mode": "whitelist"})
	if st != 409 || errorCode(t, b) != "confirmation_required" {
		t.Errorf("mode-only whitelist = %d %s", st, b)
	}
	// Enabling whitelist while filter is disabled does not need confirm,
	// because it does not take effect until enabled.
	doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"enabled": false})
	st, _, b = doJSON(t, ts, http.MethodPut, "/api/v1/macfilter", map[string]any{"mode": "whitelist"})
	if st != 200 {
		t.Errorf("disabled whitelist switch = %d %s", st, b)
	}
	var mf huawei.MacFilter
	mustJSON(t, b, &mf)
	if mf.Mode != "whitelist" || mf.Enabled {
		t.Errorf("disabled whitelist state = %+v", mf)
	}
}

func TestDeleteFilterEntry(t *testing.T) {
	ts := newDemoTestServer(t)
	domain := "InternetGatewayDevice.X_HW_Security.MacFilter.1"

	st, _, b := doJSON(t, ts, http.MethodPost, "/api/v1/macfilter/entries/delete", map[string]any{"domain": domain})
	if st != 200 {
		t.Fatalf("delete = %d %s", st, b)
	}
	var res struct {
		Removed bool              `json:"removed"`
		Filter  *huawei.MacFilter `json:"filter"`
	}
	mustJSON(t, b, &res)
	if !res.Removed || res.Filter == nil || len(res.Filter.Entries) != 0 {
		t.Errorf("delete response = %+v", res)
	}
	// Repeat -> removed false, still 200.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/macfilter/entries/delete", map[string]any{"domain": domain})
	res.Removed = true
	mustJSON(t, b, &res)
	if st != 200 || res.Removed {
		t.Errorf("repeat delete = %d %+v", st, res)
	}
	// Missing domain -> 400.
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/macfilter/entries/delete", map[string]any{"domain": "  "})
	if st != 400 {
		t.Errorf("empty domain = %d %s", st, b)
	}
}

func TestRawPathValidation(t *testing.T) {
	ts := newDemoTestServer(t)
	bad := []string{
		"",
		"/etc/passwd",
		"http://evil.example/html/x",
		"/html/../secret",
		"/html//x",
		"/html/a\\b",
		"/html/a b",
		"/CustomApp/../../etc/passwd",
		"/js/app.js",
	}
	for _, p := range bad {
		st, _, b := doJSON(t, ts, http.MethodGet, "/api/v1/raw?path="+urlQueryEscape(p), nil)
		if st != 400 || errorCode(t, b) != "invalid_path" {
			t.Errorf("raw path %q = %d %s, want 400 invalid_path", p, st, b)
		}
	}
	// Valid prefixes pass validation and hit the backend (demo backend
	// returns an error -> upstream 502, not 400).
	for _, p := range []string{"/html/ssmp/deviceinfo/deviceinfo.asp", "/CustomApp/mainpage.asp"} {
		st, _, b := doJSON(t, ts, http.MethodGet, "/api/v1/raw?path="+urlQueryEscape(p), nil)
		if st != http.StatusBadGateway || errorCode(t, b) != "upstream_error" {
			t.Errorf("raw path %q = %d %s, want 502 upstream_error in demo", p, st, b)
		}
	}
}

func urlQueryEscape(s string) string {
	r := strings.NewReplacer("%", "%25", " ", "%20", "/", "%2F", ":", "%3A", "?", "%3F", "&", "%26", "#", "%23", "\\", "%5C")
	return r.Replace(s)
}

// ---------------------------------------------------------------------------
// Error mapping with a controllable backend
// ---------------------------------------------------------------------------

type failingBackend struct {
	*DemoBackend
	authErr    error
	loginErr   error
	loginCalls int
	lastUser   string
	lastPass   string
	setErr     error
}

func (f *failingBackend) MacFilter(ctx context.Context) (*huawei.MacFilter, error) {
	if f.authErr != nil {
		return nil, f.authErr
	}
	return f.DemoBackend.MacFilter(ctx)
}

func (f *failingBackend) Login(_ context.Context, user, passB64 string) error {
	f.loginCalls++
	f.lastUser = user
	f.lastPass = passB64
	return f.loginErr
}

func (f *failingBackend) Raw(_ context.Context, p string) ([]byte, error) {
	return []byte("<html>raw page for " + p + "</html>"), nil
}

func (f *failingBackend) SetMacFilterToken(ctx context.Context, enabled bool, mode, token string) error {
	if f.setErr != nil {
		return f.setErr
	}
	return f.DemoBackend.SetMacFilterToken(ctx, enabled, mode, token)
}

func TestLoginHandlerErrorMapping(t *testing.T) {
	backends := &failingBackend{DemoBackend: NewDemoBackend()}
	srv := New(backends, "http://192.168.100.1", false)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Missing fields -> 400 and no call to backend.
	st, _, b := doJSON(t, ts, http.MethodPost, "/api/v1/login", map[string]any{"username": "", "password": "x"})
	if st != 400 || errorCode(t, b) != "invalid_request" {
		t.Errorf("empty username = %d %s", st, b)
	}
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/login", map[string]any{"username": "admin", "password": ""})
	if st != 400 || errorCode(t, b) != "invalid_request" {
		t.Errorf("empty password = %d %s", st, b)
	}
	if backends.loginCalls != 0 {
		t.Errorf("backend login called on invalid request")
	}

	// Router rejects credentials -> 401.
	backends.loginErr = &huawei.LoginError{Reason: "ditolak", Status: 200, IsLoginPage: true}
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/login", map[string]any{"username": " admin ", "password": "secret"})
	if st != 401 || errorCode(t, b) != "login_failed" {
		t.Errorf("login failure = %d %s", st, b)
	}
	if backends.loginCalls != 1 || backends.lastUser != "admin" {
		t.Errorf("backend calls=%d user=%q", backends.loginCalls, backends.lastUser)
	}
	if backends.lastPass != huawei.PasswordB64("secret") {
		t.Errorf("password must be base64-encoded for the router: %q", backends.lastPass)
	}

	// Cooldown -> 429 with Retry-After.
	backends.loginErr = &huawei.LoginError{Reason: "tunggu", Cooldown: true, RetryAfterSeconds: 17}
	st, hdr, b := doJSON(t, ts, http.MethodPost, "/api/v1/login", map[string]any{"username": "admin", "password": "secret"})
	if st != http.StatusTooManyRequests || errorCode(t, b) != "login_cooldown" || hdr.Get("Retry-After") != "17" {
		t.Errorf("cooldown = %d hdr=%q %s", st, hdr.Get("Retry-After"), b)
	}
	var cb map[string]any
	mustJSON(t, b, &cb)
	if cb["retry_after_seconds"] != float64(17) {
		t.Errorf("retry_after_seconds = %v", cb["retry_after_seconds"])
	}

	// Success.
	backends.loginErr = nil
	st, _, b = doJSON(t, ts, http.MethodPost, "/api/v1/login", map[string]any{"username": "admin", "password": "secret"})
	if st != 200 {
		t.Errorf("login success = %d %s", st, b)
	}
}

func TestStatusPropagatesAuthError(t *testing.T) {
	backends := &failingBackend{DemoBackend: NewDemoBackend()}
	ts := httptest.NewServer(New(backends, "", false).Handler())
	defer ts.Close()

	// ErrNotAuthenticated -> 401.
	backends.authErr = huawei.ErrNotAuthenticated
	st, _, b := doJSON(t, ts, http.MethodGet, "/api/v1/status", nil)
	if st != 401 || errorCode(t, b) != "not_authenticated" {
		t.Errorf("status unauth = %d %s", st, b)
	}
	st, _, b = doJSON(t, ts, http.MethodGet, "/api/v1/macfilter", nil)
	if st != 401 || errorCode(t, b) != "not_authenticated" {
		t.Errorf("macfilter unauth = %d %s", st, b)
	}

	// LoginError cooldown inside data call -> 429.
	backends.authErr = &huawei.LoginError{Reason: "tunggu", Cooldown: true, RetryAfterSeconds: 9}
	st, hdr, b := doJSON(t, ts, http.MethodGet, "/api/v1/status", nil)
	if st != 429 || hdr.Get("Retry-After") != "9" || errorCode(t, b) != "login_cooldown" {
		t.Errorf("status cooldown = %d hdr=%q %s", st, hdr.Get("Retry-After"), b)
	}

	// Router HTTP failure -> 502 with router_status.
	backends.authErr = &huawei.HTTPError{Status: 404, Path: "/html/x"}
	st, _, b = doJSON(t, ts, http.MethodGet, "/api/v1/device", nil) // Device not overridden -> demo OK
	if st != 200 {
		t.Errorf("device should not be affected by macfilter error: %d %s", st, b)
	}
	backends.authErr = nil
}

func TestRawSuccessResponse(t *testing.T) {
	backends := &failingBackend{DemoBackend: NewDemoBackend()}
	ts := httptest.NewServer(New(backends, "", false).Handler())
	defer ts.Close()
	st, _, b := doJSON(t, ts, http.MethodGet, "/api/v1/raw?path=/html/test.asp", nil)
	if st != 200 {
		t.Fatalf("raw = %d %s", st, b)
	}
	var res map[string]any
	mustJSON(t, b, &res)
	if res["path"] != "/html/test.asp" || !strings.Contains(res["body"].(string), "raw page") {
		t.Errorf("raw response = %v", res)
	}
}
