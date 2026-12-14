package runtimeconfig

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tyemirov/llm-proxy/pkg/llmproxyclient"
)

const (
	LLMProxyURLEnvironment            = "DOWNLOAD_YOUR_DATA_LLM_PROXY_URL"
	LLMProxyTenantKeyEnvironment      = "DOWNLOAD_YOUR_DATA_LLM_PROXY_TENANT_KEY"
	LLMProxyJevModelEnvironment       = "DOWNLOAD_YOUR_DATA_LLM_PROXY_JEV_MODEL"
	LLMProxyRequestTimeoutEnvironment = "DOWNLOAD_YOUR_DATA_LLM_PROXY_REQUEST_TIMEOUT_SECONDS"
	maxLLMProxyTimeoutSeconds         = 900
)

var jevModelPattern = regexp.MustCompile(`^jev-[A-Za-z0-9][A-Za-z0-9._-]{0,119}$`)

// LLMProxyConfig contains the validated server-only Jev advisor policy.
type LLMProxyConfig struct {
	client         llmproxyclient.Config
	model          string
	timeoutSeconds int
}

// ClientConfig supplies the official client's validated connection configuration.
func (config LLMProxyConfig) ClientConfig() llmproxyclient.Config { return config.client }

// JevModel supplies the model selected by the operator.
func (config LLMProxyConfig) JevModel() string { return config.model }

// RequestTimeoutSeconds supplies the configured per-request work budget.
func (config LLMProxyConfig) RequestTimeoutSeconds() int { return config.timeoutSeconds }

// LLMProxy returns the optional private advisor configuration.
func (config Config) LLMProxy() (LLMProxyConfig, bool) {
	return config.llmProxy, config.llmProxyConfigured
}

func loadLLMProxy(lookup func(string) string) (LLMProxyConfig, bool, error) {
	names := []string{LLMProxyURLEnvironment, LLMProxyTenantKeyEnvironment, LLMProxyJevModelEnvironment, LLMProxyRequestTimeoutEnvironment}
	values := make([]string, len(names))
	enabled := false
	for index, name := range names {
		values[index] = lookup(name)
		enabled = enabled || values[index] != ""
	}
	if !enabled {
		return LLMProxyConfig{}, false, nil
	}
	for index, value := range values {
		if value == "" || value != strings.TrimSpace(value) || !utf8.ValidString(value) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return LLMProxyConfig{}, false, fmt.Errorf("validate %s: a nonempty trimmed value is required", names[index])
		}
	}
	baseURL, tenantKey, model := values[0], values[1], values[2]
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Hostname() == "" || len(baseURL) > 2048 || strings.HasSuffix(parsed.Host, ":") || strings.Contains(baseURL, "#") || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") || (parsed.RawPath != "" && parsed.RawPath != "/") || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return LLMProxyConfig{}, false, fmt.Errorf("validate %s: an HTTP loopback or HTTPS origin is required", LLMProxyURLEnvironment)
	}
	if parsed.Scheme == "http" && parsed.Hostname() != "localhost" {
		hostIP := net.ParseIP(parsed.Hostname())
		if hostIP == nil || !hostIP.IsLoopback() {
			return LLMProxyConfig{}, false, fmt.Errorf("validate %s: plaintext connections require a loopback host", LLMProxyURLEnvironment)
		}
	}
	if parsed.Port() != "" {
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || port < 1 || port > 65535 {
			return LLMProxyConfig{}, false, fmt.Errorf("validate %s: invalid port", LLMProxyURLEnvironment)
		}
	}
	if len(tenantKey) > 4096 || strings.IndexFunc(tenantKey, unicode.IsSpace) >= 0 {
		return LLMProxyConfig{}, false, fmt.Errorf("validate %s: a bounded single token is required", LLMProxyTenantKeyEnvironment)
	}
	if !jevModelPattern.MatchString(model) {
		return LLMProxyConfig{}, false, fmt.Errorf("validate %s: a bounded Jev model identifier is required", LLMProxyJevModelEnvironment)
	}
	seconds, err := strconv.Atoi(values[3])
	if err != nil || seconds < 1 || seconds > maxLLMProxyTimeoutSeconds {
		return LLMProxyConfig{}, false, fmt.Errorf("validate %s: whole seconds from 1 through %d are required", LLMProxyRequestTimeoutEnvironment, maxLLMProxyTimeoutSeconds)
	}
	client, err := llmproxyclient.NewConfig(llmproxyclient.ConfigInput{BaseURL: baseURL, Secret: tenantKey})
	if err != nil {
		return LLMProxyConfig{}, false, errors.New("validate LLM Proxy connection: invalid official client configuration")
	}
	return LLMProxyConfig{client: client, model: model, timeoutSeconds: seconds}, true, nil
}
