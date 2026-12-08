package command

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/cdsap/daemonitor/cored/internal/bootstrap"
	"github.com/cdsap/daemonitor/cored/internal/client"
	"github.com/cdsap/daemonitor/cored/internal/remote"
)

func connectClient(ctx context.Context, opts Options, stderr io.Writer) (*client.Client, func(), error) {
	if opts.Host == "" {
		res, err := bootstrap.Connect(ctx, bootstrap.Options{
			Socket:    opts.Socket,
			Transport: opts.coreTransport(),
			Autostart: !opts.NoAutostart,
			Stderr:    stderr,
		})
		if err != nil {
			return nil, func() {}, err
		}
		return res.Client, func() {}, nil
	}
	session, err := remote.DialSSH(ctx, opts.Host)
	if err != nil {
		return nil, func() {}, err
	}
	return sshHTTPClient(opts.Host, session.Transport()), func() { _ = session.Close() }, nil
}

// remoteSnapshotTimeout matches a local snapshot read. A stalled bridge must not wait forever.
const remoteSnapshotTimeout = 3 * time.Second

func sshHTTPClient(alias string, transport http.RoundTripper) *client.Client {
	return &client.Client{
		Socket: "ssh:" + alias,
		HTTP:   &http.Client{Transport: transport, Timeout: remoteSnapshotTimeout},
	}
}

func remoteRejected(cmd string) error {
	switch cmd {
	case "", "top", "ps", "history", "builds", "logs", "health", "metrics", "events", "lifecycle", "diagnose", "host", "export", "sessions":
		return nil
	default:
		return fmt.Errorf("%s is not available on a remote host", cmd)
	}
}
