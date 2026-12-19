"""Reading the JSON object a model was asked to write.

A model often wraps the object in a ```json fence or adds a note after it, and
a note can hold a stray `}`. The object is read from the first `{` and stops where
it closes, so whatever follows is ignored. A raw newline or tab inside a string,
which models write although JSON forbids it, is accepted as the text it is.

A reply taken from a chat site's Copy button can come back as markdown: an
object the model wrote as plain text instead of in a fence is rendered as
paragraphs, and the Copy button turns those back into markdown with a backslash
at the end of each line, `&#x20;` for the leading spaces and a backslash before
punctuation such as `_` or `*`. When the reply cannot be read as it is, it is read once more with
that markdown undone; a reply that reads as it is never changes.

A prompt that asks for « » instead of straight double quotes inside the text
can lead a model to write the JSON's own quotes as « » too. When the reply
still cannot be read, a « that opens a key or value (after `{`, `[`, `,` or
`:`) and a » that closes one (before `:`, `}`, `]`, or a `,` followed by the
next value) are read as `"`; a « » inside the text stays as it is.

A model also leaves a comma after the last member of an object or array
(`"b": "x",\n}`), which JSON forbids. When the reply still cannot be read, a
comma outside any string that is followed only by white space and then `}` or
`]` is dropped; a comma inside the text stays as it is.
"""

from __future__ import annotations

import json
import re

_DECODER = json.JSONDecoder(strict=False)
_NO_OBJECT = "không có khối JSON"

# A backslash pair first, so the backslash of an escaped `\\` is never read as a
# markdown escape; then a hard line break (`\` before a newline) and the
# punctuation markdown escapes. JSON's own escapes (`\"`, `\/`, `\n`, `\u`...)
# are not in the class and stay as they are.
_MARKDOWN_ESCAPE = re.compile(r"\\(\\|\r?\n|[!#()*+\-.<>\[\]_`{|}~])")
_SPACE_ENTITY = re.compile(r"&(?:#x0*20|#0*32|#x0*a0|#0*160|nbsp);", re.IGNORECASE)
_MARKUP_ENTITIES = {"&lt;": "<", "&gt;": ">", "&amp;": "&"}

_OPENING_GUILLEMET = re.compile(r"([{\[,:]\s*)«")
_CLOSING_GUILLEMET = re.compile(r"»(?=\s*(?:[:}\]]|,\s*(?:[«\"{\[\-0-9]|true\b|false\b|null\b)))")


def _keep_pair_or_unescape(match: re.Match[str]) -> str:
    escaped = match.group(1)
    return "\\\\" if escaped == "\\" else escaped


def _undo_copied_markdown(text: str) -> str:
    """`text` with the markdown escapes and the space and markup entities of a copied answer undone."""
    text = _MARKDOWN_ESCAPE.sub(_keep_pair_or_unescape, text)
    text = _SPACE_ENTITY.sub(" ", text)
    for entity, char in _MARKUP_ENTITIES.items():
        text = text.replace(entity, char)
    return text


def _guillemets_as_quotes(text: str) -> str:
    """`text` with the « » that stand where JSON's own double quotes belong turned into `"`."""
    text = _OPENING_GUILLEMET.sub(r'\1"', text)
    return _CLOSING_GUILLEMET.sub('"', text)


def _without_trailing_commas(text: str) -> str:
    """`text` with each comma outside a string that only white space separates from a `}` or `]` dropped."""
    kept: list[str] = []
    in_string = False
    escaped = False
    pending_comma = -1
    for char in text:
        if in_string:
            if escaped:
                escaped = False
            elif char == "\\":
                escaped = True
            elif char == '"':
                in_string = False
            kept.append(char)
            continue
        if pending_comma >= 0 and not char.isspace():
            if char in "}]":
                del kept[pending_comma]
            pending_comma = -1
        if char == '"':
            in_string = True
        elif char == ",":
            pending_comma = len(kept)
        kept.append(char)
    return "".join(kept)


def _decode_from_first_brace(text: str) -> tuple[dict | None, str]:
    start = text.find("{")
    if start < 0:
        return None, _NO_OBJECT
    try:
        value, _ = _DECODER.raw_decode(text, start)
    except json.JSONDecodeError as exc:
        return None, str(exc)
    return value, ""


def first_json_object(text: str) -> tuple[dict | None, str]:
    """(object, "") for the first JSON object in `text`, else (None, why it could not be read).

    The reply is read as it is first; only when that fails is it read again with the markdown of a
    copied answer undone, then with « » written as JSON quotes read as `"`, then with the commas
    left before a closing `}` or `]` dropped. The reason
    returned on failure is the one of the reply as it is.
    """
    value, problem = _decode_from_first_brace(text)
    if value is not None or problem == _NO_OBJECT:
        return value, problem
    tried = text
    for undo in (_undo_copied_markdown, _guillemets_as_quotes, _without_trailing_commas):
        changed = undo(tried)
        if changed == tried:
            continue
        tried = changed
        value, _ = _decode_from_first_brace(tried)
        if value is not None:
            return value, ""
    return None, problem


def repair_prompt(reply: str, problem: str) -> str:
    return (
        "Câu trả lời dưới đây đáng lẽ là một khối JSON nhưng không đọc được "
        f"({problem}). Viết lại đúng nội dung đó thành một khối JSON hợp lệ, "
        "giữ nguyên các khoá và giá trị, không thêm chữ nào ngoài khối JSON.\n\n"
        f"Câu trả lời:\n{reply}"
    )
