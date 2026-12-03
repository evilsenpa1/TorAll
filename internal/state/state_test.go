package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: dir}
	want := Snapshot{
		Phase:           PhasePending,
		Since:           time.Now().Add(-time.Minute).Truncate(time.Second),
		ConfirmDeadline: time.Now().Add(time.Minute).Truncate(time.Second),
		LastError:       "",
		FirewallApplied: true,
		TorStarted:      true,
	}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Phase != want.Phase || !got.ConfirmDeadline.Equal(want.ConfirmDeadline) {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
	if !got.FirewallApplied || !got.TorStarted {
		t.Fatalf("applied flags lost: %+v", got)
	}
}

func TestLoadMissingIsOff(t *testing.T) {
	got, err := Store{Dir: filepath.Join(t.TempDir(), "missing")}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Phase != PhaseOff {
		t.Fatalf("phase = %s, want off", got.Phase)
	}
}

func TestCorruptStateFallsBackToMirror(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: dir}
	if err := store.Save(Snapshot{Phase: PhaseOn, FirewallApplied: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Phase != PhaseOn {
		t.Fatalf("phase = %s, want on from prev.json", got.Phase)
	}
}

func TestInvalidPhaseRejected(t *testing.T) {
	if err := (Store{Dir: t.TempDir()}).Save(Snapshot{Phase: "bogus"}); err == nil {
		t.Fatal("Save() = nil, want error")
	}
}
