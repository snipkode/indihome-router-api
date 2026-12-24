package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

)

type historyEntry struct {
	MAC      string    `json:"mac"`
	Name     string    `json:"name,omitempty"`
	FirstSeen time.Time `json:"first_seen"`
}

type historyStore struct {
	mu        sync.RWMutex
	max       int
	file      string
	samples   []Snapshot
	firstSeen map[string]historyEntry
	notify    notificationConfig
	notifyFile string
}

func newHistoryStore(historyFile, notifyFile string) *historyStore {
	st := &historyStore{
		max:        2000,
		file:       historyFile,
		firstSeen:  map[string]historyEntry{},
		notifyFile: notifyFile,
		notify:     notificationConfig{Events: []string{"new_device", "wan_down", "optical_low"}},
	}
	if data, err := os.ReadFile(historyFile); err == nil {
		var samples []Snapshot
		if json.Unmarshal(data, &samples) == nil {
			st.samples = samples
		}
	}
	if data, err := os.ReadFile(notifyFile); err == nil {
		var cfg notificationConfig
		if json.Unmarshal(data, &cfg) == nil {
			if cfg.Events == nil {
				cfg.Events = st.notify.Events
			}
			st.notify = cfg
		}
	}
	// Rebuild first-seen from stored samples.
	for _, s := range st.samples {
		t, _ := time.Parse(time.RFC3339, s.SampledAt)
		if t.IsZero() {
			t = time.Now()
		}
		for _, c := range s.Clients {
			if c.MAC == "" {
				continue
			}
			if _, ok := st.firstSeen[c.MAC]; !ok {
				st.firstSeen[c.MAC] = historyEntry{MAC: c.MAC, Name: c.Name, FirstSeen: t}
			}
		}
	}
	return st
}

func (st *historyStore) Add(snap *Snapshot) (newDevices []historyEntry) {
	if snap == nil {
		return nil
	}
	t, _ := time.Parse(time.RFC3339, snap.SampledAt)
	if t.IsZero() {
		t = time.Now()
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.samples = append(st.samples, *snap)
	if len(st.samples) > st.max {
		st.samples = st.samples[len(st.samples)-st.max:]
	}
	for _, c := range snap.Clients {
		if c.MAC == "" {
			continue
		}
		if _, ok := st.firstSeen[c.MAC]; !ok {
			entry := historyEntry{MAC: c.MAC, Name: c.Name, FirstSeen: t}
			st.firstSeen[c.MAC] = entry
			newDevices = append(newDevices, entry)
		} else if c.Name != "" {
			e := st.firstSeen[c.MAC]
			e.Name = c.Name
			st.firstSeen[c.MAC] = e
		}
	}
	// Persist asynchronously.
	go st.persist()
	return newDevices
}

func (st *historyStore) persist() {
	st.mu.RLock()
	data, err := json.Marshal(st.samples)
	cfg := st.notify
	st.mu.RUnlock()
	if err == nil {
		_ = os.WriteFile(st.file, data, 0644)
	}
	cdata, err := json.Marshal(cfg)
	if err == nil {
		_ = os.WriteFile(st.notifyFile, cdata, 0644)
	}
}

func (st *historyStore) List(limit int, since string) []Snapshot {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	out := make([]Snapshot, 0, limit)
	for i := len(st.samples) - 1; i >= 0 && len(out) < limit; i-- {
		s := st.samples[i]
		if since != "" {
			if s.SampledAt < since {
				continue
			}
		}
		out = append(out, s)
	}
	// Return chronological order.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (st *historyStore) FirstSeenList(since string) []historyEntry {
	st.mu.RLock()
	defer st.mu.RUnlock()
	out := []historyEntry{}
	for _, e := range st.firstSeen {
		if since != "" {
			if e.FirstSeen.Format(time.RFC3339) < since {
				continue
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FirstSeen.After(out[j].FirstSeen) })
	return out
}

func (st *historyStore) Alerts(snap *Snapshot) []map[string]any {
	if snap == nil {
		return []map[string]any{}
	}
	out := []map[string]any{}
	at := snap.SampledAt
	if snap.Optical != nil {
		for _, r := range snap.Optical.Records {
			if r.LOS != "" && r.LOS != "0" {
				out = append(out, map[string]any{"type": "optical_los", "message": "Sinyal optik terputus (LOS).", "at": at})
			}
			if r.RxDBM != nil && *r.RxDBM < -27 {
				out = append(out, map[string]any{"type": "optical_low", "message": fmt.Sprintf("Sinyal optik lemah: RX %.2f dBm.", *r.RxDBM), "at": at})
			}
		}
	}
	if snap.WAN != nil {
		for _, w := range snap.WAN {
			status := strings.ToLower(strings.TrimSpace(w.ConnectionStatus))
			if status == "" {
				status = strings.ToLower(strings.TrimSpace(w.Status))
			}
			service := strings.ToUpper(strings.TrimSpace(w.Service))
			if service == "INTERNET" && status != "" && status != "connected" && status != "up" {
				out = append(out, map[string]any{"type": "wan_down", "message": fmt.Sprintf("Koneksi internet %s tidak terhubung (%s).", w.Name, w.ConnectionStatus), "at": at})
			}
		}
	}
	return out
}

func (st *historyStore) GetNotify() notificationConfig {
	st.mu.RLock()
	defer st.mu.RUnlock()
	cfg := st.notify
	if cfg.Events == nil {
		cfg.Events = []string{}
	}
	return cfg
}

func (st *historyStore) SetNotify(cfg notificationConfig) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if cfg.Events == nil {
		cfg.Events = st.notify.Events
	}
	st.notify = cfg
}

func (st *historyStore) ClientsCSV(snap *Snapshot) string {
	if snap == nil {
		return ""
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"name", "ip", "mac", "status", "online", "connection", "device_type", "brand", "os", "blocked"})
	for _, c := range snap.Clients {
		_ = w.Write([]string{
			c.Name, c.IP, c.MAC, c.Status, fmt.Sprintf("%t", c.Online),
			c.Connection, c.DeviceType, c.Brand, c.OS, fmt.Sprintf("%t", c.Blocked),
		})
	}
	w.Flush()
	return b.String()
}

func (st *historyStore) Latest() *Snapshot {
	st.mu.RLock()
	defer st.mu.RUnlock()
	if len(st.samples) == 0 {
		return nil
	}
	s := st.samples[len(st.samples)-1]
	return &s
}
