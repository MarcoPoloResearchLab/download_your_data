package httpapi

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix"
	netflixlibrary "github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix/library"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
)

const fakeNetflixMappingResult = `{"answers":{
	"title":{"type":"choice","choice":"c0","confidence":1,"probabilities":{"c0":1}},
	"date":{"type":"choice","choice":"c2","confidence":1,"probabilities":{"c2":1}},
	"base_title":{"type":"choice","choice":"c3","confidence":1,"probabilities":{"c3":1}}
}}`

func fakeNetflixAdvisorEnvironment(origin string) map[string]string {
	return map[string]string{
		runtimeconfig.LLMProxyURLEnvironment:            origin,
		runtimeconfig.LLMProxyTenantKeyEnvironment:      "synthetic-netflix-tenant-key",
		runtimeconfig.LLMProxyJevModelEnvironment:       "jev-test",
		runtimeconfig.LLMProxyRequestTimeoutEnvironment: "3",
	}
}

func TestNetflixHTTPColumnMappingReview(testContext *testing.T) {
	var suggestions atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		suggestions.Add(1)
		body, err := io.ReadAll(request.Body)
		if err != nil || request.URL.Path != "/v1/systemone" || request.Header.Get("Authorization") != "Bearer synthetic-netflix-tenant-key" {
			testContext.Error("unexpected Jev request")
		}
		for _, required := range []string{"ReleaseDate", "Watched on", "iso_dates", "mdy_dates"} {
			if !strings.Contains(string(body), required) {
				testContext.Errorf("missing profile evidence %q", required)
			}
		}
		for _, private := range []string{"Synthetic Episode", "2024-03-04", "2/13/26", "header_sha256"} {
			if strings.Contains(string(body), private) {
				testContext.Error("private activity values left the workspace")
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, fakeNetflixMappingResult)
	}))
	defer proxy.Close()
	config := loadTestRuntimeConfig(testContext, fakeNetflixAdvisorEnvironment(proxy.URL))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	newServer := func() (*httptest.Server, *applicationHandler) {
		handler, err := newApplicationHandler(config, logger)
		if err != nil {
			testContext.Fatal(err)
		}
		testContext.Cleanup(func() { _ = handler.Close() })
		return newAuthenticatedTestServer(testContext, config, handler, defaultTestUserID), handler
	}
	server, handler := newServer()
	activeID := stageNetflixHTTPImport(testContext, config, server.URL, "Title,Date\nSynthetic Prior Film,1/1/26\n")
	waitForHTTPSnapshot(testContext, server.URL, func(snapshot netflixlibrary.Snapshot) bool {
		return snapshot.Active != nil && snapshot.Active.ID == activeID
	})
	waitForMapping := func(origin, generationID string) netflixlibrary.Snapshot {
		return waitForHTTPSnapshot(testContext, origin, func(snapshot netflixlibrary.Snapshot) bool {
			return snapshot.Building != nil && snapshot.Building.ID == generationID && snapshot.Building.State == netflixlibrary.GenerationStateAwaitingMapping
		})
	}
	headerlessID := stageNetflixHTTPImport(testContext, config, server.URL, "Synthetic viewed title,2/12/26\nAnother viewing,2/13/26\n")
	waitForMapping(server.URL, headerlessID)
	headerlessReview := server.URL + importReviewsPath + "/netflix/" + headerlessID
	for _, confirmation := range []string{"", `,"field_names_confirmed":false`} {
		body := fmt.Sprintf(`{"dataset_id":%q%s}`, netflix.ViewingActivityDataset, confirmation)
		response := mutateNetflix(testContext, config, headerlessReview+"/mapping-suggestions", http.MethodPost, "application/json", body)
		assertRequestError(testContext, response, http.StatusUnprocessableEntity, "field_names_confirmation_required")
	}
	if suggestions.Load() != 0 {
		testContext.Fatal("an unconfirmed first viewing row reached Jev")
	}
	canceled := mutateNetflix(testContext, config, headerlessReview, http.MethodDelete, "", "")
	if canceled.StatusCode != http.StatusNoContent {
		testContext.Fatalf("cancel headerless review: %s", readBody(testContext, canceled))
	}
	canceled.Body.Close()
	const unfamiliarCSV = "Program,ReleaseDate,Watched on,Series\nSynthetic Episode,2024-03-04,2/13/26,Synthetic Series\n"
	stagedID := stageNetflixHTTPImport(testContext, config, server.URL, unfamiliarCSV)
	pending := waitForMapping(server.URL, stagedID)
	var list importReviewList
	decodeResponse(testContext, getResponse(testContext, server.URL+importReviewsPath+"?provider=netflix"), &list)
	if suggestions.Load() != 0 || pending.Active.ID != activeID || !list.MappingSuggestions || len(list.Reviews) != 1 || list.Reviews[0].ID != stagedID {
		testContext.Fatalf("unexpected initial review state: %+v", pending)
	}
	digest := list.Reviews[0].Datasets[0].Profile.HeaderSHA256
	server.Close()
	if err := handler.Close(); err != nil {
		testContext.Fatal(err)
	}
	server, handler = newServer()
	waitForMapping(server.URL, stagedID)
	decodeResponse(testContext, getResponse(testContext, server.URL+importReviewsPath+"?provider=netflix"), &list)
	if len(list.Reviews) != 1 || list.Reviews[0].Datasets[0].Profile.HeaderSHA256 != digest {
		testContext.Fatal("restart changed the staged profile")
	}
	path := importReviewsPath + "/netflix/" + stagedID
	datasetPayload := fmt.Sprintf(`{"dataset_id":%q,"field_names_confirmed":true}`, netflix.ViewingActivityDataset)
	otherUser := newAuthenticatedTestServer(testContext, config, handler, "other-netflix-mapping-user")
	denied := mutateNetflix(testContext, config, otherUser.URL+path+"/mapping-suggestions", http.MethodPost, "application/json", datasetPayload)
	assertRequestError(testContext, denied, http.StatusNotFound, string(netflixlibrary.ErrorNotFound))
	invalid := mutateNetflix(testContext, config, server.URL+path+"/mapping-suggestions", http.MethodPost, "application/json", `{"title":"injected"}`)
	assertRequestError(testContext, invalid, http.StatusBadRequest, "invalid_json")
	if suggestions.Load() != 0 {
		testContext.Fatal("invalid requests triggered Jev")
	}
	advice := mutateNetflix(testContext, config, server.URL+path+"/mapping-suggestions", http.MethodPost, "application/json", datasetPayload)
	if advice.StatusCode != http.StatusOK {
		testContext.Fatalf("mapping suggestion status = %d, %s", advice.StatusCode, readBody(testContext, advice))
	}
	var result importMappingSuggestion
	decodeResponse(testContext, advice, &result)
	if result.Mapping.Index("title") != 0 || result.Mapping.Index("date") != 2 || result.Mapping.Index("base_title") != 3 || suggestions.Load() != 1 {
		testContext.Fatal("Jev response did not return the selected columns")
	}
	mappingBody := func(selection string) string {
		return fmt.Sprintf(`{"datasets":{%q:%s}}`, netflix.ViewingActivityDataset, selection)
	}
	badMapping := mutateNetflix(testContext, config, server.URL+path+"/column-mapping", http.MethodPut, "application/json", mappingBody(`{"title":0,"date":0,"base_title":null}`))
	assertRequestError(testContext, badMapping, http.StatusUnprocessableEntity, string(netflixlibrary.ErrorInvalidHeader))
	if stillPending := requestNetflixSnapshot(testContext, server.URL); stillPending.Building == nil || stillPending.Building.State != netflixlibrary.GenerationStateAwaitingMapping {
		testContext.Fatal("suggestion or invalid mapping changed the review state")
	}
	const selected = `{"title":0,"date":2,"base_title":3}`
	submit := func(url, mapping string, expectedStatus int) {
		response := mutateNetflix(testContext, config, url, http.MethodPut, "application/json", mappingBody(mapping))
		if response.StatusCode != expectedStatus {
			testContext.Fatalf("confirmation status = %d, %s", response.StatusCode, readBody(testContext, response))
		}
		response.Body.Close()
	}
	submit(server.URL+path+"/column-mapping", selected, http.StatusAccepted)
	ready := waitForHTTPSnapshot(testContext, server.URL, func(snapshot netflixlibrary.Snapshot) bool {
		return snapshot.Active != nil && snapshot.Active.ID == stagedID
	})
	if ready.Active.ActivityCount != 1 || ready.Active.StartDate != "2026-02-13" {
		testContext.Fatalf("unexpected mapped import: %+v", ready.Active)
	}
	var records netflixlibrary.ActivityPage
	decodeResponse(testContext, getResponse(testContext, server.URL+netflixGenerationsPath+"/"+stagedID+"/records"), &records)
	if len(records.Records) != 1 || records.Records[0].RawTitle != "Synthetic Episode" || records.Records[0].RawDate != "2/13/26" {
		testContext.Fatalf("unexpected mapped records: %+v", records)
	}
	submit(server.URL+path+"/column-mapping", selected, http.StatusAccepted)
	submit(server.URL+path+"/column-mapping", `{"title":0,"date":1,"base_title":3}`, http.StatusConflict)

	const validRow = "Synthetic Episode,2024-03-04,2/13/26,Synthetic Series\n"
	invalidLater := unfamiliarCSV + strings.Repeat(validRow, 127) + "Synthetic Episode,2024-03-04,bad-date,Synthetic Series\n"
	badID := stageNetflixHTTPImport(testContext, config, server.URL, invalidLater)
	waitForMapping(server.URL, badID)
	submit(server.URL+importReviewsPath+"/netflix/"+badID+"/column-mapping", selected, http.StatusAccepted)
	failed := waitForHTTPSnapshot(testContext, server.URL, func(snapshot netflixlibrary.Snapshot) bool {
		return snapshot.LatestFailed != nil && snapshot.LatestFailed.ID == badID
	})
	if failed.Active == nil || failed.Active.ID != stagedID || failed.LatestFailed.Failure.Code != netflixlibrary.ErrorInvalidDate || failed.LatestFailed.Failure.Row != 130 {
		testContext.Fatalf("full-file validation did not preserve the active import: %+v", failed)
	}
}

func stageNetflixHTTPImport(testContext *testing.T, config runtimeconfig.Config, origin, source string) string {
	testContext.Helper()
	create := mutateNetflix(testContext, config, origin+netflixGenerationsPath, http.MethodPost, "application/json", `{"analysis_level":"local"}`)
	if create.StatusCode != http.StatusCreated {
		testContext.Fatalf("create status = %d, %s", create.StatusCode, readBody(testContext, create))
	}
	var created generationResponse
	decodeResponse(testContext, create, &created)
	upload := mutateNetflix(testContext, config, origin+netflixGenerationsPath+"/"+created.Generation.ID+"/viewing-activity", http.MethodPut, "text/csv", source)
	if upload.StatusCode != http.StatusAccepted {
		testContext.Fatalf("upload status = %d, %s", upload.StatusCode, readBody(testContext, upload))
	}
	upload.Body.Close()
	return created.Generation.ID
}
