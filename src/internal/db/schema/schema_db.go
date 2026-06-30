package schema

import (
	"context"
	"encoding/json"

	"sf/src/internal/db"
	models "sf/src/internal/models/schema"
)

func GetActiveByService(ctx context.Context, serviceID string) ([]models.DbTable, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT db_table_id, service_id, table_name, description, version, status, is_active,
		        total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false), prompt_used
		 FROM public.db_tables
		 WHERE service_id = $1 AND is_active = true
		 ORDER BY table_name`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []models.DbTable
	for rows.Next() {
		var t models.DbTable
		if err := rows.Scan(&t.DbTableID, &t.ServiceID, &t.TableName, &t.Description,
			&t.Version, &t.Status, &t.IsActive, &t.TotalTokens, &t.CostUSD, &t.Model,
			&t.CreatedAt, &t.UpdatedAt, &t.IsApproved, &t.PromptUsed); err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	if tables == nil {
		tables = []models.DbTable{}
	}
	for i := range tables {
		cols, err := getColumnsByTable(ctx, tables[i].DbTableID)
		if err != nil {
			return nil, err
		}
		tables[i].Columns = cols
	}
	return tables, nil
}

func getColumnsByTable(ctx context.Context, dbTableID string) ([]models.DbColumn, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT db_column_id, db_table_id, service_id, column_name, column_type, custom_type,
		        is_nullable, is_primary_key, is_unique, is_indexed, default_value,
		        foreign_key_table, foreign_key_col, description, sort_order, created_at
		 FROM public.db_columns
		 WHERE db_table_id = $1
		 ORDER BY sort_order`, dbTableID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []models.DbColumn
	for rows.Next() {
		var c models.DbColumn
		if err := rows.Scan(&c.DbColumnID, &c.DbTableID, &c.ServiceID, &c.ColumnName, &c.ColumnType,
			&c.CustomType, &c.IsNullable, &c.IsPrimaryKey, &c.IsUnique, &c.IsIndexed,
			&c.DefaultValue, &c.ForeignKeyTable, &c.ForeignKeyCol, &c.Description,
			&c.SortOrder, &c.CreatedAt); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	if cols == nil {
		cols = []models.DbColumn{}
	}
	return cols, nil
}

