package chatHandler

import (
	"VartalapService/internal/config"
	"VartalapService/internal/constants"
	"VartalapService/internal/infrastructure/middleware/auth/jwts"
	"VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
)

func newTestJWTValidator(t *testing.T) (*jwts.JWTValidator, string) {
	t.Helper()
	secret := strings.Repeat("s", 64)
	cfg := &config.Config{}
	cfg.JWT.Secret = secret
	cfg.JWT.Issuer = "test-issuer"

	validator, err := jwts.NewJWTValidator(cfg)
	if err != nil {
		t.Fatalf("failed to create validator: %v", err)
	}

	claims := &jwts.JWTClaims{
		UserID: "alice",
		Type:   constants.AccessTokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "alice@example.com",
			Issuer:    "test-issuer",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
		},
	}
	tok := jwt.NewWithClaims(validator.SigningMethod, claims)
	signed, err := tok.SignedString(validator.SecretKey)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return validator, signed
}

func TestHandleWebSocketAuthAndOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	validator, aliceToken := newTestJWTValidator(t)
	hub := ws.NewHub()
	ticketStore := ws.NewTicketStore(30 * time.Second)
	allowedOrigins := config.ParseAllowedOrigins("https://app.example.com")

	msgService := service.NewMessageService(&service.MessageServiceDependencies{Hub: hub})
	handler := NewWSHandler(hub, ticketStore, validator, allowedOrigins, msgService, nil, nil)
	router := gin.New()
	router.POST("/api/ws/ticket", jwts.JWTAuthMiddleware(validator), handler.IssueWebSocketTicket)
	router.GET("/ws", handler.HandleWebSocket)

	server := httptest.NewServer(router)
	defer server.Close()
	defer hub.CloseAll()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"

	t.Run("rejects unauthenticated upgrade even with spoofed user_id query param", func(t *testing.T) {
		resp, err := http.Get(server.URL + "/ws?user_id=victim")
		if err != nil {
			t.Fatalf("unexpected request error: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", resp.StatusCode)
		}
	})

	t.Run("rejects disallowed Origin header", func(t *testing.T) {
		headers := http.Header{}
		headers.Set("Authorization", "Bearer "+aliceToken)
		headers.Set("Origin", "https://evil.example.com")

		_, resp, err := websocket.DefaultDialer.Dial(wsURL, headers)
		if err == nil {
			t.Fatalf("expected upgrade rejected for disallowed origin")
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for bad origin, got %v", resp)
		}
	})

	t.Run("issues single-use ticket and ignores spoofed user_id", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/ws/ticket", nil)
		req.Header.Set("Authorization", "Bearer "+aliceToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("ticket request failed: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 issuing ticket, got %d", resp.StatusCode)
		}

		var body struct {
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode ticket response: %v", err)
		}

		headers := http.Header{}
		headers.Set("Origin", "https://app.example.com")
		conn, _, err := websocket.DefaultDialer.Dial(wsURL+"?ticket="+body.Data.Ticket+"&user_id=victim", headers)
		if err != nil {
			t.Fatalf("expected WS upgrade with valid ticket, got %v", err)
		}
		defer conn.Close()

		// upgrader.Upgrade writes 101 before Register runs on the server goroutine, so wait briefly.
		deadline := time.Now().Add(500 * time.Millisecond)
		for len(hub.GetUserClients("alice")) != 1 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if len(hub.GetUserClients("alice")) != 1 {
			t.Fatalf("expected connection registered under alice")
		}
		if len(hub.GetUserClients("victim")) != 0 {
			t.Fatalf("expected spoofed user_id ignored")
		}

		// Reusing the same ticket must fail.
		_, reuseResp, err := websocket.DefaultDialer.Dial(wsURL+"?ticket="+body.Data.Ticket, headers)
		if err == nil || reuseResp == nil || reuseResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on reused ticket, got err=%v resp=%v", err, reuseResp)
		}
	})
}
