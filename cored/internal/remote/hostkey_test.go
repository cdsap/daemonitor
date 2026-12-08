//go:build !windows

package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestLiveSSHDRejectsUnknownChangedKeyAndAuthFailure runs against a
// same-machine sshd on 127.0.0.1. It does not open a macOS-to-Linux session.
func TestLiveSSHDRejectsUnknownChangedKeyAndAuthFailure(t *testing.T) {
	sshd := findSSHD(t)
	realSSH, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("ssh client is not installed")
	}
	version := sshVersion(t, realSSH)
	t.Logf("openssh=%s transport=same-machine address=127.0.0.1", version)

	homeBefore := os.Getenv("HOME")
	userKnown := filepath.Join(homeBefore, ".ssh", "known_hosts")
	beforeKnown := fileDigest(userKnown)

	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	invocationLog := filepath.Join(dir, "ssh-invocations")
	// OpenSSH reads the user config from the passwd home, not $HOME.
	// The wrapper only adds -F so this test can point at a temp config.
	// DialSSH's own argv is what the invocation log records.
	sshConfig := filepath.Join(dir, "ssh_config")
	writeSSHWrapper(t, filepath.Join(bin, "ssh"), realSSH, invocationLog, sshConfig)

	hostKey := filepath.Join(dir, "host_ed25519")
	wrongKey := filepath.Join(dir, "wrong_ed25519")
	clientKey := filepath.Join(dir, "client_ed25519")
	sshKeygen(t, hostKey)
	sshKeygen(t, wrongKey)
	sshKeygen(t, clientKey)
	authorized := filepath.Join(dir, "authorized_keys")
	if err := os.WriteFile(authorized, []byte("# no key authorized for this test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	port := freePort(t)
	pidFile := filepath.Join(dir, "sshd.pid")
	logPath := filepath.Join(dir, "sshd.log")
	configPath := filepath.Join(dir, "sshd_config")
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
PidFile %s
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AuthorizedKeysFile %s
StrictModes no
UseDNS no
`, port, hostKey, pidFile, authorized)
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sshd, "-f", configPath, "-E", logPath, "-D")
	cmd.Stdout = &bytes.Buffer{}
	cmd.Stderr = &bytes.Buffer{}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopSSHD(cmd, pidFile)
	})
	if err := waitForSSH(port, cmd); err != nil {
		t.Fatalf("%v\nsshd log:\n%s", err, readFile(logPath))
	}

	known := filepath.Join(home, ".ssh", "known_hosts")
	if err := os.WriteFile(known, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	clientConfig := fmt.Sprintf(`Host lab
  HostName 127.0.0.1
  Port %d
  User %s
  IdentityFile %s
  IdentitiesOnly yes
  IdentityAgent none
  PreferredAuthentications publickey
  PasswordAuthentication no
  UserKnownHostsFile %s
  GlobalKnownHostsFile /dev/null
  HashKnownHosts no
  UpdateHostKeys no
`, port, current.Username, clientKey, known)
	if err := os.WriteFile(sshConfig, []byte(clientConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SSH_AUTH_SOCK", "")

	t.Run("unknown key", func(t *testing.T) {
		truncate(t, invocationLog)
		before := snapshot(t, filepath.Join(home, ".ssh"))
		err := dialLab(t)
		if err != nil {
			t.Logf("stderr=%s", oneLine(err.Error()))
		}
		assertHostKeyFailure(t, err, clientKey, hostKey)
		if !bytes.Equal(before["known_hosts"], readBytes(t, known)) {
			t.Fatal("unknown host key was written to known_hosts")
		}
		after := snapshot(t, filepath.Join(home, ".ssh"))
		if len(after) != len(before) {
			t.Fatalf("ssh wrote extra files: before=%v after=%v", keys(before), keys(after))
		}
		assertOneSSH(t, invocationLog)
	})

	t.Run("changed key", func(t *testing.T) {
		truncate(t, invocationLog)
		wrong := strings.TrimSpace(publicKey(t, wrongKey))
		line := fmt.Sprintf("[127.0.0.1]:%d %s\n", port, wrong)
		if err := os.WriteFile(known, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		err := dialLab(t)
		t.Logf("stderr=%s", oneLine(err.Error()))
		assertHostKeyFailure(t, err, clientKey, hostKey)
		text := strings.ToLower(err.Error())
		if !strings.Contains(text, "changed") && !strings.Contains(text, "offending") {
			t.Fatalf("changed host key was not named: %s", err)
		}
		if got := string(readBytes(t, known)); got != line {
			t.Fatal("known_hosts changed after a host-key mismatch")
		}
		assertOneSSH(t, invocationLog)
	})

	t.Run("auth failure", func(t *testing.T) {
		truncate(t, invocationLog)
		pub := strings.TrimSpace(publicKey(t, hostKey))
		line := fmt.Sprintf("[127.0.0.1]:%d %s\n", port, pub)
		if err := os.WriteFile(known, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		err := dialLab(t)
		if err == nil {
			t.Fatal("auth succeeded")
		}
		t.Logf("stderr=%s", oneLine(err.Error()))
		text := strings.ToLower(err.Error())
		if !strings.Contains(text, "permission denied") {
			t.Fatalf("auth failure was not reported: %s", err)
		}
		if strings.Contains(text, "password:") {
			t.Fatalf("ssh prompted for a password: %s", err)
		}
		assertNoPrivateKey(t, err.Error(), clientKey, hostKey)
		assertOneSSH(t, invocationLog)
	})

	afterKnown := fileDigest(userKnown)
	if beforeKnown != afterKnown {
		t.Fatal("the user known_hosts file changed")
	}
}

func findSSHD(t *testing.T) string {
	t.Helper()
	for _, path := range []string{"/usr/sbin/sshd", "/usr/bin/sshd"} {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	path, err := exec.LookPath("sshd")
	if err != nil {
		t.Skip("sshd is not installed")
	}
	return path
}

func sshVersion(t *testing.T, ssh string) string {
	t.Helper()
	out, err := exec.Command(ssh, "-V").CombinedOutput()
	if err != nil && len(out) == 0 {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func sshKeygen(t *testing.T, path string) {
	t.Helper()
	out, err := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-f", path, "-C", "daemonitor-test").CombinedOutput()
	if err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
}

func publicKey(t *testing.T, private string) string {
	t.Helper()
	out, err := exec.Command("ssh-keygen", "-y", "-f", private).CombinedOutput()
	if err != nil {
		t.Fatalf("ssh-keygen -y: %v\n%s", err, out)
	}
	return string(out)
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func waitForSSH(port int, cmd *exec.Cmd) error {
	deadline := time.Now().Add(5 * time.Second)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for time.Now().Before(deadline) {
		if cmd.Process != nil {
			if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
				return fmt.Errorf("sshd exited before listening")
			}
		}
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("sshd did not listen on %s", addr)
}

func stopSSHD(cmd *exec.Cmd, pidFile string) {
	if data, err := os.ReadFile(pidFile); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
}

func writeSSHWrapper(t *testing.T, path, realSSH, logPath, configPath string) {
	t.Helper()
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\nexec %q -F %q \"$@\"\n", logPath, realSSH, configPath)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func dialLab(t *testing.T) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := DialSSH(ctx, "lab")
	if err != nil {
		t.Fatalf("ssh failed to start: %v", err)
	}
	return session.Close()
}

func assertHostKeyFailure(t *testing.T, err error, keyPaths ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("ssh succeeded")
	}
	text := strings.ToLower(err.Error())
	if !strings.Contains(text, "host key") || !strings.Contains(text, "verification failed") {
		t.Fatalf("error does not name host-key failure: %s", err)
	}
	assertNoPrivateKey(t, err.Error(), keyPaths...)
}

func assertNoPrivateKey(t *testing.T, text string, keyPaths ...string) {
	t.Helper()
	if strings.Contains(text, "PRIVATE KEY") {
		t.Fatal("stderr contains private key material")
	}
	for _, path := range keyPaths {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(body), "\n") {
			if len(line) > 40 && strings.Contains(text, line) {
				t.Fatal("stderr contains private key material")
			}
		}
	}
}

func assertOneSSH(t *testing.T, logPath string) {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 || lines[0] == "" {
		t.Fatalf("ssh invocations = %q, want one", string(data))
	}
	if !strings.Contains(lines[0], "BatchMode=yes") || !strings.Contains(lines[0], "StrictHostKeyChecking=yes") {
		t.Fatalf("argv lost the fixed options: %s", lines[0])
	}
	if strings.Contains(lines[0], "StrictHostKeyChecking=no") {
		t.Fatalf("ssh retried without host-key checking: %s", lines[0])
	}
}

func snapshot(t *testing.T, root string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[rel] = body
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func keys(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	return names
}

func truncate(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func readFile(path string) string {
	body, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	return string(body)
}

type digest struct {
	exists bool
	sum    [32]byte
	size   int
}

func fileDigest(path string) digest {
	body, err := os.ReadFile(path)
	if err != nil {
		return digest{}
	}
	return digest{exists: true, sum: sha256.Sum256(body), size: len(body)}
}
