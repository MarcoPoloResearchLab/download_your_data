package recommendations

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix/tmdb"
)

// Catalog supplies production credits without access to a user's ratings or archive.
type Catalog interface {
	Crew(context.Context, string, int64, int, tmdb.Locale) ([]tmdb.Credit, error)
	Filmography(context.Context, int64, tmdb.Locale) ([]tmdb.WorkCredit, error)
}

// Rating records an explicit user action. Neutral actions only suppress suggestions.
type Rating struct {
	Work
	Value string `json:"value"`
}

// Source preserves the original job behind a normalized role on a rated title.
type Source struct {
	Rating
	Job string `json:"job"`
}

// Reason includes every rating that contributes to one shared person and role.
type Reason struct {
	PersonID     int64    `json:"person_id"`
	Person       string   `json:"person"`
	Role         string   `json:"role"`
	Job          string   `json:"job"`
	Sources      []Source `json:"sources"`
	Contribution float64  `json:"contribution"`
}

// Pick is a previously unseen work with a positive net affinity.
type Pick struct {
	Work
	Date    string   `json:"date"`
	Score   float64  `json:"score"`
	Reasons []Reason `json:"reasons"`
}

// Result describes the actual coverage of this bounded catalog traversal.
type Result struct {
	Policy  string `json:"policy"`
	Missing []Work `json:"missing"`
	Picks   []Pick `json:"picks"`
	Works   int    `json:"works"`
	People  int    `json:"people"`
}

const maxPeople = 12
const maxPicks = 12

type connection struct {
	person int64
	role   string
}

type evidence map[connection]*Reason

func (profile evidence) add(rating Rating, crew []tmdb.Credit, rules policy) bool {
	counted := map[connection]bool{}
	for _, credit := range crew {
		key := connection{credit.PersonID, roles[credit.Job]}
		if key.role == "" || counted[key] {
			continue
		}
		counted[key] = true
		if profile[key] == nil {
			profile[key] = &Reason{PersonID: key.person, Person: credit.Name, Role: key.role}
		}
		reason := profile[key]
		reason.Sources = append(reason.Sources, Source{rating, credit.Job})
		reason.Contribution += rules.signals[rating.Value]
	}
	return len(counted) > 0
}

// Order by the strongest absolute role affinity, then by stable catalog identity.
// Reserve up to three slots for counterevidence and fill unused slots from either group.
func (profile evidence) people(rules policy) []int64 {
	strengths := map[int64]float64{}
	positive := map[int64]bool{}
	for key, reason := range profile {
		reason.Contribution = rules.weights[key.role] * reason.Contribution / float64(1+len(reason.Sources))
		if reason.Contribution > 0 {
			positive[key.person] = true
		}
		if reason.Contribution != 0 {
			strengths[key.person] = max(strengths[key.person], math.Abs(reason.Contribution))
		}
	}
	people := make([]int64, 0, len(strengths))
	for person := range strengths {
		people = append(people, person)
	}
	slices.SortFunc(people, func(left, right int64) int {
		return cmp.Or(cmp.Compare(strengths[right], strengths[left]), cmp.Compare(left, right))
	})
	if len(positive) == 0 {
		return nil
	}
	if len(people) <= maxPeople {
		return people
	}
	required := min(len(positive), maxPeople-3)
	positives := max(required, maxPeople-(len(people)-len(positive)))
	negatives := maxPeople - positives
	selected := make([]int64, 0, maxPeople)
	for _, person := range people {
		if positive[person] && positives > 0 {
			selected = append(selected, person)
			positives--
		}
		if !positive[person] && negatives > 0 {
			selected = append(selected, person)
			negatives--
		}
	}
	return selected
}

// Rank issues only catalog IDs to the provider. A failed lookup invalidates the ranking.
func Rank(ctx context.Context, catalog Catalog, locale tmdb.Locale, ratings []Rating, history History) (Result, error) {
	rules := explicitRatings
	result := Result{Picks: []Pick{}, Policy: rules.version, Missing: []Work{}}
	excluded := map[string]bool{}
	profile := evidence{}
	for _, rating := range ratings {
		excluded[rating.ID] = true
		if rules.signals[rating.Value] == 0 || result.Works == calibrationSize {
			continue
		}
		kind, id, valid := rating.parse()
		if !valid {
			return Result{}, ErrInvalidRating
		}
		crew, err := catalog.Crew(ctx, kind, id, rating.Season, locale)
		if err != nil {
			var failure *tmdb.Error
			if !errors.As(err, &failure) || failure.HTTPStatus() != http.StatusNotFound {
				return Result{}, fmt.Errorf("lookup source credits: %w", err)
			}
		}
		result.Works++
		if !profile.add(rating, crew, rules) {
			result.Missing = append(result.Missing, rating.Work)
		}
	}
	candidates := map[string]*Pick{}
	for _, person := range profile.people(rules) {
		works, err := catalog.Filmography(ctx, person, locale)
		if err != nil {
			return Result{}, fmt.Errorf("lookup person credits: %w", err)
		}
		result.People++
		counted := map[struct{ id, role string }]bool{}
		for _, work := range works {
			role := roles[work.Job]
			reason := profile[connection{person, role}]
			if reason == nil || reason.Contribution == 0 {
				continue
			}
			title := Title(work.MediaType, work.TMDBID, work.Title)
			key := struct{ id, role string }{title.ID, role}
			if counted[key] || excluded[title.ID] || history.seen[title.ID] || history.unresolved[titleKey(title.Title)] {
				continue
			}
			counted[key] = true
			if candidates[title.ID] == nil {
				candidates[title.ID] = &Pick{Work: title, Date: work.Date}
			}
			pick := candidates[title.ID]
			shared := *reason
			shared.Job = work.Job
			pick.Reasons = append(pick.Reasons, shared)
		}
	}
	for _, pick := range candidates {
		slices.SortFunc(pick.Reasons, func(left, right Reason) int {
			return cmp.Or(cmp.Compare(right.Contribution, left.Contribution), cmp.Compare(left.PersonID, right.PersonID), cmp.Compare(left.Role, right.Role))
		})
		for _, reason := range pick.Reasons {
			pick.Score += reason.Contribution
		}
		if pick.Score > 0 {
			result.Picks = append(result.Picks, *pick)
		}
	}
	slices.SortFunc(result.Picks, func(left, right Pick) int {
		return cmp.Or(cmp.Compare(right.Score, left.Score), cmp.Compare(right.Date, left.Date), cmp.Compare(left.ID, right.ID))
	})
	result.Picks = result.Picks[:min(len(result.Picks), maxPicks)]
	return result, nil
}
