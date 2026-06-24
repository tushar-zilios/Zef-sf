package service

import (
	"net/http"

	dbservice "sf/src/internal/db/service"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
)

func ListHandler(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		utils.WriteError(w, http.StatusBadRequest, "project_id is required")
		return
	}
	services, err := dbservice.ListByProject(r.Context(), projectID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if services == nil {
		services = []dbservice.Service{}
	}
	utils.WriteJSON(w, http.StatusOK, services)
}

func CreateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID     string `json:"project_id"`
		Name          string `json:"name"`
		Description   string `json:"description"`
		GithubRepoURL string `json:"github_repo_url"`
		Type          string `json:"type"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.Name == "" || req.ProjectID == "" {
		utils.WriteError(w, http.StatusBadRequest, "project_id and name are required")
		return
	}
	userID, _ := r.Context().Value("user_id").(string)
	s, err := dbservice.Create(r.Context(), req.ProjectID, req.Name, req.Description, req.GithubRepoURL, req.Type, userID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusCreated, s)
}

func UpdateHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Name          string `json:"name"`
		Description   string `json:"description"`
		GithubRepoURL string `json:"github_repo_url"`
		Type          string `json:"type"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.Name == "" {
		utils.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	s, err := dbservice.Update(r.Context(), id, req.Name, req.Description, req.GithubRepoURL, req.Type)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, s)
}

func DeleteHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := dbservice.Delete(r.Context(), id); err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, map[string]string{"message": "deleted"})
}
