package bep

import (
	"os"
	posixpath "path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cdsap/daemonitor/cored/internal/commandline"
)

// Format is the on-disk BEP encoding.
type Format string

const (
	FormatJSON   Format = "json"
	FormatBinary Format = "binary"
)

// Sink is one discovered BEP output file.
type Sink struct {
	Path   string
	Format Format
	// ClientPID is the bazel/bazelisk client that advertised the flag (0 if unknown).
	ClientPID int32
	// Cwd is the client working directory used to resolve relative paths.
	Cwd string
	// workspace bounds paths learned from an rc file, including at read time.
	workspace string
}

var (
	jsonFlag   = regexp.MustCompile(`(?:^|\s)--build_event_json_file(?:=|\s+)(?:"([^"]+)"|'([^']+)'|([^\s]+))`)
	binaryFlag = regexp.MustCompile(`(?:^|\s)--build_event_binary_file(?:=|\s+)(?:"([^"]+)"|'([^']+)'|([^\s]+))`)
)

func discoverSinks(cmdline, cwd string, clientPID int32) []Sink {
	if !LooksLikeBazelClient(cmdline) {
		return nil
	}
	words := rcWords(cmdline)
	if len(words) == 0 {
		return nil
	}
	command := ""
	for _, word := range words[1:] {
		if strings.HasPrefix(word, "-") || strings.Contains(word, "=") {
			continue
		}
		if commandline.ExecutableBase(word) == "bazel" || commandline.ExecutableBase(word) == "bazelisk" {
			continue
		}
		command = word
		break
	}
	if !isBuildCommand(command) {
		return nil
	}
	argvSinks := ParseSinksFromArgv(cmdline, cwd, clientPID)
	var sinks []Sink
	if cwd == "" || !filepath.IsAbs(cwd) {
		return argvSinks
	}
	workspace := workspaceForRC(cwd)
	ignoreAll, workspaceRC, homeRC := false, true, true
	for _, word := range words {
		switch word {
		case "--ignore_all_rc_files", "--ignore_all_rc_files=true":
			ignoreAll = true
		case "--noworkspace_rc", "--workspace_rc=false":
			workspaceRC = false
		case "--nohome_rc", "--home_rc=false":
			homeRC = false
		}
	}
	if ignoreAll {
		return argvSinks
	}
	if workspaceRC {
		sinks = append(sinks, rcSinks(filepath.Join(workspace, ".bazelrc"), command, cwd, workspace, clientPID)...)
	}
	if home, err := os.UserHomeDir(); homeRC && err == nil {
		sinks = append(sinks, rcSinks(filepath.Join(home, ".bazelrc"), command, cwd, workspace, clientPID)...)
	}
	// Bazel reads the home rc after the workspace rc; argv overrides both.
	sinks = append(sinks, argvSinks...)
	var effective []Sink
	for _, format := range []Format{FormatJSON, FormatBinary} {
		for i := len(sinks) - 1; i >= 0; i-- {
			if sinks[i].Format == format {
				effective = append(effective, sinks[i])
				break
			}
		}
	}
	return effective
}

// LooksLikeBazelClient reports whether cmdline is a bazel/bazelisk client
// invocation (not A-server.jar). Used to bound argv scraping.
func LooksLikeBazelClient(cmdline string) bool {
	lower := strings.ToLower(cmdline)
	if strings.Contains(lower, "a-server.jar") {
		return false
	}
	fields := strings.Fields(cmdline)
	if len(fields) == 0 {
		return false
	}
	// Only env assignments may precede the client executable. A Bazel token
	// in another program's arguments is not evidence of a Bazel client.
	if commandline.ExecutableBase(fields[0]) == "env" {
		cmdline = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cmdline), fields[0]))
		fields = fields[1:]
		for len(fields) > 0 && strings.Contains(fields[0], "=") && !strings.HasPrefix(fields[0], "-") {
			cmdline = strings.TrimSpace(strings.TrimPrefix(cmdline, fields[0]))
			fields = fields[1:]
		}
	}
	executable := commandline.CommandExecutable(cmdline)
	return executable == "bazel" || executable == "bazelisk"
}

// ParseSinksFromArgv extracts BEP file sinks from a client command line.
// Relative paths are resolved against cwd when provided; unresolved relatives are skipped.
func ParseSinksFromArgv(cmdline, cwd string, clientPID int32) []Sink {
	if !LooksLikeBazelClient(cmdline) {
		return nil
	}
	out := make([]Sink, 0, 2)
	for _, m := range jsonFlag.FindAllStringSubmatch(cmdline, -1) {
		if path := commandline.FlagValue(m); path != "" {
			if resolved, ok := resolvePath(path, cwd); ok {
				out = append(out, Sink{Path: resolved, Format: FormatJSON, ClientPID: clientPID, Cwd: cwd})
			}
		}
	}
	for _, m := range binaryFlag.FindAllStringSubmatch(cmdline, -1) {
		if path := commandline.FlagValue(m); path != "" {
			if resolved, ok := resolvePath(path, cwd); ok {
				out = append(out, Sink{Path: resolved, Format: FormatBinary, ClientPID: clientPID, Cwd: cwd})
			}
		}
	}
	return out
}

func resolvePath(path, cwd string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", false
	}
	// Bazel clients advertise POSIX absolute paths even when Daemonitor runs on
	// Windows; filepath.IsAbs("/tmp/x") is false there, so keep slash-absolute form.
	if strings.HasPrefix(path, "/") {
		return posixpath.Clean(path), true
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), true
	}
	if cwd == "" {
		return "", false
	}
	return filepath.Clean(filepath.Join(cwd, path)), true
}
