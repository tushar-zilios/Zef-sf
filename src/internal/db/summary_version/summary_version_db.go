package summaryversion

import (
	"context"

	"sf/src/internal/db"
)

type SummaryVersion struct {
	SummaryVersionID string   `json:"summary_version_id"`
	SummaryID        string   `json:"summary_id"`
	Content          string   `json:"content"`
	Version          int      `json:"version"`
	ChangeReason     string   `json:"change_reason"`
	PromptUsed       string   `json:"prompt_used"`
	TotalTokens      *int     `json:"total_tokens,omitempty"`
	CostUSD          *float64 `json:"cost_usd,omitempty"`
	Model            string   `json:"model"`
	CreatedAt        string   `json:"created_at"`
	IsApproved       bool     `json:"is_approved"`
}

type CreateParams struct {
	SummaryID    string
	Content      string
	Version      int
	ChangeReason string
	PromptUsed   string
	TotalTokens  *int
	CostUSD      *float64
	Model        string
}

func Create(ctx context.Context, p CreateParams) (*SummaryVersion, error) {
	pool := db.GetPool()
	v := &SummaryVersion{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.summary_versions
		   (summary_id, content, version, change_reason, prompt_used, total_tokens, cost_usd, model)
		 VALUES ($1, $2, $3, $4::change_reason, $5, $6, $7, $8::models)
		 RETURNING summary_version_id, summary_id, content, version, change_reason,
		           prompt_used, total_tokens, cost_usd, model, created_at, is_approved`,
		p.SummaryID, p.Content, p.Version, p.ChangeReason,
		p.PromptUsed, p.TotalTokens, p.CostUSD, p.Model).
		Scan(&v.SummaryVersionID, &v.SummaryID, &v.Content, &v.Version, &v.ChangeReason,
			&v.PromptUsed, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt, &v.IsApproved)
	return v, err
}

func ListBySummary(ctx context.Context, summaryID string) ([]SummaryVersion, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT summary_version_id, summary_id, content, version, change_reason,
		        prompt_used, total_tokens, cost_usd, model, created_at, is_approved
		 FROM public.summary_versions
		 WHERE summary_id = $1
		 ORDER BY version DESC`, summaryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var versions []SummaryVersion
	for rows.Next() {
		var v SummaryVersion
		if err := rows.Scan(&v.SummaryVersionID, &v.SummaryID, &v.Content, &v.Version, &v.ChangeReason,
			&v.PromptUsed, &v.TotalTokens, &v.CostUSD, &v.Model, &v.CreatedAt, &v.IsApproved); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []SummaryVersion{}
	}
	return versions, nil
}
