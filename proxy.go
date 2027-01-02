package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"wordling/internal/logging"
)

const (
	proxySettingKey = "proxy"
	defaultProxyURL = "http://127.0.0.1:7890"
)

// ProxyConfig 是版本更新使用的本地代理配置。
type ProxyConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
}

func defaultProxyConfig() ProxyConfig {
	return ProxyConfig{URL: defaultProxyURL}
}

// normalizeProxyURL 校验并规范化代理地址，未带协议的地址默认按 http 处理。
// 参数 raw 为用户输入，例如 http://127.0.0.1:7890、127.0.0.1:7890、socks5://127.0.0.1:7890。
// 返回：规范化后的代理 URL；为空、协议不支持、缺少主机、带路径或认证信息时返回错误。
func normalizeProxyURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("代理地址不能为空")
	}
	if len(value) > 512 {
		return "", errors.New("代理地址过长")
	}
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("代理地址格式无效: %w", err)
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	switch parsed.Scheme {
	case "http", "https", "socks5":
	default:
		return "", fmt.Errorf("不支持的代理协议 %q，仅支持 http、https、socks5", parsed.Scheme)
	}
	if parsed.User != nil {
		return "", errors.New("代理地址暂不支持用户名和密码")
	}
	if strings.TrimSpace(parsed.Host) == "" {
		return "", errors.New("代理地址缺少主机名")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", errors.New("代理地址不能包含路径")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("代理地址不能包含查询参数或片段")
	}
	parsed.Path = ""
	parsed.RawPath = ""
	return parsed.String(), nil
}

// normalizeProxyConfig 校验代理配置并规范化地址。
// 参数 config 为前端提交的代理设置。
// 返回：可直接保存的配置；地址无效时返回错误。
func normalizeProxyConfig(config ProxyConfig) (ProxyConfig, error) {
	normalizedURL, err := normalizeProxyURL(config.URL)
	if err != nil {
		return ProxyConfig{}, err
	}
	return ProxyConfig{Enabled: config.Enabled, URL: normalizedURL}, nil
}

// loadProxyConfig 读取代理设置；未设置或已保存值无效时回退到默认值（关闭，127.0.0.1:7890）。
// 参数：无。
// 返回：代理配置；读取设置库失败时返回错误。
func (a *App) loadProxyConfig() (ProxyConfig, error) {
	if a.store == nil {
		return defaultProxyConfig(), nil
	}
	raw, err := a.store.GetSetting(proxySettingKey)
	if err != nil {
		return defaultProxyConfig(), fmt.Errorf("读取代理设置失败: %w", err)
	}
	if strings.TrimSpace(raw) == "" {
		return defaultProxyConfig(), nil
	}
	var config ProxyConfig
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		logging.Warnf("解析代理设置失败，已使用默认值: %v", err)
		return defaultProxyConfig(), nil
	}
	normalized, err := normalizeProxyConfig(config)
	if err != nil {
		logging.Warnf("代理设置无效，已使用默认值: %v", err)
		return defaultProxyConfig(), nil
	}
	return normalized, nil
}

// SetProxyConfig 校验并保存版本更新代理配置，返回后端规范化后的配置。
// 参数 config 包含是否启用和代理地址；地址支持 http/https/socks5。
// 返回：保存后的配置；地址无效、数据库未就绪或写入失败时返回错误。
func (a *App) SetProxyConfig(config ProxyConfig) (ProxyConfig, error) {
	normalized, err := normalizeProxyConfig(config)
	if err != nil {
		return ProxyConfig{}, err
	}
	if a.store == nil {
		return ProxyConfig{}, errors.New("数据库尚未就绪，无法保存代理设置")
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return ProxyConfig{}, fmt.Errorf("编码代理设置失败: %w", err)
	}
	if err := a.store.SetSetting(proxySettingKey, string(raw)); err != nil {
		return ProxyConfig{}, fmt.Errorf("保存代理设置失败: %w", err)
	}
	if normalized.Enabled {
		logging.Infof("本地代理已开启: %s", normalized.URL)
	} else {
		logging.Infof("本地代理已关闭")
	}
	return normalized, nil
}

// newUpdaterHTTPClient 根据代理配置创建版本更新 HTTP 客户端。
// 参数 config 为已校验的代理配置；关闭时返回默认客户端以沿用环境代理设置。
// 返回：可直接用于更新检查/下载的客户端；默认 Transport 类型异常或代理地址无效时返回错误。
func newUpdaterHTTPClient(config ProxyConfig) (*http.Client, error) {
	if !config.Enabled {
		return http.DefaultClient, nil
	}
	proxyURL, err := url.Parse(config.URL)
	if err != nil {
		return nil, fmt.Errorf("解析代理地址失败: %w", err)
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("默认 HTTP 传输不支持配置代理")
	}
	transport := base.Clone()
	transport.Proxy = http.ProxyURL(proxyURL)
	return &http.Client{Transport: transport}, nil
}
