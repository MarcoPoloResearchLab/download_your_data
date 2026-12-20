package recommendations

import (
	"fmt"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
)

func TestWholeHistory(testContext *testing.T) {
	var records []media.Record
	for index := range media.DefaultPageSize + 5 {
		title := fmt.Sprintf("Synthetic %d", index)
		value := media.Activity{Provider: media.Netflix, Kind: media.ActivityEntry, DatePrecision: media.CalendarDate, Date: "2026-01-01", SourceDate: "2026-01-01", Title: title, SearchTitle: title, RawTitle: title, ProfileType: "unknown", ProfileLabel: "Shared", Completion: "unknown", ContentType: "content", MatchStatus: "matched", Source: media.Source{File: "synthetic", Row: index + 2}, Metadata: &media.Metadata{MediaType: "movie", TMDBID: int64(index + 1), Title: title}}
		if index == 0 {
			value.Metadata = nil
			value.MatchStatus = "not_enriched"
		}
		if index == 2 {
			other := value
			other.ProfileLabel = "Other"
			entry, err := media.NewRecord(other)
			if err != nil {
				testContext.Fatal(err)
			}
			records = append(records, entry)
		}
		record, err := media.NewRecord(value)
		if err != nil {
			testContext.Fatal(err)
		}
		records = append(records, record, record)
	}
	history := Collect(records, nil)
	if len(history.Suggestions) != 16 || !history.seen["tmdb:movie:105"] || !history.unresolved["synthetic 0"] || history.Suggestions[0].Profile != "Shared" {
		testContext.Fatalf("history %+v", history)
	}
}
