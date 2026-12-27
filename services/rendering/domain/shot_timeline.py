"""Timeline của một shot cho bộ dựng cảnh tất định: từ vựng, bảng tham số, quy ước chiều và bộ kiểm.

Bộ dựng (`ShotScene` trong `remotion_project/src/conceptflow-mini/shot.tsx`) ghép cảnh của một shot từ bố cục
khung storyboard, file tsx tài nguyên đã chốt (ảnh xem trước có thể dựng từ code tài sản hiện tại ở bước
Storyboard), action của motion-spec và tham số của timeline. Module này là nguồn duy nhất của bảng tham số,
khoảng cho phép và quy ước chiều (`dx`/`dy`, `to_degrees`, `arc`, `amount` của `deform`): bộ dựng tính đúng
theo các quy ước này, bộ kiểm dùng các khoảng này, và lời prompt điền tham số đọc `SIGN_CONVENTIONS`. Xem
ADR-0063.

Bộ kiểm không đổi gì và không đoán: thân sai hình dạng là `InvalidShotRequestError` (400); mọi điều bộ dựng
không dựng được là một `TimelineIssue` có mã rõ (`asset_file_missing`, `component_missing`, `part_missing`,
`params_invalid`, `AN-UNSUPPORTED`), và có mục nào thì không dựng. Chồng lấn giữa các hình chỉ bộ dựng đo được
(hộp hình thật): lỗi `placement_overlap: …` của bộ dựng được đọc lại thành mục `placement_overlap`
(`placement_overlap_issues`). Tài sản gắn vào bộ phận của tài sản khác (`attach`) được đặt theo hộp bộ phận
mà chỉ bộ dựng đo được; bộ phận không vẽ ra là lỗi `attach_part_missing: …`, đọc lại thành mục
`attach_part_missing` (`builder_issues` gom cả hai).
"""

from __future__ import annotations

import math
import re
from collections.abc import Mapping
from dataclasses import dataclass, field

from domain.illustration import IllustrationError
from domain.illustration_style import PART_NAME_RE, PART_RE
from domain.kit import InvalidKitError, validate_kit
from domain.project_asset import ANGLES, ASSET_ID_RE, KIND_BACKDROP, TIER_HERO, TIER_SUPPORT
from domain.storyboard import (
    CAMERA_VIEWS,
    COLOR_RE,
    FRAME_HEIGHT,
    FRAME_WIDTH,
    LABEL_STYLES,
    MAX_TEXT_LINES,
    MAX_TEXT_PX,
    POSITIONS,
    ROLES,
    SHOT_ID_RE,
)

# --- sân khấu và thời gian ------------------------------------------------------------------------------

#: Toạ độ của mọi tham số tính trên sân khấu này (đúng khung storyboard), gốc ở góc trên bên trái, trục y
#: hướng xuống; cả sân khấu được phóng đều sang cỡ video.
STAGE_WIDTH = FRAME_WIDTH
STAGE_HEIGHT = FRAME_HEIGHT
#: Số khung mỗi giây của ảnh xem trước một khung (`timeline-check`); vị trí ở một thời điểm không phụ
#: thuộc fps.
STILL_FPS = 30
#: Thời lượng dài nhất của một shot bộ dựng nhận.
MAX_SHOT_SECONDS = 600.0
#: Sai số làm tròn cho phép khi so thời điểm của action với thời lượng shot.
TIME_EPSILON = 1e-6

# --- từ vựng ----------------------------------------------------------------------------------------------

ACTION_TYPES = ("translate", "scale", "rotate", "fade_in", "fade_out", "deform", "state_change")
EASINGS = ("linear", "ease-in", "ease-out", "ease-in-out")
#: Đích `to_position` ngay ngoài mép tương ứng của sân khấu (thêm vào từ vựng vị trí của khung).
OFF_POSITIONS = ("off_left", "off_right", "off_top", "off_bottom")
TARGET_POSITIONS = POSITIONS + OFF_POSITIONS
#: Điểm của hộp hình mà `scale`, `rotate`, `deform` của cả tài sản lấy làm tâm.
ORIGINS = ("center", "top", "bottom")
DEFORM_MODES = ("squash_stretch", "skew_x", "skew_y")
TRANSITIONS = ("cut", "crossfade")
#: Nguồn của một placement: khung storyboard đã duyệt, hoặc vị trí timeline đặt thêm (`extra_placements`).
SOURCE_STORYBOARD = "storyboard"
SOURCE_TIMELINE = "timeline"
PLACEMENT_SOURCES = (SOURCE_STORYBOARD, SOURCE_TIMELINE)
#: Chỗ tài sản gắn nằm trên bộ phận nó gắn vào (cùng bảng với `ATTACH_SIDES` của `stage.tsx`): `on` giữa hộp
#: bộ phận, bốn chỗ còn lại sát cạnh tương ứng của hộp đó.
ATTACH_SIDES = ("on", "above", "below", "left", "right")
#: Các khoá của `attach` trên một placement, đủ cả bốn.
ATTACH_KEYS = ("asset_id", "part", "side", "ratio")
#: Tên bộ phận được gắn vào: `name` của một `<Part>` hay tên xương của `<Person>`; rỗng là cả tài sản.
ATTACH_PART_RE = re.compile(r"^[A-Za-z][A-Za-z0-9_-]{0,63}$")

# --- khoảng cho phép ---------------------------------------------------------------------------------------

MAX_ARC = 0.5
ASSET_SCALE_RANGE = (0.05, 8.0)
PART_SCALE_RANGE = (0.1, 4.0)
MAX_DEGREES = 720.0
#: `by` của một bộ phận tính theo cạnh dài của hình vẽ, mỗi số trong [-1; 1].
MAX_PART_SHIFT = 1.0
MAX_DEFORM = 0.5

# --- quy ước chiều ----------------------------------------------------------------------------------------

