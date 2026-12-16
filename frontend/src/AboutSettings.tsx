import { useEffect, useState } from "react";
import {
  CheckCircle2,
  CircleHelp,
  Download,
  ExternalLink,
  Github,
  LoaderCircle,
  RefreshCw,
  Rocket,
  ShieldCheck,
} from "lucide-react";
import { call, desktop, type AppUpdateStatus } from "./api";
import logoLight from "./assets/logo-light.png";
import logoDark from "./assets/logo-dark.png";

const initialStatus: AppUpdateStatus = {
  currentVersion: __APP_VERSION__, state: "idle", mode: "development", updateAvailable: false, installReady: false, canInstall: false, downloaded: 0, total: 0,
};

function versionText(version?: string) { return version ? `v${version.replace(/^v/i, "")}` : ""; }
function readableDate(value?: string) { if (!value) return ""; try { return new Date(value).toLocaleString("zh-CN"); } catch { return value; } }

export default function AboutSettings({ autoUpdate, disabled, onAutoUpdate }: {
  autoUpdate: boolean;
  disabled: boolean;
  onAutoUpdate: (enabled: boolean) => void;
}) {
  const [status, setStatus] = useState<AppUpdateStatus>(initialStatus);
  const [busy, setBusy] = useState<"" | "check" | "download" | "install">("");
  const [actionError, setActionError] = useState("");
  async function load() {
    if (!desktop()) return;
    try { setStatus(await call<AppUpdateStatus>("GetAppUpdateStatus")); } catch (error) { setActionError(String(error)); }
  }
  useEffect(() => {
    if (!desktop()) return;
    let active = true;
    const update = () => { void call<AppUpdateStatus>("GetAppUpdateStatus").then((next) => { if (active) setStatus(next); }).catch((error) => { if (active) setActionError(String(error)); }); };
    const unsubscribe = window.runtime?.EventsOnMultiple?.("app-update:changed", update, -1);
    void load();
    return () => { active = false; unsubscribe?.(); };
  }, []);

  async function check() {
    if (!desktop()) return;
    setBusy("check"); setActionError("");
    try { setStatus(await call<AppUpdateStatus>("CheckForUpdate")); } catch (error) { setActionError(String(error)); } finally { await load(); setBusy(""); }
  }
  async function download() {
    if (!desktop()) return;
    setBusy("download"); setActionError("");
    try { await call("DownloadAppUpdate"); await load(); } catch (error) { setActionError(String(error)); } finally { setBusy(""); }
  }
  async function install() {
    if (!desktop()) return;
    setBusy("install"); setActionError("");
    try { await call("InstallAppUpdate"); } catch (error) { setActionError(String(error)); setBusy(""); await load(); }
  }
  function openGithub() {
    if (desktop()) { void call("OpenProjectHome"); return; }
    window.open("https://github.com/ocxco/PHPanel", "_blank", "noopener,noreferrer");
  }
  const state = status.state;
  const working = state === "checking" || state === "downloading" || state === "installing";
  const percent = status.total > 0 ? Math.min(100, Math.round((status.downloaded / status.total) * 100)) : 0;
  const note = (() => {
    if (state === "checking" || busy === "check" && !status.updateAvailable) return { title: "正在检查更新", text: "正在连接 GitHub 获取最新稳定版。", icon: <LoaderCircle size={20} className="spin" /> };
    if (state === "up_to_date") return { title: "当前已是最新版本", text: `PHPanel ${versionText(status.currentVersion)}${status.checkedAt ? ` · 检查于 ${readableDate(status.checkedAt)}` : ""}`, icon: <CheckCircle2 size={20} /> };
    if (state === "available") return { title: `发现新版本 ${versionText(status.latestVersion)}`, text: "新版本已准备好下载。", icon: <Download size={20} /> };
    if (state === "downloading" || busy === "download") return { title: `正在下载 ${versionText(status.latestVersion)}`, text: status.total > 0 ? `${percent}% · ${(status.downloaded / 1048576).toFixed(1)} / ${(status.total / 1048576).toFixed(1)} MB` : "正在下载更新包…", icon: <LoaderCircle size={20} className="spin" /> };
    if (state === "ready") return { title: `PHPanel ${versionText(status.latestVersion)} 已准备就绪`, text: "更新包已通过 SHA-256 校验。重启后会自动安装，环境与数据会保留。", icon: <Rocket size={20} /> };
    if (state === "installing") return { title: "正在重启并安装更新", text: "PHPanel 将自动退出，安装完成后会重新打开。", icon: <LoaderCircle size={20} className="spin" /> };
    if (state === "error") return { title: "更新未完成", text: status.error || actionError || "检查更新时发生错误。", icon: <CircleHelp size={20} /> };
    return { title: "检查 PHPanel 的新版本", text: "从 GitHub 稳定版获取更新，不会影响已安装的组件和实例。", icon: <RefreshCw size={20} /> };
  })();
  const modeNote = status.mode === "portable"
    ? "当前为便携版，更新时会替换程序文件，运行环境和数据会保留。"
    : status.mode === "installed"
      ? "当前为安装版，更新时会静默运行新版安装程序，环境与数据会保留。"
      : "当前为开发运行方式，可以检查和下载更新；自动安装需从打包后的安装版或便携版运行。";

  return (
    <div className="about-settings">
      <section className="about-product">
        <div className="about-brand">
          <img className="brand-logo-light" src={logoLight} alt="PHPanel" width={300} height={132} draggable={false} />
          <img className="brand-logo-dark" src={logoDark} alt="PHPanel" width={300} height={132} draggable={false} />
        </div>
        <div className="about-product-copy">
          <div className="about-version"><span>当前版本</span><strong>{versionText(status.currentVersion)}</strong></div>
          <p>本地 PHP 开发环境管理工具</p>
        </div>
        <button type="button" className="button secondary" disabled={disabled || busy !== "" || working} onClick={() => void check()}>
          {busy === "check" || state === "checking" ? <LoaderCircle size={15} className="spin" /> : <RefreshCw size={15} />}
          {state === "checking" || busy === "check" && !status.updateAvailable ? "正在检查" : "检查更新"}
        </button>
      </section>

      <section className={`about-update-state ${state} ${working ? "working" : ""}`} aria-live="polite">
        <div className="about-update-icon">{note.icon}</div>
        <div className="about-update-copy">
          <h3>{note.title}</h3>
          <p>{note.text}</p>
          {state === "downloading" && <div className="about-progress" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}><i style={{ width: `${percent}%` }} /></div>}
          {state === "error" && actionError && actionError !== status.error && <p className="about-inline-error" role="alert">{actionError}</p>}
          {(status.releaseNotes || status.releaseUrl) && status.updateAvailable && state !== "up_to_date" && (
            <details className="about-release-notes"><summary>{status.releaseTitle || `新版本 ${versionText(status.latestVersion)}`}{status.publishedAt && <span>{readableDate(status.publishedAt)}</span>}</summary>{status.releaseNotes && <pre>{status.releaseNotes}</pre>}</details>
          )}
        </div>
        <div className="about-update-actions">
          {state === "available" && status.canInstall && <button type="button" className="button primary" disabled={disabled || busy !== ""} onClick={() => void download()}><Download size={15} />下载更新</button>}
          {state === "available" && !status.canInstall && <button type="button" className="button primary" onClick={openGithub}><ExternalLink size={15} />前往 GitHub 下载</button>}
          {state === "ready" && <button type="button" className="button primary" disabled={disabled || busy !== ""} onClick={() => void install()}><Rocket size={15} />立即重启并更新</button>}
          {state === "error" && status.updateAvailable && status.canInstall && <button type="button" className="button primary" disabled={disabled || busy !== ""} onClick={() => status.assetName ? void install() : void download()}><Download size={15} />{status.assetName ? "重新安装" : "重新下载"}</button>}
          {state === "error" && !status.updateAvailable && <button type="button" className="button secondary" disabled={disabled || busy !== ""} onClick={() => void check()}><RefreshCw size={15} />重试</button>}
        </div>
      </section>

      <section className="about-preferences">
        <div>
          <h3>自动检查并下载更新</h3>
          <p>启动时及每 6 小时检查 GitHub 稳定版。下载并校验完成后会提示重启，不会在未确认时关闭正在使用的服务。</p>
        </div>
        <label className="checkbox-field"><input aria-label="自动检查并下载更新" type="checkbox" disabled={disabled} checked={autoUpdate} onChange={(event) => onAutoUpdate(event.target.checked)} /><span>{autoUpdate ? "已开启" : "已关闭"}</span></label>
      </section>
      <div className="about-update-note"><ShieldCheck size={15} /><span>{modeNote} 更新文件必须通过发行清单中的 SHA-256 校验。</span></div>

      <section className="about-project">
        <div className="about-project-icon"><Github size={23} /></div>
        <div><h3>PHPanel · GitHub</h3><p>查看项目源码、发行说明，或提交问题与建议。</p><code>github.com/ocxco/PHPanel</code></div>
        <button type="button" className="button secondary" onClick={openGithub}>打开 GitHub<ExternalLink size={14} /></button>
      </section>
    </div>
  );
}
