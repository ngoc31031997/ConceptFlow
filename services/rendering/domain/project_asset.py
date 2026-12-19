"""Tài sản của một dự án ở bước Storyboard: một hình hoặc nền mà các shot sẽ đặt vào khung.

Tài sản đi từ `planned` (mới lập, chưa có hình) qua `drawn` (AI đã vẽ, có code và ảnh xem trước) tới
`approved` (Creator duyệt, shot được dùng). Sửa phần mô tả của tài sản đã vẽ hay đã duyệt đưa nó về
`planned`, vì hình đang có không còn là thứ mô tả nói. Tài sản mới lập chỉ có phần khung (khái niệm, tên,
loại, hạng, cỡ cảnh gần nhất, thao tác, góc nhìn, các unit nó xuất hiện); phần chi tiết (`portrayal`, các bộ
phận cử động và các trường đi kèm) được viết sau, và chỉ khi đã có `portrayal` thì tài sản mới vẽ được.
Mức chi tiết khi vẽ do máy tính từ hạng và cỡ cảnh gần nhất (See ADR-0057). Mã `AST-<TÊN>-<số>` do máy
cấp từ bộ đếm theo dự án và không bao giờ dùng lại.
"""

from __future__ import annotations

import math
import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass, field, replace
from enum import StrEnum

from domain.asset_types import asset_type
from domain.illustration import (
    TIER_BACKGROUND,
    TIER_HERO,
    TIER_SUPPORT,
    CodeFinding,
    DetailLevel,
    IllustrationError,
    IllustrationKind,
    detail_for_tier,
    validate_illustration_name,
)

STATE_ID_RE = re.compile(r"^[a-z][a-z0-9]*(_[a-z0-9]+)*$")
ASSET_ID_RE = re.compile(r"^AST-[A-Z0-9]{2,41}-\d{3,}$")
PROJECT_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")
TIERS = (TIER_HERO, TIER_SUPPORT, TIER_BACKGROUND)
KIND_CHARACTER = "character"
KIND_PROP = "prop"
KIND_GRAPHIC = "graphic"
KIND_BACKDROP = IllustrationKind.BACKDROP.value
KINDS = (KIND_CHARACTER, KIND_PROP, KIND_GRAPHIC, KIND_BACKDROP)

#: Cỡ cảnh gần nhất mà tài sản xuất hiện, theo diện tích tài sản chiếm màn hình, từ gần tới xa.
VIEW_EXTREME_CLOSE = "extreme_close"
VIEW_CLOSE = "close"
VIEW_MEDIUM = "medium"
VIEW_WIDE = "wide"
VIEW_EXTREME_WIDE = "extreme_wide"
CLOSEST_VIEWS = (VIEW_EXTREME_CLOSE, VIEW_CLOSE, VIEW_MEDIUM, VIEW_WIDE, VIEW_EXTREME_WIDE)
#: Cỡ cảnh gần nhất khi người gọi không gửi; bootstrap schema ở db.py dùng cùng bảng cho dữ liệu cũ.
DEFAULT_CLOSEST_VIEW = {TIER_HERO: VIEW_CLOSE, TIER_SUPPORT: VIEW_MEDIUM, TIER_BACKGROUND: VIEW_WIDE}
#: Mức chi tiết mà mỗi cỡ cảnh đòi hỏi.
DETAIL_FOR_VIEW = {
    VIEW_EXTREME_CLOSE: DetailLevel.RICH, VIEW_CLOSE: DetailLevel.RICH, VIEW_MEDIUM: DetailLevel.MEDIUM,
    VIEW_WIDE: DetailLevel.MEDIUM, VIEW_EXTREME_WIDE: DetailLevel.SILHOUETTE,
}
#: Các mức chi tiết từ thấp tới cao, để lấy mức cao hơn của hai mức.
_DETAIL_ORDER = (DetailLevel.SILHOUETTE, DetailLevel.MEDIUM, DetailLevel.RICH)

#: Thao tác mà tài sản chủ động làm.
VERBS = (
    "grip", "pinch", "press", "turn", "insert", "lift", "pull", "push", "open", "close", "point", "carry",
)
#: Góc nhìn mà bộ vẽ dựng nhánh riêng, nhận qua prop `angle` của component.
ANGLES = ("front", "three_quarter", "side", "back", "top")
DEFAULT_VIEWS = ("front",)

#: Điểm đặt của tài sản trong khung: đứng trên một mặt, lơ lửng, treo, gắn vào mép trái hay mép phải.
ANCHORS = ("bottom_center", "center", "top_center", "left_center", "right_center")
#: Hướng mặt của tài sản ở góc đầu tiên của `views`.
FACINGS = ("left", "right", "viewer", "none")
#: Điểm đặt và hướng mặt của phông nền khi chưa có.
BACKDROP_ANCHOR = "center"
BACKDROP_FACING = "none"
#: Nhóm loại tài sản mang chữ cố định trên hình (`content`).
CONTENT_GROUPS = ("infographic", "interface")
#: Lớp sâu mà bộ vẽ nền tách được qua prop `layer`, từ xa tới gần.
BACKDROP_LAYERS = ("sky", "far", "mid", "near")
#: Độ cao đường chân trời của phông nền.
HORIZONS = ("high", "middle", "low", "none")
#: Các ô của lưới 3×3 trên khung mà phông nền để trống cho tài sản khác.
FREE_ZONES = (
    "upper_left", "upper_center", "upper_right", "center_left", "center", "center_right",
    "lower_left", "lower_center", "lower_right",
)

