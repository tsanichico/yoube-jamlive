package room

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// chatMax caps the history (oldest messages drop first).
	chatMax = 100
	// chatTextMax is the longest message, in runes.
	chatTextMax = 300
	// chatGap is the shortest time between two messages of one client.
	chatGap = 500 * time.Millisecond
)

// ChatMessage is one line of the room chat. The history lives in memory only:
// it is not part of State and is never written to disk.
type ChatMessage struct {
	ID         string `json:"id"`
	At         int64  `json:"at"` // unix ms
	SenderID   string `json:"senderId"`
	SenderName string `json:"senderName"`
	SenderHost bool   `json:"senderHost"`
	Text       string `json:"text"`
}

// postChat appends a message and sends it to everyone.
func (r *Room) postChat(from Member, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("message is empty")
	}
	if utf8.RuneCountInString(text) > chatTextMax {
		return fmt.Errorf("message is too long (max %d characters)", chatTextMax)
	}
	if time.Since(r.chatAt[from.ID]) < chatGap {
		return fmt.Errorf("too fast")
	}
	r.chatAt[from.ID] = time.Now()
	msg := ChatMessage{
		ID: newID(), At: nowMs(),
		SenderID: from.ID, SenderName: from.Name, SenderHost: from.IsHost,
		Text: text,
	}
	r.chat = append(r.chat, msg)
	if len(r.chat) > chatMax {
		r.chat = slices.Clone(r.chat[len(r.chat)-chatMax:])
	}
	r.out.Broadcast(Encode("chatMessage", msg))
	return nil
}

func (r *Room) chatIndex(id string) int {
	return slices.IndexFunc(r.chat, func(m ChatMessage) bool { return m.ID == id })
}

// deleteChat removes one message; an unknown id is a no-op.
func (r *Room) deleteChat(id string) {
	i := r.chatIndex(id)
	if i < 0 {
		return
	}
	r.chat = slices.Delete(r.chat, i, i+1)
	r.out.Broadcast(r.chatLog())
}

func (r *Room) clearChat() {
	r.chat = nil
	r.out.Broadcast(r.chatLog())
}

// chatLog encodes the whole history, which replaces the client's copy.
func (r *Room) chatLog() []byte {
	log := r.chat
	if log == nil {
		log = []ChatMessage{}
	}
	return Encode("chatLog", log)
}
