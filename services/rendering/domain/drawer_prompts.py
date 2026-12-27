"""Prompt của bộ vẽ AI: vai (role), biến template và các đoạn chữ điền vào biến.

Template nằm ở llm-service (owner `rendering`); rendering chỉ điền biến và gọi model. Đoạn chữ của
biến `helpers` (linh kiện của kit) là hướng dẫn bộ vẽ: mẫu lưu ở bảng `drawer_guides` của rendering-db,
Creator sửa được, và có biến riêng (`{{materials}}`, `{{skeletons}}`...) được sinh lúc vẽ từ bảng vật liệu
và từ nguồn giá trị duy nhất trong code. Bản gốc (`system_text`) là các file trong `illustration_helpers/`.
See ADR-0056.
"""

from __future__ import annotations

import re
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

from domain.asset_types import AssetType, asset_type
from domain.illustration import DetailLevel, IllustrationKind
from domain.material import GROUPS, Material
from domain.project_asset import (
    ANGLE_LABELS,
    KIND_BACKDROP,
    KIND_CHARACTER,
    KIND_GRAPHIC,
    KIND_PROP,
    VIEW_EXTREME_CLOSE,
    AssetArticulation,
    AssetState,
    ProjectAsset,
    explicit_state_views,
)

#: Loại chi tiết của tài sản là người: dựng từ `<Person>` của kit chứ không từ `<Rig>`.
HUMAN_TYPE_ID = "human"
PROMPT_OWNER = "rendering"
ROLE_FIGURE = "illustration_drawer"
ROLE_BACKDROP = "illustration_backdrop_drawer"
STEP_ILLUSTRATIONS = "illustrations"

#: Tên hiển thị của hai prompt hệ thống ở trang Prompt.
SYSTEM_PROMPT_NAMES = {
    ROLE_FIGURE: "Bộ vẽ hình minh hoạ",
    ROLE_BACKDROP: "Bộ vẽ nền minh hoạ",
}

#: Biến mà code điền từ phong cách tham chiếu (`drawing_*` và `layout_*` là trường cùng tên của phong cách).
STYLE_VARIABLES = (
    "style_name", "style_summary",
    "drawing_medium", "drawing_shape", "drawing_outline", "drawing_fill", "drawing_shading",
    "drawing_light", "drawing_depth", "drawing_perspective", "drawing_texture",
    "layout_structure", "layout_layering", "layout_persistent_elements",
)
#: Mọi biến mà một template của bộ vẽ được dùng.
FIGURE_VARIABLES = (*STYLE_VARIABLES, "build", "helpers", "references")
BACKDROP_VARIABLES = (*STYLE_VARIABLES, "helpers", "references")

_PLACEHOLDER_RE = re.compile(r"\{\{([a-z][a-z0-9_]*)\}\}")
_HELPERS_DIR = Path(__file__).parent / "illustration_helpers"

