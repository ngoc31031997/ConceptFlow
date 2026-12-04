"""Bộ loại tài sản của bước Storyboard: nhóm, loại, loại bộ vẽ (`kind`) và yêu cầu mặc định của từng loại.

Mỗi tài sản có một `type`; `group` và `kind` suy ra từ `type`. Yêu cầu mặc định nói loại đó cần bộ phận cử
động (`needs_articulation`), cần trạng thái (`needs_states`) và gợi ý các lớp tách (`layer_hints`).
"""

from __future__ import annotations

from dataclasses import dataclass

#: Mã `kind` của bộ vẽ; trùng với hằng cùng tên ở domain/project_asset.py.
_CHARACTER, _PROP, _GRAPHIC, _BACKDROP = "character", "prop", "graphic", "backdrop"


@dataclass(frozen=True)
class AssetGroup:
    """Một nhóm loại tài sản, dùng để gom loại khi Creator chọn."""

    group_id: str
    label: str

    def to_json(self) -> dict:
        return {"group_id": self.group_id, "label": self.label}


@dataclass(frozen=True)
class AssetType:
    """Một loại tài sản cùng yêu cầu mặc định.

    `needs_articulation`: loại này phải khai bộ phận cử động trước khi vẽ. `needs_states`: loại này nên có
    trạng thái. `layer_hints`: gợi ý ngắn về các lớp hay điểm neo cần tách."""

    type_id: str
    group_id: str
    kind: str
    label: str
    needs_articulation: bool
    needs_states: bool
    layer_hints: str

    def to_json(self) -> dict:
        return {
            "type_id": self.type_id, "group_id": self.group_id, "kind": self.kind, "label": self.label,
            "needs_articulation": self.needs_articulation, "needs_states": self.needs_states,
            "layer_hints": self.layer_hints,
        }


GROUPS = (
    AssetGroup("character", "Nhân vật"),
    AssetGroup("prop", "Đạo cụ"),
    AssetGroup("setting", "Bối cảnh"),
    AssetGroup("nature_science", "Tự nhiên & khoa học"),
    AssetGroup("concept", "Khái niệm"),
    AssetGroup("infographic", "Đồ hoạ thông tin"),
    AssetGroup("interface", "Giao diện"),
    AssetGroup("guidance", "Dẫn hướng"),
    AssetGroup("effect", "Hiệu ứng"),
)

