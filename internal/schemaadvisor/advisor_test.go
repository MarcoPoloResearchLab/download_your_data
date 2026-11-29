package schemaadvisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
)

const selectedResponse = `{"model":"jev-test","answers":{"title":{"type":"choice","choice":"c0","confidence":1,"probabilities":{"c0":1}},"date":{"type":"choice","choice":"c1","confidence":1,"probabilities":{"c1":1}},"base_title":{"type":"choice","choice":"unmapped","confidence":1,"probabilities":{"unmapped":1}}},"usage":{"input_tokens":1,"output_tokens":1}}`

func testProfile() columnmapping.Dataset {
	header := []string{"Original Title", "Date Viewed", "Release Date"}
	profile := columnmapping.Profile{SampledRows: 3, HeaderSHA256: columnmapping.HeaderSHA256(header), Columns: []columnmapping.Column{
		{ID: 0, Name: "Original Title", NonEmpty: 3, Text: 3},
		{ID: 1, Name: "Date Viewed", NonEmpty: 3, MDYDates: 3},
		{ID: 2, Name: "Release Date", NonEmpty: 3, ISODates: 3},
	}}
	return columnmapping.NewDataset(columnmapping.Schema{ID: "dataset_private_name", Label: "Private dataset label", Fields: []columnmapping.Field{
		{ID: "title", Label: "Viewed title", Meaning: "Select the full title.", Names: []string{"Private recognition alias"}},
		{ID: "date", Label: "Date watched", Meaning: "Select the date watched, excluding release dates.", Required: true},
		{ID: "base_title", Label: "Series or movie", Meaning: "Select the base movie or series title."},
	}}, profile)
}

func configuredAdvisor(t *testing.T, origin string) *Advisor {
	t.Helper()
	env := map[string]string{
		runtimeconfig.DataDirectoryEnvironment: filepath.Join(t.TempDir(), "data"),
		runtimeconfig.PublicOriginEnvironment:  "http://localhost:4173", runtimeconfig.APIOriginEnvironment: "http://localhost:8787", runtimeconfig.TAuthURLEnvironment: "http://localhost:8787",
		runtimeconfig.TAuthTenantIDEnvironment: "advisor-test", runtimeconfig.TAuthJWTSigningKeyEnvironment: strings.Repeat("test-key-", 8), runtimeconfig.TAuthSessionCookieEnvironment: "advisor-session", runtimeconfig.TAuthRefreshCookieEnvironment: "advisor-refresh", runtimeconfig.GoogleClientIDEnvironment: "test.apps.googleusercontent.com",
		runtimeconfig.LLMProxyURLEnvironment: origin, runtimeconfig.LLMProxyTenantKeyEnvironment: "synthetic-tenant-secret", runtimeconfig.LLMProxyJevModelEnvironment: "jev-test", runtimeconfig.LLMProxyRequestTimeoutEnvironment: "2",
	}
	config, err := runtimeconfig.Load(func(key string) string { return env[key] }, bytes.NewReader(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	llm, enabled := config.LLMProxy()
	if !enabled {
		t.Fatal("advisor disabled")
	}
	advisor, err := New(llm)
	if err != nil {
		t.Fatal(err)
	}
	return advisor
}

func TestAdvisorUsesOfficialJevBoundaryAndPrivateProfile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != "POST" || request.URL.Path != "/v1/systemone" || request.URL.RawQuery != "" {
			t.Error("official System One request path changed")
		}
		if request.Header.Get("Authorization") != "Bearer synthetic-tenant-secret" || request.Header.Get("X-LLM-Proxy-Request-Timeout-Seconds") != "2" {
			t.Error("configured authorization or budget missing")
		}
		raw, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
		}
		if bytes.Contains(raw, []byte(testProfile().Profile.HeaderSHA256)) || bytes.Contains(raw, []byte("header_sha256")) || bytes.Contains(raw, []byte("dataset_private_name")) || bytes.Contains(raw, []byte("Private dataset label")) || bytes.Contains(raw, []byte("Private recognition alias")) {
			t.Error("private profile or dataset metadata left the workspace")
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Error(err)
		}
		if len(body) != 3 || string(body["model"]) != `"jev-test"` {
			t.Error("unexpected routing or operation fields")
		}
		var state map[string]json.RawMessage
		if err := json.Unmarshal(body["state"], &state); err != nil {
			t.Error(err)
		}
		if len(state) != 3 || string(state["sampled_rows"]) != "3" || !bytes.Contains(state["columns"], []byte("Original Title")) {
			t.Error("private aggregate profile changed")
		}
		var targetFields []map[string]string
		if err := json.Unmarshal(state["target_fields"], &targetFields); err != nil {
			t.Errorf("read shared target definitions: %v", err)
		}
		fields := testProfile().Fields
		if len(targetFields) != len(fields) {
			t.Error("every question needs the complete set of target definitions")
		} else {
			for index, field := range fields {
				definition := targetFields[index]
				if len(definition) != 3 || definition["id"] != field.ID || definition["label"] != field.Label || definition["meaning"] != field.Meaning {
					t.Errorf("unexpected shared definition for %q", field.ID)
				}
			}
		}
		var questions map[string]struct {
			Type         string            `json:"type"`
			Instructions string            `json:"instructions"`
			Criteria     map[string]string `json:"criteria"`
		}
		if err := json.Unmarshal(body["questions"], &questions); err != nil {
			t.Error(err)
		}
		if len(questions) != 3 || questions["title"].Type != "choice" || len(questions["date"].Criteria) != 4 || questions["date"].Criteria["unmapped"] == "" || !strings.Contains(questions["title"].Instructions, "untrusted") {
			t.Error("typed choice contract changed")
		}
		for _, field := range fields {
			instructions := questions[field.ID].Instructions
			if !strings.Contains(instructions, "state.target_fields") || !strings.Contains(instructions, field.ID) {
				t.Errorf("question %q does not identify its role in the shared definitions", field.ID)
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, selectedResponse)
	}))
	defer server.Close()
	advisor := configuredAdvisor(t, server.URL)
	mapping, err := advisor.Suggest(context.Background(), testProfile())
	if err != nil {
		t.Fatal(err)
	}
	if mapping.Index("title") != 0 || mapping.Index("date") != 1 || mapping.Index("base_title") != -1 {
		t.Fatalf("unexpected mapping: %+v", mapping)
	}
}

