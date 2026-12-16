import { useEffect, useRef, useState } from "react";
import { ArrowDownToLine, ChevronDown, CircleAlert, Download, LoaderCircle, Search } from "lucide-react";
import { call, type Instance, type State, type PHPExtensionReport, type PHPOnlineExtensions as OnlineReport, type PHPExtensionArtifact, type PHPExtensionSearchChannel } from "./api";

const normalizeQuery = (value: string) => value.trim().toLowerCase().replace(/^php_/, "").replace(/\.(dll|so)$/, "");

const releaseChannels: {value: PHPExtensionSearchChannel; label: string}[] = [
  {value: "stable", label: "稳定版"},
  {value: "rc", label: "候选版（RC）"},
  {value: "beta", label: "测试版（Beta）"},
  {value: "alpha", label: "早期测试版（Alpha）"},
  {value: "all", label: "全部版本"},
];
const channelLabel = (value: PHPExtensionSearchChannel) => releaseChannels.find(channel => channel.value === value)?.label || value;

export default function PHPOnlineExtensions({ instance, state, report, disabled }: {
  instance: Instance; state: State; report: PHPExtensionReport; disabled: boolean;
}) {
  const [catalog, setCatalog] = useState<{owner: string; report: OnlineReport}>();
  const [loading, setLoading] = useState(false);
  const [work, setWork] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [query, setQuery] = useState("");
  const [channel, setChannel] = useState<PHPExtensionSearchChannel>("stable");
  const [details, setDetails] = useState("");
  const [mirrorName, setMirrorName] = useState("国内镜像");
  const [mirrorURL, setMirrorURL] = useState("");
  const [mirrorHash, setMirrorHash] = useState("");
  const request = useRef(0);
  const searchTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const search = normalizeQuery(query);
  const validSearch = /^[a-z][a-z0-9_]{0,63}$/.test(search);
  const result = catalog?.owner === instance.id && catalog.report.query === search && catalog.report.releaseChannel === channel ? catalog.report : undefined;
  const visibleExtensions = result?.extension ? [result.extension] : [];
  async function load(name: string, refresh: boolean) {
    clearTimeout(searchTimer.current);
    const currentRequest = ++request.current;
    setLoading(true); setError("");
    try {
      const next = await call<OnlineReport>("SearchPHPOnlineExtensionsByChannel", instance.id, name, channel, refresh);
      if (request.current === currentRequest) setCatalog({owner: instance.id, report: next});
    }
    catch(e) { if (request.current === currentRequest) setError(String(e)); }
    finally { if (request.current === currentRequest) setLoading(false); }
  }
  useEffect(() => {
    ++request.current;
    setCatalog(undefined); setDetails(""); setError(""); setMessage("");
    setLoading(false);
    if (search && !validSearch) setError("请输入 PECL 扩展名称，仅支持字母、数字和下划线，最长 64 个字符。");
    if (search && validSearch) searchTimer.current = setTimeout(() => void load(search, false), 600);
    return () => { clearTimeout(searchTimer.current); ++request.current; };
  }, [instance.id, search, channel]);
  async function install(a: PHPExtensionArtifact, enable: boolean, local = false) {
    setWork(a.name); setError(""); setMessage("");
    try { await call<string>(local ? "ImportPHPExtension" : "InstallPHPExtension", instance.id, a.id, report.revision, enable); setMessage(local ? "已导入安装文件，正在进行实际加载检查。" : "已提交下载任务。安装完成后可在本地扩展中检查状态。服务重启由你操作。"); }
    catch(e) { setError(String(e)); }
    finally { setWork(""); }
  }
  async function addMirror(a: PHPExtensionArtifact) {
    setWork(a.name); setError("");
    try { await call("AddPHPExtensionMirror", a.id, mirrorName, mirrorURL, mirrorHash); setMirrorURL(""); setMirrorHash(""); await load(search, false); setMessage("镜像已保存，使用与原制品相同的摘要进行校验。"); }
    catch(e) { setError(String(e)); } finally { setWork(""); }
  }
  return <div className="online-extension-pane">
    <div className="online-extension-intro"><div><strong>为 PHP {report.version} 安装扩展</strong><p>输入 PECL 扩展名称，按所选发布通道查找匹配 PHP 版本、TS/NTS、位数和编译器的最新兼容包。原生扩展文件保存在此 PHP 包的 extensions 目录。</p></div></div>
    <form className="online-extension-query" onSubmit={e => { e.preventDefault(); if (validSearch && !work && !loading) void load(search, true); }}>
      <label className="extension-search online-extension-search"><Search size={16} /><input aria-label="搜索在线扩展" value={query} disabled={!!work} placeholder="输入扩展名称，如 imagick、mongodb、swoole" autoComplete="off" spellCheck={false} onChange={e => { if (normalizeQuery(e.target.value) !== search) { ++request.current; clearTimeout(searchTimer.current); } setQuery(e.target.value); }} /></label>
      <label className="online-extension-channel"><span>发布通道</span><select aria-label="扩展发布通道" value={channel} disabled={!!work} onChange={e => { ++request.current; clearTimeout(searchTimer.current); setChannel(e.target.value as PHPExtensionSearchChannel); }}>{releaseChannels.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}</select></label>
      <button className="button secondary compact" disabled={!validSearch || !!work || loading} type="submit">{loading ? <LoaderCircle className="spin" size={14} /> : <Search size={14} />}{loading ? "查询中…" : result ? "刷新结果" : "搜索"}</button>
    </form>
    {channel !== "stable" && <p className="field-note">候选版、Beta 和 Alpha 属于预发布版本，可能仍有兼容性或稳定性问题。</p>}
    {disabled && <p className="field-note">请先保存或放弃本地扩展修改，再安装在线扩展。</p>}
    {error && <div className="extension-notice error" role="alert"><CircleAlert size={16} /><span>{error}</span></div>}
    {message && <div className="extension-notice success" role="status">{message}</div>}
    {result?.warnings.map((warning, n) => <div className="extension-notice warning" key={n}>{warning}{result.items.length > 0 ? "；仍可查看已知的兼容构建。" : "。"}</div>)}
    {!search && <div className="extension-empty" role="status">输入扩展名称开始搜索。选择发布通道后，可安装官方提供的匹配发行包。</div>}
    {search && validSearch && !result && !error && <div className="extension-empty" role="status"><LoaderCircle size={18} className="spin" /> 正在查找 {search} 的{channelLabel(channel)}兼容包…</div>}
    {visibleExtensions.map(item => {
      const a = result?.items.find(a => a.name === item.name);
      const localOnly = !!a && a.id.startsWith("php-extension-local-");
      const installed = state.extensionPackages.find(e => e.packageId === instance.packageId && e.name === item.name);
      const task = state.tasks.slice().reverse().find(t => t.kind === "php-extension" && t.extensionName === item.name && t.instanceId === instance.id);
      const pending = state.preparedExtensions.some(e => e.record.packageId === instance.packageId && e.record.name === item.name);
      const active = !!task && ["paused", "queued", "downloading", "installing", "verifying", "awaiting_restart"].includes(task.status);
      const local = report.extensions.find(e => e.name === item.name);
      const current = !!installed && !!a && installed.version.toLowerCase() === a.version.toLowerCase() && !!local?.editable;
      return <article className="online-extension-card" key={item.name}>
        <div className={`online-extension-symbol ${item.name}`}>{item.title.charAt(0).toUpperCase()}</div>
        <div className="online-extension-info"><div className="online-extension-name"><strong>{item.title}</strong><span className="mono">{a?.version || "—"}</span>{a?.releaseChannel && <span className={`online-release-channel ${a.releaseChannel}`}>{channelLabel(a.releaseChannel)}</span>}{installed && <span className="online-installed">已安装 {installed.version}</span>}</div>
          <p>{item.description}</p><small>{a ? `${a.publisher} · ${a.kind === "zend" ? "Zend 扩展" : "普通扩展"}` : loading ? "正在查询兼容目录…" : `未找到匹配 PHP ${report.version} · ${report.threadSafe ? "TS" : "NTS"} · ${report.bits} 位 · ${report.build} 的${channelLabel(channel)}发行包`}</small>
          {item.warning && <small className="online-warning">{item.warning}</small>}
          {active && <div className="online-task-state"><LoaderCircle size={13} className={task.status === "downloading" || task.status === "installing" ? "spin" : ""} /><span>{pending ? "文件已准备，停止或重启 PHP 后更新" : task.status === "paused" ? "下载已暂停，可在下载中心继续" : task.status === "installing" ? "正在检查加载并安装" : `下载中 ${task.total > 0 ? Math.min(100, Math.round(task.received / task.total * 100)) + "%" : ""}`}</span></div>}
          {task?.warning && <small className="online-warning">{task.warning}</small>}
          {task?.error && <small className="inline-error">{task.error}</small>}
          {current && !active && <small>{local?.configured ? local.loaded ? "当前 PHP 已加载" : "已启用，启动或重启后生效" : "可在本地扩展中启用"}</small>}
        </div>
        <div className="online-extension-actions">
          {!localOnly && <><button className="button primary compact" disabled={!a || disabled || !!work || active || current} onClick={() => a && void install(a, true)}>{work === item.name ? <LoaderCircle className="spin" size={14} /> : <Download size={14} />}{current ? "已安装此版本" : installed ? "切换并启用" : "安装并启用"}</button>
          <button className="text-button" disabled={!a || disabled || !!work || active || current} onClick={() => a && void install(a, false)}><ArrowDownToLine size={12} />仅安装</button></>}
          <button className="text-button" disabled={!a} onClick={() => setDetails(details === item.name ? "" : item.name)}>来源与导入 <ChevronDown size={12} /></button>
        </div>
        {details === item.name && a && <div className="online-extension-details">
          <p className="mono">PHP {a.phpBranch} · {a.threadSafe ? "TS" : "NTS"} · {a.bits} 位 · {a.compiler.toUpperCase()}</p>
          <p>{a.verification}</p><div className="online-source-list">{a.sources.map(source => <div key={source.url}><strong>{source.name}</strong><span className="mono">{source.url}</span></div>)}</div>
          {!localOnly && <div className="online-mirror-form"><input aria-label={`${item.title} 镜像名称`} value={mirrorName} onChange={e => setMirrorName(e.target.value)} /><input aria-label={`${item.title} 镜像地址`} placeholder="同一制品的 HTTPS 镜像地址" value={mirrorURL} onChange={e => setMirrorURL(e.target.value)} />
            {!a.sha256 && <input aria-label={`${item.title} 可信摘要`} placeholder="可信 SHA-256，必填" value={mirrorHash} onChange={e => setMirrorHash(e.target.value)} />}
            <button className="button secondary compact" disabled={!!work || !mirrorURL || !a.sha256 && !mirrorHash} onClick={() => void addMirror(a)}>添加镜像</button></div>}
          <div className="online-import-line"><span>可导入当前推荐版本的原生扩展或 ZIP，仍会进行实际加载校验。</span><button className="button secondary compact" disabled={disabled || !!work || active} onClick={() => void install(a, true, true)}>导入并启用</button></div>
        </div>}
      </article>;
    })}
    <p className="extension-help">按完整 PECL 名称查询；搜索不会自动安装。下载、暂停和重试在下载中心管理，安装后由你重启 PHP 应用配置。</p>
  </div>;
}
