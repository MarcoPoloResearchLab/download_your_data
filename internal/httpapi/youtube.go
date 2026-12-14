package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/authentication"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/youtube"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/runtimeconfig"
)

const (
	youtubeProviderPath       = "/api/providers/youtube"
	youtubeDeleteConfirmation = "delete-youtube-provider"
)

func registerYouTubeRoutes(routes *http.ServeMux, config runtimeconfig.Config, reviewService *importReviews, logger *slog.Logger) {
	withRoot := func(operation func(privatepath.Root, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(writer http.ResponseWriter, request *http.Request) {
			if err := requireQueryKeys(request, nil); err != nil {
				writeRequestError(writer, http.StatusBadRequest, "invalid_query")
				return
			}
			user, err := authentication.UserFromRequest(request)
			if err != nil {
				writeYouTubeError(writer, logger, err)
				return
			}
			workspace, err := config.UserWorkspace(user)
			if err != nil {
				writeYouTubeError(writer, logger, err)
				return
			}
			operation(workspace.Root(), writer, request)
		}
	}
	routes.HandleFunc("GET "+youtubeProviderPath, withRoot(func(root privatepath.Root, writer http.ResponseWriter, request *http.Request) {
		archive, err := youtube.Read(request.Context(), root)
		if err != nil {
			writeYouTubeError(writer, logger, err)
			return
		}
		writeYouTubeSnapshot(writer, logger, archive.Snapshot())
	}))
	routes.HandleFunc("PUT "+youtubeProviderPath, withRoot(func(root privatepath.Root, writer http.ResponseWriter, request *http.Request) {
		expected, ok := readCrunchyrollPrecondition(writer, request)
		if !ok {
			return
		}
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/zip" {
			writeRequestError(writer, http.StatusUnsupportedMediaType, "invalid_content_type")
			return
		}
		body := http.MaxBytesReader(writer, request.Body, youtube.MaxUploadBytes)
		defer body.Close()
		encoded, err := io.ReadAll(body)
		if err != nil {
			writeYouTubeError(writer, logger, err)
			return
		}
		change, review, err := stageOrApplySnapshot(request.Context(), root, media.YouTube, expected, encoded)
		if err != nil {
			writeImportReviewError(writer, logger, media.YouTube, err)
			return
		}
		if review != nil {
			writeJSON(writer, logger, http.StatusAccepted, importReviewResponse{Review: review})
			return
		}
		writeImportSnapshot(writer, logger, change.result, change.snapshot)
	}))
	routes.HandleFunc("DELETE "+youtubeProviderPath, withRoot(func(root privatepath.Root, writer http.ResponseWriter, request *http.Request) {
		expected, ok := readCrunchyrollPrecondition(writer, request)
		if !ok {
			return
		}
		var payload struct {
			Confirmation string `json:"confirmation"`
		}
		if err := decodeJSONRequest(writer, request, &payload); err != nil {
			writeJSONRequestError(writer, err)
			return
		}
		if payload.Confirmation != youtubeDeleteConfirmation {
			writeRequestError(writer, http.StatusUnprocessableEntity, "invalid_deletion_confirmation")
			return
		}
		user, err := authentication.UserFromRequest(request)
		if err == nil {
			err = reviewService.deleteSnapshot(request.Context(), user, root, media.YouTube, expected)
		}
		if err != nil {
			writeImportReviewError(writer, logger, media.YouTube, err)
			return
		}
		writeNoContent(writer)
	}))
}

func writeYouTubeSnapshot(writer http.ResponseWriter, logger *slog.Logger, snapshot youtube.Snapshot) {
	writeImportSnapshot(writer, logger, snapshot.Revision, snapshot)
}

func writeYouTubeError(writer http.ResponseWriter, logger *slog.Logger, err error) {
	var invalid *youtube.InputError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, youtube.ErrInvalidPersistence):
		logger.Error("YouTube operation failed", "error_type", "invalid_persistence")
		writeRequestError(writer, http.StatusInternalServerError, "invalid_persistence")
	case errors.Is(err, youtube.ErrTooLarge), errors.As(err, &tooLarge):
		writeRequestError(writer, http.StatusRequestEntityTooLarge, "upload_too_large")
	case errors.Is(err, youtube.ErrStaleRevision):
		writeRequestError(writer, http.StatusPreconditionFailed, "stale_revision")
	case errors.Is(err, youtube.ErrBusy):
		writeRequestError(writer, http.StatusConflict, "provider_busy")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeRequestError(writer, http.StatusRequestTimeout, "canceled")
	case errors.As(err, &invalid):
		writeJSON(writer, logger, http.StatusUnprocessableEntity, requestErrorResponse{
			Error: requestErrorPayload{Code: "invalid_youtube_archive", Row: invalid.Row},
		})
	default:
		logger.Error("YouTube operation failed", "error_type", "internal_error")
		writeRequestError(writer, http.StatusInternalServerError, "internal_error")
	}
}
