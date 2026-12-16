import { useCallback, useEffect, useState } from "react";
import {
  disconnectYoutubeAccount,
  getYoutubeAuthStartUrl,
  listYoutubeAccounts,
  listYoutubeApps,
  makeYoutubeAccountDefault,
} from "../api/client";
import type { YoutubeAccount, YoutubeApp } from "../types";
import { ConfirmModal } from "./ConfirmModal";
import { Button, Dropdown } from "./ui";
import glass from "../styles/glass.module.css";
import styles from "./YoutubeChannels.module.css";

function YoutubeIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="6" width="18" height="12" rx="3" />
      <path d="M11 10l4 2-4 2z" fill="currentColor" stroke="none" />
    </svg>
  );
}

interface Props {
  projectId: string;
  /** Reports which connected channel the video should publish to. */
  onSelectedChannelChange: (channelId: string | null) => void;
  /**
   * Draws one "Kênh" row (dropdown, add button, ⋯ menu) for a screen that
   * publishes, instead of the full card with one row per channel.
   */
  compact?: boolean;
}

type ChannelAction = "default" | "disconnect";

/**
 * Replaces the old connected/not-connected button.
 *
 * A boolean was the right shape while exactly one channel could exist. Now
 * that several can, the Creator needs to see *which* channels are connected
 * and pick one — publishing to the wrong channel is public and cannot be
 * undone.
 */
