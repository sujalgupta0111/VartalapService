# Frontend WebSocket Integration Guide (1-to-1 Chat)

This guide explains how the frontend connects two users to `NewVartalapService`, sends and receives messages, handles delivery/read receipts, syncs missed messages, and recovers from disconnects or expired tokens.

---

## 1. End-to-End Flow Between Two Users

```mermaid
sequenceDiagram
    participant A as User A (Browser)
    participant S as VartalapService
    participant B as User B (Browser)

    Note over A,B: Prerequisite: A and B exist in each other's contacts (not blocked)

    A->>S: POST /api/ws/ticket (Authorization: Bearer <tokenA>)
    S-->>A: 200 { data: { ticket, expiresAt } }
    A->>S: WS wss://host/ws?ticket=<ticketA>
    S-->>A: 101 Switching Protocols

    B->>S: POST /api/ws/ticket (Authorization: Bearer <tokenB>)
    S-->>B: 200 { data: { ticket, expiresAt } }
    B->>S: WS wss://host/ws?ticket=<ticketB>
    S-->>B: 101 Switching Protocols

    A->>S: WS { type: "message.send", client_msg_id: "c1", data: { receiver_id: "B", content: "Hi!" } }
    S-->>B: WS { type: "message.new", client_msg_id: "c1", data: { id: 101, status: "sent", ... } }
    S-->>A: WS { type: "message.new", client_msg_id: "c1", data: { id: 101, status: "sent", ... } }

    B->>S: WS { type: "message.delivered", data: { message_id: 101 } }
    S-->>A: WS { type: "message.status", data: { message_id: 101, status: "delivered" } }

    Note over B: User B opens the chat thread with User A
    B->>S: WS { type: "message.read", data: { message_id: 101 } }
    S-->>A: WS { type: "message.status", data: { message_id: 101, status: "read" } }
```

---

## 2. Prerequisite: Contacts & Origin

Before two users can exchange messages:
1. Both users must have a contact record (not blocked). Create mutual contacts via `POST /savecontacts` (and optionally call `POST /api/contacts/:contactId/start-talking` to mark the conversation started).
2. The browser's `Origin` header must be in the backend's `frontendurl` allowlist (defaults in local dev: `http://localhost:3000`, `http://localhost:5173`). Disallowed origins are rejected with `403 Forbidden`.
3. Never send `user_id` as a WebSocket query param—the backend ignores it and derives the user strictly from the authenticated ticket/token.

---

## 3. Step 1 — Request a WebSocket Ticket

Standard browser `new WebSocket(url)` cannot send `Authorization` headers, so request a short-lived, single-use ticket first.

- **Endpoint:** `POST /api/ws/ticket`
- **Headers:** `Authorization: Bearer <accessToken>`
- **Response (`200 OK`):**
```json
{
  "success": true,
  "message": "WebSocket ticket issued",
  "data": {
    "ticket": "a3f9...64-char-hex...",
    "expiresAt": "2027-01-02T17:04:30Z"
  }
}
```
- **Rules:**
  - Each ticket is valid for **30 seconds** and can be used **once**.
  - Request a fresh ticket on every connect or reconnect attempt.
  - *(Non-browser clients such as mobile apps or Postman can skip the ticket endpoint and connect directly to `/ws` with `Authorization: Bearer <accessToken>`.)*

---

## 4. Step 2 — Open the WebSocket Connection

- **Local:** `ws://localhost:<port>/ws?ticket=<ticket>`
- **Production:** `wss://<your-domain>/ws?ticket=<ticket>`

### Keepalive & Close Codes
- The server sends WebSocket **Ping** frames every `54s` and closes idle connections after `60s` without a Pong. Browsers reply with Pong automatically—no frontend heartbeat code is required.
- **`4001` (`access token expired`):** Refresh your JWT access token, call `POST /api/ws/ticket` again, and reconnect.
- **`1001` (`Going Away`) / abnormal close (`1006`):** Reconnect with exponential backoff (e.g., `1s`, `2s`, `4s`, capped at `30s`, with jitter).

---

## 5. Step 3 — WebSocket Message Contract

Every frame sent or received is a JSON object wrapped in a typed envelope:

```ts
type WSEvent<T = unknown> = {
  type: string;
  client_msg_id?: string;
  data?: T;
};
```

### A. Client → Server Events

#### 1. Send a message (`message.send`)
```json
{
  "type": "message.send",
  "client_msg_id": "550e8400-e29b-41d4-a716-446655440000",
  "data": {
    "receiver_id": "user-b-id",
    "content": "Hello!"
  }
}
```
- `client_msg_id` *(strongly recommended)*: Client-generated UUID (`<= 64` chars). Used for:
  - Replacing optimistic UI messages with the persisted server message.
  - Safe retries after network drops—the server deduplicates `(sender_id, client_msg_id)` and echoes back the existing `message.new` **only** to the retrying tab without creating a duplicate or re-notifying the receiver.
