package service

import (
	"VartalapService/internal/constants"
	"VartalapService/internal/dtos/request"
	"VartalapService/internal/model"
	"VartalapService/internal/modules/chat/repository"
	"VartalapService/internal/modules/chat/ws"
	"context"
	"encoding/json"
	"testing"
	"time"
)

type fakeMessageRepo struct {
	messages []model.Message
	nextID   uint
}

func (f *fakeMessageRepo) Save(_ context.Context, msg *model.Message) error {
	if msg.ClientMsgID != nil {
		for _, existing := range f.messages {
			if existing.SenderID == msg.SenderID && existing.ClientMsgID != nil && *existing.ClientMsgID == *msg.ClientMsgID {
				return repository.ErrDuplicateEntry
			}
		}
	}
	f.nextID++
	msg.ID = f.nextID
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now()
	}
	f.messages = append(f.messages, *msg)
	return nil
}

func (f *fakeMessageRepo) GetBySenderAndClientMsgID(_ context.Context, senderID string, clientMsgID string) (*model.Message, error) {
	for i := range f.messages {
		m := &f.messages[i]
		if m.SenderID == senderID && m.ClientMsgID != nil && *m.ClientMsgID == clientMsgID {
			copy := *m
			return &copy, nil
		}
	}
	return nil, nil
}

func (f *fakeMessageRepo) GetConversationMessages(_ context.Context, conversationID string, beforeID uint, limit int) ([]model.Message, error) {
	out := make([]model.Message, 0)
	for i := len(f.messages) - 1; i >= 0; i-- {
		m := f.messages[i]
		if m.ConversationID != conversationID {
			continue
		}
		if beforeID > 0 && m.ID >= beforeID {
			continue
		}
		out = append(out, m)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeMessageRepo) UpdateStatusForReceiver(_ context.Context, messageID uint, receiverID string, newStatus string) (*model.Message, bool, error) {
	rank := func(s string) int {
		switch s {
		case constants.MessageStatusSent:
			return 1
		case constants.MessageStatusDelivered:
			return 2
		case constants.MessageStatusRead:
			return 3
		default:
			return 0
		}
	}
	for i := range f.messages {
		m := &f.messages[i]
		if m.ID == messageID && m.ReceiverID == receiverID {
			if rank(newStatus) <= rank(m.Status) {
				copy := *m
				return &copy, false, nil
			}
			m.Status = newStatus
			copy := *m
			return &copy, true, nil
		}
	}
	return nil, false, nil
}

func drainEvent(t *testing.T, ch chan []byte) request.WSEvent {
	t.Helper()
	select {
	case raw := <-ch:
		var ev request.WSEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatalf("failed to unmarshal event: %v", err)
		}
		return ev
	default:
		t.Fatalf("expected event on channel, got none")
		return request.WSEvent{}
	}
}

func mustMarshalEvent(t *testing.T, eventType string, clientMsgID string, data any) []byte {
	t.Helper()
	rawData, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("failed to marshal data: %v", err)
	}
	raw, err := json.Marshal(request.WSEvent{
		Type:        eventType,
		ClientMsgID: clientMsgID,
		Data:        rawData,
	})
	if err != nil {
		t.Fatalf("failed to marshal event: %v", err)
	}
	return raw
}