#: Đoạn 1 của khối yêu cầu dựng: số hình con và số gradient khớp `SHAPE_RANGE`, `MAX_GRADIENTS` của
#: bộ kiểm hình (domain.illustration_style).
_DETAIL_TEXT = {
    DetailLevel.RICH: "MỨC CHI TIẾT: KỸ (rich) — hình được xem gần hoặc là thứ video nói về: vẽ kỹ, 80–400 "
                      "hình con, chia bộ phận (<Part> trong <Mechanism>, hoặc <Bone> trong <Rig>); gradient "
                      "tự viết tối đa 8.",
    DetailLevel.MEDIUM: "MỨC CHI TIẾT: VỪA (medium) — 20–80 hình con, đủ để nhận ra ngay, vài bộ phận chuyển "
                        "động; gradient tự viết tối đa 4.",
    DetailLevel.SILHOUETTE: "MỨC CHI TIẾT: GIẢN LƯỢC (silhouette) — hình chỉ thấy nhỏ hoặc ở xa: 3–15 hình "
                            "con, một khối rõ dáng, một vật liệu, không mặt; không gradient tự viết.",
}
#: Đoạn 1 khi tài sản là người: thân người do `<Person>` lo nên không tính số hình con; mức chi tiết áp cho
#: các mảnh `<Wear>`.
_HUMAN_DETAIL_TEXT = {
    DetailLevel.RICH: "MỨC CHI TIẾT: KỸ (rich) — hình được xem gần hoặc là thứ video nói về: thân người do "
                      "<Person> lo, không tính số hình con; vẽ kỹ trang phục bằng <Wear>, mỗi chỗ gắn cần "
                      "đổi là một mảnh nhiều khối, nếp, viền, phụ kiện; gradient tự viết tối đa 8.",
    DetailLevel.MEDIUM: "MỨC CHI TIẾT: VỪA (medium) — thân người do <Person> lo, không tính số hình con; "
                        "trang phục bằng vài mảnh <Wear> ở các chỗ gắn chính, đủ để nhận ra ngay; gradient "
                        "tự viết tối đa 4.",
    DetailLevel.SILHOUETTE: "MỨC CHI TIẾT: GIẢN LƯỢC (silhouette) — hình chỉ thấy nhỏ hoặc ở xa: thân người "
                            "do <Person> lo, không tính số hình con; áo thường hoặc ít mảnh <Wear> đơn giản, "
                            "mỗi mảnh một vật liệu; không gradient tự viết.",
}
#: Đoạn 2: cách dựng theo loại tài sản. Phông nền vẽ bằng bộ vẽ nền, không có khối yêu cầu dựng.
_KIND_TEXT = {
    KIND_CHARACTER: "LOẠI: NHÂN VẬT (character) — người dựng từ <Person> của kit, trang phục khác áo thường vẽ "
                    "bằng <Wear> (xem LOẠI CHI TIẾT human); con vật và nhân vật hoá dựng trên <Rig> với đủ "
                    "<Bone> của một bộ xương trong danh sách linh kiện; biểu cảm theo mood và các tư thế mô "
                    "tả yêu cầu.",
    KIND_PROP: "LOẠI: ĐẠO CỤ (prop) — vật có khối: mỗi khối là <Shape> với material gần nhất chất liệu thật "
               "của vật; vật có bộ phận chạy hay cử động thì dựng trên <Mechanism> với một <Part> cho mỗi bộ "
               "phận; không mặt trừ khi mô tả yêu cầu.",
    KIND_GRAPHIC: "LOẠI: ĐỒ HOẠ (graphic) — ký hiệu mang thông tin: vẽ phẳng, cạnh, góc và tỉ lệ chính xác "
                  "như sơ đồ, đọc được ngay ở cỡ nhỏ; không mặt, không bộ xương; chỉ vẽ nội dung của hình "
                  "(các nhóm, nhãn, đường chia mảnh mỏng), không vẽ nền, thẻ hay khung phủ cả hộp.",
}
#: Đoạn dựng cho mọi tài sản không phải phông nền: hình nằm trên phông của shot nên không có nền riêng.
_NO_BACKGROUND_TEXT = (
    "KHÔNG VẼ NỀN — hình này sẽ nằm trên phông của shot, nên chỉ vẽ chính vật hay nội dung của nó. Không "
    "vẽ vùng nền, thẻ, bảng hay khung phủ cả hộp của hình, không tô màu nền cho cả khung vẽ; mọi chỗ không "
    "thuộc vật hay nội dung phải để trong suốt để phông của shot lộ ra. Đồ hoạ so sánh, bản đồ và hình "
    "khái niệm chỉ vẽ các nhóm, nhãn và đường chia mảnh mỏng. Hình mà bản thân vật có mặt màn hình hay mặt "
    "bảng (ví dụ giao diện) thì vẽ mặt đó vì nó là vật, nhưng không thêm nền hay khung ngoài vật.")
_ARTICULATION_HEAD = (
    "BỘ PHẬN CỬ ĐỘNG — mỗi bộ phận dưới đây là MỘT <Part name=\"…\"> riêng, name chép đúng từng ký tự, pivot "
    "đặt tại điểm xoay ghi kèm, nằm trong một <Mechanism>; với nhân vật, đặt <Mechanism> bên trong <Bone> "
    "mang bộ phận đó. Vẽ mỗi bộ phận tách khỏi khối bên cạnh đủ để thấy nó cử động, kể cả khi phong cách "
    "gộp các khối; mọi phần khác giữ đúng phong cách:")
