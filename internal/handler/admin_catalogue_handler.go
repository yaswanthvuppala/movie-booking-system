package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"movie-booking-system/internal/domain"
)

type AdminCatalogueHandler struct {
	movieRepo   domain.MovieRepository
	theatreRepo domain.TheatreRepository
	screenRepo  domain.ScreenRepository
	showRepo    domain.ShowRepository
}

func NewAdminCatalogueHandler(
	movieRepo domain.MovieRepository,
	theatreRepo domain.TheatreRepository,
	screenRepo domain.ScreenRepository,
	showRepo domain.ShowRepository,
) *AdminCatalogueHandler {
	return &AdminCatalogueHandler{
		movieRepo:   movieRepo,
		theatreRepo: theatreRepo,
		screenRepo:  screenRepo,
		showRepo:    showRepo,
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

func (h *AdminCatalogueHandler) CreateTheatre(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateTheatreRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	theatre, err := h.theatreRepo.CreateTheatre(r.Context(), req)
	if err != nil {
		handleRepoError(w, err, "failed to create theatre")
		return
	}

	writeJSON(w, http.StatusCreated, theatre)
}

func (h *AdminCatalogueHandler) CreateScreen(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateScreenRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	screen, err := h.screenRepo.CreateScreen(r.Context(), req)
	if err != nil {
		handleRepoError(w, err, "failed to create screen")
		return
	}

	writeJSON(w, http.StatusCreated, screen)
}

func (h *AdminCatalogueHandler) CreateShow(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateShowRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	show, err := h.showRepo.CreateShow(r.Context(), req)
	if err != nil {
		handleRepoError(w, err, "failed to create show")
		return
	}

	writeJSON(w, http.StatusCreated, show)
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
	case errors.Is(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, "resource already exists")
	case errors.Is(err, domain.ErrReferenceNotFound):
		writeError(w, http.StatusNotFound, "referenced resource not found")
	default:
		writeError(w, http.StatusInternalServerError, fallbackMsg)
	}
}
