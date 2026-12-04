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

import re
from collections.abc import Mapping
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


@dataclass(frozen=True)
class AssetState:
    """Một trạng thái của tài sản: `state_id` ascii snake_case, `description` nói trạng thái trông thế nào."""

    state_id: str
    description: str = ""

    def to_json(self) -> dict:
        return {"state_id": self.state_id, "description": self.description}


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
    #: Các trạng thái cần vẽ; trống = tài sản vẽ một dạng duy nhất như trước.
    states: tuple[AssetState, ...] = ()
    tier: str = TIER_SUPPORT
    #: Cỡ cảnh gần nhất; trống thì lấy mặc định theo hạng khi dựng đối tượng.
    closest_view: str = ""
    interactions: tuple[AssetInteraction, ...] = ()
    views: tuple[str, ...] = DEFAULT_VIEWS
    portrayal: str = ""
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
        """Cỡ cảnh gần nhất trống (người gọi không gửi) lấy mặc định theo hạng."""
        closest_view = self.closest_view.strip() or default_closest_view(self.tier)
        object.__setattr__(self, "closest_view", closest_view)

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


def _normalize_states(states: tuple[AssetState, ...]) -> tuple[AssetState, ...]:
    """Cắt khoảng trắng; mỗi trạng thái cần `state_id` ascii snake_case không trùng, `description` có chữ."""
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
        out.append(AssetState(state_id=state_id, description=description))
    return tuple(out)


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
    return asset.with_(
        name=name, concept_id=asset.concept_id.strip(), parent_asset_id=parent_id,
        visual_rule_refs=_clean_list(asset.visual_rule_refs), states=_normalize_states(asset.states),
        interactions=_normalize_interactions(asset.interactions), views=_normalize_views(asset.views),
        articulation=_normalize_articulation(asset.articulation), portrayal=asset.portrayal.strip(),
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
        articulation=edited.articulation, portrayal=edited.portrayal, must_not_imply=edited.must_not_imply,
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


def describe_for_drawing(asset: ProjectAsset, asset_names: Mapping[str, str]) -> str:
    """Mô tả cho bộ vẽ AI: tài sản là gì và làm gì (cách dựng nằm ở khối yêu cầu dựng của prompt hệ thống).

    Ghép cách thể hiện, điều không được gợi ra, màu, biểu cảm/tư thế, loại, hạng, cỡ cảnh gần nhất, mức chi
    tiết, thao tác, bộ phận cử động và góc cần có. `asset_names` là tên của các tài sản trong dự án theo mã:
    thao tác in tên tài sản đích vì AI vẽ không biết mã; mã không có trong bảng là lỗi.
    """
    lines = [asset.portrayal]
    if asset.must_not_imply:
        lines.append("Không được gợi ra: " + "; ".join(asset.must_not_imply) + ".")
    if asset.palette_tokens:
        lines.append("Chỉ dùng các màu của bảng màu dự án: " + ", ".join(asset.palette_tokens) + ".")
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
    if asset.interactions:
        lines.append("Thao tác hình này làm: " + "; ".join(
            _interaction_text(i, asset_names) for i in asset.interactions) + ".")
    if asset.articulation:
        lines.append("Bộ phận cử động: " + "; ".join(
            f"{a.part} (điểm xoay: {a.pivot})" for a in asset.articulation) + ".")
    lines.append("Góc cần có: " + ", ".join(f"{v} ({ANGLE_LABELS[v]})" for v in asset.views) + ".")
    return "\n".join(lines)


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
