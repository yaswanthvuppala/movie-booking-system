package handler

import (
	"net/http"

	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/service"
)

type PartnerHandler struct {
	partnerService *service.PartnerService
}

func NewPartnerHandler(partnerService *service.PartnerService) *PartnerHandler {
	return &PartnerHandler{partnerService: partnerService}
}

func (h *PartnerHandler) ListTheatres(w http.ResponseWriter, r *http.Request) {
	partnerID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	theatres, err := h.partnerService.ListMyTheatres(r.Context(), partnerID)
	if err != nil {
		handleRepoError(w, err, "failed to list theatres")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"theatres": theatres})
}

func (h *PartnerHandler) CreateTheatre(w http.ResponseWriter, r *http.Request) {
	partnerID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req domain.CreateTheatreRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	theatre, err := h.partnerService.CreateTheatre(r.Context(), partnerID, req)
	if err != nil {
		handleRepoError(w, err, "failed to create theatre")
		return
	}

	writeJSON(w, http.StatusCreated, theatre)
}

func (h *PartnerHandler) CreateScreen(w http.ResponseWriter, r *http.Request) {
	partnerID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req domain.CreateScreenRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	screen, err := h.partnerService.CreateScreen(r.Context(), partnerID, req)
	if err != nil {
		handleRepoError(w, err, "failed to create screen")
		return
	}

	writeJSON(w, http.StatusCreated, screen)
}

func (h *PartnerHandler) CreateShow(w http.ResponseWriter, r *http.Request) {
	partnerID, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req domain.CreateShowRequest
	if err := decodeStrictJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	show, err := h.partnerService.CreateShow(r.Context(), partnerID, req)
	if err != nil {
		handleRepoError(w, err, "failed to create show")
		return
	}

	writeJSON(w, http.StatusCreated, show)
}
