package remote

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"sync"

	"github.com/cdsap/daemonitor/cored/internal/distribution"
)

// SSHSession is one OpenSSH stdio bridge. Close ends the SSH process only.
// The remote daemonitor-cored keeps running.
type SSHSession struct {
	in        *bufio.Reader
	out       io.WriteCloser
	cmd       *exec.Cmd
	stderr    *limitedBuffer
	once      sync.Once
	transport sync.Once
	frame     *FrameTransport
	err       error
}

// DialSSH starts the fixed remote-bridge command. A host-key failure is returned
// to the caller and is not retried here.
func DialSSH(ctx context.Context, alias string) (*SSHSession, error) {
	if distribution.Restricted() {
		return nil, distribution.ErrUnavailable
	}
	args, err := OpenSSHArgs(alias)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stderr := &limitedBuffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ssh failed to start")
	}
	return &SSHSession{in: bufio.NewReader(stdout), out: stdin, cmd: cmd, stderr: stderr}, nil
}

// Transport returns the frame client for this session.
func (s *SSHSession) Transport() *FrameTransport {
	s.transport.Do(func() {
		s.frame = &FrameTransport{In: s.in, Out: s.out}
	})
	return s.frame
}

// RoundTrip forwards one request and, when the bridge exits, returns its stderr.
// A dial failure stays on that stderr; the frame error alone only says the bridge closed.
func (s *SSHSession) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := s.Transport().RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	if closeErr := s.Close(); closeErr != nil {
		return nil, closeErr
	}
	return nil, err
}

// Close closes stdin and waits for ssh to exit.
func (s *SSHSession) Close() error {
	s.once.Do(func() {
		_ = s.out.Close()
		s.err = s.cmd.Wait()
	})
	if s.err != nil {
		detail := s.stderr.String()
		if detail != "" {
			return fmt.Errorf("ssh closed: %s", detail)
		}
		return fmt.Errorf("ssh closed")
	}
	return nil
}

// sshStderrLimit keeps a host-key warning intact. Those warnings include the
// public key line and are longer than a short auth failure.
const sshStderrLimit = 4096

type limitedBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.buf) < sshStderrLimit {
		room := sshStderrLimit - len(b.buf)
		if len(p) < room {
			room = len(p)
		}
		b.buf = append(b.buf, p[:room]...)
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}
