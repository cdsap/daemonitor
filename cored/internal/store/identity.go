package store

import (
	"crypto/rand"
	"encoding/hex"
)

// NewOpaqueID creates an identifier with no host names, paths or process details.
func NewOpaqueID() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// BindCoreIdentity preserves storage identity across restarts, but rotates the
// instance proof on every new server. This additive table is independent of the
// shared Go/Kotlin schema version and contains no observation data.
func (s *Store) BindCoreIdentity(hostID, instanceID string) (string, error) {
	id, err := NewOpaqueID()
	if err != nil {
		return "", err
	}
	if _, err = s.db.Exec(`CREATE TABLE IF NOT EXISTS core_storage_identity (
 singleton INTEGER PRIMARY KEY CHECK(singleton = 1), storage_id TEXT NOT NULL,
 host_id TEXT NOT NULL, core_instance_id TEXT NOT NULL)`); err != nil {
		return "", err
	}
	if _, err = s.db.Exec(`INSERT INTO core_storage_identity VALUES (1, ?, ?, ?)
 ON CONFLICT(singleton) DO UPDATE SET host_id=excluded.host_id, core_instance_id=excluded.core_instance_id`, id, hostID, instanceID); err != nil {
		return "", err
	}
	err = s.db.QueryRow(`SELECT storage_id FROM core_storage_identity WHERE singleton=1`).Scan(&id)
	return id, err
}
