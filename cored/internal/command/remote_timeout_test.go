package command

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/client"
)

func TestSSHClientUsesTheLocalSnapshotTimeout(t *testing.T) {
	client := sshHTTPClient("lab", http.DefaultTransport)
	if client.HTTP.Timeout != 3*time.Second || client.Socket != "ssh:lab" {
		t.Fatalf("timeout=%s socket=%s", client.HTTP.Timeout, client.Socket)
	}
	if remoteSnapshotTimeout != client.HTTP.Timeout {
		t.Fatalf("constant=%s client=%s", remoteSnapshotTimeout, client.HTTP.Timeout)
	}
}

func TestBindRemoteClientRejectsADifferentProductVersion(t *testing.T) {
	body := `{"host_id":"host","core_instance_id":"instance","storage_id":"storage","version":"0.0.0"}`
	c := sshHTTPClient("lab", roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	err := bindRemoteClient(context.Background(), c)
	if !errors.Is(err, client.ErrVersionMismatch) {
		t.Fatalf("err=%v", err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (r roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }
