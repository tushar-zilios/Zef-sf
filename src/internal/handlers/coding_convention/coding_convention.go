package codingconvention

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	dbcc "sf/src/internal/db/coding_convention"
	dbccv "sf/src/internal/db/coding_convention_version"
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
	cc, err := dbcc.GetByProject(r.Context(), projectID)
	if err != nil {
		utils.WriteJSON(w, http.StatusOK, nil)
		return
	}
	utils.WriteJSON(w, http.StatusOK, cc)
}

func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProjectID           string `json:"project_id"`
		ServiceName         string `json:"service_name"`
		Description         string `json:"description"`
		SummaryContent      string `json:"summary_content"`
		FeatureListSnapshot string `json:"feature_list_snapshot"`
		Comment             string `json:"comment"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.ProjectID == "" {
		utils.WriteError(w, http.StatusBadRequest, "project_id is required")
		return
	}

	if !geminiclient.Available() || req.SummaryContent == "" {
		cc, err := dbcc.Upsert(r.Context(), dbcc.CreateParams{
			ProjectID: req.ProjectID,
			Status:    "pending",
			Model:     "gemini",
		})
		if err != nil {
			utils.WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		utils.WriteJSON(w, http.StatusCreated, cc)
		return
	}

	// Fetch existing for IsRevision / PrevCodingConventionStr
	isRevision := false
	prevStr := ""
	if existing, err := dbcc.GetByProject(r.Context(), req.ProjectID); err == nil && existing != nil {
		isRevision = true
		if existing.Content != nil {
			if b, err := json.Marshal(existing.Content); err == nil {
				prevStr = string(b)
			}
		}
	}
	if req.Comment != "" {
		isRevision = true
	}

	prompt, err := templates.RenderConventions(templates.ConventionsData{
		Summary:                 req.SummaryContent,
		Description:             req.Description,
		FeaturesStr:             req.FeatureListSnapshot,
		IsRevision:              isRevision,
		PrevCodingConventionStr: prevStr,
		Comment:                 req.Comment,
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "template render failed: "+err.Error())
		return
	}

	rawText, total, err := geminiclient.GenerateJSON(r.Context(), prompt)
	if err != nil {
		log.Printf("[CC] gemini error: %v", err)
		dbcc.Upsert(r.Context(), dbcc.CreateParams{ProjectID: req.ProjectID, Status: "failed", PromptUsed: prompt, Model: "gemini"})
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}
	rawText = extractJSON(rawText)
	var rawJSON json.RawMessage
	if jsonErr := json.Unmarshal([]byte(rawText), &rawJSON); jsonErr != nil {
		log.Printf("[CC] json unmarshal error: %v", jsonErr)
		dbcc.Upsert(r.Context(), dbcc.CreateParams{ProjectID: req.ProjectID, Status: "failed", PromptUsed: prompt, Model: "gemini"})
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+jsonErr.Error())
		return
	}

	cc, err := dbcc.Upsert(r.Context(), dbcc.CreateParams{
		ProjectID:   req.ProjectID,
		Status:      "generated",
		PromptUsed:  prompt,
		TotalTokens: &total,
		Model:       "gemini",
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if contentErr := dbcc.UpsertContent(r.Context(), cc.CodingConventionID, rawJSON); contentErr != nil {
		log.Printf("[CC] content upsert error: %v", contentErr)
		utils.WriteError(w, http.StatusInternalServerError, "content upsert failed: "+contentErr.Error())
		return
	}

	changeReason := "initial"
	if cc.Version > 1 {
		changeReason = "regenerated"
	}
	if req.Comment != "" {
		changeReason = "user_comment"
	}

	dbccv.Create(r.Context(), dbccv.CreateParams{
		CodingConventionID: cc.CodingConventionID,
		ProjectID:          cc.ProjectID,
		Content:            rawJSON,
		Version:            cc.Version,
		ChangeReason:       changeReason,
		TotalTokens:        &total,
		Model:              "gemini",
	})

	full, err := dbcc.GetByProject(r.Context(), cc.ProjectID)
	if err != nil {
		utils.WriteJSON(w, http.StatusCreated, cc)
		return
	}
	utils.WriteJSON(w, http.StatusCreated, full)
}

func ApproveHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	cc, err := dbcc.Approve(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, cc)
}

func ListVersionsHandler(w http.ResponseWriter, r *http.Request) {
	conventionID := r.URL.Query().Get("coding_convention_id")
	if conventionID == "" {
		utils.WriteError(w, http.StatusBadRequest, "coding_convention_id is required")
		return
	}
	versions, err := dbccv.ListByCodingConvention(r.Context(), conventionID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, versions)
}

// extractJSON finds the outermost balanced JSON object in s.
// Tracks brace depth so partial/trailing text doesn't corrupt the result.
func extractJSON(s string) string {
	start := strings.Index(s, "{")
	if start < 0 {
		return s
	}
	depth := 0
	inStr := false
	escape := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if escape {
			escape = false
			continue
		}
		if c == '\\' && inStr {
			escape = true
			continue
		}
		if c == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	// fallback: first { to last }
	end := strings.LastIndex(s, "}")
	if end < start {
		return s
	}
	return s[start : end+1]
}
