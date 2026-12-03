package classification_test

import (
	"os/exec"
	"strings"
	"testing"
)

// Policy and build-data packages must not pull collection or JVM probing into readers.
func TestDependencyBoundaries(t *testing.T) {
	const internal = "github.com/cdsap/daemonitor/cored/internal/"
	for _, pkg := range []string{"classification", "redaction", "logs", "bep", "builds"} {
		t.Run(pkg, func(t *testing.T) {
			output, err := exec.Command("go", "list", "-deps", internal+pkg).CombinedOutput()
			if err != nil {
				t.Fatalf("list dependencies: %v\n%s", err, output)
			}
			for _, dep := range strings.Fields(string(output)) {
				if dep == internal+"poll" || dep == internal+"heap" {
					t.Errorf("%s transitively depends on %s", pkg, dep)
				}
			}
		})
	}
}
