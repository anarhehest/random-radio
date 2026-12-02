package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/anarhehest/random-radio/internal/radio"
)

const chunkSize = 16 * 1024

type RadioHandler struct {
	state *radio.State
}

func NewRadioHandler(state *radio.State) *RadioHandler {
	return &RadioHandler{state: state}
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
		case <-time.After(15 * time.Second):
			if _, err := fmt.Fprintf(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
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
	currentSession := snap.SessionID
	currentTrack := snap.Track
	offset := snap.StartOffset
	sendAt := time.Now()

	for {
		audio := currentTrack.Audio
		rate := float64(len(audio)) / currentTrack.DurationSeconds

		for offset < len(audio) {
			if ctx.Err() != nil {
				return
			}

			end := offset + chunkSize
			if end > len(audio) {
				end = len(audio)
			}
			chunk := audio[offset:end]
			offset = end

			now := time.Now()
			if now.Before(sendAt) {
				timer := time.NewTimer(sendAt.Sub(now))
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
				now = time.Now()
			}

			if _, err := w.Write(chunk); err != nil {
				return
			}
			flusher.Flush()

			chunkDuration := time.Duration(float64(len(chunk)) / rate * float64(time.Second))
			sendAt = sendAt.Add(chunkDuration)
		}

		for {
			if ctx.Err() != nil {
				return
			}
			nextSnap := h.state.CurrentSnapshot()
			if nextSnap.SessionID != currentSession {
				currentSession = nextSnap.SessionID
				currentTrack = nextSnap.Track
				break
			}

			changedCh := h.state.ChangedChan()
			select {
			case <-ctx.Done():
				return
			case <-changedCh:
			case <-time.After(1 * time.Second):
			}
		}

		if currentTrack == nil {
			return
		}
		offset = 0
		sendAt = time.Now()
	}
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
