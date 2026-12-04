package classification_test

import (
	"bufio"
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
	lf := strings.ReplaceAll(string(data), "\r\n", "\n")
	for _, fixture := range []struct {
		name, text string
	}{
		{"LF", lf},
		{"CRLF", strings.ReplaceAll(lf, "\n", "\r\n")},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			scanner := bufio.NewScanner(strings.NewReader(fixture.text))
			for scanner.Scan() {
				line := scanner.Text()
				if line == "" || strings.HasPrefix(line, "#") {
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
			if err := scanner.Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
