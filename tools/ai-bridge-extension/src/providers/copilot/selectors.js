/**
 * The four CSS selectors the adapter needs on Copilot's page (copilot.com). The input is the page's Lexical editor, the Send and Copy buttons are found by their accessible name or test id, and each answer is a markdown reply block.
 * Each is looked up on the whole page, and the Creator can override any of
 * them on the extension's settings page.
 */
(function (root) {
  const kit = root.AiBridgeSelectorKit || (typeof require === "function" ? require("../../adapter/selector-kit.js") : null);

  const FIELDS = [
    { key: "input", label: "Ô chat", hint: "CSS selector của ô nhập tin nhắn", value: "[role=\"textbox\"][data-lexical-editor=\"true\"][contenteditable=\"true\"]" },
    { key: "sendButton", label: "Nút gửi", hint: "CSS selector của nút gửi; để trống thì gửi bằng Enter", value: "button[aria-label=\"Send\"]" },
    { key: "answer", label: "Câu trả lời", hint: "CSS selector của mỗi câu trả lời; câu cuối cùng trên trang là câu đang chờ", value: "[data-testid=\"markdown-reply\"]" },
    { key: "copyButton", label: "Nút Copy", hint: "CSS selector của nút Copy; dùng nút khớp đầu tiên nằm trong hoặc sau câu trả lời mới; để trống thì chờ chữ đứng yên rồi đọc từ trang", value: "button[data-testid=\"CopyButtonTestId\"]" },
  ];

  const api = kit.make("copilotSelectors", FIELDS);
  root.AiBridgeSelectors = root.AiBridgeSelectors || {};
  root.AiBridgeSelectors.copilot = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : self);
