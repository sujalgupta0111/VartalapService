# WebSocket System Review & Required Changes

> **Scope:** `NewVartalapService` 1-to-1 WebSocket messaging system  
> **Verdict:** Solid single-server MVP foundation (`Hub` locking, single-reader/single-writer pumps, ping/pong keepalive, buffered `Send` channel). **Not production-ready yet** until the critical security, reliability, and scaling gaps below are addressed.

---

## 1. Current Strengths (Keep These)

- **Thread-safe `Hub`:** [`internal/modules/chat/ws/hub.go`](../internal/modules/chat/ws/hub.go) protects `clients` (`map[string]map[*Client]bool`) with `sync.RWMutex`. Both `SendToUser` (`RLock`) and `Unregister` (`Lock`) coordinate channel closure, preventing double-close and send-on-closed-channel panics. Slow clients are evicted *after* releasing `RLock`, avoiding deadlocks.
- **Single-reader / single-writer per socket:** [`internal/modules/chat/ws/client.go`](../internal/modules/chat/ws/client.go) isolates reads in `ReadPump` and writes in `WritePump`, preventing `gorilla/websocket` concurrent write panics.
- **Keepalive & backpressure basics:** Ping/pong heartbeat (`54s` ping / `60s` pong / `10s` write timeout), `512 KB` max message size, and `256`-message buffered `Send` channel.
- **Multi-device fan-out & persistence-first delivery:** Messages are saved to MySQL before routing to all active connections of the receiver and sender.

---

## 2. Priority 0 — Critical Security Fixes (Must Do Before Production)

### 2.1 Fix User ID Spoofing on `/ws`
- **File:** [`internal/modules/chat/chatHandler/chatHandler.go`](../internal/modules/chat/chatHandler/chatHandler.go) (`HandleWebSocket`, lines 50–56)
- **Problem:** Every REST handler uses `getUserIDFromContext(c)` from the validated JWT, but `HandleWebSocket` reads `userID := c.Query("user_id")`. Any authenticated user can connect as any other user by passing `?user_id=<victim_id>`.
- **Required Change:**
  1. Remove `c.Query("user_id")`.
  2. Call `userID, ok := getUserIDFromContext(c)` and return if `!ok`.
  3. In [`internal/infrastructure/middleware/auth/jwts/jwt_validator.go`](../internal/infrastructure/middleware/auth/jwts/jwt_validator.go) (`ValidateAccessToken`), also reject tokens where `strings.TrimSpace(claims.UserID) == ""`.

```go
func (h *WSHandler) HandleWebSocket(c *gin.Context) {
	userID, ok := getUserIDFromContext(c)
	if !ok {
		return
	}
	// ... upgrade and register client using authenticated userID
}
```

### 2.2 Fix Browser WebSocket Authentication
- **Files:**
  - [`internal/modules/chat/chatRoutes/chatRoutes.go`](../internal/modules/chat/chatRoutes/chatRoutes.go) (line 12)
  - [`internal/infrastructure/middleware/auth/jwts/jwt.go`](../internal/infrastructure/middleware/auth/jwts/jwt.go) (line 21)
- **Problem:** `/ws` uses `JWTAuthMiddleware`, which strictly requires `Authorization: Bearer <token>`. The browser `new WebSocket(url)` API cannot set custom HTTP headers, so web clients fail with `401 Unauthorized`.
- **Required Change:** Pick one approach supported by browsers:
  1. **Recommended — One-time ticket:** Add an authenticated REST endpoint `POST /api/ws/ticket` that mints a short-lived (e.g., 30s) single-use token stored in Redis/memory mapped to `userId`. Client connects via `wss://host/ws?ticket=<ticket>`; handler validates and consumes the ticket atomically.
  2. **Alternative — `HttpOnly` cookie:** Send the access token in a `Secure; HttpOnly; SameSite=Lax` cookie and read it in the WS auth middleware (requires strict `CheckOrigin`, see §2.3).
  3. **Alternative — `Sec-WebSocket-Protocol`:** Avoid putting long-lived JWTs in URL query strings (they leak into reverse-proxy/access logs and browser history).

