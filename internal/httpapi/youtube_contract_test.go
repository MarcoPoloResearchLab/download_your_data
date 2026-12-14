package httpapi

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/youtube"
)

func syntheticYouTubeArchive(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	files := map[string]string{
		"Takeout/YouTube and YouTube Music/history/watch-history.json":  `[{"header":"YouTube","title":"Watched Synthetic video","titleUrl":"https://music.youtube.com/watch?v=abcdefghijk","time":"2026-11-20T10:30:00+02:00"},{"header":"YouTube","title":"Watched Synthetic video","titleUrl":"https://www.youtube.com/watch?v=abcdefghijk","time":"2026-11-21T10:30:00Z"}]`,
		"Takeout/YouTube and YouTube Music/history/search-history.json": `[{"header":"YouTube","title":"Searched for Synthetic query","time":"2026-11-19T23:30:00Z"}]`,
	}
	for name, contents := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestYouTubeHTTPImportReportIsolationAndDeletion(t *testing.T) {
	config := testRuntimeConfig(t)
	handler := newCrunchyrollTestHandler(t, config)
	server := newAuthenticatedTestServer(t, config, handler, defaultTestUserID)
	url := server.URL + youtubeProviderPath
	var empty youtube.Snapshot
	decodeResponse(t, getResponse(t, url), &empty)
	if empty.Revision != youtube.EmptyRevision || empty.ActiveGeneration != nil {
		t.Fatalf("initial: %+v", empty)
	}
	body := string(syntheticYouTubeArchive(t))
	upload := func(revision, data string) *http.Response {
		return mutateCrunchyroll(t, config, url, http.MethodPut, "application/zip", revision, data)
	}
	assertRequestError(t, upload("", body), http.StatusPreconditionRequired, "revision_required")
	response := upload(empty.Revision, body)
	if response.StatusCode != http.StatusOK {
		t.Fatal(readBody(t, response))
	}
	var imported youtube.Snapshot
	decodeResponse(t, response, &imported)
	if response.Header.Get("ETag") != strconv.Quote(imported.Revision) || imported.ActiveGeneration == nil || imported.ActiveGeneration.RecordCount != 3 {
		t.Fatalf("import: %+v", imported)
	}
	var repeated youtube.Snapshot
	decodeResponse(t, upload(imported.Revision, body), &repeated)
	if repeated.Revision != imported.Revision {
		t.Fatal("same archive changed revision")
	}
	assertRequestError(t, upload("empty", body), http.StatusPreconditionFailed, "stale_revision")
	assertRequestError(t, upload(imported.Revision, "invalid"), http.StatusUnprocessableEntity, "invalid_youtube_archive")
	var report media.Report
	historyURL := server.URL + viewingHistoryPath + "?provider=youtube&timezone=America%2FLos_Angeles"
	decodeResponse(t, getResponse(t, historyURL), &report)
	if report.Contract != media.ReportContract || len(report.Records) != 3 || len(report.Titles) != 2 || report.Overview.ActivityCount != 2 || report.Overview.UniqueTitleCount != 1 || report.Overview.RecordedSeconds != 0 || report.Overview.SeriesTitles != 0 || report.Overview.MovieTitles != 0 || report.Overview.Services[0].Unit != "watch history entries" {
		t.Fatalf("report: %+v", report)
	}
	var watched media.Report
	decodeResponse(t, getResponse(t, historyURL+"&title_id="+report.Titles[0].ID), &watched)
	if len(watched.Records) != 2 || watched.Records[0].Source.URL != "https://www.youtube.com/watch?v=abcdefghijk" {
		t.Fatalf("title history: %+v", watched)
	}
	export := readCrunchyrollTestExport(t, server.URL+viewingHistoryPath+"/export?provider=youtube")
	if len(export) != 3 || export[0]["provider"] != "youtube" || export[0]["recorded_seconds"] != "" || export[2]["kind"] != "search" || export[2]["included_in_consumption"] != "false" || export[0]["media_type"] != "unknown" {
		t.Fatalf("export: %+v", export)
	}
	second := newAuthenticatedTestServer(t, config, handler, "youtube-second-user")
	var isolated youtube.Snapshot
	decodeResponse(t, getResponse(t, second.URL+youtubeProviderPath), &isolated)
	if isolated.Revision != youtube.EmptyRevision {
		t.Fatal("private history crossed account boundary")
	}
	deleted := mutateCrunchyroll(t, config, url, http.MethodDelete, "application/json", imported.Revision, `{"confirmation":"delete-youtube-provider"}`)
	if deleted.StatusCode != http.StatusNoContent {
		t.Fatal(readBody(t, deleted))
	}
	deleted.Body.Close()
	decodeResponse(t, getResponse(t, url), &empty)
	if empty.ActiveGeneration != nil || empty.Revision != youtube.EmptyRevision {
		t.Fatalf("delete: %+v", empty)
	}
	// A full workspace deletion includes the new provider as part of its private root.
	decodeResponse(t, upload(empty.Revision, body), &imported)
	removed := mutateNetflix(t, config, server.URL+userWorkspacePath, http.MethodDelete, "application/json", `{"confirmation":"delete-download-your-data-workspace"}`)
	if removed.StatusCode != http.StatusNoContent {
		t.Fatal(readBody(t, removed))
	}
	removed.Body.Close()
	decodeResponse(t, getResponse(t, url), &empty)
	if empty.Revision != youtube.EmptyRevision {
		t.Fatal("workspace deletion retained YouTube")
	}
}

func TestYouTubeHTTPRequiresSessionAndContentType(t *testing.T) {
	config := testRuntimeConfig(t)
	handler := newCrunchyrollTestHandler(t, config)
	server := newAuthenticatedTestServer(t, config, handler, defaultTestUserID)
	public := httptest.NewServer(handler)
	defer public.Close()
	assertRequestError(t, getResponse(t, public.URL+youtubeProviderPath), http.StatusUnauthorized, "session_required")
	assertRequestError(t, mutateCrunchyroll(t, config, server.URL+youtubeProviderPath, http.MethodPut, "text/csv", "empty", "not zip"), http.StatusUnsupportedMediaType, "invalid_content_type")
}
