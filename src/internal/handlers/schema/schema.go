package schema

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"text/template"

	dbschema "sf/src/internal/db/schema"
	geminiclient "sf/src/internal/gemini"
	models "sf/src/internal/models/schema"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
)

func GetHandler(w http.ResponseWriter, r *http.Request) {
	serviceID := r.URL.Query().Get("service_id")
	if serviceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}
	tables, err := dbschema.GetActiveByService(r.Context(), serviceID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, tables)
}

func GenerateHandler(w http.ResponseWriter, r *http.Request) {
	var req models.GenerateRequest
	if err := utils.ReadJSON(r, &req); err != nil || req.ServiceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}

	if !geminiclient.Available() {
		utils.WriteError(w, http.StatusServiceUnavailable, "gemini not configured")
		return
	}

	existing, _ := dbschema.GetActiveByService(r.Context(), req.ServiceID)
	if len(existing) > 0 {
		req.IsRevision = true
		snap, _ := json.Marshal(map[string]any{"tables": existing})
		req.PrevSchemaStr = string(snap)
	}

	prompt, err := buildPrompt(req)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "failed to build prompt: "+err.Error())
		return
	}

	rawText, totalTokens, _, _, err := geminiclient.GenerateText(r.Context(), prompt)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "gemini call failed: "+err.Error())
		return
	}

	cleaned := extractJSON(rawText)

	var schemaResp models.GeminiSchemaResponse
	if err := json.Unmarshal([]byte(cleaned), &schemaResp); err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "failed to parse gemini response: "+err.Error())
		return
	}

	modelName := "gemini"
	tables, err := dbschema.CreateBatch(r.Context(), req.ServiceID, schemaResp.Tables,
		prompt, modelName, &totalTokens, nil)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "failed to save schema: "+err.Error())
		return
	}

	_ = dbschema.CreateVersionFromTables(r.Context(), req.ServiceID, schemaResp.Tables,
		1, req.Comment, modelName, &totalTokens, nil)

	utils.WriteJSON(w, http.StatusCreated, tables)
}

func ApproveHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	t, err := dbschema.Approve(r.Context(), id)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, t)
}

func ListVersionsHandler(w http.ResponseWriter, r *http.Request) {
	serviceID := r.URL.Query().Get("service_id")
	if serviceID == "" {
		utils.WriteError(w, http.StatusBadRequest, "service_id is required")
		return
	}
	versions, err := dbschema.ListVersions(r.Context(), serviceID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	utils.WriteJSON(w, http.StatusOK, versions)
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
		s = strings.TrimSpace(s)
	}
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

const schemaPromptTmpl = `You are a senior database architect. Your job is to design a complete relational database schema for a project based on its features and conventions.

## Project Context

### Project Summary
{{.ProjectSummary}}

### Coding Conventions — Data Modeling
{{.ConventionsDataModeling}}

### Coding Conventions — Naming
{{.ConventionsNaming}}

### Coding Conventions — Security
{{.ConventionsSecurityGuidelines}}

### Modules
// Each module object has: module_id, name, description, module_type
{{.Modules}}

### Features
// Each feature object has: id, title, description, is_mvp
{{.Features}}
{{if .IsRevision}}
## Current Schema

{{.PrevSchemaStr}}

## Change Request

{{.Comment}}

## Task

Revise the schema based on the change request. Preserve all tables and columns not addressed by the change request exactly as they appear.
{{else}}
## Task

Design a complete relational database schema for this project. The schema must:

1. Cover all data persistence requirements implied by the features
2. Follow the data modeling and naming conventions provided
3. Normalize data appropriately — avoid redundant columns, prefer foreign keys over duplicated data
4. Apply the correct column types from the allowed list below
5. Mark columns as indexed where they will be used in WHERE, ORDER BY, or JOIN clauses
6. Every table must have a primary key column, created_at and updated_at timestamp columns
{{end}}

## Allowed Column Types

Use ONLY these values for "column_type". Use "custom" + "custom_type" for enums or domain types:

- "uuid" — primary keys, foreign keys
- "text" — unbounded strings
- "varchar" — bounded strings
- "integer" — whole numbers
- "bigint" — large whole numbers
- "boolean" — true/false flags
- "jsonb" — unstructured JSON data
- "timestamp" — date and time
- "date" — date only
- "numeric" — precise decimals (money)
- "float" — approximate decimals
- "bytea" — binary data
- "custom" — enums (set "custom_type" to the type name)

## Rules

- "module_name" must exactly match a name from the modules list
- Every table must have exactly one column where "is_primary_key" is true
- "sort_order" starts at 1: primary key first, foreign keys second, domain columns next, timestamps last
- Return ONLY the JSON below — no markdown, no code fences, no preamble

## Output Format

{
  "tables": [
    {
      "table_name": "<snake_case plural>",
      "description": "<one sentence>",
      "feature_id": "<feature id or null>",
      "module_name": "<module name>",
      "columns": [
        {
          "column_name": "<snake_case>",
          "column_type": "<allowed type>",
          "custom_type": "<type name or null>",
          "is_nullable": <true|false>,
          "is_primary_key": <true|false>,
          "is_unique": <true|false>,
          "is_indexed": <true|false>,
          "default_value": "<string or null>",
          "foreign_key_table": "<table name or null>",
          "foreign_key_col": "<column name or null>",
          "description": "<one sentence>",
          "sort_order": <integer starting from 1>
        }
      ]
    }
  ]
}`

func buildPrompt(req models.GenerateRequest) (string, error) {
	tmpl, err := template.New("schema").Parse(schemaPromptTmpl)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, req); err != nil {
		return "", err
	}
	return buf.String(), nil
}
