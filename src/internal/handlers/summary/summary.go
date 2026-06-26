package summary

import (
	"fmt"
	"net/http"

	geminiclient "sf/src/internal/gemini"
	dbsummary "sf/src/internal/db/summary"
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

	promptBase := fmt.Sprintf(
		"You are a senior software architect. Generate a concise, structured technical summary for a service called %q.\n\nDescription provided by the engineer:\n%s",
		req.ServiceName, req.Description,
	)
	if req.Comment != "" {
		promptBase += "\n\nAdditional feedback to incorporate:\n" + req.Comment
	}
	prompt := promptBase + "\n\nThe summary should cover:\n1. Purpose and responsibilities\n2. Key technical characteristics\n3. Integration points (if inferable)\n4. Potential risks or considerations\n\nWrite in clear, professional prose. 150–250 words. No bullet lists."

	content, total, promptTok, completionTok, err := geminiclient.GenerateText(r.Context(), prompt)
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

