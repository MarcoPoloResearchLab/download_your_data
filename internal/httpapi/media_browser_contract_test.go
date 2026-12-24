package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMediaBrowserWorkspaceContract(testContext *testing.T) {
	if os.Getenv("DOWNLOAD_YOUR_DATA_RUN_BROWSER_CONTRACT") != "1" {
		testContext.Skip("enable browser contracts through make test-browser")
	}
	testContext.Run("dashboard", testMediaBrowserWorkspaceContract)
	for _, scenario := range []string{"drafts", "pagination", "upload-recovery", "charts", "analysis-start-failure", "selection-failure", "chart-inspection", "cancel-upload", "crunchyroll-refresh", "crunchyroll-unavailable"} {
		testContext.Run(scenario, func(testContext *testing.T) { testMediaBrowserReviewRegression(testContext, scenario) })
	}
}

func testMediaBrowserWorkspaceContract(testContext *testing.T) {
	if os.Getenv("DOWNLOAD_YOUR_DATA_RUN_BROWSER_CONTRACT") != "1" {
		testContext.Skip("enable browser contracts through make test-browser")
	}
	server := httptest.NewUnstartedServer(nil)
	origin := "http://" + server.Listener.Addr().String()
	config := loadTestRuntimeConfig(testContext, map[string]string{"DOWNLOAD_YOUR_DATA_PUBLIC_ORIGIN": origin, "DOWNLOAD_YOUR_DATA_API_ORIGIN": origin, "DOWNLOAD_YOUR_DATA_TAUTH_URL": origin})
	var applicationLogs bytes.Buffer
	client := newHTTPMetadataClient()
	handler, err := newApplicationHandlerWithNetflixMetadata(config, slog.New(slog.NewTextHandler(&applicationLogs, nil)), client)
	if err != nil {
		testContext.Fatal(err)
	}
	defer handler.Close()
	server.Config.Handler = handler
	server.Start()
	defer server.Close()
	fixtureRoot := testContext.TempDir()
	primePath := filepath.Join(fixtureRoot, "prime-video.zip")
	netflixPath := filepath.Join(fixtureRoot, "netflix.csv")
	crunchyrollPath := filepath.Join(fixtureRoot, "crunchyroll.csv")
	youtubePath := filepath.Join(fixtureRoot, "youtube-takeout.zip")
	youtubeFile, err := os.Create(youtubePath)
	if err != nil {
		testContext.Fatal(err)
	}
	_, youtubeWriteError := youtubeFile.Write(syntheticYouTubeArchive(testContext))
	if err := errors.Join(youtubeWriteError, youtubeFile.Close()); err != nil {
		testContext.Fatal(err)
	}
	if err := os.WriteFile(primePath, syntheticPrimeArchive(testContext), 0o600); err != nil {
		testContext.Fatal(err)
	}
	if err := os.WriteFile(netflixPath, []byte("Title,Date\nSynthetic Film,2/1/26\n"), 0o600); err != nil {
		testContext.Fatal(err)
	}
	crunchyrollCSV := "\ufeff\"history_date\",\"series_or_collection\",\"title\",\"crunchyroll_status\",\"format\",\"crunchyroll_url\"\r\n" +
		"2026-02-03,Synthetic Anime,First Episode,Watched,Episode,https://www.crunchyroll.com/watch/G00000001/first-episode\r\n" +
		"2026-02-04,Synthetic Anime,Second Episode,Watched,Episode,https://www.crunchyroll.com/watch/G00000002/second-episode\r\n" +
		"2026-02-05,Synthetic Anime,Synthetic Movie,15m left,Movie,https://www.crunchyroll.com/watch/G00000003/synthetic-movie\r\n" +
		"2026-02-06,Synthetic Anime,Synthetic Movie,Watched,Movie,https://www.crunchyroll.com/watch/G00000003/synthetic-movie\r\n"
	crunchyrollFile, err := os.Create(crunchyrollPath)
	if err != nil {
		testContext.Fatal(err)
	}
	_, writeError := crunchyrollFile.WriteString(crunchyrollCSV)
	if err := errors.Join(writeError, crunchyrollFile.Close()); err != nil {
		testContext.Fatal(err)
	}
	mappingFixtures := writeMappingBrowserFixtures(testContext, fixtureRoot, crunchyrollCSV)
	version := os.Getenv("PLAYWRIGHT_CLI_VERSION")
	if version == "" {
		version = "0.1.17"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "bash", "../../scripts/media-browser-workspace.sh")
	command.Env = append(os.Environ(), "DOWNLOAD_YOUR_DATA_BROWSER_BASE_URL="+origin, "DOWNLOAD_YOUR_DATA_BROWSER_CSV="+netflixPath, "DOWNLOAD_YOUR_DATA_BROWSER_PRIME="+primePath, "DOWNLOAD_YOUR_DATA_BROWSER_CRUNCHYROLL="+crunchyrollPath, "DOWNLOAD_YOUR_DATA_BROWSER_YOUTUBE="+youtubePath, "DOWNLOAD_YOUR_DATA_BROWSER_SESSION_COOKIE="+config.Authentication().SessionCookieName(), "DOWNLOAD_YOUR_DATA_BROWSER_SESSION_TOKEN="+testSessionCookie(testContext, config, "browser-media-user").Value, "PLAYWRIGHT_CLI_VERSION="+version)
	command.Env = append(command.Env, mappingFixtures...)
	if output, err := command.CombinedOutput(); err != nil {
		testContext.Fatalf("shared media browser contract: %v\n%s\n%s", err, output, applicationLogs.String())
	}
	queries := client.searchCallSnapshot()
	if len(queries) != 2 || queries["Synthetic Film"] != 3 || queries["Synthetic Series"] != 1 {
		testContext.Fatalf("browser enrichment queries = %v, want three film analyses and one explicit series search", queries)
	}
}

