# Windows 发行包

在 Windows x64 项目目录执行 `scripts/package.ps1`。默认从源码重新构建，并在独立临时工程中编译，不覆盖 `build/bin` 内正在运行的面板、辅助程序或环境数据。

## 命令

同时生成安装程序、Portable 和 SHA-256 校验文件：

```powershell
.\scripts\package.ps1 -Version 0.1.0
```

只生成 Portable：

```powershell
.\scripts\package.ps1 -Version 0.1.0 -Target Portable
```

只生成安装程序，显式指定 NSIS 编译器：

```powershell
.\scripts\package.ps1 -Version 0.1.0 -Target Installer -NSISPath 'C:\Program Files (x86)\NSIS\makensis.exe'
```

复用已构建程序，不重新编译前端和主程序：

```powershell
.\scripts\package.ps1 -Version 0.1.0 -SkipBuild
```

此方式使用 `build/bin` 的三个 EXE，只复制程序文件；不会复制其中的数据库、实例、网站、下载缓存、状态文件或本机目录记录。`-SkipBuild` 不更改已有 EXE 的版本信息。

`-OutputDirectory` 默认 `dist`，支持绝对路径；`-BinariesDirectory` 可指定已构建的三个 EXE 所在目录。版本使用 `主版本.次版本.修订版本` 格式。

## 构建依赖

- Go 1.24+、Node.js 20+，以及项目已安装的前端依赖（首次在 `frontend` 运行 `npm.cmd ci`）。
- Wails CLI 2.11.0。脚本优先使用 PATH 中的 `wails`；没有时，可从已缓存的 Wails 模块编译临时 CLI。缓存不存在时，先执行 `go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0`。
- 安装程序需要 NSIS 3。优先使用 `-NSISPath`，然后检查 PATH、项目内 `.tools/nsis/Bin/makensis.exe` 和常见安装目录；缺失时明确失败，Portable 不需要 NSIS。

脚本不会自动下载或安装 NSIS，不会运行生成的安装包。临时工程结束后自动清理，Go 编译缓存位于 `.build/go-cache`，发行产物保存在 `dist`。

当前工作区已保留项目本地的 NSIS 3.04 编译器，默认命令可直接使用。它来自 Electron 构建工具发布的 `nsis-3.0.4.1` 工具包，仅作为本地构建依赖，不包含在发行包或 Git 仓库中。换电脑或新检出项目时需自行安装 NSIS 3，或通过 `-NSISPath` 指定编译器。

## 产物

应用图标使用 `build/windows/icon.ico`，主程序、任务栏、托盘以及安装和卸载程序共用这套图标。`build/appicon.png` 是 Wails 的高清图标源，`build/appicon.svg` 保留矢量原稿。更新图标后需要重新构建；`-SkipBuild` 会继续使用已有 EXE 中的图标。

```text
dist/
  PHPanel-0.1.0-windows-x64-setup.exe
  PHPanel-0.1.0-windows-x64-portable.zip
  PHPanel-0.1.0-windows-x64-SHA256SUMS.txt
```

安装包和 Portable 均包含三个 EXE 与 README，不包含 `docs` 目录；包内 README 的文档链接指向 GitHub 在线文档。Portable 额外包含 `portable.flag`。解压后运行 PHPanel.exe，环境数据默认位于 EXE 旁；有便携标记时，WebView2 浏览器缓存也默认位于数据目录的 `state/webview2`。显式的 `PHPANEL_DATA_DIR` 和 `PHPANEL_WEBVIEW_PROFILE_DIR` 设置仍优先。

## 安装与卸载

安装程序默认安装到当前用户 `%LOCALAPPDATA%\Programs\PHPanel`，使用 HKCU 卸载注册和当前用户快捷方式，不要求整机管理员安装。系统服务管理仍使用面板内的 UAC 授权流程。

升级前检查目标目录中的程序是否仍在运行或不可写；需要用户退出面板，并停止使用该目录的系统服务和 PHP 托管程序。安装器不直接结束进程。