#: Nhãn tiếng Việt của từng giá trị, dùng trong mô tả gửi bộ vẽ và khối yêu cầu dựng.
KIND_LABELS = {
    KIND_CHARACTER: "nhân vật", KIND_PROP: "đạo cụ", KIND_GRAPHIC: "đồ hoạ", KIND_BACKDROP: "phông nền",
}
#: Nhãn hạng theo loại tài sản: cùng một hạng gọi khác nhau với nhân vật, đạo cụ, đồ hoạ và phông nền.
TIER_LABELS = {
    KIND_CHARACTER: {TIER_HERO: "nhân vật A", TIER_SUPPORT: "nhân vật B", TIER_BACKGROUND: "nhân vật C"},
    KIND_PROP: {TIER_HERO: "hero", TIER_SUPPORT: "phụ", TIER_BACKGROUND: "trang trí"},
    KIND_GRAPHIC: {
        TIER_HERO: "graphic chính", TIER_SUPPORT: "graphic phụ", TIER_BACKGROUND: "graphic phụ trợ"},
    KIND_BACKDROP: {TIER_HERO: "nền chính", TIER_SUPPORT: "nền phụ", TIER_BACKGROUND: "nền xa"},
}
#: Cỡ cảnh -> (nhãn, định nghĩa theo diện tích hình chiếm khung).
CLOSEST_VIEW_LABELS = {
    VIEW_EXTREME_CLOSE: ("cận đặc tả", "một bộ phận của hình lấp khung"),
    VIEW_CLOSE: ("cận cảnh", "cả hình lấp gần hết khung"),
    VIEW_MEDIUM: ("trung cảnh", "hình chiếm khoảng nửa khung"),
    VIEW_WIDE: ("toàn cảnh", "hình nhỏ trong cảnh"),
    VIEW_EXTREME_WIDE: ("viễn cảnh", "hình rất nhỏ hoặc ở xa"),
}
DETAIL_LABELS = {DetailLevel.RICH: "kỹ", DetailLevel.MEDIUM: "vừa", DetailLevel.SILHOUETTE: "giản lược"}
VERB_LABELS = {
    "grip": "nắm trọn", "pinch": "kẹp", "press": "ấn", "turn": "vặn", "insert": "cắm vào", "lift": "nhấc",
    "pull": "kéo", "push": "đẩy", "open": "mở", "close": "đóng", "point": "chỉ vào", "carry": "mang",
}
ANGLE_LABELS = {
    "front": "chính diện", "three_quarter": "nghiêng ba phần tư", "side": "ngang", "back": "phía sau",
    "top": "từ trên xuống",
}
#: Nhãn của điểm đặt, hướng mặt, lớp phông, chân trời và vùng trống trong mô tả gửi bộ vẽ: nhãn ngắn rồi,
#: sau dấu `—`, cách vẽ ra sao. Đây là chữ của prompt, không phải nhãn của màn hình.
ANCHOR_LABELS = {
    "bottom_center": (
        "đáy giữa — hình đứng hay nằm trên một mặt; phần chạm mặt nằm sát mép dưới của hình, ở giữa theo "
        "chiều ngang"),
    "center": "giữa — hình lơ lửng, hoặc là hình đồ hoạ; điểm đặt là tâm của hình",
    "top_center": (
        "đỉnh giữa — hình treo từ trên xuống; chỗ treo nằm sát mép trên của hình, ở giữa theo chiều ngang"),
    "left_center": (
        "cạnh trái — hình gắn vào một mép hay vách ở bên trái; chỗ gắn nằm sát mép trái của hình, ở giữa "
        "theo chiều dọc"),
    "right_center": (
        "cạnh phải — hình gắn vào một mép hay vách ở bên phải; chỗ gắn nằm sát mép phải của hình, ở giữa "
        "theo chiều dọc"),
}
FACING_LABELS = {
    "left": "quay sang trái màn hình", "right": "quay sang phải màn hình",
    "viewer": "nhìn thẳng ra người xem", "none": "không có hướng",
}
LAYER_LABELS = {"sky": "trời", "far": "xa", "mid": "giữa", "near": "gần"}
HORIZON_LABELS = {
    "high": "cao, ở phần trên khung", "middle": "giữa, ngang giữa khung", "low": "thấp, ở phần dưới khung",
    "none": "không có",
}
FREE_ZONE_LABELS = {
    "upper_left": "trên-trái", "upper_center": "trên-giữa", "upper_right": "trên-phải",
    "center_left": "giữa-trái", "center": "giữa", "center_right": "giữa-phải",
    "lower_left": "dưới-trái", "lower_center": "dưới-giữa", "lower_right": "dưới-phải",
}
#: Thư mục thư viện nhận hình của dự án khi Creator không chọn thư mục khác.
PROJECT_FOLDER_ID = "tu-du-an"
PROJECT_FOLDER_NAME = "Từ dự án"
#: Độ dài mã dự án gắn vào tên hình trong thư viện.
PROJECT_SHORT_ID_LEN = 8


class AssetStatus(StrEnum):
    PLANNED = "planned"
    DRAWN = "drawn"
    APPROVED = "approved"


class AssetNotFoundError(IllustrationError):
    def __init__(self) -> None:
        super().__init__("asset not found")


class AssetStateError(IllustrationError):
    """Thao tác không hợp lệ với trạng thái hiện tại của tài sản (vd duyệt khi chưa vẽ)."""


class AssetNoDetailError(AssetStateError):
    """Vẽ tài sản chưa có chi tiết (`portrayal` trống)."""

    code = "asset_no_detail"

    def __init__(self) -> None:
        super().__init__("tài sản chưa có chi tiết — viết chi tiết (portrayal) trước khi vẽ")


class AssetNoArticulationError(AssetStateError):
    """Vẽ tài sản thuộc loại cần bộ phận cử động mà `articulation` trống."""

    code = "asset_no_articulation"

    def __init__(self, type_id: str) -> None:
        super().__init__(
            f'tài sản loại "{type_id}" cần bộ phận cử động — khai articulation (bộ phận và điểm xoay) '
            "trước khi vẽ")


