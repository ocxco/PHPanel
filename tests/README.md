# 测试

正式单元测试和集成测试源码集中保存在本目录。Go 的同包单元测试需要访问未导出的实现，因此运行脚本使用 Go 官方 `-overlay` 功能，把这里的源码映射到对应包的虚拟测试文件位置；不会复制或修改产品源码。

- `app/`：桌面程序的数据位置及管理员重启测试。
- `panel/`：服务管理、下载与校验、配置、扩展、网站、端口和命令行工具测试。
- `go.mod` 仅将测试源目录隔离出父模块的默认包遍历，实际测试仍编译父项目模块。

运行全部单元测试与静态检查：

```powershell
.\tests\run.ps1 -Vet
```

按名称筛选：

```powershell
.\tests\run.ps1 -Filter 'TestManagedUserPath|TestInstancePort'
```

Linux 环境使用 `tests/run.sh`（需要 `python3` 生成 overlay），例如只运行 Linux 平台测试：

```bash
bash tests/run.sh -run 'TestLinux' -v
```

Linux 平台测试覆盖 tar/tar.gz/tar.xz 导入、ELF 校验、systemd 单元、XDG 登录启动、Linux PATH 文件和归档自动更新。

可选真实组件集成测试使用隔离目录，禁止使用用户实例做删除/改端口测试。设置环境变量指向相应可信安装包或本地测试文件后运行：

```powershell
$env:PHPANEL_NATIVE_PACKAGES_DIR = 'D:\workspace\PHPanel\build\bin\packages'
$env:PHPANEL_SMOKE_ARCHIVES_DIR = 'D:\test-artifacts'
$env:PHPANEL_COMPOSER_FIXTURE = 'D:\test-artifacts\composer.phar'
$env:PHPANEL_CLI_HELPER = 'D:\workspace\PHPanel\build\bin\phpanel-cli.exe'
.\tests\run.ps1 -Integration -Filter 'TestNativeComposerInstallAndCLISelection|TestNativePHPPortChangeWithNginx' -Timeout '3m'
```

测试文件缺失时相应测试会跳过。仓库不保留历史测试下载、解压目录、测量快照或临时验证程序。

Swoole 真实安装测试使用 `PHPANEL_NATIVE_PACKAGES_DIR` 中的 PHP 8.3.36-1、8.4.27-1、8.5.12-1，只操作它们的临时副本。在 `PHPANEL_EXTENSION_FIXTURES_DIR` 放置官方 NTS x64 包，分别命名为 `swoole-8.3-6.3.0.zip`、`swoole-8.4-6.3.0.zip`、`swoole-8.5-6.3.0.zip`，运行 `tests/run.ps1 -Integration -Filter '^TestNativeSwooleExtension$' -Timeout '3m'`。测试核对内置 SHA-256，并验证 CLI 加载、明确重启后的 FastCGI 状态及面板重开后的安装记录。

通用扩展缓存及取消测试使用同一目录中的 PHP 8.5.12-1 临时副本，运行 `tests/run.ps1 -Integration -Filter '^TestNativeGenericExtension'`。设置 `PHPANEL_LIVE_CATALOG_TEST=1` 后运行 `tests/run.ps1 -Integration -Filter '^TestLiveGenericPHPExtension$' -Timeout '3m'`，会在线发现未登记到内置元数据/制品种子中的 MongoDB 和 YAML，并安装 YAML，验证首次官方 HTTPS 下载后记录摘要、CLI/FastCGI 加载和重开后的缓存记录。

管理员重启测试验证 Windows `runas` 参数、握手事件、等待旧进程退出、授权取消与失败时保留旧面板、重复请求限制和数据目录探测。测试不会实际调用 UAC、关闭当前应用或创建管理员进程。

系统服务托管程序的真实组件测试使用一个外部 JSON 安装包清单，数组必须包含 Nginx、Redis、MySQL 三个对象，每个对象包含 `Component`、`Version`、`Archive`（ZIP 绝对路径）和 `SHA256`（可信文件摘要）。设置 `PHPANEL_SERVICE_FIXTURES` 指向此清单，再运行 `tests/run.ps1 -Integration -Filter '^TestNativeSystemServiceHostLifecycle$' -Timeout '5m'`。测试会验证实际 SCM 服务处理器的启动与停止行为，并确认组件在面板退出后仍运行；不会向 Windows 注册真实系统服务，也不需要管理员权限。

PHP 联动测试使用相同格式的安装包清单，但依次包含 Nginx、PHP 第一版本、PHP 第二版本。设置 `PHPANEL_LINK_FIXTURES` 指向该清单，`PHPANEL_LINK_HELPER` 指向已编译的 `phpanel-service.exe`，运行 `tests/run.ps1 -Integration -Filter '^TestNativeNginx(PHPLinkAndReuse|ServicePHPLinkSurvivesGUIAndNginxStop)$' -Timeout '4m'`。测试使用隔离目录，验证多版本网站 HTTP 200、原进程复用、后台 PHP 扩展重启、面板退出及停止 Nginx 后保留 PHP、按启动归属一起停止。

扩展发布通道：`TestPHPExtensionReleaseVersions`、`TestPECLPrereleaseSourceIdentity`、`TestPECLDiscoveryReleaseChannels`、`TestXdebugDiscoveryReleaseChannels` 覆盖版本分类排序、官方 RC 目录与文件名大小写差异、通道过滤及来源校验。`TestNativeExtensionReleaseChannelCache` 验证默认稳定版、通道缓存隔离、离线回退与持久化。`TestLiveRedisReleaseChannelPHP86` 需要 `PHPANEL_LIVE_CATALOG_TEST=1` 及 PHP 8.6.0 原生包，在临时副本中实际发现、下载、安装 Redis RC，并检查 CLI/FastCGI 加载。