#: Quy ước chiều của tham số, đúng như bộ dựng tính. Lời prompt điền tham số chép bảng này nguyên văn.
SIGN_CONVENTIONS: dict[str, str] = {
    "dx": "dương = sang phải, âm = sang trái (px sân khấu; với bộ phận là phần của cạnh dài của hình)",
    "dy": "dương = xuống dưới, âm = lên trên (trục y của sân khấu hướng xuống)",
    "to_degrees": "dương = xoay theo chiều kim đồng hồ trên màn hình, âm = ngược chiều kim đồng hồ; "
                  "0 = góc như trong khung",
    "arc": "dương = đường đi vồng lên phía mép trên khung (như vật bị ném), âm = võng xuống phía mép dưới; "
           "đi thẳng đứng thì dương vồng sang phải; độ vồng ở giữa đường = |arc| × quãng đường",
    "squash_stretch.amount": "dương = giãn dọc (cao lên và hẹp lại, giữ diện tích), âm = nén dọc "
                             "(thấp xuống và bè ra); amount 0,2 = cao thêm 20%",
    "skew_x.amount": "dương = mép trên lệch sang phải so với mép dưới (như bị đẩy ở đỉnh), âm = sang trái; "
                     "độ lệch = amount × chiều cao tính từ tâm",
    "skew_y.amount": "dương = mép phải nhô lên trên so với mép trái, âm = mép phải hạ xuống; "
                     "độ lệch = amount × chiều ngang tính từ tâm",
}

# --- mã lỗi của bộ kiểm -----------------------------------------------------------------------------------

CODE_ASSET_FILE_MISSING = "asset_file_missing"
CODE_COMPONENT_MISSING = "component_missing"
CODE_PART_MISSING = "part_missing"
CODE_PARAMS_INVALID = "params_invalid"
CODE_BUILD_FAILED = "build_failed"
CODE_PLACEMENT_OVERLAP = "placement_overlap"
CODE_ATTACH_PART_MISSING = "attach_part_missing"
CODE_UNSUPPORTED = "AN-UNSUPPORTED"

#: Thuộc tính mà mỗi loại action đổi; hai action cùng đổi một thuộc tính của cùng (tài sản, bộ phận) không
#: được chồng thời gian, vì bộ dựng không có cách cộng hai giá trị đích.
ACTION_PROPERTY = {
    "translate": "vị trí", "scale": "cỡ", "rotate": "góc", "fade_in": "độ mờ", "fade_out": "độ mờ",
    "deform": "biến dạng", "state_change": "trạng thái",
}

#: Phần lớn nhất của hộp nhỏ hơn mà tài sản đặt thêm được che lên một tài sản khác ở đầu shot; cùng số với
#: `OVERLAP_SHARE` của bộ dựng (`stage.tsx`), bộ dựng mới là nơi kiểm.
PLACEMENT_OVERLAP_SHARE = 0.25
#: Một mục trong lỗi của bộ dựng: `placement_overlap: <asset_id> overlaps <asset_id>[+<asset_id>…] (<phần>)`.
#: Một tài sản sau `overlaps` là một cặp; nhiều tài sản nối bằng `+` là hợp các hình cùng che tài sản đặt
#: thêm.
PLACEMENT_OVERLAP_RE = re.compile(r"placement_overlap: ([^\s;()]+) overlaps ([^\s;()]+) \((\d+(?:\.\d+)?)\)")
#: Lỗi của bộ dựng khi tài sản đích không vẽ ra bộ phận được gắn vào: `attach_part_missing: <asset_id> has no
#: part <part>`.
ATTACH_PART_MISSING_RE = re.compile(r"attach_part_missing: ([^\s;]+) has no part ([^\s;]+)")

SHARED_ROOT = "/shared"
ASSET_FILE_FOLDER = "asset-production"
#: Nguồn của mục `assets[]` không có file: tài sản dựng từ code hiện tại ở bước Storyboard (chỉ
#: `timeline-check` nhận, cho ảnh xem trước khi bước 15 chưa có file).
ASSET_SOURCE_STORYBOARD = "storyboard"
COMPONENT_NAME_RE = re.compile(r"^[A-Z][A-Za-z0-9]*$")
ACTION_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$")


class InvalidShotRequestError(IllustrationError):
    """Thân yêu cầu dựng shot sai hình dạng (400); thông báo nêu trường sai."""


class ShotBuildFailedError(IllustrationError):
    """Bộ dựng đã chạy nhưng không dựng được cảnh (code tài nguyên ném lỗi, bộ phận không vẽ ra...)."""


class ShotBuilderUnavailableError(IllustrationError):
    """Bộ dựng không chạy được (tiến trình Node, trình duyệt, quá giờ) (503); không có ảnh giả."""


class ShotRenderCancelledError(IllustrationError):
    """Bản render shot bị Creator huỷ trước khi dựng xong; không có file nào được giữ lại."""


@dataclass(frozen=True)
class ShotAttach:
    """Chỗ một tài sản gắn vào tài sản khác: bộ phận `part` (rỗng = cả tài sản) của `asset_id`, phía `side`.

    `ratio` > 0: cạnh dài của tài sản gắn = cạnh dài của tài sản đích × `ratio`; 0: bằng cạnh dài của hộp bộ
    phận.
    """

    asset_id: str
    part: str
    side: str
    ratio: float

    def to_json(self) -> dict:
        return {"asset_id": self.asset_id, "part": self.part, "side": self.side, "ratio": self.ratio}


@dataclass(frozen=True)
class ShotPlacement:
    """Một tài sản đặt lên sân khấu ở đầu shot: ô của khung (hay chỗ gắn), góc nhìn, trạng thái, nguồn.

    Placement có `attach` không dùng `position` (rỗng). `attach_problems` là các chỗ sai hình dạng của
    `attach` trong thân yêu cầu; `check_shot` báo chúng thành mục `params_invalid` (khi đó `attach` là None).
    """

    asset_id: str
    role: str
    position: str
    angle: str
    state: str
    source: str
    attach: ShotAttach | None = None
    attach_problems: tuple[str, ...] = ()

    @property
    def attached(self) -> bool:
        """Placement có khoá `attach` (đúng hay sai hình dạng): không đặt theo ô của khung."""
        return self.attach is not None or bool(self.attach_problems)


@dataclass(frozen=True)
class ShotLabel:
    """Một nhãn chữ bám theo tài sản `target`."""

    text: str
    min_px: int
    target: str
    style: str