@dataclass(frozen=True)
class AssetInteraction:
    """Một thao tác tài sản chủ động làm: `verb` bằng bộ phận `part`, nhằm vào tài sản `target` ("" = không
    nhằm vào tài sản nào)."""

    verb: str
    target: str = ""
    part: str = ""

    def to_json(self) -> dict:
        return {"verb": self.verb, "target": self.target, "part": self.part}


@dataclass(frozen=True)
class AssetArticulation:
    """Một bộ phận cử động của tài sản và điểm xoay của nó; bộ vẽ dựng một `<Part>` cho mỗi mục."""

    part: str
    pivot: str = ""

    def to_json(self) -> dict:
        return {"part": self.part, "pivot": self.pivot}


class AssetInUseError(AssetStateError):
    """Xoá tài sản mà tài sản khác đang dùng làm mốc cỡ (`scale.ref`)."""

    code = "asset_in_use"

    def __init__(self, asset_id: str, users: Sequence[ProjectAsset]) -> None:
        names = ", ".join(f"{a.name} ({a.asset_id})" for a in users)
        super().__init__(
            f"tài sản {asset_id} đang là mốc cỡ (scale.ref) của {names} — sửa cỡ của các tài sản đó "
            "trước khi xoá")


@dataclass(frozen=True)
class AssetState:
    """Một trạng thái của tài sản: `state_id` ascii snake_case, `description` nói trạng thái trông thế nào,
    `views` là các góc nhìn mà trạng thái này được vẽ (một hàng của ma trận góc × trạng thái)."""

    state_id: str
    description: str = ""
    views: tuple[str, ...] = ()

    def to_json(self) -> dict:
        return {"state_id": self.state_id, "description": self.description, "views": list(self.views)}


@dataclass(frozen=True)
class AssetContent:
    """Một ô chữ, số hay công thức nằm cố định trên hình: `slot` là tên phần tách riêng, `text` là chữ."""

    slot: str
    text: str = ""

    def to_json(self) -> dict:
        return {"slot": self.slot, "text": self.text}


@dataclass(frozen=True)
class BackdropLayer:
    """Một lớp sâu của phông nền và những gì nằm trong lớp đó."""

    layer: str
    description: str = ""

    def to_json(self) -> dict:
        return {"layer": self.layer, "description": self.description}


@dataclass(frozen=True)
class BackdropLayout:
    """Bố cục của phông nền: các lớp từ xa tới gần, độ cao chân trời, các ô để trống cho tài sản khác."""

    layers: tuple[BackdropLayer, ...] = ()
    horizon: str = ""
    free_zones: tuple[str, ...] = ()

    def to_json(self) -> dict:
        return {
            "layers": [layer.to_json() for layer in self.layers], "horizon": self.horizon,
            "free_zones": list(self.free_zones),
        }


def draw_kind(kind: str) -> IllustrationKind:
    """Bộ vẽ và loại hình thư viện của một loại tài sản: `backdrop` → nền, mọi loại khác → figure."""
    return IllustrationKind.BACKDROP if kind == KIND_BACKDROP else IllustrationKind.FIGURE


def default_closest_view(tier: str) -> str:
    """Cỡ cảnh gần nhất mặc định của hạng `tier` (hạng lạ tính như `support`)."""
    return DEFAULT_CLOSEST_VIEW.get(tier, VIEW_MEDIUM)


def detail_for_asset(tier: str, closest_view: str) -> DetailLevel:
    """Mức chi tiết khi vẽ: mức cao hơn giữa mức theo hạng và mức theo cỡ cảnh gần nhất.

    `closest_view` trống hay lạ thì dùng cỡ cảnh mặc định của hạng."""
    view = closest_view if closest_view in DETAIL_FOR_VIEW else default_closest_view(tier)
    return max(detail_for_tier(tier), DETAIL_FOR_VIEW[view], key=_DETAIL_ORDER.index)


