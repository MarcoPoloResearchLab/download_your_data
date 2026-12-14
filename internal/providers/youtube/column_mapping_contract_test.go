package youtube

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
)

func TestParseRecognizesReorderedAndExtraJSONFields(t *testing.T) {
	input := `[{"extra":"Synthetic note","time":"2026-11-20T10:30:00+02:00","products":["YouTube"],"titleUrl":"https://www.youtube.com/watch?v=abcdefghijk","title":"Watched Synthetic video","header":"YouTube","subtitles":[{"name":"Synthetic Channel"}]}]`
	archive, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, map[string]string{watchPath: input})))
	if err != nil {
		t.Fatal(err)
	}
	got := archive.Records()[0].Snapshot()
	if got.Title != "Watched Synthetic video" || got.Timestamp != "2026-11-20T08:30:00Z" || got.Source.Collection != "Synthetic Channel" || got.Source.Row != 2 {
		t.Fatalf("known field names lost source evidence: %+v", got)
	}
}

func TestParseRejectsDuplicateJSONFieldNames(t *testing.T) {
	input := `[{"header":"YouTube","title":"Watched Synthetic video","time":"2026-11-20T10:30:00Z","time":"2026-11-21T10:30:00Z"}]`
	_, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, map[string]string{watchPath: input})))
	var invalid *InputError
	if !errors.As(err, &invalid) {
		t.Fatalf("duplicate JSON names must be a typed source failure: %v", err)
	}
}

func TestParseMappedIndependentWatchAndSearchFields(t *testing.T) {
	watch := `[{"header":"YouTube","name":"Watched Synthetic video","time":1795170600,"occurred":"2026-11-20T10:30:00Z","link":"https://www.youtube.com/watch?v=abcdefghijk"}]`
	search := `[{"header":"YouTube","query_text":"Searched for Synthetic query","occurred":"2026-11-20T10:31:00Z"}]`
	encoded := fixtureZIP(t, map[string]string{watchPath: watch, searchPath: search})
	_, err := ParseMapped(context.Background(), bytes.NewReader(encoded), nil)
	var review *columnmapping.Required
	if !errors.As(err, &review) || len(review.Datasets) != 2 {
		t.Fatalf("both independent schemas must require review: %v", err)
	}
	confirmations := columnmapping.Confirmations{}
	for _, dataset := range review.Datasets {
		selection := columnmapping.Selection{"title": nil, "time": nil, "title_url": nil}
		for _, column := range dataset.Profile.Columns {
			id := column.ID
			switch column.Name {
			case "name", "query_text":
				selection["title"] = &id
			case "occurred":
				selection["time"] = &id
			case "link":
				selection["title_url"] = &id
			}
		}
		confirmation, err := dataset.Confirm(selection)
		if err != nil {
			t.Fatal(err)
		}
		confirmations[dataset.ID] = confirmation
	}
	archive, err := ParseMapped(context.Background(), bytes.NewReader(encoded), confirmations)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Records()) != 2 {
		t.Fatal("mapped source entry count changed")
	}
	for _, record := range archive.Records() {
		got := record.Snapshot()
		if got.Kind == media.ActivityEntry && (got.Title != "Watched Synthetic video" || got.Source.URL != "https://www.youtube.com/watch?v=abcdefghijk" || got.Timestamp != "2026-11-20T10:30:00Z") {
			t.Fatalf("watch mapping: %+v", got)
		}
		if got.Kind == media.Search && got.Title != "Searched for Synthetic query" {
			t.Fatalf("search mapping: %+v", got)
		}
	}
	changed := fixtureZIP(t, map[string]string{watchPath: strings.Replace(watch, "\"name\"", "\"renamed\"", 1), searchPath: search})
	if _, err := ParseMapped(context.Background(), bytes.NewReader(changed), confirmations); err == nil {
		t.Fatal("changed JSON fields accepted an obsolete confirmation")
	}
	foreign := fixtureZIP(t, map[string]string{watchPath: strings.Replace(watch, "\"YouTube\"", "\"Another service\"", 1), searchPath: search})
	_, err = ParseMapped(context.Background(), bytes.NewReader(foreign), confirmations)
	var invalid *InputError
	if !errors.As(err, &invalid) {
		t.Fatalf("confirmed mapping bypassed source identity validation: %v", err)
	}
}

