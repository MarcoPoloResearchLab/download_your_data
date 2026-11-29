package crunchyroll

import (
	"context"
	"errors"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"strings"
	"testing"
)

func TestParseRecognizesNamedHistoryColumns(t *testing.T) {
	cases := map[string]string{
		"reordered":    "title,format,crunchyroll_url,history_date,series_or_collection,crunchyroll_status\nPilot,Episode,https://www.crunchyroll.com/watch/ABC123XYZ/pilot,2026-05-10,Synthetic Series,Watched\n",
		"extra column": "notes," + strings.TrimSuffix(testHeader, "\n") + "\nCaptured," + testEpisode,
	}
	canonical := parseForTest(t, testHeader+testEpisode)
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			archive, err := Parse(context.Background(), strings.NewReader(input))
			if err != nil {
				t.Fatalf("known names must select their source columns: %v", err)
			}
			got, want := archive.Records()[0].Snapshot(), canonical.Records()[0].Snapshot()
			if got.Title != want.Title || got.SeriesTitle != want.SeriesTitle || got.Date != want.Date || got.Source.Status != want.Source.Status || got.Source.URL != want.Source.URL || got.EpisodeIdentity != want.EpisodeIdentity || got.Source.Row != 2 {
				t.Fatalf("column recognition changed source evidence: %+v", got)
			}
		})
	}
}

func TestParseMappedHistoryRequiresConfirmedUnknownColumns(t *testing.T) {
	input := "watched_on,collection_name,episode_name,progress,item_kind,item_link\n2026-05-10,Synthetic Series,Pilot,Watched,Episode,https://www.crunchyroll.com/watch/ABC123XYZ/pilot\n"
	_, err := ParseMapped(context.Background(), strings.NewReader(input), nil)
	var review *columnmapping.Required
	if !errors.As(err, &review) || len(review.Datasets) != 1 || review.Datasets[0].ID != "history" {
		t.Fatalf("unknown valid schema must require review: %v", err)
	}
	selection := columnmapping.Selection{}
	for index, field := range []string{"history_date", "series_or_collection", "title", "crunchyroll_status", "format", "crunchyroll_url"} {
		id := index
		selection[field] = &id
	}
	confirmed, err := review.Datasets[0].Confirm(selection)
	if err != nil {
		t.Fatal(err)
	}
	mappings := columnmapping.Confirmations{"history": confirmed}
	archive, err := ParseMapped(context.Background(), strings.NewReader(input), mappings)
	if err != nil {
		t.Fatal(err)
	}
	got := archive.Records()[0].Snapshot()
	if got.Title != "Pilot" || got.SeriesTitle != "Synthetic Series" || got.Source.Status != "Watched" || got.Source.Row != 2 {
		t.Fatalf("mapping changed source semantics: %+v", got)
	}
	changed := strings.Replace(input, "episode_name", "changed_name", 1)
	if _, err := ParseMapped(context.Background(), strings.NewReader(changed), mappings); err == nil {
		t.Fatal("changed source schema accepted an obsolete confirmation")
	}
	foreign := strings.Replace(input, "www.crunchyroll.com", "other.invalid", 1)
	_, err = ParseMapped(context.Background(), strings.NewReader(foreign), mappings)
	var invalid *InputError
	if !errors.As(err, &invalid) {
		t.Fatalf("confirmed mapping bypassed provider URL validation: %v", err)
	}
}

func TestUnknownHistoryProfileRetainsIndependentSampleRows(t *testing.T) {
	input := "when,collection,item,progress,kind,link,evidence\n" +
		"2026-05-10,Synthetic Series,Pilot,Watched,Episode,https://www.crunchyroll.com/watch/ABC123XYZ/pilot,123\n" +
		"2026-05-11,Synthetic Series,Second,11m left,Episode,https://www.crunchyroll.com/watch/ABC123XYA/second,note\n"
	_, err := Parse(context.Background(), strings.NewReader(input))
	var review *columnmapping.Required
	if !errors.As(err, &review) || len(review.Datasets) != 1 {
		t.Fatalf("expected bounded review: %v", err)
	}
	evidence := review.Datasets[0].Profile.Columns[6]
	if evidence.Numeric != 1 || evidence.Text != 1 {
		t.Fatalf("retained samples reused the last row: %+v", evidence)
	}
}