_ARTICULATION_HEAD_HUMAN = (
    "BỘ PHẬN CỬ ĐỘNG — bộ phận nào dưới đây là bộ phận cơ thể (đầu, thân, tay, chân, bàn tay, bàn chân…) "
    "thì do <Person> lo qua pose, KHÔNG viết <Part> cho nó. Bộ phận còn lại (mảnh trang phục hay phụ kiện "
    "cử động) là MỘT <Part name=\"…\"> riêng, name chép đúng từng ký tự, pivot đặt tại điểm xoay ghi kèm "
    "theo khung toạ độ của mảnh <Wear> mang nó, nằm trong một <Mechanism> đặt bên trong mảnh <Wear> đó "
    "(không đặt <Mechanism> trong <Bone>). Vẽ mỗi bộ phận tách khỏi khối bên cạnh đủ để thấy nó cử động; "
    "mọi phần khác giữ đúng phong cách:")
_CONTENT_HEAD = (
    "Ô CHỮ — hình mang chữ cố định ở các ô dưới đây; chữ của từng ô ghi trong mô tả, chép đúng từng ký tự. "
    "Mỗi ô là MỘT <Part name=\"…\"> riêng, name chép đúng từng ký tự, nằm trong một <Mechanism>, pivot đặt ở "
    "giữa ô; ô đã có trong BỘ PHẬN CỬ ĐỘNG là chính <Part> đó, không vẽ thêm lần nữa. Chữ vẽ bằng <text> bên "
    "trong <Part> của ô, đủ lớn để đọc được ở cỡ cảnh gần nhất, cùng màu và nét với hình. Chữ trong ô dùng "
    "phông của video, không tự chọn phông khác. Đây là chữ duy nhất được có trên hình:")
_EXTREME_CLOSE_TEXT = (
    "CẬN ĐẶC TẢ (extreme_close) — sẽ có shot một bộ phận của hình lấp cả khung: vẽ chi tiết bề mặt của các "
    "bộ phận được cận (thường là bộ phận làm thao tác): vân, nếp, mép, khe, đường nối, ốc vít… đúng theo "
    "vật, bằng khối và nét của phong cách, không bằng pattern hay ảnh.")


@dataclass(frozen=True)
class DrawingBuild:
    """Yêu cầu dựng một hình: mức chi tiết và, với hình của tài sản dự án, loại, loại chi tiết (`type_id`),
    cỡ cảnh gần nhất, bộ phận cử động, ô chữ (`slots`), trạng thái, góc nhìn và các ô góc × trạng thái được
    khai (`cells`). Hình thư viện vẽ độc lập chỉ có mức chi tiết (`kind` rỗng, `views` rỗng).

    Dùng chung cho khối `{{build}}` của prompt bộ vẽ và cho bộ kiểm hình."""

    detail: DetailLevel = DetailLevel.MEDIUM
    kind: str = ""
    closest_view: str = ""
    articulation: tuple[AssetArticulation, ...] = ()
    views: tuple[str, ...] = ()
    states: tuple[AssetState, ...] = ()
    type_id: str = ""
    #: Tên các ô chữ cố định (`slot` của `content`); mỗi ô là một `<Part name>` bắt buộc.
    slots: tuple[str, ...] = ()
    #: Các cặp `(view, state)` được khai, theo hàng trạng thái rồi cột góc; rỗng khi không có trạng thái.
    cells: tuple[tuple[str, str], ...] = ()

    @property
    def state_ids(self) -> tuple[str, ...]:
        """Mã các trạng thái, mỗi mã là một giá trị của prop `state`."""
        return tuple(st.state_id for st in self.states)

    @property
    def parts(self) -> tuple[str, ...]:
        """Tên các bộ phận cử động rồi tên các ô chữ, không trùng; mỗi tên là một `<Part name>` bộ kiểm hình
        đòi."""
        out: list[str] = []
        for name in (*(a.part for a in self.articulation), *self.slots):
            if name not in out:
                out.append(name)
        return tuple(out)

    @property
    def full_matrix(self) -> bool:
        """Mọi trạng thái có ở mọi góc."""
        return len(self.cells) == len(self.views) * len(self.states)


def build_for_asset(asset: ProjectAsset) -> DrawingBuild:
    """Yêu cầu dựng của một tài sản dự án; mức chi tiết là mức máy tính từ hạng và cỡ cảnh gần nhất.

    `cells` lấy từ `views` tường minh của từng trạng thái (trạng thái chưa có góc riêng tính theo luật đọc
    của `explicit_state_views` cho hàng đã ghi góc), giữ thứ tự góc của tài sản."""
    states = explicit_state_views(asset.states, asset.views, legacy=False)
    cells = tuple(
        (view, state.state_id) for state in states for view in asset.views if view in state.views)
    return DrawingBuild(
        detail=asset.detail_level, kind=asset.kind, closest_view=asset.closest_view,
        articulation=asset.articulation, views=asset.views, states=states,
        type_id=asset.type, slots=tuple(c.slot for c in asset.content), cells=cells)


