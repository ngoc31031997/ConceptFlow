/**
 * Claude (claude.ai) as the shared adapter core drives it, from the three
 * selectors in selectors.js plus the Creator's overrides. A run opens a new
 * chat at claude.ai/new. It does not touch Claude's model picker or its
 * extended thinking and search switches: the run uses whatever the Creator
 * has chosen in the page.
 */
(function (root) {
  const core = root.AiBridgeAdapterCore || (typeof require === "function" ? require("../../adapter/core.js") : null);
  const selectors = (root.AiBridgeSelectors && root.AiBridgeSelectors.claude) || require("./selectors.js");

  const def = { id: "claude", name: "Claude", selectors: selectors };

  root.AiBridgeProviderAdapters = root.AiBridgeProviderAdapters || {};
  root.AiBridgeProviderAdapters.claude = def;
  if (typeof module !== "undefined" && module.exports) module.exports = def;
  else core.start(def);
})(typeof globalThis !== "undefined" ? globalThis : self);
