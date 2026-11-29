/**
 * The three CSS selectors the adapter needs on ChatGPT's page (chatgpt.com). The input is the page's ProseMirror editor; Send and Copy are buttons found by their aria-label, and no answer selector is set: the newest Copy button on the page marks the answer.
 * Each is looked up on the whole page, and the Creator can override any of
 * them on the extension's settings page.
 */
(function (root) {
  const kit = root.AiBridgeSelectorKit || (typeof require === "function" ? require("../../adapter/selector-kit.js") : null);

  const FIELDS = [
    { key: "input", label: "Ô chat", hint: "CSS selector của ô nhập tin nhắn", value: "div.ProseMirror[contenteditable=\"true\"]" },
    { key: "sendButton", label: "Nút gửi", hint: "CSS selector của nút gửi; để trống thì gửi bằng Enter", value: "button[type=\"submit\"][aria-label=\"Send\"]" },
    { key: "copyButton", label: "Nút Copy", hint: "CSS selector của nút Copy; nút khớp mới nhất trên trang là của câu trả lời", value: "button[aria-label=\"Copy\"]" },
  ];

  const api = kit.make("chatgptSelectors", FIELDS);
  root.AiBridgeSelectors = root.AiBridgeSelectors || {};
  root.AiBridgeSelectors.chatgpt = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : self);
