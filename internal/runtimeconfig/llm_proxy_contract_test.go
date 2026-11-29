package runtimeconfig_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
)

func TestLLMProxyRuntimeConfigIsOptionalAndComplete(t *testing.T) {
	environment := validRuntimeEnvironment(privateDataDirectory(t))
	load := func() (runtimeconfig.Config, error) {
		return runtimeconfig.Load(func(key string) string { return environment[key] }, bytes.NewReader(make([]byte, 32)))
	}
	config, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if _, enabled := config.LLMProxy(); enabled {
		t.Fatal("absent LLM Proxy configuration enabled the advisor")
	}
	environment[runtimeconfig.LLMProxyURLEnvironment] = "https://proxy.example.invalid"
	environment[runtimeconfig.LLMProxyTenantKeyEnvironment] = "synthetic-tenant-key"
	environment[runtimeconfig.LLMProxyJevModelEnvironment] = "jev-test"
	environment[runtimeconfig.LLMProxyRequestTimeoutEnvironment] = "45"
	config, err = load()
	if err != nil {
		t.Fatal(err)
	}
	llm, enabled := config.LLMProxy()
	if !enabled || llm.JevModel() != "jev-test" || llm.RequestTimeoutSeconds() != 45 {
		t.Fatal("configured policy was not preserved")
	}
	for name, change := range map[string]func(){
		"missing credential": func() { environment[runtimeconfig.LLMProxyTenantKeyEnvironment] = "" },
		"remote plaintext":   func() { environment[runtimeconfig.LLMProxyURLEnvironment] = "http://proxy.example.invalid" },
		"query": func() {
			environment[runtimeconfig.LLMProxyURLEnvironment] = "https://proxy.example.invalid?key=do-not-print"
		},
		"credential in url": func() { environment[runtimeconfig.LLMProxyURLEnvironment] = "https://do-not-print@example.invalid" },
		"wrong model":       func() { environment[runtimeconfig.LLMProxyJevModelEnvironment] = "gpt-test" },
		"empty host":        func() { environment[runtimeconfig.LLMProxyURLEnvironment] = "https://:443" },
		"endpoint path":     func() { environment[runtimeconfig.LLMProxyURLEnvironment] = "https://proxy.example.invalid/v2" },
		"invalid port":      func() { environment[runtimeconfig.LLMProxyURLEnvironment] = "https://proxy.example.invalid:70000" },
		"fragment": func() {
			environment[runtimeconfig.LLMProxyURLEnvironment] = "https://proxy.example.invalid/#do-not-print"
		},
		"zero timeout":      func() { environment[runtimeconfig.LLMProxyRequestTimeoutEnvironment] = "0" },
		"unbounded timeout": func() { environment[runtimeconfig.LLMProxyRequestTimeoutEnvironment] = "901" },
		"header injection":  func() { environment[runtimeconfig.LLMProxyTenantKeyEnvironment] = "do-not-print\r\nheader" },
	} {
		t.Run(name, func(t *testing.T) {
			environment[runtimeconfig.LLMProxyURLEnvironment] = "https://proxy.example.invalid"
			environment[runtimeconfig.LLMProxyTenantKeyEnvironment] = "synthetic-tenant-key"
			environment[runtimeconfig.LLMProxyJevModelEnvironment] = "jev-test"
			environment[runtimeconfig.LLMProxyRequestTimeoutEnvironment] = "45"
			change()
			_, err := load()
			if runtimeconfig.Code(err) != runtimeconfig.ErrorInvalidLLMProxy || strings.Contains(err.Error(), "do-not-print") {
				t.Fatalf("invalid config was not safely rejected: %v", err)
			}
		})
	}
}
