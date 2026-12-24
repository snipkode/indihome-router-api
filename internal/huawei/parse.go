package huawei

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	reIndexPath  = regexp.MustCompile(`WLANConfiguration\.(\d+)`)
	reMAC        = regexp.MustCompile(`^[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){5}$`)
	reIPv4       = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)
	reZero       = regexp.MustCompile(`^-?0+(\.0+)?$`)
	reHWToken    = regexp.MustCompile(`(?i)id\s*=\s*["']?hwonttoken["']?[^>]*?\bvalue\s*=\s*["']([^"']+)["']`)
	reHWTokenTag = regexp.MustCompile(`(?is)<input\b[^>]*\b(?:id|name)\s*=\s*["']?(?:hwonttoken|x\.x_hw_token)["']?[^>]*>`)
	reHTMLValue  = regexp.MustCompile(`(?i)\bvalue\s*=\s*["']([^"']*)["']`)
	reMainToken  = regexp.MustCompile(`MainPageToken\s*=\s*["']([^"']+)["']`)
	reNumSuffix  = regexp.MustCompile(`-?\d+(\.\d+)?`)
	reDigitsOnly = regexp.MustCompile(`^\d+$`)
)

// NormalizeMAC returns an upper-case colon-separated MAC address.
func NormalizeMAC(mac string) string {
	mac = strings.TrimSpace(mac)
	mac = strings.ReplaceAll(mac, "-", ":")
	return strings.ToUpper(mac)
}

// IsValidMAC reports whether mac looks like aa:bb:cc:dd:ee:ff.
func IsValidMAC(mac string) bool {
	return reMAC.MatchString(strings.TrimSpace(mac))
}

// IsZeroMAC reports whether the MAC is the all-zero template value.
func IsZeroMAC(mac string) bool {
	m := NormalizeMAC(mac)
	return m == "" || m == "00:00:00:00:00:00"
}

func arg(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return strings.TrimSpace(args[i])
}

func cleanText(s string) string {
	s = strings.TrimSpace(s)
	if s == "--" {
		return ""
	}
	return s
}

func isPlaceholder(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "--" {
		return true
	}
	return reZero.MatchString(s)
}

func parseFloatPtr(s string) *float64 {
	s = strings.TrimSpace(s)
	if isPlaceholder(s) {
		return nil
	}
	if m := reNumSuffix.FindString(s); m != "" {
		if v, err := strconv.ParseFloat(m, 64); err == nil {
			return &v
		}
	}
	return nil
}

func parseIntPtr(s string) *int {
	s = strings.TrimSpace(s)
	if isPlaceholder(s) {
		return nil
	}
	if m := reNumSuffix.FindString(s); m != "" {
		if v, err := strconv.Atoi(m); err == nil {
			return &v
		}
	}
	return nil
}

func parseInt64(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if m := reNumSuffix.FindString(s); m != "" {
		if v, err := strconv.ParseInt(m, 10, 64); err == nil {
			return v
		}
	}
	return 0
}

func parseUintPtr(s string) *uint64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "--" {
		return nil
	}
	if m := reDigitsOnly.FindString(s); m != "" {
		if v, err := strconv.ParseUint(m, 10, 64); err == nil {
			return &v
		}
	}
	if m := reNumSuffix.FindString(s); m != "" {
		if f, err := strconv.ParseFloat(m, 64); err == nil && f >= 0 {
			v := uint64(f)
			return &v
		}
	}
	return nil
}

func parseBool01(s string) *bool {
	s = strings.ToLower(strings.TrimSpace(s))
	var v bool
	switch s {
	case "1", "true", "yes", "on", "enabled":
		v = true
	case "0", "false", "no", "off", "disabled":
		v = false
	default:
		return nil
	}
	return &v
}

