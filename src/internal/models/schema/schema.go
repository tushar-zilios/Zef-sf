package schema

type DbTable struct {
	DbTableID   string     `json:"db_table_id"`
	ServiceID   string     `json:"service_id"`
	TableName   string     `json:"table_name"`
	Description *string    `json:"description,omitempty"`
	Version     int        `json:"version"`
	Status      string     `json:"status"`
	IsActive    bool       `json:"is_active"`
	TotalTokens *int       `json:"total_tokens,omitempty"`
	CostUSD     *float64   `json:"cost_usd,omitempty"`
	Model       *string    `json:"model,omitempty"`
	CreatedAt   string     `json:"created_at"`
	UpdatedAt   string     `json:"updated_at"`
	IsApproved  bool       `json:"is_approved"`
	PromptUsed  *string    `json:"prompt_used,omitempty"`
	Columns     []DbColumn `json:"columns,omitempty"`
}

type DbColumn struct {
	DbColumnID      string  `json:"db_column_id"`
	DbTableID       string  `json:"db_table_id"`
	ServiceID       string  `json:"service_id"`
	ColumnName      string  `json:"column_name"`
	ColumnType      string  `json:"column_type"`
	CustomType      *string `json:"custom_type,omitempty"`
	IsNullable      bool    `json:"is_nullable"`
	IsPrimaryKey    bool    `json:"is_primary_key"`
	IsUnique        bool    `json:"is_unique"`
	IsIndexed       bool    `json:"is_indexed"`
	DefaultValue    *string `json:"default_value,omitempty"`
	ForeignKeyTable *string `json:"foreign_key_table,omitempty"`
	ForeignKeyCol   *string `json:"foreign_key_col,omitempty"`
	Description     *string `json:"description,omitempty"`
	SortOrder       *int    `json:"sort_order,omitempty"`
	CreatedAt       string  `json:"created_at"`
}

type DbTableVersion struct {
	DbTableVersionID string   `json:"db_table_version_id"`
	DbTableID        string   `json:"db_table_id"`
	ServiceID        string   `json:"service_id"`
	Snapshot         string   `json:"snapshot"`
	Version          int      `json:"version"`
	ChangeReason     *string  `json:"change_reason,omitempty"`
	TotalTokens      *int     `json:"total_tokens,omitempty"`
	CostUSD          *float64 `json:"cost_usd,omitempty"`
	CreatedAt        string   `json:"created_at"`
	IsApproved       bool     `json:"is_approved"`
}

type GeminiSchemaResponse struct {
	Tables []GeminiTable `json:"tables"`
}

type GeminiTable struct {
	TableName   string         `json:"table_name"`
	Description string         `json:"description"`
	FeatureID   *string        `json:"feature_id"`
	ModuleName  string         `json:"module_name"`
	Columns     []GeminiColumn `json:"columns"`
}

type GeminiColumn struct {
	ColumnName      string  `json:"column_name"`
	ColumnType      string  `json:"column_type"`
	CustomType      *string `json:"custom_type"`
	IsNullable      bool    `json:"is_nullable"`
	IsPrimaryKey    bool    `json:"is_primary_key"`
	IsUnique        bool    `json:"is_unique"`
	IsIndexed       bool    `json:"is_indexed"`
	DefaultValue    *string `json:"default_value"`
	ForeignKeyTable *string `json:"foreign_key_table"`
	ForeignKeyCol   *string `json:"foreign_key_col"`
	Description     string  `json:"description"`
	SortOrder       int     `json:"sort_order"`
}

type GenerateRequest struct {
	ServiceID                     string `json:"service_id"`
	ProjectSummary                string `json:"project_summary"`
	ConventionsDataModeling       string `json:"conventions_data_modeling"`
	ConventionsNaming             string `json:"conventions_naming"`
	ConventionsSecurityGuidelines string `json:"conventions_security"`
	Modules                       string `json:"modules"`
	Features                      string `json:"features"`
	IsRevision                    bool   `json:"is_revision"`
	PrevSchemaStr                 string `json:"prev_schema"`
	Comment                       string `json:"comment"`
}
