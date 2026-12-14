package columnmapping

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
)

const (
	draftContract       = "import-mapping-draft-v1"
	maxDraftBytes       = 2 * 1024 * 1024
	maxDraftSourceBytes = 64 * 1024 * 1024
	maxDraftDatasets    = 16
)

var (
	// ErrDraftBusy indicates a writer owns this provider's review lease.
	ErrDraftBusy = errors.New("import review is busy")
	// ErrDraftConflict indicates a different upload already waits for field mapping.
	ErrDraftConflict = errors.New("another import review exists")
	// ErrDraftNotFound indicates the addressed import review is absent.
	ErrDraftNotFound = errors.New("import review is absent")
	providerID       = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	reviewID         = regexp.MustCompile(`^[a-z]{2}_[a-f0-9]{32}$`)
)

// Review exposes bounded schema evidence for one staged provider import.
type Review struct {
	ID       string    `json:"id"`
	Provider string    `json:"provider"`
	Datasets []Dataset `json:"datasets"`
}

// ValidReviewID checks an opaque import review identifier.
func ValidReviewID(id string) bool { return reviewID.MatchString(id) }

// PreparedImport records a validated intended result before provider activation.
type PreparedImport struct {
	Mappings Confirmations `json:"mappings"`
	Result   string        `json:"result"`
}

// Matches reports whether a retried confirmation selects the same fields.
func (prepared PreparedImport) Matches(selections map[string]Selection) bool {
	if len(selections) != len(prepared.Mappings) {
		return false
	}
	for dataset, mapping := range prepared.Mappings {
		selection, found := selections[dataset]
		if !found || !mapping.Matches(selection) {
			return false
		}
	}
	return true
}

type draftState struct {
	Contract     string          `json:"contract"`
	Review       Review          `json:"review"`
	Expected     string          `json:"expected,omitempty"`
	SourceSHA256 string          `json:"source_sha256,omitempty"`
	SourceBytes  int             `json:"source_bytes,omitempty"`
	Prepared     *PreparedImport `json:"prepared,omitempty"`
	Complete     bool            `json:"complete,omitempty"`
}

// DraftStore holds the cross-process review lease. Acquire it before provider writer leases.
type DraftStore struct {
	provider string
	journal  privatepath.File
	source   privatepath.File
	lease    *os.File
	state    *draftState
}

// OpenDraft acquires a provider review lease and recovers bounded cleanup.
func OpenDraft(root privatepath.Root, provider string) (*DraftStore, error) {
	journal, err := draftJournal(root, provider)
	if err != nil {
		return nil, err
	}
	directory := filepath.Join("import-reviews", provider)
	source, err := root.File(filepath.Join(directory, "source.bin"))
	if err != nil {
		return nil, err
	}
	lock, err := root.File(filepath.Join(directory, "draft.lock"))
	if err != nil {
		return nil, err
	}
	if err := lock.Prepare(); err != nil {
		return nil, err
	}
	lease, err := os.Open(lock.Path())
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lease.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(ErrDraftBusy, lease.Close())
	}
	store := &DraftStore{provider: provider, journal: journal, source: source, lease: lease}
	if err := store.load(); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	return store, nil
}

// ReadDraft reads the last committed journal without claiming a writer lease.
func ReadDraft(root privatepath.Root, provider string) (*Review, *PreparedImport, error) {
	journal, err := draftJournal(root, provider)
	if err != nil {
		return nil, nil, err
	}
	state, err := readDraftState(journal, provider)
	if err != nil || state == nil || state.Complete {
		return nil, nil, err
	}
	return state.review(), state.Prepared, nil
}

func draftJournal(root privatepath.Root, provider string) (privatepath.File, error) {
	if !providerID.MatchString(provider) {
		return privatepath.File{}, errors.New("invalid import review provider")
	}
	return root.File(filepath.Join("import-reviews", provider, "draft.json"))
}