@dataclass(frozen=True)
class ShotAssetFile:
    """Nguồn code tsx của một tài sản trong cảnh.

    Mục thường là file đã chốt (`file_path` tuyệt đối dưới `/shared/{project_id}/`, `source` rỗng). Mục có
    `source` = `storyboard` không có file (`file_path` rỗng, `version` 0): code lấy từ hồ sơ tài sản ở bước
    Storyboard.
    """

    asset_id: str
    name: str
    version: int
    file_path: str
    source: str = ""

    @property
    def from_storyboard(self) -> bool:
        return self.source == ASSET_SOURCE_STORYBOARD

    @property
    def origin(self) -> str:
        """Nơi code của tài sản được đọc, để nêu trong thông báo lỗi."""
        if self.from_storyboard:
            return f"code ở bước Storyboard của {self.asset_id}"
        return self.file_path


@dataclass(frozen=True)
class Track:
    """Một action của motion-spec kèm tham số của timeline; thời điểm và easing lấy nguyên từ motion-spec."""

    action_id: str
    target_asset_id: str
    part: str
    type: str
    start_time_seconds: float
    end_time_seconds: float
    easing: str
    to_state: str
    params: dict

    def to_json(self) -> dict:
        return {
            "action_id": self.action_id, "target_asset_id": self.target_asset_id, "part": self.part,
            "type": self.type, "start_time_seconds": self.start_time_seconds,
            "end_time_seconds": self.end_time_seconds, "easing": self.easing, "to_state": self.to_state,
            "params": self.params,
        }


@dataclass(frozen=True)
class ShotRequest:
    """Yêu cầu dựng một shot đã kiểm hình dạng; giá trị tham số chưa kiểm (xem `check_shot`)."""

    project_id: str
    shot_id: str
    duration_seconds: float
    kit: dict
    background_color: str
    background_asset_id: str
    camera_view: str
    text_color: str
    placements: tuple[ShotPlacement, ...]
    labels: tuple[ShotLabel, ...]
    assets: tuple[ShotAssetFile, ...]
    tracks: tuple[Track, ...]
    still_at_seconds: float

    def asset_file(self, asset_id: str) -> ShotAssetFile | None:
        return next((a for a in self.assets if a.asset_id == asset_id), None)


@dataclass(frozen=True)
class AssetFacts:
    """Điều bộ kiểm cần biết về một tài sản: hồ sơ ở bước Storyboard và code tsx để dựng."""

    asset_id: str
    name: str
    kind: str
    tier: str
    views: tuple[str, ...]
    states: tuple[str, ...]
    code: str


@dataclass(frozen=True)
class TimelineIssue:
    """Một điều bộ dựng không dựng được; `action_id` rỗng khi lỗi thuộc bố cục hay tài sản.

    Mục `placement_overlap` có thêm `asset_id` (tài sản đặt thêm), `other_asset_id` và `share` (hai chữ số
    thập phân); mục `attach_part_missing` có thêm `asset_id` (tài sản đích) và `part`; mục khác không có các
    trường này. Với một cặp, `other_asset_id` là tài sản bị che và `share`
    là phần của hộp nhỏ hơn bị che; với hợp nhiều hình, `other_asset_id` là các asset_id nối bằng `+` và
    `share` là phần hộp của tài sản đặt thêm mà chúng cùng che.
    """

    code: str
    action_id: str
    text: str
    asset_id: str = ""
    other_asset_id: str = ""
    share: float | None = None
    part: str = ""

    def to_json(self) -> dict:
        value = {"code": self.code, "action_id": self.action_id, "text": self.text}
        if self.code == CODE_PLACEMENT_OVERLAP:
            value.update(asset_id=self.asset_id, other_asset_id=self.other_asset_id, share=self.share)
        if self.code == CODE_ATTACH_PART_MISSING:
            value.update(asset_id=self.asset_id, part=self.part)
        return value


def placement_overlap_issues(message: str) -> list[TimelineIssue]:
    """Các mục `placement_overlap` đọc từ lỗi của bộ dựng; lỗi không phải chồng lấn thì rỗng.

    Mỗi mục của lỗi (một cặp, hoặc hợp các hình che một tài sản đặt thêm) thành một mục, theo thứ tự trong
    lỗi; mục lặp lại chỉ lấy một lần.
    """
    issues: list[TimelineIssue] = []
    seen: set[tuple[str, str]] = set()
    for asset_id, other, share_text in PLACEMENT_OVERLAP_RE.findall(message):
        if (asset_id, other) in seen:
            continue
        seen.add((asset_id, other))
        share = float(share_text)
        limit = _percent(PLACEMENT_OVERLAP_SHARE)
        if "+" in other:
            text = (f"extra_placements: {asset_id} đặt thêm bị các hình {', '.join(other.split('+'))} che "
                    f"{_percent(share)} (tối đa {limit}) ở đầu shot; "
                    "chọn ô khác hay gắn vào tài sản (attach_to)")
        else:
            text = (f"extra_placements: {asset_id} đặt thêm che {_percent(share)} hình {other} ở đầu shot "
                    f"(tính theo hộp nhỏ hơn; tối đa {limit}); chọn ô khác cho {asset_id}")
        issues.append(TimelineIssue(
            CODE_PLACEMENT_OVERLAP, "", text, asset_id=asset_id, other_asset_id=other, share=share))
    return issues


def attach_part_missing_issues(message: str) -> list[TimelineIssue]:
    """Các mục `attach_part_missing` đọc từ lỗi của bộ dựng (mỗi cặp tài sản đích, bộ phận một lần)."""
    issues: list[TimelineIssue] = []
    seen: set[tuple[str, str]] = set()
    for asset_id, part in ATTACH_PART_MISSING_RE.findall(message):
        if (asset_id, part) in seen:
            continue
        seen.add((asset_id, part))
        text = (f"extra_placements: attach_to gắn vào bộ phận “{part}” của {asset_id}, nhưng {asset_id} "
                "không vẽ ra bộ phận này ở đầu shot (không có <Part> hay xương của <Person> tên đó); "
                "chọn bộ phận khác hoặc để part rỗng (gắn vào cả tài sản)")
        issues.append(TimelineIssue(CODE_ATTACH_PART_MISSING, "", text, asset_id=asset_id, part=part))
    return issues


def builder_issues(message: str) -> list[TimelineIssue]:
    """Các mục của timeline đọc được từ lỗi của bộ dựng (`placement_overlap`, `attach_part_missing`).

    Rỗng khi lỗi không thuộc hai loại này: người gọi báo nó là lỗi dựng.
    """
    return placement_overlap_issues(message) + attach_part_missing_issues(message)


