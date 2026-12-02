"""Vật liệu của `<Shape material="…">`: hồ sơ, luật kiểm tra và bộ vật liệu hệ thống.

Một hồ sơ không mang hiệu ứng vẽ riêng: nó chọn kênh có sẵn của kit (`kit.specular[kênh]`,
`kit.texture[kênh]`) và hệ số nhân, nên lược đồ kit không đổi. See ADR-0056.
"""

from __future__ import annotations

import math
import re
from dataclasses import asdict, dataclass
from typing import Any

#: Tên vật liệu: khoá bất biến mà code hình viết trong `material="…"`.
NAME_PATTERN = re.compile(r"^[a-z]{2,24}$")
MAX_LABEL_LENGTH = 60
MAX_AI_DESCRIPTION_LENGTH = 400

#: Nhóm hiển thị, theo thứ tự in trong hướng dẫn cho AI.
GROUPS = ("surface", "metal", "transparent", "living", "material", "nature", "light")
#: Kênh `kit.specular` mà một vật liệu mượn; `none` = không có đốm sáng.
SPECULAR_CHANNELS = ("none", "glossy", "metal", "glass")
#: Kênh `kit.texture` mà một vật liệu mượn; `none` = không có vân.
TEXTURE_CHANNELS = ("none", "fur", "fabric", "wood", "stone", "organic", "leaf")

SCALE_MIN, SCALE_MAX = 0.0, 2.0
SOFTNESS_MIN, SOFTNESS_MAX = 0.0, 1.0
GRAIN_FREQUENCY_MIN, GRAIN_FREQUENCY_MAX = 0.005, 2.0

#: Tần số vân của vật liệu không có vân. Bộ vẽ chỉ tạo vân khi có kênh texture, nên giá trị này
#: không ảnh hưởng tới hình; nó bằng tần số mặc định mà bộ vẽ dùng cho tên không có tần số riêng.
UNUSED_GRAIN_FREQUENCY = 0.3


class MaterialError(Exception):
    """Gốc của mọi lỗi nghiệp vụ của vật liệu; thông báo hiển thị thẳng cho Creator."""


class InvalidMaterialError(MaterialError):
    """Thân yêu cầu vi phạm một luật kiểm tra của hồ sơ."""


class MaterialNotFoundError(MaterialError):
    def __init__(self) -> None:
        super().__init__("Không có vật liệu này")


class MaterialNameTakenError(MaterialError):
    def __init__(self) -> None:
        super().__init__("Tên vật liệu đã có")


class SystemMaterialError(MaterialError):
    """Vật liệu hệ thống không xoá được, chỉ khôi phục."""

    def __init__(self) -> None:
        super().__init__("Vật liệu hệ thống không xoá được; chỉ sửa hoặc khôi phục mặc định")


class NotSystemMaterialError(MaterialError):
    """Chỉ vật liệu hệ thống có hồ sơ gốc để khôi phục."""

    def __init__(self) -> None:
        super().__init__("Chỉ vật liệu hệ thống mới khôi phục được về mặc định")


@dataclass(frozen=True)
class MaterialUse:
    """Một hình (`illustrations`) hoặc tài sản (`project_assets`) có code dùng vật liệu."""

    id: str
    name: str

    def to_json(self) -> dict:
        return {"id": self.id, "name": self.name}


class MaterialInUseError(MaterialError):
    """Còn code dùng vật liệu nên không xoá được; `used_by` liệt kê nơi dùng."""

    def __init__(self, used_by: list[MaterialUse]) -> None:
        super().__init__(
            "Vật liệu đang được dùng trong code của hình hoặc tài sản; sửa các chỗ đó trước khi xoá")
        self.used_by = used_by


