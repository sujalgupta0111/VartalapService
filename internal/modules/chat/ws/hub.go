package ws

import (
	"log"
	"sync"
)

// Hub sabhi active WebSocket clients ko thread-safe tareeke se manage karta hai
type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*Client]bool // userID -> set of active connections
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*Client]bool),
	}
}

// Register naye client connection ko Hub mein add karta hai
func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, exists := h.clients[client.UserID]; !exists {
		h.clients[client.UserID] = make(map[*Client]bool)
	}
	h.clients[client.UserID][client] = true

	log.Printf("Client registered | UserID: %s | Active devices: %d | Total online users: %d",
		client.UserID, len(h.clients[client.UserID]), len(h.clients))
}

// Unregister disconnected client ko Hub se remove karta hai aur uska Send channel close karta hai
func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if userConns, exists := h.clients[client.UserID]; exists {
		if _, ok := userConns[client]; ok {
			delete(userConns, client)
			close(client.Send) // WritePump ko signal karta hai ki exit ho jaye

			if len(userConns) == 0 {
				delete(h.clients, client.UserID)
			}

			log.Printf("Client unregistered | UserID: %s | Total online users: %d",
				client.UserID, len(h.clients))
		}
	}
}

// SendToUser kisi specific user ke sabhi connected devices par message bhejta hai
func (h *Hub) SendToUser(userID string, message []byte) {
	var slowClients []*Client

	h.mu.RLock()

	//Us User Id paar Jitne bhi Client the utne  Aagye
	userConns, exists := h.clients[userID]

	if exists {
		//ab haar connetion paar us id ke message dilever kaar diys using channels
		for client := range userConns {
			select {
			case client.Send <- message:
				// Message successfully queue ho gaya
			default:
				// Client ka buffer full hai (slow client)
				slowClients = append(slowClients, client)
			}
		}
	}
	h.mu.RUnlock()

	// Slow clients ko RLock release karne ke baad safely unregister karo (no deadlock)
	for _, client := range slowClients {
		log.Printf("Disconnecting slow client | UserID: %s", client.UserID)
		h.Unregister(client)
	}
}

// GetUserClients kisi specific user ke sabhi active connections return karta hai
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
