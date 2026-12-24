package huawei

import (
	"fmt"
	"strings"
	"testing"
)

func jsArgs(args ...string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = "'" + strings.ReplaceAll(strings.ReplaceAll(a, `\`, `\\`), "'", `\'`) + "'"
	}
	return strings.Join(parts, ",")
}

func TestDecodeJSString(t *testing.T) {
	cases := []struct{ in, want string }{
		{`hello`, "hello"},
		{`a\x2eb\x2dc\x3ad`, "a.b-c:d"},
		{`line\nnext`, "line\nnext"},
		{`quote\'here`, "quote'here"},
		{`u\u00e9`, "ué"},
		{`echo\\x`, `echo\x`},
	}
	for _, c := range cases {
		if got := DecodeJSString(c.in); got != c.want {
			t.Errorf("DecodeJSString(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestExtractConstructorsAndVars(t *testing.T) {
	body := `
	var dev_uptime = '12345';
	var cpuUsed = "7%";
	var memUsed = '54%';
	var ProductName = 'HG8145V5';
	var ignored = new Array('x', 'y');
	new stDeviceInfo('InternetGatewayDevice.DeviceInfo','4857\x35443A1B2C3D4','1DAD.A','V5R022C10S160','HG8145V5','Huawei','V5R022C10S160','5C\x3aAA\x3aFD\x3a00\x3a11\x3a22','OptiXstar','Huawei','IndiHome');
	new Array(new stStats('InternetGatewayDevice.X','0','1','2','3','4','5','6'), null);
	`
	calls := FindCalls(body, "stDeviceInfo")
	if len(calls) != 1 {
		t.Fatalf("stDeviceInfo calls = %d, want 1", len(calls))
	}
	if len(calls[0]) != 11 {
		t.Fatalf("args = %d (%q), want 11", len(calls[0]), calls[0])
	}
	if calls[0][1] != "48575443A1B2C3D4" || calls[0][7] != "5C:AA:FD:00:11:22" {
		t.Errorf("escapes not decoded: %q %q", calls[0][1], calls[0][7])
	}
	stats := FindCalls(body, "stStats")
	if len(stats) != 1 || len(stats[0]) != 8 {
		t.Fatalf("nested stStats not found: %#v", stats)
	}
	vars := ExtractVars(body)
	if vars["dev_uptime"] != "12345" || vars["cpuUsed"] != "7%" || vars["memUsed"] != "54%" || vars["ProductName"] != "HG8145V5" {
		t.Errorf("vars = %#v", vars)
	}
	if _, ok := vars["ignored"]; ok {
		t.Errorf("array assignment should be ignored")
	}
	// `new Array(...)` itself must not leak into stDeviceInfo calls.
	if got := len(ExtractConstructors(body)); got != 4 {
		t.Errorf("constructors = %d, want 4 (Array, stDeviceInfo, Array, stStats)", got)
	}
}

func TestParseDeviceInfo(t *testing.T) {
	body := `var dev_uptime = '457920'; var cpuUsed = '7%'; var memUsed = '54%';
	new stDeviceInfo('InternetGatewayDevice.DeviceInfo','48575443A1B2C3D4','1DAD.A','V5R022C10S160','HG8145V5','Huawei','V5R022C10S160','5C:AA:FD:00:11:22','OptiXstar HG8145V5','Huawei','IndiHome');`
	info := ParseDeviceInfo(body)
	if info.UptimeSeconds != 457920 || info.CPUUsed != "7%" || info.MemoryUsed != "54%" {
		t.Errorf("usage/uptime wrong: %+v", info)
	}
	if len(info.Records) != 1 {
		t.Fatalf("records = %d", len(info.Records))
	}
	r := info.Records[0]
	if r.Serial != "48575443A1B2C3D4" || r.Hardware != "1DAD.A" || r.Firmware != "V5R022C10S160" ||
		r.Model != "HG8145V5" || r.Vendor != "Huawei" || r.MAC != "5C:AA:FD:00:11:22" ||
		r.Description != "OptiXstar HG8145V5" || r.Alias != "IndiHome" {
		t.Errorf("device record = %+v", r)
	}
}

func TestParseDeviceInfoFallback(t *testing.T) {
	body := `var devSn = 'SN123'; var devHwVer = '1DAD'; var devSwVer = 'V5R022'; var devType = 'HG8145V5'; var devMac = 'AA:BB:CC:DD:EE:FF'; var ProductName = 'HG8145V5';`
	info := ParseDeviceInfo(body)
	if len(info.Records) != 1 {
		t.Fatalf("fallback records = %d", len(info.Records))
	}
	r := info.Records[0]
	if r.Serial != "SN123" || r.Model != "HG8145V5" || r.Firmware != "V5R022" {
		t.Errorf("fallback record = %+v", r)
	}
}

func TestParseOptical(t *testing.T) {
	args := []string{
		"InternetGatewayDevice.X_HW_DEBUG.AMP.ONT", "up", "-2.38", "-19.84", "3300", "46.5", "13.2",
		"--", "--", "HUAWEI", "48575443A1B2C3D4", "2026-12-24", "1310", "1490", "1.2", "0",
	}
	body := "new stOpticInfo(" + jsArgs(args...) + ");\nnew stStats(" + jsArgs("InternetGatewayDevice.X_HW_DEBUG.AMP.ONT", "0", "0", "0", "182734400", "1284930212", "412338", "1012387") + ");"
	info := ParseOptical(body)
	if len(info.Records) != 1 || len(info.Stats) != 1 {
		t.Fatalf("records=%d stats=%d", len(info.Records), len(info.Stats))
	}
	r := info.Records[0]
	if r.Link != "up" || r.RxDBM == nil || *r.RxDBM != -19.84 || r.TxDBM == nil || *r.TxDBM != -2.38 {
		t.Errorf("optical power wrong: %+v", r)
	}
	if r.TemperatureC == nil || *r.TemperatureC != 46.5 || r.VoltageMV == nil || *r.VoltageMV != 3300 {
		t.Errorf("optical env wrong: %+v", r)
	}
	if r.RFRx != nil || r.RFOutput != nil {
		t.Errorf("'--' placeholders should stay nil")
	}
	if r.LOS != "0" || r.Serial != "48575443A1B2C3D4" || r.Vendor != "HUAWEI" {
		t.Errorf("optical meta wrong: %+v", r)
	}
	if r.DistanceKM == nil || *r.DistanceKM != 1.2 {
		t.Errorf("distance = %v", r.DistanceKM)
	}
	st := info.Stats[0]
	if st.BytesReceived == nil || *st.BytesReceived != 1284930212 || st.PacketsSent == nil || *st.PacketsSent != 412338 {
		t.Errorf("stats wrong: %+v", st)
	}
}

func TestParseOpticalLegacyLayout(t *testing.T) {
	body := "new stOpticInfo('InternetGatewayDevice.X','up','2.5','-20.1','3290','41','14.5');"
	info := ParseOptical(body)
	if len(info.Records) != 1 {
		t.Fatalf("records = %d", len(info.Records))
	}
	r := info.Records[0]
	if r.RxDBM == nil || *r.RxDBM != -20.1 || r.Link != "up" || r.TemperatureC == nil || *r.TemperatureC != 41 {
		t.Errorf("legacy optical = %+v", r)
	}
}

func pppArgs(name, status, connStatus, ip, username string) []string {
	args := make([]string, 44)
	for i := range args {
		args[i] = ""
	}
	args[0] = "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.1"
	args[4] = "5C:AA:FD:00:11:22"
	args[5] = status
	args[6] = "0"
	args[8] = name
	args[12] = connStatus
	args[13] = "Route"
	args[14] = ip
	args[15] = "100.72.0.1"
	args[16] = "Enabled"
	args[18] = "118.98.44.10, 118.98.44.11"
	args[19] = username
	args[21] = "Auto"
	args[23] = "10"
	args[37] = "1492"
	args[38] = "100.72.0.1"
	args[40] = "457200"
	args[43] = "DEMO-0001"
	return args
}

func TestParseWAN(t *testing.T) {
	ppp := "new WanPPP(" + jsArgs(pppArgs("1_INTERNET_R_VID_10", "Connected", "Connected", "100.72.114.23", "indihome@telkom.net")...) + ");"
	wans := ParseWANCache(ppp)
	if len(wans) != 1 {
		t.Fatalf("wan cache rows = %d", len(wans))
	}
	w := wans[0]
	if w.Type != "PPPoE" || w.Service != "INTERNET" || w.Status != "Connected" || w.IPAddress != "100.72.114.23" {
		t.Errorf("wan ppp wrong: %+v", w)
	}
	if w.VLAN == nil || *w.VLAN != 10 || w.MTU == nil || *w.MTU != 1492 || w.UptimeSeconds == nil || *w.UptimeSeconds != 457200 {
		t.Errorf("wan ppp numbers wrong: %+v", w)
	}
	if w.Gateway != "100.72.0.1" || w.Username != "indihome@telkom.net" || w.SessionID != "DEMO-0001" || w.NAT != "Enabled" {
		t.Errorf("wan ppp fields wrong: %+v", w)
	}

	ipLine := "new WanIP('InternetGatewayDevice.WANDevice.1.WANConnectionDevice.2.WANIPConnection.1','Connected','2_TR069_R_VID_46','10.20.30.40','255.255.255.255','10.20.30.1','10.20.30.1','10.20.30.2');"
	list := ParseWANList(ipLine)
	if len(list) != 1 {
		t.Fatalf("wan ip rows = %d", len(list))
	}
	ip := list[0]
	if ip.Type != "IP" || ip.Status != "Connected" || ip.IPAddress != "10.20.30.40" || ip.Service != "TR069" || ip.Name != "2_TR069_R_VID_46" {
		t.Errorf("wan ip wrong: %+v", ip)
	}
	if len(ip.Addresses) != 3 {
		t.Errorf("addresses = %v", ip.Addresses)
	}
}

func TestMergeWAN(t *testing.T) {
	a := []WANConnection{{Type: "PPPoE", Name: "1_INTERNET_R_VID_10", Status: "Connected"}}
	b := []WANConnection{{Type: "PPPoE", Name: "1_INTERNET_R_VID_10", Status: "Connected", IPAddress: "100.72.114.23", Username: "x@y"}}
	merged := MergeWAN(a, b)
	if len(merged) != 1 {
		t.Fatalf("merged = %d rows", len(merged))
	}
	if merged[0].IPAddress != "100.72.114.23" {
		t.Errorf("richer row should win: %+v", merged[0])
	}
}

func TestParseClientsPTVDF(t *testing.T) {
	layoutA := "new stUserDevInfoPTVDF('Galaxy-S24','Smartphone','192.168.100.132','5c:aa:fd:11:22:33','Online','WLAN','1h 05m','23h 55m','InternetGatewayDevice.Hosts.Host.1','');"
	layoutB := "new stUserDevInfoPTVDF('Andi-MacBook-Pro','Laptop','192.168.100.147','AA:BB:CC:11:22:33','AA:BB:CC:11:22:33','Offline','5G','3h 12m','23h 48m','InternetGatewayDevice.Hosts.Host.2');"
	zero := "new stUserDevInfoPTVDF('ghost','','192.168.100.9','00:00:00:00:00:00','Online','LAN','','','');"
	clients := ParseClientsPTVDF(layoutA + layoutB + zero)
	if len(clients) != 2 {
		t.Fatalf("clients = %d, want 2: %+v", len(clients), clients)
	}
	a := clients[0]
	if a.Name != "Galaxy-S24" || a.IP != "192.168.100.132" || a.MAC != "5C:AA:FD:11:22:33" || !a.Online || a.Connection != "WLAN" || a.DeviceType != "Smartphone" || a.ConnectedTime != "1h 05m" || a.LeaseTime != "23h 55m" {
		t.Errorf("layout A wrong: %+v", a)
	}
	b := clients[1]
	if b.Name != "Andi-MacBook-Pro" || b.Online || b.Status != "Offline" || b.Connection != "5G" || b.ConnectedTime != "3h 12m" || b.LeaseTime != "23h 48m" {
		t.Errorf("layout B wrong: %+v", b)
	}
}

func TestParseClientsLanAndDedupe(t *testing.T) {
	args := make([]string, 21)
	args[0] = "InternetGatewayDevice.Hosts.Host.1"
	args[1] = "192.168.100.88"
	args[2] = "d4:3a:2c:44:55:66"
	args[3] = "1"
	args[5] = "Smart TV"
	args[6] = "Online"
	args[7] = "LAN"
	args[8] = "5h 40m"
	args[9] = "SmartTV-RuangTamu"
	args[15] = "19h 20m"
	args[17] = "LG"
	args[18] = "webOS"
	row1 := "new USERDeviceNew(" + jsArgs(args...) + ");"
	// Duplicate row for the same MAC via IPv6 link-local, offline.
	args2 := append([]string(nil), args...)
	args2[1] = "fe80::1"
	args2[6] = "Offline"
	row2 := "new USERDevice('" + strings.Join(args2, "','") + "');"
	row3 := "new USERDeviceNew('InternetGatewayDevice.Hosts.Host.3','192.168.100.200','00:00:00:00:00:00','1','','','Online','LAN','','ghost','','','','','','','','','','','');"

	got := DedupeClients(ParseClientsLan(row1 + row2 + row3))
	if len(got) != 1 {
		t.Fatalf("deduped clients = %d, want 1: %+v", len(got), got)
	}
	c := got[0]
	if c.Name != "SmartTV-RuangTamu" || c.IP != "192.168.100.88" || c.MAC != "D4:3A:2C:44:55:66" || !c.Online || c.Brand != "LG" || c.OS != "webOS" || c.LeaseTime != "19h 20m" {
		t.Errorf("client wrong: %+v", c)
	}
}

func TestParseWiFi(t *testing.T) {
	stWlanInfo := "new stWlanInfo('InternetGatewayDevice.LANDevice.1.WLANConfiguration.1','1','IndiHome-5CAA','0','0','2.4G');"
	stWlanInfo5 := "new stWlanInfo('InternetGatewayDevice.LANDevice.1.WLANConfiguration.5','1','IndiHome-5CAA-5G','0','0','5G');"
	wlan := make([]string, 24)
	wlan[0] = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1"
	wlan[1] = "1"
	wlan[3] = "IndiHome-5CAA"
	wlan[13] = "6"
	wlan[14] = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1"
	wlan[15] = "11n"
	wlan[20] = "0"
	stWlan := "new stWlan(" + jsArgs(wlan...) + ");"
	packets := "new stPacketInfo('InternetGatewayDevice.LANDevice.1.WLANConfiguration.1','98451200','231002','1344851200','1102938');"

	ssids := ParseWiFiList(stWlanInfo + stWlanInfo5 + stWlan)
	if len(ssids) != 2 {
		t.Fatalf("ssids = %d, want 2: %+v", len(ssids), ssids)
	}
	if ssids[0].Index != 1 || ssids[0].SSID != "IndiHome-5CAA" || ssids[0].Band != "2.4 GHz" || ssids[0].Channel != "6" || ssids[0].Standard != "11n" {
		t.Errorf("ssid 1 wrong: %+v", ssids[0])
	}
	if ssids[0].Enabled == nil || !*ssids[0].Enabled || ssids[0].Hidden == nil || *ssids[0].Hidden {
		t.Errorf("ssid 1 bools wrong: %+v", ssids[0])
	}
	if ssids[1].Index != 5 || ssids[1].SSID != "IndiHome-5CAA-5G" || ssids[1].Band != "5 GHz" {
		t.Errorf("ssid 5 wrong: %+v", ssids[1])
	}

	counters := ParseWlanCounters(packets)
	c1, ok := counters[1]
	if !ok || c1.BytesSent == nil || *c1.BytesSent != 98451200 || c1.PacketsReceived == nil || *c1.PacketsReceived != 1102938 {
		t.Errorf("counters wrong: %+v", counters)
	}

	assoc := make([]string, 16)
	assoc[0] = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1"
	assoc[1] = "5c:aa:fd:11:22:33"
	assoc[2] = "3900"
	assoc[3] = "300"
	assoc[4] = "286"
	assoc[5] = "-48"
	assoc[6] = "-92"
	assoc[7] = "44"
	assoc[8] = "82"
	assoc[9] = "11n"
	assoc[13] = "192.168.100.132"
	assoc[14] = "Galaxy-S24"
	assoc[15] = "2"
	stations := ParseAssociatedDevices("new stAssociatedDevice(" + jsArgs(assoc...) + ");")
	if len(stations) != 1 {
		t.Fatalf("stations = %d", len(stations))
	}
	st := stations[0]
	if st.WLANIndex != 1 || st.MAC != "5C:AA:FD:11:22:33" || st.RSSIDBM == nil || *st.RSSIDBM != -48 || st.RxRateMbps == nil || *st.RxRateMbps != 300 || st.IP != "192.168.100.132" || st.Hostname != "Galaxy-S24" || st.Antenna != "2" {
		t.Errorf("station wrong: %+v", st)
	}
}

func TestParseONTState(t *testing.T) {
	body := `var PonMode = 'gpon';
	new OntStateInfo('InternetGatewayDevice.X_HW_DEBUG.AMP.ONT', '1', 'O5');`
	st := ParseONTState(body)
	if st.Status != "O5" || st.PONMode != "gpon" || !st.Online || len(st.Records) != 1 {
		t.Errorf("ont state wrong: %+v", st)
	}
	off := ParseONTState(`var PonMode = 'gpon'; new OntStateInfo('InternetGatewayDevice.X_HW_DEBUG.AMP.ONT', '1', 'O1');`)
	if off.Online {
		t.Errorf("O1 should be offline")
	}
}

func TestParseMacFilter(t *testing.T) {
	body := `
	var enableFilter = 1;
	var Mode = 0;
	new stMacFilter('InternetGatewayDevice.X_HW_Security.MacFilter.1','aa:bb:cc:dd:ee:ff','HP Printer');
	new stMacFilter('InternetGatewayDevice.X_HW_Security.MacFilter.2','11-22-33-44-55-66','');
	<input type="hidden" id="hwonttoken" value="dG9rZW4xMjM=" />
	`
	mf := ParseMacFilter(body)
	if !mf.Enabled || mf.Mode != "blacklist" {
		t.Errorf("macfilter header wrong: enabled=%v mode=%q", mf.Enabled, mf.Mode)
	}
	if len(mf.Entries) != 2 {
		t.Fatalf("entries = %d: %+v", len(mf.Entries), mf.Entries)
	}
	if mf.Entries[0].MAC != "AA:BB:CC:DD:EE:FF" || mf.Entries[0].Alias != "HP Printer" || mf.Entries[0].Domain != "InternetGatewayDevice.X_HW_Security.MacFilter.1" {
		t.Errorf("entry 0 wrong: %+v", mf.Entries[0])
	}
	if mf.Entries[1].MAC != "11:22:33:44:55:66" || mf.Entries[1].Alias != "" {
		t.Errorf("entry 1 wrong: %+v", mf.Entries[1])
	}
	if mf.Token != "dG9rZW4xMjM=" {
		t.Errorf("token = %q", mf.Token)
	}

	white := ParseMacFilter(`var enableFilter = 0; var Mode = 1;`)
	if white.Enabled || white.Mode != "whitelist" {
		t.Errorf("whitelist parse wrong: enabled=%v mode=%q", white.Enabled, white.Mode)
	}
	empty := ParseMacFilter(`<html><body>nothing</body></html>`)
	if empty.Mode != "blacklist" || empty.Enabled || len(empty.Entries) != 0 || empty.Token != "" {
		t.Errorf("empty filter should default to disabled blacklist: %+v", empty)
	}

	// Attribute order / quote style varies between firmware builds.
	tokenCases := map[string]string{
		`<input type="hidden" name="x.X_HW_Token" value=" tok1 " id="hwonttoken">`: "tok1",
		`<input value='tok2' type='hidden' id='hwonttoken' name='x.X_HW_Token' />`: "tok2",
		`<INPUT TYPE="HIDDEN" ID="HWONTTOKEN" VALUE="tok3">`:                       "tok3",
		`<input type="hidden" name="x.X_HW_Token" value="tok4">`:                   "tok4",
		`<script>var hwonttoken = "tok5";</script>`:                                "tok5",
		`<input type="hidden" id="hwonttoken" value="">`:                           "",
	}
	for body, want := range tokenCases {
		if got := ParseMacFilter(body).Token; got != want {
			t.Errorf("token for %q = %q, want %q", body, got, want)
		}
	}
}

func TestMACHelpers(t *testing.T) {
	if got := NormalizeMAC(" aa-bb-cc-dd-ee-ff "); got != "AA:BB:CC:DD:EE:FF" {
		t.Errorf("NormalizeMAC = %q", got)
	}
	if !IsValidMAC("AA:BB:CC:DD:EE:FF") || IsValidMAC("AA:BB:CC:DD:EE") || IsValidMAC("GG:BB:CC:DD:EE:FF") {
		t.Errorf("IsValidMAC broken")
	}
	if !IsZeroMAC("00:00:00:00:00:00") || !IsZeroMAC("") || IsZeroMAC("AA:BB:CC:DD:EE:FF") {
		t.Errorf("IsZeroMAC broken")
	}
}

func TestParseDeviceUpdateConstructorsIgnoreSubstring(t *testing.T) {
	// `renew Foo(...)` must not be treated as `new Foo(...)`.
	calls := ExtractConstructors(`renew stDeviceInfo('a','b'); new stDeviceInfo('x','y');`)
	if len(calls) != 1 || calls[0].Args[0] != "x" {
		t.Errorf("calls = %s", fmt.Sprint(calls))
	}
}