@dataclass(frozen=True)
class MaterialProfile:
    """Mọi thứ của một vật liệu mà Creator sửa được và nút khôi phục đặt lại (trừ tên và vị trí)."""

    label: str
    group: str
    ai_description: str
    specular_channel: str = "none"
    specular_scale: float = 0.0
    texture_channel: str = "none"
    texture_scale: float = 0.0
    grain_frequency: float = UNUSED_GRAIN_FREQUENCY
    thin: bool = False
    emissive: bool = False
    #: 0 = mép sắc như mọi vật đặc; > 0 = mép nhoè, hình trong hơn, viền sáng và bóng lõi yếu đi theo tỉ lệ
    #: (khói, mây, sương).
    softness: float = 0.0

    def to_json(self) -> dict:
        return asdict(self)


@dataclass(frozen=True)
class Material:
    """Một hàng của bảng `materials`; `system_profile` chỉ có ở vật liệu hệ thống và không ra API."""

    name: str
    profile: MaterialProfile
    position: int = 0
    is_system: bool = False
    system_profile: MaterialProfile | None = None
    created_at: str = ""
    updated_at: str = ""

    @property
    def is_modified(self) -> bool:
        """Vật liệu hệ thống có hồ sơ khác hồ sơ gốc."""
        return self.is_system and self.system_profile is not None and self.profile != self.system_profile

    def to_json(self) -> dict:
        return {
            "name": self.name, **self.profile.to_json(), "position": self.position,
            "is_system": self.is_system, "is_modified": self.is_modified,
            "created_at": self.created_at, "updated_at": self.updated_at,
        }


def validate_name(name: Any) -> str:
    """Tên hợp lệ, hoặc `InvalidMaterialError`."""
    if not isinstance(name, str) or not NAME_PATTERN.match(name):
        raise InvalidMaterialError("Tên vật liệu phải là 2–24 chữ thường a-z, không dấu, không khoảng trắng")
    return name


def _text(raw: dict, key: str, what: str, max_length: int) -> str:
    value = raw.get(key)
    if not isinstance(value, str) or not value.strip():
        raise InvalidMaterialError(f"{what} không được để trống")
    if len(value) > max_length:
        raise InvalidMaterialError(f"{what} dài quá {max_length} ký tự")
    return value


def _choice(raw: dict, key: str, allowed: tuple[str, ...]) -> str:
    value = raw.get(key)
    if value not in allowed:
        raise InvalidMaterialError(f"`{key}` phải là một trong: {', '.join(allowed)}")
    return value


def _number(raw: dict, key: str, low: float, high: float) -> float:
    value = raw.get(key)
    # bool là int trong Python; `true` không phải một con số.
    if isinstance(value, bool) or not isinstance(value, int | float) or not math.isfinite(value):
        raise InvalidMaterialError(f"`{key}` phải là một số từ {low:g} đến {high:g}")
    if not low <= value <= high:
        raise InvalidMaterialError(f"`{key}` phải là một số từ {low:g} đến {high:g}")
    return float(value)


def _flag(raw: dict, key: str) -> bool:
    value = raw.get(key)
    if not isinstance(value, bool):
        raise InvalidMaterialError(f"`{key}` phải là true hoặc false")
    return value


def _optional_number(raw: dict, key: str, low: float, high: float, default: float) -> float:
    """Như `_number`, nhưng trường vắng mặt thì lấy `default`."""
    if key not in raw:
        return default
    return _number(raw, key, low, high)


def parse_profile(raw: dict) -> MaterialProfile:
    """Hồ sơ từ thân yêu cầu, hoặc `InvalidMaterialError` nêu trường sai.

    Mọi trường bắt buộc, trừ `softness`: thiếu thì là 0 (mép sắc).
    """
    return MaterialProfile(
        label=_text(raw, "label", "Tên hiển thị", MAX_LABEL_LENGTH),
        group=_choice(raw, "group", GROUPS),
        ai_description=_text(raw, "ai_description", "Mô tả cho AI", MAX_AI_DESCRIPTION_LENGTH),
        specular_channel=_choice(raw, "specular_channel", SPECULAR_CHANNELS),
        specular_scale=_number(raw, "specular_scale", SCALE_MIN, SCALE_MAX),
        texture_channel=_choice(raw, "texture_channel", TEXTURE_CHANNELS),
        texture_scale=_number(raw, "texture_scale", SCALE_MIN, SCALE_MAX),
        grain_frequency=_number(raw, "grain_frequency", GRAIN_FREQUENCY_MIN, GRAIN_FREQUENCY_MAX),
        thin=_flag(raw, "thin"),
        emissive=_flag(raw, "emissive"),
        softness=_optional_number(raw, "softness", SOFTNESS_MIN, SOFTNESS_MAX, 0.0),
    )


