package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestNormalizeProxyURL(t *testing.T) {
	valid := []struct {
		input string
		want  string
	}{
		{"127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"  HTTP://127.0.0.1:7890/  ", "http://127.0.0.1:7890"},
		{"https://localhost:8443", "https://localhost:8443"},
		{"SOCKS5://[::1]:1080", "socks5://[::1]:1080"},
	}
	for _, tt := range valid {
		got, err := normalizeProxyURL(tt.input)
		if err != nil || got != tt.want {
			t.Fatalf("normalizeProxyURL(%q) = %q, %v; want %q, nil", tt.input, got, err, tt.want)
		}
	}

	invalid := []string{
		"",
		"ftp://127.0.0.1:21",
		"http://",
		"http://user:pass@127.0.0.1:7890",
		"http://127.0.0.1:7890/path",
		"http://127.0.0.1:7890?mode=local",
		"http://127.0.0.1:7890#fragment",
		strings.Repeat("a", 513),
	}
	for _, input := range invalid {
		if got, err := normalizeProxyURL(input); err == nil {
			t.Fatalf("normalizeProxyURL(%q) = %q, want error", input, got)
		}
	}
}

func TestProxyConfigPersistsAndRejectsInvalidInput(t *testing.T) {
	a, st := newTestApp(t)

	config, err := a.loadProxyConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled || config.URL != defaultProxyURL {
		t.Fatalf("default proxy = %+v", config)
	}

	saved, err := a.SetProxyConfig(ProxyConfig{Enabled: true, URL: "127.0.0.1:7890"})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Enabled || saved.URL != defaultProxyURL {
		t.Fatalf("normalized proxy = %+v", saved)
	}
	config, err = a.loadProxyConfig()
	if err != nil || config != saved {
		t.Fatalf("loadProxyConfig() = %+v, %v; want %+v", config, err, saved)
	}
	if raw, err := st.GetSetting(proxySettingKey); err != nil || !strings.Contains(raw, `"enabled":true`) {
		t.Fatalf("stored proxy = %q, %v", raw, err)
	}

	if _, err := a.SetProxyConfig(ProxyConfig{Enabled: true, URL: "ftp://127.0.0.1:21"}); err == nil {
		t.Fatal("unsupported proxy scheme should be rejected")
	}
	config, err = a.loadProxyConfig()
	if err != nil || config != saved {
		t.Fatalf("invalid save should not overwrite existing config: %+v, %v", config, err)
	}

	if err := st.SetSetting(proxySettingKey, "{not-json"); err != nil {
		t.Fatal(err)
	}
	config, err = a.loadProxyConfig()
	if err != nil || config.Enabled || config.URL != defaultProxyURL {
		t.Fatalf("corrupted stored proxy should fall back to defaults: %+v, %v", config, err)
	}
}

func TestUpdateCheckAndDownloadUseConfiguredProxy(t *testing.T) {
	data := payload()
	rel := makeRelease("v9.9.9", installerAsset(data, "http://updates.invalid/wordling-amd64-installer.exe"))
	var requests []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.String())
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rel)
		case "/wordling-amd64-installer.exe":
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer proxy.Close()

	a, _ := newTestApp(t)
	a.update.endpoint = "http://updates.invalid/releases/latest"
	a.update.dir = t.TempDir()
	if _, err := a.SetProxyConfig(ProxyConfig{Enabled: true, URL: proxy.URL}); err != nil {
		t.Fatal(err)
	}

	info, err := a.CheckUpdate()
	if err != nil {
		t.Fatalf("CheckUpdate through proxy: %v", err)
	}
	if info.LatestVersion != "9.9.9" || !info.HasUpdate {
		t.Fatalf("unexpected update info through proxy: %+v", info)
	}
	if err := a.DownloadUpdate(); err != nil {
		t.Fatalf("DownloadUpdate through proxy: %v", err)
	}
	path, err := a.update.filePath(info)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("downloaded update through proxy content mismatch")
	}
	if len(requests) != 2 {
		t.Fatalf("proxy request count = %d, want 2: %v", len(requests), requests)
	}
	if !strings.Contains(requests[0], "updates.invalid/releases/latest") || !strings.Contains(requests[1], "updates.invalid/wordling-amd64-installer.exe") {
		t.Fatalf("requests did not carry the target URLs through the proxy: %v", requests)
	}
}

func TestUpdateUsesDefaultClientWhenProxyDisabled(t *testing.T) {
	a, _ := newTestApp(t)
	client, err := a.updateHTTPClient()
	if err != nil {
		t.Fatal(err)
	}
	if client != http.DefaultClient {
		t.Fatal("disabled proxy should use http.DefaultClient")
	}
}
