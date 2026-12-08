package command

import (
	"context"
	"fmt"
	"io"
	"net/http"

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
	return &client.Client{
		Socket: "ssh:" + opts.Host,
		HTTP:   &http.Client{Transport: session.Transport()},
	}, func() { _ = session.Close() }, nil
}

func remoteRejected(cmd string) error {
	switch cmd {
	case "", "top", "ps", "history", "builds", "logs", "health", "metrics", "events", "lifecycle", "diagnose", "host", "export", "sessions":
		return nil
	default:
		return fmt.Errorf("%s is not available on a remote host", cmd)
	}
}
