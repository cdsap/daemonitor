package bep

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/cdsap/daemonitor/cored/internal/builds"
)

// ParseJSONStream reads NDJSON BuildEvent lines and returns one build per finished
// invocation, retaining post-finished events such as buildMetrics through lastMessage/EOF.
// Incomplete streams (started without finished) yield nothing — honest empty.
func ParseJSONStream(r io.Reader) ([]builds.Build, error) {
	state := &partial{sourceFormat: string(FormatJSON)}
	var closed []builds.Build
	sc := bufio.NewScanner(r)
	// BEP lines can be large (command env dumps).
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if b, ok := applyJSONEvent(state, line); ok {
			closed = coalesceBuilds(closed, b)
		}
		if state.lastMessage {
			*state = partial{ambientEnvNames: state.ambientEnvNames, sourceFormat: string(FormatJSON)}
		}
	}
	return closed, sc.Err()
}

// ParseBinaryStream reads Bazel's varint-length-delimited BuildEvent stream,
// retaining post-finished events such as buildMetrics through lastMessage/EOF.
// EOF inside a frame is incomplete, rather than evidence of a build outcome.
func ParseBinaryStream(r io.Reader) ([]builds.Build, error) {
	reader := bufio.NewReader(r)
	state := &partial{sourceFormat: string(FormatBinary)}
	var closed []builds.Build
	for {
		size, err := binary.ReadUvarint(reader)
		if errors.Is(err, io.EOF) {
			return closed, nil
		}
		if err != nil {
			return closed, err
		}
		if size > maxBinaryEventSize {
			return closed, fmt.Errorf("BEP event exceeds %d bytes", maxBinaryEventSize)
		}
		event := make([]byte, int(size))
		if _, err := io.ReadFull(reader, event); err != nil {
			return closed, err
		}
		b, ok, err := applyBinaryEvent(state, event)
		if err != nil {
			return closed, err
		}
		if ok {
			closed = coalesceBuilds(closed, b)
		}
		if state.lastMessage {
			*state = partial{ambientEnvNames: state.ambientEnvNames, sourceFormat: string(FormatBinary)}
		}
	}
}
