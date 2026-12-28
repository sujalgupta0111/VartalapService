package chatHandler

import (
	"VartalapService/internal/config"
	"VartalapService/internal/connector"
	"VartalapService/internal/infrastructure/middleware"
	"VartalapService/internal/modules/chat/service"
	"VartalapService/internal/modules/chat/ws"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
)

func TestWebSocketAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		secret = "ws-test-secret-key-at-least-32-bytes-long"
		issuer = "user-service"
		userID = "550e8400-e29b-41d4-a716-446655440000"
	)

	validator, err := middleware.NewJWTValidator(secret, issuer)
	if err != nil {
		t.Fatalf("failed to create validator: %v", err)
	}

	hub := ws.NewHub()
	handler := NewWSHandler(hub, nil)

	router := gin.New()
	router.GET("/ws", middleware.JWTAuthMiddleware(validator), handler.HandleWebSocket)

	srv := httptest.NewServer(router)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	makeToken := func(claims jwt.MapClaims) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		s, err := tok.SignedString([]byte(secret))
		if err != nil {
			t.Fatalf("failed to sign token: %v", err)
		}
		return s
	}

	t.Run("missing token rejected with 401 before upgrade", func(t *testing.T) {
		_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err == nil {
			t.Fatal("expected dial error for unauthenticated request")
		}
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected HTTP 401, got %v", resp)
		}
	})

	t.Run("query param user_id without token rejected with 401", func(t *testing.T) {
		_, resp, err := websocket.DefaultDialer.Dial(wsURL+"?user_id="+userID, nil)
		if err == nil {
			t.Fatal("expected dial error when only query user_id is sent")
		}
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected HTTP 401, got %v", resp)
		}
	})

	t.Run("valid access token upgrades and binds authenticated user ID", func(t *testing.T) {
		now := time.Now()
		token := makeToken(jwt.MapClaims{
			"iss":        issuer,
			"sub":        "alice@example.com",
			"userId":     userID,
			"roles":      []string{"ROLE_USER"},
			"token_type": "access",
			"iat":        now.Add(-time.Minute).Unix(),
			"exp":        now.Add(time.Hour).Unix(),
		})

		headers := http.Header{}
		headers.Set("Authorization", "Bearer "+token)
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL+"?user_id=spoofed-id", headers)
		if err != nil {
			t.Fatalf("expected successful WS upgrade, got error: %v (resp=%v)", err, resp)
		}
		defer conn.Close()

		// Wait briefly for Hub registration.
		deadline := time.Now().Add(time.Second)
		var clients []*ws.Client
		for time.Now().Before(deadline) {
			clients = hub.GetUserClients(userID)
			if len(clients) == 1 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}

		if len(clients) != 1 {
			t.Fatalf("expected 1 client registered under verified userID %s, got %d", userID, len(clients))
		}
		if len(hub.GetUserClients("spoofed-id")) != 0 {
			t.Fatal("spoofed query user_id must never be registered")
		}
		if clients[0].Username != "alice@example.com" {
			t.Fatalf("expected username alice@example.com, got %q", clients[0].Username)
		}
	})
}

func TestGetUserDetailsEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		secret = "get-test-secret-key-at-least-32-bytes-long"
		issuer = "user-service"
		userID = "550e8400-e29b-41d4-a716-446655440000"
	)

	validator, err := middleware.NewJWTValidator(secret, issuer)
	if err != nil {
		t.Fatalf("failed to create validator: %v", err)
	}

	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":        issuer,
		"sub":        "alice@example.com",
		"userId":     userID,
		"roles":      []string{"ROLE_USER"},
		"token_type": "access",
		"iat":        now.Add(-time.Minute).Unix(),
		"exp":        now.Add(time.Hour).Unix(),
	})
	signedToken, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}

	var gotIDs []string
	var gotAuth string
	upstreamStatus := http.StatusOK
	mockUserService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/getuserdetails" {
			t.Errorf("expected /getuserdetails, got %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotIDs)
		if upstreamStatus != http.StatusOK {
			w.WriteHeader(upstreamStatus)
			_, _ = w.Write([]byte("upstream error"))
			return
		}
		ok := true
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(connector.APIResponse[[]connector.UserDetailsDTO]{
			Success: &ok,
			Data:    []connector.UserDetailsDTO{{ID: gotIDs[0], Email: "alice@example.com"}},
		})
	}))
	defer mockUserService.Close()

	cfg := &config.Config{}
	cfg.UserService.URL = mockUserService.URL
	cfg.UserService.Timeout = 2
	client, err := connector.NewUserServiceClient(cfg)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	hub := ws.NewHub()
	msgService := service.NewMessageService(nil, hub, client)
	handler := NewWSHandler(hub, msgService)

	router := gin.New()
	router.GET("/get", middleware.JWTAuthMiddleware(validator), handler.HandleWebSocketS)

	t.Run("defaults to authenticated user id and forwards token", func(t *testing.T) {
		upstreamStatus = http.StatusOK
		req := httptest.NewRequest(http.MethodGet, "/get", nil)
		req.Header.Set("Authorization", "Bearer "+signedToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		if !reflect.DeepEqual(gotIDs, []string{userID}) {
			t.Fatalf("expected IDs [%s], got %v", userID, gotIDs)
		}
		if gotAuth != "Bearer "+signedToken {
			t.Fatalf("expected forwarded Bearer token, got %q", gotAuth)
		}
	})

	t.Run("uses comma-separated ids query param", func(t *testing.T) {
		upstreamStatus = http.StatusOK
		req := httptest.NewRequest(http.MethodGet, "/get?ids=id-1,id-2", nil)
		req.Header.Set("Authorization", "Bearer "+signedToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
		}
		if !reflect.DeepEqual(gotIDs, []string{"id-1", "id-2"}) {
			t.Fatalf("expected IDs [id-1 id-2], got %v", gotIDs)
		}
	})

	t.Run("returns 502 when userservice fails", func(t *testing.T) {
		upstreamStatus = http.StatusInternalServerError
		req := httptest.NewRequest(http.MethodGet, "/get", nil)
		req.Header.Set("Authorization", "Bearer "+signedToken)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		if w.Code != http.StatusBadGateway {
			t.Fatalf("expected 502, got %d (%s)", w.Code, w.Body.String())
		}
	})
}