func wlanIndex(path string) (int, bool) {
	m := reIndexPath.FindStringSubmatch(path)
	if len(m) != 2 {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// ---------------------------------------------------------------------------
// Device info
// ---------------------------------------------------------------------------

// ParseDeviceInfo parses /html/ssmp/deviceinfo/deviceinfo.asp.
func ParseDeviceInfo(body string) *DeviceInfo {
	info := &DeviceInfo{Records: []DeviceRecord{}}
	vars := ExtractVars(body)
	if len(vars) > 0 {
		info.Vars = vars
	}
	info.UptimeSeconds = parseInt64(vars["dev_uptime"])
	info.CPUUsed = strings.TrimSpace(vars["cpuUsed"])
	info.MemoryUsed = strings.TrimSpace(vars["memUsed"])

	for _, args := range FindCalls(body, "stDeviceInfo") {
		r := DeviceRecord{
			Path:        cleanText(arg(args, 0)),
			Serial:      cleanText(arg(args, 1)),
			Hardware:    cleanText(arg(args, 2)),
			Firmware:    cleanText(arg(args, 3)),
			Model:       cleanText(arg(args, 4)),
			Vendor:      cleanText(arg(args, 5)),
			Release:     cleanText(arg(args, 6)),
			MAC:         cleanText(arg(args, 7)),
			Description: cleanText(arg(args, 8)),
			Manufacture: cleanText(arg(args, 9)),
			Alias:       cleanText(arg(args, 10)),
		}
		if r.Serial == "" && r.Model == "" && r.Firmware == "" && r.Hardware == "" && r.MAC == "" {
			continue
		}
		info.Records = append(info.Records, r)
	}

	if len(info.Records) == 0 {
		fallback := DeviceRecord{
			Serial:   firstVar(vars, "devSn", "SerialNumber", "serialNumber", "serial", "SN"),
			Hardware: firstVar(vars, "devHwVer", "HardwareVersion", "hwVersion"),
			Firmware: firstVar(vars, "devSwVer", "SoftwareVersion", "swVersion"),
			Model:    firstVar(vars, "devType", "ProductName", "Model", "model"),
			Vendor:   firstVar(vars, "devVendor", "Vendor", "vendor"),
			MAC:      firstVar(vars, "devMac", "MacAddress"),
		}
		if fallback.Serial != "" || fallback.Model != "" || fallback.Firmware != "" || fallback.Hardware != "" {
			info.Records = append(info.Records, fallback)
		}
	}
	return info
}

func firstVar(vars map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := cleanText(vars[k]); v != "" {
			return v
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Optical info
// ---------------------------------------------------------------------------

// ParseOptical parses /html/amp/opticinfo/opticinfo.asp.
func ParseOptical(body string) *OpticalInfo {
	info := &OpticalInfo{Records: []OpticalRecord{}, Stats: []OpticalStat{}}

	for _, args := range FindCalls(body, "stOpticInfo") {
		rec := OpticalRecord{Path: cleanText(arg(args, 0))}
		if len(args) >= 12 {
			rec.Link = cleanText(arg(args, 1))
			rec.TxDBM = parseFloatPtr(arg(args, 2))
			rec.RxDBM = parseFloatPtr(arg(args, 3))
			rec.VoltageMV = parseFloatPtr(arg(args, 4))
			rec.TemperatureC = parseFloatPtr(arg(args, 5))
			rec.BiasMA = parseFloatPtr(arg(args, 6))
			rec.RFRx = parseFloatPtr(arg(args, 7))
			rec.RFOutput = parseFloatPtr(arg(args, 8))
			rec.Vendor = cleanText(arg(args, 9))
			rec.Serial = cleanText(arg(args, 10))
			rec.Date = cleanText(arg(args, 11))
			rec.TxNM = parseFloatPtr(arg(args, 12))
			rec.RxNM = parseFloatPtr(arg(args, 13))
			rec.DistanceKM = parseFloatPtr(arg(args, 14))
			rec.LOS = cleanText(arg(args, 15))
		} else if len(args) >= 7 {
			// Older/simpler layout: (domain, status, txDbm, rxDbm, voltageMv, tempC, biasMa)
			rec.Link = cleanText(arg(args, 1))
			rec.TxDBM = parseFloatPtr(arg(args, 2))
			rec.RxDBM = parseFloatPtr(arg(args, 3))
			rec.VoltageMV = parseFloatPtr(arg(args, 4))
			rec.TemperatureC = parseFloatPtr(arg(args, 5))
			rec.BiasMA = parseFloatPtr(arg(args, 6))
			rec.Raw = args
		} else {
			rec.Raw = args
		}
		info.Records = append(info.Records, rec)
	}

	for _, args := range FindCalls(body, "stStats") {
		st := OpticalStat{Path: cleanText(arg(args, 0))}
		if len(args) >= 8 {
			st.ErrorsSent = parseUintPtr(arg(args, 1))
			st.ErrorsReceived = parseUintPtr(arg(args, 2))
			st.DiscardsReceived = parseUintPtr(arg(args, 3))
			st.BytesSent = parseUintPtr(arg(args, 4))
			st.BytesReceived = parseUintPtr(arg(args, 5))
			st.PacketsSent = parseUintPtr(arg(args, 6))
			st.PacketsReceived = parseUintPtr(arg(args, 7))
		} else {
			st.Raw = args
		}
		info.Stats = append(info.Stats, st)
	}
	return info
}

// ---------------------------------------------------------------------------
// WAN
// ---------------------------------------------------------------------------

const wanPPPoEMinArgs = 44

// containsServiceToken reports whether u contains kw as a standalone token
// (not as part of a longer word such as "InternetGatewayDevice").
func containsServiceToken(u, kw string) bool {
	isLetter := func(c byte) bool { return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') }
	from := 0
	for {
		i := strings.Index(u[from:], kw)
		if i < 0 {
			return false
		}
		i += from
		before := i == 0 || !isLetter(u[i-1])
		after := i+len(kw) >= len(u) || !isLetter(u[i+len(kw)])
		if before && after {
			return true
		}
		from = i + 1
	}
}

func wanServiceFromName(name string) string {
	u := strings.ToUpper(name)
	for _, kw := range []string{"INTERNET", "IPTV", "VOICE", "TR069", "TR-069", "OTHER", "MANAGEMENT", "MOBILE"} {
		if containsServiceToken(u, kw) {
			if kw == "TR-069" {
				return "TR069"
			}
			return kw
		}
	}
	return ""
}

func parseWanPPP(args []string, fixedLayout bool) WANConnection {
	if fixedLayout && len(args) >= wanPPPoEMinArgs {
		w := WANConnection{
			Type:             "PPPoE",
			MAC:              cleanText(arg(args, 4)),
			Status:           cleanText(arg(args, 5)),
			LastError:        cleanText(arg(args, 6)),
			Name:             cleanText(arg(args, 8)),
			ConnectionStatus: cleanText(arg(args, 12)),
			Mode:             cleanText(arg(args, 13)),
			IPAddress:        cleanText(arg(args, 14)),
			Gateway:          cleanText(arg(args, 15)),
			NAT:              cleanText(arg(args, 16)),
			DNS:              cleanText(arg(args, 18)),
			Username:         cleanText(arg(args, 19)),
			DialMode:         cleanText(arg(args, 21)),
			BRAS:             cleanText(arg(args, 38)),
			SessionID:        cleanText(arg(args, 43)),
		}
		if v := parseIntPtr(arg(args, 23)); v != nil {
			w.VLAN = v
		}
		if v := parseIntPtr(arg(args, 37)); v != nil {
			w.MTU = v
		}
		if v := parseIntPtr(arg(args, 40)); v != nil {
			u := int64(*v)
			w.UptimeSeconds = &u
		}
		w.Service = wanServiceFromName(w.Name)
		if w.Service == "" {
			w.Service = wanServiceFromName(w.Username)
		}
		return w
	}
	w := heuristicWAN(args, "PPPoE")
	return w
}

func parseWanIP(args []string) WANConnection {
	return heuristicWAN(args, "IP")
}

// heuristicWAN extracts common fields from a constructor whose positional
// layout is unknown (e.g. WanIP or a different WanPPP schema).
func heuristicWAN(args []string, typ string) WANConnection {
	w := WANConnection{Type: typ, Raw: args}
	var addrs []string
	for _, raw := range args {
		a := cleanText(raw)
		if a == "" {
			continue
		}
		lower := strings.ToLower(a)
		switch {
		case reIPv4.MatchString(a):
			// Skip unspecified addresses and subnet masks / broadcast.
			if !strings.HasPrefix(a, "0.") && !strings.HasPrefix(a, "255.") && !contains(addrs, a) {
				addrs = append(addrs, a)
			}
		case lower == "connected" || lower == "disconnected" || lower == "connecting" || lower == "disconnecting":
			if w.Status == "" || lower == "connected" || lower == "disconnected" {
				w.Status = a
			}
		case strings.Contains(a, "@") && w.Username == "":
			w.Username = a
		case strings.Contains(a, "_VID_") && w.Name == "":
			w.Name = a
		case wanServiceFromName(a) != "":
			if w.Service == "" {
				w.Service = wanServiceFromName(a)
			}
		}
	}
	if len(addrs) > 0 {
		w.IPAddress = addrs[0]
		w.Addresses = addrs
	}
	if w.Service == "" {
		w.Service = wanServiceFromName(w.Name)
	}
	if w.Service == "" {
		w.Service = wanServiceFromName(w.Username)
	}
	if w.Name == "" {
		if w.IPAddress != "" {
			w.Name = typ + " " + w.IPAddress
		}
	}
	return w
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ParseWANCache parses /html/bbsp/common/wan_list_cache_wan.asp.
func ParseWANCache(body string) []WANConnection {
	out := []WANConnection{}
	for _, args := range FindCalls(body, "WanPPP") {
		out = append(out, parseWanPPP(args, true))
	}
	return out
}

// ParseWANList parses the response of POST /html/bbsp/common/getwanlist.asp.
func ParseWANList(body string) []WANConnection {
	out := []WANConnection{}
	for _, call := range ExtractConstructors(body) {
		switch strings.ToLower(call.Name) {
		case "wanppp":
			out = append(out, parseWanPPP(call.Args, true))
		case "wanip":
			out = append(out, parseWanIP(call.Args))
		}
	}
	return out
}

// MergeWAN merges WAN rows from multiple sources, de-duplicating by type+name
// (preferring rows that carry an IP address / more fields).
func MergeWAN(lists ...[]WANConnection) []WANConnection {
	out := []WANConnection{}
	index := map[string]int{}
	for _, list := range lists {
		for _, w := range list {
			key := w.Type + "|" + strings.ToLower(w.Name)
			if w.Name == "" {
				key = w.Type + "|ip:" + w.IPAddress + "|user:" + w.Username
			}
			if i, ok := index[key]; ok {
				if out[i].IPAddress == "" && w.IPAddress != "" {
					out[i] = w
				}
				continue
			}
			index[key] = len(out)
			out = append(out, w)
		}
	}
	return out
}

func mainPageToken(body string) string {
	if m := reMainToken.FindStringSubmatch(body); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// ---------------------------------------------------------------------------
// Clients (LAN devices)
// ---------------------------------------------------------------------------

func statusOnline(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "online", "connected", "active", "up", "1", "true", "enable", "enabled":
		return true
	default:
		return false
	}
}

func looksLikeStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "online", "offline", "connected", "disconnected", "connecting", "disconnecting", "active", "inactive", "up", "down", "1", "0", "true", "false":
		return true
	default:
		return false
	}
}

func looksLikeMAC(s string) bool {
	return reMAC.MatchString(strings.TrimSpace(s))
}

// ParseClientsPTVDF parses responses containing stUserDevInfoPTVDF rows, as
// returned by POST /html/bbsp/userdevinfo/getuserdevinfo.asp.
//
// Two layouts exist in the wild:
//
//	(A) name, type, ip, mac, status, port, time, lease, path, ...
//	(B) name, type, ip, mac, mac2, status, interface, connected_time, lease_time, path
//
// They are distinguished by looking at arguments 4 and 5.
func ParseClientsPTVDF(body string) []Client {
	calls := FindCalls(body, "stUserDevInfoPTVDF")
	out := make([]Client, 0, len(calls))
	for _, args := range calls {
		if len(args) < 8 {
			continue
		}
		var c Client
		a4, a5 := arg(args, 4), arg(args, 5)
		if looksLikeStatus(a4) && !looksLikeMAC(a4) && !looksLikeStatus(a5) {
			// Layout A
			c = Client{
				Name:          cleanText(arg(args, 0)),
				DeviceType:    cleanText(arg(args, 1)),
				IP:            cleanText(arg(args, 2)),
				MAC:           NormalizeMAC(arg(args, 3)),
				Status:        cleanText(a4),
				Connection:    cleanText(a5),
				ConnectedTime: cleanText(arg(args, 6)),
				LeaseTime:     cleanText(arg(args, 7)),
				Source:        "ptvdf",
			}
		} else {
			// Layout B
			c = Client{
				Name:          cleanText(arg(args, 0)),
				DeviceType:    cleanText(arg(args, 1)),
				IP:            cleanText(arg(args, 2)),
				MAC:           NormalizeMAC(arg(args, 3)),
				Status:        cleanText(a5),
				Connection:    cleanText(arg(args, 6)),
				ConnectedTime: cleanText(arg(args, 7)),
				LeaseTime:     cleanText(arg(args, 8)),
				Source:        "ptvdf",
			}
		}
		if IsZeroMAC(c.MAC) {
			continue
		}
		c.Online = statusOnline(c.Status)
		if c.Name == "" {
			c.Name = c.MAC
		}
		out = append(out, c)
	}
	return out
}

// ParseClientsLan parses USERDeviceNew / USERDevice rows, as returned by
// POST /html/bbsp/common/GetLanUserDevInfo.asp.
func ParseClientsLan(body string) []Client {
	calls := FindCalls(body, "USERDeviceNew")
	if len(calls) == 0 {
		calls = FindCalls(body, "USERDevice")
	}
	out := make([]Client, 0, len(calls))
	for _, args := range calls {
		if len(args) < 7 {
			continue
		}
		mac := NormalizeMAC(arg(args, 2))
		if IsZeroMAC(mac) {
			continue
		}
		name := cleanText(arg(args, 9))
		if name == "" {
			name = cleanText(arg(args, 13)) // userDevAlias
		}
		if name == "" {
			name = mac
		}
		c := Client{
			Name:          name,
			IP:            cleanText(arg(args, 1)),
			MAC:           mac,
			Connection:    cleanText(arg(args, 7)),
			DeviceType:    cleanText(arg(args, 5)),
			Status:        cleanText(arg(args, 6)),
			ConnectedTime: cleanText(arg(args, 8)),
			LeaseTime:     cleanText(arg(args, 15)),
			Brand:         cleanText(arg(args, 17)),
			OS:            cleanText(arg(args, 18)),
			Source:        "lan",
		}
		c.Online = statusOnline(c.Status)
		out = append(out, c)
	}
	return out
}

// DedupeClients merges rows belonging to the same device (same MAC), since
// some firmware lists one row per IPv4/IPv6 address.
func DedupeClients(list []Client) []Client {
	out := make([]Client, 0, len(list))
	index := map[string]int{}
	for _, c := range list {
		key := NormalizeMAC(c.MAC)
		if key == "" {
			key = "name:" + c.Name + "|ip:" + c.IP
		}
		i, ok := index[key]
		if !ok {
			index[key] = len(out)
			out = append(out, c)
			continue
		}
		cur := &out[i]
		*cur = mergeClient(*cur, c)
	}
	return out
}

func mergeClient(base, other Client) Client {
	if other.Name != "" && (base.Name == "" || base.Name == base.MAC) {
		base.Name = other.Name
	}
	if base.MAC == "" {
		base.MAC = other.MAC
	}
	if base.IP == "" || (!reIPv4.MatchString(base.IP) && reIPv4.MatchString(other.IP)) {
		base.IP = other.IP
	}
	if base.Status == "" || (!base.Online && other.Online) {
		base.Status = other.Status
	}
	base.Online = base.Online || other.Online
	if base.Connection == "" {
		base.Connection = other.Connection
	}
	if base.DeviceType == "" {
		base.DeviceType = other.DeviceType
	}
	if base.ConnectedTime == "" {
		base.ConnectedTime = other.ConnectedTime
	}
	if base.LeaseTime == "" {
		base.LeaseTime = other.LeaseTime
	}
	if base.Brand == "" {
		base.Brand = other.Brand
	}
	if base.OS == "" {
		base.OS = other.OS
	}
	if base.Source == "" {
		base.Source = other.Source
	}
	return base
}

// ---------------------------------------------------------------------------
// Wi-Fi
// ---------------------------------------------------------------------------

// ParseWiFiList parses wlan_list.asp / wlaninfo.asp for SSID rows
// (stWlanInfo and/or stWlan constructors).
func ParseWiFiList(body string) []WiFiSSID {
	merged := map[int]WiFiSSID{}
	order := []int{}
	add := func(s WiFiSSID) {
		cur, ok := merged[s.Index]
		if !ok {
			merged[s.Index] = s
			order = append(order, s.Index)
			return
		}
		merged[s.Index] = mergeSSID(cur, s)
	}

	for _, args := range FindCalls(body, "stWlanInfo") {
		idx, ok := wlanIndex(arg(args, 0))
		if !ok {
			continue
		}
		s := WiFiSSID{
			Index: idx,
			SSID:  cleanText(arg(args, 2)),
			Band:  normalizeBand(arg(args, 5)),
		}
		add(s)
	}
	for _, args := range FindCalls(body, "stWlan") {
		if len(args) < 4 {
			continue
		}
		idx, ok := wlanIndex(arg(args, 0))
		if !ok {
			continue
		}
		s := WiFiSSID{
			Index:    idx,
			SSID:     cleanText(arg(args, 3)),
			Enabled:  parseBool01(arg(args, 1)),
			Channel:  cleanText(arg(args, 13)),
			Standard: cleanText(arg(args, 15)),
			Hidden:   parseBool01(arg(args, 20)),
			Band:     bandFromRadio(arg(args, 14), idx),
		}
		add(s)
	}

	out := make([]WiFiSSID, 0, len(order))
	for _, idx := range order {
		s := merged[idx]
		if s.SSID == "" && s.Index == 0 {
			continue
		}
		out = append(out, s)
	}
	sortSSIDs(out)
	return out
}

func mergeSSID(base, other WiFiSSID) WiFiSSID {
	if base.SSID == "" {
		base.SSID = other.SSID
	}
	if base.Band == "" {
		base.Band = other.Band
	}
	if base.Channel == "" {
		base.Channel = other.Channel
	}
	if base.Standard == "" {
		base.Standard = other.Standard
	}
	if base.Enabled == nil {
		base.Enabled = other.Enabled
	}
	if base.Hidden == nil {
		base.Hidden = other.Hidden
	}
	return base
}

func normalizeBand(s string) string {
	u := strings.ToUpper(strings.TrimSpace(s))
	switch {
	case u == "":
		return ""
	case strings.HasPrefix(u, "2.4"):
		return "2.4 GHz"
	case strings.HasPrefix(u, "5"):
		return "5 GHz"
	default:
		return cleanText(s)
	}
}

func bandFromRadio(radio string, index int) string {
	switch {
	case strings.HasSuffix(radio, ".1"):
		return "2.4 GHz"
	case strings.HasSuffix(radio, ".2"):
		return "5 GHz"
	case index == 1:
		return "2.4 GHz"
	case index == 5 || index == 2:
		return "5 GHz"
	default:
		return ""
	}
}

func sortSSIDs(list []WiFiSSID) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].Index < list[j-1].Index; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// ParseWlanCounters extracts per-SSID traffic counters (stPacketInfo) from
// /html/amp/wlaninfo/wlaninfo.asp, keyed by WLANConfiguration index.
func ParseWlanCounters(body string) map[int]WiFiSSID {
	out := map[int]WiFiSSID{}
	for _, args := range FindCalls(body, "stPacketInfo") {
		idx, ok := wlanIndex(arg(args, 0))
		if !ok || len(args) < 5 {
			continue
		}
		s := out[idx]
		s.Index = idx
		s.BytesSent = parseUintPtr(arg(args, 1))
		s.PacketsSent = parseUintPtr(arg(args, 2))
		s.BytesReceived = parseUintPtr(arg(args, 3))
		s.PacketsReceived = parseUintPtr(arg(args, 4))
		out[idx] = s
	}
	return out
}

// ParseAssociatedDevices parses stAssociatedDevice rows from
// /html/amp/wlaninfo/getassociateddeviceinfo.asp.
func ParseAssociatedDevices(body string) []WiFiStation {
	calls := FindCalls(body, "stAssociatedDevice")
	out := make([]WiFiStation, 0, len(calls))
	for _, args := range calls {
		mac := NormalizeMAC(arg(args, 1))
		if IsZeroMAC(mac) {
			continue
		}
		st := WiFiStation{
			MAC:           mac,
			UptimeSeconds: parseUintPtr(arg(args, 2)),
			RxRateMbps:    parseFloatPtr(arg(args, 3)),
			TxRateMbps:    parseFloatPtr(arg(args, 4)),
			RSSIDBM:       parseIntPtr(arg(args, 5)),
			NoiseDBM:      parseIntPtr(arg(args, 6)),
			SNRDB:         parseIntPtr(arg(args, 7)),
			SignalQuality: parseIntPtr(arg(args, 8)),
			Mode:          cleanText(arg(args, 9)),
			IP:            cleanText(arg(args, 13)),
			Hostname:      cleanText(arg(args, 14)),
			Antenna:       cleanText(arg(args, 15)),
		}
		if idx, ok := wlanIndex(arg(args, 0)); ok {
			st.WLANIndex = idx
		}
		out = append(out, st)
	}
	return out
}

// ---------------------------------------------------------------------------
// ONT / PON state
// ---------------------------------------------------------------------------

// ParseONTState parses /html/bbsp/common/ontstate.asp.
func ParseONTState(body string) *ONTState {
	st := &ONTState{Records: []ONTRecord{}}
	vars := ExtractVars(body)
	st.PONMode = firstVar(vars, "PonMode", "PONMode", "ponMode")

	for _, call := range ExtractConstructors(body) {
		name := strings.ToLower(call.Name)
		if name != "ontstateinfo" && name != "ontinfo" {
			continue
		}
		args := call.Args
		rec := ONTRecord{
			Path:   cleanText(arg(args, 0)),
			Index:  cleanText(arg(args, 1)),
			Status: cleanText(arg(args, 2)),
		}
		if rec.Status == "" && len(args) >= 2 {
			rec.Status = cleanText(arg(args, len(args)-1))
		}
		st.Records = append(st.Records, rec)
		if st.Status == "" && rec.Status != "" {
			st.Status = rec.Status
		}
	}
	if st.Status == "" {
		st.Status = firstVar(vars, "OntStatus", "ontState", "OntState", "ont_status")
	}
	u := strings.ToUpper(strings.TrimSpace(st.Status))
	st.Online = u == "O5" || u == "O5AUTH"
	return st
}

// ---------------------------------------------------------------------------
// MAC filter
// ---------------------------------------------------------------------------

// ParseMacFilter parses /html/bbsp/macfilter/macfilter.asp.
func ParseMacFilter(body string) *MacFilter {
	mf := &MacFilter{Mode: "blacklist", Entries: []MacFilterEntry{}}
	vars := ExtractVars(body)

	if v, ok := vars["enableFilter"]; ok {
		if b := parseBool01(v); b != nil {
			mf.Enabled = *b
		}
	} else if v := firstVar(vars, "MacFilterRight", "macFilterRight"); v != "" {
		if b := parseBool01(v); b != nil {
			mf.Enabled = *b
		}
	}
	if v, ok := vars["Mode"]; ok {
		if strings.TrimSpace(v) == "1" {
			mf.Mode = "whitelist"
		} else {
			mf.Mode = "blacklist"
		}
	} else if v := firstVar(vars, "MacFilterPolicy", "macFilterPolicy"); v != "" {
		if strings.TrimSpace(v) == "1" {
			mf.Mode = "whitelist"
		} else {
			mf.Mode = "blacklist"
		}
	}

	for _, args := range FindCalls(body, "stMacFilter") {
		if len(args) < 2 {
			continue
		}
		mac := NormalizeMAC(arg(args, 1))
		if mac == "" {
			continue
		}
		mf.Entries = append(mf.Entries, MacFilterEntry{
			Domain: cleanText(arg(args, 0)),
			MAC:    mac,
			Alias:  cleanText(arg(args, 2)),
		})
	}

	mf.Token = extractMacFilterToken(body, vars)
	return mf
}

// extractMacFilterToken pulls the hidden x.X_HW_Token value out of the MAC
// filter page. Firmware variants differ in attribute order and quote style
// (id="hwonttoken", single quotes, value before id, name="x.X_HW_Token"), so
// try a few patterns before falling back to a JS variable.
func extractMacFilterToken(body string, vars map[string]string) string {
	if m := reHWToken.FindStringSubmatch(body); len(m) == 2 {
		if v := strings.TrimSpace(m[1]); v != "" {
			return v
		}
	}
	if tag := reHWTokenTag.FindString(body); tag != "" {
		if m := reHTMLValue.FindStringSubmatch(tag); len(m) == 2 {
			if v := strings.TrimSpace(m[1]); v != "" {
				return v
			}
		}
	}
	return strings.TrimSpace(firstVar(vars, "hwonttoken", "onttoken"))
}
