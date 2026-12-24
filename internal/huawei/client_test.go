package huawei

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "dG9rZW4rLz0="

type fakeRouter struct {
	t      *testing.T
	server *httptest.Server

	mu            sync.Mutex
	tokenHits     int
	loginHits     int
	tokenRemote   string
	loginRemote   string
	loginForm     url.Values
	loginCookieHd string
	loginReject   bool // return interstitial login page without session cookie
	acceptSID     string
	nextSID       string
	lastCookieHd  string
	pages         map[string]string
	httpHits      map[string]int
	lastCGI       *cgiCall
	cgiCalls      []cgiCall
}

type cgiCall struct {
	Method     string
	RequestURI string
	Path       string
	Query      url.Values
	Form       url.Values
	Cookie     string
}

func newFakeRouter(t *testing.T) *fakeRouter {
	t.Helper()
	f := &fakeRouter{
		t:         t,
		acceptSID: "sid=good:Language:english:id=1",
		nextSID:   "sid=good:Language:english:id=1",
		pages:     map[string]string{},
		httpHits:  map[string]int{},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeRouter) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	switch {
	case r.URL.Path == "/asp/GetRandCount.asp":
		f.tokenHits++
		f.tokenRemote = r.RemoteAddr
		// Huawei firmware sometimes prefixes the token with a UTF-8 BOM.
		_, _ = io.WriteString(w, "\ufeff"+testToken)

	case r.URL.Path == "/login.cgi":
		f.loginHits++
		f.loginRemote = r.RemoteAddr
		_ = r.ParseForm()
		f.loginForm = r.PostForm
		f.loginCookieHd = r.Header.Get("Cookie")
		if f.loginReject {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><title>Waiting...</title></head><body><script>top.location.replace('/'); var pageName = 'index';</script></body></html>`)
			return
		}
		w.Header().Add("Set-Cookie", "Cookie="+f.nextSID+"; path=/")
		_, _ = io.WriteString(w, `OK`)

	case strings.HasPrefix(r.URL.Path, "/html/bbsp/macfilter/") && strings.HasSuffix(r.URL.Path, ".cgi"):
		_ = r.ParseForm()
		f.lastCookieHd = r.Header.Get("Cookie")
		call := cgiCall{
			Method:     r.Method,
			RequestURI: r.RequestURI,
			Path:       r.URL.Path,
			Query:      r.URL.Query(),
			Form:       r.PostForm,
			Cookie:     r.Header.Get("Cookie"),
		}
		f.cgiCalls = append(f.cgiCalls, call)
		f.lastCGI = &call
		_, _ = io.WriteString(w, "OK")

	default:
		f.lastCookieHd = r.Header.Get("Cookie")
		if !f.hasValidSessionLocked(r) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `<html><body><script>top.location.replace('/');</script>Waiting...</body></html>`)
			return
		}
		f.httpHits[r.URL.Path]++
		body, ok := f.pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}
}

func (f *fakeRouter) hasValidSessionLocked(r *http.Request) bool {
	hd := r.Header.Get("Cookie")
	return hd == "Cookie="+f.acceptSID
}

func (f *fakeRouter) url() string { return f.server.URL }

func (f *fakeRouter) counts() (token, login int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenHits, f.loginHits
}

func newTestClient(t *testing.T, base string) *RouterClient {
	t.Helper()
	c, err := NewClient(base, "english", 3*time.Second)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

func TestLoginSameConnectionAndAuthenticatedGet(t *testing.T) {
	f := newFakeRouter(t)
	f.pages["/html/test.asp"] = "hello from router"
	c := newTestClient(t, f.url())

	if err := c.Login(context.Background(), "admin", PasswordB64("s3cr3t")); err != nil {
		t.Fatalf("Login: %v", err)
	}

	f.mu.Lock()
	tokenRemote, loginRemote := f.tokenRemote, f.loginRemote
	form, cookieHd := f.loginForm, f.loginCookieHd
	f.mu.Unlock()

	if tokenRemote == "" || loginRemote == "" {
		t.Fatalf("missing login requests: token=%q login=%q", tokenRemote, loginRemote)
	}
	if tokenRemote != loginRemote {
		t.Errorf("token and login were sent on different TCP connections: %s vs %s", tokenRemote, loginRemote)
	}
	if got := form.Get("UserName"); got != "admin" {
		t.Errorf("UserName = %q", got)
	}
	if got := form.Get("PassWord"); got != base64.StdEncoding.EncodeToString([]byte("s3cr3t")) {
		t.Errorf("PassWord = %q (must be base64)", got)
	}
	if got := form.Get("Language"); got != "english" {
		t.Errorf("Language = %q", got)
	}
	if got := form.Get("x.X_HW_Token"); got != testToken {
		t.Errorf("x.X_HW_Token = %q, want %q", got, testToken)
	}
	if cookieHd != "Cookie=body:Language:english:id=-1" {
		t.Errorf("pre-login Cookie header = %q", cookieHd)
	}
	if form.Get("x.X_HW_Token") != testToken {
		t.Errorf("token not forwarded")
	}

	st := c.AuthStatus()
	if !st.Authenticated || !st.HasCredentials || st.CooldownSeconds != 0 || st.LastError != "" {
		t.Errorf("AuthStatus after login = %+v", st)
	}

	body, err := c.Get(context.Background(), "/html/test.asp")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(body) != "hello from router" {
		t.Errorf("body = %q", body)
	}
	f.mu.Lock()
	gotCookie := f.lastCookieHd
	f.mu.Unlock()
	if !strings.HasPrefix(gotCookie, "Cookie=sid=good") {
		t.Errorf("session cookie not sent: %q", gotCookie)
	}
	if token, login := f.counts(); token != 1 || login != 1 {
		t.Errorf("token/login hits = %d/%d, want 1/1", token, login)
	}
}

func TestLoginFailureSetsCooldownAndNeverRetries(t *testing.T) {
	f := newFakeRouter(t)
	f.loginReject = true
	c := newTestClient(t, f.url())

	err := c.Login(context.Background(), "admin", PasswordB64("wrong"))
	var le *LoginError
	if !errors.As(err, &le) {
		t.Fatalf("err = %v (%T), want *LoginError", err, err)
	}
	if le.Cooldown {
		t.Errorf("first failure should not be marked cooldown")
	}
	if !le.IsLoginPage {
		t.Errorf("login interstitial not detected: %+v", le)
	}
	if !IsAuthError(err) {
		t.Errorf("IsAuthError(login failure) = false")
	}

	st := c.AuthStatus()
	if st.Authenticated || st.HasCredentials {
		t.Errorf("failed login must drop credentials/session: %+v", st)
	}
	if st.CooldownSeconds <= 0 || st.CooldownSeconds > 30 {
		t.Errorf("CooldownSeconds = %d, want 1..30", st.CooldownSeconds)
	}
	if st.LastError == "" {
		t.Errorf("LastError should be recorded")
	}

	// Immediate retry must be refused locally without hitting the router.
	err2 := c.Login(context.Background(), "admin", PasswordB64("wrong"))
	var le2 *LoginError
	if !errors.As(err2, &le2) || !le2.Cooldown || le2.RetryAfterSeconds <= 0 {
		t.Fatalf("second login = %#v, want cooldown LoginError", err2)
	}
	if token, login := f.counts(); token != 1 || login != 1 {
		t.Errorf("cooldown retry contacted router: token/login hits = %d/%d", token, login)
	}

	// Automatic access stays broken until an explicit successful Login.
	if _, err := c.Get(context.Background(), "/html/test.asp"); !errors.Is(err, ErrNotAuthenticated) {
		t.Errorf("Get after failure = %v, want ErrNotAuthenticated", err)
	}
	if token, login := f.counts(); token != 1 || login != 1 {
		t.Errorf("automatic login attempted after failure: token/login hits = %d/%d", token, login)
	}
}

func TestSetCredentialsAutoLoginOnFirstUse(t *testing.T) {
	f := newFakeRouter(t)
	f.pages["/html/test.asp"] = "auto"
	c := newTestClient(t, f.url())
	c.SetCredentials("admin", PasswordB64("pw"))

	st := c.AuthStatus()
	if st.Authenticated || !st.HasCredentials {
		t.Errorf("SetCredentials must not log in yet: %+v", st)
	}
	body, err := c.Get(context.Background(), "/html/test.asp")
	if err != nil || string(body) != "auto" {
		t.Fatalf("Get = %q, %v", body, err)
	}
	if token, login := f.counts(); token != 1 || login != 1 {
		t.Errorf("auto login hits = %d/%d, want 1/1", token, login)
	}
}

func TestSessionExpiryTriggersReLoginAndRetry(t *testing.T) {
	f := newFakeRouter(t)
	f.nextSID = "sid=old:Language:english:id=1"
	f.pages["/html/test.asp"] = "fresh"
	c := newTestClient(t, f.url())

	if err := c.Login(context.Background(), "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("initial Login: %v", err)
	}
	// Router session expires; the next login issues a new sid.
	f.mu.Lock()
	f.acceptSID = "sid=new:Language:english:id=1"
	f.nextSID = "sid=new:Language:english:id=1"
	f.mu.Unlock()

	body, err := c.Get(context.Background(), "/html/test.asp")
	if err != nil {
		t.Fatalf("Get after expiry: %v", err)
	}
	if string(body) != "fresh" {
		t.Errorf("body = %q", body)
	}
	if token, login := f.counts(); token != 2 || login != 2 {
		t.Errorf("expected exactly one re-login: token/login hits = %d/%d, want 2/2", token, login)
	}
}

func TestInterstitialOn200TriggersReLogin(t *testing.T) {
	f := newFakeRouter(t)
	c := newTestClient(t, f.url())
	if err := c.Login(context.Background(), "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// The firmware returns a 200 login page when the session is gone.
	f.mu.Lock()
	f.pages["/html/test.asp"] = `<html><body><input id="txt_Username"></body></html>`
	f.mu.Unlock()
	// The first attempt triggers exactly one refresh; the router still
	// returns the login page, so the call fails as unauthenticated instead of
	// handing HTML to parsers, and it never loops.
	if _, err := c.Get(context.Background(), "/html/test.asp"); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("Get = %v, want ErrNotAuthenticated", err)
	}
	if token, login := f.counts(); token != 2 || login != 2 {
		t.Errorf("relogin count = %d/%d, want 2/2 (single refresh, no retry loop)", token, login)
	}
}

func TestAuthStatusWithoutCredentials(t *testing.T) {
	f := newFakeRouter(t)
	c := newTestClient(t, f.url())
	if _, err := c.Get(context.Background(), "/html/test.asp"); !errors.Is(err, ErrNotAuthenticated) {
		t.Fatalf("Get without creds = %v, want ErrNotAuthenticated", err)
	}
	if token, login := f.counts(); token != 0 || login != 0 {
		t.Errorf("router contacted without credentials: %d/%d", token, login)
	}
	st := c.AuthStatus()
	if st.Authenticated || st.HasCredentials {
		t.Errorf("AuthStatus = %+v", st)
	}
}

func TestLogoutClearsLocalSession(t *testing.T) {
	f := newFakeRouter(t)
	c := newTestClient(t, f.url())
	if err := c.Login(context.Background(), "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("Login: %v", err)
	}
	c.Logout()
	st := c.AuthStatus()
	if st.Authenticated || st.HasCredentials || st.CooldownSeconds != 0 || st.LastError != "" {
		t.Errorf("AuthStatus after Logout = %+v", st)
	}
	if _, err := c.Get(context.Background(), "/html/test.asp"); !errors.Is(err, ErrNotAuthenticated) {
		t.Errorf("Get after Logout = %v", err)
	}
	if token, login := f.counts(); token != 1 || login != 1 {
		t.Errorf("Logout must not trigger router calls: %d/%d", token, login)
	}
}

func TestLoginRawRejectsBadToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/asp/GetRandCount.asp" {
			_, _ = io.WriteString(w, `<html><head><title>Waiting...</title></head><body><script>top.location.replace('/'); var pageName="x";</script></body></html>`)
			return
		}
		t.Errorf("unexpected request %s", r.URL.Path)
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL)
	err := c.Login(context.Background(), "admin", PasswordB64("pw"))
	var le *LoginError
	if !errors.As(err, &le) {
		t.Fatalf("err = %v, want *LoginError", err)
	}
	if le.IsLoginPage != true {
		t.Errorf("expected login page detection: %+v", le)
	}
}

func TestMacFilterPageAndWrites(t *testing.T) {
	f := newFakeRouter(t)
	f.pages["/html/bbsp/macfilter/macfilter.asp"] = `
	var enableFilter = 0;
	var Mode = 0;
	new stMacFilter('InternetGatewayDevice.X_HW_Security.MacFilter.1','aa:bb:cc:dd:ee:ff','HP Printer');
	<input type="hidden" name="x.X_HW_Token" id="hwonttoken" value="` + testToken + `" />
	`
	c := newTestClient(t, f.url())
	if err := c.Login(context.Background(), "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("Login: %v", err)
	}
	ctx := context.Background()

	mf, err := c.MacFilter(ctx)
	if err != nil {
		t.Fatalf("MacFilter: %v", err)
	}
	if mf.Enabled || mf.Mode != "blacklist" || len(mf.Entries) != 1 || mf.Token != testToken {
		t.Fatalf("MacFilter = %+v", mf)
	}

	if err := c.SetMacFilterToken(ctx, true, "blacklist", mf.Token); err != nil {
		t.Fatalf("SetMacFilterToken: %v", err)
	}
	call := f.lastCGICall(t)
	if call.Method != http.MethodPost || call.Path != "/html/bbsp/macfilter/set.cgi" {
		t.Errorf("set.cgi call = %s %s", call.Method, call.Path)
	}
	if !strings.Contains(call.RequestURI, "RequestFile=html/bbsp/macfilter/macfilter.asp") {
		t.Errorf("set.cgi RequestFile must be literal, got %q", call.RequestURI)
	}
	if strings.Contains(strings.ToLower(call.RequestURI), "%2f") {
		t.Errorf("set.cgi RequestFile must not percent-encode '/': %q", call.RequestURI)
	}
	if call.Query.Get("x") != "InternetGatewayDevice.X_HW_Security" {
		t.Errorf("set.cgi x = %q", call.Query.Get("x"))
	}
	if got := call.Form.Get("x.MacFilterRight"); got != "1" {
		t.Errorf("x.MacFilterRight = %q, want 1", got)
	}
	if got := call.Form.Get("x.MacFilterPolicy"); got != "0" {
		t.Errorf("x.MacFilterPolicy = %q, want 0", got)
	}
	if got := call.Form.Get("x.X_HW_Token"); got != testToken {
		t.Errorf("set.cgi token = %q", got)
	}
	if !strings.HasPrefix(call.Cookie, "Cookie=sid=good") {
		t.Errorf("set.cgi cookie = %q", call.Cookie)
	}

	if err := c.AddMacFilterEntry(ctx, "aa-bb-cc-dd-ee-ff", "HP Printer", mf.Token); err != nil {
		t.Fatalf("AddMacFilterEntry: %v", err)
	}
	call = f.lastCGICall(t)
	if call.Path != "/html/bbsp/macfilter/add.cgi" {
		t.Errorf("add.cgi path = %s", call.Path)
	}
	if call.Query.Get("x") != "InternetGatewayDevice.X_HW_Security.MacFilter" {
		t.Errorf("add.cgi x = %q", call.Query.Get("x"))
	}
	if !strings.Contains(call.RequestURI, "RequestFile=html/bbsp/macfilter/macfilter.asp") {
		t.Errorf("add.cgi RequestFile = %q", call.RequestURI)
	}
	if got := call.Form.Get("x.SourceMACAddress"); got != "AA:BB:CC:DD:EE:FF" {
		t.Errorf("x.SourceMACAddress = %q", got)
	}
	if got := call.Form.Get("x.DeviceAlias"); got != "HP Printer" {
		t.Errorf("x.DeviceAlias = %q", got)
	}
	if got := call.Form.Get("x.X_HW_Token"); got != testToken {
		t.Errorf("add.cgi token = %q", got)
	}

	domain := "InternetGatewayDevice.X_HW_Security.MacFilter.1"
	if err := c.RemoveMacFilterEntry(ctx, domain, mf.Token); err != nil {
		t.Fatalf("RemoveMacFilterEntry: %v", err)
	}
	call = f.lastCGICall(t)
	if call.Path != "/html/bbsp/macfilter/del.cgi" {
		t.Errorf("del.cgi path = %s", call.Path)
	}
	if call.Query.Get("x") != "InternetGatewayDevice.X_HW_Security.MacFilter" {
		t.Errorf("del.cgi x = %q", call.Query.Get("x"))
	}
	if _, ok := call.Form[domain]; !ok {
		t.Errorf("del.cgi form missing domain key: %v", call.Form)
	}
	if got := call.Form.Get("x.X_HW_Token"); got != testToken {
		t.Errorf("del.cgi token = %q", got)
	}
	// 4 CGI calls + 1 page read used the same session.
	if got := f.cgiCount(); got != 3 {
		t.Errorf("cgi calls = %d, want 3", got)
	}
}

func (f *fakeRouter) lastCGICall(t *testing.T) cgiCall {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lastCGI == nil {
		t.Fatalf("no CGI call recorded")
	}
	return *f.lastCGI
}

func (f *fakeRouter) cgiCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.cgiCalls)
}

func TestMacFilterValidation(t *testing.T) {
	f := newFakeRouter(t)
	c := newTestClient(t, f.url())
	ctx := context.Background()

	if err := c.Login(ctx, "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cases := []error{
		c.SetMacFilterToken(ctx, true, "bogus", "tok"),
		c.AddMacFilterEntry(ctx, "not-a-mac", "x", "tok"),
		c.RemoveMacFilterEntry(ctx, "", "tok"),
		c.RemoveMacFilterEntry(ctx, "bad&domain", "tok"),
	}
	for i, err := range cases {
		if err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
	if f.cgiCount() != 0 {
		t.Errorf("invalid input should not reach router, got %d CGI calls", f.cgiCount())
	}
}

func TestHighLevelParsingThroughFakeRouter(t *testing.T) {
	f := newFakeRouter(t)
	f.pages["/html/ssmp/deviceinfo/deviceinfo.asp"] = `var dev_uptime = '99'; new stDeviceInfo('p','SN','HW','FW','HG8145V5','Huawei','REL','AA:BB:CC:DD:EE:FF','desc','Huawei','alias');`
	f.pages["/html/amp/opticinfo/opticinfo.asp"] = `new stOpticInfo('p','up','-2.0','-19.5','3300','45','13','--','--','HUAWEI','SER','2026-01-01','1310','1490','1.0','0');`
	f.pages["/html/bbsp/common/ontstate.asp"] = `var PonMode = 'gpon'; new OntStateInfo('p','1','O5');`
	f.pages["/html/bbsp/common/wan_list_cache_wan.asp"] = "new WanPPP(" + jsArgs(pppArgs("1_INTERNET_R_VID_10", "Connected", "Connected", "100.72.1.2", "user@telkom.net")...) + ");"
	f.pages["/html/bbsp/userdevinfo/getuserdevinfo.asp"] = "new stUserDevInfoPTVDF('Phone','Smartphone','192.168.100.132','5C:AA:FD:11:22:33','Online','WLAN','1h','23h','path','');"
	f.pages["/html/amp/common/wlan_list.asp"] = "new stWlanInfo('InternetGatewayDevice.LANDevice.1.WLANConfiguration.1','1','IndiHome-5CAA','0','0','2.4G');"
	f.pages["/html/amp/wlaninfo/wlaninfo.asp"] = "new stPacketInfo('InternetGatewayDevice.LANDevice.1.WLANConfiguration.1','10','2','20','3');"
	f.pages["/html/amp/wlaninfo/getassociateddeviceinfo.asp"] = ""

	c := newTestClient(t, f.url())
	if err := c.Login(context.Background(), "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("Login: %v", err)
	}
	ctx := context.Background()

	dev, err := c.Device(ctx)
	if err != nil || dev.UptimeSeconds != 99 || len(dev.Records) != 1 || dev.Records[0].Model != "HG8145V5" {
		t.Errorf("Device = %+v, err=%v", dev, err)
	}
	opt, err := c.Optical(ctx)
	if err != nil || len(opt.Records) != 1 || opt.Records[0].RxDBM == nil || *opt.Records[0].RxDBM != -19.5 {
		t.Errorf("Optical = %+v, err=%v", opt, err)
	}
	ont, err := c.ONT(ctx)
	if err != nil || !ont.Online || ont.Status != "O5" || ont.PONMode != "gpon" {
		t.Errorf("ONT = %+v, err=%v", ont, err)
	}
	wans, err := c.WAN(ctx)
	if err != nil || len(wans) != 1 || wans[0].IPAddress != "100.72.1.2" {
		t.Errorf("WAN = %+v, err=%v", wans, err)
	}
	clients, err := c.Clients(ctx)
	if err != nil || len(clients) != 1 || clients[0].MAC != "5C:AA:FD:11:22:33" {
		t.Errorf("Clients = %+v, err=%v", clients, err)
	}
	wifi, err := c.WiFi(ctx)
	if err != nil || len(wifi.SSIDs) != 1 || wifi.SSIDs[0].BytesSent == nil || *wifi.SSIDs[0].BytesSent != 10 {
		t.Errorf("WiFi = %+v, err=%v", wifi, err)
	}
}

func TestWANTokenFlow(t *testing.T) {
	f := newFakeRouter(t)
	// Cache page missing (404) => falls back to mainpage token + getwanlist.
	f.pages["/CustomApp/mainpage.asp"] = `var MainPageToken = "tok123";`
	f.pages["/html/bbsp/common/getwanlist.asp"] = "new WanPPP(" + jsArgs(pppArgs("1_INTERNET_R_VID_10", "Connected", "Connected", "100.72.1.2", "user@telkom.net")...) + ");"
	c := newTestClient(t, f.url())
	if err := c.Login(context.Background(), "admin", PasswordB64("pw")); err != nil {
		t.Fatalf("Login: %v", err)
	}
	wans, err := c.WAN(context.Background())
	if err != nil {
		t.Fatalf("WAN fallback: %v", err)
	}
	if len(wans) != 1 || wans[0].IPAddress != "100.72.1.2" {
		t.Errorf("WAN = %+v", wans)
	}
}

// Ensure URL encoding of the password never leaks raw special characters.
func TestPasswordB64SpecialChars(t *testing.T) {
	pw := "p@ss w0rd&+="
	if got := PasswordB64(pw); got != base64.StdEncoding.EncodeToString([]byte(pw)) {
		t.Errorf("PasswordB64 = %q", got)
	}
}

var _ = fmt.Sprintf
