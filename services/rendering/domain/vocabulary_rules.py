"""Luật V1: prop của kit chỉ nhận giá trị có trong danh sách của nó, kiểm trước tsc.

Kit nhận nhiều prop có tập giá trị đóng (vật liệu, mood, dáng, bộ xương, view...). tsc chỉ báo
"Type '"run"' is not assignable to type 'PersonPose'" và không kể giá trị nào đúng; vật liệu là
chuỗi tự do với tsc vì bảng nằm trong database. Luật này đọc mã nguồn TSX (hình hay code shot), lấy
giá trị chữ viết thẳng của các prop trong `VALUE_PROPS` và báo lỗi tiếng Việt kèm số dòng và danh
sách giá trị hợp lệ. Giá trị động (biến, template string, lời gọi hàm) bị bỏ qua: tsc và lúc dựng lo.

Nguồn giá trị: `vocabulary.json` (sinh từ `vocabulary.ts`), `skeletons.json` và bảng `materials`.
Bảng prop dưới đây khớp kiểu prop của các component trong `remotion_project/src/conceptflow-mini/`;
component có kiểu riêng trùng tên prop (như `mood` của Germ) không nằm trong bảng nên không bị kiểm.
Thẻ được đọc trên mã nguồn thô, nên một thẻ nằm trong chú thích cũng bị kiểm.
"""

from __future__ import annotations

import re
from collections.abc import Iterator
from dataclasses import dataclass

RULE = "V1"

#: Nguồn giá trị không thuộc `vocabulary.json`.
MATERIALS = "materials"
SKELETONS = "skeletons"

#: (component, prop) -> nguồn giá trị: tên danh sách trong `vocabulary.json`, `MATERIALS` hoặc `SKELETONS`.
VALUE_PROPS: dict[tuple[str, str], str] = {
    ("Shape", "material"): MATERIALS,
    ("Rig", "skeleton"): SKELETONS,
    ("Rig", "mood"): "MOODS",
    ("Eyes", "mood"): "MOODS",
    ("Brows", "mood"): "MOODS",
    ("Mouth", "mood"): "MOODS",
    ("Person", "mood"): "MOODS",
    ("Tooth", "mood"): "MOODS",
    ("Person", "pose"): "PERSON_POSES",
    ("Person", "toPose"): "PERSON_POSES",
    ("Person", "age"): "PERSON_AGES",
    ("Person", "outfit"): "PERSON_OUTFITS",
    ("Person", "hairStyle"): "HAIR_STYLES",
    ("Person", "framing"): "PERSON_FRAMINGS",
    ("Person", "view"): "PERSON_VIEWS",
    ("Wear", "slot"): "PERSON_SLOTS",
    ("Wear", "view"): "PERSON_VIEWS",
    ("Wear", "side"): "PERSON_SIDES",
    ("Wear", "layer"): "WEAR_LAYERS",
    ("Mechanism", "view"): "MECHANISM_VIEWS",
    ("Airplane", "view"): "MECHANISM_VIEWS",
    ("Part", "motion"): "PART_MOTIONS",
    ("ReachingHand", "pose"): "HAND_POSES",
    ("ShaderLayer", "shader"): "SHADER_NAMES",
}

#: (component, prop) -> (khoá trong object literal của prop, tên danh sách): `<Rig cycle={{name: 'run'}}>`.
OBJECT_KEY_PROPS: dict[tuple[str, str], tuple[str, str]] = {
    ("Rig", "cycle"): ("name", "CYCLE_NAMES"),
    ("Person", "cycle"): ("name", "CYCLE_NAMES"),
}

#: Mọi nền của kit (`MeadowBackdrop`, `RoomBackdrop`...) nhận `layer` là một lớp chiều sâu.
BACKDROP_SUFFIX = "Backdrop"
BACKDROP_PROP = ("layer", "BACKDROP_LAYERS")

#: `<Bone name>` phải là xương của bộ xương mà `<Rig>` bao nó chọn.
RIG_TAG, BONE_TAG, BONE_PROP = "Rig", "Bone", "name"

