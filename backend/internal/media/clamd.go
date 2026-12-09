// Package media is the media worker (ADR 0015): it scans uploads with
// ClamAV, transcodes clean ones to HLS with FFmpeg, and reports the result
// to core-api through JetStream. It never touches the database.
package media

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// Verdict is a scan result.
type Verdict struct {
	Infected  bool
	Signature string // set when Infected
}

// Scanner scans a stream for malware.
type Scanner interface {
	Scan(ctx context.Context, r io.Reader) (Verdict, error)
}

// Clamd talks to clamd's INSTREAM command over TCP.
type Clamd struct {
	Addr    string        // host:port, e.g. clamav:3310
	Timeout time.Duration // whole scan; default 10 minutes
}

const clamdChunk = 64 << 10

// Scan implements Scanner. clamd answers "stream: OK" or
// "stream: <signature> FOUND"; anything else is an error to retry.
func (c Clamd) Scan(ctx context.Context, r io.Reader) (Verdict, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return Verdict{}, fmt.Errorf("clamd: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return Verdict{}, fmt.Errorf("clamd: %w", err)
	}
	buf := make([]byte, clamdChunk)
	var size [4]byte
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			binary.BigEndian.PutUint32(size[:], uint32(n)) // #nosec G115 -- 0 < n <= clamdChunk, far below 2^32
			if _, err := conn.Write(size[:]); err != nil {
				return Verdict{}, fmt.Errorf("clamd: %w", err)
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				return Verdict{}, fmt.Errorf("clamd: %w", err)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return Verdict{}, rerr
		}
	}
	if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return Verdict{}, fmt.Errorf("clamd: %w", err)
	}
	reply, err := bufio.NewReader(conn).ReadString(0)
	if err != nil && !errors.Is(err, io.EOF) {
		return Verdict{}, fmt.Errorf("clamd: %w", err)
	}
	return parseClamd(strings.TrimRight(reply, "\x00\n"))
}

func parseClamd(reply string) (Verdict, error) {
	body, ok := strings.CutPrefix(reply, "stream: ")
	switch {
	case !ok:
		return Verdict{}, fmt.Errorf("clamd: unexpected reply %q", reply)
	case body == "OK":
		return Verdict{}, nil
	case strings.HasSuffix(body, " FOUND"):
		return Verdict{Infected: true, Signature: strings.TrimSuffix(body, " FOUND")}, nil
	default:
		return Verdict{}, fmt.Errorf("clamd: %s", body)
	}
}
