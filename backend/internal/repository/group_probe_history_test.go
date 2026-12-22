package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupProbeHistoryPagesPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_PROBE_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_PROBE_TEST_DSN")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("group_probe_pages_%d", time.Now().UnixNano())
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer func() { _, _ = db.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	_, err = db.ExecContext(ctx, "SET search_path TO "+schema)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `CREATE TABLE users(id bigint PRIMARY KEY);CREATE TABLE api_keys(id bigint PRIMARY KEY);CREATE TABLE groups(id bigint PRIMARY KEY);INSERT INTO users VALUES(1),(2);INSERT INTO api_keys VALUES(91),(92);INSERT INTO groups VALUES(12),(34)`)
	require.NoError(t, err)
	for _, name := range []string{"259_group_model_probe_results.sql", "260_group_model_probe_questions.sql", "261_group_model_probe_tasks.sql", "262_group_probe_private_history.sql"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		require.NoError(t, err)
		for j := 0; j < 2; j++ {
			_, err = db.ExecContext(ctx, string(raw))
			require.NoError(t, err)
		}
	}
	base := NewGroupProbeRepository(db)
	store := base.(service.GroupProbeHistoryRepository)
	sameTime := time.Now().UTC().Truncate(time.Microsecond)
	for i := 0; i < 35; i++ {
		item := &service.GroupProbeResult{GroupID: 12, Model: "m", Mode: "reasoning", QuestionID: fmt.Sprintf("reasoning-q%d-v1", i%9+1), Status: "success", Text: "26", CreatedAt: sameTime}
		require.NoError(t, store.SavePrivateResult(ctx, 1, 91, fmt.Sprintf("run-%d", i), item))
		id := item.ID
		require.NoError(t, store.SavePrivateResult(ctx, 1, 91, fmt.Sprintf("run-%d", i), item))
		require.Equal(t, id, item.ID)
	}
	q := service.GroupProbeHistoryQuery{UserID: 1, KeyID: 91, GroupID: 12, QuestionID: "reasoning-all", Limit: 12}
	var ids []int64
	for i := 0; i < 3; i++ {
		page, err := store.HistoryPage(ctx, q)
		require.NoError(t, err)
		if i < 2 {
			require.Len(t, page.Items, 12)
			require.True(t, page.HasMore)
		} else {
			require.Len(t, page.Items, 11)
			require.False(t, page.HasMore)
		}
		for _, item := range page.Items {
			require.Equal(t, "reasoning", item.Mode)
			require.NotEmpty(t, item.TaskID)
			ids = append(ids, item.ID)
		}
		q.Cursor = page.NextCursor
	}
	require.Len(t, ids, 35)
	for i := 1; i < len(ids); i++ {
		require.Greater(t, ids[i-1], ids[i], "timestamp ties must paginate without duplicates or gaps")
	}
	q.Cursor = ""
	q.UserID = 2
	hidden, err := store.HistoryPage(ctx, q)
	require.NoError(t, err)
	require.Empty(t, hidden.Items)
	q.UserID = 1
	q.KeyID = 92
	hidden, err = store.HistoryPage(ctx, q)
	require.NoError(t, err)
	require.Empty(t, hidden.Items)
	q.KeyID = 91
	q.GroupID = 34
	hidden, err = store.HistoryPage(ctx, q)
	require.NoError(t, err)
	require.Empty(t, hidden.Items)
	q.GroupID = 12
	q.QuestionID = "reasoning-q8-v1"
	one, err := store.HistoryPage(ctx, q)
	require.NoError(t, err)
	require.Len(t, one.Items, 4)
	q.QuestionID = "reasoning-all"
	q.Cursor = "invalid"
	_, err = store.HistoryPage(ctx, q)
	require.Error(t, err)
	for i := 0; i < 26; i++ {
		require.NoError(t, base.Save(ctx, &service.GroupProbeResult{GroupID: 12, Model: fmt.Sprintf("shared-%d", i), Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Status: "success", Text: "21"}))
	}
	public := service.GroupProbeHistoryQuery{GroupID: 12, QuestionID: service.GroupProbeCandyQuestionID, Limit: 12}
	first, err := store.HistoryPage(ctx, public)
	require.NoError(t, err)
	require.Len(t, first.Items, 12)
	require.True(t, first.HasMore)
	// New arrivals must not move or repeat the next page's cursor.
	require.NoError(t, base.Save(ctx, &service.GroupProbeResult{GroupID: 12, Model: "new-model", Mode: "candy", QuestionID: service.GroupProbeCandyQuestionID, Status: "success", Text: "21"}))
	public.Cursor = first.NextCursor
	second, err := store.HistoryPage(ctx, public)
	require.NoError(t, err)
	require.Len(t, second.Items, 12)
	for _, a := range first.Items {
		for _, b := range second.Items {
			require.NotEqual(t, a.ID, b.ID)
		}
	}
	public.Cursor = second.NextCursor
	last, err := store.HistoryPage(ctx, public)
	require.NoError(t, err)
	require.Len(t, last.Items, 2)
	require.False(t, last.HasMore)
}
