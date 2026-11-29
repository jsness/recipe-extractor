package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/store"
)

func (h *Handler) handleCopyRecipe(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}
	recipeID := chi.URLParam(r, "id")
	var source pgtype.UUID
	if !validUUID(recipeID) || source.Scan(profileID) != nil || !source.Valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Recipe and profile IDs must be valid UUIDs."})
		return
	}
	var req struct {
		DestinationProfileID string `json:"destination_profile_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid recipe copy request."})
		return
	}
	var destination pgtype.UUID
	if err := destination.Scan(req.DestinationProfileID); err != nil || !destination.Valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Destination profile ID must be a valid UUID."})
		return
	}
	if source == destination {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Choose a different profile."})
		return
	}

	copiedID, err := h.app.CopyRecipeToProfile(r.Context(), source.String(), recipeID, destination.String())
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, map[string]string{"id": copiedID})
	case core.IsNotFound(err):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Recipe not found in the active profile."})
	case errors.Is(err, store.ErrDestinationProfileNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Destination profile not found."})
	case errors.Is(err, store.ErrRecipeAlreadyInProfile):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Already in this profile."})
	default:
		h.logger.Printf("copy recipe %s: %v", recipeID, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to copy the recipe."})
	}
}
