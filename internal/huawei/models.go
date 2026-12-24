package huawei

// This file contains the JSON-facing data model returned by the router client.
// Every field is optional-ish (omitempty) because firmware variants expose
// slightly different subsets of data.

type DeviceRecord struct {
	Path        string `json:"path,omitempty"`
	Serial      string `json:"serial,omitempty"`
	Hardware    string `json:"hardware,omitempty"`
	Firmware    string `json:"firmware,omitempty"`
	Model       string `json:"model,omitempty"`
	Vendor      string `json:"vendor,omitempty"`
	Release     string `json:"release,omitempty"`
	MAC         string `json:"mac,omitempty"`
	Description string `json:"description,omitempty"`
	Manufacture string `json:"manufacture,omitempty"`
	Alias       string `json:"alias,omitempty"`
}

type DeviceInfo struct {
	UptimeSeconds int64             `json:"uptime_seconds"`
	CPUUsed       string            `json:"cpu_used,omitempty"`
	MemoryUsed    string            `json:"memory_used,omitempty"`
	Records       []DeviceRecord    `json:"records"`
	Vars          map[string]string `json:"vars,omitempty"`
}

type OpticalRecord struct {
	Path         string   `json:"path,omitempty"`
	Link         string   `json:"link,omitempty"`
	TxDBM        *float64 `json:"tx_dbm,omitempty"`
	RxDBM        *float64 `json:"rx_dbm,omitempty"`
	VoltageMV    *float64 `json:"voltage_mv,omitempty"`
	TemperatureC *float64 `json:"temperature_c,omitempty"`
	BiasMA       *float64 `json:"bias_ma,omitempty"`
	RFRx         *float64 `json:"rf_rx,omitempty"`
	RFOutput     *float64 `json:"rf_output,omitempty"`
	Vendor       string   `json:"vendor,omitempty"`
	Serial       string   `json:"serial,omitempty"`
	Date         string   `json:"date,omitempty"`
	TxNM         *float64 `json:"tx_nm,omitempty"`
	RxNM         *float64 `json:"rx_nm,omitempty"`
	DistanceKM   *float64 `json:"distance_km,omitempty"`
	LOS          string   `json:"los,omitempty"`
	Raw          []string `json:"raw,omitempty"`
}

type OpticalStat struct {
	Path             string   `json:"path,omitempty"`
	ErrorsSent       *uint64  `json:"errors_sent,omitempty"`
	ErrorsReceived   *uint64  `json:"errors_received,omitempty"`
	DiscardsReceived *uint64  `json:"discards_received,omitempty"`
	BytesSent        *uint64  `json:"bytes_sent,omitempty"`
	BytesReceived    *uint64  `json:"bytes_received,omitempty"`
	PacketsSent      *uint64  `json:"packets_sent,omitempty"`
	PacketsReceived  *uint64  `json:"packets_received,omitempty"`
	Raw              []string `json:"raw,omitempty"`
}

type OpticalInfo struct {
	Records  []OpticalRecord `json:"records"`
	Stats    []OpticalStat   `json:"stats"`
	Warnings []string        `json:"warnings,omitempty"`
}

type WANConnection struct {
	Type             string   `json:"type"`
	Name             string   `json:"name,omitempty"`
	Service          string   `json:"service,omitempty"`
	Status           string   `json:"status,omitempty"`
	ConnectionStatus string   `json:"connection_status,omitempty"`
	Mode             string   `json:"mode,omitempty"`
	IPAddress        string   `json:"ip_address,omitempty"`
	Gateway          string   `json:"gateway,omitempty"`
	NAT              string   `json:"nat,omitempty"`
	DNS              string   `json:"dns,omitempty"`
	Username         string   `json:"username,omitempty"`
	DialMode         string   `json:"dial_mode,omitempty"`
	VLAN             *int     `json:"vlan,omitempty"`
	MTU              *int     `json:"mtu,omitempty"`
	BRAS             string   `json:"bras,omitempty"`
	UptimeSeconds    *int64   `json:"uptime_seconds,omitempty"`
	SessionID        string   `json:"session_id,omitempty"`
	MAC              string   `json:"mac,omitempty"`
	LastError        string   `json:"last_error,omitempty"`
	Addresses        []string `json:"addresses,omitempty"`
	Raw              []string `json:"raw,omitempty"`
}

type Client struct {
	Name          string `json:"name"`
	IP            string `json:"ip,omitempty"`
	MAC           string `json:"mac,omitempty"`
	Status        string `json:"status,omitempty"`
	Online        bool   `json:"online"`
	Connection    string `json:"connection,omitempty"`
	DeviceType    string `json:"device_type,omitempty"`
	ConnectedTime string `json:"connected_time,omitempty"`
	LeaseTime     string `json:"lease_time,omitempty"`
	Brand         string `json:"brand,omitempty"`
	OS            string `json:"os,omitempty"`
	Source        string `json:"source,omitempty"`
	// Computed by the API layer by cross-referencing the MAC filter list.
	InFilter bool `json:"in_filter"`
	Blocked  bool `json:"blocked"`
}

type WiFiSSID struct {
	Index           int     `json:"index"`
	SSID            string  `json:"ssid"`
	Band            string  `json:"band,omitempty"`
	Channel         string  `json:"channel,omitempty"`
	Standard        string  `json:"standard,omitempty"`
	Enabled         *bool   `json:"enabled,omitempty"`
	Hidden          *bool   `json:"hidden,omitempty"`
	BytesSent       *uint64 `json:"bytes_sent,omitempty"`
	PacketsSent     *uint64 `json:"packets_sent,omitempty"`
	BytesReceived   *uint64 `json:"bytes_received,omitempty"`
	PacketsReceived *uint64 `json:"packets_received,omitempty"`
}

type WiFiStation struct {
	WLANIndex     int      `json:"wlan_index,omitempty"`
	SSID          string   `json:"ssid,omitempty"`
	Band          string   `json:"band,omitempty"`
	MAC           string   `json:"mac"`
	IP            string   `json:"ip,omitempty"`
	Hostname      string   `json:"hostname,omitempty"`
	UptimeSeconds *uint64  `json:"uptime_seconds,omitempty"`
	RxRateMbps    *float64 `json:"rx_rate_mbps,omitempty"`
	TxRateMbps    *float64 `json:"tx_rate_mbps,omitempty"`
	RSSIDBM       *int     `json:"rssi_dbm,omitempty"`
	NoiseDBM      *int     `json:"noise_dbm,omitempty"`
	SNRDB         *int     `json:"snr_db,omitempty"`
	SignalQuality *int     `json:"signal_quality,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	Antenna       string   `json:"antenna,omitempty"`
}

type WiFiInfo struct {
	SSIDs    []WiFiSSID    `json:"ssids"`
	Stations []WiFiStation `json:"stations"`
	Warnings []string      `json:"warnings,omitempty"`
}

type ONTRecord struct {
	Path   string `json:"path,omitempty"`
	Index  string `json:"index,omitempty"`
	Status string `json:"status,omitempty"`
}

type ONTState struct {
	Status  string      `json:"status,omitempty"`
	PONMode string      `json:"pon_mode,omitempty"`
	Online  bool        `json:"online"`
	Records []ONTRecord `json:"records"`
}

type MacFilterEntry struct {
	Domain string `json:"domain"`
	MAC    string `json:"mac"`
	Alias  string `json:"alias,omitempty"`
}

type MacFilter struct {
	Enabled bool             `json:"enabled"`
	Mode    string           `json:"mode"` // "blacklist" or "whitelist"
	Entries []MacFilterEntry `json:"entries"`
	Token   string           `json:"-"`
}
