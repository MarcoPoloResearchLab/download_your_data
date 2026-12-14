package library

import (
	"context"
	"io"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/netflix"
)

// MappingReview returns the pending Netflix dataset in the shared review shape.
func (workspace *Workspace) MappingReview() (string, columnmapping.Dataset, bool) {
	workspace.mutex.Lock()
	defer workspace.mutex.Unlock()
	generation, err := workspace.mappingGenerationLocked(workspace.repository.state.BuildingID)
	if err != nil {
		return "", columnmapping.Dataset{}, false
	}
	return generation.ID, netflix.MappingDataset(generation.MappingProfile.Clone()), true
}

// CancelMappingReview cancels exactly the addressed pending review.
func (workspace *Workspace) CancelMappingReview(ctx context.Context, generationID string) error {
	if ctx == nil || !validGenerationID(generationID) {
		return newLibraryError(ErrorInvalidRequest, generationID, 0, nil)
	}
	workspace.mutex.Lock()
	defer workspace.mutex.Unlock()
	if _, err := workspace.mappingGenerationLocked(generationID); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return newLibraryError(ErrorCanceled, generationID, 0, err)
	}
	return workspace.failGenerationLocked(generationID, newLibraryError(ErrorCanceled, generationID, 0, context.Canceled))
}

// SuggestCSVMapping advises on one pending import without changing its selection.
func (workspace *Workspace) SuggestCSVMapping(ctx context.Context, generationID string, advisor columnmapping.Advisor) (columnmapping.Selection, error) {
	if ctx == nil || !validGenerationID(generationID) {
		return nil, newLibraryError(ErrorInvalidRequest, generationID, 0, nil)
	}
	workspace.mutex.Lock()
	generation, err := workspace.mappingGenerationLocked(generationID)
	if err != nil {
		workspace.mutex.Unlock()
		return nil, err
	}
	if advisor == nil {
		workspace.mutex.Unlock()
		return nil, newLibraryError(ErrorNotConfigured, generationID, 0, nil)
	}
	if workspace.suggestions[generationID] != nil {
		workspace.mutex.Unlock()
		return nil, newLibraryError(ErrorConflict, generationID, 0, nil)
	}
	dataset := netflix.MappingDataset(generation.MappingProfile.Clone())
	suggestionContext, cancel := context.WithCancel(ctx)
	defer cancel()
	operation := &runningJob{cancel: cancel, done: make(chan struct{})}
	workspace.suggestions[generationID] = operation
	workspace.mutex.Unlock()

	selection, suggestionError := advisor.Suggest(suggestionContext, dataset)

	workspace.mutex.Lock()
	defer workspace.mutex.Unlock()
	defer close(operation.done)
	delete(workspace.suggestions, generationID)
	current, err := workspace.mappingGenerationLocked(generationID)
	if err != nil {
		return nil, err
	}
	if current.MappingProfile.HeaderSHA256 != dataset.Profile.HeaderSHA256 {
		return nil, newLibraryError(ErrorInvalidState, generationID, 0, nil)
	}
	if cancellation := suggestionContext.Err(); cancellation != nil {
		return nil, newLibraryError(ErrorCanceled, generationID, 0, cancellation)
	}
	if suggestionError != nil {
		return nil, newLibraryError(ErrorUnavailable, generationID, 0, nil)
	}
	if selection.Validate(dataset.Schema, len(dataset.Profile.Columns), false) != nil {
		return nil, newLibraryError(ErrorInvalidResponse, generationID, 0, nil)
	}
	return selection, nil
}