#: Tên danh sách `vocabulary.json` mà luật này đọc.
REQUIRED_LISTS = sorted(
    {source for source in VALUE_PROPS.values() if source not in (MATERIALS, SKELETONS)}
    | {name for _, name in OBJECT_KEY_PROPS.values()} | {BACKDROP_PROP[1]}
)

_TAG_START_RE = re.compile(r"<(/?)([A-Z][\w.]*)")
_ATTR_NAME_RE = re.compile(r"[A-Za-z_$][\w$:-]*")
_QUOTES = "'\"`"
_OPENERS, _CLOSERS = "([{", ")]}"


@dataclass(frozen=True)
class KitValues:
    """Các giá trị hợp lệ mà luật V1 so với.

    `vocabulary`: tên danh sách -> giá trị (domain.kits.load_vocabulary). `skeletons`: bộ xương ->
    {xương: xương cha} (domain.kits.load_skeletons). `materials`: tên vật liệu trong bảng, theo thứ tự
    của bảng; None khi không đọc được bảng, lúc đó vật liệu không bị kiểm.
    """

    vocabulary: dict[str, list[str]]
    skeletons: dict[str, dict[str, str | None]]
    materials: list[str] | None


@dataclass(frozen=True)
class ValueFinding:
    """Một giá trị không có trong danh sách của prop; `line` đếm từ 1."""

    message: str
    line: int
    rule: str = RULE


@dataclass(frozen=True)
class JsxAttribute:
    """Một prop của một thẻ JSX: tên, phần giá trị thô (kèm dấu nháy hay ngoặc) và vị trí của nó."""

    name: str
    raw: str
    start: int


@dataclass(frozen=True)
class JsxTag:
    """Một thẻ JSX mở hay đóng của component (tên viết hoa) và các prop của nó."""

    name: str
    start: int
    closing: bool
    self_closing: bool
    attributes: tuple[JsxAttribute, ...]
    end: int = 0  # vị trí ngay sau `>` đóng thẻ; 0 khi code hết trước khi thẻ đóng


def _line(code: str, index: int) -> int:
    return code.count("\n", 0, index) + 1


def _skip_string(code: str, index: int) -> int:
    """Vị trí ngay sau chuỗi bắt đầu ở `index` (', " hay `); hết code thì trả len(code)."""
    quote = code[index]
    i = index + 1
    while i < len(code):
        ch = code[i]
        if ch == "\\":
            i += 2
            continue
        if ch == quote:
            return i + 1
        i += 1
    return len(code)


def _skip_balanced(code: str, index: int) -> int:
    """Vị trí ngay sau khối ngoặc mở ở `index`, bỏ qua ngoặc nằm trong chuỗi."""
    depth = 0
    i = index
    while i < len(code):
        ch = code[i]
        if ch in _QUOTES:
            i = _skip_string(code, i)
            continue
        if ch in _OPENERS:
            depth += 1
        elif ch in _CLOSERS:
            depth -= 1
            if depth == 0:
                return i + 1
        i += 1
    return len(code)


def _read_tag(code: str, match: re.Match) -> JsxTag:
    """Đọc các prop của thẻ bắt đầu ở `match` tới `>` đóng thẻ (bỏ qua `>` trong chuỗi và ngoặc)."""
    closing, name = match.group(1) == "/", match.group(2)
    attributes: list[JsxAttribute] = []
    i = match.end()
    while i < len(code):
        ch = code[i]
        if ch.isspace():
            i += 1
        elif ch == ">":
            return JsxTag(name, match.start(), closing, False, tuple(attributes), i + 1)
        elif code.startswith("/>", i):
            return JsxTag(name, match.start(), closing, True, tuple(attributes), i + 2)
        elif ch == "{":
            i = _skip_balanced(code, i)  # {...spread}
        else:
            attr = _ATTR_NAME_RE.match(code, i)
            if attr is None:
                i += 1
                continue
            i = attr.end()
            while i < len(code) and code[i].isspace():
                i += 1
            if i >= len(code) or code[i] != "=":
                continue  # prop boolean
            i += 1
            while i < len(code) and code[i].isspace():
                i += 1
            if i >= len(code):
                break
            if code[i] in "'\"":
                end = _skip_string(code, i)
            elif code[i] == "{":
                end = _skip_balanced(code, i)
            else:
                end = i + 1
            attributes.append(JsxAttribute(attr.group(0), code[i:end], i))
            i = end
    return JsxTag(name, match.start(), closing, False, tuple(attributes))