@dataclass(frozen=True)
class ProjectAsset:
    project_id: str
    asset_id: str = ""
    concept_id: str = ""
    name: str = ""  # component được export, PascalCase
    kind: str = KIND_PROP
    #: Nhóm và loại chi tiết (asset_types.py); trống ở tài sản cũ. Có `type` thì `kind` và `group`
    #: suy ra từ nó.
    group: str = ""
    type: str = ""
    #: Mã tài sản cha mà tài sản này gắn vào; trống = không có.
    parent_asset_id: str = ""
    #: Các mục của quy tắc thể hiện mà tài sản theo.
    visual_rule_refs: tuple[str, ...] = ()
    #: Các trạng thái cần vẽ; trống = tài sản vẽ một dạng duy nhất.
    states: tuple[AssetState, ...] = ()
    tier: str = TIER_SUPPORT
    #: Cỡ cảnh gần nhất; trống thì lấy mặc định theo hạng khi dựng đối tượng.
    closest_view: str = ""
    interactions: tuple[AssetInteraction, ...] = ()
    views: tuple[str, ...] = DEFAULT_VIEWS
    portrayal: str = ""
    #: Tài sản trông ra sao để vẽ, tả ở trạng thái đầu và góc đầu tiên; trống = chưa có.
    appearance: str = ""
    #: Cỡ tương đối: chiều cao bằng `scale_ratio` lần chiều cao của tài sản `scale_ref`; `""`/0 = không so.
    scale_ref: str = ""
    scale_ratio: float = 0.0
    #: Điểm đặt (ANCHORS) và hướng mặt ở góc đầu tiên (FACINGS); trống = chưa có.
    anchor: str = ""
    facing: str = ""
    #: Chữ cố định trên hình; chỉ tài sản nhóm CONTENT_GROUPS.
    content: tuple[AssetContent, ...] = ()
    #: Bố cục phông; chỉ phông nền, None = chưa có.
    backdrop_layout: BackdropLayout | None = None
    must_not_imply: tuple[str, ...] = ()
    palette_tokens: tuple[str, ...] = ()
    expressions: tuple[str, ...] = ()
    articulation: tuple[AssetArticulation, ...] = ()
    base_illustration_id: str = ""
    #: Mã unit kế hoạch hình (VP-…) mà tài sản xuất hiện; Creator sửa được.
    units: tuple[str, ...] = ()
    code: str = ""
    version: int = 0
    preview_path: str = ""
    status: AssetStatus = AssetStatus.PLANNED
    to_library: bool = True
    library_folder_id: str = ""
    library_illustration_id: str = ""
    warnings: tuple[CodeFinding, ...] = field(default_factory=tuple)
    created_at: str = ""
    updated_at: str = ""

    def __post_init__(self) -> None:
        """Cỡ cảnh gần nhất trống (người gọi không gửi) lấy mặc định theo hạng; phông nền chưa có điểm đặt
        hay hướng mặt nhận `center` và `none`."""
        closest_view = self.closest_view.strip() or default_closest_view(self.tier)
        object.__setattr__(self, "closest_view", closest_view)
        if self.kind == KIND_BACKDROP:
            object.__setattr__(self, "anchor", self.anchor.strip() or BACKDROP_ANCHOR)
            object.__setattr__(self, "facing", self.facing.strip() or BACKDROP_FACING)

    @property
    def has_detail(self) -> bool:
        """Đã có chi tiết khi `portrayal` không trống; chỉ khi đó mới vẽ được."""
        return bool(self.portrayal.strip())

    @property
    def detail_level(self) -> DetailLevel:
        """Mức chi tiết khi vẽ, tính từ hạng và cỡ cảnh gần nhất; không lưu."""
        return detail_for_asset(self.tier, self.closest_view)

    @property
    def draw_kind(self) -> IllustrationKind:
        """Bộ vẽ và loại hình thư viện của tài sản."""
        return draw_kind(self.kind)

    def with_(self, **changes: object) -> ProjectAsset:
        return replace(self, **changes)

    def to_json(self) -> dict:
        return {
            "project_id": self.project_id, "asset_id": self.asset_id, "concept_id": self.concept_id,
            "name": self.name, "kind": self.kind, "group": self.group, "type": self.type,
            "parent_asset_id": self.parent_asset_id, "visual_rule_refs": list(self.visual_rule_refs),
            "states": [st.to_json() for st in self.states], "tier": self.tier,
            "closest_view": self.closest_view,
            "interactions": [i.to_json() for i in self.interactions], "views": list(self.views),
            "articulation": [a.to_json() for a in self.articulation],
            "detail_level": self.detail_level.value, "portrayal": self.portrayal,
            "appearance": self.appearance, "scale": {"ref": self.scale_ref, "ratio": self.scale_ratio},
            "anchor": self.anchor, "facing": self.facing, "content": [c.to_json() for c in self.content],
            "backdrop_layout": None if self.backdrop_layout is None else self.backdrop_layout.to_json(),
            "must_not_imply": list(self.must_not_imply), "palette_tokens": list(self.palette_tokens),
            "expressions": list(self.expressions), "base_illustration_id": self.base_illustration_id,
            "units": list(self.units), "has_detail": self.has_detail, "code": self.code,
            "version": self.version, "preview_path": self.preview_path,
            "status": self.status.value, "to_library": self.to_library,
            "library_folder_id": self.library_folder_id,
            "library_illustration_id": self.library_illustration_id,
            "warnings": [w.to_json() for w in self.warnings],
            "created_at": self.created_at, "updated_at": self.updated_at,
        }


#: Trường mà đổi chúng làm hình đang có không còn khớp mô tả.
DRAWING_FIELDS = (
    "name", "kind", "tier", "closest_view", "interactions", "views", "portrayal", "must_not_imply",
    "palette_tokens", "expressions", "articulation", "base_illustration_id", "units", "states",
    "appearance", "scale_ref", "scale_ratio", "anchor", "facing", "content", "backdrop_layout",
)


def validate_project_id(project_id: str) -> None:
    if not PROJECT_ID_RE.match(project_id):
        raise IllustrationError(f"mã dự án không hợp lệ: {project_id!r}")


def validate_asset_id(asset_id: str) -> None:
    if not ASSET_ID_RE.match(asset_id):
        raise IllustrationError(f"mã tài sản không hợp lệ: {asset_id!r}")


def name_key(name: str) -> str:
    """Khoá bộ đếm và phần `<TÊN>` của mã tài sản: tên component viết hoa."""
    return name.upper()


def format_asset_id(name: str, number: int) -> str:
    return f"AST-{name_key(name)}-{number:03d}"


def _clean_list(values: list[str] | tuple[str, ...]) -> tuple[str, ...]:
    """Cắt khoảng trắng, bỏ mục trống và mục trùng, giữ thứ tự."""
    out: list[str] = []
    for v in values:
        v = v.strip()
        if v and v not in out:
            out.append(v)
    return tuple(out)