func CreateBatch(ctx context.Context, serviceID string, geminiTables []models.GeminiTable,
	prompt, model string, totalTokens *int, costUSD *float64) ([]models.DbTable, error) {
	pool := db.GetPool()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`UPDATE public.db_tables SET is_active = false, updated_at = now()
		 WHERE service_id = $1 AND is_active = true`, serviceID)
	if err != nil {
		return nil, err
	}

	var result []models.DbTable
	for _, gt := range geminiTables {
		var t models.DbTable
		err = tx.QueryRow(ctx,
			`INSERT INTO public.db_tables
			   (service_id, table_name, description, status, is_active, prompt_used, total_tokens, cost_usd, model)
			 VALUES ($1, $2, $3, 'generated', true, $4, $5, $6, $7)
			 RETURNING db_table_id, service_id, table_name, description, version, status, is_active,
			           total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false), prompt_used`,
			serviceID, gt.TableName, nullStr(gt.Description),
			nullStr(prompt), totalTokens, costUSD, nullStr(model)).
			Scan(&t.DbTableID, &t.ServiceID, &t.TableName, &t.Description,
				&t.Version, &t.Status, &t.IsActive, &t.TotalTokens, &t.CostUSD, &t.Model,
				&t.CreatedAt, &t.UpdatedAt, &t.IsApproved, &t.PromptUsed)
		if err != nil {
			return nil, err
		}
		for _, gc := range gt.Columns {
			var c models.DbColumn
			err = tx.QueryRow(ctx,
				`INSERT INTO public.db_columns
				   (db_table_id, service_id, column_name, column_type, custom_type,
				    is_nullable, is_primary_key, is_unique, is_indexed, default_value,
				    foreign_key_table, foreign_key_col, description, sort_order)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
				 RETURNING db_column_id, db_table_id, service_id, column_name, column_type, custom_type,
				           is_nullable, is_primary_key, is_unique, is_indexed, default_value,
				           foreign_key_table, foreign_key_col, description, sort_order, created_at`,
				t.DbTableID, serviceID, gc.ColumnName, gc.ColumnType, gc.CustomType,
				gc.IsNullable, gc.IsPrimaryKey, gc.IsUnique, gc.IsIndexed, gc.DefaultValue,
				gc.ForeignKeyTable, gc.ForeignKeyCol, nullStr(gc.Description), gc.SortOrder).
				Scan(&c.DbColumnID, &c.DbTableID, &c.ServiceID, &c.ColumnName, &c.ColumnType,
					&c.CustomType, &c.IsNullable, &c.IsPrimaryKey, &c.IsUnique, &c.IsIndexed,
					&c.DefaultValue, &c.ForeignKeyTable, &c.ForeignKeyCol, &c.Description,
					&c.SortOrder, &c.CreatedAt)
			if err != nil {
				return nil, err
			}
			t.Columns = append(t.Columns, c)
		}
		result = append(result, t)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func Approve(ctx context.Context, dbTableID string) (*models.DbTable, error) {
	pool := db.GetPool()
	t := &models.DbTable{}
	err := pool.QueryRow(ctx,
		`UPDATE public.db_tables SET is_approved = true, status = 'approved', updated_at = now()
		 WHERE db_table_id = $1
		 RETURNING db_table_id, service_id, table_name, description, version, status, is_active,
		           total_tokens, cost_usd, model, created_at, updated_at, COALESCE(is_approved, false), prompt_used`,
		dbTableID).
		Scan(&t.DbTableID, &t.ServiceID, &t.TableName, &t.Description,
			&t.Version, &t.Status, &t.IsActive, &t.TotalTokens, &t.CostUSD, &t.Model,
			&t.CreatedAt, &t.UpdatedAt, &t.IsApproved, &t.PromptUsed)
	if err != nil {
		return nil, err
	}
	cols, _ := getColumnsByTable(ctx, dbTableID)
	t.Columns = cols
	return t, nil
}

func CreateVersionFromTables(ctx context.Context, serviceID string, tables []models.GeminiTable,
	version int, changeReason, model string, totalTokens *int, costUSD *float64) error {
	snapshot, err := json.Marshal(map[string]any{"tables": tables})
	if err != nil {
		return err
	}
	pool := db.GetPool()
	_, err = pool.Exec(ctx,
		`INSERT INTO public.db_table_versions
		   (db_table_id, service_id, snapshot, version, change_reason, total_tokens, cost_usd)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		serviceID, serviceID, snapshot, version, nullStr(changeReason), totalTokens, costUSD)
	return err
}

func ListVersions(ctx context.Context, serviceID string) ([]models.DbTableVersion, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT db_table_version_id, db_table_id, service_id, snapshot, version,
		        change_reason, total_tokens, cost_usd, created_at, COALESCE(is_approved, false)
		 FROM public.db_table_versions
		 WHERE service_id = $1
		 ORDER BY created_at DESC`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []models.DbTableVersion
	for rows.Next() {
		var v models.DbTableVersion
		var snapshotRaw []byte
		if err := rows.Scan(&v.DbTableVersionID, &v.DbTableID, &v.ServiceID, &snapshotRaw,
			&v.Version, &v.ChangeReason, &v.TotalTokens, &v.CostUSD, &v.CreatedAt, &v.IsApproved); err != nil {
			return nil, err
		}
		v.Snapshot = string(snapshotRaw)
		versions = append(versions, v)
	}
	if versions == nil {
		versions = []models.DbTableVersion{}
	}
	return versions, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}
