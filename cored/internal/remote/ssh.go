package remote

import "fmt"

// OpenSSHArgs is the supported remote command. It is an argv, not a shell line.
// Strict host-key checking stays on, and the remote executable is fixed.
func OpenSSHArgs(alias string) ([]string, error) {
	if !validAlias(alias) {
		return nil, fmt.Errorf("ssh alias %q is not allowed", alias)
	}
	return []string{
		"ssh",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UpdateHostKeys=no",
		"-o", "ForwardAgent=no",
		"-o", "ClearAllForwardings=yes",
		"--",
		alias,
		"daemonitor-cored",
		"remote-bridge",
	}, nil
}

func validAlias(alias string) bool {
	if alias == "" || len(alias) > 128 || alias[0] == '-' {
		return false
	}
	for i := 0; i < len(alias); i++ {
		c := alias[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.' || c == '_' || c == '@' || c == ':' || c == '-':
		default:
			return false
		}
	}
	return true
}
