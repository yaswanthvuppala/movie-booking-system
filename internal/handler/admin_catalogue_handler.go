package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"movie-booking-system/internal/domain"
)

type AdminCatalogueHandler struct {
	movieRepo   domain.MovieRepository
	theatreRepo domain.TheatreRepository
	cityRepo    domain.CityRepository
}

func NewAdminCatalogueHandler(
	movieRepo domain.MovieRepository,
	theatreRepo domain.TheatreRepository,
	cityRepo domain.CityRepository,
) *AdminCatalogueHandler {
	return &AdminCatalogueHandler{
		movieRepo:   movieRepo,
		theatreRepo: theatreRepo,
		cityRepo:    cityRepo,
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

const maxPosterSize = 10 << 20 // 10 MB

func (h *AdminCatalogueHandler) UploadMoviePoster(w http.ResponseWriter, r *http.Request) {
	movieID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid movie id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxPosterSize)
	if err := r.ParseMultipartForm(maxPosterSize); err != nil {
		writeError(w, http.StatusBadRequest, "file too large or invalid multipart form (max 10MB)")
		return
	}

	file, _, err := r.FormFile("poster")
	if err != nil {
		writeError(w, http.StatusBadRequest, "poster file field is required")
		return
	}
	defer file.Close()

	header := make([]byte, 512)
	n, err := io.ReadFull(file, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		writeError(w, http.StatusBadRequest, "failed to read uploaded file")
		return
	}
	header = header[:n]

	ext, ok := imageExtension(http.DetectContentType(header))
	if !ok {
		writeError(w, http.StatusBadRequest, "poster must be a valid JPEG, PNG, or WebP image")
		return
	}

	posterDir := filepath.Join("uploads", "posters")
	if err := os.MkdirAll(posterDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare poster storage")
		return
	}

	filename := uuid.NewString() + ext
	dstPath := filepath.Join(posterDir, filename)

	dst, err := os.Create(dstPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store poster")
		return
	}

	if _, err := io.Copy(dst, io.MultiReader(bytes.NewReader(header), file)); err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		writeError(w, http.StatusInternalServerError, "failed to write poster")
		return
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(dstPath)
		writeError(w, http.StatusInternalServerError, "failed to finalize poster")
		return
	}

	posterURL := "/uploads/posters/" + filename
	movie, err := h.movieRepo.UpdatePosterURL(r.Context(), movieID, posterURL)
	if err != nil {
		_ = os.Remove(dstPath)
		handleRepoError(w, err, "failed to save poster url")
		return
	}

	writeJSON(w, http.StatusOK, movie)
}

func imageExtension(contentType string) (string, bool) {
	switch contentType {
	case "image/jpeg":
		return ".jpg", true
	case "image/png":
		return ".png", true
	case "image/webp":
		return ".webp", true
	default:
		return "", false
	}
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

func (h *AdminCatalogueHandler) CreateCity(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateCityRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	city, err := h.cityRepo.CreateCity(r.Context(), req.Name)
	if err != nil {
		handleRepoError(w, err, "failed to create city")
		return
	}

	writeJSON(w, http.StatusCreated, city)
}

func decodeStrictJSON(r *http.Request, dst any) error {
	return decodeStrictJSONReader(r.Body, dst)
}

func decodeStrictJSONReader(reader io.Reader, dst any) error {
	dec := json.NewDecoder(reader)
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
	case errors.Is(err, domain.ErrShowTimeOverlap):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, "resource already exists")
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrReferenceNotFound):
		writeError(w, http.StatusNotFound, "referenced resource not found")
	default:
		writeError(w, http.StatusInternalServerError, fallbackMsg)
	}
}
