package recommendations

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix/tmdb"
)

type testCatalog struct{ calls []string }

func (catalog *testCatalog) Crew(_ context.Context, kind string, id int64, season int, _ tmdb.Locale) ([]tmdb.Credit, error) {
	catalog.calls = append(catalog.calls, fmt.Sprintf("%s/%d/%d", kind, id, season))
	if id == 2 {
		return []tmdb.Credit{{PersonID: 3, Name: "Editor", Job: "Editor"}}, nil
	}
	return []tmdb.Credit{{PersonID: 1, Name: "Writer", Job: "Writer"}, {PersonID: 1, Name: "Writer", Job: "Screenplay"}, {PersonID: 3, Name: "Editor", Job: "Editor"}}, nil
}

func (catalog *testCatalog) Filmography(_ context.Context, person int64, _ tmdb.Locale) ([]tmdb.WorkCredit, error) {
	catalog.calls = append(catalog.calls, fmt.Sprintf("person/%d", person))
	if person == 3 {
		return []tmdb.WorkCredit{{TMDBID: 7, MediaType: "movie", Title: "Joint", Job: "Editor"}}, nil
	}
	works := []tmdb.WorkCredit{}
	for _, id := range []int64{7, 8, 8, 9, 10, 11, 12} {
		work := tmdb.WorkCredit{TMDBID: id, MediaType: "movie", Title: fmt.Sprint("Film ", id), Job: "Writer"}
		switch id {
		case 7:
			work.Title = "Joint"
		case 9:
			work.Job = "Director"
		case 11:
			work.MediaType = "series"
		}
		works = append(works, work)
	}
	return works, nil
}

func TestSignedRoleEvidence(testContext *testing.T) {
	catalog := &testCatalog{}
	ratings := []Rating{
		{Work: Work{ID: "tmdb:series:11", Title: "Series", Season: 2}, Value: "liked"},
		{Work: Work{ID: "tmdb:movie:2", Title: "Other"}, Value: "disliked"},
		{Work: Work{ID: "tmdb:movie:12", Title: "Hidden"}, Value: "dismissed"},
		{Work: Work{ID: "tmdb:movie:4", Title: "Neutral"}, Value: "mixed"},
	}
	history := History{seen: map[string]bool{"tmdb:movie:10": true}}
	result, err := Rank(testContext.Context(), catalog, tmdb.Locale{}, ratings, history)
	if err != nil || len(result.Picks) != 2 {
		testContext.Fatalf("picks %+v %v", result, err)
	}
	first, second := result.Picks[0], result.Picks[1]
	if first.ID != "tmdb:movie:8" || first.Score != 1.75 || second.Score != 1.25 || len(second.Reasons) != 2 || len(second.Reasons[1].Sources) != 2 {
		testContext.Fatalf("wrong scoring %+v", result)
	}
	if !reflect.DeepEqual(catalog.calls, []string{"series/11/2", "movie/2/0", "person/1", "person/3"}) {
		testContext.Fatalf("calls %v", catalog.calls)
	}
}

type sparseCatalog struct{ testCatalog }

func (catalog *sparseCatalog) Crew(ctx context.Context, kind string, id int64, season int, locale tmdb.Locale) ([]tmdb.Credit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	catalog.calls = append(catalog.calls, fmt.Sprint(season))
	if season == 1 {
		return nil, nil
	}
	return []tmdb.Credit{{PersonID: 1, Name: "Identical Name", Job: "Writer"}, {PersonID: 3, Name: "Identical Name", Job: "Editor"}}, nil
}

func TestLimitedEvidence(testContext *testing.T) {
	catalog := &sparseCatalog{}
	empty, err := Rank(testContext.Context(), catalog, tmdb.Locale{}, nil, History{})
	if err != nil || len(empty.Picks) > 0 || len(catalog.calls) != 0 {
		testContext.Fatal("empty profile queried catalog")
	}
	var ratings []Rating
	for season := 1; season <= 17; season++ {
		ratings = append(ratings, Rating{Work: Work{ID: "tmdb:series:101", Title: "Show", Season: season}, Value: "loved"})
	}
	result, err := Rank(testContext.Context(), catalog, tmdb.Locale{}, ratings, History{unresolved: map[string]bool{"film 8": true}})
	if err != nil || result.Works != 15 || result.People != 2 || len(result.Missing) != 1 || result.Missing[0].Season != 1 || result.Policy == "" || len(result.Picks) != 4 || len(result.Picks[0].Reasons) != 2 || result.Picks[0].Reasons[0].Sources[0].Job != "Writer" {
		testContext.Fatalf("unexpected coverage: %+v, %v", result, err)
	}
	again, err := Rank(testContext.Context(), catalog, tmdb.Locale{}, ratings, History{unresolved: map[string]bool{"film 8": true}})
	if err != nil || !reflect.DeepEqual(again, result) {
		testContext.Fatal("unstable ranking")
	}
	ctx, cancel := context.WithCancel(testContext.Context())
	cancel()
	if _, err = Rank(ctx, catalog, tmdb.Locale{}, ratings, History{}); !errors.Is(err, context.Canceled) {
		testContext.Fatalf("canceled request: %v", err)
	}
}

func TestNegativeCreditsCannotCrowdOutDiscovery(testContext *testing.T) {
	profile := evidence{}
	for person := int64(1); person <= maxPeople; person++ {
		profile.add(Rating{Value: "disliked"}, []tmdb.Credit{{PersonID: person, Job: "Writer"}}, explicitRatings)
	}
	profile.add(Rating{Value: "liked"}, []tmdb.Credit{{PersonID: 31, Job: "Editor"}}, explicitRatings)
	people := profile.people(explicitRatings)
	if len(people) != maxPeople || !slices.Contains(people, int64(31)) {
		testContext.Fatalf("lost positive credit: %v", people)
	}
}
