package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupProbeRepositoryRejectsCustom(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewGroupProbeRepository(db)
	require.Error(t, repo.Save(context.Background(), &service.GroupProbeResult{Mode: "custom"}))
	require.Error(t, repo.Save(context.Background(), &service.GroupProbeResult{Mode: "reasoning", QuestionID: "reasoning-q1-v1"}))
	require.Error(t, repo.Save(context.Background(), &service.GroupProbeResult{Mode: "candy", QuestionID: service.GroupProbePelicanQuestionID}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGroupProbeRepositoryPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_PROBE_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_PROBE_TEST_DSN for isolated PostgreSQL verification")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("group_probe_test_%d", time.Now().UnixNano())
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() { _, _ = db.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	_, err = db.ExecContext(ctx, "SET search_path TO "+schema)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "CREATE TABLE groups(id bigint PRIMARY KEY); INSERT INTO groups(id) VALUES (12),(34)")
	require.NoError(t, err)
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "259_group_model_probe_results.sql"))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err, "migration must be idempotent")
	_, err = db.ExecContext(ctx, `INSERT INTO group_model_probe_results(group_id,model,mode,status,text,elapsed_ms) VALUES(12,'model-a','candy','success','old wrong prompt',1),(12,'model-a','pelican','success','old pelican',1)`)
	require.NoError(t, err)
	questionMigration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "260_group_model_probe_questions.sql"))
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		_, err = db.ExecContext(ctx, string(questionMigration))
		require.NoError(t, err)
	}
	repo := NewGroupProbeRepository(db)
	newCandy, err := repo.List(ctx, 12, "", service.GroupProbeCandyQuestionID)
	require.NoError(t, err)
	require.Empty(t, newCandy, "old candy answers must not be relabeled as the corrected question")
	oldPelican, err := repo.List(ctx, 12, "", service.GroupProbePelicanQuestionID)
	require.NoError(t, err)
	require.Len(t, oldPelican, 1, "unchanged pelican history must be retained")
	count := int64(42)
	for i := 0; i < 23; i++ {
		row := &service.GroupProbeResult{GroupID: 12, Model: "model-a", Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Status: "success", Text: fmt.Sprintf("answer-%d", i), Tokens: &count, ElapsedMS: 20}
		require.NoError(t, repo.Save(ctx, row))
		require.Positive(t, row.ID)
	}
	require.NoError(t, repo.Save(ctx, &service.GroupProbeResult{GroupID: 12, Model: "model-a", Mode: "pelican", QuestionID: service.GroupProbePelicanQuestionID, Status: "success", Text: "<svg></svg>"}))
	rows, err := repo.List(ctx, 12, "model-a", service.GroupProbeCandyQuestionID)
	require.NoError(t, err)
	require.Len(t, rows, 20)
	require.Equal(t, "candy", rows[0].Mode)
	require.Equal(t, "answer-22", rows[0].Text)
	require.Equal(t, count, *rows[0].Tokens)
	require.NoError(t, repo.Save(ctx, &service.GroupProbeResult{GroupID: 12, Model: "model-b", Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Status: "success", Text: "another model"}))
	allModels, err := repo.List(ctx, 12, "", service.GroupProbeCandyQuestionID)
	require.NoError(t, err)
	require.Len(t, allModels, 21)
	require.Equal(t, "model-b", allModels[0].Model)
	// Even many new failures cannot hide successful runs or consume the query limit.
	for i := 0; i < 41; i++ {
		require.NoError(t, repo.Save(ctx, &service.GroupProbeResult{GroupID: 12, Model: "model-a", Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Status: "error", Text: "failure"}))
	}
	allModels, err = repo.List(ctx, 12, "", service.GroupProbeCandyQuestionID)
	require.NoError(t, err)
	require.Len(t, allModels, 21, "filter failed records before applying LIMIT")
	for _, row := range allModels {
		require.Equal(t, "success", row.Status)
	}
	// Other questions must not consume the selected question's query limit.
	for i := 0; i < 41; i++ {
		require.NoError(t, repo.Save(ctx, &service.GroupProbeResult{GroupID: 12, Model: fmt.Sprintf("pelican-model-%d", i), Mode: "pelican", QuestionID: service.GroupProbePelicanQuestionID, Status: "success", Text: "newer other question"}))
	}
	allModels, err = repo.List(ctx, 12, "", service.GroupProbeCandyQuestionID)
	require.NoError(t, err)
	require.Len(t, allModels, 21, "filter questions before applying LIMIT")
	for _, key := range []struct {
		group int64
		model string
	}{{34, "model-a"}, {12, "model-missing"}} {
		rows, err = repo.List(ctx, key.group, key.model, service.GroupProbeCandyQuestionID)
		require.NoError(t, err)
		require.Empty(t, rows)
	}
	// A fresh database session reads the same durable shared rows.
	db2, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	db2.SetMaxOpenConns(1)
	defer db2.Close()
	_, err = db2.ExecContext(ctx, "SET search_path TO "+schema)
	require.NoError(t, err)
	rows, err = NewGroupProbeRepository(db2).List(ctx, 12, "model-a", service.GroupProbeCandyQuestionID)
	require.NoError(t, err)
	require.Len(t, rows, 20)
	_, err = db.ExecContext(ctx, `INSERT INTO group_model_probe_results(group_id,model,mode,question_id,status,text,elapsed_ms) VALUES(12,'x','custom','custom','success','private',1)`)
	require.Error(t, err, "database must reject custom sharing")
}

