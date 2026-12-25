package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/authentication"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix/tmdb"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/recommendations"
)

const recommendationsPath = viewingHistoryPath + "/recommendations"

type recommendationHandler func(http.ResponseWriter, *http.Request, privatepath.Root)

func registerRecommendationRoutes(routes *http.ServeMux, operations *primeOperations, logger *slog.Logger, readRecords func(http.ResponseWriter, *http.Request, func(media.Provider) bool) ([]media.Record, bool)) {
	catalog, configured := operations.client.(recommendations.Catalog)
	register := func(method, suffix string, handler recommendationHandler) {
		routes.HandleFunc(method+" "+recommendationsPath+suffix, func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Cache-Control", "no-store")
			if err := requireQueryKeys(request, nil); err != nil {
				writeRequestError(writer, http.StatusBadRequest, "invalid_query")
				return
			}
			user, err := authentication.UserFromRequest(request)
			if err != nil {
				writeRequestError(writer, http.StatusInternalServerError, "internal_error")
				return
			}
			workspace, err := operations.config.UserWorkspace(user)
			if err != nil {
				writeMediaError(writer, logger, err)
				return
			}
			handler(writer, request, workspace.Root())
		})
	}
	include := func(provider media.Provider) bool { return provider != media.YouTube }
	register(http.MethodGet, "", func(writer http.ResponseWriter, request *http.Request, root privatepath.Root) {
		current, err := recommendations.Read(request.Context(), root)
		if err != nil {
			writeMediaError(writer, logger, err)
			return
		}
		records, ok := readRecords(writer, request, include)
		if !ok {
			return
		}
		writeJSON(writer, logger, http.StatusOK, struct {
			recommendations.Snapshot
			recommendations.History
			Configured bool `json:"configured"`
		}{current, recommendations.Collect(records, current.Ratings), configured})
	})
	register(http.MethodPost, "/rating-edits", func(writer http.ResponseWriter, request *http.Request, root privatepath.Root) {
		var payload struct {
			Revision string                 `json:"revision"`
			Rating   recommendations.Rating `json:"rating"`
		}
		if err := decodeJSONRequest(writer, request, &payload); err != nil {
			writeJSONRequestError(writer, err)
			return
		}
		if payload.Revision == "" {
			writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_rating")
			return
		}
		current, err := recommendations.Change(request.Context(), root, payload.Revision, payload.Rating)
		switch {
		case errors.Is(err, recommendations.ErrInvalidRating):
			writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_rating")
		case errors.Is(err, recommendations.ErrConflict):
			writeRequestError(writer, http.StatusConflict, "ratings_changed")
		case err != nil:
			writeMediaError(writer, logger, err)
		default:
			writeJSON(writer, logger, http.StatusOK, current)
		}
	})
	register(http.MethodPost, "/title-searches", func(writer http.ResponseWriter, request *http.Request, _ privatepath.Root) {
		var payload struct {
			Query  string `json:"query"`
			Locale string `json:"locale"`
		}
		if err := decodeJSONRequest(writer, request, &payload); err != nil {
			writeJSONRequestError(writer, err)
			return
		}
		if !configured {
			writeRequestError(writer, http.StatusServiceUnavailable, "tmdb_not_configured")
			return
		}
		locale, err := tmdb.NewLocale(payload.Locale)
		if err != nil {
			writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_locale")
			return
		}
		matches, err := operations.client.Search(request.Context(), payload.Query, locale)
		if err != nil {
			writeCreditError(writer, err)
			return
		}
		type titleMatch struct {
			recommendations.Work
			Year string `json:"year"`
		}
		titles := []titleMatch{}
		for _, match := range matches {
			titles = append(titles, titleMatch{recommendations.Title(string(match.MediaType), match.TMDBID, match.Title), match.Year})
		}
		writeJSON(writer, logger, http.StatusOK, struct {
			Titles []titleMatch `json:"titles"`
		}{titles})
	})
	register(http.MethodPost, "", func(writer http.ResponseWriter, request *http.Request, root privatepath.Root) {
		var payload struct {
			Revision string `json:"revision"`
			Locale   string `json:"locale"`
		}
		if err := decodeJSONRequest(writer, request, &payload); err != nil {
			writeJSONRequestError(writer, err)
			return
		}
		if !configured {
			writeRequestError(writer, http.StatusServiceUnavailable, "tmdb_not_configured")
			return
		}
		locale, err := tmdb.NewLocale(payload.Locale)
		if err != nil {
			writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_locale")
			return
		}
		current, err := recommendations.Read(request.Context(), root)
		if err != nil {
			writeMediaError(writer, logger, err)
			return
		}
		if current.Revision != payload.Revision {
			writeRequestError(writer, http.StatusConflict, "ratings_changed")
			return
		}
		records, ok := readRecords(writer, request, include)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
		defer cancel()
		result, err := recommendations.Rank(ctx, catalog, locale, current.Ratings, recommendations.Collect(records, current.Ratings))
		if err != nil {
			writeCreditError(writer, err)
			return
		}
		writeJSON(writer, logger, http.StatusOK, struct {
			recommendations.Result
			AsOf string `json:"as_of"`
		}{result, time.Now().UTC().Format(time.DateOnly)})
	})
}

func writeCreditError(writer http.ResponseWriter, err error) {
	var failure *tmdb.Error
	if errors.As(err, &failure) {
		switch failure.Code() {
		case tmdb.ErrorInvalidRequest:
			writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_query")
			return
		case tmdb.ErrorRateLimited:
			writeRequestError(writer, http.StatusTooManyRequests, "catalog_busy")
			return
		}
	}
	writeRequestError(writer, http.StatusBadGateway, "catalog_unavailable")
}
