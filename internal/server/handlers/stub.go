package handlers

import (
	"net/http"

	"github.com/candide/sap/internal/server/response"
)

// NotImplemented returns 501 for endpoints not yet implemented.
func NotImplemented(feature string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", feature+" is not implemented yet")
	}
}

// EmptyList returns an empty JSON array (for scaffold GET list endpoints).
func EmptyList(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, []any{})
}