def _normalize_interactions(interactions: tuple[AssetInteraction, ...]) -> tuple[AssetInteraction, ...]:
    """Cắt khoảng trắng và kiểm từng thao tác: `verb` trong từ vựng, `part` không trống, `target` trống hoặc
    có dạng mã tài sản. Việc `target` là tài sản khác có thật trong dự án do tầng application kiểm."""
    out: list[AssetInteraction] = []
    for item in interactions:
        verb, target, part = item.verb.strip(), item.target.strip(), item.part.strip()
        if verb not in VERBS:
            raise IllustrationError(
                f'thao tác "{verb}" không hợp lệ: verb phải là một trong {", ".join(VERBS)}')
        if not part:
            raise IllustrationError(f'thao tác "{verb}" thiếu part (bộ phận thực hiện thao tác)')
        if target and not ASSET_ID_RE.match(target):
            raise IllustrationError(f'target "{target}" của thao tác "{verb}" không phải mã tài sản')
        out.append(AssetInteraction(verb=verb, target=target, part=part))
    return tuple(out)


def _normalize_views(views: tuple[str, ...]) -> tuple[str, ...]:
    """Cắt khoảng trắng và kiểm các góc nhìn: không rỗng, mỗi góc trong từ vựng và không lặp."""
    out = tuple(v.strip() for v in views)
    if not out:
        raise IllustrationError("views không được rỗng: cần ít nhất một góc nhìn")
    for view in out:
        if view not in ANGLES:
            raise IllustrationError(f'góc nhìn "{view}" không hợp lệ: phải là một trong {", ".join(ANGLES)}')
    if len(set(out)) != len(out):
        raise IllustrationError("views có góc nhìn bị lặp: mỗi góc chỉ ghi một lần")
    return out


def _normalize_articulation(items: tuple[AssetArticulation, ...]) -> tuple[AssetArticulation, ...]:
    """Cắt khoảng trắng; mỗi bộ phận cử động cần tên `part` và điểm xoay `pivot` không trống."""
    out: list[AssetArticulation] = []
    for item in items:
        part, pivot = item.part.strip(), item.pivot.strip()
        if not part:
            raise IllustrationError("articulation có mục thiếu part (tên bộ phận cử động)")
        if not pivot:
            raise IllustrationError(f'bộ phận cử động "{part}" thiếu pivot (điểm xoay)')
        out.append(AssetArticulation(part=part, pivot=pivot))
    return tuple(out)


def _normalize_states(states: tuple[AssetState, ...], views: tuple[str, ...]) -> tuple[AssetState, ...]:
    """Cắt khoảng trắng; mỗi trạng thái cần `state_id` ascii snake_case không trùng, `description` có chữ.

    `views` (góc của tài sản, đã kiểm) quyết định góc của từng trạng thái: trạng thái đầu luôn có ở mọi góc
    (giá trị gửi lên bị bỏ qua); trạng thái khác có `views` rỗng chỉ có ở góc đầu tiên, còn lại phải là các
    góc của tài sản, không trùng, giữ thứ tự gửi lên."""
    out: list[AssetState] = []
    for item in states:
        state_id, description = item.state_id.strip(), item.description.strip()
        if not STATE_ID_RE.match(state_id):
            raise IllustrationError(
                f'state_id "{state_id}" không hợp lệ: phải là snake_case ascii (chữ thường, số, gạch dưới)')
        if any(s.state_id == state_id for s in out):
            raise IllustrationError(f'state_id "{state_id}" bị lặp: mỗi trạng thái chỉ khai một lần')
        if not description:
            raise IllustrationError(f'trạng thái "{state_id}" thiếu description')
        state_views = views if not out else _state_views(state_id, item.views, views)
        out.append(AssetState(state_id=state_id, description=description, views=state_views))
    return tuple(out)


def _state_views(state_id: str, sent: tuple[str, ...], views: tuple[str, ...]) -> tuple[str, ...]:
    """Góc của một trạng thái không phải trạng thái đầu: rỗng → góc đầu của tài sản; mỗi góc phải thuộc
    `views` của tài sản và không lặp."""
    out = tuple(v.strip() for v in sent)
    if not out:
        return (views[0],)
    for view in out:
        if view not in ANGLES:
            raise IllustrationError(
                f'trạng thái "{state_id}" có góc "{view}" không hợp lệ: '
                f'phải là một trong {", ".join(ANGLES)}')
        if view not in views:
            raise IllustrationError(
                f'trạng thái "{state_id}" có góc "{view}" không nằm trong views của tài sản '
                f'({", ".join(views)})')
    if len(set(out)) != len(out):
        raise IllustrationError(f'trạng thái "{state_id}" có góc bị lặp: mỗi góc chỉ ghi một lần')
    return out


def explicit_state_views(
    states: tuple[AssetState, ...], views: tuple[str, ...], *, legacy: bool,
) -> tuple[AssetState, ...]:
    """Góc tường minh, không rỗng, của từng trạng thái đã lưu; không kiểm, không ném lỗi.

    `legacy` là hàng lưu khi trạng thái chưa có góc riêng (không trạng thái nào có khoá `views`): mọi trạng
    thái có ở mọi góc. Hàng khác: trạng thái đầu ở mọi góc, trạng thái có góc trống ở góc đầu, còn lại giữ
    nguyên."""
    out: list[AssetState] = []
    for index, state in enumerate(states):
        if legacy or index == 0:
            state_views = views
        else:
            state_views = state.views or views[:1]
        out.append(replace(state, views=tuple(state_views)))
    return tuple(out)


def _normalize_scale(ref: str, ratio: float) -> tuple[str, float]:
    """`ref` trống đi với `ratio` đúng 0; `ref` có dạng mã tài sản đi với `ratio` hữu hạn > 0. Việc `ref` là
    tài sản khác có thật trong dự án do tầng application kiểm."""
    ref = ref.strip()
    if not ref:
        if ratio != 0:
            raise IllustrationError("scale.ratio phải là 0 khi scale.ref trống (không so với tài sản nào)")
        return "", 0.0
    if not ASSET_ID_RE.match(ref):
        raise IllustrationError(f'scale.ref "{ref}" không phải mã tài sản')
    if not math.isfinite(ratio) or ratio <= 0:
        raise IllustrationError(f"scale.ratio phải là số dương hữu hạn khi có scale.ref, nhận {ratio}")
    return ref, float(ratio)


