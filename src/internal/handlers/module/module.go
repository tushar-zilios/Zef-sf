package module

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	dbmodule "sf/src/internal/db/module"
	dbmoduleversion "sf/src/internal/db/module_version"
	geminiclient "sf/src/internal/gemini"
	"sf/src/internal/templates"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
)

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

func GetHandler(w http.ResponseWriter, r *http.Request) {
	serviceID := r.URL.Query().Get("service_id")
	if serviceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}
	modules, err := dbmodule.GetByService(r.Context(), serviceID)
	if err != nil {
		utils.WriteJSON(w, http.StatusOK, []*dbmodule.Module{})
		return
	}
	utils.WriteJSON(w, http.StatusOK, modules)
}

func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServiceID           string `json:"service_id"`
		SummaryContent      string `json:"summary_content"`
		CodingConvention    string `json:"coding_convention"`
		Features            string `json:"features"`
		FeatureDependencies string `json:"feature_dependencies"`
		Comment             string `json:"comment"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.ServiceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}

	if !geminiclient.Available() || req.SummaryContent == "" {
		utils.WriteJSON(w, http.StatusCreated, []*dbmodule.Module{})
		return
	}

	existing, _ := dbmodule.GetByService(r.Context(), req.ServiceID)
	isRevision := len(existing) > 0 || req.Comment != ""
	prevStr := ""
	if len(existing) > 0 {
		prevStr = dbmodule.MarshalModules(existing)
	}

	prompt, err := templates.RenderModules(templates.ModulesData{
		Summary:             req.SummaryContent,
		CodingConvention:    req.CodingConvention,
		Features:            req.Features,
		FeatureDependencies: req.FeatureDependencies,
		IsRevision:          isRevision,
		PrevModulesStr:      prevStr,
		Comment:             req.Comment,
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "template render failed: "+err.Error())
		return
	}

	rawText, total, err := geminiclient.GenerateJSON(r.Context(), prompt)
	if err != nil {
		log.Printf("[Modules] gemini error: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}
	rawText = extractJSON(rawText)

	var parsed struct {
		Modules []struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			ModuleType  string   `json:"module_type"`
			FeatureIDs  []string `json:"feature_ids"`
		} `json:"modules"`
	}
	if err := json.Unmarshal([]byte(rawText), &parsed); err != nil {
		log.Printf("[Modules] json unmarshal error: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "failed to parse gemini response: "+err.Error())
		return
	}

	contentRaw, _ := json.Marshal(parsed)

	for _, mod := range parsed.Modules {
		m, err := dbmodule.Upsert(r.Context(), dbmodule.CreateParams{
			ServiceID:   req.ServiceID,
			Name:        mod.Name,
			Description: mod.Description,
			ModuleType:  mod.ModuleType,
			Status:      "generated",
			PromptUsed:  prompt,
			TotalTokens: &total,
			Model:       "gemini",
		})
		if err != nil {
			log.Printf("[Modules] upsert error for %s: %v", mod.Name, err)
			continue
		}
		if err := dbmodule.UpsertFeatures(r.Context(), m.ModuleID, req.ServiceID, mod.FeatureIDs); err != nil {
			log.Printf("[Modules] feature upsert error for %s: %v", mod.Name, err)
		}
		changeReason := "initial"
		if m.Version > 1 {
			changeReason = "regenerated"
		}
		if req.Comment != "" {
			changeReason = "user_comment"
		}
		dbmoduleversion.Create(r.Context(), dbmoduleversion.CreateParams{
			ModuleID:     m.ModuleID,
			ServiceID:    req.ServiceID,
			Content:      contentRaw,
			Version:      m.Version,
			ChangeReason: changeReason,
			TotalTokens:  &total,
			Model:        "gemini",
		})
	}

	result, err := dbmodule.GetByService(r.Context(), req.ServiceID)
	if err != nil {
		utils.WriteJSON(w, http.StatusCreated, []*dbmodule.Module{})
		return
	}
	utils.WriteJSON(w, http.StatusCreated, result)
}

func ApproveHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	m, err := dbmodule.Approve(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, m)
}

func ListVersionsHandler(w http.ResponseWriter, r *http.Request) {
	moduleID := r.URL.Query().Get("module_id")
	if moduleID == "" {
		utils.WriteError(w, http.StatusBadRequest, "module_id is required")
		return
	}
	versions, err := dbmoduleversion.ListByModule(r.Context(), moduleID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, versions)
}
