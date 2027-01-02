package ws

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

const DefaultTicketTTL = 30 * time.Second

var ErrInvalidTicket = errors.New("invalid or expired websocket ticket")

type ticketEntry struct {
	UserID         string
	TokenExpiresAt time.Time
	ExpiresAt      time.Time
}

// TicketStore issues short-lived, single-use tickets so browsers can authenticate
// WebSocket upgrades without sending long-lived JWTs in URL query strings.
type TicketStore struct {
	mu      sync.Mutex
	ttl     time.Duration
	tickets map[string]ticketEntry
	now     func() time.Time
}

func NewTicketStore(ttl time.Duration) *TicketStore {
	if ttl <= 0 {
		ttl = DefaultTicketTTL
	}
	return &TicketStore{
		ttl:     ttl,
		tickets: make(map[string]ticketEntry),
		now:     time.Now,
	}
}

// Issue creates and stores a new single-use ticket bound to userID.
func (s *TicketStore) Issue(userID string, tokenExpiresAt time.Time) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	ticket := hex.EncodeToString(raw)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.cleanupExpiredLocked(now)

	expiresAt := now.Add(s.ttl)
	s.tickets[ticket] = ticketEntry{
		UserID:         userID,
		TokenExpiresAt: tokenExpiresAt,
		ExpiresAt:      expiresAt,
	}
	return ticket, expiresAt, nil
}

// Consume atomically validates and removes a ticket so it can only be used once.
func (s *TicketStore) Consume(ticket string) (string, time.Time, error) {
	if ticket == "" {
		return "", time.Time{}, ErrInvalidTicket
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.cleanupExpiredLocked(now)

	entry, ok := s.tickets[ticket]
	if !ok {
		return "", time.Time{}, ErrInvalidTicket
	}
	delete(s.tickets, ticket)

	if now.After(entry.ExpiresAt) {
		return "", time.Time{}, ErrInvalidTicket
	}
	return entry.UserID, entry.TokenExpiresAt, nil
}

func (s *TicketStore) cleanupExpiredLocked(now time.Time) {
	for id, entry := range s.tickets {
		if now.After(entry.ExpiresAt) {
			delete(s.tickets, id)
		}
	}
}
