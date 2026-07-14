package store

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (s *PostgresStore) Close() error {
	s.pool.Close()
	return nil
}

func (s *PostgresStore) RunMigrations(ctx context.Context) error {
	sql, err := migrationsFS.ReadFile("migrations/001_initial.up.sql")
	if err != nil {
		return fmt.Errorf("read migration: %w", err)
	}
	_, err = s.pool.Exec(ctx, string(sql))
	if err != nil {
		return fmt.Errorf("execute migration: %w", err)
	}
	return nil
}

func (s *PostgresStore) EnqueueChange(ctx context.Context, rec *ChangeRecord) error {
	featuresJSON, err := json.Marshal(rec.Features)
	if err != nil {
		return fmt.Errorf("marshal features: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO changes (id, pr_number, repo_owner, repo_name, head_sha, base_branch,
			author, affected_files, affected_targets, submitted_at, priority, p_success, features, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		rec.ID, rec.PRNumber, rec.RepoOwner, rec.RepoName, rec.HeadSHA, rec.BaseBranch,
		rec.Author, rec.AffectedFiles, rec.AffectedTargets, rec.SubmittedAt,
		rec.Priority, rec.PSuccess, featuresJSON, StatusPending)
	if err != nil {
		return fmt.Errorf("insert change: %w", err)
	}
	return nil
}

func (s *PostgresStore) DequeueChange(ctx context.Context, id string, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE changes SET status = $1, status_reason = $2, updated_at = NOW()
		WHERE id = $3`, StatusRejected, reason, id)
	return err
}

func (s *PostgresStore) GetChange(ctx context.Context, id string) (*ChangeRecord, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, pr_number, repo_owner, repo_name, head_sha, base_branch,
			author, affected_files, affected_targets, submitted_at, priority,
			p_success, features, status, status_reason, created_at, updated_at
		FROM changes WHERE id = $1`, id)
	return scanChangeRecord(row)
}

func (s *PostgresStore) ListPendingChanges(ctx context.Context) ([]*ChangeRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, pr_number, repo_owner, repo_name, head_sha, base_branch,
			author, affected_files, affected_targets, submitted_at, priority,
			p_success, features, status, status_reason, created_at, updated_at
		FROM changes WHERE status IN ('pending', 'building')
		ORDER BY priority ASC, submitted_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*ChangeRecord
	for rows.Next() {
		rec, err := scanChangeRecord(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, rec)
	}
	return results, rows.Err()
}

func (s *PostgresStore) UpdateChangeStatus(ctx context.Context, id string, status ChangeStatus, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE changes SET status = $1, status_reason = $2, updated_at = NOW()
		WHERE id = $3`, status, reason, id)
	return err
}

func (s *PostgresStore) UpsertBuild(ctx context.Context, rec *BuildRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO speculative_builds (id, spec_id, change_ids, base_sha, tc_build_id, status, value, p_needed, triggered_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (spec_id) DO UPDATE SET
			status = EXCLUDED.status, value = EXCLUDED.value, p_needed = EXCLUDED.p_needed,
			tc_build_id = COALESCE(EXCLUDED.tc_build_id, speculative_builds.tc_build_id)`,
		rec.ID, rec.SpecID, rec.ChangeIDs, rec.BaseSHA, rec.TCBuildID,
		rec.Status, rec.Value, rec.PNeeded, rec.TriggeredAt)
	return err
}

func (s *PostgresStore) GetBuild(ctx context.Context, specID string) (*BuildRecord, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, spec_id, change_ids, base_sha, tc_build_id, status, value, p_needed, triggered_at, completed_at, created_at
		FROM speculative_builds WHERE spec_id = $1`, specID)
	return scanBuildRecord(row)
}

func (s *PostgresStore) GetBuildByTCID(ctx context.Context, tcBuildID string) (*BuildRecord, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, spec_id, change_ids, base_sha, tc_build_id, status, value, p_needed, triggered_at, completed_at, created_at
		FROM speculative_builds WHERE tc_build_id = $1`, tcBuildID)
	return scanBuildRecord(row)
}

func (s *PostgresStore) ListActiveBuilds(ctx context.Context) ([]*BuildRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, spec_id, change_ids, base_sha, tc_build_id, status, value, p_needed, triggered_at, completed_at, created_at
		FROM speculative_builds WHERE status IN ('planned', 'queued', 'running')
		ORDER BY value DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*BuildRecord
	for rows.Next() {
		rec, err := scanBuildRecord(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, rec)
	}
	return results, rows.Err()
}

func (s *PostgresStore) UpdateBuildStatus(ctx context.Context, specID string, status BuildStatus) error {
	var completedAt *time.Time
	if status == BuildSuccess || status == BuildFailure || status == BuildCancelled {
		now := time.Now()
		completedAt = &now
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE speculative_builds SET status = $1, completed_at = $2
		WHERE spec_id = $3`, status, completedAt, specID)
	return err
}

func (s *PostgresStore) UpdateBuildTCID(ctx context.Context, specID, tcBuildID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE speculative_builds SET tc_build_id = $1, triggered_at = NOW()
		WHERE spec_id = $2`, tcBuildID, specID)
	return err
}

