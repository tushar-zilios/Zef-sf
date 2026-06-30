package moduleversion

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type ModuleVersion struct {
	ModuleVersionID string          `json:"module_version_id"`
	ModuleID        string          `json:"module_id"`
	ServiceID       string          `json:"service_id"`
	Content         json.RawMessage `json:"content"`
	Version         int             `json:"version"`
	ChangeReason    *string         `json:"change_reason,omitempty"`
	TotalTokens     *int            `json:"total_tokens,omitempty"`
	CostUSD         *float64        `json:"cost_usd,omitempty"`
	Model           *string         `json:"model,omitempty"`
	CreatedAt       string          `json:"created_at"`
	IsApproved      bool            `json:"is_approved"`
	IsActive        bool            `json:"is_active"`
}

type CreateParams struct {
	ModuleID     string
	ServiceID    string
	Content      json.RawMessage
	Version      int
	ChangeReason string
	TotalTokens  *int
	CostUSD      *float64
	Model        string
}

func Create(ctx context.Context, p CreateParams) (*ModuleVersion, error) {
	pool := db.GetPool()

	_, _ = pool.Exec(ctx,
		`UPDATE public.module_versions SET is_active = false WHERE module_id = $1`,
		p.ModuleID)

	v := &ModuleVersion{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.module_versions
		   (module_id, service_id, content, version, change_reason, total_tokens, cost_usd, model, is_active)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true)
		 RETURNING module_version_id, module_id, service_id, content, version,
		           change_reason, total_tokens, cost_usd, model, created_at,
		           COALESCE(is_approved, false), is_active`,
		p.ModuleID, p.ServiceID, p.Content, p.Version,
		nullStr(p.ChangeReason), p.TotalTokens, p.CostUSD, nullStr(p.Model)).
		Scan(&v.ModuleVersionID, &v.ModuleID, &v.ServiceID, &v.Content, &v.Version,
			&v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt,
			&v.IsApproved, &v.IsActive)
	return v, err
}

func ListByModule(ctx context.Context, moduleID string) ([]ModuleVersion, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT module_version_id, module_id, service_id, content, version,
		        change_reason, total_tokens, cost_usd, model, created_at,
		        COALESCE(is_approved, false), is_active
		 FROM public.module_versions
		 WHERE module_id = $1
		 ORDER BY version DESC`, moduleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []ModuleVersion
	for rows.Next() {
		var v ModuleVersion
		if err := rows.Scan(&v.ModuleVersionID, &v.ModuleID, &v.ServiceID, &v.Content, &v.Version,
			&v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt,
			&v.IsApproved, &v.IsActive); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []ModuleVersion{}
	}
	return versions, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
