package recommendations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
)

const (
	statePath     = "recommendations/ratings.json"
	contract      = "viewing-ratings-v1"
	maxRatings    = 512
	maxStateBytes = 4 << 20
)

var (
	// ErrConflict indicates a concurrent or stale edit.
	ErrConflict = errors.New("ratings changed")
	// ErrInvalidRating indicates an unsupported title or feedback value.
	ErrInvalidRating = errors.New("invalid rating")
)

// Snapshot is an account's most recently edited ratings, newest first.
type Snapshot struct {
	Revision string   `json:"revision"`
	Ratings  []Rating `json:"ratings"`
}

type persisted struct {
	Contract string   `json:"contract"`
	Ratings  []Rating `json:"ratings"`
}

func validRating(rating Rating) bool {
	_, _, valid := rating.parse()
	_, supported := explicitRatings.signals[rating.Value]
	return valid && supported && len(rating.Title) > 0 && len(rating.Title) <= 1024 && utf8.ValidString(rating.Title) && strings.TrimSpace(rating.Title) == rating.Title && strings.IndexFunc(rating.Title, unicode.IsControl) < 0
}

func snapshot(encoded []byte, ratings []Rating) Snapshot {
	return Snapshot{Revision: fmt.Sprintf("%x", sha256.Sum256(encoded)), Ratings: ratings}
}

// Read validates the entire file before exposing any saved rating.
func Read(ctx context.Context, root privatepath.Root) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	file, err := root.File(statePath)
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve ratings: %w", err)
	}
	handle, err := os.Open(file.Path())
	if errors.Is(err, os.ErrNotExist) {
		return snapshot(nil, []Rating{}), nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("open ratings: %w", err)
	}
	encoded, err := io.ReadAll(io.LimitReader(handle, maxStateBytes+1))
	if err = errors.Join(err, handle.Close()); err != nil {
		return Snapshot{}, fmt.Errorf("read ratings: %w", err)
	}
	if len(encoded) > maxStateBytes || !utf8.Valid(encoded) {
		return Snapshot{}, errors.New("invalid ratings file")
	}
	var stored persisted
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&stored); err != nil {
		return Snapshot{}, fmt.Errorf("decode ratings: %w", err)
	}
	if !errors.Is(decoder.Decode(new(any)), io.EOF) || stored.Contract != contract || stored.Ratings == nil || len(stored.Ratings) > maxRatings {
		return Snapshot{}, errors.New("invalid ratings contract")
	}
	seen := map[workKey]bool{}
	for _, rating := range stored.Ratings {
		if !validRating(rating) || seen[rating.key()] {
			return Snapshot{}, errors.New("invalid stored rating")
		}
		seen[rating.key()] = true
	}
	return snapshot(encoded, stored.Ratings), nil
}

// Change atomically upserts or removes one rating under a per-workspace writer lease.
func Change(ctx context.Context, root privatepath.Root, revision string, edit Rating) (result Snapshot, err error) {
	if edit.Value == "remove" {
		if _, _, valid := edit.parse(); !valid {
			return Snapshot{}, ErrInvalidRating
		}
	} else if !validRating(edit) {
		return Snapshot{}, ErrInvalidRating
	}
	lock, err := root.File("recommendations/ratings.lock")
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve ratings lease: %w", err)
	}
	if err = lock.Prepare(); err != nil {
		return Snapshot{}, fmt.Errorf("prepare ratings lease: %w", err)
	}
	lease, err := os.OpenFile(lock.Path(), os.O_RDWR, 0)
	if err != nil {
		return Snapshot{}, fmt.Errorf("open ratings lease: %w", err)
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if err = syscall.Flock(int(lease.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return Snapshot{}, ErrConflict
		}
		return Snapshot{}, fmt.Errorf("claim ratings lease: %w", err)
	}
	current, err := Read(ctx, root)
	if err != nil {
		return Snapshot{}, err
	}
	if current.Revision != revision {
		return Snapshot{}, ErrConflict
	}
	ratings := slices.DeleteFunc(current.Ratings, func(existing Rating) bool { return existing.key() == edit.key() })
	if edit.Value != "remove" {
		ratings = append([]Rating{edit}, ratings...)
	}
	if len(ratings) > maxRatings {
		return Snapshot{}, ErrInvalidRating
	}
	encoded, err := json.Marshal(persisted{contract, ratings})
	if err != nil {
		return Snapshot{}, fmt.Errorf("encode ratings: %w", err)
	}
	file, err := root.File(statePath)
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve ratings: %w", err)
	}
	if err = file.Replace(func(writer io.Writer) error {
		_, writeError := writer.Write(encoded)
		return errors.Join(writeError, ctx.Err())
	}); err != nil {
		return Snapshot{}, fmt.Errorf("publish ratings: %w", err)
	}
	return snapshot(encoded, ratings), nil
}
