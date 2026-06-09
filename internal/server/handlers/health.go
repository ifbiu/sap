package handlers

import (
	"net/http"

	"github.com/candide/sap/internal/server/response"
)

// Health handles GET /health.
func Health(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}
