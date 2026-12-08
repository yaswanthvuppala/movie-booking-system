package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

type BrowseHandler struct {
	movieRepo domain.MovieRepository
	showRepo  domain.ShowRepository
}

func NewBrowseHandler(movieRepo domain.MovieRepository, showRepo domain.ShowRepository) *BrowseHandler {
	return &BrowseHandler{
		movieRepo: movieRepo,
		showRepo:  showRepo,
	}
}

func (h *BrowseHandler) ListMovies(w http.ResponseWriter, r *http.Request) {
	city := r.URL.Query().Get("city")

	movies, err := h.movieRepo.ListMovies(r.Context(), city)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list movies")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"movies": movies})
}

func (h *BrowseHandler) ListMovieShows(w http.ResponseWriter, r *http.Request) {
	movieID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid movie id")
		return
	}

	city := r.URL.Query().Get("city")
	shows, err := h.showRepo.ListShowsByMovie(r.Context(), movieID, city)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "movie not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to list shows")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"shows": shows})
}

func (h *BrowseHandler) ListShowSeats(w http.ResponseWriter, r *http.Request) {
	showID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid show id")
		return
	}

	seats, err := h.showRepo.ListSeatsByShow(r.Context(), showID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "show not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to list show seats")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"seats": seats})
}
