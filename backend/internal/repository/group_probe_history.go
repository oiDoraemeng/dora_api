package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *groupProbeRepository) SavePrivateResult(ctx context.Context, userID, keyID int64, taskID string, result *service.GroupProbeResult) error {
	if result == nil || result.Mode != "reasoning" || result.Status != "success" || taskID == "" {
		return errors.New("invalid private result")
	}
	result.TaskID = taskID
	return r.db.QueryRowContext(ctx, `INSERT INTO group_model_probe_private_results(user_id,key_id,task_id,group_id,model,question_id,text,tokens,elapsed_ms,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ON CONFLICT(task_id,question_id) DO UPDATE SET task_id=EXCLUDED.task_id
 RETURNING id,created_at`, userID, keyID, taskID, result.GroupID, result.Model, result.QuestionID, result.Text, result.Tokens, result.ElapsedMS, result.CreatedAt).Scan(&result.ID, &result.CreatedAt)
}
func (r *groupProbeRepository) HistoryPage(ctx context.Context, q service.GroupProbeHistoryQuery) (service.GroupProbeHistoryPage, error) {
	page := service.GroupProbeHistoryPage{Items: []service.GroupProbeResult{}}
	if q.Limit < 1 || q.Limit > 12 {
		q.Limit = 12
	}
	cursorTime := time.Time{}
	cursorID := int64(0)
	if q.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		if err != nil {
			return page, errors.New("invalid cursor")
		}
		parts := strings.Split(string(raw), "|")
		if len(parts) != 2 {
			return page, errors.New("invalid cursor")
		}
		cursorTime, err = time.Parse(time.RFC3339Nano, parts[0])
		if err != nil {
			return page, errors.New("invalid cursor")
		}
		cursorID, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || cursorID <= 0 {
			return page, errors.New("invalid cursor")
		}
	}
	query := `SELECT id,group_id,model,mode,question_id,status,text,tokens,elapsed_ms,created_at,'' AS task_id FROM group_model_probe_results
 WHERE group_id=$1 AND ($2='' OR model=$2) AND question_id=$3 AND status='success' AND mode IN ('candy','pelican')
 AND ($4=0 OR (created_at,id)<($5,$4)) ORDER BY created_at DESC,id DESC LIMIT $6`
	args := []any{q.GroupID, q.Model, q.QuestionID, cursorID, cursorTime, q.Limit + 1}
	if q.UserID > 0 && q.KeyID > 0 {
		query = `SELECT id,group_id,model,'reasoning',question_id,'success',text,tokens,elapsed_ms,created_at,task_id FROM group_model_probe_private_results
 WHERE user_id=$1 AND key_id=$2 AND group_id=$3 AND ($4='' OR model=$4) AND ($5='reasoning-all' OR question_id=$5)
 AND ($6=0 OR (created_at,id)<($7,$6)) ORDER BY created_at DESC,id DESC LIMIT $8`
		args = []any{q.UserID, q.KeyID, q.GroupID, q.Model, q.QuestionID, cursorID, cursorTime, q.Limit + 1}
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var item service.GroupProbeResult
		if err := rows.Scan(&item.ID, &item.GroupID, &item.Model, &item.Mode, &item.QuestionID, &item.Status, &item.Text, &item.Tokens, &item.ElapsedMS, &item.CreatedAt, &item.TaskID); err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > q.Limit {
		page.HasMore = true
		page.Items = page.Items[:q.Limit]
		last := page.Items[len(page.Items)-1]
		page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)))
	}
	return page, nil
}
