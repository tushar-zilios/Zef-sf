package comment

import (
	"net/http"

	dbcomment "sf/src/internal/db/comment"
	"sf/src/internal/utils"
)

func AddHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServiceID string `json:"service_id"`
		Content   string `json:"content"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.ServiceID == "" || req.Content == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id and content are required")
		return
	}
	userID, _ := r.Context().Value("user_id").(string)
	var uid *string
	if userID != "" {
		uid = &userID
	}
	c, err := dbcomment.Add(r.Context(), req.ServiceID, req.Content, uid)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusCreated, c)
}

func ListHandler(w http.ResponseWriter, r *http.Request) {
	serviceID := r.URL.Query().Get("service_id")
	if serviceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}
	comments, err := dbcomment.ListByService(r.Context(), serviceID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, comments)
}
