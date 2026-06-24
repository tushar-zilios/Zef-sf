package featurelist

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type Feature struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
	Category    string `json:"category"`
}

type Snapshot struct {
	Features []Feature `json:"features"`
}

type FeatureList struct {
	FeatureListID string          `json:"feature_list_id"`
	ProjectID     string          `json:"project_id"`
	Version       int             `json:"version"`
	Snapshot      json.RawMessage `json:"snapshot"`
	Status        string          `json:"status"`
	IsActive      bool            `json:"is_active"`
	PromptUsed    *string         `json:"prompt_used,omitempty"`
	TotalTokens   *int            `json:"total_tokens,omitempty"`
	CostUSD       *float64        `json:"cost_usd,omitempty"`
	Model         *string         `json:"model,omitempty"`
	CreatedAt     string          `json:"created_at"`
	UpdatedAt     string          `json:"updated_at"`
	IsApproved    bool            `json:"is_approved"`
}

type CreateParams struct {
	ProjectID   string
	Snapshot    json.RawMessage
	Status      string
	PromptUsed  string
	TotalTokens *int
	CostUSD     *float64
	Model       string
}

func GetActiveByProject(ctx context.Context, projectID string) (*FeatureList, error) {
	pool := db.GetPool()
	fl := &FeatureList{}
	err := pool.QueryRow(ctx,
		`SELECT feature_list_id, project_id, version, snapshot, status, is_active,
		        prompt_used, total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)
		 FROM public.feature_lists
		 WHERE project_id = $1 AND is_active = true
		 ORDER BY version DESC LIMIT 1`, projectID).
		Scan(&fl.FeatureListID, &fl.ProjectID, &fl.Version, &fl.Snapshot, &fl.Status, &fl.IsActive,
			&fl.PromptUsed, &fl.TotalTokens, &fl.CostUSD, &fl.Model, &fl.CreatedAt, &fl.UpdatedAt, &fl.IsApproved)
	if err != nil {
		return nil, err
	}
	return fl, nil
}

func Create(ctx context.Context, p CreateParams) (*FeatureList, error) {
	pool := db.GetPool()

	var maxVersion int
	_ = pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM public.feature_lists WHERE project_id = $1`, p.ProjectID).
		Scan(&maxVersion)

	_, _ = pool.Exec(ctx,
		`UPDATE public.feature_lists SET is_active = false WHERE project_id = $1 AND is_active = true`, p.ProjectID)

	snapshotJSON := p.Snapshot
	if snapshotJSON == nil {
		snapshotJSON = json.RawMessage(`{"features":[]}`)
	}

	fl := &FeatureList{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.feature_lists
		   (project_id, snapshot, version, status, is_active, prompt_used, total_tokens, cost_usd, model)
		 VALUES ($1, $2, $3, $4, true, $5, $6, $7, $8)
		 RETURNING feature_list_id, project_id, version, snapshot, status, is_active,
		           prompt_used, total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
		p.ProjectID, snapshotJSON, maxVersion+1, p.Status, nullStr(p.PromptUsed),
		p.TotalTokens, p.CostUSD, nullStr(p.Model)).
		Scan(&fl.FeatureListID, &fl.ProjectID, &fl.Version, &fl.Snapshot, &fl.Status, &fl.IsActive,
			&fl.PromptUsed, &fl.TotalTokens, &fl.CostUSD, &fl.Model, &fl.CreatedAt, &fl.UpdatedAt, &fl.IsApproved)
	return fl, err
}

func Approve(ctx context.Context, featureListID string) (*FeatureList, error) {
	pool := db.GetPool()
	fl := &FeatureList{}
	err := pool.QueryRow(ctx,
		`UPDATE public.feature_lists SET is_approved = true, status = 'approved', updated_at = now()
		 WHERE feature_list_id = $1
		 RETURNING feature_list_id, project_id, version, snapshot, status, is_active,
		           prompt_used, total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
		featureListID).
		Scan(&fl.FeatureListID, &fl.ProjectID, &fl.Version, &fl.Snapshot, &fl.Status, &fl.IsActive,
			&fl.PromptUsed, &fl.TotalTokens, &fl.CostUSD, &fl.Model, &fl.CreatedAt, &fl.UpdatedAt, &fl.IsApproved)
	return fl, err
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
