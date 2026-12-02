package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/anarhehest/random-radio/internal/fetcher"
)

type TrackHandler struct {
	fetcher *fetcher.Client
}

func NewTrackHandler(f *fetcher.Client) *TrackHandler {
	return &TrackHandler{fetcher: f}
}

func (h *TrackHandler) GetRandom(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	track, err := h.fetcher.GetRandomTrack(ctx)
	if err != nil {
		slog.Error("failed to fetch random track", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "failed to fetch track",
		})
		return
	}
	writeJSON(w, http.StatusOK, track)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("failed to write response data", "error", err)
	}
}