### 2.3 Restrict `upgrader.CheckOrigin`
- **Files:**
  - [`internal/modules/chat/chatHandler/chatHandler.go`](../internal/modules/chat/chatHandler/chatHandler.go) (lines 21–27)
  - [`internal/DI/DI.go`](../internal/DI/DI.go) (lines 15–45)
- **Problem:** `CheckOrigin` always returns `true`, bypassing the `cfg.FrontendURL` allowlist configured in `corsMiddleware` and exposing the socket to Cross-Site WebSocket Hijacking (CSWSH).
- **Required Change:** Reuse the same `allowedOrigins` helper from `cfg.FrontendURL` inside `WSHandler` (construct `upgrader` in `NewWSHandler` or pass an `isOriginAllowed(origin string) bool` function). Reject unknown origins (and decide explicitly whether empty `Origin` is allowed for non-browser mobile/CLI clients).

```go
CheckOrigin: func(r *http.Request) bool {
	origin := strings.TrimRight(r.Header.Get("Origin"), "/")
	if origin == "" {
		return false // set true only if non-browser clients without Origin are required
	}
	_, ok := allowedOrigins[origin]
	return ok
}
```

### 2.4 Remove Raw DSN Logging (Password Leak)
- **File:** [`internal/infrastructure/database/mySql.go`](../internal/infrastructure/database/mySql.go) (line 34)
- **Problem:** `log.Println(dsn)` prints the full MySQL connection string including `cfg.Database.Password` on every startup.
- **Required Change:** Delete `log.Println(dsn)` (or log only non-secret fields: host, port, and database name).

---

## 3. Priority 1 — Reliability & Correctness Fixes

### 3.1 Export `Contact` Fields & Enforce Contact / Block Checks
- **Files:**
  - [`internal/model/Contacts.go`](../internal/model/Contacts.go) (lines 14–15)
  - [`internal/modules/chat/repository/contactsRepository.go`](../internal/modules/chat/repository/contactsRepository.go)
  - [`internal/modules/chat/service/vartalapService.go`](../internal/modules/chat/service/vartalapService.go) (lines 17–99)
- **Problem:**
  - `isBlocked` and `friendShipStatus` are unexported (lowercase), so GORM ignores them during `AutoMigrate`/queries and JSON omits them.
  - `MessageService` receives `ContactRepository` in `MessageServiceDependencies` but never stores or checks it. Any user can message any arbitrary `receiver_id`, including non-contacts or users who blocked them.
- **Required Changes:**
  1. Export the fields in `model.Contact`:
     ```go
     IsBlocked        bool `gorm:"column:is_blocked;default:false" json:"isBlocked"`
     FriendshipStatus bool `gorm:"column:friendship_status;default:false" json:"friendshipStatus"`
     ```
  2. Store `contactRepo repository.ContactStore` on `MessageService`.
  3. Add a repository method `GetByUserAndContact(ctx context.Context, userID, contactUserID string) (*model.Contact, error)` (or check both directions) to verify:
     - The contact relationship exists (if your product requires it).
     - Neither user has blocked the other (`IsBlocked == false`).
     - Reject invalid/blocked sends with a clear error message to the sender.
  4. Prevent self-messaging if not intended (or explicitly handle it consistently).
  5. Consider validating `req.Content` max length (e.g., 4,000–10,000 chars) in addition to the `512 KB` WS frame limit.

### 3.2 Add Message History & Offline Sync Endpoint
- **Files:**
  - [`internal/modules/chat/repository/messageRepositosy.go`](../internal/modules/chat/repository/messageRepositosy.go) (note filename typo: `messageRepositosy.go` → optionally rename to `messageRepository.go`)
  - [`internal/model/chatModels.go`](../internal/model/chatModels.go)
  - [`internal/modules/chat/chatHandler/chatHandler.go`](../internal/modules/chat/chatHandler/chatHandler.go)
  - [`internal/modules/chat/chatRoutes/chatRoutes.go`](../internal/modules/chat/chatRoutes/chatRoutes.go)
