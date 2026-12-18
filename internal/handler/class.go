package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/KoIvRo/backend/internal/domain"
	"github.com/KoIvRo/backend/internal/repository"
)

type Handler struct {
	classes    repository.ClassRepository
	stats      repository.ClassStatsRepository
	signups    repository.SignupRepository
	logger     *slog.Logger
	events     *Events
	redis      *redisCache
	notifier   *Notifier
	reportsURL string
}

func (h *Handler) Configure(redis *redisCache, notifier *Notifier, reportsURL string) {
	h.redis, h.notifier, h.reportsURL = redis, notifier, reportsURL
}

func New(
	classes repository.ClassRepository,
	stats repository.ClassStatsRepository,
	signups repository.SignupRepository,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		classes: classes,
		stats:   stats,
		signups: signups,
		logger:  logger,
		events:  NewEvents(),
	}
}

type createClassRequest struct {
	OwnerID  *int      `json:"owner_id"`
	Name     string    `json:"name"`
	Trainer  string    `json:"trainer"`
	StartsAt time.Time `json:"starts_at"`
	Capacity int       `json:"capacity"`
}

func (r createClassRequest) toClass() domain.Class {
	return domain.Class{
		Name:     strings.TrimSpace(r.Name),
		Trainer:  strings.TrimSpace(r.Trainer),
		StartsAt: r.StartsAt,
		Capacity: r.Capacity,
	}
}

type updateClassRequest struct {
	OwnerID  *int       `json:"owner_id"`
	Name     *string    `json:"name"`
	Trainer  *string    `json:"trainer"`
	StartsAt *time.Time `json:"starts_at"`
	Capacity *int       `json:"capacity"`
}

func (h *Handler) CreateClass(w http.ResponseWriter, r *http.Request) {
	var request createClassRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", "")
		return
	}

	class := request.toClass()
	class.OwnerID = CurrentUser(r).ID

	if validationError := class.Validate(); validationError != nil {
		writeError(w, http.StatusBadRequest, validationError.Message, validationError.Field)
		return
	}

	created, err := h.classes.Create(r.Context(), class)
	if err != nil {
		writeInternalServerError(w)
		return
	}

	h.logClass("class_created", created)
	h.events.Publish("class_created", created)
	if h.redis != nil {
		h.redis.Invalidate(r.Context())
	}

	writeJSON(w, http.StatusCreated, created)
}

func optionsFromRequest(r *http.Request) (repository.ListOptions, *domain.ValidationError) {
	options := repository.ListOptions{
		Query:   strings.TrimSpace(r.URL.Query().Get("q")),
		Name:    strings.TrimSpace(r.URL.Query().Get("name")),
		Trainer: strings.TrimSpace(r.URL.Query().Get("trainer")),
	}

	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err := strconv.Atoi(value)
		if err != nil || limit <= 0 || limit > 100 {
			return repository.ListOptions{}, &domain.ValidationError{
				Field:   "limit",
				Message: "limit must be between 1 and 100",
			}
		}

		options.Limit = limit
	}

	if value := r.URL.Query().Get("offset"); value != "" {
		offset, err := strconv.Atoi(value)
		if err != nil || offset < 0 {
			return repository.ListOptions{}, &domain.ValidationError{
				Field:   "offset",
				Message: "offset must be zero or greater",
			}
		}

		options.Offset = offset
	}

	return options, nil
}

func (h *Handler) ListClasses(w http.ResponseWriter, r *http.Request) {
	options, validationError := optionsFromRequest(r)
	if validationError != nil {
		writeError(w, http.StatusBadRequest, validationError.Message, validationError.Field)
		return
	}

	classes, err := h.classes.List(r.Context(), options)
	if err != nil {
		writeInternalServerError(w)
		return
	}

	writeJSON(w, http.StatusOK, classes)
}

func getIDFromRequest(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))

	if err != nil || id <= 0 {
		return 0, errors.New("invalid class ID")
	}

	return id, nil
}

func (h *Handler) GetClass(w http.ResponseWriter, r *http.Request) {
	id, err := getIDFromRequest(r)

	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid class ID", "id")
		return
	}

	class, err := h.classes.GetByID(r.Context(), id)

	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "class not found", "")
		return
	}

	if err != nil {
		writeInternalServerError(w)
		return
	}

	writeJSON(w, http.StatusOK, class)
}

func (h *Handler) DeleteClass(w http.ResponseWriter, r *http.Request) {
	id, err := getIDFromRequest(r)

	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid class ID", "id")
		return
	}

	class, err := h.classes.GetByID(r.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "class not found", "")
		return
	}

	if err != nil {
		writeInternalServerError(w)
		return
	}

	err = h.classes.Delete(r.Context(), id)

	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "class not found", "")
		return
	}

	if err != nil {
		writeInternalServerError(w)
		return
	}

	h.logClass("class_deleted", class)
	h.events.Publish("class_deleted", class)
	if h.redis != nil {
		h.redis.Invalidate(r.Context())
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ReplaceClass(w http.ResponseWriter, r *http.Request) {
	id, err := getIDFromRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid class ID", "id")
		return
	}

	var request createClassRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", "")
		return
	}

	class := request.toClass()
	existing, err := h.classes.GetByID(r.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, 404, "class not found", "")
		return
	}
	if err != nil {
		writeInternalServerError(w)
		return
	}
	class.OwnerID = existing.OwnerID

	if validationError := class.Validate(); validationError != nil {
		writeError(w, http.StatusBadRequest, validationError.Message, validationError.Field)
		return
	}

	updated, err := h.classes.Update(r.Context(), id, class)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "class not found", "")
		return
	}

	if err != nil {
		writeInternalServerError(w)
		return
	}

	h.logClass("class_replaced", updated)
	h.events.Publish("class_updated", updated)
	if h.redis != nil {
		h.redis.Invalidate(r.Context())
	}

	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) UpdateClass(w http.ResponseWriter, r *http.Request) {
	id, err := getIDFromRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid class ID", "id")
		return
	}

	class, err := h.classes.GetByID(r.Context(), id)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "class not found", "")
		return
	}

	if err != nil {
		writeInternalServerError(w)
		return
	}

	var request updateClassRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON", "")
		return
	}

	if request.Name != nil {
		class.Name = strings.TrimSpace(*request.Name)
	}

	if request.Trainer != nil {
		class.Trainer = strings.TrimSpace(*request.Trainer)
	}

	if request.StartsAt != nil {
		class.StartsAt = *request.StartsAt
	}

	if request.Capacity != nil {
		class.Capacity = *request.Capacity
	}

	if validationError := class.Validate(); validationError != nil {
		writeError(w, http.StatusBadRequest, validationError.Message, validationError.Field)
		return
	}

	updated, err := h.classes.Update(r.Context(), id, class)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "class not found", "")
		return
	}

	if err != nil {
		writeInternalServerError(w)
		return
	}

	h.logClass("class_updated", updated)
	h.events.Publish("class_updated", updated)
	if h.redis != nil {
		h.redis.Invalidate(r.Context())
	}

	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) logClass(event string, class domain.Class) {
	h.logger.Info(
		event,
		"event", event,
		"class_id", class.ID,
		"name", class.Name,
		"trainer", class.Trainer,
		"starts_at", class.StartsAt,
		"capacity", class.Capacity,
	)
}
