package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"indihome-router-api/internal/huawei"
)

// DemoBackend serves realistic sample data so the dashboard can be previewed
// without a router. Enable with ROUTER_DEMO=1. No network calls are made.
type DemoBackend struct {
	mu      sync.Mutex
	enabled bool
	mode    string
	entries []huawei.MacFilterEntry
	nextID  int
}

func NewDemoBackend() *DemoBackend {
	return &DemoBackend{
		enabled: true,
		mode:    "blacklist",
		entries: []huawei.MacFilterEntry{
			{Domain: "InternetGatewayDevice.X_HW_Security.MacFilter.1", MAC: "5C:AA:FD:11:22:33", Alias: "Galaxy-S24"},
		},
		nextID: 2,
	}
}

func f64(v float64) *float64 { return &v }
func iptr(v int) *int        { return &v }
func u64(v uint64) *uint64   { return &v }
func boolPtr(v bool) *bool   { return &v }

func (d *DemoBackend) AuthStatus() huawei.AuthStatus {
	return huawei.AuthStatus{Authenticated: true, HasCredentials: true}
}

func (d *DemoBackend) Login(context.Context, string, string) error { return nil }

func (d *DemoBackend) Logout() {}

func (d *DemoBackend) Device(context.Context) (*huawei.DeviceInfo, error) {
	return &huawei.DeviceInfo{
		UptimeSeconds: 457920,
		CPUUsed:       "7%",
		MemoryUsed:    "54%",
		Records: []huawei.DeviceRecord{{
			Path:        "InternetGatewayDevice.DeviceInfo",
			Serial:      "48575443A1B2C3D4",
			Hardware:    "1DAD.A",
			Firmware:    "V5R022C10S160",
			Model:       "HG8145V5",
			Vendor:      "Huawei",
			Release:     "V5R022C10S160",
			MAC:         "5C:AA:FD:00:11:22",
			Description: "OptiXstar HG8145V5",
			Alias:       "IndiHome",
		}},
	}, nil
}

func (d *DemoBackend) Optical(context.Context) (*huawei.OpticalInfo, error) {
	return &huawei.OpticalInfo{
		Records: []huawei.OpticalRecord{{
			Path:         "InternetGatewayDevice.X_HW_DEBUG.AMP.ONT",
			Link:         "up",
			TxDBM:        f64(-2.38),
			RxDBM:        f64(-19.84),
			VoltageMV:    f64(3300),
			TemperatureC: f64(46.5),
			BiasMA:       f64(13.2),
			Vendor:       "HUAWEI",
			Serial:       "48575443A1B2C3D4",
			Date:         "2026-12-24",
			TxNM:         f64(1310),
			RxNM:         f64(1490),
			DistanceKM:   f64(1.2),
			LOS:          "0",
		}},
		Stats: []huawei.OpticalStat{{
			Path:            "InternetGatewayDevice.X_HW_DEBUG.AMP.ONT",
			ErrorsSent:      u64(0),
			ErrorsReceived:  u64(0),
			BytesSent:       u64(182734400),
			BytesReceived:   u64(1284930212),
			PacketsSent:     u64(412338),
			PacketsReceived: u64(1012387),
		}},
	}, nil
}

func (d *DemoBackend) WAN(context.Context) ([]huawei.WANConnection, error) {
	return []huawei.WANConnection{
		{
			Type:             "PPPoE",
			Name:             "1_INTERNET_R_VID_10",
			Service:          "INTERNET",
			Status:           "Connected",
			ConnectionStatus: "Connected",
			Mode:             "Route",
			IPAddress:        "100.72.114.23",
			Gateway:          "100.72.0.1",
			NAT:              "Enabled",
			DNS:              "118.98.44.10, 118.98.44.11",
			Username:         "indihome@telkom.net",
			DialMode:         "Auto",
			VLAN:             iptr(10),
			MTU:              iptr(1492),
			BRAS:             "100.72.0.1",
			UptimeSeconds:    func() *int64 { v := int64(457200); return &v }(),
			SessionID:        "DEMO-0001",
			MAC:              "5C:AA:FD:00:11:22",
		},
		{
			Type:             "IP",
			Name:             "2_TR069_R_VID_46",
			Service:          "TR069",
			Status:           "Connected",
			ConnectionStatus: "Connected",
			Mode:             "Route",
			IPAddress:        "10.20.30.40",
			Gateway:          "10.20.30.1",
			NAT:              "Disabled",
			VLAN:             iptr(46),
			MTU:              iptr(1500),
		},
		{
			Type:             "IP",
			Name:             "3_VOICE_R_VID_45",
			Service:          "VOICE",
			Status:           "Disconnected",
			ConnectionStatus: "Disconnected",
			Mode:             "Route",
			VLAN:             iptr(45),
			MTU:              iptr(1500),
		},
	}, nil
}

