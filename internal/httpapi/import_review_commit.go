package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/authentication"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/crunchyroll"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/primevideo"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/youtube"
)

func (service *importReviews) confirm(ctx context.Context, user authentication.AuthenticatedUser, provider media.Provider, id string, selections map[string]columnmapping.Selection) error {
	if provider == media.Netflix {
		mapping, found := selections[netflix.ViewingActivityDataset]
		if !found || len(selections) != 1 {
			return errInvalidMapping
		}
		workspace, release, err := service.netflix.acquire(user)
		if err != nil {
			return err
		}
		defer release()
		_, err = workspace.ConfirmCSVMapping(id, mapping)
		return err
	}
	root, err := service.userRoot(user)
	if err != nil {
		return err
	}
	return withImportDraft(root, provider, func(store *columnmapping.DraftStore) error {
		if err := settleReview(ctx, root, provider, store); err != nil {
			return err
		}
		if previous, complete := store.Prepared(id); complete {
			if previous.Matches(selections) {
				return nil
			}
			return columnmapping.ErrDraftConflict
		}
		review := store.Review()
		if review == nil || review.ID != id {
			return columnmapping.ErrDraftNotFound
		}
		bound, err := columnmapping.ConfirmAll(review.Datasets, selections)
		if err != nil {
			return errors.Join(errInvalidMapping, err)
		}
		source, revision, err := store.Source(id)
		if err != nil {
			return err
		}
		change, err := service.prepareMappedSource(ctx, user, root, provider, id, revision, source, bound)
		if err != nil {
			return err
		}
		if err := store.Prepare(id, bound, change.result); err != nil {
			return err
		}
		service.stopSuggestion(user, provider, id)
		if err := change.apply(); err != nil {
			return err
		}
		return store.Complete(id)
	})
}

func (service *importReviews) cancel(ctx context.Context, user authentication.AuthenticatedUser, provider media.Provider, id string) error {
	if provider == media.Netflix {
		workspace, release, err := service.netflix.acquire(user)
		if err != nil {
			return err
		}
		defer release()
		return workspace.CancelMappingReview(ctx, id)
	}
	root, err := service.userRoot(user)
	if err != nil {
		return err
	}
	return withImportDraft(root, provider, func(store *columnmapping.DraftStore) error {
		if review := store.Review(); review == nil || review.ID != id {
			return columnmapping.ErrDraftNotFound
		}
		if err := settleReview(ctx, root, provider, store); err != nil {
			return err
		}
		if store.Review() == nil {
			return columnmapping.ErrDraftConflict
		}
		service.stopSuggestion(user, provider, id)
		if provider == media.PrimeVideo {
			if err := service.prime.transaction(ctx, user, func(prime *primevideo.Store) error { return prime.DeleteGeneration(id) }); err != nil {
				return err
			}
		}
		return store.Clear()
	})
}

type reviewStatus int

const (
	reviewPending reviewStatus = iota
	reviewCommitted
	reviewObsolete
)

// inspectReview compares atomically published snapshots without modifying either one.
func inspectReview(ctx context.Context, root privatepath.Root, provider media.Provider, id string, prepared *columnmapping.PreparedImport) (reviewStatus, error) {
	if provider == media.PrimeVideo {
		generation, err := primevideo.ReadGeneration(ctx, root, id)
		var failure *primevideo.Error
		if errors.As(err, &failure) && failure.Code == "not_found" {
			return reviewObsolete, nil
		}
		if err != nil {
			return reviewPending, err
		}
		if generation.State == primevideo.Receiving {
			return reviewPending, nil
		}
		if prepared != nil && generation.Preview != nil && prepared.Result == primePreviewIdentity(*generation.Preview) {
			return reviewCommitted, nil
		}
		return reviewObsolete, nil
	}
	if prepared != nil {
		revision, err := currentImportRevision(ctx, root, provider)
		if err != nil {
			return reviewPending, err
		}
		if revision == prepared.Result {
			return reviewCommitted, nil
		}
	}
	return reviewPending, nil
}

// settleReview finalizes an interrupted provider write under the draft writer lease.
func settleReview(ctx context.Context, root privatepath.Root, provider media.Provider, store *columnmapping.DraftStore) error {
	review := store.Review()
	if review == nil {
		return nil
	}
	prepared, _ := store.Prepared(review.ID)
	status, err := inspectReview(ctx, root, provider, review.ID, prepared)
	if err != nil {
		return err
	}
	switch status {
	case reviewCommitted:
		return store.Complete(review.ID)
	case reviewObsolete:
		return store.Clear()
	}
	return nil
}

type preparedSourceChange struct {
	result   string
	snapshot any
	apply    func() error
}

func (service *importReviews) prepareMappedSource(ctx context.Context, user authentication.AuthenticatedUser, root privatepath.Root, provider media.Provider, id, revision string, encoded []byte, bound columnmapping.Confirmations) (preparedSourceChange, error) {
	if provider != media.PrimeVideo {
		return prepareSnapshotChange(ctx, root, provider, revision, encoded, bound)
	}
	bundle, err := primevideo.ParseMappedArchive(ctx, encoded, bound)
	if err != nil {
		return preparedSourceChange{}, err
	}
	return preparedSourceChange{
		result: primePreviewIdentity(bundle.Preview()),
		apply: func() error {
			return service.prime.transaction(ctx, user, func(prime *primevideo.Store) error {
				_, err := prime.UploadMappedArchive(ctx, id, bundle)
				return err
			})
		},
	}, nil
}

func primePreviewIdentity(preview primevideo.Preview) string {
	return columnmapping.HeaderSHA256([]string{preview.SourceHash, preview.MappingHash})
}

