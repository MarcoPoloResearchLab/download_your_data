package columnmapping

import (
	"strings"
	"testing"
)

func TestSharedProfileAndSchemaReview(t *testing.T) {
	schema := Schema{ID: "history", Label: "History", Fields: []Field{
		{ID: "date", Label: "Date watched", Meaning: "The date the activity occurred.", Names: []string{"Watch Date"}, Required: true},
		{ID: "title", Label: "Title", Meaning: "The source title.", Names: []string{"Title"}},
		{ID: "series", Label: "Series", Meaning: "The series containing the episode.", Names: []string{"Series"}},
	}, RequiredGroups: [][]string{{"title", "series"}}}
	known, matched := schema.Match([]string{"Series", "ignored", " watch date "})
	if !matched || known.Index("date") != 2 || known.Index("series") != 0 || known.Index("title") != -1 {
		t.Fatalf("recognized reordered fields = %v, matched = %v", known, matched)
	}
	parser, header, err := OpenCSV(strings.NewReader("\ufeffContent,Released,Watch Date,Played at\nPrivate example,2024-03-01,1/4/26,2026-01-04T03:00:00Z\n"))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := SampleCSV(t.Context(), header, parser)
	if err != nil {
		t.Fatal(err)
	}
	if profile.SampledRows != 1 || profile.Columns[2].MDYDates != 1 || profile.Columns[1].ISODates != 1 || profile.Columns[3].Timestamps != 1 {
		t.Fatalf("unexpected type counts: %+v", profile)
	}
	dataset := NewDataset(schema, profile)
	if dataset.Defaults.Index("date") != 2 || dataset.Defaults.Index("title") != -1 {
		t.Fatalf("partial defaults = %v", dataset.Defaults)
	}
	if _, err := dataset.Confirm(dataset.Defaults); err == nil {
		t.Fatal("confirmation accepted no title")
	}
	title, watchDate := 0, 2
	selection := Selection{"title": &title, "date": &watchDate}
	confirmed, err := dataset.Confirm(selection)
	if err != nil || confirmed.Check(header) != nil || confirmed.Index("title") != 0 {
		t.Fatalf("valid reviewed fields = %+v, err = %v", confirmed, err)
	}
	header[0], header[1] = header[1], header[0]
	if confirmed.Check(header) == nil {
		t.Fatal("confirmation accepted a reordered source")
	}
}

func TestMatchDoesNotAutoSelectDuplicateNames(t *testing.T) {
	schema := Schema{Fields: []Field{{ID: "title", Names: []string{"Title"}, Required: true}}}
	selection, matched := schema.Match([]string{"Title", "Title"})
	if matched || selection.Index("title") != -1 {
		t.Fatal("matched ambiguous repeated source columns")
	}
}