卸载前检查是否仍有使用该程序目录的 PHPanel 系统服务，存在时要求先在面板中停止并注销。卸载只删除明确列出的程序文件及快捷方式，保留环境、数据库、网站和缓存；旧版本安装时留下的 `docs` 目录也会保留。当前用户的安装目录 CLI PATH 条目，以及指向此 EXE 的登录启动项会清理，其它条目保留。

## WebView2 与国内网络

默认安装程序内含 Wails SDK 的 Microsoft WebView2 在线引导程序。已安装 Runtime 时跳过；缺失时调用引导程序下载并安装，失败会停止安装并提示。

网络受限或需要离线发行时，下载 Microsoft 官方 x64 Evergreen Standalone Installer，传给 `-WebView2InstallerPath`：

```powershell
.\scripts\package.ps1 -Version 0.1.0 -WebView2InstallerPath 'D:\Installers\MicrosoftEdgeWebView2RuntimeInstallerX64.exe'
```

Portable 依赖本机 WebView2 Runtime，不自动执行依赖安装程序。

## 验证范围

生成过程验证构建命令与编译器返回码，输出版本对应的 SHA-256 清单。单元测试覆盖便携缓存目录、卸载保护与 PATH 保留。`tests/release/package.ps1` 验证发布文件、运行数据隔离、排除 `docs` 目录、包内 README 的在线文档链接，以及重复打包后的校验清单刷新：

```powershell
.\tests\release\package.ps1
```

发行验证可以只读解压 ZIP/NSIS 检查文件内容及版本；完整的安装、升级、卸载和 WebView2 依赖安装需在干净的 Windows 测试环境中验证。


## Linux 发行包

Linux x64 使用 `bash scripts/package-linux.sh --version 0.1.0` 构建。Ubuntu 22.04 上需安装 Go 1.24+、Node.js 20+、Wails CLI 2.11.0、`build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.0-dev`。

```bash
bash scripts/package-linux.sh --version 0.1.0
```

产物为 `dist/PHPanel-0.1.0-linux-x64.tar.gz` 与 `PHPanel-0.1.0-linux-x64-SHA256SUMS.txt`。归档包含 `PHPanel`、`phpanel-cli`、`phpanel-service`、`README.md` 和 `portable.flag`；不包含 docs 和运行数据。Linux 归档是便携式分发，解压到用户可写目录即可运行和自动更新。更多说明见 [Linux 版本](linux.md)。

## 应用自动更新

正式构建时传入的 `-Version` 必须与 `frontend/package.json` 中的 `version` 一致，客户端据此判断版本新旧。推送一个对应版本的 `v*` 标签后，`.github/workflows/release.yml` 会生成并上传安装版、便携版和 SHA-256 清单；不要重命名这些资产，客户端按固定名称匹配并通过清单校验下载文件。

偏好设置的「关于」页集中显示当前版本和项目 GitHub 入口。默认开启自动检查并下载更新：程序启动后检查一次，此后每 6 小时检查稳定版。手动检查只下载用户确认的更新；自动模式下载并校验完成后仍会等待用户确认重启，不会在未确认时关闭正在使用的服务。安装期间不会修改组件实例、网站配置或数据目录。

- 安装版使用 `PHPanel-<版本>-windows-x64-setup.exe`，退出后静默安装并重新打开。
- 便携版使用 `PHPanel-<版本>-windows-x64-portable.zip`，只替换 `PHPanel.exe`、`phpanel-cli.exe` 和 `phpanel-service.exe`，保留 `portable.flag`、运行环境和数据。
- Linux 使用 `PHPanel-<版本>-linux-x64.tar.gz`，只替换 `PHPanel`、`phpanel-cli` 和 `phpanel-service`，保留 `portable.flag`、运行环境和数据。
- 从源码或构建目录直接运行属于开发运行方式。它仍可检查版本和查看发行说明，自动安装按钮会引导到 GitHub 发行页。
- 更新包先写入临时 `.part` 文件，大小和 SHA-256 均匹配发行清单后才可安装。失败时临时更新进程会重新打开旧版本并保存原因，关于页可重新下载或重试。
- 草稿和预发布版本不会用于稳定版自动更新。如果系统服务仍占用安装目录中的程序文件，更新会失败并保留旧版；停止并注销占用这些文件的系统服务后重试。
