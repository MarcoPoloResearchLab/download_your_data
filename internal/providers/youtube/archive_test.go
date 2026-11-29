package youtube

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
)

const watchPath = "Takeout/YouTube and YouTube Music/history/watch-history.json"
const searchPath = "Takeout/YouTube and YouTube Music/history/search-history.json"
const sampleWatch = `{"header":"YouTube","title":"Watched Synthetic video","titleUrl":"https://www.youtube.com/watch?v=abcdefghijk","time":"2026-11-20T10:30:00+02:00","subtitles":[{"name":"Synthetic Channel","url":"https://www.youtube.com/channel/UC123"}],"products":["YouTube"]}`

func fixtureZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, contents := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestParsePreservesWatchSearchAndVideoIdentity(t *testing.T) {
	missing := `{"header":"YouTube","title":"Deleted video","time":"2026-11-21T00:00:00Z"}`
	search := `{"header":"YouTube","title":"Watched Synthetic video","titleUrl":"https://www.youtube.com/results?search_query=Synthetic","time":"2026-11-21T01:00:00Z"}`
	encoded := fixtureZIP(t, map[string]string{watchPath: "[" + sampleWatch + "," + sampleWatch + "," + missing + "," + missing + "]", searchPath: "[" + search + "]"})
	archive, err := Parse(context.Background(), bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	records := archive.Records()
	if len(records) != 5 || archive.Snapshot().ActiveGeneration.RecordCount != 5 {
		t.Fatal("source entries lost")
	}
	var watches, searches []media.Activity
	for _, record := range records {
		value := record.Snapshot()
		if value.Kind == media.Search {
			searches = append(searches, value)
		} else {
			watches = append(watches, value)
		}
	}
	if len(watches) != 4 || len(searches) != 1 || watches[0].Timestamp != "2026-11-20T08:30:00Z" || watches[0].RawTitle != "Watched Synthetic video" || watches[0].Source.Collection != "Synthetic Channel" {
		t.Fatalf("evidence changed: %+v", watches)
	}
	if watches[0].TitleIdentity != watches[1].TitleIdentity || watches[0].ID == watches[1].ID || watches[2].TitleIdentity == watches[3].TitleIdentity || watches[0].TitleIdentity == searches[0].TitleIdentity {
		t.Fatal("watch/search identities collided")
	}
	filter, err := media.NewFilter("youtube", "UTC", "", "", "", "all", "all", "", "all")
	if err != nil {
		t.Fatal(err)
	}
	report, err := media.Build(records, filter, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if report.Overview.ActivityCount != 4 || report.Overview.RecordedSeconds != 0 || report.Overview.MovieTitles != 0 || report.Overview.SeriesTitles != 0 || len(report.Titles) != 4 {
		t.Fatalf("source measurement changed: %+v", report)
	}
}

func TestParseRejectsInvalidOrEmptyArchive(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"empty":             {watchPath: "[]"},
		"unsafe":            {"../watch-history.json": "[" + sampleWatch + "]"},
		"malformed":         {watchPath: "[bad]"},
		"wrong service":     {watchPath: strings.Replace("["+sampleWatch+"]", "YouTube", "Other", -1)},
		"invalid date":      {watchPath: strings.Replace("["+sampleWatch+"]", "2026-11-20T10:30:00+02:00", "yesterday", 1)},
		"bad url":           {watchPath: strings.Replace("["+sampleWatch+"]", "https://www.youtube.com/watch?v=abcdefghijk", "https://evil.invalid/watch?v=abcdefghijk", 1)},
		"duplicate dataset": {watchPath: "[" + sampleWatch + "]", "Other/watch-history.json": "[" + sampleWatch + "]"},
		"trailing":          {watchPath: "[" + sampleWatch + "] {}"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, files)))
			var invalid *InputError
			if !errors.As(err, &invalid) {
				t.Fatalf("expected typed input rejection, got %v", err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Parse(ctx, bytes.NewReader(nil)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestParseOptionalDatasetsLocalizedAndUnavailableEntries(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"watch only":            {watchPath: `[{"header":"YouTube","title":"Просмотрено Синтетическое видео","time":"2026-11-21T00:00:00Z"},{"header":"YouTube","time":"2026-11-21T00:01:00Z"}]`},
		"search only":           {searchPath: `[{"header":"YouTube","title":"Recherche vidéo","time":"2026-11-21T00:00:00Z"}]`},
		"empty optional search": {watchPath: "[" + sampleWatch + "]", searchPath: "[]"},
	} {
		t.Run(name, func(t *testing.T) {
			archive, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, files)))
			if err != nil {
				t.Fatal(err)
			}
			filter, err := media.NewFilter("youtube", "UTC", "", "", "", "all", "all", "", "all")
			if err != nil {
				t.Fatal(err)
			}
			report, err := media.Build(archive.Records(), filter, "", "", 0)
			if err != nil {
				t.Fatal(err)
			}
			if name == "search only" && (report.Overview.ActivityCount != 0 || report.Overview.UniqueTitleCount != 0 || len(report.Titles) != 1 || report.Records[0].RawTitle != "Recherche vidéo") {
				t.Fatalf("search-only source lost: %+v", report)
			}
			if name == "watch only" && (report.Overview.ActivityCount != 2 || report.Overview.UnavailableTitleRecords != 1 || report.Records[1].RawTitle != "Просмотрено Синтетическое видео") {
				t.Fatalf("localized or unavailable source lost: %+v", report)
			}
		})
	}
}

func TestCanonicalRevisionBoundsCompleteStoredState(t *testing.T) {
	rows := []sourceRow{
		{File: watchPath, Row: 2, Kind: media.ActivityEntry, Title: "Watched A & B <review>", Time: "2026-11-21T00:00:00Z"},
		{File: watchPath, Row: 3, Kind: media.ActivityEntry, Title: "Watched another video", Time: "2026-11-21T00:01:00Z"},
	}
	canonical, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(canonical)
	expected := hex.EncodeToString(digest[:])
	stored, err := json.Marshal(libraryState{Contract: storeContract, Revision: expected, Rows: rows})
	if err != nil {
		t.Fatal(err)
	}
	revision, err := canonicalRevision(context.Background(), rows, len(stored))
	if err != nil || revision != expected {
		t.Fatalf("bounded canonical identity changed: %q, %v", revision, err)
	}
	for _, limit := range []int{len(stored) - 1, len(canonical), 1} {
		if _, err := canonicalRevision(context.Background(), rows, limit); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("state size limit %d was not enforced: %v", limit, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := canonicalRevision(ctx, rows, len(stored)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
