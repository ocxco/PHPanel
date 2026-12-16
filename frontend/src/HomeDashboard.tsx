import { useEffect, useState, type ReactNode } from "react";
import {
  ArrowRight,
  Ellipsis,
  ExternalLink,
  FileCode2,
  Globe2,
  Layers3,
  LoaderCircle,
  Play,
  RotateCw,
  Settings2,
  SlidersHorizontal,
  Square,
  Terminal,
} from "lucide-react";
import type { Component, Instance, Package, Site, State } from "./api";

type HomeView = "sites" | "instances" | "environments" | "settings";
type InstanceCommand = "start" | "stop" | "restart";

const labels: Record<Component, string> = { php: "PHP", nginx: "Nginx", mysql: "MySQL", redis: "Redis" };
const statuses: Record<string, string> = {
  running: "运行中", stopped: "已停止", starting: "启动中", stopping: "停止中", error: "异常",
};

function asInstance(pkg: Package): Instance {
  return {
    id: pkg.id, packageId: pkg.id, name: `PHP ${pkg.version}`, component: "php", version: pkg.version,
    port: pkg.port, path: pkg.path, status: pkg.status, pid: pkg.pid, error: pkg.error,
    linkedNginxId: pkg.linkedNginxId, linkedRun: pkg.linkedRun, serviceName: pkg.serviceName,
    serviceAutoStart: pkg.serviceAutoStart, nginxAutoPHP: pkg.nginxAutoPHP, nginxStopPHP: pkg.nginxStopPHP,
  };
}

function Mark({ component }: { component: Component }) {
  return <span className={`component-mark home-mark ${component}`}>{component === "php" ? "php" : component === "nginx" ? "N" : component === "mysql" ? "SQL" : "R"}</span>;
}

function StatePill({ status }: { status: string }) {
  return <span className={`home-state ${status}`}><i />{statuses[status] || status}</span>;
}

function Controls({ instance, busy, command, compact = false, menu }: {
  instance: Instance;
  busy: string;
  command: (instance: Instance, command: InstanceCommand) => void;
  compact?: boolean;
  menu: (instance: Instance) => ReactNode;
}) {
  const canStop = instance.status === "running" || (instance.component === "php" && instance.status === "starting");
  const canStart = instance.status === "stopped" || instance.status === "error";
  const working = busy === `instance-${instance.id}`;
  const disabled = Boolean(busy);
  const buttonClass = compact ? "home-tile-act" : "home-act";
  return (
    <div className={`home-controls ${compact ? "compact" : ""}`}>
      {canStop ? (
        <button type="button" className={`${buttonClass} stop`} disabled={disabled} title={`停止 ${labels[instance.component]} ${instance.version}`} onClick={() => command(instance, "stop")}>
          {working ? <LoaderCircle size={compact ? 11 : 13} className="spin" /> : <Square size={compact ? 8 : 10} fill="currentColor" />}
          停止
        </button>
      ) : canStart ? (
        <button type="button" className={`${buttonClass} start`} disabled={disabled} title={`启动 ${labels[instance.component]} ${instance.version}`} onClick={() => command(instance, "start")}>
          {working ? <LoaderCircle size={compact ? 11 : 13} className="spin" /> : <Play size={compact ? 10 : 12} fill="currentColor" />}
          {compact ? "启动" : instance.status === "error" ? "重试" : "启动"}
        </button>
      ) : (
        <button type="button" className={`${buttonClass} pending`} disabled><LoaderCircle size={compact ? 11 : 13} className="spin" />{compact ? "处理中" : statuses[instance.status] || "处理中"}</button>
      )}
      {instance.status === "running" && !compact && (
        <button type="button" className={`${buttonClass} square`} disabled={disabled} title={`重启 ${labels[instance.component]} ${instance.version}`} aria-label={`重启 ${labels[instance.component]} ${instance.version}`} onClick={() => command(instance, "restart")}>
          <RotateCw size={compact ? 11 : 14} />
        </button>
      )}
      {menu(instance)}
    </div>
  );
}