def _normalize_choice(field_name: str, value: str, allowed: tuple[str, ...]) -> str:
    """Cắt khoảng trắng; trống là chưa có, còn lại phải thuộc `allowed`."""
    value = value.strip()
    if value and value not in allowed:
        raise IllustrationError(
            f'{field_name} "{value}" không hợp lệ: phải là một trong {", ".join(allowed)} hoặc để trống')
    return value


def _normalize_content(items: tuple[AssetContent, ...], group: str) -> tuple[AssetContent, ...]:
    """Chỉ tài sản nhóm `infographic`/`interface` có chữ cố định; `slot` ascii snake_case không trùng,
    `text` không trống."""
    if not items:
        return ()
    if group not in CONTENT_GROUPS:
        owner = f'nhóm "{group}"' if group else "chưa có loại"
        raise IllustrationError(
            f"content chỉ dùng cho tài sản nhóm {' hoặc '.join(CONTENT_GROUPS)}; tài sản này ({owner}) "
            "phải để content rỗng")
    out: list[AssetContent] = []
    for item in items:
        slot, text = item.slot.strip(), item.text.strip()
        if not STATE_ID_RE.match(slot):
            raise IllustrationError(
                f'slot "{slot}" của content không hợp lệ: '
                "phải là snake_case ascii (chữ thường, số, gạch dưới)")
        if any(c.slot == slot for c in out):
            raise IllustrationError(f'slot "{slot}" của content bị lặp: mỗi ô chỉ khai một lần')
        if not text:
            raise IllustrationError(f'ô "{slot}" của content thiếu text')
        out.append(AssetContent(slot=slot, text=text))
    return tuple(out)


def _normalize_backdrop_layout(layout: BackdropLayout | None, kind: str) -> BackdropLayout | None:
    """Bố cục chỉ có ở phông nền: ít nhất một lớp trong BACKDROP_LAYERS không trùng, mỗi lớp có mô tả;
    `horizon` trong HORIZONS; `free_zones` là các ô không trùng của FREE_ZONES."""
    if layout is None:
        return None
    if kind != KIND_BACKDROP:
        raise IllustrationError(
            "backdrop_layout chỉ dùng cho phông nền (kind backdrop); tài sản khác gửi null")
    if not layout.layers:
        raise IllustrationError(
            "backdrop_layout cần ít nhất một lớp trong layers; không có bố cục thì gửi null")
    layers: list[BackdropLayer] = []
    for item in layout.layers:
        name, description = item.layer.strip(), item.description.strip()
        if name not in BACKDROP_LAYERS:
            raise IllustrationError(
                f'lớp phông "{name}" không hợp lệ: phải là một trong {", ".join(BACKDROP_LAYERS)}')
        if any(layer.layer == name for layer in layers):
            raise IllustrationError(f'lớp phông "{name}" bị lặp: mỗi lớp chỉ khai một lần')
        if not description:
            raise IllustrationError(f'lớp phông "{name}" thiếu description')
        layers.append(BackdropLayer(layer=name, description=description))
    horizon = layout.horizon.strip()
    if horizon not in HORIZONS:
        raise IllustrationError(
            f'horizon "{horizon}" của backdrop_layout không hợp lệ: phải là một trong {", ".join(HORIZONS)}')
    zones = tuple(z.strip() for z in layout.free_zones)
    for zone in zones:
        if zone not in FREE_ZONES:
            raise IllustrationError(
                f'vùng trống "{zone}" không hợp lệ: phải là một trong {", ".join(FREE_ZONES)}')
    if len(set(zones)) != len(zones):
        raise IllustrationError("free_zones có vùng bị lặp: mỗi vùng chỉ ghi một lần")
    return BackdropLayout(layers=tuple(layers), horizon=horizon, free_zones=zones)


def _resolve_type(asset: ProjectAsset) -> ProjectAsset:
    """Tài sản có `type` thì `kind` và `group` lấy từ loại đó; `group` gửi lên mà lệch loại là lỗi.
    Tài sản không có `type` giữ nguyên `kind`, còn `group` phải trống."""
    type_id = asset.type.strip()
    if not type_id:
        if asset.group.strip():
            raise IllustrationError("group chỉ dùng được khi có type")
        return asset.with_(type="", group="")
    found = asset_type(type_id)
    if found is None:
        raise IllustrationError(f'type "{type_id}" không thuộc bộ loại tài sản')
    if asset.group.strip() and asset.group.strip() != found.group_id:
        raise IllustrationError(
            f'group "{asset.group.strip()}" không khớp type "{type_id}" (nhóm đúng: {found.group_id})')
    return asset.with_(type=type_id, group=found.group_id, kind=found.kind)


