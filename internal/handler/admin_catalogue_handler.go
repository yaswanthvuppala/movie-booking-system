package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

type AdminCatalogueHandler struct {
	movieRepo   domain.MovieRepository
	theatreRepo domain.TheatreRepository
}

func NewAdminCatalogueHandler(
	movieRepo domain.MovieRepository,
	theatreRepo domain.TheatreRepository,
) *AdminCatalogueHandler {
	return &AdminCatalogueHandler{
		movieRepo:   movieRepo,
		theatreRepo: theatreRepo,
	}
}

func (h *AdminCatalogueHandler) CreateMovie(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateMovieRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	movie, err := h.movieRepo.CreateMovie(r.Context(), req)
	if err != nil {
		handleRepoError(w, err, "failed to create movie")
		return
	}

	writeJSON(w, http.StatusCreated, movie)
}

func (h *AdminCatalogueHandler) ListTheatres(w http.ResponseWriter, r *http.Request) {
	theatres, err := h.theatreRepo.ListAllTheatres(r.Context())
	if err != nil {
		handleRepoError(w, err, "failed to list theatres")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"theatres": theatres})
}

func (h *AdminCatalogueHandler) UpdateTheatreStatus(w http.ResponseWriter, r *http.Request) {
	theatreID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid theatre id")
		return
	}

	var req domain.UpdateTheatreStatusRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	theatre, err := h.theatreRepo.UpdateTheatreStatus(r.Context(), theatreID, req.Status)
	if err != nil {
		handleRepoError(w, err, "failed to update theatre status")
		return
	}

	writeJSON(w, http.StatusOK, theatre)
}

func decodeStrictJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON payload: " + err.Error())
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func handleRepoError(w http.ResponseWriter, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrTheatreNotActive):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, "resource already exists")
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrReferenceNotFound):
		writeError(w, http.StatusNotFound, "referenced resource not found")
	default:
		writeError(w, http.StatusInternalServerError, fallbackMsg)
	}
}
