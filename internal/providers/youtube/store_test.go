package youtube

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/MarcoPoloResearchLab/download_your_data/internal/privatepath"
)

func TestSnapshotReplacementRestartConflictAndDeletion(t *testing.T) {
	root, err := privatepath.NewRoot(filepath.Join(t.TempDir(), "private"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	archive, err := Parse(ctx, bytes.NewReader(fixtureZIP(t, map[string]string{watchPath: "[" + sampleWatch + "]"})))
	if err != nil {
		t.Fatal(err)
	}
	initial, err := Replace(ctx, root, EmptyRevision, archive)
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := Replace(ctx, root, initial.Revision, archive)
	if err != nil || repeat.Revision != initial.Revision {
		t.Fatalf("repeat: %+v %v", repeat, err)
	}
	if _, err = Replace(ctx, root, EmptyRevision, archive); !errors.Is(err, ErrStaleRevision) {
		t.Fatal(err)
	}
	loaded, err := Read(ctx, root)
	if err != nil || loaded.Snapshot().Revision != initial.Revision || len(loaded.Records()) != 1 {
		t.Fatalf("restart: %+v %v", loaded.Snapshot(), err)
	}
	lease, err := claimWriter(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Replace(ctx, root, initial.Revision, archive); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lease.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Delete(ctx, root, initial.Revision); err != nil {
		t.Fatal(err)
	}
	deleted, err := Read(ctx, root)
	if err != nil || deleted.Snapshot().Revision != EmptyRevision || deleted.Snapshot().ActiveGeneration != nil {
		t.Fatalf("delete: %+v %v", deleted.Snapshot(), err)
	}
	if err := Delete(ctx, root, EmptyRevision); err != nil {
		t.Fatal(err)
	}
	path, err := root.File(providerStatePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Path(), []byte(`{"contract":"obsolete"}`), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(ctx, root); !errors.Is(err, ErrInvalidPersistence) {
		t.Fatal(err)
	}
}