- **Problem:** Offline messages are saved to MySQL, but there is no API to read past or missed messages when a user reconnects.
- **Required Changes:**
  1. Update `model.Message` indexing (and optionally add a deterministic `conversation_id` such as sorted `min(userA,userB) + ":" + max(userA,userB)`):
     - Add composite index on `(sender_id, receiver_id, created_at, id)` or `(conversation_id, created_at, id)`.
  2. Add cursor-paginated queries in `MessageRepository`:
     - `GetConversationMessages(ctx, userA, userB string, beforeID uint, limit int) ([]model.Message, error)`
     - Optional: `GetMessagesAfterID(ctx, userID string, afterID uint, limit int) ([]model.Message, error)` for fast reconnect catch-up.
  3. Expose an authenticated REST endpoint, e.g. `GET /api/messages/:peerUserId?beforeId=<id>&limit=50`.
  4. Also restrict `GET /api/messages` strictly to the authenticated `userId` and the specified peer.

### 3.3 Send Errors Only to the Originating Connection
- **Files:**
  - [`internal/modules/chat/ws/client.go`](../internal/modules/chat/ws/client.go) (lines 22, 56–58)
  - [`internal/modules/chat/service/vartalapService.go`](../internal/modules/chat/service/vartalapService.go) (lines 43, 101–104)
- **Problem:** `sendError` calls `s.hub.SendToUser(senderID, errPayload)`, which broadcasts malformed-JSON or validation errors to *all* of the user's connected devices instead of only the socket that sent the bad message.
- **Required Changes:**
  1. Change `onMessage` callback signature from `func(senderID string, payload []byte)` to `func(client *Client, payload []byte)`.
  2. Add a safe helper on `Hub` (e.g., `SendToClient(client *Client, message []byte)`) that acquires `RLock`, checks the client is still registered, performs a non-blocking send, and unregisters on full buffer.
  3. Send validation/JSON/save errors only to the originating `client`.

### 3.4 Move Blocking DB Work Off `ReadPump` & Add Rate Limiting
- **Files:**
  - [`internal/modules/chat/ws/client.go`](../internal/modules/chat/ws/client.go) (lines 47–59)
  - [`internal/modules/chat/service/vartalapService.go`](../internal/modules/chat/service/vartalapService.go) (lines 67–74)
- **Problem:** `HandleIncomingMessage` executes synchronously inside `ReadPump` with a `5s` DB timeout. If MySQL slows down or a client floods messages, `ReadPump` stalls and pong frames are not processed in time, disconnecting healthy sockets.
- **Required Changes:**
  1. Keep `ReadPump` fast: enforce per-connection rate limiting (e.g., token bucket via `golang.org/x/time/rate`, such as 10–20 msgs/sec with burst).
  2. Dispatch validated messages to a bounded worker pool or per-client processing queue (preserving per-sender ordering if you shard by `senderID` or `conversationID`).
  3. Keep `ReadPump` focused on reading frames and extending read deadlines on pongs.

### 3.5 Configure MySQL Connection Pool
- **File:** [`internal/infrastructure/database/mySql.go`](../internal/infrastructure/database/mySql.go) (lines 40–53)
- **Problem:** `sqlDB` uses Go's defaults (`MaxOpenConns = 0` unlimited, no `ConnMaxLifetime`), which can exhaust MySQL connections under heavy WebSocket traffic or fail with stale connections after idle timeouts.
- **Required Change:** Configure explicit pool bounds before returning `db` (tune values per environment/DB tier):

