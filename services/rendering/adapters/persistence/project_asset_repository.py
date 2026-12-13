"""PostgreSQL cho tài sản dự án: bảng `project_assets` và bộ đếm mã `project_asset_counters`."""

from __future__ import annotations

import json

import asyncpg

from domain.illustration import CodeFinding, format_time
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
    explicit_state_views,
    format_asset_id,
    name_key,
)

COLUMNS = """project_id, asset_id, concept_id, name, kind, tier, closest_view, interactions, views, portrayal,
    must_not_imply, palette_tokens, expressions, articulation, base_illustration_id, units, code, version,
    preview_path, status, to_library, library_folder_id, library_illustration_id, warnings, created_at,
    updated_at, "group", type, parent_asset_id, visual_rule_refs, states, appearance, scale_ref, scale_ratio,
    anchor, facing, content, backdrop_layout"""


def _json_list(value: object) -> list[dict]:
    """Mảng JSONB đọc từ asyncpg: chuỗi JSON khi không có codec, hoặc đã là list."""
    return json.loads(value) if isinstance(value, str) else list(value or [])


def _json_object(value: object) -> dict | None:
    """Object JSONB có thể NULL đọc từ asyncpg: chuỗi JSON khi không có codec, dict, hoặc None."""
    if value is None:
        return None
    return json.loads(value) if isinstance(value, str) else dict(value)


def _states(raw: list[dict], views: tuple[str, ...]) -> tuple[AssetState, ...]:
    """Trạng thái đã lưu với góc tường minh; hàng mà không trạng thái nào có khoá `views` là hàng lưu khi
    trạng thái chưa có góc riêng, đọc ra mọi trạng thái ở mọi góc."""
    states = tuple(
        AssetState(
            state_id=st["state_id"], description=st.get("description", ""),
            views=tuple(st.get("views") or ()))
        for st in raw)
    return explicit_state_views(states, views, legacy=not any("views" in st for st in raw))


def _backdrop_layout(value: object) -> BackdropLayout | None:
    raw = _json_object(value)
    if raw is None:
        return None
    return BackdropLayout(
        layers=tuple(
            BackdropLayer(layer=item["layer"], description=item.get("description", ""))
            for item in raw.get("layers", [])),
        horizon=raw.get("horizon", ""), free_zones=tuple(raw.get("free_zones", [])))


def _to_asset(row: asyncpg.Record) -> ProjectAsset:
    (project_id, asset_id, concept_id, name, kind, tier, closest_view, interactions, views, portrayal,
     must_not_imply, palette_tokens, expressions, articulation, base_id, units, code, version, preview_path,
     status, to_library, folder_id, library_id, warnings, created, updated, group, type_id, parent_id,
     rule_refs, states, appearance, scale_ref, scale_ratio, anchor, facing, content,
     backdrop_layout) = tuple(row)
    views = tuple(views or ())
    return ProjectAsset(
        project_id=project_id, asset_id=asset_id, concept_id=concept_id, name=name, kind=kind,
        group=group, type=type_id,
        parent_asset_id=parent_id, visual_rule_refs=tuple(rule_refs or ()),
        states=_states(_json_list(states), views),
        tier=tier, closest_view=closest_view,
        interactions=tuple(
            AssetInteraction(verb=i["verb"], target=i.get("target", ""), part=i.get("part", ""))
            for i in _json_list(interactions)),
        views=views,
        portrayal=portrayal, appearance=appearance, scale_ref=scale_ref, scale_ratio=float(scale_ratio),
        anchor=anchor, facing=facing,
        content=tuple(AssetContent(slot=c["slot"], text=c.get("text", "")) for c in _json_list(content)),
        backdrop_layout=_backdrop_layout(backdrop_layout),
        must_not_imply=tuple(must_not_imply or ()),
        palette_tokens=tuple(palette_tokens or ()), expressions=tuple(expressions or ()),
        articulation=tuple(
            AssetArticulation(part=a["part"], pivot=a.get("pivot", "")) for a in _json_list(articulation)),
        base_illustration_id=base_id, units=tuple(units or ()), code=code, version=version,
        preview_path=preview_path,
        status=AssetStatus(status), to_library=to_library, library_folder_id=folder_id,
        library_illustration_id=library_id,
        warnings=tuple(CodeFinding(message=w["message"], line=w.get("line")) for w in _json_list(warnings)),
        created_at=format_time(created), updated_at=format_time(updated))


def _warnings_json(asset: ProjectAsset) -> str:
    return json.dumps([w.to_json() for w in asset.warnings], ensure_ascii=False)


def _interactions_json(asset: ProjectAsset) -> str:
    return json.dumps([i.to_json() for i in asset.interactions], ensure_ascii=False)


def _articulation_json(asset: ProjectAsset) -> str:
    return json.dumps([a.to_json() for a in asset.articulation], ensure_ascii=False)


def _states_json(asset: ProjectAsset) -> str:
    return json.dumps([s.to_json() for s in asset.states], ensure_ascii=False)


def _content_json(asset: ProjectAsset) -> str:
    return json.dumps([c.to_json() for c in asset.content], ensure_ascii=False)


def _backdrop_layout_json(asset: ProjectAsset) -> str | None:
    """Bố cục phông thành JSON; không có bố cục thì SQL NULL."""
    if asset.backdrop_layout is None:
        return None
    return json.dumps(asset.backdrop_layout.to_json(), ensure_ascii=False)