def jsx_tags(code: str) -> Iterator[JsxTag]:
    """Các thẻ JSX của component (tên viết hoa) theo thứ tự trong `code`."""
    for match in _TAG_START_RE.finditer(code):
        yield _read_tag(code, match)


def _top_level_ternary(expr: str) -> tuple[int, int] | None:
    """Vị trí `?` và `:` của toán tử ba ngôi ngoài cùng trong `expr`, hoặc None."""
    depth = 0
    question = None
    nested = 0
    i = 0
    while i < len(expr):
        ch = expr[i]
        if ch in _QUOTES:
            i = _skip_string(expr, i)
            continue
        if ch in _OPENERS:
            depth += 1
        elif ch in _CLOSERS:
            depth -= 1
        elif depth == 0 and ch == "?":
            if expr.startswith("??", i) or expr.startswith("?.", i):
                i += 2
                continue
            if question is None:
                question = i
            else:
                nested += 1
        elif depth == 0 and ch == ":" and question is not None:
            if nested == 0:
                return question, i
            nested -= 1
        i += 1
    return None


def _expression_literals(expr: str, offset: int) -> list[tuple[str, int]]:
    """Chuỗi chữ của một biểu thức: một chuỗi '...'/"..." đứng một mình, hay cả hai nhánh của `a ? b : c`.

    `offset` là vị trí của `expr` trong code; mỗi kết quả là (giá trị, vị trí trong code).
    """
    stripped = expr.strip()
    start = offset + (len(expr) - len(expr.lstrip()))
    if not stripped:
        return []
    if stripped[0] in "'\"" and _skip_string(stripped, 0) == len(stripped):
        return [(stripped[1:-1], start)]
    if stripped[0] == "(" and _skip_balanced(stripped, 0) == len(stripped):
        return _expression_literals(stripped[1:-1], start + 1)
    ternary = _top_level_ternary(stripped)
    if ternary is None:
        return []
    question, colon = ternary
    return (_expression_literals(stripped[question + 1:colon], start + question + 1)
            + _expression_literals(stripped[colon + 1:], start + colon + 1))


def attribute_literals(attribute: JsxAttribute) -> list[tuple[str, int]]:
    """Giá trị chữ của một prop: `p="x"`, `p='x'`, `p={'x'}`, `p={"x"}`, nhánh chuỗi của `p={c ? 'x' : 'y'}`.

    Mỗi kết quả là (giá trị, vị trí trong code). Giá trị động trả rỗng.
    """
    raw = attribute.raw
    if raw[:1] in "'\"":
        return [(raw[1:-1], attribute.start)]
    if raw[:1] == "{" and raw.endswith("}"):
        return _expression_literals(raw[1:-1], attribute.start + 1)
    return []


def _object_key_literals(attribute: JsxAttribute, key: str) -> list[tuple[str, int]]:
    """Giá trị chữ của khoá `key` trong object literal của prop (`cycle={{name: 'run'}}`)."""
    found = []
    for m in re.finditer(rf"(?<![\w.$]){re.escape(key)}\s*:\s*(['\"])([^'\"\n]*)\1", attribute.raw):
        found.append((m.group(2), attribute.start + m.start(1)))
    return found


def literal_values(code: str, prop: str) -> list[tuple[str, int]]:
    """Giá trị chữ của prop `prop` ở mọi thẻ component trong `code`, kèm số dòng."""
    return [
        (value, _line(code, index))
        for tag in jsx_tags(code) if not tag.closing
        for attribute in tag.attributes if attribute.name == prop
        for value, index in attribute_literals(attribute)
    ]


def _unknown(
    component: str, prop: str, value: str, valid: list[str], line: int, where: str = "",
) -> ValueFinding:
    return ValueFinding(f'<{component}> {prop} "{value}" không có{where} (có: {", ".join(valid)})', line)