def _percent(share: float) -> str:
    return f"{round(share * 100)}%"


# --- đọc thân yêu cầu -------------------------------------------------------------------------------------


def _require(condition: bool, message: str) -> None:
    if not condition:
        raise InvalidShotRequestError(message)


def _is_number(value: object) -> bool:
    return isinstance(value, int | float) and not isinstance(value, bool) and math.isfinite(value)


def _string(item: Mapping, key: str, where: str, default: str | None = None) -> str:
    value = item.get(key, default)
    _require(isinstance(value, str), f"{where}: {key} phải là chuỗi")
    assert isinstance(value, str)
    return value


def _number(item: Mapping, key: str, where: str) -> float:
    value = item.get(key)
    _require(_is_number(value), f"{where}: {key} phải là số")
    return float(value)  # type: ignore[arg-type]


def _object(value: object, where: str) -> Mapping:
    _require(isinstance(value, dict), f"{where} phải là đối tượng JSON")
    assert isinstance(value, dict)
    return value


def _list(value: object, where: str) -> list:
    _require(isinstance(value, list), f"{where} phải là danh sách")
    assert isinstance(value, list)
    return value


def _parse_placement(item: object, index: int) -> ShotPlacement:
    where = f"frame.placements[{index}]"
    entry = _object(item, where)
    asset_id = _string(entry, "asset_id", where)
    _require(bool(ASSET_ID_RE.match(asset_id)), f"{where}: asset_id {asset_id!r} không hợp lệ")
    source = _string(entry, "source", where, SOURCE_STORYBOARD)
    _require(source in PLACEMENT_SOURCES, f"{where}: source {source!r} ngoài từ vựng {PLACEMENT_SOURCES}")
    role = _string(entry, "role", where, "")
    _require(role in ROLES if source == SOURCE_STORYBOARD else role == "",
             f"{where}: role {role!r} — placement của khung có role thuộc {ROLES}, "
             "placement đặt thêm để rỗng")
    angle = _string(entry, "angle", where, "")
    state = _string(entry, "state", where, "")
    if entry.get("attach") is not None:
        attach, problems = _parse_attach(entry["attach"])
        return ShotPlacement(asset_id, role, "", angle, state, source, attach, tuple(problems))
    position = _string(entry, "position", where)
    _require(position in POSITIONS, f"{where}: position {position!r} ngoài từ vựng của khung")
    return ShotPlacement(asset_id, role, position, angle, state, source)


def _parse_attach(value: object) -> tuple[ShotAttach | None, list[str]]:
    """`attach` của một placement và các chỗ nó sai hình dạng; có chỗ sai thì không có `ShotAttach`.

    Cần đúng bốn khoá `ATTACH_KEYS`: `asset_id` là mã tài sản, `part` rỗng hay tên bộ phận, `side` thuộc
    `ATTACH_SIDES`, `ratio` là số ≥ 0.
    """
    if not isinstance(value, dict):
        return None, ["attach phải là đối tượng JSON {asset_id, part, side, ratio}"]
    problems = []
    unknown = sorted(set(value) - set(ATTACH_KEYS))
    if unknown:
        problems.append(f"attach có khoá lạ: {', '.join(unknown)}")
    missing = [key for key in ATTACH_KEYS if key not in value]
    if missing:
        problems.append(f"attach thiếu khoá: {', '.join(missing)}")
    target, part, side, ratio = (value.get(key) for key in ATTACH_KEYS)
    if "asset_id" in value and not (isinstance(target, str) and ASSET_ID_RE.match(target)):
        problems.append(f"attach.asset_id {target!r} không phải mã tài sản")
    if "part" in value and not (isinstance(part, str) and (part == "" or ATTACH_PART_RE.match(part))):
        problems.append(f"attach.part {part!r} phải rỗng (cả tài sản) hoặc là tên một bộ phận")
    if "side" in value and side not in ATTACH_SIDES:
        problems.append(f"attach.side {side!r} ngoài {', '.join(ATTACH_SIDES)}")
    if "ratio" in value and not (_is_number(ratio) and float(ratio) >= 0):  # type: ignore[arg-type]
        problems.append(f"attach.ratio {ratio!r} phải là số ≥ 0")
    if problems:
        return None, problems
    return ShotAttach(target, part, side, float(ratio)), []  # type: ignore[arg-type]


def _parse_label(item: object, index: int, placed: set[str]) -> ShotLabel:
    where = f"frame.on_screen_text[{index}]"
    entry = _object(item, where)
    text = _string(entry, "text", where)
    _require(bool(text.strip()), f"{where}: nhãn chữ rỗng")
    px = entry.get("min_px")
    _require(isinstance(px, int) and not isinstance(px, bool) and 1 <= px <= MAX_TEXT_PX,
             f"{where}: min_px phải là số nguyên 1..{MAX_TEXT_PX}")
    target = _string(entry, "target", where)
    _require(target in placed, f"{where}: target {target!r} không phải tài sản đặt trên sân khấu")
    style = _string(entry, "style", where)
    _require(style in LABEL_STYLES, f"{where}: style {style!r} ngoài từ vựng {LABEL_STYLES}")
    assert isinstance(px, int)
    return ShotLabel(text, px, target, style)


def _parse_asset(item: object, index: int, storyboard_assets: bool) -> ShotAssetFile:
    where = f"assets[{index}]"
    entry = _object(item, where)
    asset_id = _string(entry, "asset_id", where)
    _require(bool(ASSET_ID_RE.match(asset_id)), f"{where}: asset_id {asset_id!r} không hợp lệ")
    name = _string(entry, "name", where)
    _require(bool(COMPONENT_NAME_RE.match(name)),
             f"{where}: name {name!r} không phải tên component PascalCase")
    version = entry.get("version")
    _require(isinstance(version, int) and not isinstance(version, bool),
             f"{where}: version phải là số nguyên")
    assert isinstance(version, int)
    if "source" not in entry:
        _require(version >= 1, f"{where}: version phải là số nguyên dương")
        return ShotAssetFile(asset_id, name, version, _string(entry, "file_path", where))
    source = entry["source"]
    _require(source == ASSET_SOURCE_STORYBOARD,
             f"{where}: source {source!r} lạ, chỉ nhận {ASSET_SOURCE_STORYBOARD!r}")
    _require(storyboard_assets, f"{where}: chỉ nhận mục có file_path (file tsx đã chốt ở bước 15)")
    _require("file_path" not in entry, f"{where}: mục source {ASSET_SOURCE_STORYBOARD!r} không có file_path")
    _require(version == 0, f"{where}: mục source {ASSET_SOURCE_STORYBOARD!r} có version 0")
    return ShotAssetFile(asset_id, name, 0, "", ASSET_SOURCE_STORYBOARD)


