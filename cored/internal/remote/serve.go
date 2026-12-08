package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
)

// Serve reads one request per line and writes one response per line.
// Returning on EOF leaves the remote core running. This process is only the bridge.
func Serve(ctx context.Context, in io.Reader, out io.Writer, do RoundTrip) error {
	sc := bufio.NewScanner(in)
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
	return sc.Err()
}
