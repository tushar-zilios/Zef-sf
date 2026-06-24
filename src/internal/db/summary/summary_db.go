package summary

import (
	"context"

	"sf/src/internal/db"
)

type Summary struct {
	SummaryID        string   `json:"summary_id"`
	ServiceID        string   `json:"service_id"`
	Content          string   `json:"content"`
	Version          int      `json:"version"`
	Status           string   `json:"status"`
	IsActive         bool     `json:"is_active"`
	PromptUsed       *string  `json:"prompt_used,omitempty"`
	TotalTokens      *int     `json:"total_tokens,omitempty"`
	PromptTokens     *int     `json:"prompt_tokens,omitempty"`
	CompletionTokens *int     `json:"completion_tokens,omitempty"`
	CostUSD          *float64 `json:"cost_usd,omitempty"`
	Model            *string  `json:"model,omitempty"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
	IsApproved       bool     `json:"is_approved"`
}

func GetActiveByService(ctx context.Context, serviceID string) (*Summary, error) {
	pool := db.GetPool()
	s := &Summary{}
	err := pool.QueryRow(ctx,
		`SELECT summary_id, service_id, content, version, status, is_active,
		        prompt_used, total_tokens, prompt_tokens, completion_tokens,
		        cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)
		 FROM public.summaries
		 WHERE service_id = $1
		 LIMIT 1`, serviceID).
		Scan(&s.SummaryID, &s.ServiceID, &s.Content, &s.Version, &s.Status, &s.IsActive,
			&s.PromptUsed, &s.TotalTokens, &s.PromptTokens, &s.CompletionTokens,
			&s.CostUSD, &s.Model, &s.CreatedAt, &s.UpdatedAt, &s.IsApproved)
	if err != nil {
		return nil, err
	}
	return s, nil
}

type CreateParams struct {
	ServiceID        string
	Content          string
	Status           string
	PromptUsed       string
	TotalTokens      *int
	PromptTokens     *int
	CompletionTokens *int
	CostUSD          *float64
	Model            string
	ChangeReason     string // reason to store for the version being archived
}

// Upsert keeps one row per service. The previous content is archived to summary_versions first.
func Create(ctx context.Context, p CreateParams) (*Summary, error) {
	pool := db.GetPool()

	// Archive current row to summary_versions before overwriting
	var (
		oldSummaryID        string
		oldContent          string
		oldVersion          int
		oldPromptUsed       *string
		oldTotalTokens      *int
		oldModel            *string
		oldIsApproved       bool
	)
	archiveErr := pool.QueryRow(ctx,
		`SELECT summary_id, content, version, prompt_used, total_tokens, model, COALESCE(is_approved, false)
		 FROM public.summaries WHERE service_id = $1 LIMIT 1`, p.ServiceID).
		Scan(&oldSummaryID, &oldContent, &oldVersion, &oldPromptUsed, &oldTotalTokens, &oldModel, &oldIsApproved)

	changeReason := p.ChangeReason
	if changeReason == "" {
		changeReason = "regenerated"
	}

	if archiveErr == nil && oldSummaryID != "" {
		_, _ = pool.Exec(ctx,
			`INSERT INTO public.summary_versions
			   (summary_id, content, version, change_reason, prompt_used, total_tokens, model, is_approved)
			 VALUES ($1, $2, $3, $4::change_reason, $5, $6, $7::models, $8)`,
			oldSummaryID, oldContent, oldVersion, changeReason,
			oldPromptUsed, oldTotalTokens, oldModel, oldIsApproved)
	}

	s := &Summary{}

	if archiveErr == nil && oldSummaryID != "" {
		// UPDATE the single row
		err := pool.QueryRow(ctx,
			`UPDATE public.summaries SET
			   content=$1, version=version+1, status=$2, is_active=true, is_approved=false,
			   prompt_used=$3, total_tokens=$4, prompt_tokens=$5, completion_tokens=$6,
			   cost_usd=$7, model=$8, updated_at=now()
			 WHERE service_id=$9
			 RETURNING summary_id, service_id, content, version, status, is_active,
			           prompt_used, total_tokens, prompt_tokens, completion_tokens,
			           cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
			p.Content, p.Status, nullStr(p.PromptUsed),
			p.TotalTokens, p.PromptTokens, p.CompletionTokens, p.CostUSD, nullStr(p.Model),
			p.ServiceID).
			Scan(&s.SummaryID, &s.ServiceID, &s.Content, &s.Version, &s.Status, &s.IsActive,
				&s.PromptUsed, &s.TotalTokens, &s.PromptTokens, &s.CompletionTokens,
				&s.CostUSD, &s.Model, &s.CreatedAt, &s.UpdatedAt, &s.IsApproved)
		return s, err
	}

	// INSERT first row for this service
	err := pool.QueryRow(ctx,
		`INSERT INTO public.summaries
		   (service_id, content, version, status, is_active, prompt_used, total_tokens, prompt_tokens, completion_tokens, cost_usd, model)
		 VALUES ($1, $2, 1, $3, true, $4, $5, $6, $7, $8, $9)
		 RETURNING summary_id, service_id, content, version, status, is_active,
		           prompt_used, total_tokens, prompt_tokens, completion_tokens,
		           cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
		p.ServiceID, p.Content, p.Status, nullStr(p.PromptUsed),
		p.TotalTokens, p.PromptTokens, p.CompletionTokens, p.CostUSD, nullStr(p.Model)).
		Scan(&s.SummaryID, &s.ServiceID, &s.Content, &s.Version, &s.Status, &s.IsActive,
			&s.PromptUsed, &s.TotalTokens, &s.PromptTokens, &s.CompletionTokens,
			&s.CostUSD, &s.Model, &s.CreatedAt, &s.UpdatedAt, &s.IsApproved)
	return s, err
}

func Approve(ctx context.Context, summaryID string) (*Summary, error) {
	pool := db.GetPool()
	s := &Summary{}
	err := pool.QueryRow(ctx,
		`UPDATE public.summaries SET is_approved=true, status='approved', updated_at=now()
		 WHERE summary_id=$1
		 RETURNING summary_id, service_id, content, version, status, is_active,
		           prompt_used, total_tokens, prompt_tokens, completion_tokens,
		           cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
		summaryID).
		Scan(&s.SummaryID, &s.ServiceID, &s.Content, &s.Version, &s.Status, &s.IsActive,
			&s.PromptUsed, &s.TotalTokens, &s.PromptTokens, &s.CompletionTokens,
			&s.CostUSD, &s.Model, &s.CreatedAt, &s.UpdatedAt, &s.IsApproved)
	return s, err
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
