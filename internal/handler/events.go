package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cinema-api/internal/middleware"
	"cinema-api/internal/realtime"
	"cinema-api/internal/repository"
	"cinema-api/internal/response"
)

const (
	eventHeartbeat    = 25 * time.Second
	eventWriteTimeout = 5 * time.Second
)

type EventHandler struct {
	events   *realtime.MessageEvents
	findUser func(context.Context, int64) (repository.User, error)
	logger   *slog.Logger
}

func NewEventHandler(events *realtime.MessageEvents, repo *repository.Repo, logger *slog.Logger) *EventHandler {
	return &EventHandler{events: events, findUser: repo.GetUserByID, logger: logger}
}

// Stream sends content-free invalidations for the authenticated user's messages.
func (h *EventHandler) Stream(c *gin.Context) {
	uid, ok := currentUID(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store, no-transform")
	c.Header("Cross-Origin-Resource-Policy", "same-origin")
	requestID := middleware.GetRequestID(c)
	if !sameOriginEventRequest(c.Request) {
		response.ErrorResponseJSON(c, http.StatusForbidden, "ORIGIN_FORBIDDEN", "Event stream requires a same-origin request", requestID)
		return
	}

	sub, unsubscribe, err := h.events.Subscribe(uid)
	if errors.Is(err, realtime.ErrConnectionLimit) {
		c.Header("Retry-After", "30")
		response.ErrorResponseJSON(c, http.StatusTooManyRequests, "EVENT_CONNECTION_LIMIT", "Too many open event streams", requestID)
		return
	}
	if err != nil {
		c.Header("Retry-After", "5")
		response.ErrorResponseJSON(c, http.StatusServiceUnavailable, "EVENTS_UNAVAILABLE", "Event stream temporarily unavailable", requestID)
		return
	}
	defer unsubscribe()

	ctx, cancel := context.WithDeadline(c.Request.Context(), middleware.GetSessionExpiry(c))
	defer cancel()
	checkCtx, cancelCheck := context.WithTimeout(ctx, eventWriteTimeout)
	_, err = h.findUser(checkCtx, uid)
	cancelCheck()
	if errors.Is(err, repository.ErrNotFound) || ctx.Err() == context.DeadlineExceeded {
		response.ErrorResponseJSON(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required", requestID)
		return
	}
	if err != nil {
		handleServiceError(c, h.logger, err)
		return
	}

	control := http.NewResponseController(c.Writer)
	write := func(frame string) bool {
		select {
		case <-ctx.Done():
			return false
		case <-sub.Done():
			return false
		default:
		}
		expires, _ := ctx.Deadline()
		deadline := time.Now().Add(eventWriteTimeout)
		if expires.Before(deadline) {
			deadline = expires
		}
		if err := control.SetWriteDeadline(deadline); err != nil {
			return false
		}
		_, err := c.Writer.WriteString(frame)
		if err != nil || control.Flush() != nil {
			return false
		}
		return control.SetWriteDeadline(time.Time{}) == nil
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("X-Accel-Buffering", "no")
	if !write("event: ready\ndata: {}\n\n") {
		return
	}

	heartbeat := time.NewTicker(eventHeartbeat)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Done():
			return
		case <-sub.Changes():
			if !write("event: messages\ndata: {}\n\n") {
				return
			}
		case <-heartbeat.C:
			if !write(": heartbeat\n\n") {
				return
			}
		}
	}
}

func sameOriginEventRequest(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	rawOrigin := r.Header.Get("Origin")
	if rawOrigin == "" {
		return true
	}
	origin, err := url.Parse(rawOrigin)
	return err == nil && (origin.Scheme == "https" || origin.Scheme == "http") &&
		origin.User == nil && origin.Path == "" && origin.RawQuery == "" && !origin.ForceQuery && origin.Fragment == "" &&
		strings.EqualFold(origin.Host, r.Host) && (r.TLS == nil || origin.Scheme == "https")
}