def _parse_track(item: object, index: int) -> Track:
    where = f"tracks[{index}]"
    entry = _object(item, where)
    params = entry.get("params", {})
    _require(isinstance(params, dict), f"{where}: params phải là đối tượng JSON")
    return Track(
        action_id=_string(entry, "action_id", where),
        target_asset_id=_string(entry, "target_asset_id", where),
        part=_string(entry, "part", where, ""), type=_string(entry, "type", where),
        start_time_seconds=_number(entry, "start_time_seconds", where),
        end_time_seconds=_number(entry, "end_time_seconds", where), easing=_string(entry, "easing", where),
        to_state=_string(entry, "to_state", where, ""), params=params)


def asset_file_inside_project(project_id: str, file_path: str) -> bool:
    """`file_path` là file `.tsx` dưới `/shared/{project_id}/asset-production/`, không có `..` hay `//`."""
    prefix = f"{SHARED_ROOT}/{project_id}/{ASSET_FILE_FOLDER}/"
    parts = file_path.split("/")
    clean = ".." not in parts and "" not in parts[1:]
    return file_path.startswith(prefix) and file_path.endswith(".tsx") and clean


def parse_shot_request(project_id: str, body: object, *, storyboard_assets: bool = False) -> ShotRequest:
    """Kiểm hình dạng thân `timeline-check` (phần dựng cảnh của lệnh `render_shot`) rồi dựng `ShotRequest`.

    `storyboard_assets` bật thì `assets[]` nhận thêm mục `{asset_id, name, version: 0, source: "storyboard"}`
    không có `file_path` (chỉ `timeline-check` bật; `render_shot` chỉ dựng từ file đã chốt). Sai kiểu, thiếu
    trường, ngoài từ vựng của khung, đường dẫn tài nguyên ra ngoài thư mục của dự án → ném
    InvalidShotRequestError. Giá trị của từng track (loại, đích, bộ phận, thời điểm, tham số) không kiểm ở
    đây:
    đó là việc của `check_shot`, trả mục lỗi theo action.
    """
    root = _object(body, "thân yêu cầu")
    shot_id = _string(root, "shot_id", "thân yêu cầu")
    _require(bool(SHOT_ID_RE.match(shot_id)), f"mã shot không hợp lệ: {shot_id!r}")
    duration = _number(root, "duration_seconds", "thân yêu cầu")
    _require(0 < duration <= MAX_SHOT_SECONDS, f"duration_seconds phải trong (0; {MAX_SHOT_SECONDS:g}]")
    try:
        kit = validate_kit(root.get("kit"))
    except InvalidKitError as exc:
        raise InvalidShotRequestError(str(exc)) from exc
    frame = _object(root.get("frame"), "frame")
    background = _object(frame.get("background", {}), "frame.background")
    color = _string(background, "color", "frame.background")
    _require(bool(COLOR_RE.match(color)), f"màu nền không hợp lệ: {color!r}")
    background_asset = _string(background, "asset_id", "frame.background", "")
    _require(background_asset == "" or bool(ASSET_ID_RE.match(background_asset)),
             f"frame.background: asset_id {background_asset!r} không hợp lệ")
    camera_view = _string(frame, "camera_view", "frame")
    _require(camera_view in CAMERA_VIEWS, f"camera_view {camera_view!r} ngoài từ vựng {CAMERA_VIEWS}")
    text_color = _string(frame, "text_color", "frame", "#FFFFFF")
    _require(bool(COLOR_RE.match(text_color)), f"màu chữ không hợp lệ: {text_color!r}")
    listed = _list(frame.get("placements"), "frame.placements")
    placements = tuple(_parse_placement(p, i) for i, p in enumerate(listed))
    _require(len(placements) >= 1, "frame.placements cần ít nhất một placement")
    ids = [p.asset_id for p in placements]
    _require(len(set(ids)) == len(ids), "một tài sản chỉ được đặt một lần trên sân khấu")
    framed = [p.position for p in placements if p.source == SOURCE_STORYBOARD and not p.attached]
    _require(len(set(framed)) == len(framed), "hai placement của khung không được chung một position")
    texts = _list(frame.get("on_screen_text", []), "frame.on_screen_text")
    _require(len(texts) <= MAX_TEXT_LINES, f"tối đa {MAX_TEXT_LINES} nhãn chữ")
    labels = tuple(_parse_label(t, i, set(ids)) for i, t in enumerate(texts))
    assets = tuple(
        _parse_asset(a, i, storyboard_assets) for i, a in enumerate(_list(root.get("assets"), "assets")))
    asset_ids = [a.asset_id for a in assets]
    _require(len(set(asset_ids)) == len(asset_ids), "assets có asset_id lặp")
    for asset in assets:
        if asset.from_storyboard:
            continue
        _require(asset_file_inside_project(project_id, asset.file_path),
                 f"file_path của {asset.asset_id} phải là file .tsx dưới {SHARED_ROOT}/{project_id}/"
                 f"{ASSET_FILE_FOLDER}/: {asset.file_path!r}")
    tracks = tuple(_parse_track(t, i) for i, t in enumerate(_list(root.get("tracks", []), "tracks")))
    still_at = root.get("still_at_seconds", duration)
    _require(_is_number(still_at) and 0 <= float(still_at) <= duration,  # type: ignore[arg-type]
             "still_at_seconds phải là số trong [0; duration_seconds]")
    return ShotRequest(
        project_id=project_id, shot_id=shot_id, duration_seconds=duration, kit=kit, background_color=color,
        background_asset_id=background_asset, camera_view=camera_view, text_color=text_color,
        placements=placements, labels=labels, assets=assets, tracks=tracks,
        still_at_seconds=float(still_at))  # type: ignore[arg-type]


