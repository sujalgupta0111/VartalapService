package ws

import (
	"VartalapService/internal/constants"
	"VartalapService/internal/dtos/request"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512 * 1024

	sendBufferSize     = 256
	incomingBufferSize = 64

	// Per-connection rate limit for incoming WebSocket messages.
	rateLimitPerSecond = 15.0
	rateLimitBurst     = 30.0
)

// Client represents a single authenticated WebSocket connection for a user.
type Client struct {
	ConnID         string
	UserID         string
	TokenExpiresAt time.Time
	Conn           *websocket.Conn
	Hub            *Hub
	Send           chan []byte

	incoming  chan []byte
	limiter   *rateLimiter
	onMessage func(client *Client, payload []byte)
}

func NewClient(
	userID string,
	conn *websocket.Conn,
	hub *Hub,
	tokenExpiresAt time.Time,
	onMessage func(client *Client, payload []byte),
) *Client {
	return &Client{
		ConnID:         newConnID(),
		UserID:         userID,
		TokenExpiresAt: tokenExpiresAt,
		Conn:           conn,
		Hub:            hub,
		Send:           make(chan []byte, sendBufferSize),
		incoming:       make(chan []byte, incomingBufferSize),
		limiter:        newRateLimiter(rateLimitPerSecond, rateLimitBurst),
		onMessage:      onMessage,
	}
}

func newConnID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b)
}

// Start launches the read, write, and message-processing goroutines for the client.
func (c *Client) Start() {
	go c.WritePump()
	go c.ProcessPump()
	go c.ReadPump()
}

// ProcessPump executes incoming message handlers off ReadPump while preserving
// FIFO order for each individual connection.
func (c *Client) ProcessPump() {
	for payload := range c.incoming {
		if c.onMessage != nil {
			c.onMessage(c, payload)
		}
	}
}

// ReadPump reads frames from the socket, handles pong deadlines, applies rate limiting,
// and enqueues messages onto the bounded incoming channel.
func (c *Client) ReadPump() {
	defer func() {
		close(c.incoming) // Stops ProcessPump cleanly once buffered items finish.
		c.Hub.Unregister(c)
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	}()

	c.Conn.SetReadLimit(maxMessageSize)
	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		return c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Unexpected WebSocket close | UserID: %s | ConnID: %s | Err: %v", c.UserID, c.ConnID, err)
			}
			break
		}

		if !c.limiter.Allow() {
			c.sendError("rate limit exceeded, please slow down")
			continue
		}

		select {
		case c.incoming <- message:
		default:
			c.sendError("server busy, please retry your message")
		}
	}
}

// WritePump is the sole writer for the WebSocket connection. It sends outbound
// messages, keepalive pings, and closes the socket when the access token expires.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		if c.Conn != nil {
			_ = c.Conn.Close()
		}
	}()

	for {
		select {
		case message, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				closeMsg := websocket.FormatCloseMessage(websocket.CloseGoingAway, "connection closed")
				_ = c.Conn.WriteMessage(websocket.CloseMessage, closeMsg)
				return
			}

			if err := c.Conn.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("Write error | UserID: %s | ConnID: %s | Err: %v", c.UserID, c.ConnID, err)
				return
			}

		case <-ticker.C:
			if c.isTokenExpired() {
				log.Printf("Closing expired WebSocket session | UserID: %s | ConnID: %s", c.UserID, c.ConnID)
				_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
				closeMsg := websocket.FormatCloseMessage(constants.WSCloseCodeTokenExpired, "access token expired")
				_ = c.Conn.WriteMessage(websocket.CloseMessage, closeMsg)
				return
			}

			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) isTokenExpired() bool {
	return !c.TokenExpiresAt.IsZero() && time.Now().After(c.TokenExpiresAt)
}

func (c *Client) sendError(msg string) {
	data, err := json.Marshal(request.WSErrorDTO{Message: msg})
	if err != nil {
		return
	}
	payload, err := json.Marshal(request.WSEvent{
		Type: constants.WSEventError,
		Data: data,
	})
	if err != nil {
		return
	}
	c.Hub.SendToClient(c, payload)
}
