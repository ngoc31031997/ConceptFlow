"""Thân `timeline-check` hợp lệ, code tài nguyên mẫu, bản giả của file, hồ sơ và bộ dựng cảnh."""

from __future__ import annotations

import copy

from domain.project_asset import AssetNotFoundError, AssetState, ProjectAsset
from domain.shot_timeline import ShotBuilderUnavailableError, ShotBuildFailedError
from tests.kit_fixtures import phatsang_kit

PROJECT = "7c1f2a9e-1111-2222-3333-444455556666"
FOLDER = f"/shared/{PROJECT}/asset-production/v1"
PNG = b"\x89PNG\r\n\x1a\nshot"

ROBOT_CODE = """import React from 'react';
import {Figure} from './conceptflow-mini/illustration';
import {Mechanism, Part} from './conceptflow-mini/skeleton';
export function Robot({state = 'idle', angle = 'front', ...fig}: any) {
  return (
    <Figure {...fig} vw={200} vh={300}>
      <Mechanism>
        <Part name="arm_left" pivot={[60, 120]}><rect x={20} y={120} width={40} height={100} /></Part>
        <Part name="head" pivot={[100, 80]}><circle cx={100} cy={60} r={40} /></Part>
      </Mechanism>
    </Figure>
  );
}
"""
STAR_CODE = "export {Sparkle as Star} from './conceptflow-mini/illustration';\n"
SPACE_CODE = "export const Space = ({layer}: any) => null;\n"
LAMP_CODE = "export function Lamp(fig: any) { return null; }\n"


def records() -> dict[str, ProjectAsset]:
    """Hồ sơ tài sản ở bước Storyboard: một nhân vật có hai trạng thái, một vật, một đèn, một nền."""
    return {
        "AST-ROBOT-001": ProjectAsset(
            project_id=PROJECT, asset_id="AST-ROBOT-001", name="Robot", kind="character", tier="hero",
            views=("front", "side"), states=(AssetState("idle"), AssetState("happy"))),
        "AST-STAR-001": ProjectAsset(
            project_id=PROJECT, asset_id="AST-STAR-001", name="Star", kind="prop", tier="support",
            views=("front",)),
        "AST-LAMP-001": ProjectAsset(
            project_id=PROJECT, asset_id="AST-LAMP-001", name="Lamp", kind="prop", tier="support",
            views=("front",), states=(AssetState("off"), AssetState("on"))),
        "AST-SPACE-001": ProjectAsset(
            project_id=PROJECT, asset_id="AST-SPACE-001", name="Space", kind="backdrop", tier="background",
            views=("front",)),
    }


def codes() -> dict[str, str]:
    """Code tsx đã chốt theo đường dẫn file."""
    return {
        f"{FOLDER}/AST-ROBOT-001.tsx": ROBOT_CODE,
        f"{FOLDER}/AST-STAR-001.tsx": STAR_CODE,
        f"{FOLDER}/AST-LAMP-001.tsx": LAMP_CODE,
        f"{FOLDER}/AST-SPACE-001.tsx": SPACE_CODE,
    }


def drawn_records() -> dict[str, ProjectAsset]:
    """Hồ sơ như `records()`, mỗi tài sản đã vẽ ở bước Storyboard: code hiện tại khác file đã chốt."""
    drawn = {"AST-ROBOT-001": ROBOT_CODE.replace("r={40}", "r={44}"), "AST-STAR-001": STAR_CODE,
             "AST-LAMP-001": LAMP_CODE, "AST-SPACE-001": SPACE_CODE}
    return {asset_id: record.with_(code=drawn[asset_id]) for asset_id, record in records().items()}


def storyboard_asset(asset_id: str, name: str) -> dict:
    """Mục `assets[]` không có file: dựng từ code hiện tại ở bước Storyboard."""
    return {"asset_id": asset_id, "name": name, "version": 0, "source": "storyboard"}


