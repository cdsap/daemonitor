package bep

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// workspaceForRC walks only the client's ancestors. Without a workspace marker,
// the client cwd is the conservative boundary for a standalone .bazelrc.
func workspaceForRC(cwd string) string {
	for dir := cwd; dir != ""; dir = filepath.Dir(dir) {
		for _, name := range []string{"MODULE.bazel", "REPO.bazel", "WORKSPACE.bazel", "WORKSPACE"} {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
				return dir
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return cwd
}

func isBuildCommand(command string) bool {
	switch command {
	case "build", "test", "run", "coverage":
		return true
	}
	return false
}

// rcWords handles quotes, escapes and comments without evaluating shell syntax.
// Unterminated quoting fails closed. Imports and named configs are not expanded.
func rcWords(line string) []string {
	var words []string
	var word strings.Builder
	var quote rune
	active, escaped := false, false
	for _, ch := range line {
		switch {
		case escaped:
			word.WriteRune(ch)
			escaped = false
		case ch == '\\' && quote != '\'':
			escaped, active = true, true
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				word.WriteRune(ch)
			}
		case ch == '\'' || ch == '"':
			quote, active = ch, true
		case ch == '#':
			if active {
				words = append(words, word.String())
			}
			return words
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n':
			if active {
				words = append(words, word.String())
				word.Reset()
				active = false
			}
		default:
			word.WriteRune(ch)
			active = true
		}
	}
	if quote != 0 || escaped {
		return nil
	}
	if active {
		words = append(words, word.String())
	}
	return words
}

// rcSinks accepts only unconditional sections applicable to the observed build.
// Use the same safe opener as BEP streams and bound config work to 1 MiB.
func rcSinks(path, command, cwd, workspace string, pid int32) []Sink {
	f, info, err := openSink(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info.Size() > 1024*1024 {
		return nil
	}
	var sinks []Sink
	scanner := bufio.NewScanner(io.LimitReader(f, 1024*1024))
	for scanner.Scan() {
		words := rcWords(scanner.Text())
		if len(words) < 2 || (words[0] != "build" && words[0] != "common" && words[0] != command && !(command == "coverage" && words[0] == "test")) {
			continue
		}
		for i := 1; i < len(words); i++ {
			name, value, equals := strings.Cut(words[i], "=")
			var format Format
			switch name {
			case "--build_event_json_file":
				format = FormatJSON
			case "--build_event_binary_file":
				format = FormatBinary
			default:
				continue
			}
			if !equals && i+1 < len(words) && !strings.HasPrefix(words[i+1], "--") {
				i++
				value = words[i]
			}
			resolved, ok := resolvePath(value, cwd)
			if !ok {
				continue
			}
			// Recheck containment at read time too: an output directory may be
			// replaced with a symlink between discovery and polling.
			sink := Sink{Path: resolved, Format: format, ClientPID: pid, Cwd: cwd, workspace: workspace}
			if sinkWithinWorkspace(sink) {
				sinks = append(sinks, sink)
			}
		}
	}
	return sinks
}

func sinkWithinWorkspace(sink Sink) bool {
	if sink.workspace == "" {
		return true
	}
	root, err := filepath.EvalSymlinks(sink.workspace)
	if err != nil {
		return false
	}
	path, err := filepath.EvalSymlinks(sink.Path)
	// A client can be observed before Bazel creates its output. Resolve the
	// nearest existing ancestor so that the sink can be tracked in advance.
	for candidate, suffix := sink.Path, ""; os.IsNotExist(err); {
		if _, lstatErr := os.Lstat(candidate); lstatErr == nil {
			return false
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			return false
		}
		suffix = filepath.Join(filepath.Base(candidate), suffix)
		candidate = parent
		var resolved string
		resolved, err = filepath.EvalSymlinks(candidate)
		if err == nil {
			path = filepath.Join(resolved, suffix)
		}
	}
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