def build_instruction(build: DrawingBuild) -> str:
    """Khối `{{build}}`: các đoạn mức chi tiết, loại, loại chi tiết, bộ phận cử động, ô chữ, trạng thái, góc
    nhìn, chi tiết bề mặt theo thứ tự, cách nhau bằng một dòng trống; đoạn không có dữ liệu thì bỏ."""
    human = build.type_id == HUMAN_TYPE_ID
    paragraphs = [(_HUMAN_DETAIL_TEXT if human else _DETAIL_TEXT)[build.detail]]
    if build.kind in _KIND_TEXT:
        paragraphs.append(_KIND_TEXT[build.kind])
    if build.kind and build.kind != KIND_BACKDROP:
        paragraphs.append(_NO_BACKGROUND_TEXT)
    found_type = asset_type(build.type_id)
    if found_type is not None:
        paragraphs.append(_type_text(found_type))
    if build.articulation:
        paragraphs.append("\n".join(
            [_ARTICULATION_HEAD_HUMAN if human else _ARTICULATION_HEAD, *(f"- {a.part} — điểm xoay: {a.pivot}" for a in build.articulation)]))
    if build.slots:
        paragraphs.append("\n".join([_CONTENT_HEAD, *(f"- {slot}" for slot in build.slots)]))
    if build.states:
        paragraphs.append(_states_text(build))
    if build.views:
        paragraphs.append(_views_text(build.views))
    if build.closest_view == VIEW_EXTREME_CLOSE:
        paragraphs.append(_EXTREME_CLOSE_TEXT)
    return "\n\n".join(paragraphs)


def _type_text(found: AssetType) -> str:
    """Đoạn loại chi tiết: nghĩa của loại và yêu cầu chuyển động mặc định của nó, lấy từ bộ loại."""
    if found.type_id == HUMAN_TYPE_ID:
        return _human_type_text(found)
    meaning = found.label[:1].lower() + found.label[1:]
    return (
        f"LOẠI CHI TIẾT: {found.type_id} — {meaning}. Khâu dựng chuyển động sẽ điều khiển hình theo yêu cầu "
        f"của loại này: {found.layer_hints}. Dựng hình sao cho mỗi phần trong yêu cầu đó tách được: phần có "
        "tên trong BỘ PHẬN CỬ ĐỘNG là <Part> đúng tên đó; phần khác vẫn vẽ thành khối hay nhóm riêng, không "
        "hoà vào khối bên cạnh.")


def _human_type_text(found: AssetType) -> str:
    """Đoạn loại chi tiết của người: dựng từ `<Person>`, trang phục bằng `<Wear>`, bộ phận cơ thể do kit lo."""
    return (
        "LOẠI CHI TIẾT: human — người. Khâu dựng chuyển động sẽ điều khiển hình theo yêu cầu của loại này: "
        f"{found.layer_hints}. Dựng hình CHỈ từ <Person> của kit (xem danh sách linh kiện): không tự dựng "
        "<Rig skeleton=\"humanoid\">, không tự vẽ thân, đầu, mặt, tay chân. Chọn view (nối từ prop angle: "
        "view={angle}), pose, stretch, mood, age, outfit, hairStyle, glasses và màu skin, hair, shirt, pants, "
        "shoe theo mô tả tài sản, mô tả từng trạng thái và mã hex của bảng màu; mỗi trạng thái là một nhánh "
        "đổi các tham số đó (và mảnh <Wear> nếu trạng thái đổi trang phục). Phần trang phục khác áo thường "
        "vẽ bằng <Wear slot …> là con trực tiếp của <Person>, mỗi mảnh ở đúng chỗ gắn và đúng khung toạ độ "
        "của chỗ gắn đó; mảnh khác nhau theo góc thì ghi view hay dùng con dạng hàm đọc b. Chỗ gắn nào đã có "
        "mảnh riêng cho một góc thì mọi góc của hình đều phải có mảnh của chỗ gắn đó. Bộ phận cơ thể (đầu, "
        "thân, tay, chân, mắt, miệng) do <Person> lo, không viết <Part> cho chúng; chỉ mảnh trang phục có "
        "cử động riêng mới là <Part> trong <Mechanism> bên trong mảnh <Wear>.")


