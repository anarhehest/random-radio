package radio

import (
	"testing"
	"time"
)

func TestState_ListenersAndTokens(t *testing.T) {
	s := NewState(nil)

	ch1 := s.ChangedChan()
	s.RegisterListener("client-a", 100)

	select {
	case <-ch1:
	default:
		t.Fatal("expected ChangedChan to close on new listener")
	}

	s.RegisterListener("client-a", 200)

	s.mu.RLock()
	count := len(s.activeStreams)
	s.mu.RUnlock()
	if count != 1 {
		t.Fatalf("expected 1 active listener, got %d", count)
	}

	s.UnregisterListener("client-a", 100)

	s.mu.RLock()
	count = len(s.activeStreams)
	s.mu.RUnlock()
	if count != 1 {
		t.Fatalf("stale token should not unregister newer connection, got count=%d", count)
	}

	s.UnregisterListener("client-a", 200)

	s.mu.RLock()
	count = len(s.activeStreams)
	s.mu.RUnlock()
	if count != 0 {
		t.Fatalf("expected 0 active listeners, got %d", count)
	}
}

func TestState_HistoryOrderAndLimit(t *testing.T) {
	s := NewState(nil)

	for i := 1; i <= 7; i++ {
		s.mu.Lock()
		if s.current != nil {
			s.history = append(s.history, HistoryEntry{
				TrackID: s.current.ID,
				Title:   s.current.Title,
			})
			if len(s.history) > historyLimit {
				s.history = s.history[len(s.history)-historyLimit:]
			}
		}
		s.current = &Track{
			ID:              string(rune('0' + i)),
			Title:           "Track " + string(rune('0'+i)),
			DurationSeconds: 180,
		}
		s.startedAt = time.Now()
		s.sessionID = "sess"
		s.mu.Unlock()
	}

	payload, ok := s.Payload()
	if !ok {
		t.Fatal("expected valid payload")
	}

	if payload.Title != "Track 7" {
		t.Errorf("current track = %q, want Track 7", payload.Title)
	}

	if len(payload.History) != historyLimit {
		t.Fatalf("history len = %d, want %d", len(payload.History), historyLimit)
	}

	wantTitles := []string{"Track 6", "Track 5", "Track 4", "Track 3", "Track 2"}
	for i, want := range wantTitles {
		if payload.History[i].Title != want {
			t.Errorf("history[%d] = %q, want %q", i, payload.History[i].Title, want)
		}
	}
}
