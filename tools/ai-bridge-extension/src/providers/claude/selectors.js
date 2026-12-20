/**
 * The three CSS selectors the adapter needs on Claude's chat page (claude.ai). The input is the page's ProseMirror editor; Send is found by its aria-label and Copy by the test id of the action bar under each answer. No answer selector is set: the newest Copy button on the page marks the answer, so the Copy selector must match only the button under Claude's answers, never one on the Creator's own message.
 * Each is looked up on the whole page, and the Creator can override any of
 * them on the extension's settings page.
 */
(function (root) {
  const kit = root.AiBridgeSelectorKit || (typeof require === "function" ? require("../../adapter/selector-kit.js") : null);

  const FIELDS = [
    { key: "input", label: "Ô chat", hint: "CSS selector của ô nhập tin nhắn", value: "div.ProseMirror[contenteditable=\"true\"]" },
    { key: "sendButton", label: "Nút gửi", hint: "CSS selector của nút gửi; để trống thì gửi bằng Enter", value: "button[aria-label=\"Send message\"]" },
    { key: "copyButton", label: "Nút Copy", hint: "CSS selector của nút Copy; nút khớp mới nhất trên trang là của câu trả lời", value: "button[data-testid=\"action-bar-copy\"]" },
  ];

  const api = kit.make("claudeSelectors", FIELDS);
  root.AiBridgeSelectors = root.AiBridgeSelectors || {};
  root.AiBridgeSelectors.claude = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : self);
