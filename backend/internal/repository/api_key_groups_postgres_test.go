package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

// This uses a connection-local temporary table and never touches persistent
// tables. Set API_KEY_TEST_POSTGRES_DSN to run against a disposable PostgreSQL.
func TestAPIKeyAggregatePostgresBindings(t *testing.T) {
	dsn := os.Getenv("API_KEY_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set API_KEY_TEST_POSTGRES_DSN to validate aggregate bindings on PostgreSQL")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	_, err = db.ExecContext(ctx, `CREATE TEMP TABLE api_keys (
		id BIGINT PRIMARY KEY, user_id BIGINT NOT NULL, key TEXT,
		group_id BIGINT, deleted_at TIMESTAMPTZ, updated_at TIMESTAMPTZ);
		INSERT INTO api_keys (id, user_id, key, group_id, deleted_at) VALUES
		(1, 1, 'legacy', 10, NULL), (2, 1, 'multi-primary', 10, NULL),
		(3, 1, 'multi-secondary', 30, NULL), (4, 1, 'deleted', 10, NOW());`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/255_api_key_multiple_groups.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	// Migration is safe to retry and backfills legacy bindings.
	_, err = db.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	var ids string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT group_ids::text FROM api_keys WHERE id = 1").Scan(&ids))
	require.JSONEq(t, "[10]", ids)
	_, err = db.ExecContext(ctx, `UPDATE api_keys SET group_ids = '[10,20,30]' WHERE id = 2;
		UPDATE api_keys SET group_ids = '[30,10,20]' WHERE id = 3;`)
	require.NoError(t, err)
	repo := newAPIKeyRepositoryWithSQL(client, db)
	count, err := repo.CountByGroupID(ctx, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)
	keys, err := repo.ListKeysByGroupID(ctx, 20)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"multi-primary", "multi-secondary"}, keys)

	removed, err := repo.ClearGroupIDByGroupID(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, int64(3), removed)
	var primary sql.NullInt64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT group_id, group_ids::text FROM api_keys WHERE id = 2").Scan(&primary, &ids))
	require.Equal(t, int64(20), primary.Int64)
	require.JSONEq(t, "[20,30]", ids)
	require.NoError(t, db.QueryRowContext(ctx, "SELECT group_id FROM api_keys WHERE id = 1").Scan(&primary))
	require.False(t, primary.Valid)

	moved, err := repo.UpdateGroupIDByUserAndGroup(ctx, 1, 20, 30)
	require.NoError(t, err)
	require.Equal(t, int64(2), moved)
	for _, id := range []int64{2, 3} {
		require.NoError(t, db.QueryRowContext(ctx, "SELECT group_id, group_ids::text FROM api_keys WHERE id = $1", id).Scan(&primary, &ids))
		require.Equal(t, int64(30), primary.Int64)
		require.JSONEq(t, "[30]", ids)
	}
	count, err = repo.CountByGroupID(ctx, 20)
	require.NoError(t, err)
	require.Zero(t, count)
}
