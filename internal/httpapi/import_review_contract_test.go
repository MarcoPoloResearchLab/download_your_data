package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/columnmapping"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/crunchyroll"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/media"
	"github.com/MarcoPoloResearchLab/download_your_data/internal/providers/primevideo"
)

const renamedCrunchyrollCSV = "Recorded on,Collection name,Item name,Playback state,Item format,Watch link\n" +
	"2026-02-03,Synthetic collection,Synthetic replacement,Watched,Episode,https://www.crunchyroll.com/watch/G00000001/episode\n"

func TestImportReviewRecoversCommittedSnapshotAndReturnsRetryReceipt(t *testing.T) {
	config := testRuntimeConfig(t)
	handler := newCrunchyrollTestHandler(t, config)
	server := newAuthenticatedTestServer(t, config, handler, defaultTestUserID)
	response := mutateCrunchyroll(t, config, server.URL+crunchyrollProviderPath, http.MethodPut, "text/csv", crunchyroll.EmptyRevision, renamedCrunchyrollCSV)
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("stage status = %d, %s", response.StatusCode, readBody(t, response))
	}
	var staged importReviewResponse
	decodeResponse(t, response, &staged)
	if staged.Review == nil || len(staged.Review.Datasets) != 1 || staged.Review.Provider != "crunchyroll" {
		t.Fatalf("unexpected stage response: %+v", staged)
	}
	var initial crunchyroll.Snapshot
	decodeResponse(t, getResponse(t, server.URL+crunchyrollProviderPath), &initial)
	if initial.ActiveGeneration != nil || initial.Revision != crunchyroll.EmptyRevision {
		t.Fatal("staged upload activated a Crunchyroll snapshot")
	}
	root := testUserWorkspace(t, config, defaultTestUserID).Root()
	if err := withImportDraft(root, media.Crunchyroll, func(_ *columnmapping.DraftStore) error {
		response := getResponse(t, server.URL+importReviewsPath)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("listing under a draft writer returned %d: %s", response.StatusCode, readBody(t, response))
		}
		var listing importReviewList
		decodeResponse(t, response, &listing)
		if len(listing.Reviews) != 1 || listing.Reviews[0].ID != staged.Review.ID {
			t.Fatalf("draft writer hid the committed review: %+v", listing)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	other := newAuthenticatedTestServer(t, config, handler, "other-import-review-user")
	var isolated importReviewList
	decodeResponse(t, getResponse(t, other.URL+importReviewsPath), &isolated)
	if len(isolated.Reviews) != 0 || isolated.MappingSuggestions {
		t.Fatalf("unexpected other account review state: %+v", isolated)
	}

	var payload struct {
		Datasets map[string]columnmapping.Selection `json:"datasets"`
	}
	const confirmation = `{"datasets":{"history":{"history_date":0,"series_or_collection":1,"title":2,"crunchyroll_status":3,"format":4,"crunchyroll_url":5}}}`
	if err := json.Unmarshal([]byte(confirmation), &payload); err != nil {
		t.Fatal(err)
	}
	path := importReviewsPath + "/crunchyroll/" + staged.Review.ID
	denied := mutateNetflix(t, config, other.URL+path+"/column-mapping", http.MethodPut, "application/json", confirmation)
	assertRequestError(t, denied, http.StatusNotFound, "not_found")
	if err := withImportDraft(root, media.Crunchyroll, func(store *columnmapping.DraftStore) error {
		review := store.Review()
		bound, err := columnmapping.ConfirmAll(review.Datasets, payload.Datasets)
		if err != nil {
			return err
		}
		source, revision, err := store.Source(review.ID)
		if err != nil {
			return err
		}
		change, err := prepareSnapshotChange(t.Context(), root, media.Crunchyroll, revision, source, bound)
		if err != nil {
			return err
		}
		if err := store.Prepare(review.ID, bound, change.result); err != nil {
			return err
		}
		// Leave the prepared journal after the provider write to exercise restart recovery.
		return change.apply()
	}); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if err := handler.Close(); err != nil {
		t.Fatal(err)
	}
	server = newAuthenticatedTestServer(t, config, newCrunchyrollTestHandler(t, config), defaultTestUserID)
	var recovered importReviewList
	decodeResponse(t, getResponse(t, server.URL+importReviewsPath+"?provider=crunchyroll"), &recovered)
	if len(recovered.Reviews) != 0 {
		t.Fatalf("committed review reappeared after restart: %+v", recovered)
	}
	stagedPath := filepath.Join(root.Path(), "import-reviews", "crunchyroll", "source.bin")
	if _, err := os.Stat(stagedPath); err != nil {
		t.Fatalf("listing modified the staged upload: %v", err)
	}
	retry := mutateNetflix(t, config, server.URL+path+"/column-mapping", http.MethodPut, "application/json", confirmation)
	if retry.StatusCode != http.StatusAccepted {
		t.Fatalf("retry status = %d, %s", retry.StatusCode, readBody(t, retry))
	}
	retry.Body.Close()
	if _, err := os.Stat(stagedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("confirmation retry retained the committed import's staged upload")
	}
	conflict := mutateNetflix(t, config, server.URL+path+"/column-mapping", http.MethodPut, "application/json", `{"datasets":{"history":{"history_date":2,"title":0}}}`)
	assertRequestError(t, conflict, http.StatusConflict, "conflict")
	var active crunchyroll.Snapshot
	decodeResponse(t, getResponse(t, server.URL+crunchyrollProviderPath), &active)
	if active.ActiveGeneration == nil || active.ActiveGeneration.RecordCount != 1 || active.ActiveGeneration.StartDate != "2026-02-03" {
		t.Fatalf("incorrect activated snapshot: %+v", active)
	}
}

func TestImportReviewRejectsStaleSnapshotConfirmation(t *testing.T) {
	config := testRuntimeConfig(t)
	server := newAuthenticatedTestServer(t, config, newCrunchyrollTestHandler(t, config), defaultTestUserID)
	providerURL := server.URL + crunchyrollProviderPath
	var pending importReviewResponse
	decodeResponse(t, mutateCrunchyroll(t, config, providerURL, http.MethodPut, "text/csv", crunchyroll.EmptyRevision, renamedCrunchyrollCSV), &pending)
	if pending.Review == nil {
		t.Fatal("expected a review for the renamed source")
	}
	const otherCSV = "history_date,series_or_collection,title,crunchyroll_status,format,crunchyroll_url\n" +
		"2026-02-07,Synthetic collection,Synthetic concurrent change,Watched,Episode,https://www.crunchyroll.com/watch/G00000002/episode\n"
	other, err := crunchyroll.Parse(t.Context(), strings.NewReader(otherCSV))
	if err != nil {
		t.Fatal(err)
	}
	root := testUserWorkspace(t, config, defaultTestUserID).Root()
	newer, err := crunchyroll.Replace(t.Context(), root, crunchyroll.EmptyRevision, other)
	if err != nil {
		t.Fatal(err)
	}
	path := server.URL + importReviewsPath + "/crunchyroll/" + pending.Review.ID
	response := mutateNetflix(t, config, path+"/column-mapping", http.MethodPut, "application/json", `{"datasets":{"history":{"history_date":0,"series_or_collection":1,"title":2,"crunchyroll_status":3,"format":4,"crunchyroll_url":5}}}`)
	assertRequestError(t, response, http.StatusPreconditionFailed, "stale_revision")
	var snapshot crunchyroll.Snapshot
	decodeResponse(t, getResponse(t, providerURL), &snapshot)
	if snapshot.Revision != newer.Revision {
		t.Fatal("stale mapping displaced the newer activation")
	}
	canceled := mutateNetflix(t, config, path, http.MethodDelete, "", "")
	if canceled.StatusCode != http.StatusNoContent {
		t.Fatalf("stale review cancel = %d, %s", canceled.StatusCode, readBody(t, canceled))
	}
	canceled.Body.Close()
}

func TestImportReviewCancelsSharedAdviceOnCancelAndShutdown(t *testing.T) {
	for _, action := range []string{"cancel review", "close application"} {
		t.Run(action, func(t *testing.T) {
			started := make(chan struct{})
			stopped := make(chan struct{})
			proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				_, _ = io.Copy(io.Discard, request.Body)
				close(started)
				<-request.Context().Done()
				close(stopped)
			}))
			defer proxy.Close()
			config := loadTestRuntimeConfig(t, fakeNetflixAdvisorEnvironment(proxy.URL))
			handler := newCrunchyrollTestHandler(t, config)
			server := newAuthenticatedTestServer(t, config, handler, defaultTestUserID)
			upload := mutateCrunchyroll(t, config, server.URL+crunchyrollProviderPath, http.MethodPut, "text/csv", crunchyroll.EmptyRevision, renamedCrunchyrollCSV)
			var staged importReviewResponse
			decodeResponse(t, upload, &staged)
			if staged.Review == nil {
				t.Fatal("expected a pending review")
			}
			path := server.URL + importReviewsPath + "/crunchyroll/" + staged.Review.ID
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, path+"/mapping-suggestions", strings.NewReader(`{"dataset_id":"history","field_names_confirmed":true}`))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Origin", config.Authentication().PublicOrigin())
			request.Header.Set(csrfHeaderName, config.CSRFToken())
			request.Header.Set("Content-Type", "application/json")
			statuses := make(chan int, 1)
			go func() {
				response, err := http.DefaultClient.Do(request)
				if err != nil {
					statuses <- 0
					return
				}
				response.Body.Close()
				statuses <- response.StatusCode
			}()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("Jev suggestion did not start")
			}
			if action == "cancel review" {
				response := mutateNetflix(t, config, path, http.MethodDelete, "", "")
				if response.StatusCode != http.StatusNoContent {
					t.Fatalf("cancel = %d, %s", response.StatusCode, readBody(t, response))
				}
				response.Body.Close()
			} else if err := handler.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-stopped:
			case <-time.After(2 * time.Second):
				t.Fatal("Jev request was not canceled")
			}
			select {
			case status := <-statuses:
				if status != http.StatusRequestTimeout {
					t.Fatalf("late suggestion status = %d", status)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("canceled suggestion did not return")
			}
			root := testUserWorkspace(t, config, defaultTestUserID).Root()
			if err := withImportDraft(root, media.Crunchyroll, func(store *columnmapping.DraftStore) error {
				if (store.Review() != nil) != (action == "close application") {
					t.Error("review persistence after cancellation or shutdown is wrong")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestImportReviewPrimePreparedPreviewAndRemapping(t *testing.T) {
	var encoded bytes.Buffer
	zipWriter := zip.NewWriter(&encoded)
	entry, err := zipWriter.Create("Your Prime Video Viewing Activity/Viewing History.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, "Program,Alternate title,Watched at,Material Type Description\nSynthetic first,Synthetic second,2026-02-02T01:00:00Z,Feature\n"); err != nil {
		t.Fatal(err)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	config := testRuntimeConfig(t)
	server := newAuthenticatedTestServer(t, config, newCrunchyrollTestHandler(t, config), defaultTestUserID)
	root := testUserWorkspace(t, config, defaultTestUserID).Root()
	var previous primevideo.Generation
	for titleIndex, expectedTitle := range []string{"Synthetic first", "Synthetic second"} {
		var created primeGenerationResponse
		decodeResponse(t, mutateNetflix(t, config, server.URL+primeGenerationsPath, http.MethodPost, "application/json", `{"analysis_level":"local"}`), &created)
		id := created.Generation.ID
		generationURL := server.URL + primeGenerationsPath + "/" + id
		var pending importReviewResponse
		decodeResponse(t, mutateNetflix(t, config, generationURL+"/archive", http.MethodPut, "application/zip", encoded.String()), &pending)
		if pending.Review == nil || pending.Review.ID != id {
			t.Fatal("archive did not enter mapping review")
		}
		watchDate, classification := 2, 3
		selections := map[string]columnmapping.Selection{primevideo.ViewingDataset: {"title": &titleIndex, "date": &watchDate, "material_type_description": &classification}}
		bound, err := columnmapping.ConfirmAll(pending.Review.Datasets, selections)
		if err != nil {
			t.Fatal(err)
		}
		bundle, err := primevideo.ParseMappedArchive(t.Context(), encoded.Bytes(), bound)
		if err != nil {
			t.Fatal(err)
		}
		if err := withImportDraft(root, media.PrimeVideo, func(store *columnmapping.DraftStore) error {
			if err := store.Prepare(id, bound, primePreviewIdentity(bundle.Preview())); err != nil || titleIndex == 0 {
				return err
			}
			// Simulate a restart after writing the provider preview but before retiring the source.
			prime, err := primevideo.Open(root)
			if err != nil {
				return err
			}
			_, err = prime.UploadMappedArchive(t.Context(), id, bundle)
			return errors.Join(err, prime.Close())
		}); err != nil {
			t.Fatal(err)
		}
		var listed importReviewList
		decodeResponse(t, getResponse(t, server.URL+importReviewsPath+"?provider=prime-video"), &listed)
		if titleIndex == 0 {
			if len(listed.Reviews) != 1 || listed.Reviews[0].Datasets[0].Defaults.Index("title") != titleIndex {
				t.Fatal("prepared Prime review did not survive before preview activation")
			}
		} else if len(listed.Reviews) != 0 {
			t.Fatal("committed Prime preview did not retire its review")
		}
		payload, err := json.Marshal(map[string]any{"datasets": selections})
		if err != nil {
			t.Fatal(err)
		}
		confirmed := mutateNetflix(t, config, server.URL+importReviewsPath+"/prime-video/"+id+"/column-mapping", http.MethodPut, "application/json", string(payload))
		if confirmed.StatusCode != http.StatusAccepted {
			t.Fatalf("confirm status = %d, %s", confirmed.StatusCode, readBody(t, confirmed))
		}
		confirmed.Body.Close()
		var preview primeGenerationResponse
		decodeResponse(t, getResponse(t, generationURL), &preview)
		if preview.Generation.State != primevideo.AwaitingConfirmation || preview.Generation.Preview.MappingHash == "" {
			t.Fatal("mapped archive bypassed the normal dataset preview")
		}
		var active primeGenerationResponse
		decodeResponse(t, mutateNetflix(t, config, generationURL+"/selection", http.MethodPut, "application/json", `{"datasets":["viewing"],"profile_label":"Synthetic profile"}`), &active)
		if active.Generation.ID != id || active.Generation.State != primevideo.Ready {
			t.Fatal("a new Prime interpretation reused the prior generation")
		}
		if titleIndex > 0 && (active.Generation.Preview.SourceHash != previous.Preview.SourceHash || active.Generation.Preview.MappingHash == previous.Preview.MappingHash) {
			t.Fatal("Prime source or mapping identity changed incorrectly")
		}
		previous = active.Generation
		var report media.Report
		decodeResponse(t, getResponse(t, server.URL+viewingHistoryPath+"?provider=prime-video"), &report)
		if len(report.Records) != 1 || report.Records[0].RawTitle != expectedTitle {
			t.Fatalf("wrong Prime interpretation for selection %d", titleIndex)
		}
	}
}