class ProjectAssetRepository:
    def __init__(self, pool: asyncpg.Pool) -> None:
        self._pool = pool

    async def list_assets(self, project_id: str) -> list[ProjectAsset]:
        rows = await self._pool.fetch(
            f"SELECT {COLUMNS} FROM project_assets WHERE project_id = $1 ORDER BY created_at, asset_id",
            project_id)
        return [_to_asset(r) for r in rows]

    async def get_asset(self, project_id: str, asset_id: str) -> ProjectAsset:
        row = await self._pool.fetchrow(
            f"SELECT {COLUMNS} FROM project_assets WHERE project_id = $1 AND asset_id = $2",
            project_id, asset_id)
        if row is None:
            raise AssetNotFoundError()
        return _to_asset(row)

    async def create_asset(self, asset: ProjectAsset) -> ProjectAsset:
        """Cấp mã từ bộ đếm của `(dự án, tên)` rồi chèn hàng, cùng một giao dịch; mã bị bỏ qua khi chèn
        hỏng vẫn không được cấp lại."""
        async with self._pool.acquire() as conn, conn.transaction():
            number = await conn.fetchval(
                """
                INSERT INTO project_asset_counters (project_id, name_key, last_number) VALUES ($1, $2, 1)
                ON CONFLICT (project_id, name_key)
                DO UPDATE SET last_number = project_asset_counters.last_number + 1
                RETURNING last_number
                """, asset.project_id, name_key(asset.name))
            row = await conn.fetchrow(
                f"""
                INSERT INTO project_assets (project_id, asset_id, concept_id, name, kind, tier, portrayal,
                    must_not_imply, palette_tokens, expressions, base_illustration_id, units, status,
                    to_library, library_folder_id, closest_view, interactions, views, articulation,
                    "group", type, parent_asset_id, visual_rule_refs, states, appearance, scale_ref,
                    scale_ratio, anchor, facing, content, backdrop_layout)
                VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'planned', $13, $14, $15,
                    $16::jsonb, $17, $18::jsonb, $19, $20, $21, $22, $23::jsonb, $24, $25, $26, $27, $28,
                    $29::jsonb, $30::jsonb)
                RETURNING {COLUMNS}
                """, asset.project_id, format_asset_id(asset.name, number), asset.concept_id, asset.name,
                asset.kind, asset.tier, asset.portrayal, list(asset.must_not_imply),
                list(asset.palette_tokens), list(asset.expressions), asset.base_illustration_id,
                list(asset.units), asset.to_library, asset.library_folder_id, asset.closest_view,
                _interactions_json(asset), list(asset.views), _articulation_json(asset),
                asset.group, asset.type, asset.parent_asset_id, list(asset.visual_rule_refs),
                _states_json(asset), asset.appearance, asset.scale_ref, asset.scale_ratio, asset.anchor,
                asset.facing, _content_json(asset), _backdrop_layout_json(asset))
        return _to_asset(row)

    async def update_asset(self, asset: ProjectAsset) -> ProjectAsset:
        row = await self._pool.fetchrow(
            f"""
            UPDATE project_assets SET concept_id = $3, name = $4, kind = $5, tier = $6, portrayal = $7,
                must_not_imply = $8, palette_tokens = $9, expressions = $10, base_illustration_id = $11,
                units = $12, code = $13, version = $14, preview_path = $15, status = $16, to_library = $17,
                library_folder_id = $18, library_illustration_id = $19, warnings = $20::jsonb,
                closest_view = $21, interactions = $22::jsonb, views = $23, articulation = $24::jsonb,
                "group" = $25, type = $26, parent_asset_id = $27, visual_rule_refs = $28,
                states = $29::jsonb, appearance = $30, scale_ref = $31, scale_ratio = $32, anchor = $33,
                facing = $34, content = $35::jsonb, backdrop_layout = $36::jsonb, updated_at = now()
            WHERE project_id = $1 AND asset_id = $2
            RETURNING {COLUMNS}
            """, asset.project_id, asset.asset_id, asset.concept_id, asset.name, asset.kind, asset.tier,
            asset.portrayal, list(asset.must_not_imply), list(asset.palette_tokens), list(asset.expressions),
            asset.base_illustration_id, list(asset.units), asset.code, asset.version, asset.preview_path,
            asset.status.value, asset.to_library, asset.library_folder_id, asset.library_illustration_id,
            _warnings_json(asset), asset.closest_view, _interactions_json(asset), list(asset.views),
            _articulation_json(asset), asset.group, asset.type, asset.parent_asset_id,
            list(asset.visual_rule_refs), _states_json(asset), asset.appearance, asset.scale_ref,
            asset.scale_ratio, asset.anchor, asset.facing, _content_json(asset), _backdrop_layout_json(asset))
        if row is None:
            raise AssetNotFoundError()
        return _to_asset(row)

    async def delete_asset(self, project_id: str, asset_id: str) -> None:
        """Xoá hàng; bộ đếm giữ nguyên nên mã không được cấp lại."""
        await self._pool.execute(
            "DELETE FROM project_assets WHERE project_id = $1 AND asset_id = $2", project_id, asset_id)
