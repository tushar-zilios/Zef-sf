package codingconvention

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
)

type CodingConventionContent struct {
	TechStack              json.RawMessage `json:"tech_stack,omitempty"`
	Architecture           json.RawMessage `json:"architecture,omitempty"`
	FolderStructure        json.RawMessage `json:"folder_structure,omitempty"`
	NamingConventions      json.RawMessage `json:"naming_conventions,omitempty"`
	APIDesign              json.RawMessage `json:"api_design,omitempty"`
	DataModeling           json.RawMessage `json:"data_modeling,omitempty"`
	ErrorHandling          json.RawMessage `json:"error_handling,omitempty"`
	Logging                json.RawMessage `json:"logging,omitempty"`
	TestingStrategy        json.RawMessage `json:"testing_strategy,omitempty"`
	LintingAndFormatting   json.RawMessage `json:"linting_and_formatting,omitempty"`
	SecurityGuidelines     json.RawMessage `json:"security_guidelines,omitempty"`
	PerformanceRules       json.RawMessage `json:"performance_rules,omitempty"`
	EnvironmentAndSecrets  json.RawMessage `json:"environment_and_secrets,omitempty"`
	DependencyManagement   json.RawMessage `json:"dependency_management,omitempty"`
	CICD                   json.RawMessage `json:"cicd,omitempty"`
	BranchingStrategy      json.RawMessage `json:"branching_strategy,omitempty"`
	DocumentationRules     json.RawMessage `json:"documentation_rules,omitempty"`
	CodeReviewGuidelines   json.RawMessage `json:"code_review_guidelines,omitempty"`
}

type CodingConvention struct {
	CodingConventionID string                   `json:"coding_convention_id"`
	ProjectID          string                   `json:"project_id"`
	Version            int                      `json:"version"`
	Status             string                   `json:"status"`
	PromptUsed         *string                  `json:"prompt_used,omitempty"`
	TotalTokens        *int                     `json:"total_tokens,omitempty"`
	CostUSD            *float64                 `json:"cost_usd,omitempty"`
	Model              *string                  `json:"model,omitempty"`
	CreatedAt          string                   `json:"created_at"`
	UpdatedAt          string                   `json:"updated_at"`
	IsApproved         bool                     `json:"is_approved"`
	Content            *CodingConventionContent `json:"content,omitempty"`
}

type CreateParams struct {
	ProjectID   string
	Status      string
	PromptUsed  string
	TotalTokens *int
	CostUSD     *float64
	Model       string
}

func GetByProject(ctx context.Context, projectID string) (*CodingConvention, error) {
	pool := db.GetPool()
	cc := &CodingConvention{}
	err := pool.QueryRow(ctx,
		`SELECT coding_convention_id, project_id, version, status,
		        prompt_used, total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)
		 FROM public.coding_conventions
		 WHERE project_id = $1`, projectID).
		Scan(&cc.CodingConventionID, &cc.ProjectID, &cc.Version, &cc.Status,
			&cc.PromptUsed, &cc.TotalTokens, &cc.CostUSD, &cc.Model,
			&cc.CreatedAt, &cc.UpdatedAt, &cc.IsApproved)
	if err != nil {
		return nil, err
	}
	// fetch content
	content, err := getContent(ctx, cc.CodingConventionID)
	if err == nil {
		cc.Content = content
	}
	return cc, nil
}

