"""Repository tài sản dự án trên PostgreSQL thật (cần `TEST_DATABASE_URL`, xem test_illustration_repository)
và kho ảnh trên đĩa."""

from __future__ import annotations

import json
import os

import asyncpg
import pytest

from adapters.persistence.project_asset_repository import ProjectAssetRepository
from adapters.storage.project_asset_files import ProjectAssetFiles
from domain.illustration import CodeFinding, IllustrationError
from domain.project_asset import (
    AssetArticulation,
    AssetContent,
    AssetInteraction,
    AssetNotFoundError,
    AssetState,
    AssetStatus,
    BackdropLayer,
    BackdropLayout,
    ProjectAsset,
)

DATABASE_URL = os.environ.get("TEST_DATABASE_URL", "")
needs_db = pytest.mark.skipif(not DATABASE_URL, reason="TEST_DATABASE_URL không đặt")


def asset(**kw) -> ProjectAsset:
    return ProjectAsset(
        project_id="p1", concept_id="C1", name="Space", portrayal="Vũ trụ", must_not_imply=("ban ngày",),
        palette_tokens=("navy",), expressions=("tĩnh",), units=("VP-001", "VP-002"), **kw)


@pytest.fixture
async def repo():
    from adapters.persistence.db import SCHEMA

    pool = await asyncpg.create_pool(DATABASE_URL)
    drop = "DROP TABLE IF EXISTS project_assets, project_asset_counters"
    async with pool.acquire() as conn:
        await conn.execute(drop)
        await conn.execute(SCHEMA)
    yield ProjectAssetRepository(pool)
    async with pool.acquire() as conn:
        await conn.execute(drop)
    await pool.close()


@needs_db
async def test_create_issues_per_project_codes_and_round_trips_every_field(repo):
    first = await repo.create_asset(asset())
    second = await repo.create_asset(asset())
    other = await repo.create_asset(asset().with_(project_id="p2"))
    codes = (first.asset_id, second.asset_id, other.asset_id)
    assert codes == ("AST-SPACE-001", "AST-SPACE-002", "AST-SPACE-001")
    changed = second.with_(
        code="x", version=3, preview_path="/p.png", status=AssetStatus.DRAWN,
        warnings=(CodeFinding("w", 4),), library_illustration_id="i1")
    saved = await repo.update_asset(changed)
    assert await repo.get_asset("p1", second.asset_id) == saved
    assert saved.warnings == (CodeFinding("w", 4),) and saved.must_not_imply == ("ban ngày",)
    assert saved.units == ("VP-001", "VP-002") and first.units == ("VP-001", "VP-002")
    moved = await repo.update_asset(saved.with_(units=("VP-003",)))
    assert moved.units == ("VP-003",)
    listed = await repo.create_asset(asset().with_(project_id="p3", units=(), portrayal=""))
    assert listed.units == () and not listed.has_detail
    assert [a.asset_id for a in await repo.list_assets("p1")] == ["AST-SPACE-001", "AST-SPACE-002"]


@needs_db
async def test_a_deleted_code_is_never_issued_again(repo):
    await repo.create_asset(asset())
    last = await repo.create_asset(asset())
    await repo.delete_asset("p1", last.asset_id)
    assert (await repo.create_asset(asset())).asset_id == "AST-SPACE-003"


@needs_db
async def test_missing_rows_raise_not_found_and_the_bootstrap_is_repeatable(repo):
    from adapters.persistence.db import SCHEMA

    with pytest.raises(AssetNotFoundError):
        await repo.get_asset("p1", "AST-SPACE-001")
    with pytest.raises(AssetNotFoundError):
        await repo.update_asset(asset().with_(asset_id="AST-SPACE-001"))
    async with repo._pool.acquire() as conn:
        await conn.execute(SCHEMA)


@needs_db
async def test_breakdown_fields_round_trip(repo):
    made = await repo.create_asset(asset(
        kind="character", tier="support", closest_view="extreme_close", views=("front", "side"),
        interactions=(AssetInteraction(verb="grip", target="AST-CUP-001", part="ngón cái"),
                      AssetInteraction(verb="point", part="ngón trỏ")),
        articulation=(AssetArticulation(part="ngón cái", pivot="gốc ngón cái"),)))
    assert made.kind == "character" and made.closest_view == "extreme_close"
    assert made.views == ("front", "side")
    assert made.interactions == (AssetInteraction("grip", "AST-CUP-001", "ngón cái"),
                                 AssetInteraction("point", "", "ngón trỏ"))
    assert made.articulation == (AssetArticulation("ngón cái", "gốc ngón cái"),)
    changed = await repo.update_asset(made.with_(
        closest_view="wide", views=("top",), interactions=(), articulation=()))
    assert await repo.get_asset("p1", made.asset_id) == changed
    assert changed.views == ("top",) and changed.interactions == () and changed.articulation == ()
    defaults = await repo.create_asset(asset(tier="hero"))
    assert defaults.kind == "prop" and defaults.closest_view == "close" and defaults.views == ("front",)