def _states_text(build: DrawingBuild) -> str:
    """Đoạn trạng thái: một trạng thái thì vẽ đúng trạng thái đó; nhiều trạng thái thì prop state với một
    nhánh cho mỗi trạng thái. Mặc định là trạng thái đầu. Ma trận góc × trạng thái không đủ thì liệt kê các
    cặp được khai, mỗi góc một dòng; cặp khác vẽ trạng thái đầu."""
    states = build.states
    first = states[0].state_id
    if len(states) == 1:
        return (
            f"TRẠNG THÁI — component nhận prop state với một giá trị \"{first}\" (mặc định \"{first}\") "
            f"và vẽ hình ở trạng thái: {states[0].description}.")
    values = "|".join(f'"{st.state_id}"' for st in states)
    lines = "\n".join(f"- {st.state_id} — {st.description}" for st in states)
    head = (
        f"TRẠNG THÁI — component nhận prop state với các giá trị {values} (mặc định \"{first}\") và vẽ một "
        f"nhánh riêng cho từng trạng thái:\n{lines}\n"
        "Mọi nhánh là cùng một vật: cùng hộp vw × vh, cùng tỉ lệ, cùng màu, phần không đổi giữ đúng chỗ; chỉ "
        "đổi điều mô tả của trạng thái nói. Mỗi <Part> và <Bone> có trong mọi nhánh với cùng name: bộ phận "
        "bị che hay chưa hiện ở một trạng thái thì không vẽ phần đó, nhưng <Part> của nó vẫn có trong nhánh "
        "với cùng name. state và angle là hai prop độc lập")
    if build.full_matrix:
        return (
            f"{head}: mỗi góc nhìn có đủ mọi trạng thái. Trạng thái chỉ đổi theo prop state, không đổi theo "
            "frame.")
    pairs = "\n".join(
        f"- {view}: " + ", ".join(state for v, state in build.cells if v == view) for view in build.views)
    return (
        f"{head}. Chỉ cần vẽ các cặp góc và trạng thái dưới đây, mỗi góc một dòng:\n{pairs}\n"
        f"Cặp góc và trạng thái không có trong danh sách thì vẽ trạng thái \"{first}\" ở góc đó, không ném "
        "lỗi. Trạng thái chỉ đổi theo prop state, không đổi theo frame.")


def _views_text(views: Sequence[str]) -> str:
    """Đoạn góc nhìn: một góc thì vẽ đúng góc đó; nhiều góc thì prop angle với một nhánh cho mỗi góc."""
    if len(views) == 1:
        return f"GÓC NHÌN: vẽ hình nhìn từ {views[0]} ({ANGLE_LABELS[views[0]]})."
    values = "|".join(f'"{v}"' for v in views)
    branches = ", ".join(f"{v} ({ANGLE_LABELS[v]})" for v in views)
    return (
        f"GÓC NHÌN — component nhận prop angle với các giá trị {values} (mặc định \"{views[0]}\") và vẽ một "
        f"nhánh riêng cho từng góc: {branches}. Mọi nhánh là cùng một vật: cùng tỉ lệ, cùng màu, cùng tên bộ "
        "phận; chỉ đổi hướng nhìn. Bộ phận bị che ở một góc thì không vẽ phần bị che, nhưng <Part> của nó "
        "vẫn có trong nhánh đó với cùng name.")


def role_for(kind: IllustrationKind) -> str:
    return ROLE_BACKDROP if kind == IllustrationKind.BACKDROP else ROLE_FIGURE


def variables_for(kind: IllustrationKind) -> tuple[str, ...]:
    return BACKDROP_VARIABLES if kind == IllustrationKind.BACKDROP else FIGURE_VARIABLES