func getContent(ctx context.Context, conventionID string) (*CodingConventionContent, error) {
	pool := db.GetPool()
	c := &CodingConventionContent{}
	err := pool.QueryRow(ctx,
		`SELECT tech_stack, architecture, folder_structure, naming_conventions,
		        api_design, data_modeling, error_handling, logging,
		        testing_strategy, linting_and_formatting, security_guidelines, performance_rules,
		        environment_and_secrets, dependency_management, cicd, branching_strategy,
		        documentation_rules, code_review_guidelines
		 FROM public.coding_conventions_content
		 WHERE coding_convention_id = $1`, conventionID).
		Scan(&c.TechStack, &c.Architecture, &c.FolderStructure, &c.NamingConventions,
			&c.APIDesign, &c.DataModeling, &c.ErrorHandling, &c.Logging,
			&c.TestingStrategy, &c.LintingAndFormatting, &c.SecurityGuidelines, &c.PerformanceRules,
			&c.EnvironmentAndSecrets, &c.DependencyManagement, &c.CICD, &c.BranchingStrategy,
			&c.DocumentationRules, &c.CodeReviewGuidelines)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Upsert creates the convention row for a project if it doesn't exist, or updates it in place.
func Upsert(ctx context.Context, p CreateParams) (*CodingConvention, error) {
	pool := db.GetPool()
	cc := &CodingConvention{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.coding_conventions
		   (project_id, version, status, prompt_used, total_tokens, cost_usd, model)
		 VALUES ($1, 1, $2, $3, $4, $5, $6)
		 ON CONFLICT (project_id) DO UPDATE SET
		   version      = public.coding_conventions.version + 1,
		   status       = EXCLUDED.status,
		   prompt_used  = EXCLUDED.prompt_used,
		   total_tokens = EXCLUDED.total_tokens,
		   cost_usd     = EXCLUDED.cost_usd,
		   model        = EXCLUDED.model,
		   is_approved  = false,
		   updated_at   = now()
		 RETURNING coding_convention_id, project_id, version, status,
		           prompt_used, total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
		p.ProjectID, p.Status, nullStr(p.PromptUsed),
		p.TotalTokens, p.CostUSD, nullStr(p.Model)).
		Scan(&cc.CodingConventionID, &cc.ProjectID, &cc.Version, &cc.Status,
			&cc.PromptUsed, &cc.TotalTokens, &cc.CostUSD, &cc.Model,
			&cc.CreatedAt, &cc.UpdatedAt, &cc.IsApproved)
	return cc, err
}

// UpsertContent spreads a full 18-section JSON object into the content table.
func UpsertContent(ctx context.Context, conventionID string, raw json.RawMessage) error {
	pool := db.GetPool()
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(raw, &sections); err != nil {
		return err
	}
	get := func(key string) string {
		if v, ok := sections[key]; ok {
			return string(v)
		}
		return "null"
	}
	_, err := pool.Exec(ctx,
		`INSERT INTO public.coding_conventions_content
		   (coding_convention_content_id, coding_convention_id,
		    tech_stack, architecture, folder_structure, naming_conventions,
		    api_design, data_modeling, error_handling, logging,
		    testing_strategy, linting_and_formatting, security_guidelines, performance_rules,
		    environment_and_secrets, dependency_management, cicd, branching_strategy,
		    documentation_rules, code_review_guidelines)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
		 ON CONFLICT (coding_convention_id) DO UPDATE SET
		   tech_stack             = EXCLUDED.tech_stack,
		   architecture           = EXCLUDED.architecture,
		   folder_structure       = EXCLUDED.folder_structure,
		   naming_conventions     = EXCLUDED.naming_conventions,
		   api_design             = EXCLUDED.api_design,
		   data_modeling          = EXCLUDED.data_modeling,
		   error_handling         = EXCLUDED.error_handling,
		   logging                = EXCLUDED.logging,
		   testing_strategy       = EXCLUDED.testing_strategy,
		   linting_and_formatting = EXCLUDED.linting_and_formatting,
		   security_guidelines    = EXCLUDED.security_guidelines,
		   performance_rules      = EXCLUDED.performance_rules,
		   environment_and_secrets = EXCLUDED.environment_and_secrets,
		   dependency_management  = EXCLUDED.dependency_management,
		   cicd                   = EXCLUDED.cicd,
		   branching_strategy     = EXCLUDED.branching_strategy,
		   documentation_rules    = EXCLUDED.documentation_rules,
		   code_review_guidelines = EXCLUDED.code_review_guidelines`,
		conventionID, conventionID,
		get("tech_stack"), get("architecture"), get("folder_structure"), get("naming_conventions"),
		get("api_design"), get("data_modeling"), get("error_handling"), get("logging"),
		get("testing_strategy"), get("linting_and_formatting"), get("security_guidelines"), get("performance_rules"),
		get("environment_and_secrets"), get("dependency_management"), get("cicd"), get("branching_strategy"),
		get("documentation_rules"), get("code_review_guidelines"))
	return err
}

func Approve(ctx context.Context, conventionID string) (*CodingConvention, error) {
	pool := db.GetPool()
	cc := &CodingConvention{}
	err := pool.QueryRow(ctx,
		`UPDATE public.coding_conventions SET is_approved = true, status = 'approved', updated_at = now()
		 WHERE coding_convention_id = $1
		 RETURNING coding_convention_id, project_id, version, status,
		           prompt_used, total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false)`,
		conventionID).
		Scan(&cc.CodingConventionID, &cc.ProjectID, &cc.Version, &cc.Status,
			&cc.PromptUsed, &cc.TotalTokens, &cc.CostUSD, &cc.Model,
			&cc.CreatedAt, &cc.UpdatedAt, &cc.IsApproved)
	if err != nil {
		return nil, err
	}
	content, err := getContent(ctx, cc.CodingConventionID)
	if err == nil {
		cc.Content = content
	}
	return cc, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
