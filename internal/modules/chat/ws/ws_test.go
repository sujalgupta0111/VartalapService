package ws

import (
	"sync"
	"testing"
	"time"
)

func TestHubSendToClientAndCloseAll(t *testing.T) {
	hub := NewHub()
	c1 := NewClient("user-1", nil, hub, time.Time{}, nil)
	c2 := NewClient("user-1", nil, hub, time.Time{}, nil)
	other := NewClient("user-2", nil, hub, time.Time{}, nil)

	hub.Register(c1)
	hub.Register(c2)
	hub.Register(other)

	if got := hub.ConnectionCount(); got != 3 {
		t.Fatalf("expected 3 connections, got %d", got)
	}

	if !hub.SendToClient(c1, []byte("only-c1")) {
		t.Fatalf("expected SendToClient to succeed for registered client")
	}

	select {
	case msg := <-c1.Send:
		if string(msg) != "only-c1" {
			t.Fatalf("unexpected message on c1: %q", msg)
		}
	default:
		t.Fatalf("expected message queued on c1")
	}

	if len(c2.Send) != 0 || len(other.Send) != 0 {
		t.Fatalf("expected no messages on c2 or other")
	}

	hub.CloseAll()
	if got := hub.ConnectionCount(); got != 0 {
		t.Fatalf("expected 0 connections after CloseAll, got %d", got)
	}

	for _, c := range []*Client{c1, c2, other} {
		if _, ok := <-c.Send; ok {
			t.Fatalf("expected Send channel closed for user %s", c.UserID)
		}
	}
}

func TestHubConcurrentOperations(t *testing.T) {
	hub := NewHub()
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := NewClient("user-race", nil, hub, time.Time{}, nil)
			hub.Register(c)
			hub.SendToUser("user-race", []byte("ping"))
			hub.SendToClient(c, []byte("direct"))
			hub.Unregister(c)
		}()
	}

	wg.Wait()
	if got := hub.ConnectionCount(); got != 0 {
		t.Fatalf("expected 0 connections after concurrent lifecycle, got %d", got)
	}
}

func TestTicketStoreLifecycle(t *testing.T) {
	store := NewTicketStore(30 * time.Second)
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	tokenExp := now.Add(15 * time.Minute)
	ticket, expiresAt, err := store.Issue("user-42", tokenExp)
	if err != nil {
		t.Fatalf("unexpected issue error: %v", err)
	}
	if !expiresAt.Equal(now.Add(30 * time.Second)) {
		t.Fatalf("unexpected ticket expiry: %v", expiresAt)
	}

	userID, gotExp, err := store.Consume(ticket)
	if err != nil {
		t.Fatalf("expected valid ticket consume, got err: %v", err)
	}
	if userID != "user-42" || !gotExp.Equal(tokenExp) {
		t.Fatalf("unexpected consumed data: userID=%q exp=%v", userID, gotExp)
	}

	// Single-use: second consume must fail.
	if _, _, err := store.Consume(ticket); err != ErrInvalidTicket {
		t.Fatalf("expected ErrInvalidTicket on reuse, got %v", err)
	}

	// Expired ticket must fail.
	expiredTicket, _, err := store.Issue("user-99", tokenExp)
	if err != nil {
		t.Fatalf("unexpected issue error: %v", err)
	}
	now = now.Add(31 * time.Second)
	if _, _, err := store.Consume(expiredTicket); err != ErrInvalidTicket {
		t.Fatalf("expected ErrInvalidTicket after expiry, got %v", err)
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	limiter := newRateLimiter(2, 2)
	limiter.now = func() time.Time { return now }
	limiter.lastTime = now

	if !limiter.Allow() || !limiter.Allow() {
		t.Fatalf("expected initial burst of 2 to pass")
	}
	if limiter.Allow() {
		t.Fatalf("expected 3rd immediate call to be throttled")
	}

	now = now.Add(500 * time.Millisecond)
	if !limiter.Allow() {
		t.Fatalf("expected 1 token refilled after 500ms")
	}
}
