package command

import (
	"net/http"
	"testing"
	"time"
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
