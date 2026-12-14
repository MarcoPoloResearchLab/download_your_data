package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/authentication"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
)

const importReviewsPath = "/api/import-reviews"

var importReviewProviders = []media.Provider{media.Netflix, media.PrimeVideo, media.Crunchyroll, media.YouTube}

var (
	errInvalidMapping    = errors.New("invalid import field mapping")
	errUnknownDataset    = errors.New("unknown import review dataset")
	errAdviceDisabled    = errors.New("import mapping advice is disabled")
	errAdviceUnavailable = errors.New("import mapping advice is unavailable")
)

type importReviews struct {
	config      runtimeconfig.Config
	netflix     *netflixWorkspaceRegistry
	prime       *primeOperations
	advisor     columnmapping.Advisor
	mutex       sync.Mutex
	suggestions map[reviewRequest]*mappingRequest
	closed      bool
}

type reviewRequest struct {
	user     string
	provider media.Provider
	id       string
}

type mappingRequest struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type importReviewResponse struct {
	Review *columnmapping.Review `json:"review"`
}

type importReviewList struct {
	Reviews            []columnmapping.Review `json:"reviews"`
	MappingSuggestions bool                   `json:"mapping_suggestions"`
}

type importMappingSuggestion struct {
	Mapping columnmapping.Selection `json:"mapping"`
}

func (service *importReviews) register(routes *http.ServeMux, logger *slog.Logger) {
	routes.HandleFunc("GET "+importReviewsPath, func(writer http.ResponseWriter, request *http.Request) {
		if err := requireQueryKeys(request, []string{"provider"}); err != nil {
			writeRequestError(writer, http.StatusBadRequest, "invalid_query")
			return
		}
		providers := importReviewProviders
		if query, present := request.URL.Query()["provider"]; present {
			if len(query) != 1 || !slices.Contains(providers, media.Provider(query[0])) {
				writeRequestError(writer, http.StatusBadRequest, "invalid_query")
				return
			}
			providers = []media.Provider{media.Provider(query[0])}
		}
		user, err := authentication.UserFromRequest(request)
		if err != nil {
			writeRequestError(writer, http.StatusInternalServerError, "internal_error")
			return
		}
		result := importReviewList{Reviews: []columnmapping.Review{}, MappingSuggestions: service.advisor != nil}
		for _, provider := range providers {
			review, err := service.review(request.Context(), user, provider)
			if err != nil {
				writeImportReviewError(writer, logger, provider, err)
				return
			}
			if review != nil {
				result.Reviews = append(result.Reviews, *review)
			}
		}
		writeJSON(writer, logger, http.StatusOK, result)
	})
	reviewPath := importReviewsPath + "/{provider}/{reviewID}"
	routes.HandleFunc("POST "+reviewPath+"/mapping-suggestions", reviewMutation(logger, func(writer http.ResponseWriter, request *http.Request, user authentication.AuthenticatedUser, provider media.Provider, id string) error {
		var payload struct {
			DatasetID           string `json:"dataset_id"`
			FieldNamesConfirmed bool   `json:"field_names_confirmed"`
		}
		if err := decodeJSONRequest(writer, request, &payload); err != nil {
			writeJSONRequestError(writer, err)
			return nil
		}
		if payload.DatasetID == "" {
			return errUnknownDataset
		}
		if !payload.FieldNamesConfirmed {
			writeRequestError(writer, http.StatusUnprocessableEntity, "field_names_confirmation_required")
			return nil
		}
		selection, err := service.suggest(request.Context(), user, provider, id, payload.DatasetID)
		if err != nil {
			return err
		}
		writeJSON(writer, logger, http.StatusOK, importMappingSuggestion{Mapping: selection})
		return nil
	}))
	routes.HandleFunc("PUT "+reviewPath+"/column-mapping", reviewMutation(logger, func(writer http.ResponseWriter, request *http.Request, user authentication.AuthenticatedUser, provider media.Provider, id string) error {
		var payload struct {
			Datasets map[string]columnmapping.Selection `json:"datasets"`
		}
		if err := decodeJSONRequest(writer, request, &payload); err != nil {
			writeJSONRequestError(writer, err)
			return nil
		}
		if err := service.confirm(request.Context(), user, provider, id, payload.Datasets); err != nil {
			return err
		}
		writeJSON(writer, logger, http.StatusAccepted, struct {
			Accepted bool `json:"accepted"`
		}{Accepted: true})
		return nil
	}))
	routes.HandleFunc("DELETE "+reviewPath, reviewMutation(logger, func(writer http.ResponseWriter, request *http.Request, user authentication.AuthenticatedUser, provider media.Provider, id string) error {
		if err := service.cancel(request.Context(), user, provider, id); err != nil {
			return err
		}
		writeNoContent(writer)
		return nil
	}))
}

type importReviewMutation func(http.ResponseWriter, *http.Request, authentication.AuthenticatedUser, media.Provider, string) error

func reviewMutation(logger *slog.Logger, operation importReviewMutation) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if err := requireQueryKeys(request, nil); err != nil {
			writeRequestError(writer, http.StatusBadRequest, "invalid_query")
			return
		}
		provider := media.Provider(request.PathValue("provider"))
		id := request.PathValue("reviewID")
		if !slices.Contains(importReviewProviders, provider) || !columnmapping.ValidReviewID(id) {
			writeRequestError(writer, http.StatusNotFound, "not_found")
			return
		}
		user, err := authentication.UserFromRequest(request)
		if err == nil {
			err = operation(writer, request, user, provider, id)
		}
		if err != nil {
			writeImportReviewError(writer, logger, provider, err)
		}
	}
}

