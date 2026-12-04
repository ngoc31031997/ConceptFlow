import httpx

from adapters.http.check_server import create_check_app
from adapters.rendering.typescript_checker import TypeScriptCheckError
from application.check_script import CheckDiagnostic, CheckOutcome
from tests.kit_fixtures import phatsang_kit
from tests.material_fixtures import system_materials_prop


class Fake:
    def __init__(self, outcome=None, raises=None):
        self.outcome, self.raises, self.calls = outcome, raises, []

    def check(self, engine, code, scene_class_name, layout=None):
        self.calls.append((engine, code, scene_class_name))
        self.layouts = getattr(self, "layouts", []) + [layout]
        if self.raises:
            raise self.raises
        return self.outcome


def client(fake):
    return httpx.AsyncClient(transport=httpx.ASGITransport(app=create_check_app(fake)), base_url="http://r")


async def test_returns_diagnostics():
    fake = Fake(CheckOutcome(False, [CheckDiagnostic("boom", 4)]))
    body = {"kit": phatsang_kit(), "code": "c", "scene_class_name": "creator"}
    r = await client(fake).post("/v1/check/remotion", json=body)
    assert r.status_code == 200
    assert r.json() == {
        "ok": False,
        "diagnostics": [{"message": "boom", "line": 4, "kind": "compile", "rule": ""}],
        "warnings": [],
    }
    assert fake.calls == [("remotion", "c", "creator")]
    assert fake.layouts[0].subtitle_band is None and fake.layouts[0].video_font == ""
    assert fake.layouts[0].kit == phatsang_kit()


async def test_layout_diagnostics_warnings_and_context_cross_the_wire():
    from domain.layout_rules import SubtitleBand

    overflow = CheckDiagnostic("Shot 1.2, frame 85%: nhãn tràn", 62, "layout", "text_overflow")
    fake = Fake(CheckOutcome(False, [overflow], ["Bố cục: Shot 1.3: vật lớn nhất nhỏ"]))
    r = await client(fake).post("/v1/check/remotion", json={
        "kit": phatsang_kit(), "code": "c", "scene_class_name": "creator",
        "subtitle_band": {"edge": "bottom", "px": 240}, "video_font": "Montserrat"})
    assert r.json()["diagnostics"] == [
        {"message": "Shot 1.2, frame 85%: nhãn tràn", "line": 62, "kind": "layout", "rule": "text_overflow"}
    ]
    assert r.json()["warnings"] == ["Bố cục: Shot 1.3: vật lớn nhất nhỏ"]
    assert fake.layouts[0].subtitle_band == SubtitleBand("bottom", 240)
    assert fake.layouts[0].video_font == "Montserrat"


async def test_a_nonsense_subtitle_band_is_rejected():
    fake = Fake(CheckOutcome(True))
    r = await client(fake).post(
        "/v1/check/remotion",
        json={"kit": phatsang_kit(), "code": "c", "subtitle_band": {"edge": "bottom", "px": 0}},
    )
    assert r.status_code == 400 and fake.calls == []
    r = await client(fake).post(
        "/v1/check/remotion",
        json={"kit": phatsang_kit(), "code": "c", "subtitle_band": {"edge": "left", "px": 9}},
    )
    assert r.status_code == 422


async def test_there_is_no_manim_route():
    fake = Fake(CheckOutcome(True))
    body = {"kit": phatsang_kit(), "code": "c", "scene_class_name": "XScene"}
    r = await client(fake).post("/v1/check/manim", json=body)
    assert r.status_code == 404 and fake.calls == []


async def test_bad_input_is_400_and_a_broken_checker_is_503_never_ok():
    c = client(Fake(raises=ValueError("code is empty")))
    r = await c.post("/v1/check/remotion", json={"kit": phatsang_kit(), "code": ""})
    assert r.status_code == 400
    r = await client(Fake(raises=TypeScriptCheckError("tsc not found"))).post(
        "/v1/check/remotion", json={"kit": phatsang_kit(), "code": "c"}
    )
    assert r.status_code == 503 and "ok" not in r.json()


