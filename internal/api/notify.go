package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type notificationConfig struct {
	Enabled    bool     `json:"enabled"`
	WebhookURL string   `json:"webhook_url"`
	Events     []string `json:"events"`
	QuietStart string   `json:"quiet_start,omitempty"`
	QuietEnd   string   `json:"quiet_end,omitempty"`
}

func (c notificationConfig) hasEvent(name string) bool {
	for _, e := range c.Events {
		if strings.EqualFold(strings.TrimSpace(e), name) {
			return true
		}
	}
	return false
}

func (c notificationConfig) validate() error {
	if !c.Enabled {
		return nil
	}
	u := strings.TrimSpace(c.WebhookURL)
	if u == "" {
		return fmt.Errorf("webhook_url wajib diisi bila notifikasi aktif")
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return fmt.Errorf("webhook_url harus diawali http:// atau https://")
	}
	return nil
}

func (c notificationConfig) inQuietHours(now time.Time) bool {
	start := strings.TrimSpace(c.QuietStart)
	end := strings.TrimSpace(c.QuietEnd)
	if start == "" || end == "" {
		return false
	}
	sp, err1 := time.Parse("15:04", start)
	ep, err2 := time.Parse("15:04", end)
	if err1 != nil || err2 != nil {
		return false
	}
	nowMin := now.Hour()*60 + now.Minute()
	startMin := sp.Hour()*60 + sp.Minute()
	endMin := ep.Hour()*60 + ep.Minute()
	if startMin < endMin {
		return nowMin >= startMin && nowMin < endMin
	}
	// Overnight range (e.g. 22:00 - 06:00).
	return nowMin >= startMin || nowMin < endMin
}

func sendWebhook(cfg notificationConfig, payload map[string]any) {
	if !cfg.Enabled || strings.TrimSpace(cfg.WebhookURL) == "" {
		return
	}
	if cfg.inQuietHours(time.Now()) {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	req, err := http.NewRequest(http.MethodPost, cfg.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	client := &http.Client{Timeout: 5 * time.Second}
	go func() {
		resp, err := client.Do(req)
		if err == nil && resp != nil {
			resp.Body.Close()
		}
	}()
}

func (s *Server) dispatchNotifications(newDevices []historyEntry, snap *Snapshot) {
	if s == nil || s.history == nil {
		return
	}
	cfg := s.history.GetNotify()
	if !cfg.Enabled {
		return
	}
	at := ""
	if snap != nil {
		at = snap.SampledAt
	}
	if len(newDevices) > 0 && cfg.hasEvent("new_device") {
		for _, d := range newDevices {
			sendWebhook(cfg, map[string]any{
				"event":     "new_device",
				"mac":       d.MAC,
				"name":      d.Name,
				"first_seen": d.FirstSeen.Format(time.RFC3339),
				"at":        at,
			})
		}
	}
	if snap != nil && cfg.hasEvent("wan_down") {
		for _, w := range snap.WAN {
			status := strings.ToLower(strings.TrimSpace(w.ConnectionStatus))
			if status == "" {
				status = strings.ToLower(strings.TrimSpace(w.Status))
			}
			if strings.ToUpper(strings.TrimSpace(w.Service)) == "INTERNET" && status != "" && status != "connected" && status != "up" {
				sendWebhook(cfg, map[string]any{
					"event":   "wan_down",
					"name":    w.Name,
					"status":  w.ConnectionStatus,
					"at":      at,
				})
			}
		}
	}
	if snap != nil && cfg.hasEvent("optical_low") && snap.Optical != nil {
		for _, r := range snap.Optical.Records {
			if r.LOS != "" && r.LOS != "0" {
				sendWebhook(cfg, map[string]any{"event": "optical_los", "message": "Sinyal optik terputus (LOS).", "at": at})
			} else if r.RxDBM != nil && *r.RxDBM < -27 {
				sendWebhook(cfg, map[string]any{"event": "optical_low", "rx_dbm": *r.RxDBM, "at": at})
			}
		}
	}
}
