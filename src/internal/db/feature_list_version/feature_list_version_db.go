package featurelistversion

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type FeatureListVersion struct {
	FeatureListVersionID string          `json:"feature_list_version_id"`
	FeatureListID        string          `json:"feature_list_id"`
	ProjectID            string          `json:"project_id"`
	Snapshot             json.RawMessage `json:"snapshot"`
	Version              int             `json:"version"`
	ChangeReason         *string         `json:"change_reason,omitempty"`
	PromptUsed           *string         `json:"prompt_used,omitempty"`
	TotalTokens          *int            `json:"total_tokens,omitempty"`
	CostUSD              *float64        `json:"cost_usd,omitempty"`
	Model                *string         `json:"model,omitempty"`
	CreatedAt            string          `json:"created_at"`
	IsApproved           bool            `json:"is_approved"`
	IsActive             bool            `json:"is_active"`
}

type CreateParams struct {
	FeatureListID string
	ProjectID     string
	Snapshot      json.RawMessage
	Version       int
	ChangeReason  string
	PromptUsed    string
	TotalTokens   *int
	CostUSD       *float64
	Model         string
}

func Create(ctx context.Context, p CreateParams) (*FeatureListVersion, error) {
	pool := db.GetPool()

	// Deactivate all previous versions for this feature list
	_, _ = pool.Exec(ctx,
		`UPDATE public.feature_list_versions SET is_active = false WHERE feature_list_id = $1`,
		p.FeatureListID)

	v := &FeatureListVersion{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.feature_list_versions
		   (feature_list_id, project_id, snapshot, version, change_reason, prompt_used, total_tokens, cost_usd, model, is_active)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, true)
		 RETURNING feature_list_version_id, feature_list_id, project_id, snapshot, version,
		           change_reason, prompt_used, total_tokens, cost_usd, model, created_at, COALESCE(is_approved, false), is_active`,
		p.FeatureListID, p.ProjectID, p.Snapshot, p.Version,
		nullStr(p.ChangeReason), nullStr(p.PromptUsed), p.TotalTokens, p.CostUSD, nullStr(p.Model)).
		Scan(&v.FeatureListVersionID, &v.FeatureListID, &v.ProjectID, &v.Snapshot, &v.Version,
			&v.ChangeReason, &v.PromptUsed, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt, &v.IsApproved, &v.IsActive)
	return v, err
}

func ListByFeatureList(ctx context.Context, featureListID string) ([]FeatureListVersion, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT feature_list_version_id, feature_list_id, project_id, snapshot, version,
		        change_reason, prompt_used, total_tokens, cost_usd, model, created_at, COALESCE(is_approved, false), is_active
		 FROM public.feature_list_versions
		 WHERE feature_list_id = $1
		 ORDER BY version DESC`, featureListID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []FeatureListVersion
	for rows.Next() {
		var v FeatureListVersion
		if err := rows.Scan(&v.FeatureListVersionID, &v.FeatureListID, &v.ProjectID, &v.Snapshot, &v.Version,
			&v.ChangeReason, &v.PromptUsed, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt, &v.IsApproved, &v.IsActive); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []FeatureListVersion{}
	}
	return versions, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