```go
sqlDB.SetMaxOpenConns(50)
sqlDB.SetMaxIdleConns(25)
sqlDB.SetConnMaxLifetime(30 * time.Minute)
sqlDB.SetConnMaxIdleTime(5 * time.Minute)
```

### 3.6 Add Graceful Shutdown & HTTP Server Timeouts
- **File:** [`internal/DI/DI.go`](../internal/DI/DI.go) (lines 47–66)
- **Problem:** `router.Run(address)` exits abruptly on deploys/restarts without draining HTTP requests or sending WebSocket close frames to connected clients.
- **Required Changes:**
  1. Replace `router.Run(address)` with an explicit `http.Server` (set `ReadHeaderTimeout: 10 * time.Second`; do **not** set a global `WriteTimeout`/`ReadTimeout` that kills upgraded WebSocket connections).
  2. Listen for `SIGINT`/`SIGTERM` using `signal.NotifyContext`.
  3. Add `hub.CloseAll()` to gracefully send close frames / unregister active clients.
  4. Call `srv.Shutdown(shutdownCtx)` with a bounded timeout (e.g., 10s).
  5. In [`cmd/api/main.go`](../cmd/api/main.go) (lines 22–25), log the returned error instead of silently returning.

### 3.7 Define Structured WebSocket Event Envelope
- **Files:**
  - [`internal/dtos/request/messageDtos.go`](../internal/dtos/request/messageDtos.go)
  - [`internal/modules/chat/service/vartalapService.go`](../internal/modules/chat/service/vartalapService.go)
- **Problem:** Incoming/outgoing payloads have no `type` discriminator, making it hard to distinguish chat messages, errors, ACKs, typing events, and presence updates over the same socket.
- **Required Change:** Wrap payloads in a consistent envelope, e.g.:

```json
{
  "type": "message.new",
  "client_msg_id": "uuid-from-client",
  "data": {
    "id": 123,
    "sender_id": "u1",
    "receiver_id": "u2",
    "content": "hello",
    "status": "sent",
    "created_at": "2027-01-02T16:30:00Z"
  }
}
```

---

## 4. Priority 2 — Delivery Guarantees, UX & Horizontal Scaling

### 4.1 Idempotency & Delivery/Read Receipts
- Add `ClientMsgID string` (unique index on `(sender_id, client_msg_id)`) to `model.Message` so client retries after flaky network disconnects never create duplicate messages.
- Support status transitions: `sent` → `delivered` (receiver acks receipt) → `read` (receiver opens chat / sends read watermark).
- Persist status updates in MySQL and emit `message.status` events back to the sender's devices.

### 4.2 Enforce Token Expiry / Revocation on Active Sockets
- **File:** [`internal/modules/chat/ws/client.go`](../internal/modules/chat/ws/client.go)
- Right now JWT expiration is checked only during the initial HTTP upgrade; an expired or revoked token stays connected indefinitely.
- **Required Change:** Store `TokenExpiresAt time.Time` on `ws.Client` (from `claims.ExpiresAt`). Periodically check expiry (e.g., on the ping ticker or dedicated timer) and close the socket with a specific close code (e.g., `4001`) so the client refreshes its token and reconnects.

### 4.3 Horizontal Scaling with a Pub/Sub Backplane
- **File:** [`internal/modules/chat/ws/hub.go`](../internal/modules/chat/ws/hub.go)
- **Problem:** In-memory `Hub` only routes between users connected to the **same server process**. Running 2+ replicas behind a load balancer breaks real-time delivery whenever User A and User B land on different instances.
- **Required Change (when scaling past 1 instance):**
  1. Introduce a `MessageBroker` interface (`Publish(ctx, userID, payload)`, `Subscribe(ctx, handler)`).
  2. Keep `Hub` responsible only for local socket delivery on the current node.
  3. Back `MessageBroker` with **Redis Pub/Sub** (or NATS/Kafka if stronger durability/replay is required):
     - Publish to a per-user channel (e.g., `ws:user:<userID>`) or shard channels.
     - Each instance subscribes only to users currently connected locally (using `Register`/`Unregister` hooks) or a global/sharded stream, forwarding received payloads to local `hub.SendToUser`.
  4. Configure sticky sessions only as a minor optimization for reconnects; routing must work without them.