def parse_position(raw: dict) -> int | None:
    """`position` của thân yêu cầu; `None` khi bỏ trống, `InvalidMaterialError` khi không là số nguyên ≥ 0."""
    value = raw.get("position")
    if value is None:
        return None
    if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        raise InvalidMaterialError("`position` phải là số nguyên ≥ 0")
    return value


def profile_from_json(raw: dict) -> MaterialProfile:
    """Hồ sơ đọc lại từ cột `system_profile` (đã kiểm khi ghi).

    Hồ sơ gốc lưu trước khi có `softness` không mang trường này; nó được đọc là 0, đúng giá trị mà cột
    `softness` của hàng đó nhận khi bảng thêm cột, nên hàng Creator chưa sửa vẫn được nhận ra là chưa sửa.
    """
    return MaterialProfile(
        label=raw["label"], group=raw["group"], ai_description=raw["ai_description"],
        specular_channel=raw["specular_channel"], specular_scale=float(raw["specular_scale"]),
        texture_channel=raw["texture_channel"], texture_scale=float(raw["texture_scale"]),
        grain_frequency=float(raw["grain_frequency"]), thin=bool(raw["thin"]), emissive=bool(raw["emissive"]),
        softness=float(raw.get("softness", 0.0)))


def seeded_profile(
    current: MaterialProfile, stored_system: MaterialProfile | None, shipped_system: MaterialProfile,
) -> MaterialProfile:
    """Hồ sơ của một vật liệu hệ thống đã có sau khi nạp bộ hệ thống của bản đang chạy.

    Hàng Creator chưa sửa (hồ sơ bằng hồ sơ gốc đã lưu) theo hồ sơ gốc mới; hàng đã sửa giữ nguyên.
    """
    if stored_system is not None and current == stored_system:
        return shipped_system
    return current


def _profile(group: str, label: str, ai_description: str, **look: Any) -> MaterialProfile:
    return MaterialProfile(label=label, group=group, ai_description=ai_description, **look)


