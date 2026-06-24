package service

import (
	"context"

	"sf/src/internal/db"
)

type Service struct {
	ServiceID     string  `json:"service_id"`
	ProjectID     *string `json:"project_id,omitempty"`
	Name          string  `json:"name"`
	Description   *string `json:"description,omitempty"`
	GithubRepoURL *string `json:"github_repo_url,omitempty"`
	CreatedBy     *string `json:"created_by,omitempty"`
	Type          *string `json:"type,omitempty"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     *string `json:"updated_at,omitempty"`
}

func ListByProject(ctx context.Context, projectID string) ([]Service, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT service_id, project_id, COALESCE(name,''), description, github_repo_url, created_by, type, created_at, updated_at
		 FROM public.services WHERE project_id = $1 ORDER BY created_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Service
	for rows.Next() {
		var s Service
		if err := rows.Scan(&s.ServiceID, &s.ProjectID, &s.Name, &s.Description, &s.GithubRepoURL, &s.CreatedBy, &s.Type, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func Create(ctx context.Context, projectID, name, description, githubRepoURL, serviceType, createdBy string) (*Service, error) {
	pool := db.GetPool()
	s := &Service{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.services (project_id, name, description, github_repo_url, type, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING service_id, project_id, COALESCE(name,''), description, github_repo_url, created_by, type, created_at, updated_at`,
		nullStr(projectID), name, nullStr(description), nullStr(githubRepoURL), nullStr(serviceType), nullStr(createdBy)).
		Scan(&s.ServiceID, &s.ProjectID, &s.Name, &s.Description, &s.GithubRepoURL, &s.CreatedBy, &s.Type, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

func Update(ctx context.Context, serviceID, name, description, githubRepoURL, serviceType string) (*Service, error) {
	pool := db.GetPool()
	s := &Service{}
	err := pool.QueryRow(ctx,
		`UPDATE public.services SET name=$1, description=$2, github_repo_url=$3, type=$4, updated_at=now()
		 WHERE service_id=$5
		 RETURNING service_id, project_id, COALESCE(name,''), description, github_repo_url, created_by, type, created_at, updated_at`,
		name, nullStr(description), nullStr(githubRepoURL), nullStr(serviceType), serviceID).
		Scan(&s.ServiceID, &s.ProjectID, &s.Name, &s.Description, &s.GithubRepoURL, &s.CreatedBy, &s.Type, &s.CreatedAt, &s.UpdatedAt)
	return s, err
}

func Delete(ctx context.Context, serviceID string) error {
	pool := db.GetPool()
	_, err := pool.Exec(ctx, `DELETE FROM public.services WHERE service_id = $1`, serviceID)
	return err
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
