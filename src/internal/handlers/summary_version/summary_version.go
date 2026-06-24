package summaryversion

import (
	"net/http"

	dbversion "sf/src/internal/db/summary_version"
	"sf/src/internal/utils"
)

func ListHandler(w http.ResponseWriter, r *http.Request) {
	summaryID := r.URL.Query().Get("summary_id")
	if summaryID == "" {
		utils.WriteError(w, http.StatusBadRequest, "summary_id is required")
		return
	}
	versions, err := dbversion.ListBySummary(r.Context(), summaryID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, versions)
}