# --- bảng tham số -----------------------------------------------------------------------------------------


def _fmt(value: float) -> str:
    """Số kiểu Việt (dấu phẩy thập phân) cho thông báo."""
    return f"{value:g}".replace(".", ",")


@dataclass
class _ParamCheck:
    """Gom các vấn đề của một `params` theo bảng tham số."""

    params: dict
    problems: list[str] = field(default_factory=list)

    def only(self, allowed: tuple[str, ...]) -> None:
        unknown = sorted(set(self.params) - set(allowed))
        if unknown:
            known = ", ".join(allowed) or "không khoá nào"
            self.problems.append(f"khoá lạ {', '.join(unknown)} (chỉ nhận {known})")

    def number(self, key: str, low: float, high: float, required: bool = True) -> float | None:
        if key not in self.params:
            if required:
                self.problems.append(f"thiếu {key}")
            return None
        value = self.params[key]
        if not _is_number(value):
            self.problems.append(f"{key} phải là số")
            return None
        if not low <= value <= high:
            self.problems.append(f"{key} = {_fmt(value)} ngoài [{_fmt(low)}; {_fmt(high)}]")
            return None
        return float(value)

    def choice(self, key: str, allowed: tuple[str, ...], required: bool = True) -> None:
        if key not in self.params:
            if required:
                self.problems.append(f"thiếu {key}")
            return
        if self.params[key] not in allowed:
            self.problems.append(f"{key} = {self.params[key]!r} ngoài {', '.join(allowed)}")

    def boolean(self, key: str) -> None:
        if key in self.params and not isinstance(self.params[key], bool):
            self.problems.append(f"{key} phải là true hoặc false")

    def shift(self, limit_x: float, limit_y: float) -> None:
        by = self.params.get("by")
        if not isinstance(by, dict) or set(by) != {"dx", "dy"}:
            self.problems.append("by phải là {dx, dy}")
            return
        _ParamCheck(by, self.problems).number("dx", -limit_x, limit_x)
        _ParamCheck(by, self.problems).number("dy", -limit_y, limit_y)


def param_problems(action_type: str, on_part: bool, params: dict) -> list[str]:
    """Các vấn đề của `params` của một action theo bảng tham số; rỗng khi đúng.

    `on_part` chọn cột bộ phận của bảng. Loại ngoài `ACTION_TYPES` và `state_change` của một bộ phận không có
    cột (người gọi trả `AN-UNSUPPORTED` trước khi tới đây).
    """
    check = _ParamCheck(params)
    origin = () if on_part else ("origin",)
    if action_type == "translate":
        if on_part:
            check.only(("by",))
            check.shift(MAX_PART_SHIFT, MAX_PART_SHIFT)
            return check.problems
        check.only(("to_position", "by", "arc"))
        if ("to_position" in params) == ("by" in params):
            check.problems.append("cần đúng một trong to_position hoặc by")
        elif "to_position" in params:
            check.choice("to_position", TARGET_POSITIONS)
        else:
            check.shift(STAGE_WIDTH, STAGE_HEIGHT)
        check.number("arc", -MAX_ARC, MAX_ARC, required=False)
    elif action_type == "scale":
        check.only(("to_scale", *origin))
        check.number("to_scale", *(PART_SCALE_RANGE if on_part else ASSET_SCALE_RANGE))
    elif action_type == "rotate":
        check.only(("to_degrees", *origin))
        check.number("to_degrees", -MAX_DEGREES, MAX_DEGREES)
    elif action_type == "fade_in":
        check.only(("from_opacity", "to_opacity"))
        low = check.number("from_opacity", 0.0, 1.0)
        high = check.number("to_opacity", 0.0, 1.0)
        if low is not None and high is not None and not low < high:
            check.problems.append("from_opacity phải nhỏ hơn to_opacity")
    elif action_type == "fade_out":
        check.only(("to_opacity",))
        check.number("to_opacity", 0.0, 1.0)
    elif action_type == "deform":
        check.only(("mode", "amount", "hold", *origin))
        check.choice("mode", DEFORM_MODES)
        amount = check.number("amount", -MAX_DEFORM, MAX_DEFORM)
        if amount == 0:
            check.problems.append("amount phải khác 0")
        check.boolean("hold")
    elif action_type == "state_change":
        check.only(("transition",))
        check.choice("transition", TRANSITIONS)
    if not on_part and "origin" in params:
        check.choice("origin", ORIGINS)
    return check.problems


# --- bộ kiểm ----------------------------------------------------------------------------------------------

EXPORT_DECLARATION_RE = r"\bexport\s+(?:default\s+)?(?:const|let|var|function\*?|class)\s+{name}\b"
EXPORT_LIST_RE = re.compile(r"\bexport\s*\{([^}]*)\}")


def exports_component(code: str, name: str) -> bool:
    """`code` có export tên `name` (khai báo `export function/const/class`, hoặc trong `export {…}`)."""
    if re.search(EXPORT_DECLARATION_RE.format(name=re.escape(name)), code):
        return True
    for listed in EXPORT_LIST_RE.finditer(code):
        for item in listed.group(1).split(","):
            exported = item.strip().split(" as ")[-1].strip()
            if exported == name:
                return True
    return False


def part_names(code: str) -> tuple[set[str], bool]:
    """Tên `<Part name>` viết bằng chữ cố định trong `code`, và có `<Part>` nào đặt tên lúc chạy không."""
    names: set[str] = set()
    dynamic = False
    for tag in PART_RE.finditer(code):
        found = PART_NAME_RE.search(tag.group(1))
        if found is None:
            dynamic = True
            continue
        names.add(next(g for g in found.groups() if g))
    return names, dynamic