def normalize_asset(asset: ProjectAsset) -> ProjectAsset:
    """Chuẩn hoá và kiểm các trường người dùng nhập; ném IllustrationError nêu trường sai.

    Tài sản không phải nền luôn gắn một mục của quy tắc thể hiện (concept_id); một phông nền có thể không gắn
    mục nào, khi đó concept_id để trống."""
    validate_project_id(asset.project_id)
    asset = _resolve_type(asset)
    name = asset.name.strip()
    validate_illustration_name(name)
    if asset.kind not in KINDS:
        raise IllustrationError(f'kind "{asset.kind}" phải là một trong {", ".join(KINDS)}')
    if not asset.concept_id.strip() and asset.kind != KIND_BACKDROP:
        raise IllustrationError(f"concept_id là bắt buộc với tài sản {asset.kind}")
    if asset.tier not in TIERS:
        raise IllustrationError(f'tier "{asset.tier}" phải là hero, support hoặc background')
    if asset.closest_view not in CLOSEST_VIEWS:
        raise IllustrationError(
            f'closest_view "{asset.closest_view}" phải là một trong {", ".join(CLOSEST_VIEWS)}')
    parent_id = asset.parent_asset_id.strip()
    if parent_id and not ASSET_ID_RE.match(parent_id):
        raise IllustrationError(f'parent_asset_id "{parent_id}" không phải mã tài sản')
    views = _normalize_views(asset.views)
    scale_ref, scale_ratio = _normalize_scale(asset.scale_ref, asset.scale_ratio)
    if scale_ref and scale_ref == asset.asset_id:
        raise IllustrationError("scale.ref không được là chính tài sản này")
    return asset.with_(
        name=name, concept_id=asset.concept_id.strip(), parent_asset_id=parent_id,
        visual_rule_refs=_clean_list(asset.visual_rule_refs), states=_normalize_states(asset.states, views),
        interactions=_normalize_interactions(asset.interactions), views=views,
        articulation=_normalize_articulation(asset.articulation), portrayal=asset.portrayal.strip(),
        appearance=asset.appearance.strip(), scale_ref=scale_ref, scale_ratio=scale_ratio,
        anchor=_normalize_choice("anchor", asset.anchor, ANCHORS),
        facing=_normalize_choice("facing", asset.facing, FACINGS),
        content=_normalize_content(asset.content, asset.group),
        backdrop_layout=_normalize_backdrop_layout(asset.backdrop_layout, asset.kind),
        must_not_imply=_clean_list(asset.must_not_imply), palette_tokens=_clean_list(asset.palette_tokens),
        expressions=_clean_list(asset.expressions), units=_clean_list(asset.units),
        base_illustration_id=asset.base_illustration_id.strip(),
        library_folder_id=asset.library_folder_id.strip())


def apply_edit(existing: ProjectAsset, edited: ProjectAsset) -> ProjectAsset:
    """Áp phần sửa của Creator lên `existing`. Đổi một trường mô tả của tài sản đã vẽ hay đã duyệt đưa nó
    về `planned`; code, phiên bản và ảnh giữ nguyên tới lần vẽ lại."""
    edited = normalize_asset(edited)
    merged = existing.with_(
        concept_id=edited.concept_id, name=edited.name, kind=edited.kind, group=edited.group,
        type=edited.type, parent_asset_id=edited.parent_asset_id,
        visual_rule_refs=edited.visual_rule_refs, states=edited.states, tier=edited.tier,
        closest_view=edited.closest_view, interactions=edited.interactions, views=edited.views,
        articulation=edited.articulation, portrayal=edited.portrayal, appearance=edited.appearance,
        scale_ref=edited.scale_ref, scale_ratio=edited.scale_ratio, anchor=edited.anchor,
        facing=edited.facing,
        content=edited.content, backdrop_layout=edited.backdrop_layout, must_not_imply=edited.must_not_imply,
        palette_tokens=edited.palette_tokens, expressions=edited.expressions,
        base_illustration_id=edited.base_illustration_id, units=edited.units, to_library=edited.to_library,
        library_folder_id=edited.library_folder_id)
    drawing_changed = any(getattr(merged, f) != getattr(existing, f) for f in DRAWING_FIELDS)
    if drawing_changed and existing.status != AssetStatus.PLANNED:
        merged = merged.with_(status=AssetStatus.PLANNED)
    return merged


def ensure_can_draw(asset: ProjectAsset) -> None:
    """Vẽ cần có chi tiết; tài sản có `type` thuộc loại cần bộ phận cử động thì phải khai `articulation`."""
    if not asset.has_detail:
        raise AssetNoDetailError()
    found = asset_type(asset.type)
    if found is not None and found.needs_articulation and not asset.articulation:
        raise AssetNoArticulationError(found.type_id)


def ensure_can_approve(asset: ProjectAsset) -> None:
    if asset.status == AssetStatus.PLANNED or not asset.code.strip():
        raise AssetStateError("tài sản chưa được vẽ — vẽ xong mới duyệt được")


def _palette_text(tokens: tuple[str, ...], palette: Mapping[str, str]) -> str:
    """Dòng màu của mô tả: mỗi màu tài sản dùng kèm mã hex trong bảng màu dự án.

    Màu không có trong bảng thì ghi rõ là không có và không được dùng, để AI không tự đặt mã cho nó.
    """
    known = [f"{token} {palette[token]}" for token in tokens if token in palette]
    unknown = [token for token in tokens if token not in palette]
    parts = []
    if known:
        parts.append(
            "Chỉ dùng các màu của bảng màu dự án, ghi bằng mã hex, không ghi tên màu: "
            + ", ".join(known) + ".")
    if unknown:
        parts.append("Không có trong bảng màu dự án nên không dùng: " + ", ".join(unknown) + ".")
    return " ".join(parts)


