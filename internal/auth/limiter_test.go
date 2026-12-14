package auth

import (
	"testing"
	"time"
)

func TestLimiter_WindowAndRelease(t *testing.T) {
	now := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	l := newLimiter(5, 15*time.Minute, func() time.Time { return now })

	for i := range 5 {
		if _, ok := l.reserve("account:a", "ip:1"); !ok {
			t.Fatalf("attempt %d blocked", i+1)
		}
		now = now.Add(time.Minute)
	}
	if _, ok := l.reserve("account:a", "ip:2"); ok {
		t.Fatal("sixth attempt for account allowed")
	}
	if _, ok := l.reserve("account:b", "ip:1"); ok {
		t.Fatal("sixth attempt for ip allowed")
	}
	if at, ok := l.reserve("account:c", "ip:3"); !ok {
		t.Fatal("unrelated key blocked")
	} else {
		l.release(at, "account:c", "ip:3")
	}
	if len(l.attempts["account:c"]) != 0 {
		t.Fatal("release kept the attempt")
	}

	now = now.Add(11 * time.Minute)
	if _, ok := l.reserve("account:a", "ip:1"); !ok {
		t.Fatal("attempt after window still blocked")
	}
}