func writeMappingBrowserFixtures(t *testing.T, root, crunchyrollCSV string) []string {
	t.Helper()
	prime := rewriteMappingBrowserArchive(t, syntheticPrimeArchive(t), func(name, contents string) string {
		var aliases map[string]string
		switch {
		case strings.HasSuffix(name, "/Viewing History.csv"):
			aliases = map[string]string{"Title": "Program", "Playback Start Datetime (UTC)": "Watched on"}
		case strings.HasSuffix(name, "/Search History.csv"):
			aliases = map[string]string{"Search Query from Customer": "Query", "Search Request Date": "Requested at"}
		default:
			return contents
		}
		rows, err := csv.NewReader(strings.NewReader(contents)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		for index, field := range rows[0] {
			if alias, found := aliases[field]; found {
				rows[0][index] = alias
			}
		}
		var result strings.Builder
		if err := csv.NewWriter(&result).WriteAll(rows); err != nil {
			t.Fatal(err)
		}
		return result.String()
	})
	youtube := rewriteMappingBrowserArchive(t, syntheticYouTubeArchive(t), func(_, contents string) string {
		return strings.NewReplacer(`"title":`, `"activity_name":`, `"time":`, `"occurred_at":`, `"titleUrl":`, `"activity_link":`).Replace(contents)
	})
	_, crunchyrollRows, found := strings.Cut(crunchyrollCSV, "\r\n")
	if !found {
		t.Fatal("missing Crunchyroll test header")
	}
	crunchyroll := []byte("Recorded on,Collection name,Item name,Playback state,Item format,Watch link\r\n" + crunchyrollRows)
	fixtures := []struct {
		name, variable string
		contents       []byte
	}{
		{"mapped-prime.zip", "DOWNLOAD_YOUR_DATA_BROWSER_GENERIC_PRIME", prime},
		{"mapped-crunchyroll.csv", "DOWNLOAD_YOUR_DATA_BROWSER_GENERIC_CRUNCHYROLL", crunchyroll},
		{"mapped-youtube.zip", "DOWNLOAD_YOUR_DATA_BROWSER_GENERIC_YOUTUBE", youtube},
	}
	environment := make([]string, 0, len(fixtures))
	for _, fixture := range fixtures {
		path := filepath.Join(root, fixture.name)
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = file.Write(fixture.contents)
		if err := errors.Join(err, file.Close()); err != nil {
			t.Fatal(err)
		}
		environment = append(environment, fixture.variable+"="+path)
	}
	return environment
}

func rewriteMappingBrowserArchive(t *testing.T, source []byte, rewrite func(string, string) string) []byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(source), int64(len(source)))
	if err != nil {
		t.Fatal(err)
	}
	var result bytes.Buffer
	zipWriter := zip.NewWriter(&result)
	for _, entry := range archive.File {
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := io.ReadAll(reader)
		if err := errors.Join(err, reader.Close()); err != nil {
			t.Fatal(err)
		}
		writer, err := zipWriter.Create(entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(writer, rewrite(entry.Name, string(encoded))); err != nil {
			t.Fatal(err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return result.Bytes()
}
