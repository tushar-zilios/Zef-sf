package apiendpoint

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	dbae "sf/src/internal/db/api_endpoint"
	dbaev "sf/src/internal/db/api_endpoint_version"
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
	endpoints, err := dbae.GetByService(r.Context(), serviceID)
	if err != nil {
		utils.WriteJSON(w, http.StatusOK, []*dbae.APIEndpoint{})
		return
	}
	utils.WriteJSON(w, http.StatusOK, endpoints)
}

func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServiceID            string `json:"service_id"`
		SummaryContent       string `json:"summary_content"`
		ConventionsAPIDesign string `json:"conventions_api_design"`
		ConventionsNaming    string `json:"conventions_naming"`
		Modules              string `json:"modules"`
		Features             string `json:"features"`
		DBSchema             string `json:"db_schema"`
		Comment              string `json:"comment"`
	}
	if err := utils.ReadJSON(r, &req); err != nil || req.ServiceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}

	if !geminiclient.Available() {
		utils.WriteJSON(w, http.StatusCreated, []*dbae.APIEndpoint{})
		return
	}

	existing, _ := dbae.GetByService(r.Context(), req.ServiceID)
	isRevision := len(existing) > 0 || req.Comment != ""
	prevStr := ""
	if len(existing) > 0 {
		prevStr = dbae.MarshalEndpoints(existing)
	}

	prompt, err := templates.RenderAPIEndpoints(templates.APIEndpointsData{
		ProjectSummary:       req.SummaryContent,
		ConventionsAPIDesign: req.ConventionsAPIDesign,
		ConventionsNaming:    req.ConventionsNaming,
		Modules:              req.Modules,
		Features:             req.Features,
		DBSchema:             req.DBSchema,
		IsRevision:           isRevision,
		PrevEndpointsStr:     prevStr,
		Comment:              req.Comment,
	})
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "template render failed: "+err.Error())
		return
	}

	rawText, total, err := geminiclient.GenerateJSON(r.Context(), prompt)
	if err != nil {
		log.Printf("[APIEndpoints] gemini error: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}
	rawText = extractJSON(rawText)

	var parsed struct {
		Endpoints []struct {
			Path           string          `json:"path"`
			Method         string          `json:"method"`
			Summary        string          `json:"summary"`
			Description    string          `json:"description"`
			ModuleName     string          `json:"module_name"`
			FeatureID      *string         `json:"feature_id"`
			AuthRequired   bool            `json:"auth_required"`
			Tags           json.RawMessage `json:"tags"`
			RequestSchema  json.RawMessage `json:"request_schema"`
			ResponseSchema json.RawMessage `json:"response_schema"`
		} `json:"endpoints"`
	}
	if err := json.Unmarshal([]byte(rawText), &parsed); err != nil {
		log.Printf("[APIEndpoints] json unmarshal error: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "failed to parse gemini response: "+err.Error())
		return
	}

	// Soft-delete existing active endpoints before inserting new generation
	if err := dbae.DeactivateByService(r.Context(), req.ServiceID); err != nil {
		log.Printf("[APIEndpoints] deactivate error: %v", err)
	}

	for _, ep := range parsed.Endpoints {
		e, err := dbae.Upsert(r.Context(), dbae.CreateParams{
			ServiceID:      req.ServiceID,
			Path:           ep.Path,
			Method:         ep.Method,
			Summary:        ep.Summary,
			Description:    ep.Description,
			Status:         "generated",
			RequestSchema:  ep.RequestSchema,
			ResponseSchema: ep.ResponseSchema,
			AuthRequired:   ep.AuthRequired,
			Tags:           ep.Tags,
			TotalTokens:    &total,
			Model:          "gemini",
			PromptUsed:     prompt,
		})
		if err != nil {
			log.Printf("[APIEndpoints] upsert error for %s %s: %v", ep.Method, ep.Path, err)
			continue
		}

		changeReason := "initial"
		if e.Version > 1 {
			changeReason = "regenerated"
		}
		if req.Comment != "" {
			changeReason = "user_comment"
		}

		snapshot, _ := json.Marshal(ep)
		dbaev.Create(r.Context(), dbaev.CreateParams{
			APIEndpointID: e.APIEndpointID,
			ServiceID:     req.ServiceID,
			Snapshot:      snapshot,
			Version:       e.Version,
			ChangeReason:  changeReason,
			TotalTokens:   &total,
		})
	}

	result, err := dbae.GetByService(r.Context(), req.ServiceID)
	if err != nil {
		utils.WriteJSON(w, http.StatusCreated, []*dbae.APIEndpoint{})
		return
	}
	utils.WriteJSON(w, http.StatusCreated, result)
}

func ApproveHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	e, err := dbae.Approve(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, e)
}

func ListVersionsHandler(w http.ResponseWriter, r *http.Request) {
	apiEndpointID := r.URL.Query().Get("api_endpoint_id")
	if apiEndpointID == "" {
		utils.WriteError(w, http.StatusBadRequest, "api_endpoint_id is required")
		return
	}
	versions, err := dbaev.ListByEndpoint(r.Context(), apiEndpointID)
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