#: Khoá của hai hướng dẫn bộ vẽ (cột `kind` của `drawer_guides`).
GUIDE_FIGURE = "figure"
GUIDE_BACKDROP = "backdrop"
GUIDE_KINDS = (GUIDE_FIGURE, GUIDE_BACKDROP)
#: Biến mà mẫu hướng dẫn của mỗi loại được dùng. Nền vẽ SVG thô, không dùng <Shape>, <Rig>, <Mechanism>.
GUIDE_VARIABLES: dict[str, tuple[str, ...]] = {
    GUIDE_FIGURE: (
        "materials", "skeletons", "moods", "mechanism_views", "part_motions",
        "person_views", "person_poses", "person_slots", "person_body",
    ),
    GUIDE_BACKDROP: (),
}
#: Biến mà mẫu phải có: thiếu `{{materials}}` thì AI không biết tên vật liệu nào hợp lệ.
REQUIRED_GUIDE_VARIABLES: dict[str, tuple[str, ...]] = {GUIDE_FIGURE: ("materials",), GUIDE_BACKDROP: ()}
MAX_GUIDE_LENGTH = 40000
#: Biến lấy từ danh sách cùng tên trong `vocabulary.json` (sinh từ code TS của kit).
VOCABULARY_VARIABLES = {
    "moods": "MOODS", "mechanism_views": "MECHANISM_VIEWS", "part_motions": "PART_MOTIONS",
    "person_views": "PERSON_VIEWS", "person_poses": "PERSON_POSES", "person_slots": "PERSON_SLOTS",
}
#: Tên tiếng Việt của mỗi nhóm vật liệu trong `{{materials}}`, theo thứ tự của `GROUPS`.
MATERIAL_GROUP_TITLES = {
    "surface": "bề mặt",
    "metal": "kim loại",
    "transparent": "trong suốt",
    "living": "sinh vật",
    "material": "vật liệu",
    "nature": "tự nhiên",
    "light": "phát sáng",
}
_GUIDE_TITLES = {GUIDE_FIGURE: "Hướng dẫn bộ vẽ hình", GUIDE_BACKDROP: "Hướng dẫn bộ vẽ nền"}
_GUIDE_SEED_FILES = {GUIDE_FIGURE: "illustration_helpers_vi.txt", GUIDE_BACKDROP: "backdrop_helpers_vi.txt"}
#: Thụt đầu dòng của mỗi dòng trong danh sách nhiều dòng (`{{materials}}`, `{{skeletons}}`).
_LIST_INDENT = "  "


class DrawerGuideError(Exception):
    """Gốc của lỗi hướng dẫn bộ vẽ; thông báo hiển thị thẳng cho Creator."""


class InvalidDrawerGuideError(DrawerGuideError):
    """Mẫu hướng dẫn vi phạm một luật khi lưu (rỗng, quá dài, biến lạ, thiếu biến bắt buộc)."""


class DrawerGuideNotFoundError(DrawerGuideError):
    def __init__(self, kind: str) -> None:
        super().__init__(
            f"Không có hướng dẫn bộ vẽ \"{kind}\"; chỉ có: {', '.join(GUIDE_KINDS)}")


class DrawerGuideBuildError(DrawerGuideError):
    """Không sinh được một biến của hướng dẫn (bảng vật liệu, bộ xương hay danh sách giá trị hỏng)."""


@dataclass(frozen=True)
class DrawerGuide:
    """Một hàng của `drawer_guides`: mẫu Creator đang dùng và bản gốc của hệ thống."""

    kind: str
    template_text: str
    system_text: str
    updated_at: str = ""

    @property
    def is_default(self) -> bool:
        return self.template_text == self.system_text

    def to_json(self) -> dict:
        return {
            "kind": self.kind, "template_text": self.template_text, "system_text": self.system_text,
            "is_default": self.is_default, "variables": list(GUIDE_VARIABLES[self.kind]),
        }


def guide_kind_for(kind: IllustrationKind) -> str:
    """Hướng dẫn mà bộ vẽ của một loại hình dùng."""
    return GUIDE_BACKDROP if kind == IllustrationKind.BACKDROP else GUIDE_FIGURE


def validate_guide_kind(kind: str) -> str:
    if kind not in GUIDE_KINDS:
        raise DrawerGuideNotFoundError(kind)
    return kind


def system_guide_texts() -> dict[str, str]:
    """Bản gốc của mỗi hướng dẫn, đọc từ file seed cạnh code; mỗi lần khởi động nạp vào `system_text`."""
    return {
        kind: (_HELPERS_DIR / name).read_text(encoding="utf-8").strip()
        for kind, name in _GUIDE_SEED_FILES.items()
    }


def _variables(names: Sequence[str]) -> str:
    """Tên biến viết như trong mẫu: `{{a}}, {{b}}`."""
    return ", ".join("{{" + name + "}}" for name in names)


def _allowed_text(kind: str) -> str:
    allowed = GUIDE_VARIABLES[kind]
    return _variables(allowed) if allowed else "không có biến nào"


