package architecture

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const internal = "github.com/cdsap/daemonitor/cored/internal/"

var targets = []string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64"}
var protected = []string{"model", "telemetry", "classification", "commandline", "redaction", "observe", "monitoring", "sessions", "builds", "logs"}

// Inspect production imports only: integration tests may compose real adapters.
// go list selects files using the target's build constraints, without executing them.
func dependencies(dir, target string, roots []string) (map[string][]string, error) {
	args := append([]string{"list", "-deps", "-json"}, roots...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	parts := strings.Split(target, "/")
	cmd.Env = append(os.Environ(), "GOOS="+parts[0], "GOARCH="+parts[1], "CGO_ENABLED=0", "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}
	graph := map[string][]string{}
	decoder := json.NewDecoder(strings.NewReader(string(output)))
	for {
		var pkg struct {
			ImportPath string
			Imports    []string
		}
		if err := decoder.Decode(&pkg); err != nil {
			if err == io.EOF {
				return graph, nil
			}
			return nil, err
		}
		graph[pkg.ImportPath] = pkg.Imports
	}
}

func forbidden(pkg string) bool {
	for _, prefix := range []string{"net/http", "database/sql", "modernc.org/sqlite", "github.com/mattn/go-sqlite3", "github.com/shirou/gopsutil", "github.com/ebitengine/purego", "github.com/Microsoft/go-winio", "golang.org/x/sys", internal + "api", internal + "client", internal + "ipc", internal + "store", internal + "platform", internal + "poll", internal + "heap", internal + "bootstrap", internal + "bep", internal + "bazelprofile"} {
		if pkg == prefix || strings.HasPrefix(pkg, prefix+"/") {
			return true
		}
	}
	return false
}

func violation(graph map[string][]string, root string) string {
	seen := map[string]bool{}
	var walk func(string) []string
	walk = func(pkg string) []string {
		if seen[pkg] {
			return nil
		}
		seen[pkg] = true
		if forbidden(pkg) {
			return []string{pkg}
		}
		for _, dep := range graph[pkg] {
			if path := walk(dep); path != nil {
				return append([]string{pkg}, path...)
			}
		}
		return nil
	}
	return strings.Join(walk(root), " -> ")
}

func TestProductionBoundaries(t *testing.T) {
	roots := make([]string, len(protected))
	for i, pkg := range protected {
		roots[i] = internal + pkg
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			graph, err := dependencies("../..", target, roots)
			if err != nil {
				t.Fatal(err)
			}
			for _, root := range roots {
				if path := violation(graph, root); path != "" {
					t.Error(path)
				}
			}
		})
	}
}

func TestBoundaryCheckImports(t *testing.T) {
	// Real source files, including target-selected imports and an indirect path.
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			for _, tc := range []struct {
				name, dependency, suffix string
				rejected                 bool
			}{
				{"permitted", "time", "", false},
				{"http", "net/http", "", true},
				{"sqlite", "database/sql", "", true},
				{"native", internal + "platform", "", true},
				{"sqlite_driver", "modernc.org/sqlite", "", true},
				{"windows", "net/http", "_windows", strings.HasPrefix(target, "windows/")},
				{"unix", "database/sql", "_unix", !strings.HasPrefix(target, "windows/")},
			} {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					write := func(name, body string) {
						t.Helper()
						if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
							t.Fatal(err)
						}
					}
					write("go.mod", "module "+internal+"fixture\n\ngo 1.25.0\n")
					if err := os.Mkdir(filepath.Join(dir, "helper"), 0700); err != nil {
						t.Fatal(err)
					}
					write("root.go", "package fixture\nimport _ \""+internal+"fixture/helper\"\n")
					write("helper/base.go", "package helper\n")
					header := ""
					if tc.suffix == "_unix" {
						header = "//go:build !windows\n\n"
					}
					// Adapter and driver fixtures resolve locally without downloading dependencies.
					dep := tc.dependency
					if tc.name == "native" || tc.name == "sqlite_driver" {
						// Use a replacement module to resolve a real forbidden package import.
						write("go.mod", "module "+internal+"fixture\n\ngo 1.25.0\nrequire "+dep+" v0.0.0\nreplace "+dep+" => ./native\n")
						if err := os.Mkdir(filepath.Join(dir, "native"), 0700); err != nil {
							t.Fatal(err)
						}
						write("native/go.mod", "module "+dep+"\n\ngo 1.25.0\n")
						write("native/native.go", "package platform\n")
					}
					write("helper/import"+tc.suffix+".go", header+"package helper\nimport _ \""+dep+"\"\n")
					graph, err := dependencies(dir, target, []string{"."})
					if err != nil {
						t.Fatal(err)
					}
					path := violation(graph, internal+"fixture")
					if (path != "") != tc.rejected {
						t.Fatalf("path=%q; rejected=%v", path, tc.rejected)
					}
					if tc.rejected && !strings.Contains(path, internal+"fixture/helper -> "+dep) {
						t.Fatalf("missing transitive import path: %s", path)
					}
				})
			}
		})
	}
}