async def test_metrics_report_wait_run_timeouts_and_overlap_with_render():
    from adapters.http.check_metrics import CheckMetrics

    metrics = CheckMetrics()
    app = create_check_app(Fake(CheckOutcome(True)), metrics=metrics)
    c = httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://r")

    await c.post("/v1/check/remotion", json={"kit": phatsang_kit(), "code": "c"})
    with metrics.command_running():
        await c.post("/v1/check/remotion", json={"kit": phatsang_kit(), "code": "c"})
    app_broken = create_check_app(
        Fake(raises=TypeScriptCheckError("tsc timed out after 90s")), metrics=metrics
    )
    cb = httpx.AsyncClient(transport=httpx.ASGITransport(app=app_broken), base_url="http://r")
    await cb.post("/v1/check/remotion", json={"kit": phatsang_kit(), "code": "c"})

    snap = (await c.get("/metrics/checks")).json()
    assert snap["checks_total"] == 3
    assert snap["checks_overlapping_render"] == 1
    assert snap["checks_timed_out"] == 1
    assert snap["renders_running"] == 0
    assert snap["wait_seconds"]["p95"] >= 0 and snap["window"] == 3


async def test_a_check_without_a_pinned_kit_is_refused_before_it_runs():
    fake = Fake(CheckOutcome(True))
    r = await client(fake).post("/v1/check/remotion", json={"code": "c", "scene_class_name": "creator"})
    assert r.status_code == 422 and fake.calls == []


# --- kits, stills and the kit-aware preview ----------------------------------------

import pytest  # noqa: E402

from application.preview_illustration import IllustrationPreview  # noqa: E402
from application.stills import StillsUseCase  # noqa: E402


class StillWriter:
    def __init__(self):
        self.calls = []

    def materials(self):
        return system_materials_prop()

    def still(self, kit, materials, composition, output, frame=10, props=None):
        self.calls.append((kit, composition))
        with open(output, "wb") as f:
            f.write(b"png")


def app_with_stills(tmp_path, writer=None):
    writer = writer or StillWriter()
    use_case = StillsUseCase(writer, tmp_path)
    app = create_check_app(Fake(CheckOutcome(True)), stills=use_case)
    return httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://r"), writer


async def test_a_still_is_rendered_once_then_reported_as_a_cache_hit(tmp_path):
    c, writer = app_with_stills(tmp_path)
    body = {"composition": "sample-fig-wide", "kit": phatsang_kit()}
    first = (await c.post("/v1/stills", json=body)).json()
    second = (await c.post("/v1/stills", json=body)).json()
    assert first["cache_hit"] is False and second["cache_hit"] is True and first["file"] == second["file"]
    assert len(writer.calls) == 1 and (tmp_path / first["file"]).exists()


@pytest.mark.parametrize("kit", [{}, "nope", {"grain": 0.1}])
async def test_a_still_needs_a_valid_kit(tmp_path, kit):
    c, writer = app_with_stills(tmp_path)
    r = await c.post("/v1/stills", json={"composition": "sample-fig-wide", "kit": kit})
    assert r.status_code in (400, 422) and writer.calls == []


async def test_a_still_with_an_out_of_range_number_names_the_field(tmp_path):
    c, writer = app_with_stills(tmp_path)
    kit = phatsang_kit()
    kit["grain"] = 3
    r = await c.post("/v1/stills", json={"composition": "sample-fig-wide", "kit": kit})
    assert r.status_code == 400 and "kit.grain" in r.json()["error"] and writer.calls == []


async def test_the_kits_endpoint_is_gone(tmp_path):
    c, _ = app_with_stills(tmp_path)
    assert (await c.get("/v1/kits")).status_code == 404


