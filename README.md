# NetWatch · 网络质量记录仪

NetWatch 是一款在 Windows、macOS 和 Linux 上运行的中文桌面应用。开会或打游戏时突然卡顿，事后可以按时间回看网关、两个外网目标和域名解析的响应，定位问题可能发生在哪一段。所有记录保存在本机。

**[下载最新版本](https://github.com/freshman-sustc/NetWatch/releases/latest)**　·　[中文快速指南](docs/QuickStart.txt)　·　[网络概览](docs/overview.png)　·　[深色界面](docs/dark.png)

![三层监测，使用模拟数据对照局域网、直连和代理的响应](docs/layers.png)

*截图使用模拟数据。首次启动后从空白记录开始。默认开启系统路由探测和实体网关 Ping，直连及代理 HTTPS 测试均需主动开启。*

## 下载和安装

在 [Releases](https://github.com/freshman-sustc/NetWatch/releases/latest) 里按系统选择文件。一般的 Intel 或 AMD 电脑选 x64，ARM 电脑选 arm64。Mac 只需下载一个通用包。

| 系统 | 文件名后缀 | 如何打开 |
| --- | --- | --- |
| Windows 10 / 11 | `windows-x64.zip` 或 `windows-arm64.zip` | 解压后双击 `NetWatch.exe`，需要 [Microsoft Edge WebView2 运行时](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) |
| macOS 13+，Apple 芯片和 Intel | `macos-universal.zip` | 解压后将 `NetWatch.app` 拖到「应用程序」 |
| Ubuntu 24.04 桌面 | `linux-x64.deb` 或 `linux-arm64.deb` | 双击安装，或在下载目录使用 `sudo apt install ./完整文件名.deb`，从应用菜单打开 |
| 兼容的 Linux 桌面 | `linux-x64.tar.gz` 或 `linux-arm64.tar.gz` | 解压到单独的文件夹，在其中运行 `./netwatch`。需要兼容的 glibc、GTK 3、WebKitGTK 4.1、iproute2 和 iputils-ping |

发行包无需 Go、Node.js 或额外数据库。Windows 程序未做发行者签名，macOS 仅使用临时签名，未通过 Apple 公证。系统可能阻止启动，请遵循设备的安全策略。可以对下载文件运行 `Get-FileHash`（PowerShell）、`shasum -a 256`（macOS）或 `sha256sum`（Linux），与同一发行版的 `SHA256SUMS.txt` 核对。

**升级到 v1.2.0**　先用「退出程序」完全退出旧版，再备份数据目录并替换应用。首次运行会自动升级 v1.0 / v1.1 的数据库，保留历史记录与设置。旧版无法直接读取新版数据库，降级需要原备份。便携模式请保留标记文件和数据目录。

## 开始记录

1. 打开应用后默认每 5 秒采样一次，保留最近 30 天。可以在「监测设置」里更换目标、采样间隔或保留天数。
2. 默认关闭窗口后继续监测。从 Windows 或 Linux 托盘、macOS 菜单栏恢复窗口。Linux 桌面没有托盘时会最小化到任务栏。在设置中关闭后台监测后，关闭窗口就会退出。
3. 在「网络概览」切换 15 分钟、1 小时、24 小时或 7 天。点击图例可叠加备用目标和 DNS 曲线。长时段显示分组平均值，同时保留主目标峰值和丢包标记。
4. 在「异常事件」按类型或日期筛选。点一条事件，查看它前后各 30 秒的采样。再点采样可以看到当时的 IP、阈值和 TCP 复核结果。
5. 选择「导出报告」生成可离线打开和打印的 HTML，或用 CSV 分析原始数据。用「退出程序」结束采样。重新启动会自动恢复监测。

应用不设置开机启动项，也不安装后台系统服务。请以普通用户身份运行。若系统询问本地网络访问权限，这项权限用于探测本地网关。

## 三层监测与全局代理

使用系统代理、TUN 或 VPN 时，先查看「三层监测」中的路径提示。原有「网络概览」继续按系统路由对两个目标发送 Ping，路由网关可能来自虚拟网卡。三层监测独立采样，默认间隔 30 秒，可调为 15 至 300 秒。

| 路径 | 测量过程 | 如何判读 |
| --- | --- | --- |
| 局域网 | 识别活动以太网或 Wi-Fi 接口和 IPv4 默认路由，从相应源地址 Ping 实体网关 | 观察本机到路由器的往返耗时和信号，部分网关会限制 ICMP |
| 直连互联网 | 对目标域名使用系统解析，检查公网 IPv4，绑定实体网卡和源地址，新建 HTTPS 连接 | 查看直连测试目标是否可达。不能绑定或只有代理合成地址时显示「无法确认」 |
| 代理访问 | 连接指定的本机端口，经 HTTP CONNECT 或 SOCKS5 向同一网址新建 HTTPS 连接 | TCP 建连只测到本机代理。代理协商、TLS 和首字节反映更多环节，无法由此独立测出远端节点的 Ping |

在「三层监测 → 路径设置」中，可分别开启三条路径。按代理软件中的实际协议和端口填写 `http://127.0.0.1:7890` 或 `socks5://127.0.0.1:1080`。仅支持本机回环地址和无需认证的代理，端口连接失败时不会回退直连。可以手动填写线路备注。代理软件可能按规则自行选择出口。

**直连测试可能绕过代理，使目标看到真实出口 IP。** 只想验证代理访问时，保持直连关闭。程序不改动系统代理、DNS 和路由。透明转发、系统 DNS 或上游策略仍可能影响实际出口。虚拟机、容器、仅 IPv6、无网关或网卡权限受限的环境可能无法确认实体链路。

### 对比耗时和成功率

- 直连与代理共用一个公开 HTTPS 网址，预填 `https://1.1.1.1/`。可以换成允许探测、支持 HEAD 的测试站点。仅支持 443 端口，勿填写任何敏感路径。使用 IP 地址时跳过 DNS。代理侧域名解析由代理处理。
- 每轮并行测量，每条路径使用全新连接，HTTPS 最多等待 8 秒。只请求响应头，校验证书，不跟随跳转。HTTP 2xx 和 3xx 计为成功。403、405 或 5xx 表明收到了响应，建议检查目标站点的访问策略或服务状态。
- 首字节时间从本次请求开始累计，已包含解析、建连、代理协商和 TLS。等待响应取扣除上述已测阶段的估算值。平均差值只对同一轮均成功的请求计算，正值表示代理较慢。不同出口可能连到不同 CDN 服务器。
- 成功率排除未开启及无法确认的轮次。平均耗时、峰值只统计成功记录，抖动使用相邻连续成功结果的耗时差绝对值均值。近期波动提示以同一采样片段前 5 至 10 轮连续成功结果的中位数为基准，当前值至少翻倍且增加 20 ms（网关）或 100 ms（HTTPS）时提示。
- 「失败与恢复」按路径列出时段内最近 30 段失败和首次观测到的恢复时间。「逐轮记录」显示最近 60 轮，点开可查看各阶段。更换设置、切换接口、暂停或长时间无采样时断开连续记录。时段统计包含该时段内全部配置，配置变化时会提示。

| 现象 | 排查顺序 |
| --- | --- |
| 网关耗时先升高 | 对比有线连接、Wi-Fi 信号与路由器负载 |
| 直连正常，代理端口连不上 | 先核对代理是否启动、端口与协议 |
| 端口可达，代理协商失败 | 检查代理的规则、认证要求和上游连接 |
| 代理成功，直连请求失败 | 对照直连 DNS、网络策略和目标可达性 |
| 两条 HTTPS 路径都失败，网关正常 | 比较失败阶段，换一个支持 HEAD 的测试地址，排除目标自身问题 |

## 怎样判断一次卡顿

| 现象 | 可优先检查 |
| --- | --- |
| 网关和主目标同时升高 | 本机负载、无线干扰、路由器，尝试有线对照 |
| 网关稳定，只有主目标丢包 | 到该目标的路径或 ICMP 限速，换一个目标交叉验证 |
| 两个 Ping 都失败，TCP 仍成功 | 网络策略可能限制了 ICMP |
| 主目标正常，域名解析失败 | 先用另一个域名复测，再检查系统解析配置 |
| 连续探测中断 | 结合网关结果，检查本机、上游链路及目标服务可用性 |

### 统计口径

- **当前延迟**取主目标的 [IPv4 ICMP Echo](https://learn.microsoft.com/en-us/windows/win32/api/icmpapi/nf-icmpapi-icmpsendecho) 往返时间。平均值和峰值只计算有响应的采样。小于 1 毫秒的结果可能显示为 0。
- **平均抖动**是相邻两次有效主目标延迟之差的绝对值均值。丢包、暂停、休眠、重启、配置变化和长采样间隙会切断相邻关系。
- **主目标丢包率**用主目标未回复次数除以主目标探测总数。备用目标与 TCP 复核不会改善这个数字。
- **探测中断**需要主、备目标的 Ping 同时失败，且两个目标的 TCP 443 连接均失败，连续两轮才计一次。计时从第一次失败开始，恢复时结束。仍在进行的中断只计到最后一次失败。中断是探测结果，无法单独确定故障归属。
- **事件列表**每轮按双目标无响应、主目标丢包、解析失败、高延迟的顺序选择一种主要状态。相同的连续状态会合并。网关或备用目标单独不回包时保留原始数据。按小时分布使用事件的本地起始时间。历史时段会包含与之重叠的事件，中断累计时间仅计算重叠部分。
- **DNS**测试系统解析耗时，结果可能来自缓存。
- **Wi-Fi 信号**在系统能提供数据时显示。概览使用主目标路由，三层监测使用识别出的实体网卡。Windows 读取连接质量，macOS 和 Linux 根据当前接口的 RSSI 估算百分比。不同平台的百分比不宜直接比较。程序不扫描周边热点，不记录 SSID 或 BSSID。

## 网络与本机数据

| 项目 | 默认值 |
| --- | --- |
| 主目标 / 备用目标 | `223.5.5.5` / `119.29.29.29`，可改为允许探测的两个不同 IPv4 地址 |
| 网关 | 从主目标的路由自动检测，也可手动指定。隧道或直连路由可能没有 IPv4 网关 |
| 系统域名解析 | `www.qq.com`，可更换 |
| 采样 / 超时 / 高延迟 | 5 秒 / 1500 毫秒 / 150 毫秒 |
| Windows 数据 | `%LOCALAPPDATA%\NetWatch` |
| macOS 数据 | `~/Library/Application Support/NetWatch` |
| Linux 数据 | `$XDG_DATA_HOME/netwatch`，未设置时为 `~/.local/share/netwatch` |
| 便携模式 | 在可写文件夹的程序旁新建空文件 `NetWatch.portable`，重启后使用旁边的 `NetWatch-data`。macOS 标记放在 `.app` 外面，Linux 使用解压版 |

应用会向配置的目标发起探测请求，无账号、无遥测上传，不在本机开放服务端口。SQLite 数据库保留采样时使用的目标和网关地址。两种存储模式的数据独立，切换时不会自动复制。备份前请完全退出，复制 `netwatch.sqlite` 和同名前缀的附属文件。

HTML 报告省略地址、网卡名称、域名和备注，包含统计、趋势、异常分布、最近 100 条系统路由事件及三层汇总。普通 CSV 包含 IP、网关和域名。三层 CSV 导出每轮各阶段耗时及结果，包含网卡名、网关、网址、本机代理地址和线路备注。以上字段也保存在本地数据库中，分享前请核对。日期筛选使用本机时区，暂停和程序关闭期间没有数据。

## 从源码构建

使用 Go 1.26.6、Node.js 24 和 npm，仓库中已固定 Go 和 npm 依赖，无需全局安装 Wails CLI。各平台的构建脚本会执行前端编译、Go 检查和测试，在 `build/release` 生成发行包。

**Windows** 使用 PowerShell，默认构建本机架构。`-Arch arm64` 可交叉构建 ARM64，`-SkipInstall` 可复用已安装的 npm 依赖。

```powershell
git clone https://github.com/freshman-sustc/NetWatch.git
Set-Location NetWatch
.\scripts\build.ps1 -UITest -NativeUITest
```

`-UITest` 用已安装的 Edge 运行 Playwright 测试。使用 Chrome 时可设置 `$env:NETWATCH_BROWSER='chrome'`。`-NativeUITest` 还会打开打包后的应用检查真实 WebView，要求架构与本机一致。

**macOS** 需 Xcode 命令行工具。在仓库根目录运行 `bash scripts/build-unix.sh --check-ui`。脚本编译两种架构，合并后对应用包作临时签名并校验。

**Ubuntu 24.04** 使用本机架构构建，桌面自检在虚拟显示器上执行。

```bash
sudo apt-get install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
  desktop-file-utils iproute2 iputils-ping xvfb xauth dbus-x11 fonts-noto-cjk
bash scripts/build-unix.sh --check-ui
```

### 测试

[跨平台构建流程](.github/workflows/build.yml) 仅在手动触发时运行。`--self-test` 使用回环地址和临时数据库验证探测、统计、三层失败与恢复、HTML 和两类 CSV。`--check-ui` 通过真实桌面引擎载入临时样本，验证趋势曲线、异常事件、三张路径卡片、HTTPS 分段和历史记录。两者都不修改日常监测数据。Go 测试还包含本地 HTTPS、HTTP CONNECT、SOCKS5、错误证书、代理中断、绑定和设置迁移测试。

```powershell
# 离线测试与一周数据量的基准测试
go test ./internal/monitor -count=1
go test ./internal/monitor -bench Week -benchmem

# 可选，向默认公网目标发送一次真实探测
$env:NETWATCH_LIVE_TEST='1'
go test ./internal/monitor -run TestLiveProbe -count=1 -v
```

`internal/monitor` 负责采样、事件、SQLite 和报告。`main.go`、`bindings.go` 和 `desktop_*.go` 负责应用生命周期、平台集成和桌面接口。React 界面与隔离测试分别在 `ui/src` 和 `ui/e2e`。第三方许可随包提供，macOS 位于应用资源目录，Debian 包位于 `/usr/share/doc/netwatch/copyright`。
