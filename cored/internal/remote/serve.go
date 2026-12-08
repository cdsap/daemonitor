package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
)

// Serve reads one request per line and writes one response per line.
// Canceling ctx stops the read. Returning leaves the remote core running.
// This process is only the bridge.
func Serve(ctx context.Context, in io.Reader, out io.Writer, do RoundTrip) error {
	pr, pw := io.Pipe()
	go func() {
		_, _ = io.Copy(pw, in)
		_ = pw.Close()
	}()
	stop := context.AfterFunc(ctx, func() { _ = pw.CloseWithError(ctx.Err()) })
	defer stop()
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 64*1024), MaxFrameBytes)
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := ReadFrame(sc.Bytes())
		resp := Response{Version: frameVersion, Status: 400, Error: "frame is malformed"}
		if err == nil {
			resp = Handle(ctx, req, do)
		}
		line, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		if _, err := out.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return sc.Err()
}