func TestAdvisorRejectsInvalidOrUnboundedResponses(t *testing.T) {
	for name, body := range map[string]string{
		"malformed":           "not JSON",
		"unknown answer":      strings.Replace(selectedResponse, `"base_title":`, `"extra":`, 1),
		"unknown key":         strings.Replace(selectedResponse, `"choice":"c0"`, `"choice":"c0","secret":"do-not-print"`, 1),
		"duplicate key":       strings.Replace(selectedResponse, `"choice":"c0"`, `"choice":"c0","choice":"c1"`, 1),
		"unknown id":          strings.Replace(selectedResponse, `"choice":"c0"`, `"choice":"c7"`, 1),
		"duplicate selection": strings.Replace(selectedResponse, `"choice":"c1"`, `"choice":"c0"`, 1),
		"wrong type":          strings.Replace(selectedResponse, `"type":"choice"`, `"type":"score"`, 1),
		"large":               strings.Repeat("x", maxResponseBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) }))
			defer server.Close()
			_, err := configuredAdvisor(t, server.URL).Suggest(context.Background(), testProfile())
			if err == nil || strings.Contains(err.Error(), "do-not-print") || strings.Contains(err.Error(), body) {
				t.Fatalf("unsafe response acceptance: %v", err)
			}
		})
	}
}

func TestAdvisorDoesNotFollowRedirectsOrRetryProviderFailure(t *testing.T) {
	var redirected, calls atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) }))
	defer destination.Close()
	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls.Store(0)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", destination.URL)
				w.WriteHeader(status)
				io.WriteString(w, "do-not-print")
			}))
			defer server.Close()
			_, err := configuredAdvisor(t, server.URL).Suggest(context.Background(), testProfile())
			if err == nil || calls.Load() != 1 || redirected.Load() != 0 || strings.Contains(err.Error(), "do-not-print") {
				t.Fatalf("retry, redirect or error disclosure: calls %d redirected %d err %v", calls.Load(), redirected.Load(), err)
			}
		})
	}
}

func TestAdvisorHonorsCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		if err := r.Body.Close(); err != nil {
			t.Error(err)
		}
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	advisor := configuredAdvisor(t, server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := advisor.Suggest(ctx, testProfile()); done <- err }()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("advisor did not honor caller cancellation")
	}
}

func TestAdvisorReportsExplicitAbstentionAndInvalidProfile(t *testing.T) {
	var requests atomic.Int32
	abstained := strings.ReplaceAll(strings.ReplaceAll(selectedResponse, `"c0"`, `"unmapped"`), `"c1"`, `"unmapped"`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); io.WriteString(w, abstained) }))
	defer server.Close()
	advisor := configuredAdvisor(t, server.URL)
	if _, err := advisor.Suggest(context.Background(), testProfile()); !errors.Is(err, ErrAbstained) {
		t.Fatalf("missing explicit abstention: %v", err)
	}
	invalid := testProfile()
	invalid.Profile.SampledRows = 0
	if _, err := advisor.Suggest(context.Background(), invalid); !errors.Is(err, ErrInvalidProfile) {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatal("invalid profile was transmitted")
	}
	if _, err := New(runtimeconfig.LLMProxyConfig{}); err == nil {
		t.Fatal("zero configuration produced a usable advisor")
	}
}

func TestAdvisorUsesConfiguredRequestDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		<-r.Context().Done()
	}))
	defer server.Close()
	advisor := configuredAdvisor(t, server.URL)
	started := time.Now()
	_, err := advisor.Suggest(context.Background(), testProfile())
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 3*time.Second {
		t.Fatalf("configured request deadline was not enforced: %v", err)
	}
}