func TestGroupProbeTaskRepositoryPrivateScope(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	store := NewGroupProbeRepository(db).(service.GroupProbeTaskRepository)
	task := &service.GroupProbeTask{ID: "task-1", KeyID: 91, GroupID: 12, Model: "m", Status: "completed", Items: []service.GroupProbeTaskItem{{QuestionID: "reasoning-q1-v1", Status: "success", Result: &service.GroupProbeResult{Text: "Final answer: 1"}}}}
	mock.ExpectExec("INSERT INTO group_model_probe_tasks").WithArgs(int64(7), int64(91), "task-1", sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	require.NoError(t, store.SaveTask(context.Background(), 7, task))
	raw, err := json.Marshal(task)
	require.NoError(t, err)
	query := regexp.QuoteMeta("SELECT payload FROM group_model_probe_tasks WHERE user_id=$1 AND key_id=$2")
	mock.ExpectQuery(query).WithArgs(int64(7), int64(91)).WillReturnRows(sqlmock.NewRows([]string{"payload"}).AddRow(raw))
	restored, err := store.GetTask(context.Background(), 7, 91)
	require.NoError(t, err)
	require.Equal(t, task, restored)
	mock.ExpectQuery(query).WithArgs(int64(8), int64(91)).WillReturnRows(sqlmock.NewRows([]string{"payload"}))
	hidden, err := store.GetTask(context.Background(), 8, 91)
	require.NoError(t, err)
	require.Nil(t, hidden)
	require.NoError(t, mock.ExpectationsWereMet())
}
func TestGroupProbeTaskRepositoryPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_PROBE_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_PROBE_TEST_DSN")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("group_probe_task_test_%d", time.Now().UnixNano())
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() { _, _ = db.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	_, err = db.ExecContext(ctx, "SET search_path TO "+schema)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `CREATE TABLE users(id bigint PRIMARY KEY); CREATE TABLE api_keys(id bigint PRIMARY KEY); INSERT INTO users VALUES(1),(2); INSERT INTO api_keys VALUES(91)`)
	require.NoError(t, err)
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "261_group_model_probe_tasks.sql"))
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		_, err = db.ExecContext(ctx, string(migration))
		require.NoError(t, err)
	}
	store := NewGroupProbeRepository(db).(service.GroupProbeTaskRepository)
	task := &service.GroupProbeTask{ID: "task-1", KeyID: 91, GroupID: 12, Status: "running", Items: []service.GroupProbeTaskItem{{QuestionID: "reasoning-q1-v1", Status: "pending"}}}
	require.NoError(t, store.SaveTask(ctx, 1, task))
	task.Items[0].Status = "success"
	task.Items[0].Result = &service.GroupProbeResult{Text: "最终答案: 1"}
	task.Status = "completed"
	require.NoError(t, store.SaveTask(ctx, 1, task))
	restored, err := store.GetTask(ctx, 1, 91)
	require.NoError(t, err)
	require.Equal(t, task, restored)
	hidden, err := store.GetTask(ctx, 2, 91)
	require.NoError(t, err)
	require.Nil(t, hidden)
	_, err = db.ExecContext(ctx, "DELETE FROM api_keys WHERE id=91")
	require.NoError(t, err)
	deleted, err := store.GetTask(ctx, 1, 91)
	require.NoError(t, err)
	require.Nil(t, deleted)
}
