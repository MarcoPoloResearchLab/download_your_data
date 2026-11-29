package media

import (
	"fmt"
	"testing"
	"time"
)

func TestBuildGroupsHistoryBeforePagination(t *testing.T) {
	var records []Record
	add := func(value Activity) {
		t.Helper()
		value.RawTitle = value.Title
		value.Completion = "unknown"
		value.ContentType = "content"
		value.ProfileType = "unknown"
		value.MatchStatus = "not_enriched"
		value.Source = Source{File: "synthetic history", Row: len(records) + 2}
		if value.Metadata != nil {
			value.MatchStatus = "matched"
		}
		record, err := NewRecord(value)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	const series = "Synthetic Series"
	firstDate := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for index := range DefaultPageSize + 5 {
		date := firstDate.AddDate(0, 0, index).Format(time.DateOnly)
		episode := fmt.Sprintf("Episode %03d", index+1)
		add(Activity{Provider: Netflix, Kind: ActivityEntry, DatePrecision: CalendarDate, Date: date, SourceDate: date,
			Title: series + ": Season 1: " + episode, SearchTitle: series, SeriesTitle: series, SeasonNumber: 1, EpisodeTitle: episode})
	}
	film := &Metadata{MediaType: "movie", TMDBID: 123, Title: "Synthetic Film"}
	add(Activity{Provider: Netflix, Kind: ActivityEntry, DatePrecision: CalendarDate, Date: "2026-12-01", SourceDate: "2026-12-01", Title: film.Title, Metadata: film})
	zero := 0.0
	add(Activity{Provider: PrimeVideo, Kind: Playback, DatePrecision: Timestamp, Timestamp: "2026-12-02T08:00:00Z", RecordedSeconds: &zero, Title: film.Title, Metadata: film})
	for _, timestamp := range []string{"2026-11-01T08:00:00Z", "2026-11-01T12:00:00Z"} {
		add(Activity{Provider: PrimeVideo, Kind: Playback, DatePrecision: Timestamp, Timestamp: timestamp, RecordedSeconds: &zero})
	}

	filter, err := NewFilter("all", "UTC", "", "", "", "all", "all", "", "all")
	if err != nil {
		t.Fatal(err)
	}
	first, err := Build(records, filter, "", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Titles) != 2 || first.NextTitlesCursor == "" || first.Titles[0].Title != film.Title || first.Titles[0].Activities != 2 || first.Titles[0].MediaType != "movie" {
		t.Fatalf("latest movie and all its entries must share one history title: %+v", first.Titles)
	}
	if first.Titles[1].Title != "" || first.Titles[1].Activities != 1 {
		t.Fatalf("unavailable title did not retain its own history entry: %+v", first.Titles[1])
	}
	second, err := Build(records, filter, "", first.NextTitlesCursor, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Titles) != 2 || second.NextTitlesCursor != "" || second.Titles[0].Title != "" || second.Titles[0].ID == first.Titles[1].ID {
		t.Fatalf("independent title pages lost an unavailable entry: %+v", second.Titles)
	}
	group := second.Titles[1]
	if group.Title != series || group.MediaType != "series" || group.Activities != DefaultPageSize+5 {
		t.Fatalf("episodes were split into multiple titles: %+v", group)
	}
	if first.Overview.UniqueTitleCount != 2 || first.Overview.ActivityCount != DefaultPageSize+6 || first.Overview.TopTitles[0].Title != series {
		t.Fatalf("history grouping changed the overview measures: %+v", first.Overview)
	}

	filter, err = NewFilter("netflix", "UTC", "", "", "", "all", "all", group.ID, "series")
	if err != nil {
		t.Fatal(err)
	}
	episodes, err := Build(records, filter, "", "", 0)
	if err != nil || len(episodes.Records) != DefaultPageSize || episodes.NextCursor == "" || episodes.Records[0].EpisodeTitle != "Episode 105" {
		t.Fatalf("first episode page: %d records, error %v", len(episodes.Records), err)
	}
	remaining, err := Build(records, filter, episodes.NextCursor, "", 0)
	if err != nil || len(remaining.Records) != 5 || remaining.NextCursor != "" || remaining.Records[4].EpisodeTitle != "Episode 001" {
		t.Fatalf("remaining episodes: %d records, error %v", len(remaining.Records), err)
	}
	filter, err = NewFilter("netflix", "UTC", "", "", "Episode 005", "all", "all", group.ID, "series")
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := Build(records, filter, "", "", 0)
	if err != nil || len(filtered.Records) != 1 || filtered.Records[0].EpisodeTitle != "Episode 005" {
		t.Fatalf("expanded episodes ignored the history filters: %+v, %v", filtered.Records, err)
	}
}