# (type_id, group_id, kind, label, needs_articulation, needs_states, layer_hints)
_ROWS = (
    ("human", "character", _CHARACTER, "Người", True, True,
     "xương (đầu, thân, tay, chân), biểu cảm, góc nhìn"),
    ("creature", "character", _CHARACTER, "Động vật, sinh vật", True, True, "xương theo cơ thể loài"),
    ("mascot", "character", _CHARACTER, "Nhân vật hoá", True, True, "thân, mặt và biểu cảm, 1–2 chi"),
    ("hand", "character", _CHARACTER, "Bàn tay", True, True, "các ngón, điểm cầm, tư thế cho mỗi thao tác"),
    ("device", "prop", _PROP, "Máy, thiết bị", True, True,
     "bộ phận chạy (bánh răng, nắp, cửa ra), trạng thái bật/tắt/chạy"),
    ("component", "prop", _PROP, "Bộ phận gắn vào tài sản khác", False, True,
     "điểm gắn vào tài sản cha, trạng thái riêng"),
    ("tool", "prop", _PROP, "Dụng cụ cầm tay", False, False, "điểm cầm, đầu tác động"),
    ("everyday_object", "prop", _PROP, "Vật thường ngày", False, True,
     "trạng thái theo vật (mặt xúc xắc, sấp/ngửa)"),
    ("container", "prop", _PROP, "Vật chứa", False, False, "lớp nội dung bên trong (mức đầy), nắp"),
    ("vehicle", "prop", _PROP, "Phương tiện", True, False, "bánh hay động cơ, hướng di chuyển"),
    ("metaphor_object", "prop", _PROP, "Vật ẩn dụ", False, True,
     "trạng thái mang nghĩa (cắm/rút, khoá/mở/nứt)"),
    ("backdrop", "setting", _BACKDROP, "Phông nền", False, False, "các lớp sâu (xa, giữa, gần)"),
    ("set_piece", "setting", _PROP, "Vật dựng trong cảnh", False, False,
     "mặt đặt đồ (điểm neo cho vật khác)"),
    ("foreground_overlay", "setting", _GRAPHIC, "Lớp phủ phía trước", False, False, "vị trí mép, độ trong"),
    ("celestial_body", "nature_science", _PROP, "Thiên thể", False, False,
     "tâm quay, đĩa hay vành, quỹ đạo"),
    ("particle", "nature_science", _PROP, "Hạt, nguyên tử, phân tử", False, True,
     "tâm, trạng thái (kích thích, va chạm)"),
    ("organism", "nature_science", _PROP, "Tế bào, vi sinh vật, cơ quan", False, False,
     "màng hay thân, bộ phận trong"),
    ("phenomenon", "nature_science", _GRAPHIC, "Hiện tượng", False, False, "hướng lan, biên độ, nhịp"),
    ("concept_symbol", "concept", _GRAPHIC, "Biểu tượng khái niệm", False, True,
     "trạng thái mang nghĩa (nguyên vẹn/nứt, thu nhỏ)"),
    ("comparison_pair", "concept", _GRAPHIC, "Cặp so sánh", False, False, "hai nửa tách lớp, vạch chia"),
    ("chart", "infographic", _GRAPHIC, "Biểu đồ", False, True,
     "từng cột hay đường là một lớp, trạng thái theo giá trị"),
    ("flowchart", "infographic", _GRAPHIC, "Sơ đồ khối", False, False, "từng ô là một lớp, thứ tự hiện"),
    ("gauge", "infographic", _GRAPHIC, "Thang đo", True, False, "kim hay mức là lớp chạy, các mốc giá trị"),
    ("data_strip", "infographic", _GRAPHIC, "Băng số, dãy ô dữ liệu", False, True,
     "từng ô là một lớp, trạng thái từng ô"),
    ("formula", "infographic", _GRAPHIC, "Công thức", False, False, "từng vế là một lớp, thứ tự hiện"),
    ("timeline", "infographic", _GRAPHIC, "Trục thời gian", False, False, "trục, các mốc"),
    ("map", "infographic", _GRAPHIC, "Bản đồ, sơ đồ không gian", False, False, "vùng, điểm"),
    ("table", "infographic", _GRAPHIC, "Bảng dữ liệu", False, False, "từng hàng là một lớp"),
    ("screen_ui", "interface", _GRAPHIC, "Màn hình, giao diện phần mềm", False, False,
     "vùng nội dung thay được"),
    ("control", "interface", _PROP, "Núm, nút, công tắc", True, True, "phần chạy và điểm xoay, các nấc"),
    ("icon", "interface", _GRAPHIC, "Biểu tượng nhỏ", False, False, "ít trạng thái"),
    ("result_badge", "interface", _GRAPHIC, "Ô kết quả, nhãn trạng thái", False, True,
     "trạng thái theo giá trị"),
    ("arrow", "guidance", _GRAPHIC, "Mũi tên", False, False, "điểm đầu, điểm cuối, đường vẽ dần"),
    ("connector_line", "guidance", _GRAPHIC, "Đường nối, đường dóng", False, False,
     "hai đầu neo vào tài sản khác"),
    ("highlight", "guidance", _GRAPHIC, "Khoanh, gạch chân, vùng sáng", False, False, "khung bao, vẽ dần"),
    ("impact_fx", "effect", _GRAPHIC, "Vết nứt, va chạm, vỡ", False, False, "điểm khởi, vẽ dần"),
    ("signal_fx", "effect", _GRAPHIC, "Tín hiệu, nhiễu, sóng đo", False, True, "hình đổi mỗi lần đo"),
    ("particle_fx", "effect", _GRAPHIC, "Bụi, tia, đám hạt", False, False, "số hạt, hướng bay"),
    ("light_fx", "effect", _GRAPHIC, "Ánh sáng, phát quang", False, False, "cường độ, vùng sáng"),
)

TYPES = tuple(AssetType(*row) for row in _ROWS)
TYPES_BY_ID = {t.type_id: t for t in TYPES}
GROUP_IDS = tuple(g.group_id for g in GROUPS)


def asset_type(type_id: str) -> AssetType | None:
    """Loại có mã `type_id`, hoặc None khi mã không thuộc bộ loại."""
    return TYPES_BY_ID.get(type_id)


def catalog_json() -> dict:
    """Bộ nhóm và loại cho `GET /v1/asset-types`."""
    return {"groups": [g.to_json() for g in GROUPS], "types": [t.to_json() for t in TYPES]}
