/**
 * Settings page in two parts.
 *
 * General settings (default provider, auto-apply, separate window) save to
 * chrome.storage.local as soon as they change.
 *
 * Per-provider settings are edited under one provider tab and saved together
 * with one Save button: the homepage (chrome.storage.local, HOME_KEY) and the
 * selector overrides copied from DevTools (chrome.storage.sync, where the
 * adapter reads them at the start of every run). "Kiểm tra" probes the
 * selectors on an open tab of that provider, which outlines the matches.
 */
(function () {
  const PR = globalThis.AiBridgeProviders;
  const SELECTORS = globalThis.AiBridgeSelectors;
  const form = document.getElementById("form");
  const status = document.getElementById("status");
  const result = document.getElementById("result");
  const resultBox = document.getElementById("result-box");
  const tabsBox = document.getElementById("provider-tabs");
  const homeInput = document.getElementById("home-url");
  const selectorsBox = document.getElementById("selectors-box");
  const selectorsCount = document.getElementById("selectors-count");
  const defaultSelect = document.getElementById("default-provider");

  let currentId = PR.LIST[0].id;
  let saved = { home: "", selectors: {} };
  let statusTimer = 0;

  function selectorsOf(id) {
    return SELECTORS[id || currentId];
  }

  function say(text, tone) {
    clearTimeout(statusTimer);
    status.textContent = text;
    status.hidden = !text;
    status.style.color = tone === "bad" ? "var(--bad)" : tone === "ok" ? "var(--ok)" : "";
    if (text && tone !== "bad") statusTimer = setTimeout(function () { status.hidden = true; }, 6000);
  }

  /** The saved homepages ({ id: url }). */
  async function readHomes() {
    const stored = await chrome.storage.local.get(PR.HOME_KEY);
    return stored[PR.HOME_KEY] && typeof stored[PR.HOME_KEY] === "object" ? stored[PR.HOME_KEY] : {};
  }

  async function readSelectors(id) {
    const key = selectorsOf(id).STORAGE_KEY;
    const stored = await chrome.storage.sync.get(key);
    return stored[key] && typeof stored[key] === "object" ? stored[key] : {};
  }

  function currentSelectors() {
    const out = {};
    selectorsOf().FIELDS.forEach(function (f) {
      const v = form.elements[f.key].value.trim();
      if (v) out[f.key] = v;
    });
    return out;
  }

  function isDirty() {
    return homeInput.value.trim() !== saved.home
      || JSON.stringify(currentSelectors()) !== JSON.stringify(saved.selectors);
  }

  /** Marks with a dot each provider tab whose homepage or selectors differ from the defaults. */
  async function markTabs() {
    const homes = await readHomes();
    for (const button of tabsBox.children) {
      const id = button.dataset.id;
      const custom = Boolean(homes[id]) || Object.keys(await readSelectors(id)).length > 0;
      button.classList.toggle("dot", custom);
    }
  }

  function updateCount() {
    const n = Object.keys(currentSelectors()).length;
    selectorsCount.textContent = n ? "(đã sửa " + n + " ô)" : "";
  }

  function render(values) {
    form.textContent = "";
    selectorsOf().FIELDS.forEach(function (f) {
      const label = document.createElement("label");
      label.htmlFor = "f-" + f.key;
      label.textContent = f.label;
      const hint = document.createElement("small");
      hint.textContent = f.hint;
      const input = document.createElement("input");
      input.id = "f-" + f.key;
      input.name = f.key;
      input.placeholder = f.value || "(để trống)";
      input.value = values[f.key] || "";
      input.addEventListener("input", updateCount);
      const found = document.createElement("div");
      found.className = "found";
      found.id = "found-" + f.key;
      label.append(hint, input, found);
      form.append(label);
    });
    resultBox.hidden = true;
    updateCount();
  }

  async function showProvider(id) {
    currentId = id;
    for (const button of tabsBox.children) {
      button.setAttribute("aria-selected", String(button.dataset.id === id));
    }
    const homes = await readHomes();
    homeInput.placeholder = PR.find(id).url;
    let selectors = {};
    try {
      selectors = await readSelectors(id);
    } catch (err) {
      say("Không đọc được selector đã lưu: " + err.message, "bad");
    }
    saved = { home: homes[id] || "", selectors: selectors };
    homeInput.value = saved.home;
    render(selectors);
    selectorsBox.open = Object.keys(selectors).length > 0;
  }

  function buildTabs() {
    PR.LIST.forEach(function (p) {
      const button = document.createElement("button");
      button.type = "button";
      button.role = "tab";
      button.dataset.id = p.id;
      button.textContent = p.name;
      button.addEventListener("click", function () {
        if (p.id === currentId) return;
        if (isDirty() && !confirm("Bạn chưa lưu thay đổi của " + PR.nameOf(currentId) + ". Bỏ các thay đổi này?")) return;
        say("", "");
        showProvider(p.id).catch(function (err) {
          say("Không đọc được cài đặt: " + err.message, "bad");
        });
      });
      tabsBox.append(button);
    });
  }

  /** Saves homepage and selectors of the current provider. Runs inside the click: Chrome only shows the permission prompt for a user gesture. */
  async function save() {
    const base = PR.find(currentId);
    const raw = homeInput.value.trim();
    const home = PR.parseHome(raw);
    if (raw !== "" && !home) {
      say("Trang chủ phải là địa chỉ https:// có tên miền, không kèm cổng hay tài khoản.", "bad");
      homeInput.focus();
      return;
    }
    if (home && home.match !== base.match) {
      const granted = await chrome.permissions.request({ origins: home.matches });
      if (!granted) {
        say("Chưa lưu: bạn chưa cấp quyền cho " + home.host + ".", "bad");
        return;
      }
    }
    const homes = await readHomes();
    if (home) homes[base.id] = home.url;
    else delete homes[base.id];
    await chrome.storage.local.set({ [PR.HOME_KEY]: homes });

    const K = selectorsOf();
    const values = currentSelectors();
    await chrome.storage.sync.set({ [K.STORAGE_KEY]: values });
    const S = K.resolve(values, document);

    saved = { home: home ? home.url : "", selectors: values };
    homeInput.value = saved.home;
    await markTabs();
    if (S.invalid.length) {
      selectorsBox.open = true;
      say("Đã lưu " + base.name + ", nhưng ô " + S.invalid.join(", ") + " không hợp lệ nên dùng mặc định.", "bad");
    } else {
      say("Đã lưu cài đặt của " + base.name + ". Lượt chạy sau dùng cài đặt này.", "ok");
    }
  }

  async function reset() {
    const base = PR.find(currentId);
    if (!confirm("Đưa trang chủ và mọi selector của " + base.name + " về mặc định?")) return;
    const homes = await readHomes();
    delete homes[base.id];
    await chrome.storage.local.set({ [PR.HOME_KEY]: homes });
    await chrome.storage.sync.remove(selectorsOf().STORAGE_KEY);
    await showProvider(base.id);
    await markTabs();
    say("Đã đưa " + base.name + " về mặc định.", "ok");
  }

  function showProbe(probe) {
    selectorsOf().FIELDS.forEach(function (f) {
      const el = document.getElementById("found-" + f.key);
      el.textContent = "";
      el.className = "found";
    });
    Object.keys(probe).forEach(function (key) {
      const el = document.getElementById("found-" + key);
      const r = probe[key];
      if (!el || !r || key === "invalid") return;
      if (r.error) {
        el.textContent = "Lỗi: " + r.error;
        el.className = "found bad";
        return;
      }
      el.textContent = r.count ? "Tìm thấy " + r.count : "Không tìm thấy";
      el.className = r.count ? "found ok" : "found bad";
    });
    selectorsBox.open = true;
    resultBox.hidden = false;
    result.textContent = JSON.stringify(probe, null, 2);
  }

  async function check() {
    const p = PR.resolve(currentId, await readHomes());
    const tabs = await chrome.tabs.query({ url: p.matches });
    if (!tabs.length) {
      say("Chưa có tab " + p.name + " nào. Mở " + p.host + " rồi bấm Kiểm tra lại.", "bad");
      return;
    }
    try {
      const probe = await chrome.tabs.sendMessage(tabs[0].id, { kind: "probe", selectors: currentSelectors() });
      showProbe(probe);
      say("Đã kiểm tra trên tab " + p.name + ": phần tìm thấy được viền đỏ, nút Copy dưới câu trả lời cuối viền xanh, trong vài giây. Các ô về câu trả lời chỉ kiểm được khi tab đang có một câu trả lời đã xong.", "ok");
    } catch (err) {
      say("Tab " + p.name + " chưa nạp extension. Tải lại tab " + p.name + " (Cmd+R) rồi bấm Kiểm tra lại.", "bad");
    }
  }

  function onClick(id, run, failText) {
    document.getElementById(id).addEventListener("click", function () {
      run().catch(function (err) {
        say(failText + err.message, "bad");
      });
    });
  }
  onClick("save", save, "Không lưu được: ");
  onClick("reset", reset, "Không xoá được: ");
  onClick("check", check, "Không kiểm tra được: ");

  window.addEventListener("beforeunload", function (event) {
    if (isDirty()) event.preventDefault();
  });

  /** Binds a general on/off setting that saves as soon as it changes. */
  function bindSwitch(id, key, onText, offText, readFail) {
    const box = document.getElementById(id);
    chrome.storage.local.get(key).then(function (stored) {
      box.checked = stored[key] === true;
    }, function (err) {
      say(readFail + err.message, "bad");
    });
    box.addEventListener("change", function () {
      chrome.storage.local.set({ [key]: box.checked }).then(function () {
        say(box.checked ? onText : offText, "ok");
      }, function (err) {
        say("Không lưu được: " + err.message, "bad");
      });
    });
  }
  bindSwitch("auto-apply", PR.AUTO_APPLY_KEY, "Kết quả AI sẽ được tự áp dụng.", "Kết quả AI chờ bạn bấm Áp dụng.", "Không đọc được cài đặt tự áp dụng: ");
  bindSwitch("background-tab", PR.BACKGROUND_KEY, "Lượt chạy sau mở AI trong cửa sổ riêng.", "Lượt chạy sau đưa tab AI lên trước.", "Không đọc được cài đặt tab nền: ");

  PR.LIST.forEach(function (p) {
    const option = document.createElement("option");
    option.value = p.id;
    option.textContent = p.name;
    defaultSelect.append(option);
  });
  defaultSelect.addEventListener("change", function () {
    chrome.storage.local.set({ [PR.DEFAULT_KEY]: defaultSelect.value }).then(
      function () {
        say("Đã lưu nhà cung cấp mặc định: " + PR.nameOf(defaultSelect.value) + ".", "ok");
      },
      function (err) {
        say("Không lưu được nhà cung cấp mặc định: " + err.message, "bad");
      },
    );
  });
  chrome.storage.local.get(PR.DEFAULT_KEY).then(
    function (stored) {
      defaultSelect.value = PR.readDefault(stored[PR.DEFAULT_KEY]);
      buildTabs();
      return showProvider(defaultSelect.value).then(markTabs);
    },
    function (err) {
      defaultSelect.value = PR.FALLBACK_ID;
      say("Không đọc được nhà cung cấp mặc định: " + err.message, "bad");
      buildTabs();
      return showProvider(PR.FALLBACK_ID).then(markTabs);
    },
  ).catch(function (err) {
    say("Không đọc được cài đặt: " + err.message, "bad");
  });
})();