- `content`: Non-empty after trimming, maximum **4,000 characters**.
- Max raw frame size: **512 KB**.
- Rate limit: **15 messages/sec** sustained (**burst 30**) per connection.

#### 2. Acknowledge delivery (`message.delivered`)
Send immediately when the receiver's client receives a `message.new` event where `sender_id !== currentUserId`:
```json
{
  "type": "message.delivered",
  "data": {
    "message_id": 101
  }
}
```

#### 3. Acknowledge read (`message.read`)
Send when the receiver is viewing the active conversation containing the message (or opens the thread):
```json
{
  "type": "message.read",
  "data": {
    "message_id": 101
  }
}
```
> **Note:** Only the message's `receiver_id` can mark it `delivered` or `read`. Status only moves forward (`sent` → `delivered` → `read`); duplicate or downgrade acks are safely ignored.

---

### B. Server → Client Events

#### 1. New message (`message.new`)
Delivered to **all online devices** of the receiver and synced to **all online devices** of the sender (not duplicated for self-messages).
```json
{
  "type": "message.new",
  "client_msg_id": "550e8400-e29b-41d4-a716-446655440000",
  "data": {
    "id": 101,
    "conversation_id": "user-a-id:user-b-id",
    "client_msg_id": "550e8400-e29b-41d4-a716-446655440000",
    "sender_id": "user-a-id",
    "receiver_id": "user-b-id",
    "content": "Hello!",
    "status": "sent",
    "created_at": "2027-01-02T17:04:31Z"
  }
}
```
> Use `client_msg_id` (if sent by this tab) or `id` to avoid showing duplicates when syncing across tabs or retrying.

#### 2. Status update (`message.status`)
Sent to all online devices of the original sender when the receiver marks a message `delivered` or `read`.
```json
{
  "type": "message.status",
  "data": {
    "message_id": 101,
    "conversation_id": "user-a-id:user-b-id",
    "status": "read"
  }
}
```

#### 3. Error (`error`)
Sent **only** to the specific WebSocket tab/device that caused the error.
```json
{
  "type": "error",
  "data": {
    "message": "messaging is blocked between these users"
  }
}
```

Common `error` messages:
| Message | Cause |
| :--- | :--- |
| `invalid JSON format` | Frame is not valid JSON |
| `unsupported event type` | Unknown `type` field |
| `receiver_id and content are required` | Blank receiver or content |
| `message exceeds maximum allowed length` | `content` > 4,000 characters |
| `client_msg_id must be 64 characters or fewer` | `client_msg_id` > 64 bytes |
| `you can only message users in your contacts` | No contact record between the two users |
| `messaging is blocked between these users` | One user blocked the other |
| `rate limit exceeded, please slow down` | Sent > 15 msgs/s (burst 30) |
| `server busy, please retry your message` | Server incoming queue for this socket is full |

---

## 6. Step 4 — Load History & Sync Offline Messages

When a user opens a chat thread or reconnects after being offline, fetch persisted messages over REST.

- **Endpoint:** `GET /api/messages/:peerUserId`
- **Headers:** `Authorization: Bearer <accessToken>`
- **Query Params (optional):**
  - `limit`: Number of messages to fetch (default `50`, max `100`).
  - `beforeId`: Cursor for loading older messages (pass `data.nextBefore` from the previous response).
- **Response (`200 OK`):**
```json
{
  "success": true,
  "message": "Message history fetched successfully",
  "data": {
    "messages": [
      {
        "id": 99,
        "conversation_id": "user-a-id:user-b-id",
        "client_msg_id": "...",
        "sender_id": "user-a-id",
        "receiver_id": "user-b-id",
        "content": "Earlier message",
        "status": "read",
        "created_at": "2027-01-02T16:50:00Z"
      },
      {
        "id": 100,
        "conversation_id": "user-a-id:user-b-id",
        "sender_id": "user-b-id",
        "receiver_id": "user-a-id",
        "content": "Latest message",
        "status": "sent",
        "created_at": "2027-01-02T16:55:00Z"
      }
    ],
    "hasMore": true,
    "nextBefore": 99
  }
}
```
- `messages` are returned **oldest → newest**, ready to render directly.
- After loading history for an open thread, send `message.read` for any incoming messages where `receiver_id === currentUserId` and `status !== "read"`.

---

## 7. Ready-to-Use TypeScript Client Example

