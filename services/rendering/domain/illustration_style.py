"""Bộ kiểm tra style cho hình của thư viện minh hoạ.

Luật đầy đủ là văn bản luật vẽ hình của ngôn ngữ hình đang ghim (authoring-service);
mã [S..], [B..], [R..], [M..], [T..] ở đây là mã luật trong văn bản đó; [P1], [G1] là luật
riêng của hình tài sản dự án, theo yêu cầu dựng của tài sản. Vi phạm làm
hỏng lối vẽ chung (chữ, ảnh, bộ lọc tự viết, ngẫu nhiên theo đồng hồ, thiếu xương
của rig) là LỖI và chặn lưu; phần còn lại là CẢNH BÁO — Creator quyết định. Màu
không bị kiểm tra: màu đến từ bảng màu của video.

Bộ lọc `fe*` và `<filter>` do kit lo (vật liệu, bóng, hạt, quầng sáng), hình không
tự viết. Số hình con và số gradient tự viết giới hạn theo MỨC CHI TIẾT của hình: kỹ
(`rich`), vừa (`medium`), giản lược (`silhouette`). Hình của tài sản dự án còn phải có
một `<Part>` cho mỗi bộ phận cử động [P1] và, khi cần nhiều góc nhìn, prop `angle` xử lý
đủ các góc [G1] (See ADR-0057), khi có nhiều trạng thái thì prop `state` xử lý đủ các trạng thái [G2]
và khi loại chi tiết đòi bộ phận cử động thì có ít nhất một `<Part>` [P2]. Ô chữ cố định của tài sản là
`<Part>` bắt buộc như bộ phận cử động; `<text>` nằm trong `<Part>` của một ô chữ không bị cảnh báo S1.

Giá trị của prop kit nằm ngoài danh sách (vật liệu, mood, dáng, bộ xương...) là lỗi [V1] của
domain.vocabulary_rules, chạy cùng các luật này.

Kiểm tra trên mã nguồn TSX, không trên ảnh: rẻ, tất định, và chỉ được đúng dòng.
"""

from __future__ import annotations

import re
from dataclasses import dataclass

from domain.asset_types import asset_type
from domain.vocabulary_rules import KitValues, check_values

#: Thẻ trái luật S1 chỉ cảnh báo: Creator xem hình rồi tự quyết duyệt hay vẽ lại.
WARN_TAGS = {"pattern": "S1", "image": "S1", "text": "S1", "foreignObject": "S1"}
GRADIENT_TAGS = {"linearGradient", "radialGradient"}
ID_TAGS = GRADIENT_TAGS | {"clipPath", "mask"}
FORBIDDEN_CALLS = {"Math.random(": "S22", "Date.now(": "S22", "setTimeout(": "S22", "setInterval(": "S22"}

TAG_RE = re.compile(r"<([A-Za-z][\w.]*)\b([^<>]*?)/?>", re.S)
RAW_SHAPES = {"rect", "circle", "ellipse", "path", "polygon"}

RICH, MEDIUM, SILHOUETTE = "rich", "medium", "silhouette"
DETAILS = (RICH, MEDIUM, SILHOUETTE)
#: Mức chi tiết -> (số hình con tối thiểu, tối đa) trước khi cảnh báo S4.
SHAPE_RANGE = {RICH: (80, 400), MEDIUM: (20, 80), SILHOUETTE: (3, 15)}
#: Mức chi tiết -> số gradient tự viết tối đa trước khi báo lỗi.
MAX_GRADIENTS = {RICH: 8, MEDIUM: 4, SILHOUETTE: 0}
#: Từ số khối thô này trở lên mà không có <Shape> nào thì cảnh báo M1.
RAW_SHAPES_WITHOUT_MATERIAL = 3


@dataclass(frozen=True)
class StyleFinding:
    rule: str
    message: str
    line: int | None = None

    def text(self) -> str:
        return f"[{self.rule}] {self.message}"


def _line(code: str, index: int) -> int:
    return code.count("\n", 0, index) + 1


def _attr(attrs: str, name: str) -> str | None:
    m = re.search(rf"\b{name}\s*=\s*(\{{[^}}]*\}}|\"[^\"]*\"|'[^']*')", attrs)
    return m.group(1).strip("{}\"'").strip() if m else None


BACKDROP = "backdrop"


