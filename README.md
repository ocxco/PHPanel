# PHPanel

Windows 与 Linux 本地开发环境管理工具，使用 Wails、React、TypeScript 和 Go。Windows 发行包包含 `PHPanel.exe`、`phpanel-cli.exe` 和 `phpanel-service.exe`；Linux 发行包包含 `PHPanel`、`phpanel-cli` 和 `phpanel-service`。

## 功能

- PHP、Nginx、MySQL 和 Redis 多版本安装，运行时自动发现版本；支持代理、自定义镜像、缓存、续传及本地安装包导入。Windows 内置在线制品目录，Linux 支持导入 ELF 运行时包和自定义目录。
- 在线制品经过可信摘要或受支持的官方签名验证后发布，安装失败不覆盖已有程序和实例数据。
- 首页提供基础服务、PHP 运行时和网站快捷入口，可直接查看状态并启动、停止或重启实例。
- 独立服务实例、配置、日志和数据。PHP/MySQL/Redis 每个已安装版本同时只能运行一个实例；Nginx 所有版本合计只能运行一个实例。
- PHP、Redis、MySQL 等实例停止后可修改端口，保存后由用户手动启动。PHP 端口变更同步修改引用它的站点 FastCGI 地址，并检查及应用 Nginx 配置。
- 网站创建、编辑、删除，支持通用 PHP、Laravel、ThinkPHP、WordPress 和静态站点。站点配置独立存放于 sites。
- 内置 CodeMirror 配置编辑器及按实例管理的 PHP 扩展。Windows 在线扩展按名称查询官方 PECL Windows 目录；Linux 支持管理随包扩展和导入与当前 PHP ABI 匹配的 `.so`，普通 PECL 扩展不再需要逐个开发接入。
- Composer 官方稳定版下载、SHA-256 验证和实际版本检查，可一键添加命令入口到当前用户 PATH。
- 环境管理提供命令行 PHP 版本选择、设置及取消环境变量的唯一入口。命令入口每次执行时读取当前选择，继承实例的 php.ini 和扩展扫描目录；取消 PHP 环境变量时保留可用的 Composer 入口。
- 数据目录使用进程级独占锁；PHP 后台托管和实例运行锁支持跨进程协调，应用异常退出后由系统自动释放。
- Windows 使用 Job Object 管理面板启动的服务，并可将 Nginx、Redis、MySQL 注册为 Windows 系统服务；Linux 使用独立进程组、文件锁和 `systemd --user` 用户服务，退出 PHPanel 后系统服务仍可运行。
- Windows 管理员权限不足时可在应用内确认重启并通过 UAC 授权；Linux 用户服务不需要管理员权限。
- 系统设置支持当前用户登录时打开面板、启动时最小化，以及关闭程序或最小化到托盘。Linux 暂不启用系统托盘，关闭窗口时退出程序。
- 偏好设置的「关于」页集中显示版本号和 GitHub 入口；支持手动检查更新、自动检查并下载稳定版更新、SHA-256 校验以及 Windows 安装版/便携版和 Linux 便携归档自动升级。详见 [自动更新](docs/packaging.md#应用自动更新)。Windows 托盘提供打开和退出入口。
- 启动 Nginx 默认联动启动站点所需的 PHP，复用已运行的实例；默认停止 Nginx 时保留 PHP，可一键停止本次联动的新实例。系统服务联动或复用的 PHP 在面板退出后继续运行。

## 使用

1. 打开 `PHPanel.exe`（Windows）或运行 `./PHPanel`（Linux），在环境管理中安装或导入组件并创建实例。
2. 在服务实例中启动、停止，或停止后修改端口。
3. 在网站管理中连接 PHP 和 Nginx，设置网站目录及端口；使用 `<名称>.localhost:<端口>` 访问。
4. 在 PHP 卡片的扩展管理中调整加载配置，保存后明确启动或重启实例应用。
5. 在环境管理的“工具与命令行”中选择 PHP 版本，点击“设置环境变量”添加或切换，点击“取消环境变量”移除本软件的 PHP 命令入口；同一页面支持 Composer 安装与 PATH 设置。
6. 需要开机启动时，停止目标实例，在 Nginx 的“启动设置”或其它组件的“系统服务”中勾选“开机自动启动”并注册。Windows 权限不足时可确认 **授权并重启**；Linux 使用 systemd 用户服务，无需提权。注册后可点击实例的“启动”按钮立即运行。

PATH 修改只针对当前用户，不要求管理员。重新打开终端后使用 `php -v`、`composer --version`。Windows 修改 HKCU 用户环境；Linux 写入 `~/.config/php-anel/env.sh` 并从登录 shell 配置加载。如果系统级 PATH 中已有 PHP/Composer，系统路径可能优先，软件会明确提示；不会自动改动系统级 PATH。

数据根目录默认是程序所在目录，可用 `PHPANEL_DATA_DIR` 指定其它位置。详见 [本地存储](docs/local-storage.md)、[网站管理](docs/site-management.md)、[实例删除](docs/instance-deletion.md)、[目录与主题](docs/readable-directories-and-theme.md)、[命令行工具](docs/command-line-tools.md)、[Windows 系统服务](docs/windows-services.md) 和 [Linux 版本](docs/linux.md)。

面板启动与关闭行为见 [系统设置](docs/system-settings.md)。

## 下载与网络

代理和来源设置位于偏好设置。软件尚未提供自建国内 CDN，可使用自定义镜像、代理和本地导入。镜像文件必须符合固定制品的摘要或签名。

Composer 从 getcomposer.org/versions 发现稳定版，读取该版本 .sha256sum 后验证 PHAR。下载使用应用代理，不自动更改用户项目的 Packagist 仓库设置。

运行时目录和额外 JSON 源格式见 [自动目录](docs/automatic-catalogs.md)。普通版本发布无需重新编译客户端，上游页面结构、安装协议变化可能需要更新适配器。Linux 默认不连接 PHP Windows、redis-windows 等 Windows 专用目录，可配置支持 `os: "linux"` 的额外目录。

## 开发、构建与测试

需要 Go 1.24+、Node.js 20+。Windows 构建需要 Windows 10/11 x64 和 WebView2 Runtime；Linux 构建需要 GTK 3、WebKit2GTK 4.0、C 编译器和 pkg-config（Ubuntu/Debian 安装 `libgtk-3-dev libwebkit2gtk-4.0-dev build-essential pkg-config`）。

Windows 首次在 frontend 目录执行 `npm.cmd ci`，然后运行 `scripts/build.ps1`。Linux 执行 `bash scripts/build.sh`。统一脚本会编译前端、命令入口、系统服务托管程序和桌面程序。

Windows 生成发行包使用 `scripts/package.ps1 -Version 0.1.0`，同时输出当前用户安装程序、Portable ZIP 和 SHA-256 清单。Linux 使用 `bash scripts/package-linux.sh --version 0.1.0` 输出 `PHPanel-0.1.0-linux-x64.tar.gz` 和 SHA-256 清单。构建采用独立临时工程，保留当前 `build/bin` 及环境数据。详见 [打包说明](docs/packaging.md)。

正式测试源码集中在 tests；Go 包内测试通过官方 overlay 映射到对应包，不复制产品代码。Windows 运行 `tests/run.ps1 -Vet`，真实组件集成测试的设置方法见 [测试说明](tests/README.md)。

历史探测程序、计划文档、测量快照、旧构建及测试下载不属于发行内容，不保存在仓库。

## 限制

Redis 在 Windows 使用经过校验的社区 Windows 发行版，在 Linux 使用导入的 ELF 构建。当前 Windows 构建针对 Windows x64，Linux 构建针对 Linux x64。PHP 以应用管理的进程运行；Nginx、Redis、MySQL 默认由面板管理，可以按需注册为系统服务。

Linux 版暂不内置在线运行时下载目录，需要导入 ZIP、tar、tar.gz 或 tar.xz 安装包，或配置自定义目录；Linux 暂不启用系统托盘，在线 PECL 预编译二进制目录仅适用于 Windows。详情见 [Linux 版本](docs/linux.md)。

Swoole 6.3.0 提供 PHP 8.2–8.5 的 Windows 原生构建，支持协程 HTTP 服务及客户端等 API。传统 `Swoole\Server`、`Swoole\Http\Server`、`Swoole\WebSocket\Server` 和 `Swoole\Process` 等功能不可用；依赖这些功能的项目应使用 WSL2、Docker 或 Linux。详见 [Swoole 官方 Windows 支持说明](https://github.com/swoole/swoole-src/blob/master/docs/windows-native-support.md)。

默认使用软件渲染减少面板 GPU 开销，可用 `PHPANEL_SOFTWARE_RENDERING=0` 恢复硬件加速。Windows WebView2 内存包含多个进程，不能只用主进程数字代表整个应用。
