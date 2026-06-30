package apiendpointversion

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type APIEndpointVersion struct {
	APIEndpointVersionID string          `json:"api_endpoint_version_id"`
	APIEndpointID        string          `json:"api_endpoint_id"`
	ServiceID            string          `json:"service_id"`
	Snapshot             json.RawMessage `json:"snapshot"`
	Version              int             `json:"version"`
	ChangeReason         *string         `json:"change_reason,omitempty"`
	TotalTokens          *int            `json:"total_tokens,omitempty"`
	CostUSD              *float64        `json:"cost_usd,omitempty"`
	CreatedAt            string          `json:"created_at"`
	IsApproved           bool            `json:"is_approved"`
}

type CreateParams struct {
	APIEndpointID string
	ServiceID     string
	Snapshot      json.RawMessage
	Version       int
	ChangeReason  string
	TotalTokens   *int
	CostUSD       *float64
}

func Create(ctx context.Context, p CreateParams) (*APIEndpointVersion, error) {
	pool := db.GetPool()
	v := &APIEndpointVersion{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.api_endpoint_versions
		   (api_endpoint_id, project_id, snapshot, version, change_reason, total_tokens, cost_usd)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING api_endpoint_version_id, api_endpoint_id, project_id, snapshot,
		           version, change_reason, total_tokens, cost_usd, created_at, COALESCE(is_approved, false)`,
		p.APIEndpointID, p.ServiceID, p.Snapshot, p.Version,
		nullStr(p.ChangeReason), p.TotalTokens, p.CostUSD).
		Scan(&v.APIEndpointVersionID, &v.APIEndpointID, &v.ServiceID, &v.Snapshot,
			&v.Version, &v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.CreatedAt, &v.IsApproved)
	return v, err
}

func ListByEndpoint(ctx context.Context, apiEndpointID string) ([]APIEndpointVersion, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT api_endpoint_version_id, api_endpoint_id, project_id, snapshot,
		        version, change_reason, total_tokens, cost_usd, created_at, COALESCE(is_approved, false)
		 FROM public.api_endpoint_versions
		 WHERE api_endpoint_id = $1
		 ORDER BY version DESC`, apiEndpointID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []APIEndpointVersion
	for rows.Next() {
		var v APIEndpointVersion
		if err := rows.Scan(&v.APIEndpointVersionID, &v.APIEndpointID, &v.ServiceID, &v.Snapshot,
			&v.Version, &v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.CreatedAt, &v.IsApproved); err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []APIEndpointVersion{}
	}
	return versions, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
