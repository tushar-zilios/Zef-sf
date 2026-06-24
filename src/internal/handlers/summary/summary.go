package summary

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	dbsummary "sf/src/internal/db/summary"
	dbversion "sf/src/internal/db/summary_version"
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

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" || req.Description == "" {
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

	content, total, promptTok, completionTok, err := callGemini(r.Context(), apiKey, prompt)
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

	s, err := dbsummary.Create(r.Context(), dbsummary.CreateParams{
		ServiceID:        req.ServiceID,
		Content:          content,
		Status:           "generated",
		PromptUsed:       prompt,
		TotalTokens:      &total,
		PromptTokens:     &promptTok,
		CompletionTokens: &completionTok,
		Model:            "gemini",
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if req.Comment != "" {
		dbversion.Create(r.Context(), dbversion.CreateParams{
			SummaryID:    s.SummaryID,
			Content:      s.Content,
			Version:      s.Version,
			ChangeReason: "user_comment",
			PromptUsed:   prompt,
			TotalTokens:  &total,
			Model:        "gemini",
		})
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

// ── Gemini ───────────────────────────────────────────────────────────────────

type geminiRequest struct {
	Contents []geminiContent `json:"contents"`
}
type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}
type geminiPart struct {
	Text string `json:"text"`
}
type geminiResponse struct {
	Candidates []struct {
		Content geminiContent `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
}

func callGemini(ctx context.Context, apiKey, prompt string) (content string, total, promptTok, completionTok int, err error) {
	body, _ := json.Marshal(geminiRequest{
		Contents: []geminiContent{{Parts: []geminiPart{{Text: prompt}}}},
	})
	model := os.Getenv("GEMINI_MODEL")
	if model == "" {
		model = "gemini-2.5-flash"
	}
	url := "https://generativelanguage.googleapis.com/v1beta/models/" + model + ":generateContent?key=" + apiKey
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", 0, 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", 0, 0, 0, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", 0, 0, 0, fmt.Errorf("gemini %d: %s", resp.StatusCode, string(raw))
	}

	var gr geminiResponse
	if err := json.Unmarshal(raw, &gr); err != nil {
		return "", 0, 0, 0, err
	}
	if len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return "", 0, 0, 0, fmt.Errorf("empty gemini response")
	}
	return gr.Candidates[0].Content.Parts[0].Text,
		gr.UsageMetadata.TotalTokenCount,
		gr.UsageMetadata.PromptTokenCount,
		gr.UsageMetadata.CandidatesTokenCount,
		nil
}