// ConfirmCSVMapping resumes import using the selected columns after durable review.
func (workspace *Workspace) ConfirmCSVMapping(generationID string, selection columnmapping.Selection) (Generation, error) {
	if !validGenerationID(generationID) {
		return Generation{}, newLibraryError(ErrorInvalidRequest, generationID, 0, nil)
	}
	workspace.mutex.Lock()
	defer workspace.mutex.Unlock()
	generation, err := workspace.mappingGenerationLocked(generationID)
	if err != nil {
		if generation.ConfirmedMapping != nil && generation.ConfirmedMapping.Matches(selection) {
			return generation.snapshot(), nil
		}
		return Generation{}, err
	}
	confirmed, err := netflix.MappingDataset(*generation.MappingProfile).Confirm(selection)
	if err != nil {
		return Generation{}, newLibraryError(ErrorInvalidHeader, generationID, 1, err)
	}
	index, _ := findGenerationIndex(workspace.repository.state, generationID)
	if mutationError := workspace.repository.mutate(func(state *repositoryState) error {
		current := &state.Generations[index]
		current.ConfirmedMapping = &confirmed
		current.MappingProfile = nil
		transitionGeneration(current, GenerationStateValidating, workspace.now().UTC().UnixMilli(), nil)
		generation = *current
		return nil
	}); mutationError != nil {
		return Generation{}, mutationError
	}
	if suggestion := workspace.suggestions[generationID]; suggestion != nil {
		suggestion.cancel()
	}
	workspace.dispatchLocalImportLocked(generationID)
	return generation.snapshot(), nil
}

func (workspace *Workspace) mappingGenerationLocked(generationID string) (generationState, error) {
	state := workspace.repository.state
	if workspace.closing || state.Deleting {
		return generationState{}, newLibraryError(ErrorConflict, generationID, 0, nil)
	}
	generation, found := findGeneration(state, generationID)
	if !found {
		return generationState{}, newLibraryError(ErrorNotFound, generationID, 0, nil)
	}
	if generation.State != GenerationStateAwaitingMapping || state.BuildingID != generationID {
		return generation, newLibraryError(ErrorInvalidState, generationID, 0, nil)
	}
	return generation, nil
}

func (workspace *Workspace) pauseForCSVMappingLocked(generationID string, profile columnmapping.Profile) error {
	return workspace.repository.mutate(func(state *repositoryState) error {
		index, found := findGenerationIndex(*state, generationID)
		if !found || state.BuildingID != generationID {
			return newLibraryError(ErrorInvalidState, generationID, 0, nil)
		}
		generation := &state.Generations[index]
		if generation.State != GenerationStateValidating || generation.ConfirmedMapping != nil {
			return newLibraryError(ErrorInvalidState, generationID, 0, nil)
		}
		generation.MappingProfile = &profile
		transitionGeneration(generation, GenerationStateAwaitingMapping, workspace.now().UTC().UnixMilli(), nil)
		return nil
	})
}

type csvMappingRequired struct{ profile columnmapping.Profile }

func (*csvMappingRequired) Error() string { return "CSV column review is required" }

func parseLocalImport(ctx context.Context, generation generationState, source io.ReadSeeker, limits netflix.CSVLimits, dates netflix.DateRange) (netflix.ViewingActivityImport, error) {
	if generation.ConfirmedMapping != nil {
		imported, err := netflix.ParseMappedViewingActivity(ctx, source, limits, dates, *generation.ConfirmedMapping)
		if err != nil {
			return netflix.ViewingActivityImport{}, classifyCSVError(generation.ID, err)
		}
		return imported, nil
	}
	imported, err := netflix.ParseViewingActivity(ctx, source, limits, dates)
	if err == nil {
		return imported, nil
	}
	classified := classifyCSVError(generation.ID, err)
	if classified.Code() != ErrorInvalidHeader {
		return netflix.ViewingActivityImport{}, classified
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return netflix.ViewingActivityImport{}, newLibraryError(ErrorIncomplete, generation.ID, 0, err)
	}
	profile, err := netflix.ReadCSVMappingProfile(ctx, source)
	if err != nil {
		return netflix.ViewingActivityImport{}, classifyCSVError(generation.ID, err)
	}
	return netflix.ViewingActivityImport{}, &csvMappingRequired{profile: profile}
}
