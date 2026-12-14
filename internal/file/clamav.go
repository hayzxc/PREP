package file

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strings"
	"time"
)

var (
	ErrInfected           = errors.New("file infected")
	ErrScannerUnavailable = errors.New("scanner unavailable")
)

type Scanner interface {
	Scan(ctx context.Context, r io.Reader) error
}

type ClamAV struct {
	addr        string
	dialTimeout time.Duration
	scanTimeout time.Duration
}

var _ Scanner = (*ClamAV)(nil)

const (
	clamDialTimeout = 5 * time.Second
	clamScanTimeout = 10 * time.Minute
	clamChunkSize   = 64 << 10
	clamMaxReply    = 4 << 10
)

func NewClamAV(addr string) *ClamAV {
	return &ClamAV{addr: addr, dialTimeout: clamDialTimeout, scanTimeout: clamScanTimeout}
}

type sourceError struct{ err error }

func (e *sourceError) Error() string { return "read scan source: " + e.err.Error() }

func (e *sourceError) Unwrap() error { return e.err }

func (c *ClamAV) Scan(ctx context.Context, r io.Reader) (err error) {
	ctx, cancel := context.WithTimeout(ctx, c.scanTimeout)
	defer cancel()

	dialer := net.Dialer{Timeout: c.dialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return fmt.Errorf("%w: dial %s: %w", ErrScannerUnavailable, c.addr, err)
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("%w: close: %w", ErrScannerUnavailable, cerr)
		}
	}()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return fmt.Errorf("%w: set deadline: %w", ErrScannerUnavailable, err)
		}
	}

	if err := streamToClam(conn, r); err != nil {
		var srcErr *sourceError
		if errors.As(err, &srcErr) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrScannerUnavailable, err)
	}

	reply, err := readClamReply(conn)
	if err != nil {
		return fmt.Errorf("%w: read reply: %w", ErrScannerUnavailable, err)
	}
	return parseClamReply(reply)
}

func streamToClam(w io.Writer, r io.Reader) error {
	if _, err := io.WriteString(w, "zINSTREAM\x00"); err != nil {
		return fmt.Errorf("send command: %w", err)
	}
	var header [4]byte
	buf := make([]byte, clamChunkSize)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			if int64(n) > math.MaxUint32 {
				return fmt.Errorf("chunk of %d bytes exceeds protocol limit", n)
			}
			binary.BigEndian.PutUint32(header[:], uint32(n))
			if _, err := w.Write(header[:]); err != nil {
				return fmt.Errorf("send chunk size: %w", err)
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return fmt.Errorf("send chunk: %w", err)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return &sourceError{err: rerr}
		}
	}
	binary.BigEndian.PutUint32(header[:], 0)
	if _, err := w.Write(header[:]); err != nil {
		return fmt.Errorf("send end of stream: %w", err)
	}
	return nil
}

func readClamReply(r io.Reader) (string, error) {
	reply, err := bufio.NewReader(io.LimitReader(r, clamMaxReply)).ReadString(0)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if reply == "" {
		return "", errors.New("empty reply")
	}
	return strings.TrimSpace(strings.TrimRight(reply, "\x00")), nil
}

func parseClamReply(reply string) error {
	switch {
	case strings.HasSuffix(reply, " FOUND"):
		signature := strings.TrimSuffix(strings.TrimPrefix(reply, "stream: "), " FOUND")
		return fmt.Errorf("%w: %s", ErrInfected, signature)
	case reply == "stream: OK":
		return nil
	default:
		return fmt.Errorf("%w: unexpected reply %q", ErrScannerUnavailable, reply)
	}
}
