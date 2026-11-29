package crunchyroll

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestSummaryReaderReusesValidatedMetadata(testContext *testing.T) {
	ctx := context.Background()
	root := rootForTest(testContext)
	archive := parseForTest(testContext, testHeader+strings.Repeat(testEpisode, 1000))
	if _, err := Replace(ctx, root, EmptyRevision, archive); err != nil {
		testContext.Fatal(err)
	}
	reader := NewSummaryReader()
	snapshot, err := reader.Read(ctx, root)
	if err != nil || !reflect.DeepEqual(snapshot, archive.Snapshot()) {
		testContext.Fatalf("validated summary changed: %+v, %v", snapshot, err)
	}
	snapshot.ActiveGeneration.RecordCount = 0
	snapshot, err = reader.Read(ctx, root)
	if err != nil || snapshot.ActiveGeneration.RecordCount != 1000 {
		testContext.Fatal("a returned summary mutated the reader's cached generation")
	}
	allocations := testing.AllocsPerRun(10, func() {
		if _, err := reader.Read(ctx, root); err != nil {
			testContext.Fatal(err)
		}
	})
	if allocations > 150 {
		testContext.Fatalf("status rebuilt history records: %.0f allocations for an unchanged archive", allocations)
	}
	testContext.Logf("unchanged 1,000-row status uses %.0f allocations", allocations)
}

func TestSummaryReaderInvalidatesChangedState(testContext *testing.T) {
	ctx := context.Background()
	root := rootForTest(testContext)
	reader := NewSummaryReader()
	empty, err := reader.Read(ctx, root)
	if err != nil || empty.Revision != EmptyRevision || empty.ActiveGeneration != nil {
		testContext.Fatalf("empty provider summary: %+v, %v", empty, err)
	}
	first := parseForTest(testContext, testHeader+testEpisode)
	if _, err := Replace(ctx, root, EmptyRevision, first); err != nil {
		testContext.Fatal(err)
	}
	if _, err := reader.Read(ctx, root); err != nil {
		testContext.Fatal(err)
	}
	file, err := root.File(providerStatePath)
	if err != nil {
		testContext.Fatal(err)
	}
	previous, err := os.Stat(file.Path())
	if err != nil {
		testContext.Fatal(err)
	}
	second := parseForTest(testContext, testHeader+strings.Replace(testEpisode, "ABC123XYZ", "ABC123XYA", 1))
	if _, err := Replace(ctx, root, first.Snapshot().Revision, second); err != nil {
		testContext.Fatal(err)
	}
	if err := os.Chtimes(file.Path(), previous.ModTime(), previous.ModTime()); err != nil {
		testContext.Fatal(err)
	}
	replaced, err := reader.Read(ctx, root)
	if err != nil || replaced.Revision != second.Snapshot().Revision {
		testContext.Fatalf("same-size replacement with the same modification time retained stale summary: %+v, %v", replaced, err)
	}
	if err := file.Replace(func(writer io.Writer) error {
		_, err := io.WriteString(writer, `{"contract":"invalid"}`)
		return err
	}); err != nil {
		testContext.Fatal(err)
	}
	if _, err := reader.Read(ctx, root); !errors.Is(err, ErrInvalidPersistence) {
		testContext.Fatalf("corrupt replacement reused a valid summary: %v", err)
	}
	if err := os.Remove(file.Path()); err != nil {
		testContext.Fatal(err)
	}
	deleted, err := reader.Read(ctx, root)
	if err != nil || deleted.Revision != EmptyRevision || deleted.ActiveGeneration != nil {
		testContext.Fatalf("deleted provider retained a summary: %+v, %v", deleted, err)
	}
	if _, err := Replace(ctx, root, EmptyRevision, second); err != nil {
		testContext.Fatal(err)
	}
	if err := Delete(ctx, root, second.Snapshot().Revision); err != nil {
		testContext.Fatal(err)
	}
	deleted, err = reader.Read(ctx, root)
	if err != nil || deleted.Revision != EmptyRevision || deleted.ActiveGeneration != nil {
		testContext.Fatalf("provider deletion retained a summary: %+v, %v", deleted, err)
	}
}

func TestSummaryReaderIsolationCancellationAndConcurrentReads(testContext *testing.T) {
	ctx := context.Background()
	firstRoot, secondRoot := rootForTest(testContext), rootForTest(testContext)
	archive := parseForTest(testContext, testHeader+testEpisode)
	if _, err := Replace(ctx, firstRoot, EmptyRevision, archive); err != nil {
		testContext.Fatal(err)
	}
	reader := NewSummaryReader()
	var workers sync.WaitGroup
	for range 10 {
		workers.Go(func() {
			for range 10 {
				first, err := reader.Read(ctx, firstRoot)
				if err != nil || first.Revision != archive.Snapshot().Revision {
					testContext.Errorf("active user's summary changed: %+v, %v", first, err)
				}
				second, err := reader.Read(ctx, secondRoot)
				if err != nil || second.Revision != EmptyRevision || second.ActiveGeneration != nil {
					testContext.Errorf("another user's summary leaked: %+v, %v", second, err)
				}
			}
		})
	}
	workers.Wait()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reader.Read(canceled, firstRoot); !errors.Is(err, context.Canceled) {
		testContext.Fatalf("cached status ignored cancellation: %v", err)
	}
}
