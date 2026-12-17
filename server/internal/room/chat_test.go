package room

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type chatOut struct {
	recOut
	all []Envelope
}

func (o *chatOut) Broadcast(b []byte) {
	var env Envelope
	_ = json.Unmarshal(b, &env)
	o.all = append(o.all, env)
}

func chatRoom() (*Room, *chatOut) {
	r := New(context.Background(), Config{})
	out := &chatOut{}
	r.SetBroadcaster(out)
	r.st.Members = []Member{{ID: "h", Name: "Host", IsHost: true}, {ID: "g", Name: "Ani"}}
	return r, out
}

// say sends a message with the rate limit out of the way.
func say(r *Room, who, text string) error {
	delete(r.chatAt, who)
	b, _ := json.Marshal(map[string]string{"text": text})
	return send(r, who, "chat.send", string(b))
}

func TestChatSend(t *testing.T) {
	r, out := chatRoom()
	if err := say(r, "g", "  halo 👋 "); err != nil {
		t.Fatal(err)
	}
	m := r.chat[0]
	if m.Text != "halo 👋" || m.SenderName != "Ani" || m.SenderID != "g" || m.SenderHost {
		t.Fatalf("message = %+v", m)
	}
	if len(out.all) != 1 || out.all[0].Type != "chatMessage" {
		t.Fatalf("broadcast = %+v", out.all)
	}
	if say(r, "g", "   ") == nil || say(r, "g", strings.Repeat("a", chatTextMax+1)) == nil {
		t.Error("empty or oversized message accepted")
	}
	// the limit counts characters, not bytes
	if err := say(r, "g", strings.Repeat("é", chatTextMax)); err != nil {
		t.Error(err)
	}
	if len(r.auditLog) != 0 {
		t.Errorf("messages were audited: %+v", r.auditLog)
	}
}

func TestChatRateLimit(t *testing.T) {
	r, _ := chatRoom()
	if err := send(r, "g", "chat.send", `{"text":"a"}`); err != nil {
		t.Fatal(err)
	}
	if send(r, "g", "chat.send", `{"text":"b"}`) == nil {
		t.Error("second message inside the gap accepted")
	}
	r.chatAt["g"] = time.Now().Add(-chatGap)
	if err := send(r, "g", "chat.send", `{"text":"c"}`); err != nil {
		t.Error(err)
	}
}

func TestChatCap(t *testing.T) {
	r, _ := chatRoom()
	for i := range chatMax + 5 {
		if err := say(r, "g", strings.Repeat("x", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.chat) != chatMax || len(r.chat[0].Text) != 6 {
		t.Fatalf("len = %d, first = %d chars", len(r.chat), len(r.chat[0].Text))
	}
}

func TestChatLock(t *testing.T) {
	r, _ := chatRoom()
	if err := send(r, "h", "lock.set", `{"key":"chat","value":true}`); err != nil {
		t.Fatal(err)
	}
	if say(r, "g", "rahasia") == nil {
		t.Error("guest sent while locked")
	}
	if err := say(r, "h", "pengumuman"); err != nil {
		t.Error(err)
	}
	last := r.auditLog[len(r.auditLog)-1]
	if last.Action != "chat.send" || !last.Denied || last.Detail != "" {
		t.Errorf("denied entry = %+v", last)
	}
}

func TestChatModeration(t *testing.T) {
	r, out := chatRoom()
	for _, s := range []string{"rahasia satu", "rahasia dua"} {
		if err := say(r, "g", s); err != nil {
			t.Fatal(err)
		}
	}
	id := r.chat[0].ID
	if send(r, "g", "chat.delete", `{"id":"`+id+`"}`) == nil || send(r, "g", "chat.clear", "") == nil || len(r.chat) != 2 {
		t.Fatal("guest could moderate")
	}
	r.auditLog = nil
	if err := send(r, "h", "chat.delete", `{"id":"zz"}`); err != nil || len(r.auditLog) != 0 {
		t.Fatalf("unknown id: err=%v log=%+v", err, r.auditLog)
	}
	if err := send(r, "h", "chat.delete", `{"id":"`+id+`"}`); err != nil {
		t.Fatal(err)
	}
	if len(r.chat) != 1 || r.chat[0].Text != "rahasia dua" || out.all[len(out.all)-1].Type != "chatLog" {
		t.Fatalf("after delete: %+v", r.chat)
	}
	if err := send(r, "h", "chat.clear", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.chat) != 0 || string(out.all[len(out.all)-1].Payload) != "[]" {
		t.Fatalf("after clear: %+v", r.chat)
	}
	if len(r.auditLog) != 2 || r.auditLog[0].Detail != "Ani" || r.auditLog[1].Detail != "1 message" {
		t.Fatalf("audit = %+v", r.auditLog)
	}
	b, _ := json.Marshal(r.auditLog)
	if strings.Contains(string(b), "rahasia") {
		t.Error("message text reached the audit log")
	}
}