function MoreMenu({ instance, close, onConfig, onLogs, onExtensions, onSystemService, onNavigate }: {
  instance: Instance;
  close: () => void;
  onConfig: (instance: Instance) => void;
  onLogs: (instance: Instance) => void;
  onExtensions: (instance: Instance) => void;
  onSystemService: (instance: Instance) => void;
  onNavigate: (view: HomeView) => void;
}) {
  const item = (label: string, icon: ReactNode, run: () => void) => (
    <button type="button" role="menuitem" onClick={(event) => { event.stopPropagation(); close(); run(); }}>{icon}{label}</button>
  );
  return (
    <div className="home-action-menu" role="menu" onClick={(event) => event.stopPropagation()}>
      {instance.component === "php"
        ? item("扩展管理", <SlidersHorizontal size={14} />, () => onExtensions(instance))
        : item("系统服务", <Settings2 size={14} />, () => onSystemService(instance))}
      {item("编辑配置", <FileCode2 size={14} />, () => onConfig(instance))}
      {item("查看日志", <Terminal size={14} />, () => onLogs(instance))}
      {item("在服务实例中查看", <Layers3 size={14} />, () => onNavigate("instances"))}
    </div>
  );
}

export default function HomeDashboard({ state, busy, command, refresh, openSite, navigate, newSite, config, logs, extensions, systemService }: {
  state: State;
  busy: string;
  command: (instance: Instance, command: InstanceCommand) => void;
  refresh: () => void;
  openSite: (site: Site) => void;
  navigate: (view: HomeView) => void;
  newSite: () => void;
  config: (instance: Instance) => void;
  logs: (instance: Instance) => void;
  extensions: (instance: Instance) => void;
  systemService: (instance: Instance) => void;
}) {
  const [openMenu, setOpenMenu] = useState<string>("");
  useEffect(() => {
    if (!openMenu) return;
    const close = () => setOpenMenu("");
    const escape = (event: KeyboardEvent) => { if (event.key === "Escape") close(); };
    window.addEventListener("click", close);
    window.addEventListener("keydown", escape);
    return () => { window.removeEventListener("click", close); window.removeEventListener("keydown", escape); };
  }, [openMenu]);
  const menu = (instance: Instance) => {
    const open = openMenu === instance.id;
    return <span className="home-more-wrap"><button type="button" className={`${instance.component === "php" ? "home-tile-act" : "home-act"} square more`} disabled={Boolean(busy)} aria-label={`${labels[instance.component]} ${instance.version} 更多操作`} aria-haspopup="menu" aria-expanded={open} title="更多操作" onClick={(event) => { event.stopPropagation(); setOpenMenu(open ? "" : instance.id); }}><Ellipsis size={15} /></button>{open && <MoreMenu instance={instance} close={() => setOpenMenu("")} onConfig={config} onLogs={logs} onExtensions={extensions} onSystemService={systemService} onNavigate={navigate} />}</span>;
  };
  const order: Record<string, number> = { nginx: 0, mysql: 1, redis: 2 };
  const core = state.instances.filter((instance) => instance.component !== "php").sort((a, b) => (order[a.component] ?? 9) - (order[b.component] ?? 9) || b.version.localeCompare(a.version, undefined, { numeric: true }));
  const php = state.packages.filter((pkg) => pkg.component === "php").map(asInstance).sort((a, b) => Number(b.status === "running") - Number(a.status === "running") || b.version.localeCompare(a.version, undefined, { numeric: true }));
  const all = [...core, ...php];
  const running = all.filter((instance) => instance.status === "running").length;
  const stopped = all.filter((instance) => instance.status === "stopped").length;
  const other = all.length - running - stopped;
  const phpRunning = php.filter((instance) => instance.status === "running").length;
  const visibleSites = state.sites.slice(0, 8);
  const stats = [
    { label: "运行中", value: running, className: "running" },
    { label: "已停止", value: stopped, className: "stopped" },
    ...(other ? [{ label: "待处理", value: other, className: "attention" }] : []),
    { label: "已安装实例", value: all.length, className: "" },
    { label: "本地网站", value: state.sites.length, className: "" },
  ];
  return (
    <div className="home-dashboard">
      <div className="home-heading">
        <div>
          <h1>首页</h1>
          <p>快速查看服务状态，直接启停常用实例，一键打开本地站点。</p>
        </div>
        <div className="home-heading-actions">
          <button type="button" className="button secondary" disabled={!desktop() || Boolean(busy)} onClick={refresh}><RotateCw size={14} />刷新状态</button>
          <button type="button" className="button primary" onClick={newSite}><Globe2 size={14} />新建网站</button>
        </div>
      </div>

      <section className="home-pulse" aria-label="环境运行概览">
        <div className="home-pulse-copy"><span className="home-pulse-icon"><ActivityMark /></span><div><small>环境总览</small><strong><b>{running}</b> 个实例正在运行</strong><div className="home-pulse-bars" aria-hidden="true">{all.slice(0, 12).map((instance) => <i key={instance.id} className={instance.status} />)}</div></div></div>
        <div className="home-stats">{stats.map((stat) => <div key={stat.label} className={`home-stat ${stat.className}`}><small>{stat.label}</small><strong>{stat.value}<em>个</em></strong></div>)}</div>
      </section>

      <section className="home-panel home-panel-services" aria-label="基础服务快捷控制">
        <div className="home-panel-head">
          <Layers3 size={16} />
          <h2>基础服务</h2><span>{core.length}</span><span className="home-spacer" />
          <button type="button" className="home-link" onClick={() => navigate("instances")}>进入服务实例<ArrowRight size={13} /></button>
        </div>
        {core.length === 0 ? <div className="home-empty">还没有服务实例。可以在环境管理中安装组件并创建实例。</div> : (
          <div className="home-core-grid">
            {core.map((instance) => (
              <article key={instance.id} className={`home-service-card ${instance.component}`}>
                <div className="home-service-identity">
                  <Mark component={instance.component} />
                  <div>
                    <h3>{labels[instance.component]} {instance.version}</h3>
                    <small>{instance.component === "nginx" ? "WEB SERVER" : instance.component === "mysql" ? "DATABASE" : "IN-MEMORY STORE"}</small>
                  </div>
                </div>
                <div className="home-service-side">
                  <StatePill status={instance.status} />
                  <Controls instance={instance} busy={busy} command={command} menu={menu} />
                </div>
              </article>
            ))}
          </div>
        )}
      </section>

      <section className="home-panel home-panel-php" aria-label="PHP 运行时快捷控制">
        <div className="home-panel-head">
          <FileCode2 size={16} />
          <h2>PHP 运行时</h2><span>{php.length}</span><span className="home-spacer" />
          <button type="button" className="home-link" onClick={() => navigate("instances")}>管理版本与扩展<ArrowRight size={13} /></button>
        </div>
        {php.length ? (
          <div className="home-php-grid">
            {php.map((instance) => (
              <div key={instance.id} className={`home-php-tile ${instance.status}`}>
                <div className="home-php-info">
                  <strong>PHP {instance.version}</strong>
                  <StatePill status={instance.status} />
                </div>
                <Controls instance={instance} busy={busy} command={command} compact menu={menu} />
              </div>
            ))}
          </div>
        ) : <div className="home-empty">尚未安装 PHP 版本。</div>}
      </section>

      <section className="home-panel home-panel-sites" aria-label="网站快捷入口">
        <div className="home-panel-head"><Globe2 size={16} /><h2>网站快捷入口</h2><span>{state.sites.length}</span><span className="home-spacer" /><button type="button" className="home-link" onClick={() => navigate("sites")}>全部网站<ArrowRight size={13} /></button></div>
        {visibleSites.length ? <div className="home-site-grid">{visibleSites.map((site) => {
          const pkg = state.packages.find((item) => item.id === site.phpId);
          let host = site.name;
          try { const parsed = new URL(site.url); host = parsed.host; } catch { /* keep the site name */ }
          return <button type="button" key={site.id} className="home-site-tile" disabled={Boolean(busy)} onClick={() => openSite(site)} title={`打开 ${host}`}><span className={`home-site-badge tone-${site.name.charCodeAt(0) % 4}`}>{site.name.slice(0, 1)}</span><span className="home-site-name">{host}</span>{pkg && <span className="home-php-chip">PHP {pkg.version.split("-")[0].split(".").slice(0, 2).join(".")}</span>}<ExternalLink size={13} /></button>;
        })}</div> : <div className="home-empty">创建网站后，可在这里直接打开。</div>}
      </section>
    </div>
  );
}

function ActivityMark() {
  return <svg width="21" height="21" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M2 12h4l2.2-6 4.2 12 2.5-6H22" /></svg>;
}

function desktop() {
  return Boolean(window.go?.main?.App);
}
