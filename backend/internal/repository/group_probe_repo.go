package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type groupProbeRepository struct{ db *sql.DB }

func NewGroupProbeRepository(db *sql.DB) service.GroupProbeRepository {
	return &groupProbeRepository{db: db}
}

func (r *groupProbeRepository) Save(ctx context.Context, result *service.GroupProbeResult) error {
	if result == nil || (result.Mode != "candy" && result.Mode != "pelican") {
		return errors.New("only built-in probes can be shared")
	}
	question, ok := service.GroupProbeQuestionByID(result.QuestionID)
	if !ok || question.Mode != result.Mode {
		return errors.New("invalid shared question")
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	err = tx.QueryRowContext(ctx, `INSERT INTO group_model_probe_results
		(group_id, model, mode, question_id, status, text, tokens, elapsed_ms)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at`,
		result.GroupID, result.Model, result.Mode, result.QuestionID, result.Status, result.Text, result.Tokens, result.ElapsedMS).Scan(&result.ID, &result.CreatedAt)
	if err != nil {
		return err
	}
	// Keep failures from evicting successful records that are shown in history.
	_, err = tx.ExecContext(ctx, `DELETE FROM group_model_probe_results WHERE id IN (
		SELECT id FROM group_model_probe_results WHERE group_id=$1 AND model=$2 AND question_id=$3 AND status=$4
		ORDER BY created_at DESC, id DESC OFFSET 20)`, result.GroupID, result.Model, result.QuestionID, result.Status)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *groupProbeRepository) List(ctx context.Context, groupID int64, model, questionID string) ([]service.GroupProbeResult, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, group_id, model, mode, question_id, status, text, tokens, elapsed_ms, created_at
		FROM group_model_probe_results WHERE group_id=$1 AND ($2='' OR model=$2) AND question_id=$3 AND status='success' AND mode IN ('candy','pelican')
		ORDER BY created_at DESC, id DESC LIMIT 40`, groupID, model, questionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	results := make([]service.GroupProbeResult, 0)
	for rows.Next() {
		var result service.GroupProbeResult
		if err := rows.Scan(&result.ID, &result.GroupID, &result.Model, &result.Mode, &result.QuestionID, &result.Status,
			&result.Text, &result.Tokens, &result.ElapsedMS, &result.CreatedAt); err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, rows.Err()
}

func (r *groupProbeRepository) SaveTask(ctx context.Context, userID int64, task *service.GroupProbeTask) error {
	payload, err := json.Marshal(task)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO group_model_probe_tasks(user_id,key_id,task_id,payload)
 VALUES($1,$2,$3,$4) ON CONFLICT(user_id,key_id) DO UPDATE SET task_id=EXCLUDED.task_id,payload=EXCLUDED.payload,updated_at=NOW()`, userID, task.KeyID, task.ID, string(payload))
	return err
}
func (r *groupProbeRepository) GetTask(ctx context.Context, userID, keyID int64) (*service.GroupProbeTask, error) {
	var payload []byte
	err := r.db.QueryRowContext(ctx, `SELECT payload FROM group_model_probe_tasks WHERE user_id=$1 AND key_id=$2`, userID, keyID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var task service.GroupProbeTask
	if err := json.Unmarshal(payload, &task); err != nil {
		return nil, err
	}
	return &task, nil
}
