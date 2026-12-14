package chat

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTypingLimiter_GlobalGapPerConversationAndBoundedMap(t *testing.T) {
	l := newTypingLimiter()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	a, b := uuid.New(), uuid.New()

	if !l.allow(a, now) {
		t.Fatal("first typing event must pass")
	}
	if l.allow(b, now.Add(typingMinGap/2)) {
		t.Fatal("another conversation within the global gap must be dropped")
	}
	if !l.allow(b, now.Add(typingMinGap)) {
		t.Fatal("another conversation after the global gap must pass")
	}
	if l.allow(a, now.Add(typingThrottle/2)) {
		t.Fatal("same conversation within the throttle must be dropped")
	}
	if !l.allow(a, now.Add(typingThrottle+typingMinGap)) {
		t.Fatal("same conversation after the throttle must pass")
	}

	allowed := 0
	start := now.Add(time.Minute)
	for i := range 10000 {
		at := start.Add(time.Duration(i) * time.Millisecond)
		if l.allow(uuid.New(), at) {
			allowed++
		}
		if len(l.last) > maxTypingTracked {
			t.Fatalf("tracked conversations = %d, want at most %d", len(l.last), maxTypingTracked)
		}
	}
	if max := int(10*time.Second/typingMinGap) + 1; allowed > max {
		t.Fatalf("random conversation ids allowed %d times in 10s, want at most %d", allowed, max)
	}
}