func TestUnknownWatchTitleNeedsReviewWithoutDroppingIt(t *testing.T) {
	input := `[{"header":"YouTube","name":"Watched Synthetic video","time":"2026-11-20T10:30:00Z"}]`
	_, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, map[string]string{watchPath: input})))
	var review *columnmapping.Required
	if !errors.As(err, &review) || len(review.Datasets) != 1 || review.Datasets[0].Defaults.Index("time") == -1 {
		t.Fatalf("renamed title was silently dropped: %v", err)
	}
}

func TestJSONReviewBindsFieldNamesBeyondTheSample(t *testing.T) {
	entries := make([]string, columnmapping.MaxSampleRows+1)
	for index := range entries {
		entries[index] = `{"header":"YouTube","name":"Watched Synthetic video","occurred":"2026-11-20T10:30:00Z"}`
	}
	entries[len(entries)-1] = strings.TrimSuffix(entries[len(entries)-1], "}") + `,"late":"Synthetic metadata"}`
	input := "[" + strings.Join(entries, ",") + "]"
	encoded := fixtureZIP(t, map[string]string{watchPath: input})
	_, err := Parse(context.Background(), bytes.NewReader(encoded))
	var review *columnmapping.Required
	if !errors.As(err, &review) || len(review.Datasets) != 1 {
		t.Fatalf("expected review: %v", err)
	}
	dataset := review.Datasets[0]
	selection := columnmapping.Selection{"title": nil, "time": nil, "title_url": nil}
	foundLate := false
	for _, column := range dataset.Profile.Columns {
		id := column.ID
		switch column.Name {
		case "name":
			selection["title"] = &id
		case "occurred":
			selection["time"] = &id
		case "late":
			foundLate = true
			if column.NonEmpty != 0 {
				t.Fatal("late value entered the bounded sample")
			}
		}
	}
	if !foundLate || dataset.Profile.SampledRows != columnmapping.MaxSampleRows {
		t.Fatal("complete field set or bounded sample was lost")
	}
	confirmed, err := dataset.Confirm(selection)
	if err != nil {
		t.Fatal(err)
	}
	changed := fixtureZIP(t, map[string]string{watchPath: strings.Replace(input, `"late"`, `"changed"`, 1)})
	if _, err := ParseMapped(context.Background(), bytes.NewReader(changed), columnmapping.Confirmations{dataset.ID: confirmed}); err == nil {
		t.Fatal("late field change did not invalidate confirmation")
	}
}

func TestUnknownWatchRepresentationsRequireReviewAlongsideKnownFields(t *testing.T) {
	for name, input := range map[string]string{
		"renamed title with URL": `[{"header":"YouTube","name":"Watched Synthetic video","titleUrl":"https://www.youtube.com/watch?v=abcdefghijk","time":"2026-11-20T10:30:00Z"}]`,
		"renamed URL with title": `[{"header":"YouTube","title":"Watched Synthetic video","link":"https://www.youtube.com/watch?v=abcdefghijk","time":"2026-11-20T10:30:00Z"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, map[string]string{watchPath: input})))
			var required *columnmapping.Required
			if !errors.As(err, &required) || len(required.Datasets) != 1 {
				t.Fatalf("unknown available representation was silently discarded: %v", err)
			}
		})
	}
}

func TestDeletedWatchWithOnlyKnownFieldsRemainsRecognized(t *testing.T) {
	input := `[{"header":"YouTube","time":"2026-11-20T10:30:00Z"},{"header":"YouTube","title":"Deleted video","time":"2026-11-20T10:31:00Z"}]`
	archive, err := Parse(context.Background(), bytes.NewReader(fixtureZIP(t, map[string]string{watchPath: input})))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Records()) != 2 {
		t.Fatal("known deleted-video entries were lost")
	}
}