func TestMessageServiceHandleIncomingMessage(t *testing.T) {
	t.Run("routes errors only to the originating client", func(t *testing.T) {
		hub := ws.NewHub()
		svc := NewMessageService(&MessageServiceDependencies{
			MessageRepo:       &fakeMessageRepo{},
			ContactRepository: &fakeContactRepo{},
			Hub:               hub,
		})

		alicePhone := ws.NewClient("alice", nil, hub, time.Time{}, nil)
		aliceLaptop := ws.NewClient("alice", nil, hub, time.Time{}, nil)
		hub.Register(alicePhone)
		hub.Register(aliceLaptop)

		svc.HandleIncomingMessage(alicePhone, []byte("{bad-json"))

		ev := drainEvent(t, alicePhone.Send)
		if ev.Type != constants.WSEventError {
			t.Fatalf("expected error event on originating client, got %q", ev.Type)
		}
		if len(aliceLaptop.Send) != 0 {
			t.Fatalf("expected no error broadcast to alice's other device")
		}
	})

	t.Run("rejects messages between non-contacts and blocked users", func(t *testing.T) {
		hub := ws.NewHub()
		contactRepo := &fakeContactRepo{
			contacts: []model.Contact{
				{ID: 1, UserID: "alice", ContactUserID: "bob", IsBlocked: true},
				{ID: 2, UserID: "bob", ContactUserID: "alice", IsBlocked: false},
			},
		}
		msgRepo := &fakeMessageRepo{}
		svc := NewMessageService(&MessageServiceDependencies{
			MessageRepo:       msgRepo,
			ContactRepository: contactRepo,
			Hub:               hub,
		})

		alice := ws.NewClient("alice", nil, hub, time.Time{}, nil)
		hub.Register(alice)

		// Non-contact
		svc.HandleIncomingMessage(alice, mustMarshalEvent(t, constants.WSEventMessageSend, "", request.IncomingMessageDTO{
			ReceiverID: "stranger",
			Content:    "hi",
		}))
		if ev := drainEvent(t, alice.Send); ev.Type != constants.WSEventError {
			t.Fatalf("expected error for non-contact, got %q", ev.Type)
		}

		// Blocked contact
		svc.HandleIncomingMessage(alice, mustMarshalEvent(t, constants.WSEventMessageSend, "", request.IncomingMessageDTO{
			ReceiverID: "bob",
			Content:    "hi",
		}))
		if ev := drainEvent(t, alice.Send); ev.Type != constants.WSEventError {
			t.Fatalf("expected error for blocked contact, got %q", ev.Type)
		}

		if len(msgRepo.messages) != 0 {
			t.Fatalf("expected 0 persisted messages, got %d", len(msgRepo.messages))
		}
	})

	t.Run("delivers messages, deduplicates client_msg_id, and handles delivered/read receipts", func(t *testing.T) {
		hub := ws.NewHub()
		contactRepo := &fakeContactRepo{
			contacts: []model.Contact{
				{ID: 1, UserID: "alice", ContactUserID: "bob"},
				{ID: 2, UserID: "bob", ContactUserID: "alice"},
			},
		}
		msgRepo := &fakeMessageRepo{}
		svc := NewMessageService(&MessageServiceDependencies{
			MessageRepo:       msgRepo,
			ContactRepository: contactRepo,
			Hub:               hub,
		})

		alice := ws.NewClient("alice", nil, hub, time.Time{}, nil)
		aliceTab := ws.NewClient("alice", nil, hub, time.Time{}, nil)
		bob := ws.NewClient("bob", nil, hub, time.Time{}, nil)
		hub.Register(alice)
		hub.Register(aliceTab)
		hub.Register(bob)

		payload := mustMarshalEvent(t, constants.WSEventMessageSend, "cid-1", request.IncomingMessageDTO{
			ReceiverID: "bob",
			Content:    "hello bob",
		})
		svc.HandleIncomingMessage(alice, payload)

		bobEv := drainEvent(t, bob.Send)
		aliceEv := drainEvent(t, alice.Send)
		aliceTabEv := drainEvent(t, aliceTab.Send)
		if bobEv.Type != constants.WSEventMessageNew || aliceEv.Type != constants.WSEventMessageNew || aliceTabEv.Type != constants.WSEventMessageNew {
			t.Fatalf("expected message.new on bob and both alice devices")
		}

		// Retry with same client_msg_id must not create a duplicate record.
		svc.HandleIncomingMessage(alice, payload)
		if len(msgRepo.messages) != 1 {
			t.Fatalf("expected 1 message after retry, got %d", len(msgRepo.messages))
		}
		retryEv := drainEvent(t, alice.Send)
		if retryEv.ClientMsgID != "cid-1" {
			t.Fatalf("expected retry response with client_msg_id=cid-1, got %q", retryEv.ClientMsgID)
		}
		if len(bob.Send) != 0 {
			t.Fatalf("expected no duplicate delivery to bob on retry")
		}

		// Sender cannot mark their own sent message as read.
		svc.HandleIncomingMessage(alice, mustMarshalEvent(t, constants.WSEventMessageRead, "", request.MessageStatusUpdateDTO{
			MessageID: 1,
		}))
		if msgRepo.messages[0].Status != constants.MessageStatusSent {
			t.Fatalf("expected sender read ack ignored, got status %q", msgRepo.messages[0].Status)
		}

		// Receiver marks delivered then read.
		svc.HandleIncomingMessage(bob, mustMarshalEvent(t, constants.WSEventMessageDelivered, "", request.MessageStatusUpdateDTO{
			MessageID: 1,
		}))
		statusEv := drainEvent(t, alice.Send)
		if statusEv.Type != constants.WSEventMessageStatus {
			t.Fatalf("expected message.status event, got %q", statusEv.Type)
		}
		_ = drainEvent(t, aliceTab.Send)

		svc.HandleIncomingMessage(bob, mustMarshalEvent(t, constants.WSEventMessageRead, "", request.MessageStatusUpdateDTO{
			MessageID: 1,
		}))
		_ = drainEvent(t, alice.Send)
		_ = drainEvent(t, aliceTab.Send)

		// Downgrade from read -> delivered must be ignored.
		svc.HandleIncomingMessage(bob, mustMarshalEvent(t, constants.WSEventMessageDelivered, "", request.MessageStatusUpdateDTO{
			MessageID: 1,
		}))
		if msgRepo.messages[0].Status != constants.MessageStatusRead {
			t.Fatalf("expected status to remain read, got %q", msgRepo.messages[0].Status)
		}
		if len(alice.Send) != 0 {
			t.Fatalf("expected no status event for ignored downgrade")
		}
	})
}