async def test_a_renderer_that_cannot_run_is_a_503_never_a_file(tmp_path):
    from adapters.rendering.illustration_previewer import IllustrationPreviewError

    class Down(StillWriter):
        def still(self, *a, **k):
            raise IllustrationPreviewError("browser down")

    c, _ = app_with_stills(tmp_path, Down())
    r = await c.post("/v1/stills", json={"composition": "sample-fig-wide", "kit": phatsang_kit()})
    assert r.status_code == 503 and "browser down" in r.json()["error"]
    assert list(tmp_path.iterdir()) == []


async def test_pruning_reports_what_it_removed_and_refuses_a_negative_age(tmp_path):
    c, _ = app_with_stills(tmp_path)
    ok = await c.post("/v1/stills/prune", json={"keep": [], "min_age_hours": 24})
    assert ok.status_code == 200 and ok.json() == {"removed": []}
    bad = await c.post("/v1/stills/prune", json={"keep": [], "min_age_hours": -1})
    assert bad.status_code == 400


async def test_stills_are_off_when_not_configured():
    c = client(Fake(CheckOutcome(True)))
    assert (await c.post("/v1/stills", json={"composition": "x", "kit": phatsang_kit()})).status_code == 404


async def test_a_preview_without_a_pinned_kit_is_refused_before_it_runs():
    c = client(Fake(CheckOutcome(True)))
    r = await c.post("/v1/illustrations/preview", json={"name": "Bus"})
    assert r.status_code == 422


class RecordingPreview:
    """Use case xem trước giả: ghi lại đối số, trả một hình đạt."""

    def __init__(self):
        self.args = None

    def run(self, *args):
        self.args = args
        return IllustrationPreview(True, png="cG5n")


@pytest.mark.parametrize(("tier", "detail"), [
    ("hero", "rich"), ("support", "medium"), ("background", "silhouette"),
])
async def test_a_preview_is_checked_at_the_detail_level_of_its_tier(tier, detail):
    preview = RecordingPreview()
    app = create_check_app(Fake(CheckOutcome(True)), illustrations=preview)
    c = httpx.AsyncClient(transport=httpx.ASGITransport(app=app), base_url="http://r")
    r = await c.post("/v1/illustrations/preview", json={"name": "Bus", "kit": phatsang_kit(), "tier": tier})
    assert r.status_code == 200 and r.json()["ok"] is True
    assert preview.args[-1] == detail


# --- fonts -------------------------------------------------------------------------

async def test_the_fonts_endpoint_lists_the_installed_fonts_and_the_default():
    c = client(Fake(CheckOutcome(True)))
    r = await c.get("/v1/fonts")
    assert r.status_code == 200
    assert r.json() == {
        "fonts": ["Be Vietnam Pro", "Montserrat", "Cormorant Garamond"], "default": "Be Vietnam Pro",
    }


@pytest.mark.parametrize("content", [None, "{not json", "[]", '{"fonts": [], "default": "A"}',
                                     '{"fonts": ["A"], "default": "B"}', '{"fonts": [1], "default": 1}'])
async def test_the_fonts_endpoint_fails_loudly_when_the_list_is_bad(tmp_path, monkeypatch, content):
    path = tmp_path / "fonts.json"
    if content is not None:
        path.write_text(content)
    monkeypatch.setattr("adapters.http.check_server.FONTS_FILE", path)
    r = await client(Fake(CheckOutcome(True))).get("/v1/fonts")
    assert r.status_code == 500 and "fonts.json" in r.json()["error"]


# --- asset types -------------------------------------------------------------------

async def test_the_asset_types_endpoint_lists_groups_and_types_with_their_defaults():
    r = await client(Fake(CheckOutcome(True))).get("/v1/asset-types")
    assert r.status_code == 200
    body = r.json()
    assert len(body["groups"]) == 9 and len(body["types"]) == 39
    device = next(t for t in body["types"] if t["type_id"] == "device")
    assert device["group_id"] == "prop" and device["kind"] == "prop" and device["needs_articulation"] is True
    groups = {g["group_id"] for g in body["groups"]}
    assert all(t["group_id"] in groups for t in body["types"])