#: Bảng `project_assets` như trước khi có bảng phân rã tài sản: loại figure|backdrop, chưa có cỡ cảnh, thao
#: tác, góc nhìn, bộ phận cử động.
OLD_PROJECT_ASSETS = """
CREATE TABLE project_assets (
    project_id TEXT NOT NULL, asset_id TEXT NOT NULL, concept_id TEXT NOT NULL, name TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'figure', tier TEXT NOT NULL DEFAULT 'support',
    portrayal TEXT NOT NULL DEFAULT '', must_not_imply TEXT[] NOT NULL DEFAULT '{}',
    palette_tokens TEXT[] NOT NULL DEFAULT '{}', expressions TEXT[] NOT NULL DEFAULT '{}',
    base_illustration_id TEXT NOT NULL DEFAULT '', code TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 0, preview_path TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'planned', to_library BOOLEAN NOT NULL DEFAULT true,
    library_folder_id TEXT NOT NULL DEFAULT '', library_illustration_id TEXT NOT NULL DEFAULT '',
    warnings JSONB NOT NULL DEFAULT '[]', created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), units TEXT[] NOT NULL DEFAULT '{}',
    PRIMARY KEY (project_id, asset_id)
);
INSERT INTO project_assets (project_id, asset_id, concept_id, name, kind, tier, code, version, status,
    updated_at) VALUES
    ('old', 'AST-HERO-001', 'C1', 'Hero', 'figure', 'hero', 'export function Hero() {}', 3, 'approved',
     '2026-01-01T00:00:00Z'),
    ('old', 'AST-CUP-001', 'C2', 'Cup', 'figure', 'support', 'export function Cup() {}', 1, 'drawn',
     '2026-01-02T00:00:00Z'),
    ('old', 'AST-STAR-001', 'C3', 'Star', 'figure', 'background', '', 0, 'planned', '2026-01-03T00:00:00Z'),
    ('old', 'AST-SPACE-001', '', 'Space', 'backdrop', 'background', 'export function Space() {}', 2,
     'approved', '2026-01-04T00:00:00Z');
"""


@needs_db
async def test_the_bootstrap_migrates_old_assets_once_and_a_second_run_changes_nothing(repo):
    from adapters.persistence.db import SCHEMA

    async with repo._pool.acquire() as conn:
        await conn.execute("DROP TABLE project_assets")
        await conn.execute(OLD_PROJECT_ASSETS)
        await conn.execute(SCHEMA)
        first = [dict(r) for r in await conn.fetch("SELECT * FROM project_assets ORDER BY asset_id")]
        await conn.execute(SCHEMA)
        second = [dict(r) for r in await conn.fetch("SELECT * FROM project_assets ORDER BY asset_id")]
    assert first == second, "running the bootstrap again must not change any row"
    migrated = {a.asset_id: a for a in await repo.list_assets("old")}
    expected = {
        "AST-HERO-001": ("prop", "close", "approved", 3, "export function Hero() {}"),
        "AST-CUP-001": ("prop", "medium", "drawn", 1, "export function Cup() {}"),
        "AST-STAR-001": ("prop", "wide", "planned", 0, ""),
        "AST-SPACE-001": ("backdrop", "wide", "approved", 2, "export function Space() {}"),
    }
    for asset_id, (kind, closest_view, status, version, code) in expected.items():
        got = migrated[asset_id]
        assert (got.kind, got.closest_view, got.status.value, got.version, got.code) == (
            kind, closest_view, status, version, code), asset_id
        assert got.views == ("front",) and got.interactions == () and got.articulation == (), asset_id
    assert [r["updated_at"].isoformat() for r in first][0].startswith("2026-01-02"), \
        "the migration must not touch updated_at"


def test_the_preview_is_written_under_the_project_asset_folder_and_old_versions_are_removed(tmp_path):
    files = ProjectAssetFiles(tmp_path)
    first = files.save("p1", "AST-SPACE-001", 1, b"one")
    second = files.save("p1", "AST-SPACE-001", 2, b"two")
    assert second == str(tmp_path / "p1" / "storyboard" / "assets" / "AST-SPACE-001" / "v2.png")
    assert not os.path.exists(first) and files.read(second) == b"two"
    assert not [p for p in os.listdir(os.path.dirname(second)) if p.endswith(".tmp")]
    files.remove("p1", "AST-SPACE-001")
    assert not os.path.exists(second)


