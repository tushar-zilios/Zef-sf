package featurelist

import (
	"encoding/json"
	"net/http"
	"strings"

	dbfl "sf/src/internal/db/feature_list"
	dbflv "sf/src/internal/db/feature_list_version"
	geminiclient "sf/src/internal/gemini"
	"sf/src/internal/templates"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
)

func GetHandler(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		utils.WriteError(w, http.StatusBadRequest, "project_id is required")
		return
	}
	fl, err := dbfl.GetByProject(r.Context(), projectID)
	if err != nil {
		utils.WriteJSON(w, http.StatusOK, nil)
		return
	}
	utils.WriteJSON(w, http.StatusOK, fl)
}

func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID      string `json:"project_id"`
		ServiceName    string `json:"service_name"`
		SummaryContent string `json:"summary_content"`
		Comment        string `json:"comment"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.ProjectID == "" {
		utils.WriteError(w, http.StatusBadRequest, "project_id is required")
		return
	}

	if !geminiclient.Available() || req.SummaryContent == "" {
		fl, err := dbfl.Upsert(r.Context(), dbfl.CreateParams{
			ProjectID: req.ProjectID,
			Status:    "pending",
			Model:     "gemini",
		})
		if err != nil {
			utils.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		utils.WriteJSON(w, http.StatusCreated, fl)
		return
	}

	// Fetch existing for IsRevision / PrevFeaturesStr
	isRevision := false
	prevFeaturesStr := ""
	if existing, err := dbfl.GetByProject(r.Context(), req.ProjectID); err == nil && existing != nil {
		isRevision = true
		if b, err := json.Marshal(existing.Snapshot); err == nil {
			prevFeaturesStr = string(b)
		}
	}
	if req.Comment != "" {
		isRevision = true
	}

	prompt, err := templates.RenderFeatureList(templates.FeatureListData{
		IsRevision:      isRevision,
		Summary:         req.SummaryContent,
		PrevFeaturesStr: prevFeaturesStr,
		Comment:         req.Comment,
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "template render failed: "+err.Error())
		return
	}

	rawText, total, err := geminiclient.GenerateJSON(r.Context(), prompt)
	if err == nil {
		rawText = extractJSON(rawText)
	}
	var rawJSON json.RawMessage
	if err == nil {
		if jsonErr := json.Unmarshal([]byte(rawText), &rawJSON); jsonErr != nil {
			err = jsonErr
		}
	}
	if err != nil {
		dbfl.Upsert(r.Context(), dbfl.CreateParams{
			ProjectID:  req.ProjectID,
			Status:     "failed",
			PromptUsed: prompt,
			Model:      "gemini",
		})
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}

	fl, err := dbfl.Upsert(r.Context(), dbfl.CreateParams{
		ProjectID:   req.ProjectID,
		Snapshot:    rawJSON,
		Status:      "generated",
		PromptUsed:  prompt,
		TotalTokens: &total,
		Model:       "gemini",
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	changeReason := "initial"
	if fl.Version > 1 {
		changeReason = "regenerated"
	}
	if req.Comment != "" {
		changeReason = "user_comment"
	}

	dbflv.Create(r.Context(), dbflv.CreateParams{
		FeatureListID: fl.FeatureListID,
		ProjectID:     fl.ProjectID,
		Snapshot:      fl.Snapshot,
		Version:       fl.Version,
		ChangeReason:  changeReason,
		PromptUsed:    prompt,
		TotalTokens:   &total,
		Model:         "gemini",
	})

	utils.WriteJSON(w, http.StatusCreated, fl)
}

func ApproveHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	fl, err := dbfl.Approve(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, fl)
}

func ListVersionsHandler(w http.ResponseWriter, r *http.Request) {
	featureListID := r.URL.Query().Get("feature_list_id")
	if featureListID == "" {
		utils.WriteError(w, http.StatusBadRequest, "feature_list_id is required")
		return
	}
	versions, err := dbflv.ListByFeatureList(r.Context(), featureListID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, versions)
}

func extractJSON(s string) string {
	start := strings.Index(s, "{")
	if start < 0 {
		return s
	}
	end := strings.LastIndex(s, "}")
	if end < start {
		return s
	}
	return s[start : end+1]
}