def require_vocabulary(vocabulary: dict[str, list[str]]) -> None:
    """Ném ValueError khi `vocabulary` thiếu một danh sách mà luật này đọc (lỗi đóng gói)."""
    _require(vocabulary, REQUIRED_LISTS)


def _require(vocabulary: dict[str, list[str]], names: list[str]) -> None:
    missing = [name for name in names if name not in vocabulary]
    if missing:
        raise ValueError(
            f"vocabulary.json thiếu danh sách {', '.join(missing)}. "
            "Chạy `npm run vocabulary` trong remotion_project.")


def _list(vocabulary: dict[str, list[str]], name: str) -> list[str]:
    _require(vocabulary, [name])
    return vocabulary[name]


def _source_values(source: str, values: KitValues) -> list[str] | None:
    if source == MATERIALS:
        return values.materials
    if source == SKELETONS:
        return list(values.skeletons)
    return _list(values.vocabulary, source)


def _tag_rules(tag: JsxTag, values: KitValues, code: str) -> Iterator[ValueFinding]:
    for attribute in tag.attributes:
        key = (tag.name, attribute.name)
        if key in VALUE_PROPS:
            valid = _source_values(VALUE_PROPS[key], values)
            literals = attribute_literals(attribute)
        elif key in OBJECT_KEY_PROPS:
            object_key, source = OBJECT_KEY_PROPS[key]
            valid = _list(values.vocabulary, source)
            literals = _object_key_literals(attribute, object_key)
        elif tag.name.endswith(BACKDROP_SUFFIX) and attribute.name == BACKDROP_PROP[0]:
            valid = _list(values.vocabulary, BACKDROP_PROP[1])
            literals = attribute_literals(attribute)
        else:
            continue
        if valid is None:
            continue
        for value, index in literals:
            if value not in valid and "${" not in value:  # `${…}` là mẫu trong chuỗi, không phải giá trị
                yield _unknown(tag.name, attribute.name, value, valid, _line(code, index))


def _bone_rules(tag: JsxTag, skeleton: str | None, values: KitValues, code: str) -> Iterator[ValueFinding]:
    """`<Bone name>` so với bộ xương của `<Rig>` gần nhất bao nó; không rõ bộ xương thì bỏ qua."""
    if skeleton is None or skeleton not in values.skeletons:
        return
    bones = list(values.skeletons[skeleton])
    for attribute in tag.attributes:
        if attribute.name != BONE_PROP:
            continue
        for value, index in attribute_literals(attribute):
            if value not in bones:
                where = f" trong bộ xương {skeleton}"
                yield _unknown(BONE_TAG, BONE_PROP, value, bones, _line(code, index), where)


def _rig_skeleton(tag: JsxTag) -> str | None:
    """Bộ xương viết thẳng của một `<Rig>`; nhiều giá trị (ba ngôi) hay giá trị động thì None."""
    for attribute in tag.attributes:
        if attribute.name == "skeleton":
            literals = attribute_literals(attribute)
            return literals[0][0] if len(literals) == 1 else None
    return None


def check_values(code: str, values: KitValues) -> list[ValueFinding]:
    """Mọi giá trị chữ không có trong danh sách của prop, theo thứ tự trong `code`.

    Ném ValueError khi `values.vocabulary` thiếu một danh sách mà bảng prop cần (lỗi cấu hình).
    """
    findings: list[ValueFinding] = []
    rigs: list[str | None] = []
    for tag in jsx_tags(code):
        if tag.closing:
            if tag.name == RIG_TAG and rigs:
                rigs.pop()
            continue
        findings += _tag_rules(tag, values, code)
        if tag.name == BONE_TAG and rigs:
            findings += _bone_rules(tag, rigs[-1], values, code)
        if tag.name == RIG_TAG and not tag.self_closing:
            rigs.append(_rig_skeleton(tag))
    return findings


def uses_material(code: str, name: str) -> bool:
    """Code có prop `material` nhận chữ `name` (viết thẳng, trong ngoặc, hay ở một nhánh ba ngôi)."""
    return any(value == name for value, _ in literal_values(code, "material"))
