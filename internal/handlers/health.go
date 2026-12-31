package handlers

import "net/http"

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	response := map[string]any{
		"status": "ok",
	}
	if h.Soloist != nil {
		response["soloist"] = h.Soloist.Status()
	} else {
		response["soloist"] = map[string]string{"error": "not configured"}
	}
	writeJSON(w, http.StatusOK, response)
}
