package apiendpoint

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type APIEndpoint struct {
	APIEndpointID  string          `json:"api_endpoint_id"`
	ServiceID      string          `json:"service_id"`
	Path           string          `json:"path"`
	Method         string          `json:"method"`
	Summary        *string         `json:"summary,omitempty"`
	Description    *string         `json:"description,omitempty"`
	Version        int             `json:"version"`
	Status         string          `json:"status"`
	IsActive       bool            `json:"is_active"`
	RequestSchema  json.RawMessage `json:"request_schema,omitempty"`
	ResponseSchema json.RawMessage `json:"response_schema,omitempty"`
	AuthRequired   bool            `json:"auth_required"`
	Tags           json.RawMessage `json:"tags,omitempty"`
	TotalTokens    *int            `json:"total_tokens,omitempty"`
	CostUSD        *float64        `json:"cost_usd,omitempty"`
	Model          *string         `json:"model,omitempty"`
	PromptUsed     *string         `json:"prompt_used,omitempty"`
	CreatedAt      string          `json:"created_at"`
	UpdatedAt      string          `json:"updated_at"`
	IsApproved     bool            `json:"is_approved"`
}

type CreateParams struct {
	ServiceID      string
	Path           string
	Method         string
	Summary        string
	Description    string
	Status         string
	RequestSchema  json.RawMessage
	ResponseSchema json.RawMessage
	AuthRequired   bool
	Tags           json.RawMessage
	TotalTokens    *int
	CostUSD        *float64
	Model          string
	PromptUsed     string
}

func GetByService(ctx context.Context, serviceID string) ([]*APIEndpoint, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT api_endpoint_id, project_id, path, method, summary, description,
		        version, status, is_active, request_schema, response_schema,
		        auth_required, tags, total_tokens, cost_usd, model, prompt_used,
		        created_at, updated_at, COALESCE(is_approved, false)
		 FROM public.api_endpoints
		 WHERE project_id = $1 AND is_active = true
		 ORDER BY path, method`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var endpoints []*APIEndpoint
	for rows.Next() {
		e := &APIEndpoint{}
		if err := rows.Scan(
			&e.APIEndpointID, &e.ServiceID, &e.Path, &e.Method,
			&e.Summary, &e.Description, &e.Version, &e.Status, &e.IsActive,
			&e.RequestSchema, &e.ResponseSchema, &e.AuthRequired, &e.Tags,
			&e.TotalTokens, &e.CostUSD, &e.Model, &e.PromptUsed,
			&e.CreatedAt, &e.UpdatedAt, &e.IsApproved,
		); err != nil {
			return nil, err
		}
		endpoints = append(endpoints, e)
	}
	if endpoints == nil {
		endpoints = []*APIEndpoint{}
	}
	return endpoints, nil
}

func Upsert(ctx context.Context, p CreateParams) (*APIEndpoint, error) {
	pool := db.GetPool()
	e := &APIEndpoint{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.api_endpoints
		   (project_id, path, method, summary, description, status,
		    request_schema, response_schema, auth_required, tags,
		    total_tokens, cost_usd, model, prompt_used, is_active)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, true)
		 ON CONFLICT (project_id, path, method) DO UPDATE SET
		   summary         = EXCLUDED.summary,
		   description     = EXCLUDED.description,
		   status          = EXCLUDED.status,
		   request_schema  = EXCLUDED.request_schema,
		   response_schema = EXCLUDED.response_schema,
		   auth_required   = EXCLUDED.auth_required,
		   tags            = EXCLUDED.tags,
		   total_tokens    = EXCLUDED.total_tokens,
		   cost_usd        = EXCLUDED.cost_usd,
		   model           = EXCLUDED.model,
		   prompt_used     = EXCLUDED.prompt_used,
		   version         = public.api_endpoints.version + 1,
		   is_approved     = false,
		   is_active       = true,
		   updated_at      = now()
		 RETURNING api_endpoint_id, project_id, path, method, summary, description,
		           version, status, is_active, request_schema, response_schema,
		           auth_required, tags, total_tokens, cost_usd, model, prompt_used,
		           created_at, updated_at, COALESCE(is_approved, false)`,
		p.ServiceID, p.Path, p.Method, nullStr(p.Summary), nullStr(p.Description),
		p.Status, p.RequestSchema, p.ResponseSchema, p.AuthRequired, p.Tags,
		p.TotalTokens, p.CostUSD, nullStr(p.Model), nullStr(p.PromptUsed)).
		Scan(
			&e.APIEndpointID, &e.ServiceID, &e.Path, &e.Method,
			&e.Summary, &e.Description, &e.Version, &e.Status, &e.IsActive,
			&e.RequestSchema, &e.ResponseSchema, &e.AuthRequired, &e.Tags,
			&e.TotalTokens, &e.CostUSD, &e.Model, &e.PromptUsed,
			&e.CreatedAt, &e.UpdatedAt, &e.IsApproved,
		)
	return e, err
}

func Approve(ctx context.Context, apiEndpointID string) (*APIEndpoint, error) {
	pool := db.GetPool()
	e := &APIEndpoint{}
	err := pool.QueryRow(ctx,
		`UPDATE public.api_endpoints
		 SET is_approved = true, status = 'approved', updated_at = now()
		 WHERE api_endpoint_id = $1
		 RETURNING api_endpoint_id, project_id, path, method, summary, description,
		           version, status, is_active, request_schema, response_schema,
		           auth_required, tags, total_tokens, cost_usd, model, prompt_used,
		           created_at, updated_at, COALESCE(is_approved, false)`,
		apiEndpointID).
		Scan(
			&e.APIEndpointID, &e.ServiceID, &e.Path, &e.Method,
			&e.Summary, &e.Description, &e.Version, &e.Status, &e.IsActive,
			&e.RequestSchema, &e.ResponseSchema, &e.AuthRequired, &e.Tags,
			&e.TotalTokens, &e.CostUSD, &e.Model, &e.PromptUsed,
			&e.CreatedAt, &e.UpdatedAt, &e.IsApproved,
		)
	return e, err
}

func DeactivateByService(ctx context.Context, serviceID string) error {
	pool := db.GetPool()
	_, err := pool.Exec(ctx,
		`UPDATE public.api_endpoints SET is_active = false WHERE project_id = $1`,
		serviceID)
	return err
}

func MarshalEndpoints(endpoints []*APIEndpoint) string {
	b, err := json.Marshal(endpoints)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