### 4.4 Presence & Typing Indicators (Optional)
- Emit ephemeral `typing.start` / `typing.stop` events directly via `Hub` / broker without writing to MySQL.
- Track online presence with Redis TTL keys if running multiple instances (in-memory `len(h.clients[userID]) > 0` works only on a single node).

### 4.5 Observability
- Add structured logging (include `user_id`, `conn_id`, `event_type`, `latency_ms`) instead of plain `log.Printf`.
- Track basic metrics (Prometheus or equivalent):
  - Active WebSocket connections / active users
  - Messages received, saved, delivered, dropped (slow client)
  - DB save latency & error rate
  - Upgrade failures / auth rejections

---

## 5. Implementation Checklist

### Phase 1 — Security (Do Now)
- [x] Replace `c.Query("user_id")` with `getUserIDFromContext(c)` in `HandleWebSocket`
- [x] Require non-empty `claims.UserID` in `JWTValidator.ValidateAccessToken`
- [x] Implement browser-compatible WS auth (`POST /api/ws/ticket` one-time ticket + Bearer header fallback)
- [x] Restrict `upgrader.CheckOrigin` to `cfg.FrontendURL` allowlist
- [x] Remove `log.Println(dsn)` from `mySql.go`

### Phase 2 — Reliability (Before Launch)
- [x] Export `IsBlocked` and `FriendshipStatus` on `model.Contact`
- [x] Wire `ContactRepository` into `MessageService` and enforce contact/block checks
- [x] Add `conversation_id` / composite indexes on `model.Message`
- [x] Implement `GET /api/messages/:peerUserId` cursor-paginated history endpoint
- [x] Route validation/DB errors only to the originating `*ws.Client`
- [x] Move DB writes off `ReadPump` (per-client bounded `incoming` queue + `ProcessPump`) + add per-connection rate limiting
- [x] Tune MySQL pool (`MaxOpenConns`, `MaxIdleConns`, `ConnMaxLifetime`, `ConnMaxIdleTime`)
- [x] Add graceful shutdown (`signal.NotifyContext`, `http.Server.Shutdown`, `hub.CloseAll`) and `ReadHeaderTimeout`

### Phase 3 — Production Polish & Scale
- [x] Adopt typed WS event envelope (`type`, `client_msg_id`, `data`)
- [x] Add `client_msg_id` idempotency + `delivered` / `read` status updates
- [x] Handle token expiry on live connections with custom close code (`4001`)
- [ ] Add Redis Pub/Sub / NATS backplane for multi-instance deployments
- [ ] Add structured logs and WebSocket/DB metrics

---

## 6. Verification Plan

After implementing Phase 1 & 2, verify with:
1. **Race detector:** `go test -race ./...` (especially concurrent `Register`, `Unregister`, `SendToUser`, `SendToClient`, and `CloseAll`).
2. **Auth tests:**
   - Connecting with `?user_id=<other_user>` does not register under `<other_user>`.
   - Unauthenticated / expired token / disallowed `Origin` is rejected at handshake.
   - Browser `new WebSocket(...)` connects cleanly using the chosen ticket/cookie flow.
3. **Authorization tests:** Blocked users cannot send messages; errors go only to the sending tab/device.
4. **Offline sync test:** Send messages while receiver is offline, reconnect receiver, fetch history endpoint, confirm order and zero duplicates.
5. **Graceful shutdown test:** Send `SIGTERM` with active connections and verify close frames are sent and in-flight DB saves finish before exit.
6. **Multi-instance test (Phase 3):** Run two server instances pointing to the same MySQL and Redis; connect User A to Instance 1 and User B to Instance 2 and verify bidirectional delivery.
