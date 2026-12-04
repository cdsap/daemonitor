package store

import (
	"path/filepath"
	"testing"
)

func TestCoreStorageIdentitySurvivesReopenAndRotatesInstance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "core.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.BindCoreIdentity("cloned-host", "instance-1")
	if err != nil {
		t.Fatal(err)
	}
	if first == "" {
		t.Fatal("empty storage identity")
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	second, err := s.BindCoreIdentity("cloned-host", "instance-2")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("storage identity changed: %s != %s", first, second)
	}
	var instance string
	if err := s.db.QueryRow(`SELECT core_instance_id FROM core_storage_identity WHERE singleton=1`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	if instance != "instance-2" {
		t.Fatalf("instance=%s", instance)
	}
	other, err := Open(filepath.Join(t.TempDir(), "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	third, err := other.BindCoreIdentity("cloned-host", "instance-3")
	if err != nil {
		t.Fatal(err)
	}
	if third == first {
		t.Fatal("identical host labels gave different stores the same identity")
	}
}