#: 32 vật liệu hệ thống theo thứ tự hiển thị; vị trí của mỗi vật liệu là chỉ số trong bảng này.
#: 13 vật liệu đầu tiên của bộ vẽ (matte, glossy, metal, glass, skin, fur, fabric, wood, stone, organic,
#: leaf, liquid, emissive) tái hiện đúng cách vẽ cũ: specular hệ số 1 cho glossy/metal/glass, vân hệ số 1
#: với tần số riêng cho fur/fabric/wood/stone/organic/leaf, viền mỏng cho skin/leaf/organic.
_SYSTEM_MATERIALS: tuple[tuple[str, MaterialProfile], ...] = (
    ("matte", _profile("surface", "Mờ", "mờ")),
    ("glossy", _profile("surface", "Bóng", "bóng", specular_channel="glossy", specular_scale=1.0)),
    ("plastic", _profile("surface", "Nhựa", "nhựa", specular_channel="glossy", specular_scale=0.7)),
    ("rubber", _profile("surface", "Cao su", "cao su", specular_channel="glossy", specular_scale=0.2)),
    ("ceramic", _profile("surface", "Sứ, gốm men", "sứ, gốm men", specular_channel="glossy",
                         specular_scale=0.9)),
    ("metal", _profile("metal", "Kim loại", "vàng, đồng, thép, bạc đều là metal, phân biệt bằng color",
                       specular_channel="metal", specular_scale=1.0)),
    ("glass", _profile("transparent", "Kính", "kính", specular_channel="glass", specular_scale=1.0)),
    ("ice", _profile("transparent", "Băng", "băng", specular_channel="glass", specular_scale=1.0, thin=True)),
    ("crystal", _profile("transparent", "Pha lê, đá quý", "pha lê, đá quý", specular_channel="glass",
                         specular_scale=1.5)),
    ("liquid", _profile("transparent", "Chất lỏng", "nước, chất lỏng")),
    ("skin", _profile("living", "Da", "da người, da vật", thin=True)),
    ("fur", _profile("living", "Lông thú", "lông thú", texture_channel="fur", texture_scale=1.0,
                     grain_frequency=0.7)),
    ("feather", _profile("living", "Lông vũ", "lông vũ", texture_channel="fur", texture_scale=0.6,
                         grain_frequency=0.5, thin=True)),
    ("scales", _profile("living", "Vảy", "vảy", specular_channel="glossy", specular_scale=0.3,
                        texture_channel="leaf", texture_scale=0.8, grain_frequency=0.6)),
    ("bone", _profile("living", "Xương, ngà, vỏ ốc", "xương, ngà, vỏ ốc", texture_channel="organic",
                      texture_scale=0.3, grain_frequency=0.18, thin=True)),
    ("organic", _profile("living", "Thịt, mô, quả", "thịt, mô, quả", texture_channel="organic",
                         texture_scale=1.0, grain_frequency=0.18, thin=True)),
    ("leaf", _profile("living", "Lá", "lá, cánh hoa", texture_channel="leaf", texture_scale=1.0,
                      grain_frequency=0.3, thin=True)),
    ("fabric", _profile("material", "Vải", "vải", texture_channel="fabric", texture_scale=1.0,
                        grain_frequency=0.9)),
    ("leather", _profile("material", "Da thuộc", "da thuộc", specular_channel="glossy", specular_scale=0.25,
                         texture_channel="organic", texture_scale=0.35, grain_frequency=0.45)),
    ("paper", _profile("material", "Giấy", "giấy, sách, bản đồ", texture_channel="fabric", texture_scale=0.5,
                       grain_frequency=1.4, thin=True)),
    ("cardboard", _profile("material", "Bìa các-tông", "bìa các-tông", texture_channel="fabric",
                           texture_scale=1.3, grain_frequency=0.5)),
    ("wood", _profile("material", "Gỗ", "gỗ", texture_channel="wood", texture_scale=1.0,
                      grain_frequency=0.04)),
    ("stone", _profile("material", "Đá", "đá", texture_channel="stone", texture_scale=1.0,
                       grain_frequency=0.25)),
    ("clay", _profile("material", "Đất nung", "đất nung, gốm mộc", texture_channel="stone", texture_scale=0.6,
                      grain_frequency=0.5)),
    ("concrete", _profile("material", "Bê tông", "bê tông", texture_channel="stone", texture_scale=0.8,
                          grain_frequency=0.35)),
    ("brick", _profile("material", "Gạch", "gạch", texture_channel="stone", texture_scale=1.0,
                       grain_frequency=0.15)),
    ("sand", _profile("nature", "Cát", "cát", texture_channel="stone", texture_scale=1.3,
                      grain_frequency=1.2)),
    ("soil", _profile("nature", "Đất", "đất", texture_channel="organic", texture_scale=0.9,
                      grain_frequency=0.12)),
    ("snow", _profile("nature", "Tuyết", "tuyết", texture_channel="stone", texture_scale=0.2,
                      grain_frequency=0.8, thin=True)),
    ("smoke", _profile("nature", "Khói, mây, sương", "khói, mây, sương", thin=True, softness=0.8)),
    ("emissive", _profile("light", "Phát sáng", "đèn, màn hình, mặt trời", emissive=True)),
    ("fire", _profile("light", "Lửa", "lửa, than hồng", emissive=True)),
)


def system_materials() -> list[Material]:
    """Bộ vật liệu hệ thống mà mỗi lần khởi động nạp vào bảng, kèm hồ sơ gốc."""
    return [
        Material(name=name, profile=profile, position=position, is_system=True, system_profile=profile)
        for position, (name, profile) in enumerate(_SYSTEM_MATERIALS)
    ]
