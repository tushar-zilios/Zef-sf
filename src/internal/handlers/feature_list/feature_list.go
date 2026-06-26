package featurelist

import (
	"encoding/json"
	"fmt"
	"net/http"

	geminiclient "sf/src/internal/gemini"
	dbfl "sf/src/internal/db/feature_list"
	dbflv "sf/src/internal/db/feature_list_version"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
)

func GetHandler(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project_id")
	if projectID == "" {
		utils.WriteError(w, http.StatusBadRequest, "project_id is required")
		return
	}
	fl, err := dbfl.GetActiveByProject(r.Context(), projectID)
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
		fl, err := dbfl.Create(r.Context(), dbfl.CreateParams{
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

	prompt := buildPrompt(req.ServiceName, req.SummaryContent, req.Comment)
	rawText, total, err := geminiclient.GenerateJSON(r.Context(), prompt)
	if err == nil {
		rawText = stripMarkdown(rawText)
	}
	var rawJSON json.RawMessage
	if err == nil {
		if jsonErr := json.Unmarshal([]byte(rawText), &rawJSON); jsonErr != nil {
			err = fmt.Errorf("gemini returned invalid JSON: %w — raw: %s", jsonErr, rawText)
		}
	}
	if err != nil {
		dbfl.Create(r.Context(), dbfl.CreateParams{
			ProjectID:  req.ProjectID,
			Status:     "failed",
			PromptUsed: prompt,
			Model:      "gemini",
		})
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}

	fl, err := dbfl.Create(r.Context(), dbfl.CreateParams{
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

	if req.Comment != "" {
		dbflv.Create(r.Context(), dbflv.CreateParams{
			FeatureListID: fl.FeatureListID,
			ProjectID:     fl.ProjectID,
			Snapshot:      fl.Snapshot,
			Version:       fl.Version,
			ChangeReason:  "user_comment",
			PromptUsed:    prompt,
			TotalTokens:   &total,
			Model:         "gemini",
		})
	}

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

func buildPrompt(serviceName, summaryContent, comment string) string {
	p := fmt.Sprintf(
		`You are a senior software architect. Based on the following service summary, generate a structured feature list.

Service: %q
Summary:
%s`, serviceName, summaryContent)
	if comment != "" {
		p += "\n\nAdditional feedback:\n" + comment
	}
	p += `

Return ONLY valid JSON (no markdown, no explanation) in this exact format:
{
  "features": [
    {
      "id": "<short-kebab-id>",
      "name": "<feature name>",
      "description": "<1-2 sentence description>",
      "priority": "<high|medium|low>",
      "category": "<category name>"
    }
  ]
}

Generate 6-12 features. Be specific and technical.`
	return p
}


func stripMarkdown(s string) string {
	// Remove ```json ... ``` or ``` ... ```
	for _, fence := range []string{"```json", "```"} {
		if idx := indexOf(s, fence); idx >= 0 {
			s = s[idx+len(fence):]
			if end := indexOf(s, "```"); end >= 0 {
				s = s[:end]
			}
			break
		}
	}
	// Trim whitespace
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\r' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
