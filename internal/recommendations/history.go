// Package recommendations ranks unseen works from explicit ratings and production credits.
package recommendations

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
)

const calibrationSize = 15

// Work identifies a catalog title. A nonzero season narrows the source credits.
type Work struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Season int    `json:"season"`
}

// Title returns the viewing history identity for a catalog entry.
func Title(kind string, id int64, name string) Work {
	return Work{ID: media.CatalogID(kind, id), Title: name}
}

type workKey struct {
	id     string
	season int
}

func (work Work) key() workKey { return workKey{work.ID, work.Season} }

func (work Work) parse() (string, int64, bool) {
	parts := strings.Split(work.ID, ":")
	if len(parts) != 3 || parts[0] != "tmdb" || (parts[1] != "movie" && parts[1] != "series") {
		return "", 0, false
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	return parts[1], id, err == nil && id > 0 && work.ID == media.CatalogID(parts[1], id) && work.Season >= 0 && work.Season <= 999 && (work.Season == 0 || parts[1] == "series")
}

// Suggestion carries a source label so the user can recognize shared viewing.
type Suggestion struct {
	Work
	Profile  string         `json:"profile"`
	Provider media.Provider `json:"provider"`
	date     string
}

// History keeps all exclusions independent of the small calibration sample.
type History struct {
	Suggestions []Suggestion `json:"suggestions"`
	seen        map[string]bool
	unresolved  map[string]bool
}

func titleKey(value string) string { return strings.ToLower(strings.Join(strings.Fields(value), " ")) }

// Collect excludes consumed works across current providers, regardless of report pagination.
func Collect(records []media.Record, ratings []Rating) History {
	history := History{Suggestions: []Suggestion{}, seen: map[string]bool{}, unresolved: map[string]bool{}}
	answered := map[workKey]bool{}
	for _, rating := range ratings {
		answered[rating.key()] = true
	}
	type source struct {
		provider media.Provider
		label    string
	}
	type scopedWork struct {
		source
		workKey
	}
	recent := map[scopedWork]Suggestion{}
	for _, record := range records {
		if !record.IsConsumption() {
			continue
		}
		entry := record.Snapshot()
		if entry.Provider == media.YouTube {
			continue
		}
		metadata := entry.Metadata
		if metadata == nil {
			for _, label := range []string{entry.Title, entry.SearchTitle, entry.SeriesTitle, entry.Source.Collection} {
				if label != "" {
					history.unresolved[titleKey(label)] = true
				}
			}
			continue
		}
		work := Title(metadata.MediaType, metadata.TMDBID, metadata.Title)
		history.seen[work.ID] = true
		if metadata.MediaType == "series" {
			work.Season = entry.SeasonNumber
		}
		if answered[work.key()] {
			continue
		}
		scope := scopedWork{source{entry.Provider, entry.ProfileLabel}, work.key()}
		prior, exists := recent[scope]
		if !exists || prior.date < entry.Date {
			recent[scope] = Suggestion{Work: work, Profile: entry.ProfileLabel, Provider: entry.Provider, date: entry.Date}
		}
	}
	for _, suggestion := range recent {
		history.Suggestions = append(history.Suggestions, suggestion)
	}
	slices.SortFunc(history.Suggestions, func(left, right Suggestion) int {
		return cmp.Or(cmp.Compare(right.date, left.date), cmp.Compare(left.ID, right.ID), cmp.Compare(right.Season, left.Season), cmp.Compare(left.Provider, right.Provider), cmp.Compare(left.Profile, right.Profile))
	})
	counts := map[source]int{}
	history.Suggestions = slices.DeleteFunc(history.Suggestions, func(item Suggestion) bool {
		scope := source{item.Provider, item.Profile}
		counts[scope]++
		return counts[scope] > calibrationSize
	})
	return history
}
