package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/ewt-rate-finder-qap-2307-prep/internal/ewt"
)

func addPayee(name string) func(l *ewt.Ledger) error {
	return func(l *ewt.Ledger) error {
		_, err := l.PutPayee(ewt.Payee{Kind: ewt.NonIndividual, RegisteredName: name})
		return err
	}
}

func TestStoreStartsEmptyAndLeavesNothingBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(l *ewt.Ledger) {
		if len(l.Payees) != 0 || l.Params.VATBP != 1200 {
			t.Errorf("a new ledger should be empty with default figures: %+v", l)
		}
	})
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("looking should not create the data file")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "ledger-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(addPayee("Bayanihan Realty Corp.")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the data file holds TINs and should be 0600, got %o", info.Mode().Perm())
	}
	leftovers, _ := filepath.Glob(path + ".tmp-*")
	if len(leftovers) != 0 {
		t.Errorf("temporary files left behind: %v", leftovers)
	}

	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(l *ewt.Ledger) {
		if len(l.Payees) != 1 || l.Payees[0].RegisteredName != "Bayanihan Realty Corp." || l.NextID != 2 {
			t.Errorf("reloaded %+v", l)
		}
	})
}

func TestARefusedEditChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger-data.json")
	store, _ := OpenStore(path)
	if err := store.Write(addPayee("Kept Inc.")); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	err := store.Write(func(l *ewt.Ledger) error {
		// Change something, then fail: the change must not survive.
		l.Payees = nil
		return errors.New("refused")
	})
	if err == nil {
		t.Fatal("the edit should have been refused")
	}
	store.Read(func(l *ewt.Ledger) {
		if len(l.Payees) != 1 {
			t.Error("a refused edit leaked into memory")
		}
	})
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("a refused edit reached the disk")
	}
}

func TestAFailedSaveChangesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ledger-data.json")
	store, _ := OpenStore(path)
	if err := store.Write(addPayee("Kept Inc.")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Skip("cannot make the directory read-only here")
	}
	defer os.Chmod(dir, 0o700)
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := store.Write(addPayee("Lost Inc.")); err == nil {
		t.Fatal("the save should have failed")
	}
	store.Read(func(l *ewt.Ledger) {
		if len(l.Payees) != 1 {
			t.Error("memory moved ahead of a disk that did not take the write")
		}
	})
}

func TestStoreRefusesABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger-data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("a broken data file must stop the tool rather than be overwritten")
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Errorf("an empty file is an empty ledger: %v", err)
	}
}

func TestStoreRepairsAHandEditedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger-data.json")
	if err := os.WriteFile(path, []byte(`{"payees":null,"params":{"vatBP":0}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(l *ewt.Ledger) {
		if l.Payees == nil || l.Params.VATBP != 1200 || l.NextID != 1 {
			t.Errorf("not repaired: %+v", l)
		}
	})
}