func TestMessageServiceGetConversationHistory(t *testing.T) {
	convID := model.BuildConversationID("alice", "bob")
	repo := &fakeMessageRepo{
		messages: []model.Message{
			{ID: 1, ConversationID: convID, SenderID: "alice", ReceiverID: "bob", Content: "m1"},
			{ID: 2, ConversationID: convID, SenderID: "bob", ReceiverID: "alice", Content: "m2"},
			{ID: 3, ConversationID: convID, SenderID: "alice", ReceiverID: "bob", Content: "m3"},
			{ID: 4, ConversationID: model.BuildConversationID("alice", "carol"), SenderID: "alice", ReceiverID: "carol", Content: "other"},
		},
		nextID: 4,
	}

	svc := NewMessageService(&MessageServiceDependencies{MessageRepo: repo})

	page1, err := svc.GetConversationHistory(context.Background(), "alice", "bob", 0, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !page1.HasMore || page1.NextBefore != 2 {
		t.Fatalf("unexpected pagination metadata: %+v", page1)
	}
	if len(page1.Messages) != 2 || page1.Messages[0].Content != "m2" || page1.Messages[1].Content != "m3" {
		t.Fatalf("expected oldest-to-newest [m2, m3], got %+v", page1.Messages)
	}

	page2, err := svc.GetConversationHistory(context.Background(), "bob", "alice", page1.NextBefore, 2)
	if err != nil {
		t.Fatalf("unexpected error on page 2: %v", err)
	}
	if page2.HasMore || len(page2.Messages) != 1 || page2.Messages[0].Content != "m1" {
		t.Fatalf("expected final page [m1], got %+v", page2)
	}
}