async def test_a_preview_path_outside_the_root_is_never_read(tmp_path):
    from application.project_assets import ProjectAssets
    from tests.project_asset_fakes import FakeAssetRepo

    repo = FakeAssetRepo()
    made = await repo.create_asset(asset())
    await repo.update_asset(made.with_(preview_path="/etc/hosts"))
    use_case = ProjectAssets(repo, ProjectAssetFiles(tmp_path), None, None, None)
    with pytest.raises(ValueError):
        await use_case.preview("p1", made.asset_id)


def test_the_files_adapter_refuses_paths_that_escape_its_root(tmp_path):
    files = ProjectAssetFiles(tmp_path)
    with pytest.raises(IllustrationError):
        files.save("../x", "AST-SPACE-001", 1, b"")
    with pytest.raises(ValueError):
        files.read("/etc/hosts")


@needs_db
async def test_enriched_fields_round_trip_and_old_rows_read_with_empty_values(repo):
    old = await repo.create_asset(asset())
    empty = ("", "", "", (), ())
    assert (old.group, old.type, old.parent_asset_id, old.visual_rule_refs, old.states) == empty
    rich = await repo.create_asset(asset(
        group="prop", type="component", kind="prop", parent_asset_id=old.asset_id,
        visual_rule_refs=("color_system",), states=(AssetState("idle", "đứng yên"),)))
    assert await repo.get_asset("p1", rich.asset_id) == rich
    saved = await repo.update_asset(rich.with_(states=(AssetState("run", "chạy"),), type="tool"))
    assert saved.states == (AssetState("run", "chạy", ("front",)),) and saved.type == "tool"


@needs_db
async def test_the_new_fields_round_trip_and_missing_ones_read_as_empty(repo):
    plain = await repo.create_asset(asset(kind="prop"))
    assert (plain.appearance, plain.scale_ref, plain.scale_ratio, plain.anchor, plain.facing) == (
        "", "", 0.0, "", "")
    assert plain.content == () and plain.backdrop_layout is None
    chart = await repo.create_asset(asset(
        kind="graphic", group="infographic", type="chart", views=("front", "side"), appearance="cột xanh",
        scale_ref=plain.asset_id, scale_ratio=0.25, anchor="center", facing="viewer",
        content=(AssetContent("axis_x", "Thời gian"),),
        states=(AssetState("idle", "yên", ("front", "side")), AssetState("up", "tăng", ("side",)))))
    assert await repo.get_asset("p1", chart.asset_id) == chart
    assert (chart.scale_ref, chart.scale_ratio, chart.anchor, chart.facing) == (
        plain.asset_id, 0.25, "center", "viewer")
    assert chart.content == (AssetContent("axis_x", "Thời gian"),)
    assert [s.views for s in chart.states] == [("front", "side"), ("side",)]
    layout = BackdropLayout(layers=(BackdropLayer("far", "núi"),), horizon="low", free_zones=("center",))
    backdrop = await repo.create_asset(asset(kind="backdrop", backdrop_layout=layout))
    assert backdrop.backdrop_layout == layout and (backdrop.anchor, backdrop.facing) == ("center", "none")
    cleared = await repo.update_asset(backdrop.with_(backdrop_layout=None))
    assert cleared.backdrop_layout is None
    async with repo._pool.acquire() as conn:
        assert await conn.fetchval(
            "SELECT backdrop_layout IS NULL FROM project_assets WHERE asset_id = $1", cleared.asset_id)


@needs_db
async def test_a_row_whose_states_have_no_views_key_reads_as_every_state_at_every_view(repo):
    async with repo._pool.acquire() as conn:
        await conn.execute("""
            INSERT INTO project_assets (project_id, asset_id, concept_id, name, kind, views, states)
            VALUES ('old', 'AST-LAMP-001', 'C1', 'Lamp', 'prop', '{front,side,back}',
                    '[{"state_id": "off", "description": "tắt"}, {"state_id": "on", "description": "bật"}]'),
                   ('old', 'AST-SPACE-001', '', 'Space', 'backdrop', '{front}', '[]')""")
    lamp = await repo.get_asset("old", "AST-LAMP-001")
    every = ("front", "side", "back")
    assert [s.views for s in lamp.states] == [every, every]
    assert lamp.to_json()["states"][1] == {"state_id": "on", "description": "bật", "views": list(every)}
    assert (lamp.appearance, lamp.anchor, lamp.facing, lamp.content, lamp.backdrop_layout) == (
        "", "", "", (), None)
    space = await repo.get_asset("old", "AST-SPACE-001")
    assert (space.anchor, space.facing) == ("center", "none")
    saved = await repo.update_asset(lamp.with_(portrayal="Đèn bàn"))
    async with repo._pool.acquire() as conn:
        stored = await conn.fetchval("SELECT states FROM project_assets WHERE asset_id = 'AST-LAMP-001'")
    assert all("views" in st for st in json.loads(stored))
    assert [s.views for s in saved.states] == [every, every]
