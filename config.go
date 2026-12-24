package main

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL  = "https://api.skipcap.io"
	defaultMaxTasks = 100
	defaultWait     = 45
	dashboardURL    = "https://skipcap.io/en/dashboard"
)

type config struct {
	apiKey   string
	baseURL  string
	maxTasks int // 0 means no limit
	window   time.Duration
}

// loadConfig reads the settings; an invalid value stops the server at start.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		apiKey:   strings.TrimSpace(getenv("SKIPCAP_API_KEY")),
		baseURL:  strings.TrimRight(strings.TrimSpace(getenv("SKIPCAP_BASE_URL")), "/"),
		maxTasks: defaultMaxTasks,
		window:   defaultWait * time.Second,
	}
	if cfg.baseURL == "" {
		cfg.baseURL = defaultBaseURL
	}
	base, err := url.Parse(cfg.baseURL)
	// The value is not printed: it may carry a login, also without "//".
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" || base.User != nil || base.Opaque != "" || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return config{}, fmt.Errorf("SKIPCAP_BASE_URL is not a valid address: it must be https://host, without a login, password, query or fragment")
	}
	// The key goes in every request: plain http only to this computer.
	if base.Scheme == "http" && !isLoopbackHost(base.Hostname()) {
		return config{}, fmt.Errorf("SKIPCAP_BASE_URL uses http for %s; only https is allowed, http only for localhost", base.Host)
	}
	if value := strings.TrimSpace(getenv("SKIPCAP_MAX_TASKS")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return config{}, fmt.Errorf("SKIPCAP_MAX_TASKS %q must be a whole number, 0 for no limit", value)
		}
		cfg.maxTasks = n
	}
	if value := strings.TrimSpace(getenv("SKIPCAP_WAIT_SECONDS")); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 10 || n > 280 {
			return config{}, fmt.Errorf("SKIPCAP_WAIT_SECONDS %q must be a whole number from 10 to 280", value)
		}
		cfg.window = time.Duration(n) * time.Second
	}
	return cfg, nil
}

func loadConfigFromEnv() (config, error) { return loadConfig(os.Getenv) }

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Unmap().IsLoopback()
}
