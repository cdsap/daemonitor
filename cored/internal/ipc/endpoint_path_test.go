package ipc

import (
	"strings"
	"testing"
)

func TestDarwinEndpointEncodedLimit(t *testing.T) {
	for _, tc := range []struct {
		path  string
		valid bool
	}{
		{"/" + strings.Repeat("a", 102), true},
		{"/" + strings.Repeat("a", 103), false},
		{"/Users/" + strings.Repeat("界", 35) + "/c.sock", false},
		{"/Users/ada/Library/Containers/io.github.cdsap.daemonitor/Data/.ipc/c.sock", true},
	} {
		err := validateEndpointForOS(tc.path, "darwin")
		if (err == nil) != tc.valid {
			t.Errorf("%q: %v", tc.path, err)
		}
		if err != nil && !strings.Contains(err.Error(), "shorter private path") {
			t.Fatal(err)
		}
	}
}
