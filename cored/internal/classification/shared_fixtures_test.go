package classification_test

import (
	"os"
	"strings"
	"testing"

	"github.com/cdsap/daemonitor/cored/internal/builds"
	"github.com/cdsap/daemonitor/cored/internal/classification"
	"github.com/cdsap/daemonitor/cored/internal/redaction"
)

func TestSharedPolicyFixtures(t *testing.T) {
	data, err := os.ReadFile("../../../core/src/test/resources/compatibility/policies.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			t.Fatalf("invalid fixture %q", line)
		}
		t.Run(fields[0]+"/"+fields[1], func(t *testing.T) {
			var got string
			switch fields[0] {
			case "classification":
				got = classification.Classify(fields[1])
			case "redaction":
				got = redaction.RedactCommandLine(fields[1])
			case "source":
				got = string(builds.DetectSource(strings.Split(fields[1], ","), strings.Split(fields[2], ",")))
			default:
				t.Fatalf("unknown policy %q", fields[0])
			}
			if got != fields[3] {
				t.Fatalf("got %q, want %q", got, fields[3])
			}
		})
	}
}