func prepareSnapshotChange(ctx context.Context, root privatepath.Root, provider media.Provider, revision string, encoded []byte, bound columnmapping.Confirmations) (preparedSourceChange, error) {
	switch provider {
	case media.Crunchyroll:
		archive, err := crunchyroll.ParseMapped(ctx, bytes.NewReader(encoded), bound)
		if err != nil {
			return preparedSourceChange{}, err
		}
		snapshot := archive.Snapshot()
		return preparedSourceChange{result: snapshot.Revision, snapshot: snapshot, apply: func() error {
			_, err := crunchyroll.Replace(ctx, root, revision, archive)
			return err
		}}, nil
	case media.YouTube:
		archive, err := youtube.ParseMapped(ctx, bytes.NewReader(encoded), bound)
		if err != nil {
			return preparedSourceChange{}, err
		}
		snapshot := archive.Snapshot()
		return preparedSourceChange{result: snapshot.Revision, snapshot: snapshot, apply: func() error {
			_, err := youtube.Replace(ctx, root, revision, archive)
			return err
		}}, nil
	default:
		return preparedSourceChange{}, fmt.Errorf("unsupported snapshot import provider %q", provider)
	}
}

func currentImportRevision(ctx context.Context, root privatepath.Root, provider media.Provider) (string, error) {
	if provider == media.Crunchyroll {
		archive, err := crunchyroll.Read(ctx, root)
		return archive.Snapshot().Revision, err
	}
	archive, err := youtube.Read(ctx, root)
	return archive.Snapshot().Revision, err
}

func stageOrApplySnapshot(ctx context.Context, root privatepath.Root, provider media.Provider, revision string, encoded []byte) (preparedSourceChange, *columnmapping.Review, error) {
	var change preparedSourceChange
	var review *columnmapping.Review
	err := withImportDraft(root, provider, func(store *columnmapping.DraftStore) error {
		if err := settleReview(ctx, root, provider, store); err != nil {
			return err
		}
		pending, err := store.PendingUpload("", revision, encoded)
		if pending != nil || err != nil {
			review = pending
			return err
		}
		result, err := prepareSnapshotChange(ctx, root, provider, revision, encoded, nil)
		var required *columnmapping.Required
		if errors.As(err, &required) {
			actual, err := currentImportRevision(ctx, root, provider)
			if err != nil {
				return err
			}
			if actual != revision {
				if provider == media.Crunchyroll {
					return crunchyroll.ErrStaleRevision
				}
				return youtube.ErrStaleRevision
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			review, err = store.Stage("", revision, required.Datasets, encoded)
			return err
		}
		if err != nil {
			return err
		}
		change = result
		return result.apply()
	})
	return change, review, err
}

func (service *importReviews) deleteSnapshot(ctx context.Context, user authentication.AuthenticatedUser, root privatepath.Root, provider media.Provider, revision string) error {
	return withImportDraft(root, provider, func(store *columnmapping.DraftStore) error {
		var err error
		if provider == media.Crunchyroll {
			err = crunchyroll.Delete(ctx, root, revision)
		} else {
			err = youtube.Delete(ctx, root, revision)
		}
		if err != nil {
			return err
		}
		if review := store.Review(); review != nil {
			service.stopSuggestion(user, provider, review.ID)
		}
		return store.Clear()
	})
}

func primeImportBoundary(logger *slog.Logger, operation func(authentication.AuthenticatedUser, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if err := requireQueryKeys(request, nil); err != nil {
			writeRequestError(writer, http.StatusBadRequest, "invalid_query")
			return
		}
		user, err := authentication.UserFromRequest(request)
		if err != nil {
			writeMediaError(writer, logger, err)
			return
		}
		operation(user, writer, request)
	}
}

func (service *importReviews) uploadPrime(ctx context.Context, user authentication.AuthenticatedUser, id string, encoded []byte) (primevideo.Generation, *columnmapping.Review, error) {
	root, err := service.userRoot(user)
	if err != nil {
		return primevideo.Generation{}, nil, err
	}
	var generation primevideo.Generation
	var review *columnmapping.Review
	err = withImportDraft(root, media.PrimeVideo, func(draft *columnmapping.DraftStore) error {
		if err := settleReview(ctx, root, media.PrimeVideo, draft); err != nil {
			return err
		}
		if pending, err := draft.PendingUpload(id, "", encoded); pending != nil || err != nil {
			review = pending
			return err
		}
		return service.prime.transaction(ctx, user, func(store *primevideo.Store) error {
			result, err := store.Upload(ctx, id, encoded)
			var required *columnmapping.Required
			if errors.As(err, &required) {
				if err := ctx.Err(); err != nil {
					return err
				}
				review, err = draft.Stage(id, "", required.Datasets, encoded)
				return err
			}
			generation = result
			return err
		})
	})
	return generation, review, err
}

func (service *importReviews) deletePrime(ctx context.Context, user authentication.AuthenticatedUser, id string) error {
	root, err := service.userRoot(user)
	if err != nil {
		return err
	}
	return withImportDraft(root, media.PrimeVideo, func(draft *columnmapping.DraftStore) error {
		return service.prime.transaction(ctx, user, func(store *primevideo.Store) error {
			if id == "" {
				service.prime.cancelUser(user)
				if err := store.DeleteProvider(); err != nil {
					return err
				}
			} else {
				if err := store.DeleteGeneration(id); err != nil {
					return err
				}
				service.prime.cancelGeneration(user, id)
			}
			review := draft.Review()
			if review != nil && (id == "" || review.ID == id) {
				service.stopSuggestion(user, media.PrimeVideo, review.ID)
			}
			if id == "" || (review != nil && review.ID == id) {
				return draft.Clear()
			}
			return nil
		})
	})
}
