package model_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestSharedContractsDoNotDependOnAdapters(t *testing.T) {
	// Check transitive production dependencies too, so an indirect import cannot
	// quietly reintroduce native collectors into snapshot consumers.
	output, err := exec.Command("go", "list", "-deps", ".", "../telemetry").CombinedOutput()
	if err != nil {
		t.Fatalf("list shared contract dependencies: %v\n%s", err, output)
	}
	for _, dependency := range strings.Fields(string(output)) {
		for _, forbidden := range []string{
			"github.com/cdsap/daemonitor/cored/internal/platform",
			"github.com/shirou/gopsutil", "github.com/ebitengine/purego",
			"golang.org/x/sys", "modernc.org/sqlite", "database/sql", "net/http",
		} {
			if dependency == forbidden || strings.HasPrefix(dependency, forbidden+"/") {
				t.Errorf("shared contracts depend on %s", dependency)
			}
		}
	}
}
