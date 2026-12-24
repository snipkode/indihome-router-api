export interface AuthStatus {
  authenticated: boolean
  has_credentials: boolean
  cooldown_seconds: number
  last_error?: string | null
}

export interface Session extends AuthStatus {
  router_url: string
  demo: boolean
  configured: boolean
}

export interface DeviceRecord {
  path?: string
  serial?: string
  hardware?: string
  firmware?: string
  model?: string
  vendor?: string
  release?: string
  mac?: string
  description?: string
  manufacture?: string
  alias?: string
}

export interface DeviceInfo {
  uptime_seconds: number
  cpu_used?: string
  memory_used?: string
  records: DeviceRecord[]
  vars?: Record<string, string>
}

export interface OpticalRecord {
  path?: string
  link?: string
  tx_dbm?: number
  rx_dbm?: number
  voltage_mv?: number
  temperature_c?: number
  bias_ma?: number
  rf_rx?: number
  rf_output?: number
  vendor?: string
  serial?: string
  date?: string
  tx_nm?: number
  rx_nm?: number
  distance_km?: number
  los?: string
  raw?: string[]
}

export interface OpticalStat {
  path?: string
  errors_sent?: number
  errors_received?: number
  discards_received?: number
  bytes_sent?: number
  bytes_received?: number
  packets_sent?: number
  packets_received?: number
  raw?: string[]
}

export interface OpticalInfo {
  records: OpticalRecord[]
  stats: OpticalStat[]
  warnings?: string[]
}

export interface WANConnection {
  type: string
  name?: string
  service?: string
  status?: string
  connection_status?: string
  mode?: string
  ip_address?: string
  gateway?: string
  nat?: string
  dns?: string
  username?: string
  dial_mode?: string
  vlan?: number
  mtu?: number
  bras?: string
  uptime_seconds?: number
  session_id?: string
  mac?: string
  last_error?: string
  addresses?: string[]
  raw?: string[]
}

export interface Client {
  name: string
  ip?: string
  mac?: string
  status?: string
  online: boolean
  connection?: string
  device_type?: string
  connected_time?: string
  lease_time?: string
  brand?: string
  os?: string
  source?: string
  in_filter: boolean
  blocked: boolean
}

export interface WiFiSSID {
  index: number
  ssid: string
  band?: string
  channel?: string
  standard?: string
  enabled?: boolean
  hidden?: boolean
  bytes_sent?: number
  packets_sent?: number
  bytes_received?: number
  packets_received?: number
}

export interface WiFiStation {
  wlan_index?: number
  ssid?: string
  band?: string
  mac: string
  ip?: string
  hostname?: string
  uptime_seconds?: number
  rx_rate_mbps?: number
  tx_rate_mbps?: number
  rssi_dbm?: number
  noise_dbm?: number
  snr_db?: number
  signal_quality?: number
  mode?: string
  antenna?: string
}

export interface WiFiInfo {
  ssids: WiFiSSID[]
  stations: WiFiStation[]
  warnings?: string[]
}

export interface ONTState {
  status?: string
  pon_mode?: string
  online: boolean
  records: { path?: string; index?: string; status?: string }[]
}

export interface MacFilterEntry {
  domain: string
  mac: string
  alias?: string
}

export interface MacFilter {
  enabled: boolean
  mode: 'blacklist' | 'whitelist' | string
  entries: MacFilterEntry[]
}

export interface Snapshot {
  sampled_at: string
  device?: DeviceInfo | null
  optical?: OpticalInfo | null
  wan?: WANConnection[]
  clients?: Client[]
  wifi?: WiFiInfo | null
  ont?: ONTState | null
  macfilter?: MacFilter | null
  errors?: Record<string, string>
}

export interface ActionResponse {
  changed: boolean
  action?: string
  mac?: string
  message?: string
  filter?: MacFilter
}

export interface DeleteEntryResponse {
  removed: boolean
  filter?: MacFilter
}

export interface Alert {
  type: string
  message: string
  at: string
}

export interface NotificationConfig {
  enabled: boolean
  webhook_url: string
  events: string[]
  quiet_start?: string
  quiet_end?: string
}

export type ViewId =
  | 'overview'
  | 'devices'
  | 'macfilter'
  | 'wan'
  | 'optical'
  | 'wifi'
  | 'system'
  | 'notifications'

export interface ConfirmOptions {
  title: string
  message: string
  confirmLabel?: string
  cancelLabel?: string
  tone?: 'danger' | 'primary'
}