func (s *PostgresStore) RecordMergeOutcome(ctx context.Context, changeID string, success bool, duration time.Duration) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO merge_history (change_id, pr_number, repo_owner, repo_name, author, affected_files, affected_targets, success, duration_ms, features)
		SELECT c.id, c.pr_number, c.repo_owner, c.repo_name, c.author, c.affected_files, c.affected_targets, $2, $3, c.features
		FROM changes c WHERE c.id = $1`,
		changeID, success, duration.Milliseconds())
	return err
}

func (s *PostgresStore) GetHistoricalOutcomes(ctx context.Context, limit int) ([]*HistoricalOutcome, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT change_id, author, success, duration_ms, merged_at, features
		FROM merge_history ORDER BY merged_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []*HistoricalOutcome
	for rows.Next() {
		var h HistoricalOutcome
		var durationMs int
		var featuresJSON []byte
		if err := rows.Scan(&h.ChangeID, &h.Author, &h.Success, &durationMs, &h.MergedAt, &featuresJSON); err != nil {
			return nil, err
		}
		h.Duration = time.Duration(durationMs) * time.Millisecond
		if err := json.Unmarshal(featuresJSON, &h.Features); err != nil {
			h.Features = make(map[string]float64)
		}
		results = append(results, &h)
	}
	return results, rows.Err()
}

func (s *PostgresStore) GetAuthorSuccessRate(ctx context.Context, author string) (float64, int, error) {
	var total int
	var successes int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE success = true)
		FROM merge_history WHERE author = $1`, author).Scan(&total, &successes)
	if err != nil {
		return 0, 0, err
	}
	if total == 0 {
		return 0.85, 0, nil
	}
	return float64(successes) / float64(total), total, nil
}

func (s *PostgresStore) SaveEpochState(ctx context.Context, state *EpochState) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE epoch_state SET last_epoch_at = $1, head_sha = $2, active_spec_ids = $3, updated_at = NOW()
		WHERE id = 1`,
		state.LastEpochAt, state.HeadSHA, state.ActiveSpecIDs)
	return err
}

func (s *PostgresStore) LoadEpochState(ctx context.Context) (*EpochState, error) {
	var state EpochState
	err := s.pool.QueryRow(ctx, `
		SELECT last_epoch_at, head_sha, active_spec_ids, updated_at FROM epoch_state WHERE id = 1`).
		Scan(&state.LastEpochAt, &state.HeadSHA, &state.ActiveSpecIDs, &state.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &state, nil
}

func (s *PostgresStore) SaveWebhookEvent(ctx context.Context, eventType, deliveryID string, payload []byte) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO webhook_events (event_type, delivery_id, payload)
		VALUES ($1, $2, $3)
		ON CONFLICT (delivery_id) DO NOTHING`, eventType, deliveryID, payload)
	return err
}

func (s *PostgresStore) MarkWebhookProcessed(ctx context.Context, deliveryID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE webhook_events SET processed = true WHERE delivery_id = $1`, deliveryID)
	return err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanChangeRecord(row scannable) (*ChangeRecord, error) {
	var rec ChangeRecord
	var featuresJSON []byte
	var statusReason *string
	err := row.Scan(
		&rec.ID, &rec.PRNumber, &rec.RepoOwner, &rec.RepoName, &rec.HeadSHA, &rec.BaseBranch,
		&rec.Author, &rec.AffectedFiles, &rec.AffectedTargets, &rec.SubmittedAt, &rec.Priority,
		&rec.PSuccess, &featuresJSON, &rec.Status, &statusReason, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if statusReason != nil {
		rec.StatusReason = *statusReason
	}
	if err := json.Unmarshal(featuresJSON, &rec.Features); err != nil {
		rec.Features = make(map[string]float64)
	}
	return &rec, nil
}

func scanBuildRecord(row scannable) (*BuildRecord, error) {
	var rec BuildRecord
	var tcBuildID *string
	err := row.Scan(
		&rec.ID, &rec.SpecID, &rec.ChangeIDs, &rec.BaseSHA, &tcBuildID,
		&rec.Status, &rec.Value, &rec.PNeeded, &rec.TriggeredAt, &rec.CompletedAt, &rec.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if tcBuildID != nil {
		rec.TCBuildID = *tcBuildID
	}
	return &rec, nil
}

func (s *PostgresStore) UpdateChangeRebasedAt(ctx context.Context, id string, rebasedAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE changes SET last_rebased_at = $1, updated_at = NOW() WHERE id = $2`,
		rebasedAt, id)
	return err
}

func (s *PostgresStore) UpdateChangeHeadSHA(ctx context.Context, id string, sha string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE changes SET head_sha = $1, updated_at = NOW() WHERE id = $2`,
		sha, id)
	return err
}

var _ Store = (*PostgresStore)(nil)

func arrayToString(arr []string) string {
	return "{" + strings.Join(arr, ",") + "}"
}
