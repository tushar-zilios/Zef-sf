package module

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type Module struct {
	ModuleID          string   `json:"module_id"`
	ServiceID         string   `json:"service_id"`
	Name              string   `json:"name"`
	Description       *string  `json:"description,omitempty"`
	ModuleType        string   `json:"module_type"`
	IsOptimized       bool     `json:"is_optimized"`
	OptimizationNotes *string  `json:"optimization_notes,omitempty"`
	Version           int      `json:"version"`
	Status            string   `json:"status"`
	TotalTokens       *int     `json:"total_tokens,omitempty"`
	CostUSD           *float64 `json:"cost_usd,omitempty"`
	Model             *string  `json:"model,omitempty"`
	CreatedAt         string   `json:"created_at"`
	UpdatedAt         string   `json:"updated_at"`
	IsApproved        bool     `json:"is_approved"`
	PromptUsed        *string  `json:"prompt_used,omitempty"`
	FeatureIDs        []string `json:"feature_ids"`
}

type CreateParams struct {
	ServiceID   string
	Name        string
	Description string
	ModuleType  string
	Status      string
	PromptUsed  string
	TotalTokens *int
	Model       string
}

func GetByService(ctx context.Context, serviceID string) ([]*Module, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT module_id, service_id, name, description, module_type, is_optimized,
		        optimization_notes, version, status, total_tokens, cost_usd, model,
		        created_at, updated_at, COALESCE(is_approved, false), prompt_used
		 FROM public.modules
		 WHERE service_id = $1
		 ORDER BY name`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var modules []*Module
	for rows.Next() {
		m := &Module{}
		if err := rows.Scan(&m.ModuleID, &m.ServiceID, &m.Name, &m.Description,
			&m.ModuleType, &m.IsOptimized, &m.OptimizationNotes, &m.Version,
			&m.Status, &m.TotalTokens, &m.CostUSD, &m.Model,
			&m.CreatedAt, &m.UpdatedAt, &m.IsApproved, &m.PromptUsed); err != nil {
			return nil, err
		}
		m.FeatureIDs = getFeatureIDs(ctx, m.ModuleID)
		modules = append(modules, m)
	}
	if modules == nil {
		modules = []*Module{}
	}
	return modules, nil
}

func getFeatureIDs(ctx context.Context, moduleID string) []string {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT feature_id FROM public.module_features WHERE module_id = $1 ORDER BY feature_id`,
		moduleID)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	if ids == nil {
		return []string{}
	}
	return ids
}

// Upsert creates or updates a module by (service_id, name).
func Upsert(ctx context.Context, p CreateParams) (*Module, error) {
	pool := db.GetPool()
	m := &Module{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.modules
		   (service_id, name, description, module_type, status, prompt_used, total_tokens, model)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 ON CONFLICT (service_id, name) DO UPDATE SET
		   version     = public.modules.version + 1,
		   description = EXCLUDED.description,
		   module_type = EXCLUDED.module_type,
		   status      = EXCLUDED.status,
		   prompt_used = EXCLUDED.prompt_used,
		   total_tokens= EXCLUDED.total_tokens,
		   model       = EXCLUDED.model,
		   is_approved = false,
		   updated_at  = now()
		 RETURNING module_id, service_id, name, description, module_type, is_optimized,
		           optimization_notes, version, status, total_tokens, cost_usd, model,
		           created_at, updated_at, COALESCE(is_approved, false), prompt_used`,
		p.ServiceID, p.Name, nullStr(p.Description), p.ModuleType,
		p.Status, nullStr(p.PromptUsed), p.TotalTokens, nullStr(p.Model)).
		Scan(&m.ModuleID, &m.ServiceID, &m.Name, &m.Description,
			&m.ModuleType, &m.IsOptimized, &m.OptimizationNotes, &m.Version,
			&m.Status, &m.TotalTokens, &m.CostUSD, &m.Model,
			&m.CreatedAt, &m.UpdatedAt, &m.IsApproved, &m.PromptUsed)
	return m, err
}

func UpsertFeatures(ctx context.Context, moduleID, serviceID string, featureIDs []string) error {
	pool := db.GetPool()
	_, err := pool.Exec(ctx, `DELETE FROM public.module_features WHERE module_id = $1`, moduleID)
	if err != nil {
		return err
	}
	for _, fid := range featureIDs {
		_, err := pool.Exec(ctx,
			`INSERT INTO public.module_features (module_id, feature_id, service_id)
			 VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			moduleID, fid, serviceID)
		if err != nil {
			return err
		}
	}
	return nil
}

func Approve(ctx context.Context, moduleID string) (*Module, error) {
	pool := db.GetPool()
	m := &Module{}
	err := pool.QueryRow(ctx,
		`UPDATE public.modules SET is_approved = true, status = 'approved', updated_at = now()
		 WHERE module_id = $1
		 RETURNING module_id, service_id, name, description, module_type, is_optimized,
		           optimization_notes, version, status, total_tokens, cost_usd, model,
		           created_at, updated_at, COALESCE(is_approved, false), prompt_used`,
		moduleID).
		Scan(&m.ModuleID, &m.ServiceID, &m.Name, &m.Description,
			&m.ModuleType, &m.IsOptimized, &m.OptimizationNotes, &m.Version,
			&m.Status, &m.TotalTokens, &m.CostUSD, &m.Model,
			&m.CreatedAt, &m.UpdatedAt, &m.IsApproved, &m.PromptUsed)
	if err != nil {
		return nil, err
	}
	m.FeatureIDs = getFeatureIDs(ctx, m.ModuleID)
	return m, nil
}

// MarshalModules serializes a module list to a JSON string for prompt injection.
func MarshalModules(modules []*Module) string {
	b, err := json.Marshal(modules)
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