def check_style(
    code: str, kind: str = "figure", detail: str = MEDIUM, values: KitValues | None = None,
    parts: tuple[str, ...] = (), views: tuple[str, ...] = (), states: tuple[str, ...] = (),
    type_id: str = "", slots: tuple[str, ...] = (),
) -> tuple[list[StyleFinding], list[StyleFinding]]:
    """(lỗi, cảnh báo) của một hình (`kind` "figure") hay một nền ("backdrop").

    `detail` là mức chi tiết khi vẽ (rich, medium, silhouette). `values` là các giá trị hợp lệ của kit
    (vật liệu, danh sách đóng, bộ xương); có thì kiểm giá trị của prop (V1) và rig thiếu xương (R1).
    `parts` là tên các bộ phận cử động, `views` các góc nhìn, `states` mã các trạng thái và `type_id` loại
    chi tiết của tài sản dự án; hình thư viện vẽ độc lập để rỗng cả bốn. `slots` là tên các ô chữ cố định
    (đã nằm trong `parts`): `<text>` bên trong `<Part name>` của một ô là chữ được phép, không cảnh báo S1.

    Nền theo luật B..: vẽ kín khung theo `useLayerBox()`/`useVideoConfig()`
    thay vì bọc trong Figure, nhận prop `layer`, không có mặt người."""
    if detail not in DETAILS:
        raise ValueError(f"mức chi tiết {detail!r} không hợp lệ ({', '.join(DETAILS)})")
    errors: list[StyleFinding] = []
    warnings: list[StyleFinding] = []

    raw_shapes = 0
    gradients = 0
    slot_spans = _part_spans(code, slots) if slots else []
    for m in TAG_RE.finditer(code):
        tag, attrs = m.group(1), m.group(2)
        line = _line(code, m.start())
        if tag == "text" and any(start < m.start() < end for start, end in slot_spans):
            continue
        if tag in WARN_TAGS:
            msg = f"không nên dùng <{tag}> — hình không có hoạ tiết, chữ hay ảnh"
            warnings.append(StyleFinding(WARN_TAGS[tag], msg, line))
            continue
        if tag == "filter" or (tag.startswith("fe") and tag[2:3].isupper()):
            msg = f"không tự viết <{tag}> — bóng, hạt, quầng sáng do kit tính qua <Shape material>"
            errors.append(StyleFinding("S1", msg, line))
            continue
        if tag in GRADIENT_TAGS:
            gradients += 1
        if tag in ID_TAGS and re.search(r"\bid\s*=\s*['\"]", attrs):
            msg = f"<{tag}> có id viết cứng — dùng id={{useSvgId('...')}} để hai bản của hình không trùng id"
            warnings.append(StyleFinding("S25", msg, line))
        if tag not in RAW_SHAPES:
            continue
        raw_shapes += 1
        fill, stroke = _attr(attrs, "fill"), _attr(attrs, "stroke")
        if stroke and fill and fill != "none":
            warnings.append(StyleFinding("S2", f"<{tag}> vừa tô màu vừa có viền — khối không có viền", line))
        if stroke and _attr(attrs, "strokeLinecap") is None and tag == "path":
            warnings.append(StyleFinding("S3", "nét thiếu strokeLinecap=\"round\"", line))

    for call, rule in FORBIDDEN_CALLS.items():
        idx = code.find(call)
        if idx >= 0:
            msg = f"không dùng {call.rstrip('(')} — chuyển động phải theo frame"
            errors.append(StyleFinding(rule, msg, _line(code, idx)))
    for bad in ("@keyframes", "animation:", "transition:"):
        idx = code.find(bad)
        if idx >= 0:
            msg = f"không dùng CSS '{bad.rstrip(':')}' — chuyển động phải theo frame"
            errors.append(StyleFinding("S22", msg, _line(code, idx)))

    if kind == BACKDROP:
        errors += _backdrop_errors(code)
    elif "<Figure" not in code:
        errors.append(StyleFinding("S16",
            "hình phải bọc trong <Figure {...fig} size vw vh> để đặt theo x, y, size"))

    limit = MAX_GRADIENTS[detail]
    if gradients > limit:
        errors.append(StyleFinding(
            "S1",
            f"{gradients} gradient tự viết — mức chi tiết {detail} tối đa {limit}; ánh sáng do kit tính, "
            "tô màu phẳng"))

    shapes = raw_shapes + len(re.findall(r"<Shape\b", code))
    low, high = SHAPE_RANGE[detail]
    if kind != BACKDROP and not low <= shapes <= high:
        warnings.append(StyleFinding(
            "S4", f"{shapes} hình con — mức chi tiết {detail} nên có {low}–{high}"))

    black_fill = re.search(r"fill\s*=\s*['\"{]*['\"]#0{6}['\"]", code)
    if black_fill and not re.search(r"#000000['\"][^>]*opacity", code):
        warnings.append(StyleFinding("S11", "đen thuần làm mảng màu — dùng màu tối của vật hoặc bóng opacity thấp"))

    if kind != BACKDROP and "color" not in re.split(r"\)\s*\{", code, maxsplit=1)[0]:
        warnings.append(StyleFinding("S12", "màu chính không đổi được qua prop color"))
    if "useCurrentFrame" in code and "still" not in code:
        warnings.append(StyleFinding("S20", "chuyển động không tắt được bằng prop still"))

    if kind != BACKDROP:
        warnings += _material_warnings(code, raw_shapes)
        if detail == RICH and not re.search(r"<(Part|Bone|Rig|Mechanism)\b", code):
            warnings.append(StyleFinding(
                "T1", "hình vẽ kỹ nên chia bộ phận: <Part> trong <Mechanism>, hoặc <Bone> trong <Rig>"))
        errors += _part_errors(code, parts)
        errors += _angle_errors(code, views)
        errors += _state_errors(code, states)
        errors += _type_errors(code, type_id)
        if values is not None:
            errors += _rig_errors(code, values.skeletons)
    if values is not None:
        errors += [StyleFinding(f.rule, f.message, f.line) for f in check_values(code, values)]
    return errors, warnings