def check_guide_variables(kind: str, template: str) -> None:
    """Báo lỗi khi mẫu có biến không thuộc loại của nó hoặc thiếu biến bắt buộc."""
    title = _GUIDE_TITLES[kind]
    unknown = sorted(placeholders(template) - set(GUIDE_VARIABLES[kind]))
    if unknown:
        raise InvalidDrawerGuideError(
            f"{title} có biến lạ: {_variables(unknown)}. "
            f"Biến cho phép: {_allowed_text(kind)}")
    missing = [v for v in REQUIRED_GUIDE_VARIABLES[kind] if v not in placeholders(template)]
    if missing:
        raise InvalidDrawerGuideError(
            f"{title} phải có {_variables(missing)} để AI biết các giá trị hợp lệ")


def validate_guide_template(kind: str, raw: Any) -> str:
    """Mẫu mà Creator lưu: chuỗi không rỗng, tối đa `MAX_GUIDE_LENGTH` ký tự, đúng biến của loại."""
    if not isinstance(raw, str) or not raw.strip():
        raise InvalidDrawerGuideError("template_text phải là chuỗi không rỗng")
    if len(raw) > MAX_GUIDE_LENGTH:
        raise InvalidDrawerGuideError(f"template_text dài quá {MAX_GUIDE_LENGTH} ký tự")
    check_guide_variables(kind, raw)
    return raw


def materials_text(materials: Sequence[Material]) -> str:
    """`{{materials}}`: mỗi nhóm một dòng `<tên nhóm>: name (ai_description), …`.

    Nhóm theo thứ tự của `GROUPS`, trong nhóm theo thứ tự của `materials` (vị trí hiển thị); nhóm rỗng
    không in. Bảng rỗng hay vật liệu thuộc nhóm không có tên tiếng Việt là lỗi.
    """
    if not materials:
        raise DrawerGuideBuildError("Bảng vật liệu trống: không có tên vật liệu nào để đưa vào hướng dẫn")
    by_group: dict[str, list[str]] = {group: [] for group in GROUPS}
    for material in materials:
        group = material.profile.group
        if group not in by_group or group not in MATERIAL_GROUP_TITLES:
            raise DrawerGuideBuildError(
                f"Vật liệu \"{material.name}\" thuộc nhóm lạ \"{group}\"; nhóm hợp lệ: {', '.join(GROUPS)}")
        by_group[group].append(f"{material.name} ({material.profile.ai_description})")
    return "\n".join(
        f"{_LIST_INDENT}{MATERIAL_GROUP_TITLES[group]}: {', '.join(items)}"
        for group, items in by_group.items() if items)


def skeletons_text(skeletons: Mapping[str, Mapping[str, str | None]]) -> str:
    """`{{skeletons}}`: mỗi bộ xương một khối, tên bộ rồi cây xương thụt lề: gốc ghi "(gốc)", mỗi xương
    con thụt sâu hơn cha một bậc và đứng ngay dưới cha, anh em theo thứ tự trong file. Cây thụt lề cho
    model thấy xương nào đặt trực tiếp trong xương nào khi lồng <Bone>. Bộ xương rỗng, không có đúng một
    gốc, hay có cha không thuộc bộ là lỗi."""
    if not isinstance(skeletons, Mapping) or not skeletons:
        raise DrawerGuideBuildError("Danh sách bộ xương trống hoặc sai dạng")
    lines = []
    for name, bones in skeletons.items():
        if not isinstance(bones, Mapping) or not bones:
            raise DrawerGuideBuildError(f"Bộ xương \"{name}\" không có xương nào")
        roots = [bone for bone, parent in bones.items() if parent is None]
        if len(roots) != 1:
            raise DrawerGuideBuildError(
                f"Bộ xương \"{name}\" phải có đúng một xương gốc, đang có {len(roots)}")
        children: dict[str, list[str]] = {bone: [] for bone in bones}
        for bone, parent in bones.items():
            if parent is not None and parent not in bones:
                raise DrawerGuideBuildError(
                    f"Xương \"{bone}\" của bộ xương \"{name}\" gắn vào \"{parent}\" không có trong bộ")
            if parent is not None:
                children[parent].append(bone)
        lines.append(f"{_LIST_INDENT}{name}:")
        stack = [(roots[0], 2)]
        while stack:
            bone, depth = stack.pop()
            lines.append(f"{_LIST_INDENT * depth}{bone}" + (" (gốc)" if bone == roots[0] else ""))
            stack.extend((child, depth + 1) for child in reversed(children[bone]))
    return "\n".join(lines)


