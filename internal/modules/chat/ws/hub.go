package ws

import (
	"log"
	"sync"
)

// Hub manages all active WebSocket client connections in a thread-safe map.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*Client]bool // userID -> set of active connections
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*Client]bool),
	}
}

// Register adds a new client connection to the Hub.
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, exists := h.clients[client.UserID]; !exists {
		h.clients[client.UserID] = make(map[*Client]bool)
	}
	h.clients[client.UserID][client] = true

	log.Printf("Client registered | UserID: %s | ConnID: %s | Active devices: %d | Total online users: %d",
		client.UserID, client.ConnID, len(h.clients[client.UserID]), len(h.clients))
}

// Unregister removes a client connection from the Hub and closes its Send channel once.
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	userConns, exists := h.clients[client.UserID]
	if !exists {
		return
	}
	if _, ok := userConns[client]; !ok {
		return
	}

	delete(userConns, client)
	close(client.Send) // Signals WritePump to send a close frame and exit.

	if len(userConns) == 0 {
		delete(h.clients, client.UserID)
	}

	log.Printf("Client unregistered | UserID: %s | ConnID: %s | Total online users: %d",
		client.UserID, client.ConnID, len(h.clients))
}

// SendToUser delivers a message to every active device belonging to userID.
// Returns true if at least one active connection accepted the message.
func (h *Hub) SendToUser(userID string, message []byte) bool {
	var slowClients []*Client
	delivered := false

	h.mu.RLock()
	if userConns, exists := h.clients[userID]; exists {
		for client := range userConns {
			select {
			case client.Send <- message:
				delivered = true
			default:
				slowClients = append(slowClients, client)
			}
		}
	}
	h.mu.RUnlock()

	// Evict slow clients after releasing RLock to avoid deadlock.
	for _, client := range slowClients {
		log.Printf("Disconnecting slow client | UserID: %s | ConnID: %s", client.UserID, client.ConnID)
		h.Unregister(client)
	}

	return delivered
}

// SendToClient delivers a message only to a single registered client connection.
func (h *Hub) SendToClient(client *Client, message []byte) bool {
	if client == nil {
		return false
	}

	shouldEvict := false
	delivered := false

	h.mu.RLock()
	if userConns, exists := h.clients[client.UserID]; exists {
		if _, ok := userConns[client]; ok {
			select {
			case client.Send <- message:
				delivered = true
			default:
				shouldEvict = true
			}
		}
	}
	h.mu.RUnlock()

	if shouldEvict {
		log.Printf("Disconnecting slow client | UserID: %s | ConnID: %s", client.UserID, client.ConnID)
		h.Unregister(client)
	}

	return delivered
}

// CloseAll gracefully unregisters every connected client (used during server shutdown).
func (h *Hub) CloseAll() {
	h.mu.Lock()
	defer h.mu.Unlock()

	total := 0
	for userID, userConns := range h.clients {
		for client := range userConns {
			close(client.Send)
			total++
		}
		delete(h.clients, userID)
	}

	if total > 0 {
		log.Printf("Hub closed all active connections | Count: %d", total)
	}
}

// GetUserClients returns a snapshot of active connections for a user.
func (h *Hub) GetUserClients(userID string) []*Client {
	h.mu.RLock()
	defer h.mu.RUnlock()

	userConns, exists := h.clients[userID]
	if !exists {
		return nil
	}

	result := make([]*Client, 0, len(userConns))
	for client := range userConns {
		result = append(result, client)
	}
	return result
}

// ConnectionCount returns the total number of active WebSocket connections.
func (h *Hub) ConnectionCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	count := 0
	for _, userConns := range h.clients {
		count += len(userConns)
	}
	return count
}
