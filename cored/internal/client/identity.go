package client

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/cdsap/daemonitor/cored/internal/buildinfo"
	"github.com/cdsap/daemonitor/cored/internal/model"
	_ "modernc.org/sqlite"
)

var ErrIdentityChanged = errors.New("core identity changed or unavailable; reconnect required")
var ErrVersionMismatch = errors.New("core version does not match this client")

// readOnlyDatabaseDSN matches store.Open's "file:" + native path form.
// url.URL turns a Windows path into file:///C:/..., which the driver does not open as that file.
func readOnlyDatabaseDSN(path string) string {
	return "file:" + path + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)"
}

type peerIdentity struct{ host, instance, storage string }
type connectionBinding struct {
	mu      sync.Mutex
	peer    peerIdentity
	socket  string
	invalid bool
	// Only supplied by the owner of an explicitly local connection.
	localDatabase string
}

// Bind pins a newly established connection. A client must never be rebound.
func (c *Client) Bind(h model.Health, localDatabase string) error {
	if c.binding != nil {
		return fmt.Errorf("client already bound")
	}
	if h.HostID == "" || h.CoreInstanceID == "" || h.StorageID == "" {
		return fmt.Errorf("core lacks identity support; upgrade daemonitor-cored")
	}
	if err := productVersionMismatch(h.Version); err != nil {
		return err
	}
	c.binding = &connectionBinding{peer: peerIdentity{h.HostID, h.CoreInstanceID, h.StorageID}, socket: c.Socket, localDatabase: localDatabase}
	return nil
}

func productVersionMismatch(remote string) error {
	if remote == "" || remote == buildinfo.Version {
		return nil
	}
	return fmt.Errorf("%w: core %s, client %s", ErrVersionMismatch, remote, buildinfo.Version)
}

func (c *Client) IdentityInvalidated() bool {
	if c.binding == nil {
		return false
	}
	c.binding.mu.Lock()
	defer c.binding.mu.Unlock()
	return c.binding.invalid
}

func (c *Client) verifyIdentity(ctx context.Context) error {
	if c.binding == nil {
		return nil
	} // Low-level unbound clients, e.g. health diagnostics.
	b := c.binding
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.invalid {
		return ErrIdentityChanged
	}
	var h model.Health
	// A missed health read is a transport failure. It must not stick the
	// binding invalid: the next read can still prove the same core.
	if err := c.getJSONRaw(ctx, "/v1/health", &h); err != nil {
		return err
	}
	if c.Socket != b.socket || (peerIdentity{h.HostID, h.CoreInstanceID, h.StorageID}) != b.peer {
		b.invalid = true
		return ErrIdentityChanged
	}
	if mismatch := productVersionMismatch(h.Version); mismatch != nil {
		b.invalid = true
		return mismatch
	}
	return nil
}

func (c *Client) setIdentityHeader(req *http.Request) {
	if c.binding != nil {
		req.Header.Set("X-Daemonitor-Core-Instance", c.binding.peer.instance)
	}
}

// CanControlLocal checks the configured local DB, never the peer's db_path.
// A forwarded or unknown socket is observation-only, regardless of host labels.
func (c *Client) CanControlLocal(ctx context.Context) bool {
	if c.binding == nil || c.binding.localDatabase == "" || c.verifyIdentity(ctx) != nil {
		return false
	}
	path := c.binding.localDatabase
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	db, err := sql.Open("sqlite", readOnlyDatabaseDSN(abs))
	if err != nil {
		return false
	}
	defer db.Close()
	var peer peerIdentity
	err = db.QueryRowContext(ctx, `SELECT host_id, core_instance_id, storage_id FROM core_storage_identity WHERE singleton=1`).Scan(&peer.host, &peer.instance, &peer.storage)
	return err == nil && peer == c.binding.peer && c.verifyIdentity(ctx) == nil
}
