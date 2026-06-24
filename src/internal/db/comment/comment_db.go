package comment

import (
	"context"

	"sf/src/internal/db"
)

type Comment struct {
	CommentID string  `json:"comment_id"`
	ServiceID string  `json:"service_id"`
	Content   string  `json:"content"`
	CreatedBy *string `json:"created_by,omitempty"`
	CreatedAt string  `json:"created_at"`
}

func Add(ctx context.Context, serviceID, content string, userID *string) (*Comment, error) {
	pool := db.GetPool()
	c := &Comment{}
	err := pool.QueryRow(ctx,
		`INSERT INTO public.summary_comments (service_id, content, created_by)
		 VALUES ($1, $2, $3)
		 RETURNING comment_id, service_id, content, created_by::text, created_at`,
		serviceID, content, userID).
		Scan(&c.CommentID, &c.ServiceID, &c.Content, &c.CreatedBy, &c.CreatedAt)
	return c, err
}

func ListByService(ctx context.Context, serviceID string) ([]Comment, error) {
	pool := db.GetPool()
	rows, err := pool.Query(ctx,
		`SELECT comment_id, service_id, content, created_by::text, created_at
		 FROM public.summary_comments
		 WHERE service_id = $1
		 ORDER BY created_at DESC`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var comments []Comment
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.CommentID, &c.ServiceID, &c.Content, &c.CreatedBy, &c.CreatedAt); err != nil {
			return nil, err
		}
		comments = append(comments, c)
	}
	if comments == nil {
		comments = []Comment{}
	}
	return comments, nil
}
