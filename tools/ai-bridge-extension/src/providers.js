/**
 * The outside AI sites the extension can drive: where a new chat opens and
 * which hosts its adapter runs on. Loaded as a plain script so content
 * scripts, the service worker, the popup, the settings page and node tests
 * read the same table. The default provider (the one an item without its own
 * choice runs on) is kept in chrome.storage.local under DEFAULT_KEY.
 */
(function (root) {
  /** chrome.storage.local key holding the Creator's default provider id. */
  const DEFAULT_KEY = "defaultProvider";

  const LIST = [
    { id: "deepseek", name: "DeepSeek", url: "https://chat.deepseek.com/", host: "chat.deepseek.com", match: "https://chat.deepseek.com/*", hasModes: true },
    { id: "gemini", name: "Gemini", url: "https://gemini.google.com/app", host: "gemini.google.com", match: "https://gemini.google.com/*", hasModes: false },
    { id: "grok", name: "Grok", url: "https://grok.com/", host: "grok.com", match: "https://grok.com/*", hasModes: false },
    { id: "copilot", name: "Copilot", url: "https://copilot.com/", host: "copilot.com", match: "https://copilot.com/*", hasModes: false },
    { id: "kimi", name: "Kimi", url: "https://www.kimi.com/", host: "www.kimi.com", match: "https://www.kimi.com/*", hasModes: false },
    { id: "qwen", name: "Qwen", url: "https://chat.qwen.ai/", host: "chat.qwen.ai", match: "https://chat.qwen.ai/*", hasModes: false },
    { id: "chatgpt", name: "ChatGPT", url: "https://chatgpt.com/", host: "chatgpt.com", match: "https://chatgpt.com/*", hasModes: false },
    { id: "claude", name: "Claude", url: "https://claude.ai/new", host: "claude.ai", match: "https://claude.ai/*", hasModes: false },
  ];

  /** chrome.storage.local key holding true when runs open their tab in the background instead of bringing it to the front. */
  const BACKGROUND_KEY = "backgroundTab";

  /** chrome.storage.local key holding true when a finished run is applied on the page without the Creator pressing "Áp dụng". */
  const AUTO_APPLY_KEY = "autoApply";

  /** chrome.storage.local key holding the Creator's own homepage per provider id ({ id: url }). */
  const HOME_KEY = "providerHomes";

  /** Used when nothing valid is stored. */
  const FALLBACK_ID = "deepseek";

  const IDS = LIST.map(function (p) {
    return p.id;
  });

  function isId(id) {
    return typeof id === "string" && IDS.indexOf(id) >= 0;
  }

  /** The provider with this id, or null. */
  function find(id) {
    return (
      LIST.find(function (p) {
        return p.id === id;
      }) || null
    );
  }

  /** The id to use as default: the stored one when it is a known provider, else the fallback. */
  function readDefault(stored) {
    return isId(stored) ? stored : FALLBACK_ID;
  }

  /** Display name of a provider id; an unknown id is returned as is. */
  function nameOf(id) {
    const p = find(id);
    return p ? p.name : String(id);
  }

  /**
   * Reads a homepage the Creator typed. Returns { url, host, match, matches } (matches: the host with and without "www.", since sites redirect between them) for an
   * https address without credentials or port, or null for anything else.
   */
  function parseHome(raw) {
    if (typeof raw !== "string" || raw.trim() === "") return null;
    let u;
    try {
      u = new URL(raw.trim());
    } catch (err) {
      return null;
    }
    if (u.protocol !== "https:" || u.username || u.password || u.port || !u.hostname.includes(".")) return null;
    const bare = u.hostname.replace(/^www\./, "");
    const matches = [u.hostname, bare === u.hostname ? "www." + bare : bare].map(function (h) {
      return "https://" + h + "/*";
    });
    return { url: u.href, host: u.hostname, match: matches[0], matches: matches };
  }

  /**
   * The provider with this id as it runs now: its table entry, with url, host
   * and match replaced by the Creator's homepage when `homes` holds a valid
   * one for it. Null for an unknown id.
   */
  function resolve(id, homes) {
    const base = find(id);
    if (!base) return null;
    const home = parseHome(homes && typeof homes === "object" ? homes[id] : undefined);
    return home ? Object.assign({}, base, home, { custom: home.match !== base.match }) : Object.assign({}, base, { matches: [base.match], custom: false });
  }

  const api = { DEFAULT_KEY, BACKGROUND_KEY, AUTO_APPLY_KEY, HOME_KEY, parseHome, resolve, LIST, IDS, FALLBACK_ID, isId, find, readDefault, nameOf };
  root.AiBridgeProviders = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof globalThis !== "undefined" ? globalThis : self);
