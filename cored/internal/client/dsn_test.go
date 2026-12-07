package client

import "testing"

func TestReadOnlyDatabaseDSNPreservesWindowsDrive(t *testing.T) {
	dsn := readOnlyDatabaseDSN(`C:\data\core.db`)
	const want = `file:C:\data\core.db?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)`
	if dsn != want {
		t.Fatalf("dsn=%q want=%q", dsn, want)
	}
}
