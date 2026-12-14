package library

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
)

type cancelAwareMappingAdvisor struct {
	started chan struct{}
	choice  columnmapping.Selection
}

func (advisor cancelAwareMappingAdvisor) Suggest(ctx context.Context, _ columnmapping.Dataset) (columnmapping.Selection, error) {
	close(advisor.started)
	<-ctx.Done()
	return advisor.choice, nil
}

func TestPendingCSVMappingRejectsSuggestionAfterImportStateChanges(testContext *testing.T) {
	for _, cancelImport := range []bool{false, true} {
		name := "confirm"
		if cancelImport {
			name = "cancel"
		}
		testContext.Run(name, func(testContext *testing.T) {
			fixture := newWorkspaceFixture(testContext)
			workspace := fixture.open(testContext, workspaceOptions{now: fixture.clock, entropy: testEntropy(0x31)})
			defer workspace.Close()
			generation, err := workspace.CreateLocalGeneration()
			if err != nil {
				testContext.Fatal(err)
			}
			const synthetic = "Program,Watched\nSynthetic title,2026-01-15\n"
			ctx, stop := context.WithTimeout(testContext.Context(), 5*time.Second)
			defer stop()
			if _, err := workspace.UploadViewingActivity(ctx, generation.ID, strings.NewReader(synthetic)); err != nil {
				testContext.Fatal(err)
			}
			waitForGenerationState(testContext, workspace, generation.ID, GenerationStateAwaitingMapping)
			title, date := 0, 1
			selection := columnmapping.Selection{"title": &title, "date": &date}
			advisor := cancelAwareMappingAdvisor{started: make(chan struct{}), choice: selection}
			suggestion := make(chan error, 1)
			go func() {
				_, err := workspace.SuggestCSVMapping(ctx, generation.ID, advisor)
				suggestion <- err
			}()
			select {
			case <-advisor.started:
			case <-ctx.Done():
				testContext.Fatal("mapping suggestion did not start")
			}
			if _, err := workspace.SuggestCSVMapping(ctx, generation.ID, advisor); errorCode(err) != ErrorConflict {
				testContext.Fatalf("parallel suggestion returned %v", err)
			}
			if cancelImport {
				if err := workspace.DeleteGeneration(ctx, generation.ID); err != nil {
					testContext.Fatal(err)
				}
				failed := waitForGenerationState(testContext, workspace, generation.ID, GenerationStateFailed)
				_, _, pending := workspace.MappingReview()
				if failed.Failure.Code != ErrorCanceled || pending {
					testContext.Fatalf("unexpected canceled review: %+v", failed)
				}
				assertNoStagedSource(testContext, fixture.root, generation.ID)
			} else {
				if _, err := workspace.ConfirmCSVMapping(generation.ID, selection); err != nil {
					testContext.Fatal(err)
				}
				waitForGenerationState(testContext, workspace, generation.ID, GenerationStateReady)
			}
			select {
			case err := <-suggestion:
				if errorCode(err) != ErrorInvalidState {
					testContext.Fatalf("late suggestion returned %v", err)
				}
			case <-ctx.Done():
				testContext.Fatal("state change did not cancel the suggestion")
			}
		})
	}
}
