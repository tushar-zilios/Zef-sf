package codingconventionversion

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type CodingConventionVersion struct {
	CodingConventionVersionID string          `json:"coding_convention_version_id"`
	CodingConventionID        string          `json:"coding_convention_id"`
	ProjectID                 string          `json:"project_id"`
	Content                   json.RawMessage `json:"content"`
	Version                   int             `json:"version"`
	ChangeReason              *string         `json:"change_reason,omitempty"`
	TotalTokens               *int            `json:"total_tokens,omitempty"`
	CostUSD                   *float64        `json:"cost_usd,omitempty"`
	Model                     *string         `json:"model,omitempty"`
	CreatedAt                 string          `json:"created_at"`
	IsApproved                bool            `json:"is_approved"`
	IsActive                  bool            `json:"is_active"`
}

type CreateParams struct {
	CodingConventionID string
	ProjectID          string
	Content            json.RawMessage
	Version            int
	ChangeReason       string
	TotalTokens        *int
	CostUSD            *float64
	Model              string
}

func Create(ctx context.Context, p CreateParams) (*CodingConventionVersion, error) {
	pool := db.GetPool()

	_, _ = pool.Exec(ctx,
		`UPDATE public.coding_convention_versions SET is_active = false WHERE coding_convention_id = $1`,
		p.CodingConventionID)

	v := &CodingConventionVersion{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.coding_convention_versions
		   (coding_convention_id, project_id, content, version, change_reason, total_tokens, cost_usd, model, is_active)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true)
		 RETURNING coding_convention_version_id, coding_convention_id, project_id, content, version,
		           change_reason, total_tokens, cost_usd, model, created_at, COALESCE(is_approved, false), is_active`,
		p.CodingConventionID, p.ProjectID, p.Content, p.Version,
		nullStr(p.ChangeReason), p.TotalTokens, p.CostUSD, nullStr(p.Model)).
		Scan(&v.CodingConventionVersionID, &v.CodingConventionID, &v.ProjectID, &v.Content, &v.Version,
			&v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt, &v.IsApproved, &v.IsActive)
	return v, err
}

func ListByCodingConvention(ctx context.Context, conventionID string) ([]CodingConventionVersion, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT coding_convention_version_id, coding_convention_id, project_id, content, version,
		        change_reason, total_tokens, cost_usd, model, created_at, COALESCE(is_approved, false), is_active
		 FROM public.coding_convention_versions
		 WHERE coding_convention_id = $1
		 ORDER BY version DESC`, conventionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []CodingConventionVersion
	for rows.Next() {
		var v CodingConventionVersion
		if err := rows.Scan(&v.CodingConventionVersionID, &v.CodingConventionID, &v.ProjectID, &v.Content, &v.Version,
			&v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt, &v.IsApproved, &v.IsActive); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []CodingConventionVersion{}
	}
	return versions, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