def track(action_id: str, kind: str, params: dict, **over) -> dict:
    """Một track của cả tài sản AST-ROBOT-001 trong 0–2 s, tuyến tính."""
    entry = {"action_id": action_id, "target_asset_id": "AST-ROBOT-001", "part": "", "type": kind,
             "start_time_seconds": 0.0, "end_time_seconds": 2.0, "easing": "linear", "to_state": "",
             "params": params}
    entry.update(over)
    return entry


def body(**over) -> dict:
    """Thân hợp lệ: nền, nhân vật ở góc dưới trái, vật ở góc trên phải, một nhãn, một track."""
    value = {
        "shot_id": "SH-001",
        "duration_seconds": 5.0,
        "kit": phatsang_kit(),
        "frame": {
            "background": {"asset_id": "AST-SPACE-001", "color": "#0F1B3D"},
            "camera_view": "wide",
            "text_color": "#FFFFFF",
            "placements": [
                {"asset_id": "AST-ROBOT-001", "role": "subject", "position": "lower_left", "angle": "front",
                 "state": "idle", "source": "storyboard"},
                {"asset_id": "AST-STAR-001", "role": "main", "position": "upper_right", "angle": "",
                 "state": "", "source": "storyboard"}],
            "on_screen_text": [{"text": "Sao", "min_px": 28, "target": "AST-STAR-001", "style": "callout"}],
        },
        "assets": [
            {"asset_id": a, "name": n, "version": 1, "file_path": f"{FOLDER}/{a}.tsx"}
            for a, n in (("AST-ROBOT-001", "Robot"), ("AST-STAR-001", "Star"), ("AST-SPACE-001", "Space"))],
        "tracks": [track("ACT-001", "translate", {"to_position": "center", "arc": 0})],
    }
    value.update(copy.deepcopy(over))
    return value


class FakeRecords:
    def __init__(self, rows: dict[str, ProjectAsset] | None = None) -> None:
        self.rows = records() if rows is None else rows

    async def get_asset(self, project_id, asset_id):
        if project_id != PROJECT or asset_id not in self.rows:
            raise AssetNotFoundError()
        return self.rows[asset_id]


class FakeFiles:
    def __init__(self, files: dict[str, str] | None = None) -> None:
        self.files = codes() if files is None else files

    def read_code(self, project_id, file_path):
        if file_path not in self.files:
            raise FileNotFoundError(file_path)
        return self.files[file_path]


class FakeBuilder:
    """Bộ dựng giả: ghi lại lệnh, trả PNG cố định, hoặc ném lỗi đã đặt."""

    def __init__(self, fail: str = "", unavailable: str = "") -> None:
        self.calls: list[dict] = []
        self.fail = fail
        self.unavailable = unavailable

    def shot_still(self, scene, width, height, fps, frames, frame):
        self.calls.append({"scene": scene, "width": width, "height": height, "fps": fps, "frames": frames,
                           "frame": frame})
        if self.unavailable:
            raise ShotBuilderUnavailableError(self.unavailable)
        if self.fail:
            raise ShotBuildFailedError(self.fail)
        return PNG


# Cảnh so sánh: hai hố đen lớn ở split_left/split_right do khung đặt, một bảng hai đồng hồ rộng timeline đặt
# thêm ở upper_center, nằm đè lên cả hai.
HOLE_LEFT = "AST-STELLARMASSBLACKHOLE-001"
HOLE_RIGHT = "AST-SUPERMASSIVEBLACKHOLE-001"
TWO_CLOCKS = "AST-TWOCLOCKRECONCILIATION-001"
#: Lỗi bộ dựng trả cho cảnh này như đo ở SH-023: không cặp nào quá 1/4 nhưng hai hố đen cùng che 31% bảng
#: đồng hồ; thông báo của Error mà `ShotScene` ném, trong câu bọc của trình duyệt.
COMPARISON_OVERLAP_ERROR = (
    f"Error: placement_overlap: {TWO_CLOCKS} overlaps {HOLE_LEFT}+{HOLE_RIGHT} (0.31)\n"
    "    at ShotScene (bundle.js:1:2)")
