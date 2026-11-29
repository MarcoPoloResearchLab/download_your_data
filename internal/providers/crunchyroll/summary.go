package crunchyroll

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
)

const summaryCacheCapacity = 64

type summaryEntry struct {
	path     string
	file     os.FileInfo
	snapshot Snapshot
}

// SummaryReader serves validated provider summaries without retaining source rows.
type SummaryReader struct {
	mutex   sync.Mutex
	entries [summaryCacheCapacity]summaryEntry
	next    int
}

// NewSummaryReader creates a reader owned by the application HTTP handler.
func NewSummaryReader() *SummaryReader {
	return &SummaryReader{}
}

// Read returns the committed provider summary for one private workspace.
func (reader *SummaryReader) Read(ctx context.Context, root privatepath.Root) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	file, err := root.File(providerStatePath)
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve Crunchyroll summary: %w", err)
	}
	current, err := os.Stat(file.Path())
	if errors.Is(err, os.ErrNotExist) {
		reader.mutex.Lock()
		for index, entry := range reader.entries {
			if entry.path == file.Path() {
				reader.entries[index] = summaryEntry{}
			}
		}
		reader.mutex.Unlock()
		return cloneSnapshot(Snapshot{}), nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("inspect Crunchyroll summary: %w", err)
	}
	reader.mutex.Lock()
	for _, entry := range reader.entries {
		if entry.path == file.Path() && sameSummaryFile(entry.file, current) {
			snapshot := cloneSnapshot(entry.snapshot)
			reader.mutex.Unlock()
			return snapshot, nil
		}
	}
	reader.mutex.Unlock()

	archive, err := Read(ctx, root)
	if err != nil {
		return Snapshot{}, err
	}
	committed, err := os.Stat(file.Path())
	if err != nil {
		return Snapshot{}, fmt.Errorf("inspect validated Crunchyroll summary: %w", err)
	}
	snapshot := archive.Snapshot()
	if sameSummaryFile(current, committed) {
		reader.mutex.Lock()
		slot := reader.next
		for index, entry := range reader.entries {
			if entry.path == file.Path() {
				slot = index
				break
			}
		}
		reader.entries[slot] = summaryEntry{path: file.Path(), file: committed, snapshot: cloneSnapshot(snapshot)}
		reader.next = (slot + 1) % summaryCacheCapacity
		reader.mutex.Unlock()
	}
	return snapshot, nil
}

func sameSummaryFile(left, right os.FileInfo) bool {
	return left != nil && os.SameFile(left, right) && left.Size() == right.Size() && left.ModTime().Equal(right.ModTime())
}
