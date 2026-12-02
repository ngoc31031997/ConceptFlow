"""The material table every Remotion render receives as its `materials` input prop.

The previewer runs against a stand-in renderer (this Python interpreter in place of Node) that answers
with the request it received, so these tests need neither Node nor a browser; the material table reads
an in-memory repository.
"""

from __future__ import annotations

import asyncio
import base64
import json
import sys
import textwrap

import pytest

from adapters.rendering.illustration_previewer import IllustrationPreviewer, IllustrationPreviewError
from adapters.rendering.material_table import DatabaseMaterialTable, MaterialTableError, materials_prop
from application.materials import Materials
from domain.material import system_materials
from tests.kit_fixtures import phatsang_kit
from tests.material_fakes import FakeMaterialRepo
from tests.material_fixtures import MATERIALS_FIXTURE, materials_fixture_text, system_materials_prop

#: Answers every request with the request itself (base64 JSON in `png`), so a test sees what was sent.
ECHO_RENDERER = """
    import base64, json, sys
    print(json.dumps({"ready": True}), flush=True)
    for line in sys.stdin:
        req = json.loads(line)
        sent = base64.b64encode(json.dumps(req).encode()).decode()
        print(json.dumps({"id": req["id"], "ok": True, "png": sent}), flush=True)
"""


def echo_previewer(tmp_path, table) -> IllustrationPreviewer:
    (tmp_path / "illustration_preview.mjs").write_text(textwrap.dedent(ECHO_RENDERER))
    return IllustrationPreviewer(tmp_path, table, timeout_seconds=10, node=sys.executable)


def sent_materials(png_b64: str) -> dict[str, dict]:
    request = json.loads(base64.b64decode(png_b64))
    return {m["name"]: m for m in request["materials"]}


async def seeded_table() -> tuple[FakeMaterialRepo, DatabaseMaterialTable]:
    repo = FakeMaterialRepo()
    await repo.seed()
    return repo, DatabaseMaterialTable(repo, asyncio.get_running_loop())


def test_the_kit_test_fixture_is_the_generated_system_table():
    assert MATERIALS_FIXTURE.read_text(encoding="utf-8") == materials_fixture_text(), (
        "tests/fixtures/materials.json is stale: run `python -m tests.material_fixtures`")


def test_the_prop_is_every_material_in_order_without_its_ai_description():
    prop = materials_prop(system_materials())
    assert [m["name"] for m in prop] == [m.name for m in system_materials()]
    assert all("ai_description" not in m for m in prop)
    paper = next(m for m in prop if m["name"] == "paper")
    assert paper["texture_channel"] == "fabric" and paper["thin"] is True
    assert paper["softness"] == 0 and next(m for m in prop if m["name"] == "smoke")["softness"] > 0


async def test_a_worker_thread_reads_the_table_from_the_database():
    _, table = await seeded_table()
    assert await asyncio.to_thread(table.current) == system_materials_prop()


async def test_reading_on_the_event_loop_thread_is_refused_instead_of_hanging():
    _, table = await seeded_table()
    with pytest.raises(MaterialTableError, match="luồng làm việc"):
        table.current()


async def test_an_empty_table_or_a_failing_database_is_an_error_never_a_guess():
    empty = DatabaseMaterialTable(FakeMaterialRepo(), asyncio.get_running_loop())
    with pytest.raises(MaterialTableError, match="rỗng"):
        await asyncio.to_thread(empty.current)

    class Down:
        async def list_materials(self):
            raise ConnectionError("connection refused")

    down = DatabaseMaterialTable(Down(), asyncio.get_running_loop())
    with pytest.raises(MaterialTableError, match="connection refused"):
        await asyncio.to_thread(down.current)


async def test_every_previewer_request_carries_the_material_table(tmp_path):
    _, table = await seeded_table()
    previewer = echo_previewer(tmp_path, table)
    try:
        out = await asyncio.to_thread(previewer.preview, phatsang_kit(), "Sheet", "", None, False)
        assert out.ok and set(sent_materials(out.png)) == {m.name for m in system_materials()}
    finally:
        previewer.close()


async def test_an_edited_profile_reaches_the_next_render_without_a_restart(tmp_path):
    repo, table = await seeded_table()
    previewer = echo_previewer(tmp_path, table)
    try:
        before = await asyncio.to_thread(previewer.preview, phatsang_kit(), "Sheet", "", None, False)
        assert sent_materials(before.png)["paper"]["texture_scale"] == 0.5

        paper = await repo.get_material("paper")
        await Materials(repo).update("paper", {**paper.profile.to_json(), "texture_scale": 0.9})

        after = await asyncio.to_thread(previewer.preview, phatsang_kit(), "Sheet", "", None, False)
        assert sent_materials(after.png)["paper"]["texture_scale"] == 0.9
        assert sent_materials(after.png)["paper"]["is_modified"] is True
    finally:
        previewer.close()


async def test_a_previewer_whose_table_cannot_be_read_does_not_render(tmp_path):
    empty = DatabaseMaterialTable(FakeMaterialRepo(), asyncio.get_running_loop())
    previewer = echo_previewer(tmp_path, empty)
    try:
        with pytest.raises(IllustrationPreviewError, match="rỗng"):
            await asyncio.to_thread(previewer.preview, phatsang_kit(), "Sheet")
        assert previewer._proc is None
    finally:
        previewer.close()