#: Lỗi bộ dựng khi bảng đồng hồ che cả từng hố đen lẫn hợp của hai hố đen.
COMPARISON_PAIR_AND_UNION_ERROR = (
    f"Error: placement_overlap: {TWO_CLOCKS} overlaps {HOLE_LEFT} (0.26); "
    f"placement_overlap: {TWO_CLOCKS} overlaps {HOLE_RIGHT} (0.26); "
    f"placement_overlap: {TWO_CLOCKS} overlaps {HOLE_LEFT}+{HOLE_RIGHT} (0.40)")


#: Lỗi bộ dựng khi đèn gắn vào bộ phận `head` mà robot không vẽ ra bộ phận đó, trong câu bọc của trình duyệt.
ATTACH_PART_MISSING_ERROR = (
    "Error: attach_part_missing: AST-ROBOT-001 has no part head\n    at ShotScene (bundle.js:1:2)")


def attached_body(**over) -> dict:
    """Thân hợp lệ có thêm đèn (timeline đặt) gắn lên bộ phận `head` của robot thay vì một ô của khung."""
    value = body(**over)
    value["frame"]["placements"].append({
        "asset_id": "AST-LAMP-001", "role": "", "angle": "", "state": "", "source": "timeline",
        "attach": {"asset_id": "AST-ROBOT-001", "part": "head", "side": "on", "ratio": 0.2}})
    value["assets"].append({"asset_id": "AST-LAMP-001", "name": "Lamp", "version": 1,
                            "file_path": f"{FOLDER}/AST-LAMP-001.tsx"})
    return value

def comparison_records() -> dict[str, ProjectAsset]:
    """Hồ sơ của cảnh so sánh: hai hố đen, bảng hai đồng hồ, nền."""
    rows = {
        asset_id: ProjectAsset(project_id=PROJECT, asset_id=asset_id, name=name, kind="prop", tier=tier,
                               views=("front",))
        for asset_id, name, tier in ((HOLE_LEFT, "StellarHole", "hero"),
                                     (HOLE_RIGHT, "SupermassiveHole", "hero"),
                                     (TWO_CLOCKS, "TwoClocks", "support"))}
    rows["AST-SPACE-001"] = records()["AST-SPACE-001"]
    return rows


def comparison_codes() -> dict[str, str]:
    """Code tsx đã chốt của cảnh so sánh."""
    files = {f"{FOLDER}/{a}.tsx": f"export function {n}(fig: any) {{ return null; }}\n"
             for a, n in ((HOLE_LEFT, "StellarHole"), (HOLE_RIGHT, "SupermassiveHole"),
                          (TWO_CLOCKS, "TwoClocks"))}
    files[f"{FOLDER}/AST-SPACE-001.tsx"] = SPACE_CODE
    return files


def comparison_body(**over) -> dict:
    """Thân của cảnh so sánh: khung `comparison` đặt hai hố đen, timeline đặt thêm bảng hai đồng hồ."""
    value = body(
        frame={
            "background": {"asset_id": "AST-SPACE-001", "color": "#0F1B3D"},
            "camera_view": "comparison",
            "text_color": "#FFFFFF",
            "placements": [
                {"asset_id": HOLE_LEFT, "role": "subject", "position": "split_left", "angle": "front",
                 "state": "", "source": "storyboard"},
                {"asset_id": HOLE_RIGHT, "role": "main", "position": "split_right", "angle": "front",
                 "state": "", "source": "storyboard"},
                {"asset_id": TWO_CLOCKS, "role": "", "position": "upper_center", "angle": "",
                 "state": "", "source": "timeline"}],
            "on_screen_text": [
                {"text": "Khối lượng sao", "min_px": 28, "target": HOLE_LEFT, "style": "callout"},
                {"text": "Siêu nặng", "min_px": 28, "target": HOLE_RIGHT, "style": "callout"}],
        },
        assets=[{"asset_id": a, "name": n, "version": 1, "file_path": f"{FOLDER}/{a}.tsx"}
                for a, n in ((HOLE_LEFT, "StellarHole"), (HOLE_RIGHT, "SupermassiveHole"),
                             (TWO_CLOCKS, "TwoClocks"), ("AST-SPACE-001", "Space"))],
        tracks=[])
    value.update(copy.deepcopy(over))
    return value
