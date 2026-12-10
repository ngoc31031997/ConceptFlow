package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// projectTables are the tables that hold one video's data. reference_styles and
// licensed_audio_assets are shared by every video and are not among them.
var projectTables = []string{"review_units", "visual_concept_versions", "visual_plan_versions", "visual_plan_seq", "visual_sequence_versions", "asset_manifest_versions", "motion_spec_versions", "animatic_review_versions", "animatic_builds", "asset_production_versions", "animation_builds", "shot_production", "animation_production_versions", "shot_review_versions", "edit_timeline", "edit_manifest_versions", "edit_builds", "sound_mix_versions", "sound_mixes", "final_qc_versions", "final_qc_measures", "delivery_manifest_versions", "delivery_exports", "delivery_publishes", "project_reference_picks", "project_visual", "ai_runs"}

// ProjectDataRepository implements application.ProjectDataPort.
type ProjectDataRepository struct {
	pool *pgxpool.Pool
}

// NewProjectDataRepository returns the repository over pool.
func NewProjectDataRepository(pool *pgxpool.Pool) *ProjectDataRepository {
	return &ProjectDataRepository{pool: pool}
}

// DeleteProjectData removes the project's rows from every per-video table in
// one transaction, so a failure leaves nothing half deleted.
func (r *ProjectDataRepository) DeleteProjectData(ctx context.Context, projectID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, table := range projectTables {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE project_id = $1", projectID); err != nil {
			return fmt.Errorf("delete from %s: %w", table, err)
		}
	}
	return tx.Commit(ctx)
}