func (service *importReviews) review(ctx context.Context, user authentication.AuthenticatedUser, provider media.Provider) (*columnmapping.Review, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if provider == media.Netflix {
		workspace, release, err := service.netflix.acquire(user)
		if err != nil {
			return nil, err
		}
		defer release()
		id, dataset, found := workspace.MappingReview()
		if !found {
			return nil, nil
		}
		return &columnmapping.Review{ID: id, Provider: string(provider), Datasets: []columnmapping.Dataset{dataset}}, nil
	}
	root, err := service.userRoot(user)
	if err != nil {
		return nil, err
	}
	review, prepared, err := columnmapping.ReadDraft(root, string(provider))
	if err != nil || review == nil {
		return nil, err
	}
	status, err := inspectReview(ctx, root, provider, review.ID, prepared)
	if err != nil || status != reviewPending {
		return nil, err
	}
	return review, nil
}

func (service *importReviews) suggest(ctx context.Context, user authentication.AuthenticatedUser, provider media.Provider, id, datasetID string) (columnmapping.Selection, error) {
	suggestionCtx, finish, err := service.beginSuggestion(ctx, reviewRequest{user.StorageID(), provider, id})
	if err != nil {
		return nil, err
	}
	defer finish()
	if provider == media.Netflix {
		if datasetID != netflix.ViewingActivityDataset {
			return nil, errUnknownDataset
		}
		workspace, release, err := service.netflix.acquire(user)
		if err != nil {
			return nil, err
		}
		defer release()
		return workspace.SuggestCSVMapping(suggestionCtx, id, service.advisor)
	}
	review, err := service.review(suggestionCtx, user, provider)
	if err != nil {
		return nil, err
	}
	if review == nil || review.ID != id {
		return nil, columnmapping.ErrDraftNotFound
	}
	if service.advisor == nil {
		return nil, errAdviceDisabled
	}
	index := slices.IndexFunc(review.Datasets, func(dataset columnmapping.Dataset) bool { return dataset.ID == datasetID })
	if index < 0 {
		return nil, errUnknownDataset
	}
	selection, err := service.advisor.Suggest(suggestionCtx, review.Datasets[index])
	if err != nil {
		if canceled := suggestionCtx.Err(); canceled != nil {
			return nil, canceled
		}
		return nil, errAdviceUnavailable
	}
	current, err := service.review(suggestionCtx, user, provider)
	if err != nil || current == nil || current.ID != id || suggestionCtx.Err() != nil {
		return nil, reviewChanged(err)
	}
	return selection, nil
}

func (service *importReviews) beginSuggestion(ctx context.Context, key reviewRequest) (context.Context, func(), error) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.closed {
		return nil, nil, errAdviceUnavailable
	}
	if service.suggestions[key] != nil {
		return nil, nil, columnmapping.ErrDraftBusy
	}
	suggestionCtx, cancel := context.WithCancel(ctx)
	request := &mappingRequest{cancel: cancel, done: make(chan struct{})}
	service.suggestions[key] = request
	return suggestionCtx, func() {
		cancel()
		service.mutex.Lock()
		defer service.mutex.Unlock()
		delete(service.suggestions, key)
		close(request.done)
	}, nil
}

func (service *importReviews) close() {
	service.mutex.Lock()
	service.closed = true
	pending := make([]*mappingRequest, 0, len(service.suggestions))
	for _, request := range service.suggestions {
		request.cancel()
		pending = append(pending, request)
	}
	service.mutex.Unlock()
	for _, request := range pending {
		<-request.done
	}
}

func reviewChanged(err error) error {
	if err != nil {
		return err
	}
	return columnmapping.ErrDraftConflict
}

func (service *importReviews) stopSuggestion(user authentication.AuthenticatedUser, provider media.Provider, id string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if request := service.suggestions[reviewRequest{user.StorageID(), provider, id}]; request != nil {
		request.cancel()
	}
}

func (service *importReviews) userRoot(user authentication.AuthenticatedUser) (privatepath.Root, error) {
	workspace, err := service.config.UserWorkspace(user)
	return workspace.Root(), err
}

func withImportDraft(root privatepath.Root, provider media.Provider, operation func(*columnmapping.DraftStore) error) error {
	store, err := columnmapping.OpenDraft(root, string(provider))
	if err != nil {
		return err
	}
	return errors.Join(operation(store), store.Close())
}

func writeImportReviewError(writer http.ResponseWriter, logger *slog.Logger, provider media.Provider, err error) {
	switch {
	case errors.Is(err, columnmapping.ErrDraftNotFound):
		writeRequestError(writer, http.StatusNotFound, "not_found")
	case errors.Is(err, columnmapping.ErrDraftBusy), errors.Is(err, columnmapping.ErrDraftConflict):
		writeRequestError(writer, http.StatusConflict, "conflict")
	case errors.Is(err, errInvalidMapping), errors.Is(err, errUnknownDataset):
		writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_mapping")
	case errors.Is(err, errAdviceDisabled):
		writeRequestError(writer, http.StatusConflict, "not_configured")
	case errors.Is(err, errAdviceUnavailable):
		writeRequestError(writer, http.StatusServiceUnavailable, "unavailable")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeRequestError(writer, http.StatusRequestTimeout, "canceled")
	default:
		switch provider {
		case media.Netflix:
			writeNetflixLibraryError(writer, logger, err)
		case media.PrimeVideo:
			writeMediaError(writer, logger, err)
		case media.Crunchyroll:
			writeCrunchyrollError(writer, logger, err)
		case media.YouTube:
			writeYouTubeError(writer, logger, err)
		}
	}
}
