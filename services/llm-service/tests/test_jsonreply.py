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