```ts
export interface MessageDTO {
  id: number;
  conversation_id: string;
  client_msg_id?: string;
  sender_id: string;
  receiver_id: string;
  content: string;
  status: "sent" | "delivered" | "read";
  created_at: string;
}

export interface StatusEventDTO {
  message_id: number;
  conversation_id: string;
  status: "delivered" | "read";
}

interface ChatSocketOptions {
  apiBaseUrl: string; // e.g. "http://localhost:8080"
  wsBaseUrl: string;  // e.g. "ws://localhost:8080"
  currentUserId: string;
  getAccessToken: () => Promise<string>;
  refreshAccessToken: () => Promise<string>;
  isThreadOpen: (peerUserId: string) => boolean;
  onMessage: (msg: MessageDTO) => void;
  onStatus: (status: StatusEventDTO) => void;
  onError: (message: string) => void;
  onReconnect?: () => void;
}

export class ChatSocket {
  private ws: WebSocket | null = null;
  private closedByUser = false;
  private retryAttempt = 0;
  private retryTimer: number | null = null;
  private hasConnectedOnce = false;

  constructor(private readonly opts: ChatSocketOptions) {}

  async connect(): Promise<void> {
    this.closedByUser = false;
    const token = await this.opts.getAccessToken();

    const ticketRes = await fetch(`${this.opts.apiBaseUrl}/api/ws/ticket`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!ticketRes.ok) {
      throw new Error(`Failed to fetch WS ticket (${ticketRes.status})`);
    }
    const { data } = await ticketRes.json();

    const ws = new WebSocket(`${this.opts.wsBaseUrl}/ws?ticket=${encodeURIComponent(data.ticket)}`);
    this.ws = ws;

    ws.onopen = () => {
      this.retryAttempt = 0;
      if (this.hasConnectedOnce) {
        this.opts.onReconnect?.(); // Refetch active thread history to catch missed messages
      }
      this.hasConnectedOnce = true;
    };

    ws.onmessage = (event) => {
      const envelope = JSON.parse(event.data);
      switch (envelope.type) {
        case "message.new": {
          const msg = envelope.data as MessageDTO;
          this.opts.onMessage(msg);
          if (msg.receiver_id === this.opts.currentUserId) {
            this.markDelivered(msg.id);
            if (this.opts.isThreadOpen(msg.sender_id)) {
              this.markRead(msg.id);
            }
          }
          break;
        }
        case "message.status":
          this.opts.onStatus(envelope.data as StatusEventDTO);
          break;
        case "error":
          this.opts.onError(envelope.data?.message ?? "WebSocket error");
          break;
      }
    };

    ws.onclose = async (event) => {
      this.ws = null;
      if (this.closedByUser) return;

      if (event.code === 4001) {
        // Access token expired: refresh before requesting a new ticket.
        await this.opts.refreshAccessToken();
      }
      this.scheduleReconnect();
    };
  }

  sendMessage(receiverId: string, content: string, clientMsgId = crypto.randomUUID()): string {
    this.send({
      type: "message.send",
      client_msg_id: clientMsgId,
      data: { receiver_id: receiverId, content },
    });
    return clientMsgId;
  }

  markDelivered(messageId: number): void {
    this.send({ type: "message.delivered", data: { message_id: messageId } });
  }

  markRead(messageId: number): void {
    this.send({ type: "message.read", data: { message_id: messageId } });
  }

  disconnect(): void {
    this.closedByUser = true;
    if (this.retryTimer !== null) {
      window.clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
    this.ws?.close(1000, "client closing");
  }

  private send(payload: unknown): void {
    if (this.ws?.readyState !== WebSocket.OPEN) {
      throw new Error("WebSocket is not connected");
    }
    this.ws.send(JSON.stringify(payload));
  }

  private scheduleReconnect(): void {
    const baseDelay = Math.min(1000 * 2 ** this.retryAttempt, 30000);
    const jitter = Math.random() * 500;
    this.retryAttempt++;
    this.retryTimer = window.setTimeout(() => {
      this.connect().catch(() => this.scheduleReconnect());
    }, baseDelay + jitter);
  }
}

export async function fetchMessageHistory(
  apiBaseUrl: string,
  accessToken: string,
  peerUserId: string,
  beforeId?: number,
  limit = 50,
): Promise<{ messages: MessageDTO[]; hasMore: boolean; nextBefore?: number }> {
  const params = new URLSearchParams({ limit: String(limit) });
  if (beforeId) params.set("beforeId", String(beforeId));

  const res = await fetch(
    `${apiBaseUrl}/api/messages/${encodeURIComponent(peerUserId)}?${params.toString()}`,
    { headers: { Authorization: `Bearer ${accessToken}` } },
  );
  if (!res.ok) {
    throw new Error(`Failed to fetch message history (${res.status})`);
  }
  const body = await res.json();
  return body.data;
}
```

---

## 8. Quick UI Checklist for Frontend

- [ ] Show optimistic message with local `client_msg_id` (`pending` spinner), then replace it when `message.new` returns with matching `client_msg_id`.
- [ ] Deduplicate incoming messages by `id` (and `client_msg_id` while optimistic).
- [ ] Render checkmarks from `status`: `sent` (1 check), `delivered` (2 gray checks), `read` (2 blue/colored checks).
- [ ] On `message.status`, only upgrade the UI status forward (`sent` → `delivered` → `read`).
- [ ] On reconnect (`onReconnect`) and when opening a thread, call `GET /api/messages/:peerUserId` to catch up on missed messages and send `message.read` for unread incoming messages.
- [ ] Never pass `user_id` or long-lived JWTs in the `/ws` query string.
- [ ] Handle close code `4001` by refreshing the access token before reconnecting.
