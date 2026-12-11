//go:build routing_integration

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Uses an explicitly supplied local database and transaction-local temporary
// tables. Existing application rows are never modified.
func TestGroupRoutingPostgresPersistence(t *testing.T) {
	dsn := os.Getenv("SUB2API_ROUTING_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_ROUTING_TEST_DSN to test PostgreSQL persistence")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `CREATE TEMP TABLE api_keys(id bigint PRIMARY KEY); CREATE TEMP TABLE usage_logs (LIKE public.usage_logs INCLUDING DEFAULTS); CREATE TEMP TABLE ops_error_logs (LIKE public.ops_error_logs INCLUDING DEFAULTS); ALTER TABLE usage_logs ADD UNIQUE(request_id,api_key_id);`)
	require.NoError(t, err)
	for _, file := range []string{"257_api_key_max_rate_multiplier.sql", "258_group_routing_trace.sql"} {
		raw, e := os.ReadFile("../../migrations/" + file)
		require.NoError(t, e)
		_, e = tx.ExecContext(ctx, string(raw))
		require.NoError(t, e)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO api_keys(id,max_rate_multiplier) VALUES (1,0),(2,NULL)`)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `SAVEPOINT invalid_rate`)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, `INSERT INTO api_keys(id,max_rate_multiplier) VALUES (3,-1)`)
	require.Error(t, err)
	_, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT invalid_rate`)
	require.NoError(t, err)
	trace := &service.GroupRoutingTrace{Mode: "balanced", SelectedGroupID: 2, Attempts: []service.GroupRoutingAttemptTrace{{GroupID: 1, Reason: "ttft_timeout"}, {GroupID: 2, Reason: "success"}}}
	log := &service.UsageLog{UserID: 1, APIKeyID: 1, AccountID: 1, RequestID: "routing-test", Model: "gpt-test", RoutingTrace: trace, CreatedAt: time.Now()}
	prepared := prepareUsageLogInsert(log)
	require.NoError(t, execUsageLogInsertNoResult(ctx, tx, prepared))
	got, err := scanUsageLog(tx.QueryRowContext(ctx, "SELECT "+usageLogSelectColumns+" FROM usage_logs WHERE request_id=$1", log.RequestID))
	require.NoError(t, err)
	require.Equal(t, trace, got.RoutingTrace)
	// Both batched CTEs must include the trace in the same position as single inserts.
	log.RequestID = "routing-batch"
	p := prepareUsageLogInsert(log)
	key := usageLogBatchKey(p.requestID, log.APIKeyID)
	query, args := buildUsageLogBatchInsertQuery([]string{key}, map[string]usageLogInsertPrepared{key: p})
	var payload string
	require.NoError(t, tx.QueryRowContext(ctx, query, args...).Scan(&payload))
	log.RequestID = "routing-best-effort"
	query, args = buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepareUsageLogInsert(log)})
	_, err = tx.ExecContext(ctx, query, args...)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, insertOpsErrorLogSQL, opsInsertErrorLogArgs(&service.OpsInsertErrorLogInput{RequestID: "routing-failed", ErrorPhase: "upstream", ErrorType: "group_routing_exhausted", StatusCode: 503, Severity: "warning", RoutingTrace: trace, CreatedAt: time.Now()})...)
	require.NoError(t, err)
	var raw string
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT routing_trace FROM ops_error_logs WHERE request_id='routing-failed'`).Scan(&raw))
	require.Equal(t, trace, unmarshalRoutingTrace(raw))
}