func (d *DemoBackend) Clients(context.Context) ([]huawei.Client, error) {
	return []huawei.Client{
		{Name: "Andi-MacBook-Pro", IP: "192.168.100.147", MAC: "AA:BB:CC:11:22:33", Status: "Online", Online: true, Connection: "WLAN", DeviceType: "Laptop", ConnectedTime: "3h 12m", LeaseTime: "23h 48m", Brand: "Apple", OS: "macOS", Source: "demo"},
		{Name: "Galaxy-S24", IP: "192.168.100.132", MAC: "5C:AA:FD:11:22:33", Status: "Online", Online: true, Connection: "WLAN", DeviceType: "Smartphone", ConnectedTime: "1h 05m", LeaseTime: "23h 55m", Brand: "Samsung", OS: "Android", Source: "demo"},
		{Name: "SmartTV-RuangTamu", IP: "192.168.100.88", MAC: "D4:3A:2C:44:55:66", Status: "Online", Online: true, Connection: "LAN", DeviceType: "Smart TV", ConnectedTime: "5h 40m", LeaseTime: "19h 20m", Brand: "LG", OS: "webOS", Source: "demo"},
		{Name: "ESP32-Sensor", IP: "192.168.100.201", MAC: "24:6F:28:77:88:99", Status: "Online", Online: true, Connection: "WLAN", DeviceType: "IoT", ConnectedTime: "12h 02m", LeaseTime: "11h 58m", Brand: "Espressif", Source: "demo"},
		{Name: "Printer-HP", IP: "192.168.100.50", MAC: "3C:52:82:AA:BB:CC", Status: "Offline", Online: false, Connection: "LAN", DeviceType: "Printer", LeaseTime: "22h 10m", Brand: "HP", Source: "demo"},
	}, nil
}

func (d *DemoBackend) WiFi(context.Context) (*huawei.WiFiInfo, error) {
	return &huawei.WiFiInfo{
		SSIDs: []huawei.WiFiSSID{
			{Index: 1, SSID: "IndiHome-5CAA", Band: "2.4 GHz", Enabled: boolPtr(true), BytesSent: u64(98451200), PacketsSent: u64(231002), BytesReceived: u64(1344851200), PacketsReceived: u64(1102938)},
			{Index: 5, SSID: "IndiHome-5CAA-5G", Band: "5 GHz", Enabled: boolPtr(true), BytesSent: u64(384512000), PacketsSent: u64(612334), BytesReceived: u64(2844851200), PacketsReceived: u64(2012938)},
		},
		Stations: []huawei.WiFiStation{
			{WLANIndex: 1, SSID: "IndiHome-5CAA", Band: "2.4 GHz", MAC: "5C:AA:FD:11:22:33", IP: "192.168.100.132", Hostname: "Galaxy-S24", UptimeSeconds: u64(3900), RxRateMbps: f64(144.4), TxRateMbps: f64(130), RSSIDBM: iptr(-48), NoiseDBM: iptr(-92), SNRDB: iptr(44), SignalQuality: iptr(82), Mode: "11n", Antenna: "2"},
			{WLANIndex: 1, SSID: "IndiHome-5CAA", Band: "2.4 GHz", MAC: "24:6F:28:77:88:99", IP: "192.168.100.201", Hostname: "ESP32-Sensor", UptimeSeconds: u64(43320), RxRateMbps: f64(72.2), TxRateMbps: f64(72.2), RSSIDBM: iptr(-67), NoiseDBM: iptr(-92), SNRDB: iptr(25), SignalQuality: iptr(58), Mode: "11n", Antenna: "1"},
			{WLANIndex: 5, SSID: "IndiHome-5CAA-5G", Band: "5 GHz", MAC: "AA:BB:CC:11:22:33", IP: "192.168.100.147", Hostname: "Andi-MacBook-Pro", UptimeSeconds: u64(11520), RxRateMbps: f64(866.7), TxRateMbps: f64(780), RSSIDBM: iptr(-52), NoiseDBM: iptr(-95), SNRDB: iptr(43), SignalQuality: iptr(86), Mode: "11ac", Antenna: "2x2"},
		},
	}, nil
}

func (d *DemoBackend) ONT(context.Context) (*huawei.ONTState, error) {
	return &huawei.ONTState{
		Status:  "O5",
		PONMode: "gpon",
		Online:  true,
		Records: []huawei.ONTRecord{{Path: "InternetGatewayDevice.X_HW_DEBUG.AMP.ONT", Index: "1", Status: "O5"}},
	}, nil
}

func (d *DemoBackend) MacFilter(context.Context) (*huawei.MacFilter, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.filterLocked(), nil
}

func (d *DemoBackend) filterLocked() *huawei.MacFilter {
	entries := make([]huawei.MacFilterEntry, len(d.entries))
	copy(entries, d.entries)
	return &huawei.MacFilter{
		Enabled: d.enabled,
		Mode:    d.mode,
		Entries: entries,
		Token:   "demo",
	}
}

func (d *DemoBackend) SetMacFilterToken(_ context.Context, enabled bool, mode, _ string) error {
	if mode != "blacklist" && mode != "whitelist" {
		return fmt.Errorf("mode MAC filter tidak valid: %q", mode)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.enabled = enabled
	d.mode = mode
	return nil
}

func (d *DemoBackend) AddMacFilterEntry(_ context.Context, mac, alias, _ string) error {
	mac = huawei.NormalizeMAC(mac)
	if !huawei.IsValidMAC(mac) {
		return fmt.Errorf("format MAC tidak valid: %q", mac)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.entries {
		if e.MAC == mac {
			return nil
		}
	}
	if d.nextID == 0 {
		d.nextID = len(d.entries) + 1
	}
	d.entries = append(d.entries, huawei.MacFilterEntry{
		Domain: fmt.Sprintf("InternetGatewayDevice.X_HW_Security.MacFilter.%d", d.nextID),
		MAC:    mac,
		Alias:  strings.TrimSpace(alias),
	})
	d.nextID++
	return nil
}

func (d *DemoBackend) RemoveMacFilterEntry(_ context.Context, domain, _ string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, e := range d.entries {
		if strings.EqualFold(e.Domain, domain) {
			d.entries = append(d.entries[:i], d.entries[i+1:]...)
			return nil
		}
	}
	return nil
}

func (d *DemoBackend) Raw(context.Context, string) ([]byte, error) {
	return nil, errors.New("halaman mentah tidak tersedia dalam mode demo")
}