def vocabulary_text(vocabulary: Mapping[str, Sequence[str]], variable: str) -> str:
    """Biến lấy từ một danh sách của `vocabulary.json`: các giá trị nối bằng `, `."""
    key = VOCABULARY_VARIABLES[variable]
    values = vocabulary.get(key)
    if not values:
        raise DrawerGuideBuildError(
            f"vocabulary.json không có danh sách {key} cho {_variables([variable])}")
    return ", ".join(values)


def person_body_text(body: Mapping[str, Any]) -> str:
    """`{{person_body}}`: số đo thân người của `<Person>` từ `person-body.json`, mỗi dòng một nhóm số đo
    rồi mỗi góc một dòng khớp, số lấy nguyên từ file. Đường viền torso, pants, collar không in (AI đọc
    từ `b`). File thiếu trường là lỗi."""
    try:
        lengths, radii, head = body["lengths"], body["radii"], body["head"]
        views = body["views"]
        bones = ("upperArm", "foreArm", "thigh", "shin")
        lines = [
            _LIST_INDENT + "độ dài xương: " + ", ".join(f"{b} {_num(lengths[b])}" for b in bones)
            + "; bán kính đầu trên → đầu dưới: "
            + ", ".join(f"{b} {_num(radii[b][0])} → {_num(radii[b][1])}" for b in bones)
            + f"; đầu rx {_num(head['rx'])} ry {_num(head['ry'])}"
            + f"; sàn y {_num(body['sole'])}, đỉnh tóc y {_num(body['top'])}"]
        for view, data in views.items():
            joints = ", ".join(
                f"{name} [{_num(x)}, {_num(y)}]" for name, (x, y) in data["joints"].items())
            lines.append(f"{_LIST_INDENT}{view}: {joints}")
    except (KeyError, TypeError, ValueError, AttributeError) as exc:
        raise DrawerGuideBuildError(f"person-body.json thiếu hay sai số đo thân người: {exc!r}") from exc
    return "\n".join(lines)


def _num(value: float) -> str:
    """Số viết gọn: số nguyên không có phần thập phân."""
    return str(int(value)) if float(value).is_integer() else str(value)


def assemble_guide(kind: str, template: str, values: Mapping[str, str]) -> str:
    """Mẫu hướng dẫn đã điền biến; biến lạ hay biến chưa có giá trị là lỗi, không để trống."""
    check_guide_variables(kind, template)
    missing = sorted(placeholders(template) - set(values))
    if missing:
        raise DrawerGuideBuildError(
            f"Chưa sinh được biến {_variables(missing)} của {_GUIDE_TITLES[kind].lower()}")
    return fill(template, dict(values)).strip()


def style_values(style: dict) -> dict[str, str]:
    """Giá trị các biến phong cách, lấy nguyên chữ của phong cách tham chiếu (trường trống thì rỗng)."""
    out = {"style_name": str(style.get("name") or ""), "style_summary": str(style.get("summary") or "")}
    for group in ("drawing", "layout"):
        fields = style.get(group) or {}
        keys = (
            ("medium", "shape", "outline", "fill", "shading", "light", "depth", "perspective", "texture")
            if group == "drawing" else ("structure", "layering", "persistent_elements"))
        for key in keys:
            out[f"{group}_{key}"] = str(fields.get(key) or "").strip()
    return out


def placeholders(template: str) -> set[str]:
    return set(_PLACEHOLDER_RE.findall(template))


def fill(template: str, values: dict[str, str]) -> str:
    """Thay mỗi `{{biến}}` của template bằng giá trị của nó; chữ khác (kể cả `{{color, ground}}` của
    code) giữ nguyên."""
    return _PLACEHOLDER_RE.sub(lambda m: values[m.group(1)], template)


@dataclass(frozen=True)
class SystemPrompt:
    role: str
    name: str
    template_text: str


def load_system_prompts(directory: Path) -> tuple[list[SystemPrompt], list[str]]:
    """Đọc prompt hệ thống từ `<directory>/<role>.txt`. Trả các prompt có file và các role chưa có file."""
    found: list[SystemPrompt] = []
    missing: list[str] = []
    for role, name in SYSTEM_PROMPT_NAMES.items():
        path = directory / f"{role}.txt"
        if path.is_file():
            found.append(SystemPrompt(role=role, name=name, template_text=path.read_text(encoding="utf-8")))
        else:
            missing.append(role)
    return found, missing
