package radio

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/anarhehest/random-radio/internal/fetcher"
)

const historyLimit = 5

type Track struct {
	ID              string
	Title           string
	Artists         []string
	CoverURI        *string
	BitrateKbps     int
	Codec           string
	DurationSeconds float64
	Audio           []byte
}

type HistoryEntry struct {
	TrackID  string   `json:"track_id"`
	Title    string   `json:"title"`
	Artists  []string `json:"artists"`
	CoverURI *string  `json:"cover_uri"`
}

type TrackPayload struct {
	SessionID       string         `json:"session_id"`
	TrackID         string         `json:"track_id"`
	Title           string         `json:"title"`
	Artists         []string       `json:"artists"`
	CoverURI        *string        `json:"cover_uri"`
	DurationSeconds float64        `json:"duration_seconds"`
	ElapsedSeconds  float64        `json:"elapsed_seconds"`
	Listeners       int            `json:"listeners"`
	History         []HistoryEntry `json:"history"`
}

type Snapshot struct {
	SessionID   string
	Track       *Track
	StartOffset int
}

type State struct {
	mu            sync.RWMutex
	current       *Track
	sessionID     string
	startedAt     time.Time
	activeStreams map[string]int64
	history       []HistoryEntry
	changed       chan struct{}
	fetcher       *fetcher.Client
}

func NewState(f *fetcher.Client) *State {
	return &State{
		activeStreams: make(map[string]int64),
		history:       make([]HistoryEntry, 0, historyLimit),
		changed:       make(chan struct{}),
		fetcher:       f,
	}
}

func (s *State) notifyChangedLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *State) ChangedChan() <-chan struct{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.changed
}

func (s *State) RegisterListener(clientKey string, connToken int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, exists := s.activeStreams[clientKey]
	s.activeStreams[clientKey] = connToken
	if !exists {
		s.notifyChangedLocked()
	}
}

func (s *State) UnregisterListener(clientKey string, connToken int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.activeStreams[clientKey] == connToken {
		delete(s.activeStreams, clientKey)
		s.notifyChangedLocked()
	}
}

func (s *State) elapsedLocked() float64 {
	if s.current == nil {
		return 0
	}
	el := time.Since(s.startedAt).Seconds()
	if el < 0 {
		return 0
	}
	return el
}

func (s *State) Payload() (*TrackPayload, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.current == nil {
		return nil, false
	}

	histCopy := make([]HistoryEntry, len(s.history))
	for i, entry := range s.history {
		histCopy[len(s.history)-1-i] = entry
	}

	return &TrackPayload{
		SessionID:       s.sessionID,
		TrackID:         s.current.ID,
		Title:           s.current.Title,
		Artists:         s.current.Artists,
		CoverURI:        s.current.CoverURI,
		DurationSeconds: s.current.DurationSeconds,
		ElapsedSeconds:  s.elapsedLocked(),
		Listeners:       len(s.activeStreams),
		History:         histCopy,
	}, true
}

func (s *State) CurrentSnapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.current == nil {
		return Snapshot{}
	}

	elapsed := s.elapsedLocked()
	offset := 0
	if s.current.DurationSeconds > 0 && elapsed > 0 {
		ratio := elapsed / s.current.DurationSeconds
		if ratio >= 1.0 {
			offset = len(s.current.Audio)
		} else {
			offset = int(float64(len(s.current.Audio)) * ratio)
		}
	}

	return Snapshot{
		SessionID:   s.sessionID,
		Track:       s.current,
		StartOffset: offset,
	}
}

func (s *State) RunLoop(ctx context.Context) {
	var prefetched *Track

	for {
		if ctx.Err() != nil {
			return
		}

		var track *Track
		if prefetched != nil {
			track = prefetched
			prefetched = nil
		} else {
			var err error
			track, err = s.fetchNextTrack(ctx)
			if err != nil {
				slog.Error("failed to fetch radio track, retrying in 3s", "error", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
					continue
				}
			}
		}

		s.mu.Lock()
		if s.current != nil {
			entry := HistoryEntry{
				TrackID:  s.current.ID,
				Title:    s.current.Title,
				Artists:  s.current.Artists,
				CoverURI: s.current.CoverURI,
			}
			s.history = append(s.history, entry)
			if len(s.history) > historyLimit {
				s.history = s.history[len(s.history)-historyLimit:]
			}
		}

		s.current = track
		s.sessionID = fmt.Sprintf("%d", time.Now().UnixNano())
		s.startedAt = time.Now()
		s.notifyChangedLocked()
		s.mu.Unlock()

		slog.Info("now playing", "title", track.Title, "artists", track.Artists, "duration_s", track.DurationSeconds)

		nextCh := make(chan *Track, 1)
		go func() {
			t, err := s.fetchNextTrack(ctx)
			if err != nil {
				slog.Warn("prefetch failed", "error", err)
				nextCh <- nil
				return
			}
			nextCh <- t
		}()

		waitDur := time.Duration(track.DurationSeconds * float64(time.Second))
		waitDur += 250 * time.Millisecond

		select {
		case <-ctx.Done():
			return
		case <-time.After(waitDur):
		}

		select {
		case prefetched = <-nextCh:
		default:
		}
	}
}

func (s *State) fetchNextTrack(ctx context.Context) (*Track, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	meta, err := s.fetcher.GetRandomTrack(fetchCtx)
	if err != nil {
		return nil, err
	}
	if meta.FilePath == "" {
		return nil, fmt.Errorf("empty file_path returned")
	}
	defer os.Remove(meta.FilePath)

	audioBytes, err := os.ReadFile(meta.FilePath)
	if err != nil {
		return nil, fmt.Errorf("read audio file: %w", err)
	}

	return &Track{
		ID:              meta.ID,
		Title:           meta.Title,
		Artists:         meta.Artists,
		CoverURI:        meta.CoverURI,
		BitrateKbps:     meta.BitrateKbps,
		Codec:           meta.Codec,
		DurationSeconds: float64(meta.DurationMs) / 1000.0,
		Audio:           audioBytes,
	}, nil
}
