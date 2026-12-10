package client_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/model"
	"github.com/cdsap/daemonitor/cored/internal/store"
)

func TestBoundClientDiscardsResponseOnCoreSwitch(t *testing.T) {
	ctx := context.Background()
	h := model.Health{HostID: "cloned-host", CoreInstanceID: "one", StorageID: "storage"}
	c := client.New("forwarded.sock")
	instance := "one"
	c.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"host_id":"cloned-host","core_instance_id":"` + instance + `","storage_id":"storage"}`
		if r.URL.Path != "/v1/health" {
			if r.Header.Get("X-Daemonitor-Core-Instance") != "one" {
				t.Fatal("missing identity precondition")
			}
			instance = "two"
			body = `{"processes":[{"pid":42}]}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if err := c.Bind(h, ""); err != nil {
		t.Fatal(err)
	}
	if snap, err := c.Processes(ctx); !errors.Is(err, client.ErrIdentityChanged) || len(snap.Processes) != 0 {
		t.Fatalf("invalid response published: snap=%+v err=%v", snap, err)
	}
	if !c.IdentityInvalidated() {
		t.Fatal("connection remained valid")
	}
	instance = "one"
	if _, err := c.Host(ctx); !errors.Is(err, client.ErrIdentityChanged) {
		t.Fatalf("old connection rebound: %v", err)
	}
}

func TestLocalControlRequiresConfiguredStorageAndLiveInstance(t *testing.T) {
	ctx := context.Background()
	db := filepath.Join(t.TempDir(), "core.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	storage, err := st.BindCoreIdentity("cloned-host", "instance")
	if err != nil {
		t.Fatal(err)
	}
	h := model.Health{HostID: "cloned-host", CoreInstanceID: "instance", StorageID: storage}
	for _, tc := range []struct {
		name, localPath, instance string
		want                      bool
	}{
		{"verified local", db, "instance", true},
		{"forwarded same hostname", "", "instance", false},
		{"other local db", filepath.Join(t.TempDir(), "missing.db"), "instance", false},
		{"core restarted", db, "other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := client.New("local-looking.sock")
			c.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"host_id":"cloned-host","core_instance_id":"` + tc.instance + `","storage_id":"` + storage + `"}`))}, nil
			})}
			if err := c.Bind(h, tc.localPath); err != nil {
				t.Fatal(err)
			}
			if got := c.CanControlLocal(ctx); got != tc.want {
				t.Fatalf("control=%v want=%v", got, tc.want)
			}
		})
	}
	if err := client.New("legacy").Bind(model.Health{PID: 42}, db); err == nil {
		t.Fatal("legacy peer authorized")
	}
}

func TestProductVersionMismatchRejectsTheCoreBeforeBrowsing(t *testing.T) {
	health := model.Health{HostID: "host", CoreInstanceID: "instance", StorageID: "storage", Version: "0.0.0"}
	if err := client.New("ssh:lab").Bind(health, ""); !errors.Is(err, client.ErrVersionMismatch) {
		t.Fatalf("bind err=%v", err)
	}
	same := health
	same.Version = buildinfo.Version
	if err := client.New("ssh:lab").Bind(same, ""); err != nil {
		t.Fatal(err)
	}
}

func TestBoundClientDropsAResponseWhenTheCoreVersionChanges(t *testing.T) {
	ctx := context.Background()
	version := buildinfo.Version
	c := client.New("ssh:lab")
	c.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"host_id":"host","core_instance_id":"instance","storage_id":"storage","version":"` + version + `"}`
		if r.URL.Path != "/v1/health" {
			version = "9.9.9"
			body = `{"processes":[{"pid":42}]}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if err := c.Bind(model.Health{HostID: "host", CoreInstanceID: "instance", StorageID: "storage", Version: buildinfo.Version}, ""); err != nil {
		t.Fatal(err)
	}
	snap, err := c.Processes(ctx)
	if !errors.Is(err, client.ErrVersionMismatch) || len(snap.Processes) != 0 {
		t.Fatalf("published snap=%+v err=%v", snap, err)
	}
	if !c.IdentityInvalidated() {
		t.Fatal("connection remained valid")
	}
}