// Close releases the provider review lease.
func (store *DraftStore) Close() error {
	return errors.Join(syscall.Flock(int(store.lease.Fd()), syscall.LOCK_UN), store.lease.Close())
}

// Review reports the current pending draft, if any.
func (store *DraftStore) Review() *Review {
	return store.state.review()
}

func (state *draftState) review() *Review {
	if state == nil || state.Complete {
		return nil
	}
	review := state.Review
	if state.Prepared != nil {
		review.Datasets = slices.Clone(review.Datasets)
		for index, dataset := range review.Datasets {
			review.Datasets[index].Defaults = state.Prepared.Mappings[dataset.ID].Selection
		}
	}
	return &review
}

// Prepared returns the intended or completed result for an exact review ID.
func (store *DraftStore) Prepared(id string) (*PreparedImport, bool) {
	if store.state == nil || store.state.Review.ID != id {
		return nil, false
	}
	return store.state.Prepared, store.state.Complete
}

// Stage publishes one validated profile and its bounded source bytes together under the lease.
func (store *DraftStore) Stage(id, expected string, datasets []Dataset, source []byte) (*Review, error) {
	if len(source) == 0 || len(source) > maxDraftSourceBytes {
		return nil, errors.New("invalid staged import size")
	}
	if current, err := store.PendingUpload(id, expected, source); current != nil || err != nil {
		return current, err
	}
	if id == "" {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, err
		}
		id = "im_" + hex.EncodeToString(random[:])
	}
	next := &draftState{
		Contract: draftContract, Review: Review{ID: id, Provider: store.provider, Datasets: datasets},
		Expected: expected, SourceBytes: len(source), SourceSHA256: sourceDigest(source),
	}
	if err := validateDraft(next, store.provider); err != nil {
		return nil, err
	}
	if err := store.source.Replace(func(writer io.Writer) error {
		_, err := writer.Write(source)
		return err
	}); err != nil {
		return nil, fmt.Errorf("stage import source: %w", err)
	}
	if err := store.save(next); err != nil {
		return nil, errors.Join(err, removeFile(store.source))
	}
	return store.Review(), nil
}

// PendingUpload recognizes an exact upload retry and rejects competing replacements.
func (store *DraftStore) PendingUpload(id, expected string, source []byte) (*Review, error) {
	current := store.Review()
	if current == nil {
		return nil, nil
	}
	if (id == "" || id == current.ID) && store.state.Expected == expected && store.state.SourceSHA256 == sourceDigest(source) {
		return current, nil
	}
	return nil, ErrDraftConflict
}

// Source reads the verified original upload and its activation precondition.
func (store *DraftStore) Source(id string) ([]byte, string, error) {
	if current := store.Review(); current == nil || current.ID != id {
		return nil, "", ErrDraftNotFound
	}
	source, err := readDraftFile(store.source, store.state.SourceBytes)
	if err != nil {
		return nil, "", fmt.Errorf("read staged source: %w", err)
	}
	if len(source) != store.state.SourceBytes || sourceDigest(source) != store.state.SourceSHA256 {
		return nil, "", errors.New("staged import source does not match its recorded digest")
	}
	return source, store.state.Expected, nil
}

// Prepare records confirmed selections and result identity before the provider write.
func (store *DraftStore) Prepare(id string, mappings Confirmations, result string) error {
	if current := store.Review(); current == nil || current.ID != id {
		return ErrDraftNotFound
	}
	next := *store.state
	next.Prepared = &PreparedImport{Mappings: mappings, Result: result}
	return store.save(&next)
}

// Complete keeps a receipt for retries and removes the source and profile.
func (store *DraftStore) Complete(id string) error {
	if store.state == nil || store.state.Review.ID != id || store.state.Prepared == nil {
		return ErrDraftNotFound
	}
	receipt := &draftState{Contract: draftContract, Review: Review{ID: id, Provider: store.provider}, Prepared: store.state.Prepared, Complete: true}
	if err := store.save(receipt); err != nil {
		return err
	}
	return removeFile(store.source)
}