def _placement_issues(placement: ShotPlacement, facts: AssetFacts) -> list[TimelineIssue]:
    """Góc nhìn và trạng thái của một placement phải có trong hồ sơ của tài sản; tài sản nền không đặt lên."""
    where = "extra_placements" if placement.source == SOURCE_TIMELINE else "khung storyboard"
    issues = []
    if facts.kind == KIND_BACKDROP:
        issues.append(TimelineIssue(CODE_UNSUPPORTED, "", (
            f"{placement.asset_id} là nền (backdrop); nền vẽ theo lớp của cảnh, "
            "không đặt lên sân khấu như hình")))
    if placement.angle and placement.angle not in facts.views:
        known = ", ".join(facts.views) or "không có"
        vocabulary = "" if placement.angle in ANGLES else f" (ngoài từ vựng {', '.join(ANGLES)})"
        issues.append(TimelineIssue(CODE_PARAMS_INVALID, "", (
            f"{where}: {placement.asset_id} không có góc nhìn {placement.angle!r}{vocabulary}; "
            f"góc vẽ: {known}")))
    if placement.state and placement.state not in facts.states:
        known = ", ".join(facts.states) or "tài sản không khai trạng thái"
        issues.append(TimelineIssue(CODE_PARAMS_INVALID, "", (
            f"{where}: {placement.asset_id} không có trạng thái {placement.state!r}; trạng thái: {known}")))
    return issues


def _position_issues(placements: tuple[ShotPlacement, ...]) -> list[TimelineIssue]:
    """Tài sản đặt thêm phải ở một ô chưa có tài sản nào."""
    taken: dict[str, str] = {
        p.position: p.asset_id for p in placements if p.source == SOURCE_STORYBOARD and not p.attached}
    issues = []
    for placement in placements:
        if placement.source != SOURCE_TIMELINE or placement.attached:
            continue
        holder = taken.get(placement.position)
        if holder is not None:
            issues.append(TimelineIssue(CODE_PARAMS_INVALID, "", (
                f"extra_placements: {placement.asset_id} đặt ở {placement.position!r}, "
                f"vị trí này đã có {holder}")))
            continue
        taken[placement.position] = placement.asset_id
    return issues


def _attach_issues(placements: tuple[ShotPlacement, ...]) -> list[TimelineIssue]:
    """`attach` của mỗi placement phải đúng hình dạng và gắn vào một tài sản khác trên sân khấu chưa gắn.

    Chỉ tài sản đặt thêm được gắn; gắn không nối chuỗi (đích không được tự gắn vào tài sản khác).
    """
    by_id = {p.asset_id: p for p in placements}
    issues = []
    for placement in placements:
        if not placement.attached:
            continue
        problems = list(placement.attach_problems)
        attach = placement.attach
        if placement.source != SOURCE_TIMELINE:
            problems.append("chỉ tài sản đặt thêm (extra_placements) được gắn vào tài sản khác")
        if attach is not None:
            target = by_id.get(attach.asset_id)
            if target is None or attach.asset_id == placement.asset_id:
                problems.append(f"đích {attach.asset_id} không phải tài sản khác có trên sân khấu")
            elif target.attached:
                problems.append(f"đích {attach.asset_id} cũng đang gắn vào tài sản khác; không gắn nối chuỗi")
        if problems:
            issues.append(TimelineIssue(CODE_PARAMS_INVALID, "", (
                f"extra_placements: {placement.asset_id} attach_to: {'; '.join(problems)}")))
    return issues


def _target_issue(
    request: ShotRequest, track: Track, facts: Mapping[str, AssetFacts],
) -> TimelineIssue | None:
    """Đích của action phải là tài sản đặt trên sân khấu; nền là `AN-UNSUPPORTED`."""
    target = track.target_asset_id
    target_facts = facts.get(target)
    backdrop = target_facts is not None and target_facts.kind == KIND_BACKDROP
    if target == request.background_asset_id or backdrop:
        return TimelineIssue(CODE_UNSUPPORTED, track.action_id, (
            f"{track.action_id}: bộ dựng chưa làm được hành động trên nền {target}; dời nền là chuyển động "
            "máy quay, chưa có"))
    if not any(p.asset_id == target for p in request.placements):
        return TimelineIssue(CODE_PARAMS_INVALID, track.action_id, (
            f"{track.action_id}: {target} không có trên sân khấu (khung storyboard không đặt nó và "
            "extra_placements không có vị trí cho nó)"))
    return None


def _time_problem(request: ShotRequest, track: Track) -> str:
    start, end = track.start_time_seconds, track.end_time_seconds
    limit = request.duration_seconds + TIME_EPSILON
    if start < 0 or end > limit:
        return (f"thời điểm {_fmt(start)}–{_fmt(end)} s ngoài thời lượng shot "
                f"0–{_fmt(request.duration_seconds)} s")
    if end < start or (end == start and track.type != "state_change"):
        return f"kết thúc {_fmt(end)} s phải sau bắt đầu {_fmt(start)} s"
    return ""


def _track_issues(request: ShotRequest, track: Track, facts: Mapping[str, AssetFacts]) -> list[TimelineIssue]:
    act = track.action_id
    if track.type not in ACTION_TYPES:
        return [TimelineIssue(CODE_UNSUPPORTED, act, (
            f"{act}: bộ dựng chưa làm được loại action {track.type!r} "
            f"(làm được: {', '.join(ACTION_TYPES)})"))]
    target = _target_issue(request, track, facts)
    if target is not None:
        return [target]
    if track.type == "state_change" and track.part:
        return [TimelineIssue(CODE_UNSUPPORTED, act, (
            f"{act}: bộ dựng chưa đổi trạng thái riêng một bộ phận (“{track.part}”); "
            "trạng thái là của cả tài sản"))]
    asset = facts.get(track.target_asset_id)
    if asset is None:
        return []  # tài sản thiếu file hay hồ sơ đã có mục asset_file_missing
    issues = []
    if track.part:
        names, dynamic = part_names(asset.code)
        if track.part not in names and not dynamic:
            known = ", ".join(sorted(names)) or "không có <Part> nào"
            issues.append(TimelineIssue(CODE_PART_MISSING, act, (
                f"{act}: code của {asset.asset_id} không có <Part name=\"{track.part}\"> (có: {known})")))
    problems = []
    if track.easing not in EASINGS:
        problems.append(f"easing {track.easing!r} ngoài {', '.join(EASINGS)}")
    time_problem = _time_problem(request, track)
    if time_problem:
        problems.append(time_problem)
    if track.type == "state_change":
        if not track.to_state:
            problems.append("state_change cần to_state")
        elif track.to_state not in asset.states:
            known = ", ".join(asset.states) or "tài sản không khai trạng thái"
            problems.append(f"{asset.asset_id} không có trạng thái {track.to_state!r} (có: {known})")
    elif track.to_state:
        problems.append("to_state chỉ dùng cho state_change")
    problems += param_problems(track.type, bool(track.part), track.params)
    if problems:
        issues.append(TimelineIssue(CODE_PARAMS_INVALID, act, f"{act} ({track.type}): {'; '.join(problems)}"))
    return issues


