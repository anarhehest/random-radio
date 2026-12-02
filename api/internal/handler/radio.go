package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/anarhehest/random-radio/internal/radio"
)

const (
	chunkSize       = 16 * 1024
	framesPerBatch  = 10
	preRollDuration = 2500 * time.Millisecond
)

type RadioHandler struct {
	state     *radio.State
	reactions *radio.ReactionHub
}

func NewRadioHandler(state *radio.State, reactions *radio.ReactionHub) *RadioHandler {
	return &RadioHandler{state: state, reactions: reactions}
}

func (h *RadioHandler) GetNowPlaying(w http.ResponseWriter, r *http.Request) {
	payload, ok := h.state.Payload()
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "radio warming up",
		})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (h *RadioHandler) Events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ctx := r.Context()

	reactionCh, unsubReactions := h.reactions.Subscribe()
	defer unsubReactions()

	sendPayload := func() bool {
		payload, exists := h.state.Payload()
		if !exists {
			return true
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !sendPayload() {
		return
	}

	for {
		changedCh := h.state.ChangedChan()
		select {
		case <-ctx.Done():
			return
		case <-changedCh:
			if !sendPayload() {
				return
			}
		case ev, ok := <-reactionCh:
			if !ok {
				return
			}
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: reaction\ndata: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		case <-time.After(15 * time.Second):
			if _, err := fmt.Fprintf(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (h *RadioHandler) streamRawFallback(
	ctx context.Context,
	w http.ResponseWriter,
	flusher http.Flusher,
	snap radio.Snapshot,
	isFirstTrack bool,
) bool {
	audio := snap.Track.Audio
	duration := snap.Track.DurationSeconds
	if len(audio) == 0 || duration <= 0 {
		return true
	}

	rate := float64(len(audio)) / duration
	offset := 0

	if isFirstTrack {
		elapsed := time.Since(snap.StartedAt) - preRollDuration
		if elapsed > 0 {
			offset = int(elapsed.Seconds() * rate)
			if offset >= len(audio) {
				return true
			}
		}
	}

	for offset < len(audio) {
		if ctx.Err() != nil {
			return false
		}

		end := offset + chunkSize
		if end > len(audio) {
			end = len(audio)
		}

		trackProgress := time.Duration(float64(offset) / rate * float64(time.Second))
		targetTime := snap.StartedAt.Add(trackProgress)

		if now := time.Now(); now.Before(targetTime) {
			timer := time.NewTimer(targetTime.Sub(now))
			select {
			case <-ctx.Done():
				timer.Stop()
				return false
			case <-timer.C:
			}
		}

		if _, err := w.Write(audio[offset:end]); err != nil {
			return false
		}
		flusher.Flush()

		offset = end
	}

	return true
}

func (h *RadioHandler) Stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	snap := h.state.CurrentSnapshot()
	if snap.Track == nil {
		http.Error(w, "radio warming up", http.StatusServiceUnavailable)
		return
	}

	clientKey := r.URL.Query().Get("cid")
	if clientKey == "" {
		clientKey = randomID()
	}
	connToken := time.Now().UnixNano()

	h.state.RegisterListener(clientKey, connToken)
	defer h.state.UnregisterListener(clientKey, connToken)

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.Header().Set("Accept-Ranges", "none")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ctx := r.Context()
	isFirstTrack := true

	for {
		track := snap.Track
		frames := track.Frames

		if len(frames) == 0 {
			if !h.streamRawFallback(ctx, w, flusher, snap, isFirstTrack) {
				return
			}
		} else {
			startIdx := 0
			if isFirstTrack {
				elapsed := time.Since(snap.StartedAt)
				startTarget := elapsed - preRollDuration
				if startTarget < 0 {
					startTarget = 0
				}
				startIdx = radio.FindFrameIndex(frames, startTarget)
			}

			for i := startIdx; i < len(frames); i += framesPerBatch {
				if ctx.Err() != nil {
					return
				}

				endIdx := i + framesPerBatch
				if endIdx > len(frames) {
					endIdx = len(frames)
				}

				firstFrame := frames[i]
				lastFrame := frames[endIdx-1]

				targetTime := snap.StartedAt.Add(firstFrame.Timestamp)
				if now := time.Now(); now.Before(targetTime) {
					timer := time.NewTimer(targetTime.Sub(now))
					select {
					case <-ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}

				chunk := track.Audio[firstFrame.Offset : lastFrame.Offset+lastFrame.Length]
				if _, err := w.Write(chunk); err != nil {
					return
				}
				flusher.Flush()
			}
		}

		isFirstTrack = false

		for {
			if ctx.Err() != nil {
				return
			}
			nextSnap := h.state.CurrentSnapshot()
			if nextSnap.SessionID != snap.SessionID {
				snap = nextSnap
				break
			}

			changedCh := h.state.ChangedChan()
			select {
			case <-ctx.Done():
				return
			case <-changedCh:
			case <-time.After(100 * time.Millisecond):
			}
		}

		if snap.Track == nil {
			return
		}
	}
}

func (h *RadioHandler) React(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Emoji string `json:"emoji"`
		CID   string `json:"cid"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if !radio.AllowedReactions[body.Emoji] {
		http.Error(w, "unsupported emoji", http.StatusBadRequest)
		return
	}

	clientKey := body.CID
	if clientKey == "" {
		clientKey = r.RemoteAddr
	}

	if !h.reactions.Publish(clientKey, body.Emoji) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