PART_RE = re.compile(r"<Part\b([^<>]*?)/?>", re.S)
PART_NAME_RE = re.compile(r"\bname\s*=\s*(?:\"([^\"]+)\"|'([^']+)'|\{\s*['\"`]([^'\"`]+)['\"`]\s*\})")


PART_OPEN_CLOSE_RE = re.compile(r"<Part\b([^<>]*?)(/?)>|</Part\s*>", re.S)


def _part_spans(code: str, names: tuple[str, ...]) -> list[tuple[int, int]]:
    """Khoảng (đầu, cuối) trong code của mỗi `<Part>…</Part>` có `name` thuộc `names`, kể cả Part lồng."""
    spans: list[tuple[int, int]] = []
    stack: list[tuple[str, int]] = []
    for m in PART_OPEN_CLOSE_RE.finditer(code):
        if m.group(0).startswith("</"):
            if stack:
                name, start = stack.pop()
                if name in names:
                    spans.append((start, m.end()))
            continue
        if m.group(2):
            continue  # <Part … /> không có con
        found = PART_NAME_RE.search(m.group(1))
        stack.append((next(g for g in found.groups() if g) if found else "", m.start()))
    return spans


def _part_errors(code: str, parts: tuple[str, ...]) -> list[StyleFinding]:
    """P1: mỗi bộ phận cử động của tài sản là một <Part name> riêng.

    Ít <Part> hơn số bộ phận là lỗi. Khi mọi <Part> ghi tên bằng chữ cố định thì bộ phận không có
    <Part> nào cùng tên cũng là lỗi; tên tính lúc chạy (biến, map) không đọc được nên chỉ đếm."""
    if not parts:
        return []
    found = [PART_NAME_RE.search(m.group(1)) for m in PART_RE.finditer(code)]
    names = {next(g for g in m.groups() if g) for m in found if m}
    missing = [p for p in parts if p not in names]
    if len(found) < len(parts):
        return [StyleFinding(
            "P1",
            f"có {len(found)} <Part>, cần ít nhất {len(parts)} — mỗi bộ phận cử động là một <Part name> "
            f"riêng trong <Mechanism>; thiếu: {', '.join(missing or parts)}")]
    if all(found) and missing:
        return [StyleFinding(
            "P1", f"thiếu <Part> cho bộ phận cử động: {', '.join(missing)} — name phải chép đúng từng ký tự")]
    return []


def _angle_errors(code: str, views: tuple[str, ...]) -> list[StyleFinding]:
    """G1: tài sản cần nhiều góc nhìn thì component nhận prop angle và có một nhánh cho từng góc.

    Nhánh được nhận ra qua giá trị góc viết thành chuỗi trong code ("front", 'side'…)."""
    if len(views) < 2:
        return []
    start = max(code.find("export function"), 0)
    head = code[:start] + re.split(r"\)\s*\{", code[start:], maxsplit=1)[0]
    if not re.search(r"\bangle\b", head):
        return [StyleFinding(
            "G1",
            f"hình cần {len(views)} góc nhìn ({', '.join(views)}) — component phải nhận prop angle và vẽ "
            "một nhánh cho từng góc")]
    missing = [v for v in views if not re.search(rf"['\"`]{v}['\"`]", code)]
    if missing:
        return [StyleFinding(
            "G1", f"prop angle chưa xử lý góc: {', '.join(missing)} — vẽ một nhánh riêng cho từng góc")]
    return []


