package handler

import (
	"encoding/json"
	"net/http"
	"time"
)

func (h *Handler) ClassStats(w http.ResponseWriter, r *http.Request) {
	if h.reportsURL != "" {
		client := http.Client{Timeout: 3 * time.Second}
		check, err := client.Get(h.reportsURL + "/health")
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "reports service unavailable", "")
			return
		}
		check.Body.Close()
		if check.StatusCode != http.StatusOK {
			writeError(w, http.StatusServiceUnavailable, "reports service unavailable", "")
			return
		}
		if h.redis != nil {
			if cached, err := h.redis.Get(r.Context(), "class-stats"); err == nil {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Cache", "HIT")
				_, _ = w.Write(cached)
				return
			}
		}
		resp, err := client.Get(h.reportsURL + "/stats")
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "reports service unavailable", "")
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			writeError(w, http.StatusServiceUnavailable, "reports service unavailable", "")
			return
		}
		var data json.RawMessage
		if json.NewDecoder(resp.Body).Decode(&data) != nil {
			writeError(w, http.StatusServiceUnavailable, "reports service unavailable", "")
			return
		}
		if h.redis != nil {
			_ = h.redis.Set(r.Context(), "class-stats", data, 30*time.Second)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache", "MISS")
		_, _ = w.Write(data)
		return
	}
	statistics, err := h.stats.MostAttended(r.Context())
	if err != nil {
		writeInternalServerError(w)
		return
	}

	writeJSON(w, http.StatusOK, statistics)
}
