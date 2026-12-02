package radio

import (
	"sync"
	"time"
)

const reactionCooldown = 400 * time.Millisecond

var AllowedReactions = map[string]bool{
	"❤️": true,
	"🔥":  true,
	"💃":  true,
	"🤯":  true,
	"🗿":  true,
}

type ReactionEvent struct {
	ID    int64  `json:"id"`
	Emoji string `json:"emoji"`
}

type ReactionHub struct {
	mu          sync.Mutex
	subscribers map[chan ReactionEvent]struct{}
	lastSent    map[string]time.Time
	seq         int64
}

func NewReactionHub() *ReactionHub {
	return &ReactionHub{
		subscribers: make(map[chan ReactionEvent]struct{}),
		lastSent:    make(map[string]time.Time),
	}
}

func (h *ReactionHub) Subscribe() (<-chan ReactionEvent, func()) {
	ch := make(chan ReactionEvent, 16)
	h.mu.Lock()
	h.subscribers[ch] = struct{}{}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		if _, ok := h.subscribers[ch]; ok {
			delete(h.subscribers, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
	return ch, unsubscribe
}

func (h *ReactionHub) Publish(clientKey, emoji string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now()
	if clientKey != "" {
		if last, ok := h.lastSent[clientKey]; ok && now.Sub(last) < reactionCooldown {
			return false
		}
		h.lastSent[clientKey] = now

		if len(h.lastSent) > 500 {
			for k, t := range h.lastSent {
				if now.Sub(t) > 10*time.Second {
					delete(h.lastSent, k)
				}
			}
		}
	}

	h.seq++
	ev := ReactionEvent{
		ID:    h.seq,
		Emoji: emoji,
	}

	for ch := range h.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
	return true
}