def _state_errors(code: str, states: tuple[str, ...]) -> list[StyleFinding]:
    """G2: tài sản có nhiều trạng thái thì component nhận prop state và có một nhánh cho từng trạng thái.

    Nhánh được nhận ra qua mã trạng thái viết thành chuỗi trong code ("open", 'closed'…); lỗi nêu từng
    mã còn thiếu."""
    if len(states) < 2:
        return []
    start = max(code.find("export function"), 0)
    head = code[:start] + re.split(r"\)\s*\{", code[start:], maxsplit=1)[0]
    if not re.search(r"\bstate\b", head):
        return [StyleFinding(
            "G2",
            f"hình cần {len(states)} trạng thái ({', '.join(states)}) — component phải nhận prop state và "
            "vẽ một nhánh cho từng trạng thái")]
    missing = [s for s in states if not re.search(rf"['\"`]{re.escape(s)}['\"`]", code)]
    if missing:
        return [StyleFinding(
            "G2", f"prop state chưa xử lý trạng thái: {', '.join(missing)} — vẽ một nhánh riêng cho từng "
                  "trạng thái")]
    return []


def _type_errors(code: str, type_id: str) -> list[StyleFinding]:
    """P2: loại chi tiết đòi bộ phận cử động thì hình phải có ít nhất một <Part>."""
    found = asset_type(type_id)
    if found is None or not found.needs_articulation or PART_RE.search(code):
        return []
    return [StyleFinding(
        "P2", f"loại {found.type_id} cần bộ phận cử động — hình phải có <Part name> trong <Mechanism>")]


def _material_warnings(code: str, raw_shapes: int) -> list[StyleFinding]:
    if raw_shapes >= RAW_SHAPES_WITHOUT_MATERIAL and "<Shape" not in code:
        return [StyleFinding("M1", "khối lớn nên là <Shape material=...> để kit tính ánh sáng, bóng và viền sáng")]
    return []


RIG_RE = re.compile(r"<Rig\b([^<>]*?)>", re.S)
BONE_RE = re.compile(r"<Bone\b[^<>]*?\bname\s*=\s*(?:\"([^\"]+)\"|'([^']+)'|\{\s*['\"]([^'\"]+)['\"]\s*\})", re.S)


def _rig_errors(code: str, skeletons: dict[str, dict[str, str | None]]) -> list[StyleFinding]:
    """R1: một <Rig> phải khai báo đủ xương của bộ xương nó chọn.

    Bộ xương không có trong bảng là lỗi giá trị [V1] (domain.vocabulary_rules), không lặp lại ở đây."""
    errors: list[StyleFinding] = []
    for m in RIG_RE.finditer(code):
        skeleton = _attr(m.group(1), "skeleton")
        line = _line(code, m.start())
        if skeleton is None:
            errors.append(StyleFinding("R1", "<Rig> thiếu prop skeleton", line))
            continue
        if skeleton not in skeletons:
            continue
        declared = {a or b or c for a, b, c in BONE_RE.findall(code)}
        missing = [bone for bone in skeletons[skeleton] if bone not in declared]
        if missing:
            errors.append(StyleFinding("R1", f"rig {skeleton} thiếu xương: {', '.join(missing)}", line))
    return errors


def _backdrop_errors(code: str) -> list[StyleFinding]:
    """Luật chặn lưu riêng của một nền."""
    errors: list[StyleFinding] = []
    head = re.split(r"\)\s*\{", code, maxsplit=1)[0]
    if not re.search(r"\blayer\b", head):
        errors.append(StyleFinding(
            "B1", "nền phải nhận prop layer ('sky' | 'far' | 'mid' | 'near') và vẽ đúng lớp đó"))
    if "useLayerBox" not in code and "useVideoConfig" not in code:
        errors.append(StyleFinding(
            "B2",
            "nền phải vẽ kín khung theo useLayerBox() hoặc useVideoConfig(), không theo kích thước cố định"))
    for face in ("<Eyes", "<Mouth", "<Brows"):
        idx = code.find(face)
        if idx >= 0:
            errors.append(StyleFinding("B5", "nền là nơi chốn, không có mặt người", _line(code, idx)))
            break
    return errors