def describe_for_drawing(
    asset: ProjectAsset, asset_names: Mapping[str, str], palette: Mapping[str, str],
) -> str:
    """Mô tả cho bộ vẽ AI: tài sản là gì và làm gì (cách dựng nằm ở khối yêu cầu dựng của prompt hệ thống).

    Ghép cách thể hiện, hình dáng, điều không được gợi ra, màu, biểu cảm/tư thế, loại, hạng, cỡ cảnh gần
    nhất, mức chi tiết, cỡ tương đối, điểm đặt, hướng mặt, thao tác, bộ phận cử động, chữ cố định, bố cục
    phông và góc cần có; dòng nào không có dữ liệu thì bỏ. `asset_names` là tên của các tài sản trong dự
    án theo mã: thao tác và cỡ tương đối in tên tài sản vì AI vẽ không biết mã. Đích của thao tác không có
    trong bảng là lỗi; mốc cỡ không có trong bảng chỉ ghi là không so, vì thiếu cỡ không chặn vẽ.
    `palette` là bảng màu của ngôn ngữ hình ảnh đã chốt, mã màu theo tên màu: dòng màu in mã hex của
    từng màu tài sản dùng, vì bộ dựng chỉ nhận màu dạng #rgb hoặc #rrggbb (xem `_palette_text`).
    Ma trận góc × trạng thái không nằm ở đây mà ở khối yêu cầu dựng.
    """
    lines = [asset.portrayal]
    if asset.appearance:
        lines.append(f"Hình dáng: {asset.appearance}")
    if asset.must_not_imply:
        lines.append("Không được gợi ra: " + "; ".join(asset.must_not_imply) + ".")
    if asset.palette_tokens:
        lines.append(_palette_text(asset.palette_tokens, palette))
    if asset.expressions:
        lines.append("Cần các biểu cảm/tư thế: " + ", ".join(asset.expressions) + ".")
    lines.append(f"Loại: {KIND_LABELS[asset.kind]} ({asset.kind}).")
    lines.append(
        f"Hạng trong video: {TIER_LABELS[asset.kind][asset.tier]} ({asset.tier}); "
        "hạng quyết định cỡ hình trong khung.")
    view_label, view_definition = CLOSEST_VIEW_LABELS[asset.closest_view]
    lines.append(f"Cỡ cảnh gần nhất: {view_label} ({asset.closest_view}): {view_definition}.")
    detail = asset.detail_level
    lines.append(f"Mức chi tiết khi vẽ: {DETAIL_LABELS[detail]} ({detail.value}).")
    if asset.scale_ref:
        lines.append(_scale_text(asset, asset_names))
    if asset.anchor:
        lines.append(f"Điểm đặt của cả hình: {ANCHOR_LABELS[asset.anchor]} ({asset.anchor}).")
    if asset.facing:
        first = asset.views[0]
        lines.append(
            f"Hướng mặt ở góc {first} ({ANGLE_LABELS[first]}): "
            f"{FACING_LABELS[asset.facing]} ({asset.facing}).")
        if len(asset.views) > 1:
            lines.append("Ở các góc khác, giữ cùng phía quay khi góc đó còn thấy được hướng.")
    if asset.interactions:
        lines.append("Thao tác hình này làm: " + "; ".join(
            _interaction_text(i, asset_names) for i in asset.interactions) + ".")
    if asset.articulation:
        lines.append("Bộ phận cử động: " + "; ".join(
            f"{a.part} (điểm xoay: {a.pivot})" for a in asset.articulation) + ".")
    if asset.content:
        lines.append(
            "Chữ cố định trên hình, chép đúng từng ký tự; mỗi ô là một phần tách riêng, ghi ở đoạn Ô CHỮ của "
            "yêu cầu dựng. Ngoài các ô này, hình không có chữ nào khác:")
        lines.extend(f"- {c.slot}: «{c.text}»" for c in asset.content)
    if asset.backdrop_layout is not None:
        lines.extend(_backdrop_layout_lines(asset.backdrop_layout))
    lines.append("Góc cần có: " + ", ".join(f"{v} ({ANGLE_LABELS[v]})" for v in asset.views) + ".")
    return "\n".join(lines)


def _scale_text(asset: ProjectAsset, asset_names: Mapping[str, str]) -> str:
    """Dòng cỡ tương đối; mốc cỡ không còn trong dự án thì ghi là không so."""
    name = asset_names.get(asset.scale_ref)
    if not name:
        return "Cỡ tương đối: không so với tài sản nào."
    return (
        f"Cỡ tương đối: cao bằng {asset.scale_ratio:g} lần {name}. Khâu dựng dùng số này để đặt cỡ hình "
        f"trong khung; khi vẽ, giữ cho phần nào chạm hay khớp với {name} có tỉ lệ hợp với cỡ đó.")


def _backdrop_layout_lines(layout: BackdropLayout) -> list[str]:
    """Các dòng bố cục phông: lớp từ xa đến gần, chân trời, và vùng để trống khi có."""
    lines = [
        "Bố cục phông, các lớp từ xa đến gần; mỗi lớp vẽ trong nhánh layer cùng tên, lớp không có trong danh "
        "sách thì nhánh đó trả null:",
        *(f"- {item.layer} ({LAYER_LABELS[item.layer]}): {item.description}" for item in layout.layers),
        f"Đường chân trời hay mép mặt sàn: {HORIZON_LABELS[layout.horizon]} ({layout.horizon}).",
    ]
    if layout.free_zones:
        lines.append(
            "Vùng để trống cho tài sản khác đứng vào, không vẽ chi tiết rối mắt ở đó: "
            + ", ".join(f"{FREE_ZONE_LABELS[z]} ({z})" for z in layout.free_zones) + ".")
    return lines


def _interaction_text(interaction: AssetInteraction, asset_names: Mapping[str, str]) -> str:
    """`<nhãn verb> (<verb>) <tên tài sản đích> bằng <part>`; không có đích thì bỏ phần tên."""
    head = f"{VERB_LABELS[interaction.verb]} ({interaction.verb})"
    if not interaction.target:
        return f"{head} bằng {interaction.part}"
    name = asset_names.get(interaction.target)
    if not name:
        raise IllustrationError(
            f'thao tác "{interaction.verb}" nhằm vào tài sản {interaction.target} không còn trong dự án — '
            "sửa thao tác trước khi vẽ")
    return f"{head} {name} bằng {interaction.part}"
