// Package commitfault breaks database connections at COMMIT so tests can reproduce an ambiguous transaction result.
package commitfault

import (
	"bytes"
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Mode int32

const (
	Off Mode = iota
	// ReplyLost lets the server commit, then drops the connection before the client sees the reply.
	ReplyLost
	// NeverSent drops the connection before COMMIT reaches the server.
	NeverSent
	// ReplyLostThenDown is ReplyLost followed by a database that stays unreachable.
	ReplyLostThenDown
)

var errInjected = errors.New("injected connection failure")

type Fault struct {
	mode atomic.Int32
	down atomic.Bool
}

func New(mode Mode) *Fault {
	f := &Fault{}
	f.mode.Store(int32(mode))
	return f
}

// Pool opens a pool on the same database as source. The fault hits its next COMMIT only.
func (f *Fault) Pool(t testing.TB, source *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	cfg := source.Config()
	dial := cfg.ConnConfig.DialFunc
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if f.down.Load() {
			return nil, errInjected
		}
		inner, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &conn{Conn: inner, fault: f}, nil
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("open faulty pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type conn struct {
	net.Conn
	fault     *Fault
	dropReply atomic.Bool
}

func (c *conn) Write(b []byte) (int, error) {
	if c.fault.down.Load() {
		return 0, errors.Join(errInjected, c.Close())
	}
	if !bytes.Contains(b, []byte("commit\x00")) {
		return c.Conn.Write(b)
	}
	switch Mode(c.fault.mode.Swap(int32(Off))) {
	case NeverSent:
		return 0, errors.Join(errInjected, c.Close())
	case ReplyLostThenDown:
		c.dropReply.Store(true)
		n, err := c.Conn.Write(b)
		c.fault.down.Store(true)
		return n, err
	case ReplyLost:
		c.dropReply.Store(true)
	}
	return c.Conn.Write(b)
}

func (c *conn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if n > 0 && c.dropReply.Load() {
		return 0, errors.Join(errInjected, c.Close())
	}
	return n, err
}
