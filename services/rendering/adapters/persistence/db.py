"""PostgreSQL connection pool + schema bootstrap (ADR-0013).

Bootstraps the Outbox/Inbox tables with a plain CREATE TABLE IF NOT
EXISTS at startup rather than a migration tool — appropriate at this
project's MVP scale (see ADR-0013's "Follow-ups").
"""

from __future__ import annotations

import os

import asyncpg

DATABASE_URL = os.environ["DATABASE_URL"]

SCHEMA = """
CREATE TABLE IF NOT EXISTS outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    aggregate_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_outbox_events_unpublished
    ON outbox_events (created_at) WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS processed_messages (
    message_id UUID PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS illustration_folders (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0,
    is_system BOOLEAN NOT NULL DEFAULT false
);

CREATE TABLE IF NOT EXISTS illustrations (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    folder_id TEXT NOT NULL REFERENCES illustration_folders (id),
    tags TEXT[] NOT NULL DEFAULT '{}',
    description TEXT NOT NULL DEFAULT '',
    usage TEXT NOT NULL DEFAULT '',
    code TEXT NOT NULL DEFAULT '',
    builtin BOOLEAN NOT NULL DEFAULT false,
    status TEXT NOT NULL DEFAULT 'draft',
    version INTEGER NOT NULL DEFAULT 1,
    kind TEXT NOT NULL DEFAULT 'figure',
    detail_level TEXT NOT NULL DEFAULT 'medium',
    ref_id TEXT NOT NULL DEFAULT '',
    exemplar BOOLEAN NOT NULL DEFAULT false,
    source_id TEXT REFERENCES illustrations (id) ON DELETE SET NULL,
    home_folder_id TEXT REFERENCES illustration_folders (id) ON DELETE SET NULL,
    warnings JSONB NOT NULL DEFAULT '[]',
    preview_version INTEGER NOT NULL DEFAULT 0,
    preview_png_path TEXT NOT NULL DEFAULT '',
    preview_gif_path TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT illustrations_name_key UNIQUE (name)
);

CREATE INDEX IF NOT EXISTS idx_illustrations_folder ON illustrations (folder_id);

-- Tài sản của một dự án ở bước Storyboard; base_illustration_id và library_illustration_id trỏ tới
-- illustrations.id (chuỗi rỗng = không có).
CREATE TABLE IF NOT EXISTS project_assets (
    project_id TEXT NOT NULL,
    asset_id TEXT NOT NULL,
    concept_id TEXT NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'prop',
    tier TEXT NOT NULL DEFAULT 'support',
    portrayal TEXT NOT NULL DEFAULT '',
    must_not_imply TEXT[] NOT NULL DEFAULT '{}',
    palette_tokens TEXT[] NOT NULL DEFAULT '{}',
    expressions TEXT[] NOT NULL DEFAULT '{}',
    base_illustration_id TEXT NOT NULL DEFAULT '',
    code TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 0,
    preview_path TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'planned',
    to_library BOOLEAN NOT NULL DEFAULT true,
    library_folder_id TEXT NOT NULL DEFAULT '',
    library_illustration_id TEXT NOT NULL DEFAULT '',
    warnings JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, asset_id)
);

-- Các unit kế hoạch hình (VP-…) mà tài sản xuất hiện; thêm cho bảng đã có từ trước.
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS units TEXT[] NOT NULL DEFAULT '{}';

-- Bảng phân rã tài sản (ADR-0057). kind ∈ character|prop|graphic|backdrop: hàng loại figure có từ trước
-- thành prop. closest_view là cỡ cảnh gần nhất; hàng có từ trước nhận mặc định theo tier, cùng bảng
-- DEFAULT_CLOSEST_VIEW của domain/project_asset.py. interactions là mảng {verb, target, part},
-- articulation là mảng {part, pivot}, views là các góc nhìn bộ vẽ phải dựng. Các lệnh dưới chạy lại
-- không đổi gì thêm: UPDATE chỉ chạm hàng còn giá trị cũ, status/code/version không bị đụng.
ALTER TABLE project_assets ALTER COLUMN kind SET DEFAULT 'prop';
UPDATE project_assets SET kind = 'prop' WHERE kind = 'figure';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS closest_view TEXT NOT NULL DEFAULT '';
UPDATE project_assets
    SET closest_view = CASE tier WHEN 'hero' THEN 'close' WHEN 'background' THEN 'wide' ELSE 'medium' END
    WHERE closest_view = '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS interactions JSONB NOT NULL DEFAULT '[]';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS views TEXT[] NOT NULL DEFAULT '{front}';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS articulation JSONB NOT NULL DEFAULT '[]';

-- Làm giàu tài sản trước khi vẽ: group/type theo domain/asset_types.py (rỗng ở tài sản cũ, không chuyển đổi),
-- parent_asset_id là mã tài sản cha, visual_rule_refs là các mục quy tắc thể hiện, states là mảng
-- {state_id, description}.
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS "group" TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS type TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS parent_asset_id TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS visual_rule_refs TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS states JSONB NOT NULL DEFAULT '[]';

-- Hình dáng, cỡ, điểm đặt, nội dung và bố cục phông (ADR-0070): appearance là hình dáng để vẽ; scale_ref là
-- mã tài sản làm mốc cỡ ('' = không so) và scale_ratio là tỉ lệ chiều cao (0 khi không so); anchor, facing
-- là điểm đặt và hướng mặt ('' = chưa có); content là mảng {slot, text}; backdrop_layout là
-- {layers, horizon, free_zones} của phông nền, NULL = chưa có. Hàng có từ trước đọc ra giá trị trống.
-- Góc của từng trạng thái nằm trong states ({state_id, description, views}).
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS appearance TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS scale_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS scale_ratio DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS anchor TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS facing TEXT NOT NULL DEFAULT '';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS content JSONB NOT NULL DEFAULT '[]';
ALTER TABLE project_assets ADD COLUMN IF NOT EXISTS backdrop_layout JSONB;

-- Bộ đếm mã tài sản theo (dự án, tên viết hoa): chỉ tăng, nên mã đã cấp không bao giờ được dùng lại.
CREATE TABLE IF NOT EXISTS project_asset_counters (
    project_id TEXT NOT NULL,
    name_key TEXT NOT NULL,
    last_number INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (project_id, name_key)
);

-- Khung đã vẽ gần nhất của mỗi shot Storyboard: frame_path tương đối so với /shared/{project_id}, rỗng (NULL)
-- khi lần vẽ gần nhất lỗi (error giữ thông báo); spec_hash do người gọi tính, frame_hash là SHA-256 của PNG.
CREATE TABLE IF NOT EXISTS storyboard_shots (
    project_id TEXT NOT NULL,
    shot_id TEXT NOT NULL,
    unit_id TEXT NOT NULL,
    beat_id TEXT NOT NULL,
    frame_path TEXT,
    frame_hash TEXT NOT NULL DEFAULT '',
    spec_hash TEXT NOT NULL,
    drawn_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    error TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, shot_id)
);

-- Các bản chốt Storyboard: chỉ thêm, không sửa; sequence_version là số bản chốt bước 10 mà bản này dựa vào.
CREATE TABLE IF NOT EXISTS storyboard_versions (
    project_id TEXT NOT NULL,
    version INTEGER NOT NULL,
    document JSONB NOT NULL,
    sequence_version INTEGER NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    locked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, version)
);

-- Vật liệu của <Shape material="…">: mỗi hàng chọn kênh specular/texture có sẵn của kit cùng hệ số
-- (ADR-0056).
-- system_profile là hồ sơ gốc của vật liệu hệ thống (để khôi phục), NULL ở vật liệu của Creator.
CREATE TABLE IF NOT EXISTS materials (
    name TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    "group" TEXT NOT NULL,
    ai_description TEXT NOT NULL,
    specular_channel TEXT NOT NULL DEFAULT 'none',
    specular_scale DOUBLE PRECISION NOT NULL DEFAULT 0,
    texture_channel TEXT NOT NULL DEFAULT 'none',
    texture_scale DOUBLE PRECISION NOT NULL DEFAULT 0,
    grain_frequency DOUBLE PRECISION NOT NULL DEFAULT 0.3,
    thin BOOLEAN NOT NULL DEFAULT false,
    emissive BOOLEAN NOT NULL DEFAULT false,
    position INTEGER NOT NULL DEFAULT 0,
    is_system BOOLEAN NOT NULL DEFAULT false,
    system_profile JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- softness: 0 = mép sắc; > 0 = mép nhoè, hình trong hơn (khói, mây, sương). Bảng tạo trước khi có cột này
-- nhận 0 ở mọi hàng, tức cách vẽ cũ.
ALTER TABLE materials ADD COLUMN IF NOT EXISTS softness DOUBLE PRECISION NOT NULL DEFAULT 0;

-- Hướng dẫn bộ vẽ chèn vào chỗ {{helpers}} của prompt bộ vẽ (ADR-0056). template_text là bản Creator
-- đang dùng, system_text là bản gốc của hệ thống, làm mới mỗi lần khởi động; template_text chưa sửa (bằng
-- system_text cũ) theo bản gốc mới.
CREATE TABLE IF NOT EXISTS drawer_guides (
    kind TEXT PRIMARY KEY CHECK (kind IN ('figure', 'backdrop')),
    template_text TEXT NOT NULL,
    system_text TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
"""


async def create_pool() -> asyncpg.Pool:
    pool = await asyncpg.create_pool(DATABASE_URL)
    async with pool.acquire() as conn:
        await conn.execute(SCHEMA)
    return pool
