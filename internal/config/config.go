// Package config loads runtime configuration from environment variables and
// an optional local .env file (real environment variables take precedence).
package config

import (
	"bufio"
	"encoding/base64"
	"os"
	"strings"
	"time"
)

type Config struct {
	RouterURL   string
	Username    string
	PasswordB64 string
	Language    string
	ListenAddr  string
	Demo        bool
	Timeout     time.Duration
	APIKey      string
}

// Load reads configuration from the environment plus optional .env file.
func Load() Config {
	fileVals := map[string]string{}
	envPath := os.Getenv("ENV_FILE")
	if envPath == "" {
		envPath = ".env"
	}
	if vals, err := parseDotEnv(envPath); err == nil {
		fileVals = vals
	}
	get := func(key, def string) string {
		if v, ok := os.LookupEnv(key); ok {
			return strings.TrimSpace(v)
		}
		if v, ok := fileVals[key]; ok {
			return strings.TrimSpace(v)
		}
		return def
	}

	cfg := Config{
		RouterURL:  get("ROUTER_URL", "http://192.168.100.1"),
		Username:   get("ROUTER_USERNAME", "admin"),
		Language:   get("ROUTER_LANGUAGE", "english"),
		ListenAddr: get("LISTEN_ADDR", "127.0.0.1:8787"),
		Demo:       isTruthy(get("ROUTER_DEMO", "")),
		Timeout:    10 * time.Second,
		APIKey:     get("API_KEY", ""),
	}
	if secs := get("ROUTER_TIMEOUT_SECONDS", ""); secs != "" {
		if d, err := time.ParseDuration(secs + "s"); err == nil && d >= time.Second && d <= 120*time.Second {
			cfg.Timeout = d
		}
	}
	if b64 := get("ROUTER_PASSWORD_B64", ""); b64 != "" {
		cfg.PasswordB64 = b64
	} else if pw := get("ROUTER_PASSWORD", ""); pw != "" {
		cfg.PasswordB64 = base64.StdEncoding.EncodeToString([]byte(pw))
	}
	if user := get("ROUTER_USERNAME", "admin"); user != "" {
		cfg.Username = user
	}
	return cfg
}

// HasCredentials reports whether the config includes a username/password pair.
func (c Config) HasCredentials() bool {
	return c.Username != "" && c.PasswordB64 != ""
}

func isTruthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "ya":
		return true
	default:
		return false
	}
}

func parseDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	vals := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if val[0] == '"' && val[len(val)-1] == '"' {
				val = strings.ReplaceAll(val[1:len(val)-1], `\n`, "\n")
				val = strings.ReplaceAll(val, `\"`, `"`)
			} else if val[0] == '\'' && val[len(val)-1] == '\'' {
				val = val[1 : len(val)-1]
			}
		}
		if key != "" {
			vals[key] = val
		}
	}
	return vals, sc.Err()
}
