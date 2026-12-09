package remote

import (
	"bufio"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
)

func TestRoundTripSurfacesTheBridgeDialError(t *testing.T) {
	cmd := exec.Command("sh", "-c", "echo 'dial unix /tmp/missing.sock: connect: no such file or directory' >&2; exit 1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &limitedBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	session := &SSHSession{
		in:     bufio.NewReader(stdout),
		out:    nopWriteCloser{Writer: io.Discard},
		cmd:    cmd,
		stderr: stderr,
	}
	req, err := http.NewRequest(http.MethodGet, "http://daemonitor/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = session.RoundTrip(req)
	if err == nil || !strings.Contains(err.Error(), "no such file or directory") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "PRIVATE KEY") {
		t.Fatalf("error included key material: %v", err)
	}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
