package summary

import (
	"encoding/json"
	"net/http"
	"strings"

	dbsummary "sf/src/internal/db/summary"
	geminiclient "sf/src/internal/gemini"
	"sf/src/internal/templates"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
)

func GetHandler(w http.ResponseWriter, r *http.Request) {
	serviceID := r.URL.Query().Get("service_id")
	if serviceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}
	s, err := dbsummary.GetActiveByService(r.Context(), serviceID)
	if err != nil {
		utils.WriteJSON(w, http.StatusOK, nil)
		return
	}
	utils.WriteJSON(w, http.StatusOK, s)
}

func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServiceID   string `json:"service_id"`
		ServiceName string `json:"service_name"`
		Description string `json:"description"`
		Comment     string `json:"comment"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.ServiceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}

	if !geminiclient.Available() || req.Description == "" {
		s, err := dbsummary.Create(r.Context(), dbsummary.CreateParams{
			ServiceID: req.ServiceID,
			Content:   "",
			Status:    "pending",
			Model:     "gemini",
		})
		if err != nil {
			utils.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		utils.WriteJSON(w, http.StatusCreated, s)
		return
	}

	// Fetch existing summary for PreviousSummary field
	prevContent := ""
	if existing, err := dbsummary.GetActiveByService(r.Context(), req.ServiceID); err == nil {
		prevContent = existing.Content
	}

	projectDesc := req.Description
	if req.ServiceName != "" {
		projectDesc = req.ServiceName + ": " + req.Description
	}

	prompt, err := templates.RenderSummary(templates.SummaryData{
		ProjectDescription: projectDesc,
		PreviousSummary:    prevContent,
		Comment:            req.Comment,
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "template render failed: "+err.Error())
		return
	}

	rawText, total, promptTok, completionTok, err := geminiclient.GenerateText(r.Context(), prompt)
	if err != nil {
		dbsummary.Create(r.Context(), dbsummary.CreateParams{
			ServiceID:  req.ServiceID,
			Content:    "",
			Status:     "failed",
			PromptUsed: prompt,
			Model:      "gemini",
		})
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}

	// Parse {"summary": "..."} response
	content := extractSummary(rawText)

	changeReason := "regenerated"
	if req.Comment != "" {
		changeReason = "user_comment"
	}

	s, err := dbsummary.Create(r.Context(), dbsummary.CreateParams{
		ServiceID:        req.ServiceID,
		Content:          content,
		Status:           "generated",
		PromptUsed:       prompt,
		TotalTokens:      &total,
		PromptTokens:     &promptTok,
		CompletionTokens: &completionTok,
		Model:            "gemini",
		ChangeReason:     changeReason,
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	utils.WriteJSON(w, http.StatusCreated, s)
}

func ApproveHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	s, err := dbsummary.Approve(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, s)
}

// extractSummary parses {"summary": "..."} from Gemini response.
// Falls back to raw text if JSON parsing fails.
func extractSummary(raw string) string {
	cleaned := extractJSON(raw)
	var envelope struct {
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(cleaned), &envelope); err == nil && envelope.Summary != "" {
		return envelope.Summary
	}
	return raw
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