export function YoutubeChannels({ projectId, onSelectedChannelChange, compact = false }: Props) {
  const [accounts, setAccounts] = useState<YoutubeAccount[] | null>(null);
  const [apps, setApps] = useState<YoutubeApp[]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [choosingApp, setChoosingApp] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState<ChannelAction | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [confirming, setConfirming] = useState<YoutubeAccount | null>(null);

  const load = useCallback(async () => {
    const [rawAccounts, rawApps] = await Promise.all([listYoutubeAccounts(), listYoutubeApps()]);
    // Normalised rather than trusted: this panel sits on the result page, and
    // an unexpected response shape from the gateway must not blank out the
    // video the Creator just made.
    const loadedAccounts = Array.isArray(rawAccounts) ? rawAccounts : [];
    setAccounts(loadedAccounts);
    setApps(Array.isArray(rawApps) ? rawApps : []);
    setSelected((current) => {
      // Keep the Creator's pick across refreshes; otherwise fall to the
      // default channel, which is what the backend would choose anyway.
      if (current && loadedAccounts.some((a) => a.channel_id === current)) return current;
      return loadedAccounts.find((a) => a.is_default)?.channel_id ?? loadedAccounts[0]?.channel_id ?? null;
    });
  }, []);

  useEffect(() => {
    let cancelled = false;
    load().catch((err) => {
      if (!cancelled) setError(err instanceof Error ? err.message : String(err));
    });
    return () => {
      cancelled = true;
    };
  }, [load]);

  useEffect(() => {
    onSelectedChannelChange(selected);
  }, [selected, onSelectedChannelChange]);

  function connect(clientId?: string) {
    window.location.href = getYoutubeAuthStartUrl(projectId, clientId);
  }

  function handleAddChannel() {
    // One app needs no picker; several do, since each is a separate quota
    // bucket and the Creator may care which one a channel lands in.
    if (apps.length <= 1) connect(apps[0]?.client_id);
    else setChoosingApp(true);
  }

  async function runAction(action: ChannelAction, call: () => Promise<unknown>) {
    setError(null);
    setPending(action);
    try {
      await call();
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setPending(null);
    }
  }

  function disconnectNow(account: YoutubeAccount) {
    return runAction("disconnect", () => disconnectYoutubeAccount(account.channel_id));
  }

  async function handleDisconnect(account: YoutubeAccount) {
    const name = account.channel_title || account.channel_id;
    if (!window.confirm(`Ngắt kết nối kênh "${name}"? Bạn cần cấp quyền lại nếu muốn đăng lên kênh này.`)) {
      return;
    }
    await disconnectNow(account);
  }

  async function handleMakeDefault(account: YoutubeAccount) {
    await runAction("default", () => makeYoutubeAccountDefault(account.channel_id));
  }

  function handleAddChannelClick() {
    // Clear error when user tries to add channel
    setError(null);
    handleAddChannel();
  }

  const unusableApps = apps.filter((app) => !app.redirect_ok);

  const appPicker = choosingApp && (
    <div className={styles.appPicker} data-testid="youtube-app-picker">
      <p className={styles.appPickerHint}>
        Chọn ứng dụng để kết nối kênh. Mỗi ứng dụng có giới hạn khoảng 6 video mỗi ngày.
      </p>
      {apps.map((app) => (
        <button
          key={app.client_id}
          type="button"
          className={styles.appOption}
          disabled={!app.redirect_ok}
          onClick={() => connect(app.client_id)}
        >
          <span className={styles.appLabel}>{app.label}</span>
          <span className={styles.appFile}>{app.source_file}</span>
        </button>
      ))}
      <button type="button" className={styles.linkBtn} onClick={() => setChoosingApp(false)}>
        Hủy
      </button>
    </div>
  );

  // Surfaced here rather than after the Creator has been bounced to Google's
  // redirect_uri_mismatch page, which names neither the client nor the URI to add.
  const redirectWarning = unusableApps.length > 0 && (
    <div role="alert" className={styles.warning} data-testid="youtube-redirect-warning">
      {unusableApps.map((app) => (
        <p key={app.client_id}>
          OAuth client <strong>{app.label}</strong> ({app.source_file}) chưa khai báo redirect
          URI. Vào Google Cloud Console → Credentials → client này → Authorized redirect URIs,
          thêm đúng chuỗi <code>{app.redirect_uri_hint}</code>, rồi tải lại file client secret.
        </p>
      ))}
    </div>
  );

  if (compact) {
    const current = accounts?.find((a) => a.channel_id === selected) ?? null;
    const confirmName = confirming ? confirming.channel_title || confirming.channel_id : "";
    return (
      <div className={styles.compact} data-testid="youtube-channels-compact">
        <div className={styles.compactRow}>
          <span className={styles.compactLabel}>Kênh</span>
          {accounts !== null && accounts.length === 0 ? (
            <span className={styles.compactEmpty} data-testid="youtube-no-channels">
              Chưa nối kênh nào. Mỗi kênh cần cấp quyền một lần riêng.
            </span>
          ) : (
            <Dropdown
              className={styles.compactDropdown}
              aria-label="Kênh YouTube"
              data-testid="youtube-channel-select"
              value={selected ?? ""}
              placeholder={accounts === null ? "Đang tải kênh..." : "Chọn kênh"}
              disabled={accounts === null}
              options={(accounts ?? []).map((a) => ({
                value: a.channel_id,
                label: a.channel_title || a.channel_id,
                hint: a.app_label,
                badge: a.is_default ? "mặc định" : undefined,
              }))}
              onChange={setSelected}
            />
          )}
          {current && !current.has_caption_scope && (
            <span
              className={styles.captionBadge}
              title="Kênh chưa có quyền tải phụ đề. Video vẫn đăng bình thường. Ngắt kết nối rồi kết nối lại để bật phụ đề."
            >
              thiếu quyền phụ đề
            </span>
          )}
          <Button variant="ghost" data-testid="youtube-add-channel" onClick={handleAddChannelClick}>
            + Thêm kênh
          </Button>
          {current && (
            <div className={styles.menuRoot}>
              <Button
                variant="ghost"
                aria-label="Tuỳ chọn kênh"
                aria-haspopup="menu"
                aria-expanded={menuOpen}
                loading={pending !== null}
                data-testid="youtube-channel-menu"
                onClick={() => setMenuOpen((open) => !open)}
              >
                ⋯
              </Button>
              {menuOpen && (
                <div role="menu" className={styles.menu}>
                  {!current.is_default && (
                    <Button
                      variant="ghost"
                      role="menuitem"
                      data-testid="youtube-make-default"
                      loading={pending === "default"}
                      onClick={async () => {
                        await handleMakeDefault(current);
                        setMenuOpen(false);
                      }}
                    >
                      Đặt mặc định
                    </Button>
                  )}
                  <Button
                    variant="dangerGhost"
                    role="menuitem"
                    data-testid="youtube-disconnect"
                    onClick={() => {
                      setMenuOpen(false);
                      setConfirming(current);
                    }}
                  >
                    Ngắt
                  </Button>
                </div>
              )}
            </div>
          )}
        </div>
        {appPicker}
        {redirectWarning}
        {error && (
          <p role="alert" className={glass.helperText} data-testid="youtube-error">
            {error}
          </p>
        )}
        <ConfirmModal
          isOpen={confirming !== null}
          onClose={() => setConfirming(null)}
          onConfirm={() => {
            if (confirming) void disconnectNow(confirming);
          }}
          title="Ngắt kết nối kênh?"
          message={`Ngắt kết nối kênh "${confirmName}"? Bạn cần cấp quyền lại nếu muốn đăng lên kênh này.`}
          confirmLabel="Ngắt kết nối"
          isDangerous
        />
      </div>
    );
  }

  return (
    <div className={glass.card} style={{ padding: 0 }}>
      <div className={styles.header}>
        <div className={styles.left}>
          <div className={styles.icon}>
            <YoutubeIcon />
          </div>
          <div className={styles.title}>Kênh YouTube</div>
        </div>
        <button type="button" data-testid="youtube-add-channel" className={styles.connectBtn} onClick={handleAddChannelClick}>
          Thêm kênh
        </button>
      </div>

      {appPicker}

      {redirectWarning}

      {error && (
        <p role="alert" className={glass.helperText} style={{ padding: "0 24px 16px" }}>
          {error}
        </p>
      )}

      {accounts !== null && accounts.length === 0 && (
        <p className={styles.empty} data-testid="youtube-no-channels">
          Chưa nối kênh nào. Bấm “Thêm kênh” — bạn sẽ chọn tài khoản Google và kênh ngay trên màn
          hình của Google. Mỗi kênh cần cấp quyền một lần riêng, kể cả khi chúng thuộc cùng một tài
          khoản Google.
        </p>
      )}

      {accounts !== null && accounts.length > 0 && (
        <ul className={styles.list} data-testid="youtube-channel-list">
          {accounts.map((account) => (
            <li key={account.channel_id} className={styles.item}>
              <label className={styles.itemMain}>
                <input
                  type="radio"
                  name="youtube-channel"
                  value={account.channel_id}
                  checked={selected === account.channel_id}
                  onChange={() => setSelected(account.channel_id)}
                />
                <span className={styles.channelName}>
                  {account.channel_title || account.channel_id}
                </span>
                {account.is_default && <span className={styles.defaultBadge}>mặc định</span>}
                {!account.has_caption_scope && (
                  // Learned here, before publish, rather than
                  // from a video that quietly has no CC afterward.
                  <span
                    className={styles.captionBadge}
                    title="Kênh chưa có quyền tải phụ đề. Video vẫn đăng bình thường. Ngắt kết nối rồi kết nối lại để bật phụ đề."
                  >
                    thiếu quyền phụ đề
                  </span>
                )}
                <span className={styles.appTag}>{account.app_label}</span>
              </label>
              <div className={styles.itemActions}>
                {!account.is_default && (
                  <button type="button" className={styles.linkBtn} onClick={() => handleMakeDefault(account)}>
                    Đặt mặc định
                  </button>
                )}
                <button type="button" className={styles.dangerLink} onClick={() => handleDisconnect(account)}>
                  Ngắt
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
