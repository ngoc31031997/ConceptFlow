from app.jsonreply import first_json_object


def test_raw_newline_inside_a_string_is_read():
    obj, why = first_json_object('```json\n{"a": "dòng một\ndòng hai\tcó tab", "b": [1]}\n```')
    assert why == ""
    assert obj == {"a": "dòng một\ndòng hai\tcó tab", "b": [1]}


def test_text_after_the_object_is_ignored_and_a_broken_object_still_fails():
    assert first_json_object('{"a": 1} ghi chú }')[0] == {"a": 1}
    obj, why = first_json_object('{"a": ')
    assert obj is None and why


def test_an_object_copied_as_markdown_paragraphs_is_read():
    copied = (
        "{\\\n"
        '&#x20; "central_question": "Chuyện gì xảy ra khi rơi vào hố đen?",\\\n'
        '&#x20; "curiosity_points": [\\\n'
        '&#x20;   "Thời gian có chậm lại không?",\\\n'
        '&#x20;   "Có quay đầu được không?"\\\n'
        "&#x20; ],\\\n"
        r'&#x20; "scope": "Đã thiết lập\_ không suy đoán &amp; không \*giả thuyết\*."' + "\\\n"
        "}"
    )
    obj, why = first_json_object(copied)
    assert why == "", f"copied markdown reply was not read: {why}"
    assert obj == {
        "central_question": "Chuyện gì xảy ra khi rơi vào hố đen?",
        "curiosity_points": ["Thời gian có chậm lại không?", "Có quay đầu được không?"],
        "scope": "Đã thiết lập_ không suy đoán & không *giả thuyết*.",
    }


def test_a_reply_that_reads_as_it_is_keeps_its_escapes_and_entities():
    obj, why = first_json_object(r'{"path": "C:\\_tmp", "note": "&#x20;\\*x", "q": "say \"hi\""}')
    assert why == ""
    assert obj == {"path": "C:\\_tmp", "note": "&#x20;\\*x", "q": 'say "hi"'}


def test_an_escaped_backslash_is_not_read_as_a_markdown_escape():
    # The reply's text is {"a": "x\\_y",\ then a newline, then "b": 1}.
    obj, why = first_json_object('{"a": "x\\\\_y",\\\n"b": 1}')
    assert why == "", f"reply with an escaped backslash was not read: {why}"
    assert obj == {"a": "x\\_y", "b": 1}


def test_a_broken_object_reports_the_reason_of_the_reply_as_it_is():
    obj, why = first_json_object('{\\\n&#x20; "a": ')
    assert obj is None
    assert "line 1 column 2" in why, f"reason should describe the reply as it was sent: {why}"


def test_an_object_written_with_guillemets_for_quotes_is_read():
    reply = (
        "```\n{\n"
        "  «style_name»: «Vũ trụ khoa học – Cinematic»,\n"
        "  «tone»: [\n    «Kỳ bí nhưng không kinh dị»,\n    «Tò mò»\n  ],\n"
        "  «refs_used»: [],\n"
        "  «examples»: [\n    {\n      «do»: «Vẽ đồng hồ «riêng» vẫn chạy.»,\n"
        "      «dont»: «Vẽ người rơi đứng yên.»\n    }\n  ]\n}\n```"
    )
    obj, why = first_json_object(reply)
    assert why == "", f"guillemet-quoted reply was not read: {why}"
    assert obj == {
        "style_name": "Vũ trụ khoa học – Cinematic",
        "tone": ["Kỳ bí nhưng không kinh dị", "Tò mò"],
        "refs_used": [],
        "examples": [{"do": "Vẽ đồng hồ «riêng» vẫn chạy.", "dont": "Vẽ người rơi đứng yên."}],
    }


def test_guillemets_inside_a_reply_that_reads_as_it_is_stay():
    obj, why = first_json_object('{"a": "nói «x», [y]: z", "b": ["«p»"]}')
    assert why == ""
    assert obj == {"a": "nói «x», [y]: z", "b": ["«p»"]}


def test_a_guillemet_reply_that_still_cannot_be_read_reports_the_reason_of_the_reply_as_it_is():
    obj, why = first_json_object("{\n  «a»: «x»,\n  «b»: \n}")
    assert obj is None
    assert "line 2 column 3" in why, f"reason should describe the reply as it was sent: {why}"


def test_a_comma_left_before_a_closing_brace_or_bracket_is_dropped():
    reply = (
        "```\n{\n"
        '  "item": {\n'
        '    "pacing": {\n'
        '      "tempo": "medium",\n'
        '      "description": "Mở đầu chậm, rồi nhanh dần.",\n'
        "    },\n"
        '    "motif_refs": [\n      "MOTIF-02",\n      "MOTIF-05",\n    ],\n'
        "  }\n}\n```"
    )
    obj, why = first_json_object(reply)
    assert why == "", f"reply with commas before closing brackets was not read: {why}"
    assert obj == {
        "item": {
            "pacing": {"tempo": "medium", "description": "Mở đầu chậm, rồi nhanh dần."},
            "motif_refs": ["MOTIF-02", "MOTIF-05"],
        }
    }


def test_a_comma_before_a_bracket_inside_the_text_stays():
    obj, why = first_json_object('{"a": "x, }, ], \\", ]", "b": [1,],}')
    assert why == ""
    assert obj == {"a": 'x, }, ], ", ]', "b": [1]}


def test_a_reply_with_a_trailing_comma_that_still_cannot_be_read_reports_the_reason_of_the_reply_as_it_is():
    obj, why = first_json_object('{\n  "a": "x",\n  "b": ,\n}')
    assert obj is None
    assert "line 3 column 8" in why, f"reason should describe the reply as it was sent: {why}"