// Clear drops a pending review and any retained source bytes.
func (store *DraftStore) Clear() error {
	if err := removeFile(store.journal); err != nil {
		return err
	}
	store.state = nil
	return removeFile(store.source)
}

func (store *DraftStore) load() error {
	state, err := readDraftState(store.journal, store.provider)
	if err != nil {
		return err
	}
	store.state = state
	if state == nil || state.Complete {
		return removeFile(store.source)
	}
	return nil
}

func readDraftState(journal privatepath.File, provider string) (*draftState, error) {
	encoded, err := readDraftFile(journal, maxDraftBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read import review: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	var state draftState
	if err := decoder.Decode(&state); err != nil {
		return nil, fmt.Errorf("decode import review: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data follows import review")
	}
	if err := validateDraft(&state, provider); err != nil {
		return nil, err
	}
	return &state, nil
}

func (store *DraftStore) save(state *draftState) error {
	if err := validateDraft(state, store.provider); err != nil {
		return err
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if len(encoded) > maxDraftBytes {
		return errors.New("import review exceeds its storage limit")
	}
	if err := store.journal.Replace(func(writer io.Writer) error {
		_, err := writer.Write(encoded)
		return err
	}); err != nil {
		return fmt.Errorf("write import review: %w", err)
	}
	store.state = state
	return nil
}

func validateDraft(state *draftState, provider string) error {
	if state.Contract != draftContract || state.Review.Provider != provider || !ValidReviewID(state.Review.ID) {
		return errors.New("invalid import review identity")
	}
	if state.Prepared != nil && (!ValidDigest(state.Prepared.Result) || len(state.Prepared.Mappings) == 0 || len(state.Prepared.Mappings) > maxDraftDatasets) {
		return errors.New("invalid prepared import mapping")
	}
	if state.Complete {
		if state.Prepared == nil || state.SourceBytes != 0 || state.SourceSHA256 != "" || state.Expected != "" || len(state.Review.Datasets) != 0 {
			return errors.New("invalid completed import review")
		}
		return nil
	}
	if (state.Expected != "" && state.Expected != "empty" && !ValidDigest(state.Expected)) || state.SourceBytes <= 0 || state.SourceBytes > maxDraftSourceBytes || !ValidDigest(state.SourceSHA256) || len(state.Review.Datasets) == 0 || len(state.Review.Datasets) > maxDraftDatasets {
		return errors.New("invalid import review source")
	}
	if state.Prepared != nil && len(state.Prepared.Mappings) != len(state.Review.Datasets) {
		return errors.New("prepared mapping coverage differs from review")
	}
	seen := make(map[string]bool, len(state.Review.Datasets))
	for _, dataset := range state.Review.Datasets {
		if seen[dataset.ID] || dataset.Validate() != nil {
			return errors.New("invalid import review dataset")
		}
		seen[dataset.ID] = true
		if state.Prepared != nil {
			mapping, ok := state.Prepared.Mappings[dataset.ID]
			if !ok || mapping.HeaderSHA256 != dataset.Profile.HeaderSHA256 || mapping.Selection.Validate(dataset.Schema, len(dataset.Profile.Columns), true) != nil {
				return errors.New("invalid prepared dataset mapping")
			}
		}
	}
	return nil
}

func readDraftFile(file privatepath.File, maximum int) ([]byte, error) {
	reader, err := os.Open(file.Path())
	if err != nil {
		return nil, err
	}
	encoded, readError := io.ReadAll(io.LimitReader(reader, int64(maximum)+1))
	if err := errors.Join(readError, reader.Close()); err != nil {
		return nil, err
	}
	if len(encoded) > maximum {
		return nil, errors.New("stored import exceeds size limit")
	}
	return encoded, nil
}

func removeFile(file privatepath.File) error {
	if err := os.Remove(file.Path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove import review data: %w", err)
	}
	return nil
}

func sourceDigest(source []byte) string {
	digest := sha256.Sum256(source)
	return hex.EncodeToString(digest[:])
}
