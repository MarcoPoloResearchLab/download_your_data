package recommendations

import (
	"errors"
	"os"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
)

func TestRatingConflictsAndCorruption(testContext *testing.T) {
	root, err := privatepath.NewRoot(testContext.TempDir() + "/data")
	if err != nil {
		testContext.Fatal(err)
	}
	current, err := Read(testContext.Context(), root)
	if err != nil {
		testContext.Fatal(err)
	}
	rating := Rating{Work: Title("movie", 12, "Film"), Value: "loved"}
	saved, err := Change(testContext.Context(), root, current.Revision, rating)
	if err != nil || len(saved.Ratings) != 1 {
		testContext.Fatalf("save %v: %v", saved, err)
	}
	rating.Value = "mixed"
	if _, err = Change(testContext.Context(), root, current.Revision, rating); !errors.Is(err, ErrConflict) {
		testContext.Fatalf("stale save: %v", err)
	}
	updated, err := Change(testContext.Context(), root, saved.Revision, rating)
	if err != nil || len(updated.Ratings) != 1 || updated.Ratings[0].Value != "mixed" {
		testContext.Fatalf("update %v: %v", updated, err)
	}
	rating.Season = 1
	if _, err = Change(testContext.Context(), root, updated.Revision, rating); !errors.Is(err, ErrInvalidRating) {
		testContext.Fatalf("movie season: %v", err)
	}
	file, err := root.File(statePath)
	if err != nil {
		testContext.Fatal(err)
	}
	if err = os.Truncate(file.Path(), 1); err != nil {
		testContext.Fatal(err)
	}
	if _, err = Read(testContext.Context(), root); err == nil {
		testContext.Fatal("damaged ratings lost silently")
	}
}