def _overlap_issues(tracks: list[Track]) -> list[TimelineIssue]:
    """Hai action cùng đổi một thuộc tính của cùng (tài sản, bộ phận) mà chồng thời gian."""
    issues = []
    for i, first in enumerate(tracks):
        for second in tracks[i + 1:]:
            same = (first.target_asset_id, first.part, ACTION_PROPERTY[first.type]) == (
                second.target_asset_id, second.part, ACTION_PROPERTY[second.type])
            start = max(first.start_time_seconds, second.start_time_seconds)
            end = min(first.end_time_seconds, second.end_time_seconds)
            if same and start < end:
                part = f" / “{first.part}”" if first.part else ""
                issues.append(TimelineIssue(CODE_PARAMS_INVALID, second.action_id, (
                    f"{first.action_id} và {second.action_id} cùng đổi {ACTION_PROPERTY[first.type]} của "
                    f"{first.target_asset_id}{part} trong {_fmt(start)}–{_fmt(end)} s")))
    return issues


def check_shot(request: ShotRequest, facts: Mapping[str, AssetFacts]) -> list[TimelineIssue]:
    """Mọi điều bộ dựng không dựng được của `request`; rỗng thì dựng được.

    `facts` có một mục cho mỗi tài sản đọc được (hồ sơ và code); tài sản thiếu file hay hồ sơ đã được người
    gọi
    báo `asset_file_missing` và không có trong `facts`, nên các luật cần code của nó bỏ qua tài sản đó.
    """
    issues: list[TimelineIssue] = []
    listed = {a.asset_id for a in request.assets}
    stage_ids = [p.asset_id for p in request.placements] + (
        [request.background_asset_id] if request.background_asset_id else [])
    for asset_id in stage_ids:
        if asset_id not in listed:
            issues.append(TimelineIssue(CODE_ASSET_FILE_MISSING, "", (
                f"{asset_id} được đặt trong cảnh nhưng không có trong assets (không có code tsx để dựng)")))
    for asset in request.assets:
        found = facts.get(asset.asset_id)
        if found is not None and not exports_component(found.code, asset.name):
            issues.append(TimelineIssue(CODE_COMPONENT_MISSING, "", (
                f"{asset.origin} không export component {asset.name!r}")))
    background = facts.get(request.background_asset_id)
    if background is not None and background.kind != KIND_BACKDROP:
        issues.append(TimelineIssue(CODE_PARAMS_INVALID, "", (
            f"nền {background.asset_id} không phải tài sản backdrop")))
    for placement in request.placements:
        if placement.asset_id in facts:
            issues += _placement_issues(placement, facts[placement.asset_id])
    issues += _position_issues(request.placements)
    issues += _attach_issues(request.placements)
    seen: set[str] = set()
    valid: list[Track] = []
    for track in request.tracks:
        if not ACTION_ID_RE.match(track.action_id) or track.action_id in seen:
            issues.append(TimelineIssue(CODE_PARAMS_INVALID, track.action_id, (
                f"action_id {track.action_id!r} rỗng, sai dạng hoặc lặp trong shot")))
            continue
        seen.add(track.action_id)
        track_issues = _track_issues(request, track, facts)
        issues += track_issues
        if not track_issues:
            valid.append(track)
    issues += _overlap_issues(valid)
    return issues


# --- thân lệnh của bộ dựng --------------------------------------------------------------------------------


def still_frame(at_seconds: float, duration_seconds: float, fps: int) -> int:
    """Số thứ tự khung của thời điểm `at_seconds`; thời điểm cuối shot là khung cuối cùng."""
    total = frame_count(duration_seconds, fps)
    return min(round(at_seconds * fps), total - 1)


def frame_count(duration_seconds: float, fps: int) -> int:
    """Số khung của shot = round(duration_seconds × fps), ít nhất 1."""
    return max(1, round(duration_seconds * fps))


def placement_tier(placement: ShotPlacement, facts: AssetFacts) -> str:
    """Hạng quyết cỡ hình: tài sản đặt thêm luôn `support`, tài sản của khung theo hồ sơ như ở khung."""
    if placement.source == SOURCE_TIMELINE:
        return TIER_SUPPORT
    return TIER_HERO if facts.tier == TIER_HERO else TIER_SUPPORT


def build_scene_spec(request: ShotRequest, facts: Mapping[str, AssetFacts]) -> dict:
    """Thân của bộ dựng cho cảnh đã qua `check_shot`: code từng tài sản, bố cục, nhãn, nền và track.

    Placement gắn vào tài sản khác có `attach` {asset_id, part, side, ratio} thay cho `position`. Góc nhìn
    trống lấy góc đầu của tài sản; trạng thái trống lấy trạng thái đầu (tài sản không khai trạng thái
    thì không có prop `state`), như khi dựng khung storyboard.
    """
    placements = []
    for placement in request.placements:
        asset = facts[placement.asset_id]
        spec = {
            "asset_id": placement.asset_id, "code": asset.code, "name": asset.name,
            "tier": placement_tier(placement, asset), "source": placement.source,
        }
        if placement.attach is not None:
            spec["attach"] = placement.attach.to_json()
        else:
            spec["position"] = placement.position
        angle = placement.angle or (asset.views[0] if asset.views else "")
        if angle:
            spec["angle"] = angle
        state = placement.state or (asset.states[0] if asset.states else "")
        if state:
            spec["state"] = state
        placements.append(spec)
    background: dict = {"color": request.background_color}
    if request.background_asset_id:
        backdrop = facts[request.background_asset_id]
        background["backdrop"] = {"code": backdrop.code, "name": backdrop.name}
    return {
        "kit": request.kit,
        "background": background,
        "placements": placements,
        "camera_view": request.camera_view,
        "on_screen_text": [
            {"text": label.text, "min_px": label.min_px, "target": label.target, "style": label.style}
            for label in request.labels],
        "text_color": request.text_color,
        "duration_seconds": request.duration_seconds,
        "tracks": [track.to_json() for track in request.tracks],
    }
