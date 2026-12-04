// Package commandline contains shared helpers for process command lines.
package commandline

import (
	"path"
	"regexp"
	"strings"
)

// ExecutableBase normalizes either path separator, case, and the Windows suffix.
func ExecutableBase(executable string) string {
	return strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(executable, `\`, "/"))), ".exe")
}

// QuotedFlag matches an equals-style flag whose value may be quoted.
func QuotedFlag(flag string) *regexp.Regexp {
	return regexp.MustCompile(regexp.QuoteMeta(flag) + `=(?:"([^"]+)"|'([^']+)'|([^\s]+))`)
}

// FlagValue returns the populated alternative of a quoted-flag match.
func FlagValue(match []string) string {
	if len(match) == 0 {
		return ""
	}
	for _, value := range match[1:] {
		if value != "" {
			return value
		}
	}
	return ""
}

// CommandExecutable returns the normalized argv[0] from a command line.
func CommandExecutable(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	var executable string
	if len(cmd) > 0 && (cmd[0] == '"' || cmd[0] == '\'') {
		if end := strings.IndexByte(cmd[1:], cmd[0]); end >= 0 {
			executable = cmd[1 : end+1]
		}
	} else if fields := strings.Fields(cmd); len(fields) > 0 {
		executable = fields[0]
	}
	executable = strings.ReplaceAll(executable, `\`, "/")
	executable = executable[strings.LastIndex(executable, "/")+1:]
	return strings.TrimSuffix(strings.ToLower(executable), ".exe")
}

// FormatArgs preserves argv boundaries in observation metadata without changing
// the argv executed by the child. Split flag values use the same quoting rules.
func FormatArgs(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\r\n\"'\\") {
			quoted[i] = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		} else {
			quoted[i] = arg
		}
	}
	return strings.Join(quoted, " ")
}

// SpaceFlagValue reads a space-separated flag, preserving quoted path values.
// Malformed quotes fail closed instead of becoming partial project paths.
func SpaceFlagValue(command, flag string) string {
	var tokens []string
	var token strings.Builder
	var quote rune
	active, escaped := false, false
	for _, ch := range command {
		switch {
		case escaped:
			token.WriteRune(ch)
			escaped = false
		case ch == '\\' && quote != '\'':
			escaped = true
			active = true
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				token.WriteRune(ch)
			}
		case ch == '\'' || ch == '"':
			quote = ch
			active = true
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n':
			if active {
				tokens = append(tokens, token.String())
				token.Reset()
				active = false
			}
		default:
			token.WriteRune(ch)
			active = true
		}
	}
	if quote != 0 || escaped {
		return ""
	}
	if active {
		tokens = append(tokens, token.String())
	}
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i] == flag && !strings.HasPrefix(tokens[i+1], "-") {
			return tokens[i+1]
		}
	}
	return ""
}
