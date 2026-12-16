// Package postgres implements visual-service's persistence. It owns its own
// database (ADR-0049); the project itself lives in the orchestrator and the
// script in authoring-service, so nothing here has a foreign key to them.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// schema is applied at startup via CREATE TABLE IF NOT EXISTS, like every other
// service in this system.
const schema = `
-- The review units of the visual steps, one row per unit, the same shape as
-- authoring-service's. Step 8 uses kind 'visual_concept' (one unit per part of
-- the visual-concept document) and 'visual_review' (key 'main'). input_hashes
-- holds, per input the unit was written from, the hash of that input at the
-- time, so a unit whose input changed reads as stale.
CREATE TABLE IF NOT EXISTS review_units (
    project_id     TEXT NOT NULL,
    kind           TEXT NOT NULL,
    unit_key       TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'pending',
    content        JSONB NOT NULL DEFAULT '{}',
    creator_fields TEXT[] NOT NULL DEFAULT '{}',
    input_hashes   JSONB NOT NULL DEFAULT '{}',
    redo_count     INTEGER NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, kind, unit_key)
);
-- The locked versions of a video's visual concept: an immutable document the
-- later visual steps read, and the script version it was written from.
CREATE TABLE IF NOT EXISTS visual_concept_versions (
    project_id     TEXT NOT NULL,
    version        INTEGER NOT NULL,
    script_version INTEGER NOT NULL,
    document       JSONB NOT NULL,
    note           TEXT NOT NULL DEFAULT '',
    locked_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version)
);
-- The locked versions of a video's visual plan: an immutable document the later
-- visual steps read, with the script and visual-concept versions it was written
-- from.
CREATE TABLE IF NOT EXISTS visual_plan_versions (
    project_id      TEXT NOT NULL,
    version         INTEGER NOT NULL,
    script_version  INTEGER NOT NULL,
    concept_version INTEGER NOT NULL,
    document        JSONB NOT NULL,
    note            TEXT NOT NULL DEFAULT '',
    locked_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version)
);
-- The locked versions of a video's visual sequence: an immutable document the
-- later visual steps read, with the plan, visual-concept and script versions it
-- was written from.
CREATE TABLE IF NOT EXISTS visual_sequence_versions (
    project_id      TEXT NOT NULL,
    version         INTEGER NOT NULL,
    plan_version    INTEGER NOT NULL,
    concept_version INTEGER NOT NULL,
    script_version  INTEGER NOT NULL,
    document        JSONB NOT NULL,
    note            TEXT NOT NULL DEFAULT '',
    locked_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version)
);
-- The locked versions of a video's asset manifest: an immutable document the
-- motion steps read, with the visual-concept, visual-plan and storyboard
-- versions it was built from.
CREATE TABLE IF NOT EXISTS asset_manifest_versions (
    project_id         TEXT NOT NULL,
    version            INTEGER NOT NULL,
    concept_version    INTEGER NOT NULL,
    plan_version       INTEGER NOT NULL,
    storyboard_version INTEGER NOT NULL,
    document           JSONB NOT NULL,
    note               TEXT NOT NULL DEFAULT '',
    locked_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version)
);
-- The draft and the locked versions of a video's motion-spec (step 13), one
-- row each (ADR-0060). doc is motion-spec.json; input_refs the input versions
-- the row pins and the hash of every beat with motion; creator_fields the shot
-- fields the Creator wrote (SH-001.duration_seconds); next_action_seq the next
-- ACT-nnn number; revision grows with every write of the draft. A locked row is
-- never written again; at most one draft per video.
CREATE TABLE IF NOT EXISTS motion_spec_versions (
    project_id      TEXT        NOT NULL,
    version         INTEGER     NOT NULL,
    status          TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc             JSONB       NOT NULL,
    input_refs      JSONB       NOT NULL,
    creator_fields  JSONB       NOT NULL DEFAULT '[]',
    next_action_seq INTEGER     NOT NULL DEFAULT 1,
    revision        INTEGER     NOT NULL DEFAULT 0,
    note            TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at       TIMESTAMPTZ NULL,
    locked_by       TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS motion_spec_one_draft ON motion_spec_versions (project_id) WHERE status = 'draft';
-- param_issues: by action id of the draft, why the AI's params of that action
-- were dropped ({"ACT-012": "<reason>"}); only actions still without params.
ALTER TABLE motion_spec_versions ADD COLUMN IF NOT EXISTS param_issues JSONB NOT NULL DEFAULT '{}';
-- The next number of a video's visual-plan unit (VP-001, VP-002...); a number
-- is handed out once and never reused.
CREATE TABLE IF NOT EXISTS visual_plan_seq (
    project_id TEXT PRIMARY KEY,
    next       INTEGER NOT NULL
);
-- Per-video settings of the visual steps. concept_model, plan_model, sequence_model and storyboard_model '' = the
-- default model of the step, kept with the prompt library in llm-service.
CREATE TABLE IF NOT EXISTS project_visual (
    project_id    TEXT PRIMARY KEY,
    concept_model TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- One AI turn of steps 8 to 11 run through the AI run dialog (ADR-0052): the
-- step request it replays, the prompt, the reply once it is in (from the
-- system's model, the AI Bridge extension or a paste), what reading it would
-- store (preview), and whether it was applied.
CREATE TABLE IF NOT EXISTS ai_runs (
    id         TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    project_id TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    channel    TEXT NOT NULL,
    status     TEXT NOT NULL,
    method     TEXT NOT NULL,
    path       TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    prompt     TEXT NOT NULL DEFAULT '',
    reply      TEXT NOT NULL DEFAULT '',
    preview    JSONB,
    error      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ai_runs_by_path ON ai_runs (project_id, path, created_at DESC);
-- error_detail is the structured error of a reply the step refused (an asset
-- drawing's {kind, message, line, snippet}); NULL when there is none.
ALTER TABLE ai_runs ADD COLUMN IF NOT EXISTS error_detail JSONB;
-- The step 11 runs table that ai_runs replaces: its rows are copied into
-- ai_runs as the request each task replays (same id, so a rerun copies
-- nothing twice), then the table goes. The statements run through EXECUTE so
-- they are only parsed when the table is there.
DO $$
BEGIN
    IF to_regclass('storyboard_ai_runs') IS NOT NULL THEN
        EXECUTE $q$
            DO $inner$
            BEGIN
                IF EXISTS (SELECT 1 FROM storyboard_ai_runs
                           WHERE task NOT IN ('assets', 'asset_detail', 'unit', 'review')) THEN
                    RAISE EXCEPTION 'storyboard_ai_runs has a run of an unknown task; it is kept';
                END IF;
            END $inner$
        $q$;
        EXECUTE $q$
            INSERT INTO ai_runs (id, project_id, label, channel, status, method, path, body,
                                 prompt, reply, preview, error, created_at, updated_at)
            SELECT r.id, r.project_id,
                   CASE r.task
                       WHEN 'assets' THEN 'Lập danh sách tài sản'
                       WHEN 'asset_detail' THEN 'Viết chi tiết tài sản ' || r.target
                       WHEN 'unit' THEN 'Viết shot cho ' || r.target
                       ELSE 'Duyệt storyboard'
                   END,
                   r.channel, r.status, 'POST',
                   '/v1/projects/' || r.project_id || '/storyboard' ||
                   CASE r.task
                       WHEN 'assets' THEN '/assets/generate'
                       WHEN 'asset_detail' THEN '/assets/' || r.target || '/detail'
                       WHEN 'unit' THEN '/units/' || r.target || '/generate'
                       ELSE '/review'
                   END,
                   json_build_object('note', r.note)::text,
                   r.prompt, r.reply, r.preview, r.error, r.created_at, r.updated_at
            FROM storyboard_ai_runs r
            WHERE r.task IN ('assets', 'asset_detail', 'unit', 'review')
            ON CONFLICT (id) DO NOTHING
        $q$;
        EXECUTE 'DROP TABLE storyboard_ai_runs';
    END IF;
END $$;
-- The reference library: text descriptions of a style, shared by every video.
-- Ids are R01, R02... from seq and are never reused.
CREATE SEQUENCE IF NOT EXISTS reference_styles_seq;
CREATE TABLE IF NOT EXISTS reference_styles (
    id          TEXT PRIMARY KEY,
    seq         BIGINT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    tags        TEXT[] NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- name holds style_name, description holds intent; detail holds the other
-- structured fields (source, core_rules, drawing, color_rules, composition,
-- avoid, prompt_template, negative_prompt).
ALTER TABLE reference_styles ADD COLUMN IF NOT EXISTS detail JSONB NOT NULL DEFAULT '{}';
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS plan_model TEXT NOT NULL DEFAULT '';
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS sequence_model TEXT NOT NULL DEFAULT '';
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS storyboard_model TEXT NOT NULL DEFAULT '';
-- '' = the default model of step 13 (visual_motion).
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS motion_model TEXT NOT NULL DEFAULT '';
-- '' = the default model of step 14 (visual_animatic).
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS animatic_review_model TEXT NOT NULL DEFAULT '';
-- '' = the default model of step 16 (visual_animation).
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS animation_model TEXT NOT NULL DEFAULT '';
-- The draft and the locked versions of a video's animatic-review (step 14),
-- one row each (ADR-0060). doc is animatic-review.json; input_refs the
-- motion-spec, storyboard, script and visual-concept versions the row pins;
-- next_issue_seq the next ANI-nnn number; revision grows with every write of
-- the draft. A locked row is never written again; at most one draft per video.
CREATE TABLE IF NOT EXISTS animatic_review_versions (
    project_id     TEXT        NOT NULL,
    version        INTEGER     NOT NULL,
    status         TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc            JSONB       NOT NULL,
    input_refs     JSONB       NOT NULL,
    next_issue_seq INTEGER     NOT NULL DEFAULT 1,
    revision       INTEGER     NOT NULL DEFAULT 0,
    note           TEXT        NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at      TIMESTAMPTZ NULL,
    locked_by      TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS animatic_review_one_draft ON animatic_review_versions (project_id) WHERE status = 'draft';
-- Each build of a video's animatic (ADR-0061): the plan video-assembly follows,
-- the inputs it was made from (input_refs: motion_spec, storyboard, script,
-- voice_hash, voice_id), and the outcome video-assembly reports through the
-- orchestrator. The files live under /shared/{project_id}/animatic/.
CREATE TABLE IF NOT EXISTS animatic_builds (
    project_id          TEXT             NOT NULL,
    build_no            INTEGER          NOT NULL,
    status              TEXT             NOT NULL CHECK (status IN ('pending', 'running', 'ready', 'failed')),
    plan                JSONB            NOT NULL,
    input_refs          JSONB            NOT NULL,
    animatic_path       TEXT             NOT NULL DEFAULT '',
    voiceover_temp_path TEXT             NOT NULL DEFAULT '',
    duration_seconds    DOUBLE PRECISION NOT NULL DEFAULT 0,
    error               TEXT             NOT NULL DEFAULT '',
    requested_at        TIMESTAMPTZ      NOT NULL DEFAULT now(),
    finished_at         TIMESTAMPTZ      NULL,
    PRIMARY KEY (project_id, build_no)
);
-- The draft and the locked versions of a video's asset-production (step 15),
-- one row each (ADR-0060). A draft's doc holds only each asset's completion
-- (the machine part is rebuilt on every read); a locked row holds the whole
-- asset-production.json. input_refs are the asset-manifest, motion-spec,
-- visual-concept, storyboard and animatic-review versions the row pins;
-- revision grows with every write of the draft. A locked row is never written
-- again; at most one draft per video.
CREATE TABLE IF NOT EXISTS asset_production_versions (
    project_id TEXT        NOT NULL,
    version    INTEGER     NOT NULL,
    status     TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc        JSONB       NOT NULL,
    input_refs JSONB       NOT NULL,
    revision   INTEGER     NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at  TIMESTAMPTZ NULL,
    locked_by  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS asset_production_one_draft ON asset_production_versions (project_id) WHERE status = 'draft';
-- The draft and the locked versions of a video's animation-production (step
-- 16), one row each (ADR-0060). A draft's doc holds only the pinned
-- render_settings (its shots are rows of shot_production); a locked row holds
-- the whole animation-production.json. input_refs are the asset-production,
-- motion-spec, storyboard and asset-manifest versions, the kit hash and the
-- render quality the row pins. A locked row is never written again; at most
-- one draft per video.
CREATE TABLE IF NOT EXISTS animation_production_versions (
    project_id TEXT        NOT NULL,
    version    INTEGER     NOT NULL,
    status     TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc        JSONB       NOT NULL,
    input_refs JSONB       NOT NULL,
    revision   INTEGER     NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at  TIMESTAMPTZ NULL,
    locked_by  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS animation_production_one_draft ON animation_production_versions (project_id) WHERE status = 'draft';
-- One shot of one animation-production version. A shot's render results
-- arrive one by one while the Creator edits other shots, so each row has its
-- own revision instead of bumping the draft's. timeline holds only what the AI
-- or the Creator wrote ({extra_placements, tracks[{action_id, params}]});
-- creator_fields names the fields the Creator wrote; input_hash is the shot's
-- input when the timeline was written or confirmed. build_no and
-- render_status are the shot's latest render (cancelled when the Creator
-- dropped it); render_hash, shot_version, the
-- paths (relative to /shared/{project_id}/), rendered_duration_seconds and
-- used_assets its last ready render; render_error its latest failure. Rows of
-- a locked version are never written again.
CREATE TABLE IF NOT EXISTS shot_production (
    project_id                TEXT             NOT NULL,
    version                   INTEGER          NOT NULL,
    shot_id                   TEXT             NOT NULL,
    position                  INTEGER          NOT NULL,
    timeline                  JSONB            NOT NULL,
    creator_fields            JSONB            NOT NULL DEFAULT '[]',
    input_hash                TEXT             NOT NULL DEFAULT '',
    written_at                TIMESTAMPTZ      NULL,
    review_note               TEXT             NOT NULL DEFAULT '',
    build_no                  INTEGER          NULL,
    render_status             TEXT             NOT NULL DEFAULT 'none' CHECK (render_status IN ('none', 'pending', 'running', 'ready', 'failed', 'cancelled')),
    render_hash               TEXT             NOT NULL DEFAULT '',
    shot_version              INTEGER          NOT NULL DEFAULT 0,
    render_path               TEXT             NOT NULL DEFAULT '',
    preview_path              TEXT             NOT NULL DEFAULT '',
    source_project            TEXT             NOT NULL DEFAULT '',
    rendered_duration_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    used_assets               JSONB            NOT NULL DEFAULT '[]',
    render_error              TEXT             NOT NULL DEFAULT '',
    revision                  INTEGER          NOT NULL DEFAULT 0,
    updated_at                TIMESTAMPTZ      NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version, shot_id),
    FOREIGN KEY (project_id, version) REFERENCES animation_production_versions (project_id, version) ON DELETE CASCADE
);
-- Every render of a shot: build_no counts per video, shot_version (the k of
-- <shot_id>_v{k}.mp4) per shot across the video, never reused. request is the
-- command sent; the outcome rendering reports through the orchestrator fills
-- the rest. The files live under /shared/{project_id}/animation/.
CREATE TABLE IF NOT EXISTS animation_builds (
    project_id       TEXT             NOT NULL,
    build_no         INTEGER          NOT NULL,
    version          INTEGER          NOT NULL,
    shot_id          TEXT             NOT NULL,
    shot_version     INTEGER          NOT NULL,
    render_hash      TEXT             NOT NULL,
    request          JSONB            NOT NULL,
    status           TEXT             NOT NULL CHECK (status IN ('pending', 'running', 'ready', 'failed', 'cancelled')),
    render_path      TEXT             NOT NULL DEFAULT '',
    preview_path     TEXT             NOT NULL DEFAULT '',
    source_project   TEXT             NOT NULL DEFAULT '',
    duration_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    used_assets      JSONB            NOT NULL DEFAULT '[]',
    error            TEXT             NOT NULL DEFAULT '',
    requested_at     TIMESTAMPTZ      NOT NULL DEFAULT now(),
    finished_at      TIMESTAMPTZ      NULL,
    PRIMARY KEY (project_id, build_no)
);
-- When rendering began building the render; NULL while it waits in rendering's queue.
ALTER TABLE animation_builds ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ NULL;
-- A shot render the Creator cancelled is 'cancelled', in animation_builds and
-- in the shot row that points at it. Tables made before that status existed
-- get their check widened once; a check that already allows it is left alone.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'animation_builds_status_check'
                   AND pg_get_constraintdef(oid) LIKE '%cancelled%') THEN
        ALTER TABLE animation_builds DROP CONSTRAINT IF EXISTS animation_builds_status_check;
        ALTER TABLE animation_builds ADD CONSTRAINT animation_builds_status_check
            CHECK (status IN ('pending', 'running', 'ready', 'failed', 'cancelled'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'shot_production_render_status_check'
                   AND pg_get_constraintdef(oid) LIKE '%cancelled%') THEN
        ALTER TABLE shot_production DROP CONSTRAINT IF EXISTS shot_production_render_status_check;
        ALTER TABLE shot_production ADD CONSTRAINT shot_production_render_status_check
            CHECK (render_status IN ('none', 'pending', 'running', 'ready', 'failed', 'cancelled'));
    END IF;
END $$;
-- '' = the default model of step 17 (visual_shot_review).
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS shot_review_model TEXT NOT NULL DEFAULT '';
-- The draft and the locked versions of a video's shot-review (step 17), one
-- row each (ADR-0060). A draft's doc holds the shots (decision, measurement)
-- and the issues (with their history); a locked row holds the whole
-- shot-review.json. input_refs are the animation-production version the row
-- pins and the motion-spec, storyboard, visual-concept and asset-production
-- versions of its chain; next_issue_seq the next SR-nnn number; revision grows
-- with every write of the draft. A locked row is never written again; at most
-- one draft per video.
CREATE TABLE IF NOT EXISTS shot_review_versions (
    project_id     TEXT        NOT NULL,
    version        INTEGER     NOT NULL,
    status         TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc            JSONB       NOT NULL,
    input_refs     JSONB       NOT NULL,
    next_issue_seq INTEGER     NOT NULL DEFAULT 1,
    revision       INTEGER     NOT NULL DEFAULT 0,
    note           TEXT        NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at      TIMESTAMPTZ NULL,
    locked_by      TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS shot_review_one_draft ON shot_review_versions (project_id) WHERE status = 'draft';
-- The draft and the locked versions of a video's edit-manifest (step 18), one
-- row each (ADR-0060). A draft's doc holds only the approval ({approval});
-- its clips are rows of edit_timeline; a locked row holds the whole
-- edit-manifest.json. input_refs are the shot-review version the row pins and
-- the animation-production, motion-spec and script versions and render
-- quality of its chain. A locked row is never written again; at most one
-- draft per video.
CREATE TABLE IF NOT EXISTS edit_manifest_versions (
    project_id TEXT        NOT NULL,
    version    INTEGER     NOT NULL,
    status     TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc        JSONB       NOT NULL,
    input_refs JSONB       NOT NULL,
    revision   INTEGER     NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at  TIMESTAMPTZ NULL,
    locked_by  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS edit_manifest_one_draft ON edit_manifest_versions (project_id) WHERE status = 'draft';
-- One clip of one edit-manifest version: a shot of the pinned
-- animation-production at its place on the timeline (seconds; source_* inside
-- the shot's mp4, record_* on the timeline) and its transition out
-- (transition_type NULL on the last clip). clip_hash covers what the clip puts
-- on screen; built_build_no and built_clip_hash are the clip in the latest
-- ready build, written by the build result without touching revision, which
-- grows only when the Creator writes the row. Rows of a locked version are
-- never written again.
CREATE TABLE IF NOT EXISTS edit_timeline (
    project_id         TEXT             NOT NULL,
    version            INTEGER          NOT NULL,
    shot_id            TEXT             NOT NULL,
    position           INTEGER          NOT NULL,
    render_path        TEXT             NOT NULL,
    render_version     INTEGER          NOT NULL,
    duration_seconds   DOUBLE PRECISION NOT NULL,
    source_in_seconds  DOUBLE PRECISION NOT NULL,
    source_out_seconds DOUBLE PRECISION NOT NULL,
    record_in_seconds  DOUBLE PRECISION NOT NULL,
    record_out_seconds DOUBLE PRECISION NOT NULL,
    transition_type    TEXT             NULL CHECK (transition_type IN ('cut', 'fade', 'dissolve')),
    transition_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    transition_source  TEXT             NOT NULL CHECK (transition_source IN ('motion_spec', 'creator')),
    clip_hash          TEXT             NOT NULL,
    built_build_no     INTEGER          NULL,
    built_clip_hash    TEXT             NOT NULL DEFAULT '',
    revision           INTEGER          NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ      NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version, shot_id),
    FOREIGN KEY (project_id, version) REFERENCES edit_manifest_versions (project_id, version) ON DELETE CASCADE
);
-- Every picture lock build of a video (ADR-0065): build_no counts per video;
-- version is the edit-manifest version it was built for; plan is the command
-- sent; the hashes are the timeline and narration it was made from; the
-- outcome video-assembly reports through the orchestrator fills the paths
-- (relative to /shared/{project_id}/, under edit/v{n}/b{b}/), the length and
-- the error.
CREATE TABLE IF NOT EXISTS edit_builds (
    project_id        TEXT             NOT NULL,
    build_no          INTEGER          NOT NULL,
    version           INTEGER          NOT NULL,
    status            TEXT             NOT NULL CHECK (status IN ('pending', 'running', 'ready', 'failed', 'cancelled')),
    plan              JSONB            NOT NULL,
    timeline_hash     TEXT             NOT NULL,
    narration_hash    TEXT             NOT NULL,
    picture_lock_path TEXT             NOT NULL DEFAULT '',
    edit_project_path TEXT             NOT NULL DEFAULT '',
    voiceover_path    TEXT             NOT NULL DEFAULT '',
    duration_seconds  DOUBLE PRECISION NOT NULL DEFAULT 0,
    note              TEXT             NOT NULL DEFAULT '',
    error             TEXT             NOT NULL DEFAULT '',
    requested_at      TIMESTAMPTZ      NOT NULL DEFAULT now(),
    finished_at       TIMESTAMPTZ      NULL,
    PRIMARY KEY (project_id, build_no)
);
-- The licensed audio library shared by every video (ADR-0066): one row per
-- uploaded music or sound effect file; a file is never replaced. api-gateway
-- writes the file (file_path is relative to /shared/) while the row is
-- 'uploading'. A deleted row is kept with deleted_at, so locked documents can
-- still be traced to it.
CREATE TABLE IF NOT EXISTS licensed_audio_assets (
    asset_id             TEXT             PRIMARY KEY,
    kind                 TEXT             NOT NULL CHECK (kind IN ('music', 'sfx')),
    title                TEXT             NOT NULL,
    file_path            TEXT             NOT NULL,
    original_name        TEXT             NOT NULL,
    format               TEXT             NOT NULL CHECK (format IN ('wav', 'mp3', 'flac')),
    codec                TEXT             NOT NULL,
    size_bytes           BIGINT           NOT NULL,
    sha256               TEXT             NOT NULL,
    duration_seconds     DOUBLE PRECISION NOT NULL,
    sample_rate          INTEGER          NOT NULL,
    channels             INTEGER          NOT NULL,
    license_ref          TEXT             NOT NULL DEFAULT '',
    license_source       TEXT             NOT NULL DEFAULT '',
    license_url          TEXT             NOT NULL DEFAULT '',
    expires_on           DATE             NULL,
    conditions           TEXT             NOT NULL DEFAULT '',
    requires_attribution BOOLEAN          NOT NULL DEFAULT FALSE,
    attribution_text     TEXT             NOT NULL DEFAULT '',
    state                TEXT             NOT NULL CHECK (state IN ('uploading', 'ready')),
    revision             INTEGER          NOT NULL DEFAULT 0,
    created_at           TIMESTAMPTZ      NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ      NOT NULL DEFAULT now(),
    deleted_at           TIMESTAMPTZ      NULL
);
-- The counter behind AUDLIB-nnnn; an id is never given twice.
CREATE TABLE IF NOT EXISTS audio_library_seq (
    id   BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    last INTEGER NOT NULL
);
-- The draft and the locked versions of a video's sound-mix (step 19), one row
-- each (ADR-0060). doc->'audio_tracks' holds the tracks; a track made from the
-- library names it in source.asset_id. At most one draft per video; a locked
-- row is never written again.
CREATE TABLE IF NOT EXISTS sound_mix_versions (
    project_id TEXT        NOT NULL,
    version    INTEGER     NOT NULL,
    status     TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc        JSONB       NOT NULL,
    input_refs JSONB       NOT NULL,
    revision   INTEGER     NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at  TIMESTAMPTZ NULL,
    locked_by  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS sound_mix_one_draft ON sound_mix_versions (project_id) WHERE status = 'draft';
CREATE INDEX IF NOT EXISTS sound_mix_doc_gin ON sound_mix_versions USING GIN (doc jsonb_path_ops);
-- Every mix of a video's sound-mix (step 19): the plan sent to video-assembly
-- through the orchestrator, the hash of what it mixes, and the outcome. Paths
-- are relative to /shared/{project_id}/; mix_no counts per video.
CREATE TABLE IF NOT EXISTS sound_mixes (
    project_id       TEXT        NOT NULL,
    mix_no           INTEGER     NOT NULL,
    version          INTEGER     NOT NULL,
    status           TEXT        NOT NULL CHECK (status IN ('pending', 'running', 'ready', 'failed', 'cancelled')),
    plan             JSONB       NOT NULL,
    mix_hash         TEXT        NOT NULL,
    final_mix_path   TEXT        NOT NULL DEFAULT '',
    video_path       TEXT        NOT NULL DEFAULT '',
    mix_project_path TEXT        NOT NULL DEFAULT '',
    voice_stem_path  TEXT        NOT NULL DEFAULT '',
    bed_stem_path    TEXT        NOT NULL DEFAULT '',
    measurements     JSONB       NULL,
    note             TEXT        NOT NULL DEFAULT '',
    error            TEXT        NOT NULL DEFAULT '',
    requested_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at      TIMESTAMPTZ NULL,
    PRIMARY KEY (project_id, mix_no)
);
-- The draft and the locked versions of a video's final-qc (step 20), one row
-- each (ADR-0060). A draft's doc holds the Creator's item results, every
-- issue, the applied AI content review, the last issue number and the pinned
-- platform spec; a locked row holds the whole final-qc.json. input_refs are
-- the sound-mix version the row pins, the versions of its chain and the hash
-- of the platform spec. At most one draft per video; a locked row is never
-- written again.
CREATE TABLE IF NOT EXISTS final_qc_versions (
    project_id TEXT        NOT NULL,
    version    INTEGER     NOT NULL,
    status     TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc        JSONB       NOT NULL,
    input_refs JSONB       NOT NULL,
    revision   INTEGER     NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at  TIMESTAMPTZ NULL,
    locked_by  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS final_qc_one_draft ON final_qc_versions (project_id) WHERE status = 'draft';
-- Every measurement of a video's final video (step 20, ADR-0067): measure_no
-- counts per video; version is the final-qc version it was asked for;
-- video_path (relative to /shared/{project_id}/) is the video measured; plan
-- is the command sent; measurements are the raw numbers video-assembly
-- reported through the orchestrator, NULL until a ready outcome.
CREATE TABLE IF NOT EXISTS final_qc_measures (
    project_id   TEXT        NOT NULL,
    measure_no   INTEGER     NOT NULL,
    version      INTEGER     NOT NULL,
    status       TEXT        NOT NULL CHECK (status IN ('pending', 'running', 'ready', 'failed', 'cancelled')),
    video_path   TEXT        NOT NULL,
    plan         JSONB       NOT NULL,
    measurements JSONB       NULL,
    error        TEXT        NOT NULL DEFAULT '',
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ NULL,
    PRIMARY KEY (project_id, measure_no)
);
-- '' = the default model of step 20 (visual_final_qc).
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS final_qc_model TEXT NOT NULL DEFAULT '';
-- Every version of a video's delivery-manifest (step 21, ADR-0060, ADR-0068):
-- a draft row holds the Creator's metadata, extra credit lines, caption edits,
-- thumbnail and platform choice; a locked row holds the whole
-- delivery-manifest.json. input_refs are the final-qc version the row pins,
-- the versions of its chain, the platform spec hash and the content language.
-- At most one draft per video; a locked row is never written again.
CREATE TABLE IF NOT EXISTS delivery_manifest_versions (
    project_id TEXT        NOT NULL,
    version    INTEGER     NOT NULL,
    status     TEXT        NOT NULL CHECK (status IN ('draft', 'locked')),
    doc        JSONB       NOT NULL,
    input_refs JSONB       NOT NULL,
    revision   INTEGER     NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_at  TIMESTAMPTZ NULL,
    locked_by  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, version)
);
CREATE UNIQUE INDEX IF NOT EXISTS delivery_manifest_one_draft ON delivery_manifest_versions (project_id) WHERE status = 'draft';
-- Every export of a video's delivery package: export_no counts per video;
-- version is the manifest version it was made from; plan is the
-- export_package payload sent (text files included); export_hash and
-- export_parts are the hash of what it was made from and its parts, so a
-- stale export names what changed; dir (relative to /shared/{project_id}/) is
-- the export folder; result is what video-assembly reported, paths relative
-- to /shared/{project_id}/, NULL until a ready outcome.
CREATE TABLE IF NOT EXISTS delivery_exports (
    project_id   TEXT        NOT NULL,
    export_no    INTEGER     NOT NULL,
    version      INTEGER     NOT NULL,
    status       TEXT        NOT NULL CHECK (status IN ('pending', 'running', 'ready', 'failed', 'cancelled')),
    plan         JSONB       NOT NULL,
    export_hash  TEXT        NOT NULL,
    export_parts JSONB       NOT NULL DEFAULT '{}',
    dir          TEXT        NOT NULL,
    result       JSONB       NULL,
    error        TEXT        NOT NULL DEFAULT '',
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ NULL,
    PRIMARY KEY (project_id, export_no)
);
-- Every publication of a locked delivery-manifest: publish_no counts per
-- video; channel_id '' is the default channel. Rows are never removed when a
-- new draft opens: they record what was published from which version.
CREATE TABLE IF NOT EXISTS delivery_publishes (
    project_id        TEXT        NOT NULL,
    publish_no        INTEGER     NOT NULL,
    manifest_version  INTEGER     NOT NULL,
    output_id         TEXT        NOT NULL,
    channel_id        TEXT        NOT NULL DEFAULT '',
    visibility        TEXT        NOT NULL,
    publish_at        TEXT        NULL,
    status            TEXT        NOT NULL CHECK (status IN ('pending', 'running', 'published', 'failed', 'cancelled')),
    youtube_video_url TEXT        NOT NULL DEFAULT '',
    caption_status    TEXT        NOT NULL DEFAULT '',
    error             TEXT        NOT NULL DEFAULT '',
    requested_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at       TIMESTAMPTZ NULL,
    PRIMARY KEY (project_id, publish_no)
);
-- awaits_export: a pending publication of a draft version that waits for its
-- export to lock that version; it is handed to the publisher then, or ends
-- failed or cancelled with the export.
ALTER TABLE delivery_publishes ADD COLUMN IF NOT EXISTS awaits_export BOOLEAN NOT NULL DEFAULT false;
-- The image prompt the AI wrote for the video's thumbnail at step 21 (ADR-0076):
-- a working aid the Creator copies to an image tool, outside every delivery
-- version. '' = none written yet.
ALTER TABLE project_visual ADD COLUMN IF NOT EXISTS delivery_thumbnail_prompt TEXT NOT NULL DEFAULT '';
-- Every stored description carries a composition key; a row without one is in
-- an earlier layout that the library no longer reads, and is removed together
-- with the videos' picks of it.
DELETE FROM reference_styles WHERE NOT (detail ? 'composition');
-- Which descriptions a video's visual concept reads.
CREATE TABLE IF NOT EXISTS project_reference_picks (
    project_id TEXT NOT NULL,
    ref_id     TEXT NOT NULL REFERENCES reference_styles (id) ON DELETE CASCADE,
    PRIMARY KEY (project_id, ref_id)
);
-- A video picks at most one description.
CREATE UNIQUE INDEX IF NOT EXISTS project_reference_picks_one_per_project ON project_reference_picks (project_id);
`

// NewPool opens a pgx connection pool against databaseURL with the given max
// connections, then bootstraps the schema.
func NewPool(ctx context.Context, databaseURL string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = maxConns

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}

	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("bootstrap schema: %w", err)
	}
	return pool, nil
}
