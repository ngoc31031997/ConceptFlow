package postgres

import (
	"context"
	"os"
	"testing"
)

// openTestPool connects to TEST_DATABASE_URL and skips the test without it.
func openTestPool(t *testing.T) *ProjectDataRepository {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := NewPool(context.Background(), url, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return NewProjectDataRepository(pool)
}

func TestDeleteProjectData_RemovesOnlyThatProjectAndKeepsTheLibrary(t *testing.T) {
	repo := openTestPool(t)
	ctx := context.Background()
	const gone, kept, ref = "test-cr112a-gone", "test-cr112a-kept", "TEST112A"
	t.Cleanup(func() {
		for _, p := range []string{gone, kept} {
			_ = repo.DeleteProjectData(ctx, p)
		}
		_, _ = repo.pool.Exec(ctx, "DELETE FROM reference_styles WHERE id = $1", ref)
	})
	if _, err := repo.pool.Exec(ctx, `INSERT INTO reference_styles (id, seq, name, description) VALUES ($1, -112, 'n', 'd')`, ref); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{gone, kept} {
		for _, q := range []string{
			`INSERT INTO review_units (project_id, kind, unit_key) VALUES ($1, 'visual_concept', 'color_system')`,
			`INSERT INTO visual_concept_versions (project_id, version, script_version, document) VALUES ($1, 1, 1, '{}')`,
			`INSERT INTO visual_plan_versions (project_id, version, script_version, concept_version, document) VALUES ($1, 1, 1, 1, '{}')`,
			`INSERT INTO visual_plan_seq (project_id, next) VALUES ($1, 2)`,
			`INSERT INTO visual_sequence_versions (project_id, version, plan_version, concept_version, script_version, document) VALUES ($1, 1, 1, 1, 1, '{}')`,
			`INSERT INTO asset_manifest_versions (project_id, version, concept_version, plan_version, storyboard_version, document) VALUES ($1, 1, 1, 1, 1, '{}')`,
			`INSERT INTO motion_spec_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO animatic_review_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO animatic_builds (project_id, build_no, status, plan, input_refs) VALUES ($1, 1, 'pending', '{}', '{}')`,
			`INSERT INTO asset_production_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO animation_production_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO sound_mix_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO sound_mixes (project_id, mix_no, version, status, plan, mix_hash) VALUES ($1, 1, 1, 'pending', '{}', 'h')`,
			`INSERT INTO final_qc_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO final_qc_measures (project_id, measure_no, version, status, video_path, plan) VALUES ($1, 1, 1, 'pending', 'sound/v1/m1/video-with-final-audio.mp4', '{}')`,
			`INSERT INTO shot_production (project_id, version, shot_id, position, timeline) VALUES ($1, 1, 'SH-001', 0, '{}')`,
			`INSERT INTO animation_builds (project_id, build_no, version, shot_id, shot_version, render_hash, request, status) VALUES ($1, 1, 1, 'SH-001', 1, 'h', '{}', 'pending')`,
			`INSERT INTO shot_review_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO edit_manifest_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO edit_timeline (project_id, version, shot_id, position, render_path, render_version, duration_seconds, source_in_seconds,
				source_out_seconds, record_in_seconds, record_out_seconds, transition_source, clip_hash)
				VALUES ($1, 1, 'SH-001', 1, 'animation/v1/shots/SH-001_v1.mp4', 1, 5, 0, 5, 0, 5, 'motion_spec', 'h')`,
			`INSERT INTO edit_builds (project_id, build_no, version, status, plan, timeline_hash, narration_hash) VALUES ($1, 1, 1, 'pending', '{}', 't', 'n')`,
			`INSERT INTO delivery_manifest_versions (project_id, version, status, doc, input_refs) VALUES ($1, 1, 'draft', '{}', '{}')`,
			`INSERT INTO delivery_exports (project_id, export_no, version, status, plan, export_hash, dir) VALUES ($1, 1, 1, 'pending', '{}', 'h', 'delivery/v1/e1')`,
			`INSERT INTO delivery_publishes (project_id, publish_no, manifest_version, output_id, visibility, status) VALUES ($1, 1, 1, 'youtube', 'private', 'pending')`,
			`INSERT INTO project_visual (project_id) VALUES ($1)`,
			`INSERT INTO project_reference_picks (project_id, ref_id) VALUES ($1, '` + ref + `')`,
			`INSERT INTO ai_runs (project_id, channel, status, method, path) VALUES ($1, 'api', 'applied', 'POST', '/v1/projects/' || $1 || '/storyboard/review')`,
		} {
			if _, err := repo.pool.Exec(ctx, q, p); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := repo.DeleteProjectData(ctx, gone); err != nil {
		t.Fatal(err)
	}
	for _, table := range projectTables {
		var g, k int
		_ = repo.pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE project_id = $1", gone).Scan(&g)
		_ = repo.pool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE project_id = $1", kept).Scan(&k)
		if g != 0 || k != 1 {
			t.Errorf("%s: deleted project has %d rows, other project has %d", table, g, k)
		}
	}
	var refs int
	_ = repo.pool.QueryRow(ctx, "SELECT count(*) FROM reference_styles WHERE id = $1", ref).Scan(&refs)
	if refs != 1 {
		t.Error("the reference library must not be touched")
	}
	if err := repo.DeleteProjectData(ctx, "test-cr112a-never-seen"); err != nil {
		t.Errorf("a project with no data is not an error: %v", err)
	}
}
