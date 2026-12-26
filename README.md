# NetWatch · 网络质量记录仪

面向 Windows 的本地桌面应用。打游戏或开会时突然卡顿，事后可以找到具体时间，查看当时的网关延迟、两个目标的响应和系统域名解析结果。记录保存在本机。

**[下载最新版本](https://github.com/freshman-sustc/NetWatch/releases/latest)**　·　[中文快速指南](docs/QuickStart.txt)　·　[深色界面](docs/dark.png)

![网络概览，使用模拟数据展示延迟趋势和异常列表](docs/overview.png)

*截图使用模拟数据。首次启动后从空白记录开始。*

## 开始记录

1. 从 Releases 下载 Windows x64 压缩包，解压后双击 `NetWatch.exe`。程序使用 [Microsoft Edge WebView2 运行时](https://developer.microsoft.com/en-us/microsoft-edge/webview2/)，无需另外安装 Go 或 Node.js。
2. 启动后每 5 秒采样一次。默认将数据保留 30 天。点右上角关闭按钮会收进系统托盘，单击托盘图标或再次打开程序即可恢复。
3. 在「网络概览」切换 15 分钟、1 小时、24 小时或 7 天。点击图例可叠加备用目标和 DNS 曲线。长时段显示分组平均值，同时保留主目标峰值和丢包标记。
4. 在「异常事件」按类型或日期筛选。点一条事件，查看它前后各 30 秒的采样。再点采样可以看到当时的 IP、阈值和 TCP 复核结果。
5. 选择「导出报告」生成可离线打开和打印的 HTML，或用 CSV 分析原始数据。用「退出程序」结束采样。重新启动会自动恢复监测。

应用没有开机启动项和后台系统服务。Windows 桌面发行包未做代码签名，可以用 PowerShell 的 `Get-FileHash .\NetWatch.exe -Algorithm SHA256` 对照同一发行版的 `SHA256SUMS.txt`。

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
- **DNS**测试系统解析耗时，结果可能来自缓存。**Wi-Fi 信号**仅在主目标所用无线网卡支持 [Windows 实时连接质量接口](https://learn.microsoft.com/en-us/windows/win32/api/wlanapi/ne-wlanapi-wlan_intf_opcode) 时显示百分比。VPN、虚拟网卡、有线连接或旧系统可能没有此值。程序不扫描周边热点，不记录 SSID 或 BSSID。

## 网络与本机数据

| 项目 | 默认值 |
| --- | --- |
| 主目标 / 备用目标 | `223.5.5.5` / `119.29.29.29`，可改为允许探测的两个不同 IPv4 地址 |
| 网关 | 由主目标的 [路由接口](https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getbestinterfaceex) 自动检测，也可手动指定 |
| 系统域名解析 | `www.qq.com`，可更换 |
| 采样 / 超时 / 高延迟 | 5 秒 / 1500 毫秒 / 150 毫秒 |
| 记录目录 | `%LOCALAPPDATA%\NetWatch`，设置页显示实际路径 |
| 便携模式 | 在程序旁新建空文件 `NetWatch.portable`，重启后使用旁边的 `NetWatch-data` 文件夹 |

应用会向配置的目标发起探测请求，无账号、无遥测上传，不在本机开放服务端口。SQLite 数据库保留采样时使用的目标和网关地址。两种存储模式的数据独立，切换时不会自动复制。备份前请完全退出，复制 `netwatch.sqlite` 和同名前缀的附属文件。

HTML 报告省略探测地址和域名，包含统计、趋势、异常分布和最近 100 条事件。CSV 导出所选时段的全部采样，包含 IP、网关、域名，分享前请自行核对。日期筛选使用本机时区，暂停和程序关闭期间没有数据。

## 从源码构建

在 Windows x64 上使用 Go 1.26.6、Node.js 24、npm 和 PowerShell。仓库中已固定 Go 和 npm 依赖，无需全局安装 Wails CLI。

```powershell
git clone https://github.com/freshman-sustc/NetWatch.git
Set-Location NetWatch
.\scripts\build.ps1 -UITest
```

构建脚本依次安装依赖、编译前端、运行检查、嵌入 Windows 资源，生成 `build\NetWatch.exe`、发行压缩包和校验文件。`-UITest` 额外用已安装的 Edge 运行 Playwright 测试。使用 Chrome 时可设置 `$env:NETWATCH_BROWSER='chrome'`。测试只读打包资源，无需启动本地服务器。若已安装依赖可加 `-SkipInstall`。

```powershell
# 离线测试与一周数据量的基准测试
go test ./internal/monitor -count=1
go test ./internal/monitor -bench Week -benchmem

# 可选，向默认公网目标发送一次真实探测
$env:NETWATCH_LIVE_TEST='1'
go test ./internal/monitor -run TestLiveProbe -count=1 -v
```

代码按职责划分为 `internal/monitor`（采样、事件、SQLite 和报告）、`main.go` 与 `bindings.go`（Windows 生命周期、托盘和桌面接口）、`ui/src`（React 界面）和 `ui/e2e`（隔离的模拟测试）。第三方许可汇总在发行包的 `THIRD-PARTY-NOTICES.txt`。
