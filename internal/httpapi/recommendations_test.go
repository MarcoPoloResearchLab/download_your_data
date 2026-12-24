package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix/tmdb"
)

func (client *httpMetadataClient) Crew(_ context.Context, _ string, _ int64, _ int, _ tmdb.Locale) ([]tmdb.Credit, error) {
	return []tmdb.Credit{{PersonID: 17, Name: "Synthetic Writer", Job: "Screenplay"}}, nil
}

func (client *httpMetadataClient) Filmography(_ context.Context, _ int64, _ tmdb.Locale) ([]tmdb.WorkCredit, error) {
	return []tmdb.WorkCredit{{TMDBID: 2004, MediaType: "movie", Title: "Synthetic Discovery", Job: "Writer"}}, nil
}

func TestPrivateRecommendations(testContext *testing.T) {
	config := testRuntimeConfig(testContext)
	handler, err := newApplicationHandlerWithNetflixMetadata(config, slog.New(slog.NewTextHandler(io.Discard, nil)), newHTTPMetadataClient())
	if err != nil {
		testContext.Fatal(err)
	}
	defer handler.Close()
	server := newAuthenticatedTestServer(testContext, config, handler, defaultTestUserID)
	other := newAuthenticatedTestServer(testContext, config, handler, "another-user")
	const path = "/api/viewing-history/recommendations"
	endpoint := server.URL + path
	mutate := func(method, suffix, body string) *http.Response {
		return mutateNetflix(testContext, config, endpoint+suffix, method, "application/json", body)
	}
	type state struct {
		Revision string
		Ratings  []struct{ Title string }
	}
	getState := func(base string) state {
		response := getResponse(testContext, base+path)
		if response.StatusCode != 200 || response.Header.Get("Cache-Control") != "no-store" {
			testContext.Fatalf("state: %d %v", response.StatusCode, response.Header)
		}
		var current state
		decodeResponse(testContext, response, &current)
		return current
	}
	initial := getState(server.URL)
	var matches struct{ Titles []struct{ ID string } }
	decodeResponse(testContext, mutate("POST", "/title-searches", `{"query":"Synthetic Film","locale":"en-US"}`), &matches)
	if len(matches.Titles) != 1 || matches.Titles[0].ID != "tmdb:movie:2001" {
		testContext.Fatalf("matches %+v", matches)
	}
	change := func(revision, value string) *http.Response {
		return mutate("POST", "/rating-edits", fmt.Sprintf(`{"revision":%q,"rating":{"id":"tmdb:movie:2001","season":0,"title":"Synthetic Film","value":%q}}`, revision, value))
	}
	assertRequestError(testContext, change(initial.Revision, "implicit"), 422, "invalid_rating")
	var saved state
	decodeResponse(testContext, change(initial.Revision, "loved"), &saved)
	if saved.Revision == initial.Revision || len(getState(other.URL).Ratings) != 0 || len(getState(server.URL).Ratings) != 1 {
		testContext.Fatal("rating missing or shared")
	}
	assertRequestError(testContext, change(initial.Revision, "mixed"), 409, "ratings_changed")
	var result struct{ Picks []struct{ Title string } }
	decodeResponse(testContext, mutate("POST", "", fmt.Sprintf(`{"revision":%q,"locale":"en-US"}`, saved.Revision)), &result)
	if len(result.Picks) != 1 || result.Picks[0].Title != "Synthetic Discovery" {
		testContext.Fatalf("result %+v", result)
	}
	decodeResponse(testContext, change(saved.Revision, "remove"), &saved)
	if len(getState(server.URL).Ratings) != 0 {
		testContext.Fatal("removed rating retained")
	}
	decodeResponse(testContext, change(saved.Revision, "liked"), &saved)
	deletion := mutateNetflix(testContext, config, server.URL+userWorkspacePath, http.MethodDelete, "application/json", `{"confirmation":"delete-download-your-data-workspace"}`)
	if deletion.StatusCode != 204 || len(getState(server.URL).Ratings) != 0 {
		testContext.Fatal("workspace deletion retained ratings")
	}
	deletion.Body.Close()
}

func TestRecommendationPrivacyAndOfflineCatalog(testContext *testing.T) {
	config := testRuntimeConfig(testContext)
	var logs bytes.Buffer
	handler, err := newApplicationHandlerWithNetflixMetadata(config, slog.New(slog.NewTextHandler(&logs, nil)), nil)
	if err != nil {
		testContext.Fatal(err)
	}
	defer handler.Close()
	server := newAuthenticatedTestServer(testContext, config, handler, defaultTestUserID)
	anonymous := httptest.NewServer(handler)
	defer anonymous.Close()
	const path = "/api/viewing-history/recommendations"
	const body = `{"revision":"stale","rating":{"id":"tmdb:movie:3981","title":"Confidential title","season":0,"value":"loved"}}`
	rejected := mutateNetflix(testContext, config, anonymous.URL+path+"/rating-edits", "POST", "application/json", body)
	assertRequestError(testContext, rejected, 401, "session_required")
	for _, private := range []string{"3981", "Confidential title", "loved"} {
		if strings.Contains(logs.String(), private) {
			testContext.Fatal("logged private preference")
		}
	}
	var state struct {
		Configured bool
		Revision   string
	}
	decodeResponse(testContext, getResponse(testContext, server.URL+path), &state)
	if state.Configured || state.Revision == "" {
		testContext.Fatal("missing configuration incorrectly reported")
	}
	response := mutateNetflix(testContext, config, server.URL+path, "POST", "application/json", `{"locale":"en-US"}`)
	assertRequestError(testContext, response, 503, "tmdb_not_configured")
}
