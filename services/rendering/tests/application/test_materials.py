"""Use case của bộ vật liệu trên kho giả trong bộ nhớ: nạp, thêm, sửa, xoá, khôi phục."""

from __future__ import annotations

import pytest

from application.materials import Materials
from domain.material import (
    InvalidMaterialError,
    MaterialInUseError,
    MaterialNameTakenError,
    MaterialNotFoundError,
    NotSystemMaterialError,
    SystemMaterialError,
    system_materials,
)
from tests.material_fakes import FakeMaterialRepo


def velvet(**overrides) -> dict:
    raw = {
        "name": "velvet", "label": "Nhung", "group": "material", "ai_description": "vải nhung, rèm",
        "specular_channel": "none", "specular_scale": 0, "texture_channel": "fabric",
        "texture_scale": 0.8, "grain_frequency": 1.1, "thin": False, "emissive": False,
    }
    raw.update(overrides)
    return raw


async def seeded() -> tuple[FakeMaterialRepo, Materials]:
    repo = FakeMaterialRepo()
    await repo.seed()
    return repo, Materials(repo)


async def test_seeding_an_empty_store_gives_the_32_system_materials_in_order():
    _, materials = await seeded()
    rows = await materials.list()
    assert [m.name for m in rows] == [m.name for m in system_materials()] and len(rows) == 32


async def test_a_restart_keeps_the_creator_edit_and_the_system_profile_and_does_not_duplicate():
    repo, materials = await seeded()
    paper = (await materials.update("paper", velvet(name="paper", label="Giấy báo"))).to_json()
    await repo.seed()
    rows = {m.name: m for m in await materials.list()}
    assert len(rows) == 32
    assert rows["paper"].profile.label == "Giấy báo" and rows["paper"].is_modified
    assert rows["paper"].system_profile == {m.name: m for m in system_materials()}["paper"].profile
    assert rows["paper"].to_json()["label"] == paper["label"]


async def test_create_appends_at_the_end_unless_a_position_is_given():
    _, materials = await seeded()
    out = await materials.create(velvet())
    assert (out.position, out.is_system, out.is_modified) == (32, False, False)
    placed = await materials.create(velvet(name="linen", position=3))
    assert placed.position == 3


async def test_create_ignores_server_fields_in_the_body():
    _, materials = await seeded()
    out = await materials.create(velvet(is_system=True, is_modified=True, created_at="x"))
    assert out.is_system is False


async def test_create_rejects_a_taken_name_a_bad_name_and_a_bad_profile():
    _, materials = await seeded()
    with pytest.raises(MaterialNameTakenError, match="Tên vật liệu đã có"):
        await materials.create(velvet(name="paper"))
    with pytest.raises(InvalidMaterialError, match="Tên vật liệu"):
        await materials.create(velvet(name="Nhung"))
    with pytest.raises(InvalidMaterialError, match="Tên vật liệu"):
        await materials.create({k: v for k, v in velvet().items() if k != "name"})
    with pytest.raises(InvalidMaterialError, match="texture_scale"):
        await materials.create(velvet(texture_scale=9))
    with pytest.raises(InvalidMaterialError, match="đối tượng JSON"):
        await materials.create(["velvet"])


async def test_update_replaces_the_whole_profile_and_keeps_the_position_when_absent():
    _, materials = await seeded()
    position = (await materials.update("paper", velvet(name="paper"))).position
    assert position == {m.name: m.position for m in system_materials()}["paper"]
    out = await materials.update("paper", velvet(position=40, name="paper"))
    assert out.position == 40 and out.profile.label == "Nhung"


async def test_update_needs_the_name_in_the_body_to_match_the_path_and_the_material_to_exist():
    _, materials = await seeded()
    with pytest.raises(InvalidMaterialError, match="Không đổi được tên"):
        await materials.update("paper", velvet(name="cardboard"))
    out = await materials.update("paper", {k: v for k, v in velvet().items() if k != "name"})
    assert out.name == "paper"
    with pytest.raises(MaterialNotFoundError):
        await materials.update("nothing", velvet(name="nothing"))
    with pytest.raises(InvalidMaterialError):
        await materials.update("paper", velvet(name="paper", group="x"))


async def test_delete_removes_a_creator_material_that_no_code_uses():
    repo, materials = await seeded()
    await materials.create(velvet())
    repo.codes[("i1", "Rèm")] = '<Shape material="velvetx" />'
    await materials.delete("velvet")
    assert "velvet" not in repo.rows


async def test_delete_refuses_a_system_material_and_an_unknown_one():
    _, materials = await seeded()
    with pytest.raises(SystemMaterialError):
        await materials.delete("paper")
    with pytest.raises(MaterialNotFoundError):
        await materials.delete("nothing")


@pytest.mark.parametrize("code", [
    '<Shape material="velvet" color={c} />', "<Shape material='velvet' />", "<Shape material={'velvet'} />",
    "<Shape material={on ? 'velvet' : 'glass'} />",
])
async def test_delete_refuses_a_material_that_code_still_uses_and_lists_where(code):
    repo, materials = await seeded()
    await materials.create(velvet())
    repo.codes[("i1", "Rèm cửa")] = code
    repo.codes[("BUS-1", "Xe buýt")] = '<Shape material="metal" />'
    with pytest.raises(MaterialInUseError) as caught:
        await materials.delete("velvet")
    assert [u.to_json() for u in caught.value.used_by] == [{"id": "i1", "name": "Rèm cửa"}]
    assert "velvet" in repo.rows


async def test_reset_puts_back_the_system_profile_and_keeps_the_position():
    _, materials = await seeded()
    await materials.update("paper", velvet(name="paper", position=50))
    out = await materials.reset("paper")
    shipped = {m.name: m for m in system_materials()}["paper"]
    assert out.profile == shipped.profile and out.position == 50 and not out.is_modified


async def test_reset_refuses_a_creator_material_and_an_unknown_one():
    _, materials = await seeded()
    await materials.create(velvet())
    with pytest.raises(NotSystemMaterialError):
        await materials.reset("velvet")
    with pytest.raises(MaterialNotFoundError):
        await materials.reset("nothing")
