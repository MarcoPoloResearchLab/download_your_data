package netflix_test

import (
	"strings"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix"
)

func TestViewingActivityCSVProfileAndMapping(testContext *testing.T) {
	const source = `Program,Release date,Watched on,Series,Minutes
Synthetic Series: Season 1: Opening,2024-01-01,2026-01-02,Synthetic Series,20
,2024-02-01,1/3/26,Unknown,24
Synthetic Film,2024-03-01,2026-01-04,,90
`
	profile, err := netflix.ReadCSVMappingProfile(testContext.Context(), strings.NewReader(source))
	if err != nil {
		testContext.Fatal(err)
	}
	if profile.SampledRows != 3 || len(profile.Columns) != 5 || profile.Columns[2].Name != "Watched on" ||
		profile.Columns[2].MDYDates != 1 || profile.Columns[2].ISODates != 2 || profile.Columns[4].Numeric != 3 ||
		profile.Columns[0].NonEmpty != 2 || profile.Columns[0].Text != 2 {
		testContext.Fatalf("unexpected profile: %+v", profile)
	}
	title, date, baseTitle := 0, 2, 3
	dataset := netflix.MappingDataset(profile)
	mapping, err := dataset.Confirm(columnmapping.Selection{"title": &title, "date": &date, "base_title": &baseTitle})
	if err != nil {
		testContext.Fatal(err)
	}
	limits := mustCSVLimits(testContext, 10, 128, 512)
	parsed, err := netflix.ParseMappedViewingActivity(testContext.Context(), strings.NewReader(source), limits, netflix.AllDates(), mapping)
	if err != nil {
		testContext.Fatal(err)
	}
	if len(parsed.Activities) != 2 || parsed.ExcludedUntitledRows != 1 || parsed.Activities[1].SourceRow() != 4 ||
		parsed.Activities[0].RawDate() != "2026-01-02" || parsed.Activities[0].TitleIdentity().SearchTitle() != "Synthetic Series" {
		testContext.Fatalf("unexpected mapped import: %+v", parsed)
	}
	changedHeader := strings.Replace(source, "Watched on", "Another date", 1)
	_, err = netflix.ParseMappedViewingActivity(testContext.Context(), strings.NewReader(changedHeader), limits, netflix.AllDates(), mapping)
	requireCSVError(testContext, err, netflix.CSVErrorInvalidHeader, 1)
	if _, err := dataset.Confirm(columnmapping.Selection{"title": &title, "date": &title}); err == nil {
		testContext.Fatal("the same source column was accepted for two fields")
	}
}
