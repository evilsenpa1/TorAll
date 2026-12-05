# TorAll

[Русский](README.md) | [English](README.en.md) | **中文**

一个开关：为 Ubuntu/Kubuntu 的全部流量开启或关闭透明 Tor。最终用户无需接触控制台、torrc 和 nftables。

**当前状态：M3/M4 已完成，M5 进行中。** 透明 Tor、CLI 和特权守护进程：`on`、`off`、`status`、`confirm`、`newnym`、`check`、`logs`、应急 `restore`；`--json`、man 手册页和 CI。通过 system D-Bus + polkit 在无需 sudo 的情况下进行管理；root 套接字仍作为 fallback。`.deb`（M4，amd64）已在 Ubuntu 26.04 的 systemd 容器中验证。基于 Wails v3 的 GUI 单独打包为 `.deb`：托盘、窗口、检查、设置以及防止误开启的保护。GUI 和托盘已在真实 KDE 环境（Ubuntu 26.04 + kubuntu-desktop，Plasma 6.6.7，X11）中验证；opt-in 自启动已在 systemd 容器中验证。在 GNOME 上，GUI 有意以无托盘的纯窗口模式运行（见下文「GNOME」）。仍待完成：stock Kubuntu/Plasma Wayland 和 HiDPI、系统通知、Tor Browser 模式以及 arm64。

应用会修改真实的 nftables 规则。开启前请阅读「回滚」一节。

---

## ⚠️ 如果网络中断——回滚

### 1. 标准回滚

```bash
sudo torall restore
```

它会做四件事：

1. 停止 `torall.service`，以免守护进程把规则重新加回来；
2. 删除表 `inet torall`；
3. 停止 `torall-tor.service`；
4. 清除 `/var/lib/torall/state.json` 和 `prev.json`。

### 2. 如果没有二进制文件或它已损坏

```bash
sudo systemctl stop torall
sudo nft delete table inet torall
sudo systemctl stop torall-tor
```

### 3. 脚本

```bash
sudo ./scripts/emergency-restore.sh
# 或者，在 install-dev.sh 之后：
sudo /usr/share/doc/torall/emergency-restore.sh
```

### 4. 如果图形界面无法使用

`Ctrl+Alt+F3`，登录并执行第 2 点中的命令。返回：`Ctrl+Alt+F2`（或 F1/F7）。

### 5. 重启

```bash
sudo reboot
```

nftables 规则只存在于内核中，重启后不会保留。默认情况下，`torall-tor` 和 `torall` 未加入自启动。应用不会修改 `/etc/resolv.conf` 和 sysctl。

重启后网络为直连。如果手动启动守护进程，它会发现新的 `boot_id`，将旧状态重置为 `off`，并且**不会**封锁网络。

如果用户开启了单独的「开机自启动」开关，系统会以另一种方式启动：`torall.service` 在 `network-online.target` 之前启动，应用 firewall，启动 Tor，执行检查，然后才进入 `ON`。在此期间其他应用已经被封锁。如果 Tor/检查出错，防护会自动回滚，网络随之开放。

### 6. 完全卸载开发版安装

```bash
sudo torall restore
sudo systemctl disable --now torall torall-tor 2>/dev/null || true
sudo rm -f /etc/systemd/system/torall*.service
sudo rm -f /usr/bin/torall /usr/bin/toralld
sudo rm -f /etc/dbus-1/system.d/org.torall.conf
sudo rm -f /usr/share/dbus-1/system-services/org.torall.Control1.service
sudo rm -f /usr/share/polkit-1/actions/org.torall.policy
sudo rm -f /usr/share/man/man1/torall.1
sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld 2>/dev/null || true
sudo rm -f /etc/apparmor.d/usr.bin.toralld
sudo rm -rf /etc/torall /etc/tor/torall /var/lib/tor/torall /var/lib/torall
sudo rm -rf /usr/lib/torall /usr/share/doc/torall
sudo systemctl daemon-reload
sudo systemctl reload dbus 2>/dev/null || true
```

### 应用会在磁盘上修改什么

| 路径 | 说明 | 是否影响网络？ |
|------|---------|--------------|
| `/etc/tor/torall/torrc` | Tor 配置 | 不会，除非 unit 已启动 |
| `/var/lib/tor/torall/` | Tor 的 DataDirectory | 不会 |
| `/etc/torall/config.json` | 设置 | 不会 |
| `/var/lib/torall/state.json`, `prev.json` | 守护进程状态 | 不会 |
| `torall-tor.service` | Tor 的 unit | 仅由守护进程启动 |
| `torall.service` | 守护进程的 unit | 默认未启用；opt-in 自启动 |
| `/var/lib/torall/autostart` | opt-in 自启动的 marker | 不会 |
| `/etc/systemd/system/multi-user.target.wants/torall.service` | enable 链接，仅在启用自启动时存在 | 不会 |
| `/usr/lib/torall/on-failure.sh` | OnFailure guard | 不会 |
| `/etc/dbus-1/system.d/org.torall.conf` | D-Bus policy | 不会 |
| `/usr/share/dbus-1/system-services/org.torall.Control1.service` | 按请求启动守护进程 | 不会 |
| `/usr/share/polkit-1/actions/org.torall.policy` | polkit 动作 | 不会 |
| `/etc/apparmor.d/usr.bin.toralld` | 守护进程的 AppArmor 配置文件 | 不会 |
| 表 `inet torall` | 内核中的 nftables 规则 | 会，可用一条命令删除 |

在 v1 中**不会触碰**：`/etc/tor/torrc`、`/etc/resolv.conf`、`/etc/systemd/resolved.conf`、`/etc/sysctl.d/*`。systemd 自启动默认不变；只有 GUI 中显式的 opt-in 开关才会改变它。

---

## 工作原理

```
torall (CLI) ── D-Bus + polkit (普通用户) ──┐
              └─ Unix socket 0600, uid 0 (root) ────────┤
                                                       ▼
                                              toralld (root, systemd)
                                              │
                          ┌───────────────────┼───────────────────┐
                          ▼                   ▼                   ▼
                  torall-tor.service    nftables inet torall   checks
                  (debian-tor)          (redirect + drop)      (exit IP,
                          │                                     DNS, IPv6)
                          ▼
                  ControlPort 127.0.0.1:9051
```

### 开启顺序

1. 准备 `/etc/tor/torall` 和 `/var/lib/tor/torall`（所有者为 `debian-tor`）。
2. 生成 torrc，并以 `debian-tor` 身份运行 `tor --verify-config` 进行校验。
3. 使用 `debian-tor` 的**真实** UID 生成 nftables 规则并应用。从这一秒起流量即被封锁——fail-closed。
4. 启动 `torall-tor.service` 并等待 bootstrap 达到 100%。
5. 通过 `check.torproject.org` 检查 exit IP、DNS 和 IPv6。如果检查不可用，则回滚开启操作：「无法确认」总比「希望它能工作」更好。
6. 进入 `PENDING_CONFIRM`。用户需在 60 秒内确认，否则自动回滚。
7. 只有确认之后才会进入 `ON`。

如果任一步骤失败，守护进程会停止 Tor 并移除规则，网络恢复。如果 Tor 在开启之后才挂掉——规则会保留，流量被封锁，状态变为 `DEGRADED`。

状态中的 `protected` 字段表示「没有直连泄漏」：规则表已加载。它并不意味着 Tor 可用——要看这一点请查看 `tor active`。在 `PENDING_CONFIRM` 期间防护已经生效，但仍需确认。

### 防止自我锁死

- 当检测到 SSH 会话时，`torall on` 会在没有 `--allow-remote` 的情况下拒绝工作。
- 60 秒确认：未确认则回滚。
- 如果守护进程崩溃，systemd 会先尝试重启它。`torall-restore.service` guard 会等待 30–35 秒，并检查守护进程是否真的在响应。如果已恢复——防护保留。如果没恢复——移除规则，以免用户完全没有网络。这是有意的折中：单次崩溃不会开放流量，持续 crash-loop 则会。
- `torall restore` 不依赖守护进程，也不依赖有效配置；如果守护进程没有正常停止，restore 会向它发送 SIGKILL。

---

## 命令

```bash
# 显示将要执行的操作。不会应用任何更改。
torall plan
torall plan --out /tmp/torall-plan
torall plan --json

# 检查环境（无需 root）
torall doctor
torall doctor --json

# 开启。在活动桌面上无需 sudo，通过 D-Bus/polkit。
torall on
torall on --yes          # 无需交互式确认
torall on --json --yes   # 机器可读输出，无提示
torall on --allow-remote # 有意通过 SSH 开启（通常需要 sudo）

# 状态
torall status
torall status --json

# 确认保持开启
torall confirm
torall confirm --json

# 请求 Tor 为新连接建立新链路
torall newnym
torall newnym --json

# 诊断：exit IP、DNS、IPv6、HTTP 延迟
torall check
torall check --json
torall logs -n 50
torall logs --json

# 关闭
torall off
torall off --json

# 应急清除全部（需要 root）
sudo torall restore
sudo torall restore --dry-run --json
```

`on` 在操作启动后立即返回，并打印最终状态。在交互式终端中它会询问 `Keep it? [y/N]`。使用 `--json` 时不会提问：没有 `--yes` 时命令会返回 `pending_confirm` 状态，决定需通过单独的 `torall confirm` 做出。

在 `--json` 模式下，stdout 只包含一个 JSON 文档；辅助消息和错误输出到 stderr。这对脚本和未来的 GUI 很方便。

安装的 man 手册页：`man torall`。

在活跃的本地桌面上，polkit 允许免密码管理（`allow_active=yes`）。通过 SSH 时会话处于非活跃状态，因此 D-Bus 调用会被拒绝；请使用本地控制台或 `sudo torall on --allow-remote`。root 始终可以使用 Unix 套接字：`sudo torall ...`。

可以显式选择传输方式：

```bash
torall status --dbus=system   # system bus + polkit
sudo torall status --dbus=none   # 仅 root 套接字（需要 root）
torall status --socket /tmp/torall.sock --dbus=none  # dry-run
```

### 更换链路

`torall newnym` 向 Tor 发送 `SIGNAL NEWNYM` 信号：

- 新连接将走新的链路；
- 已经打开的标签页/连接会保持旧链路，直到关闭它们或刷新页面；
- exit 可能保持不变——Tor 不保证使用不同的出口节点；
- Tor 本身会限制信号频率，因此 TorAll 设置了 10 秒的 cooldown。

这是手动操作。每隔几秒自动更换 IP 是有害的：会中断下载和登录，不保证新的 exit，增加负载，而且不会创造新的「身份」——cookies 和 fingerprint 保持不变。

---

## 从 .deb 安装（M4）

软件包通过 nfpm 构建。目前仅支持 `amd64`：

```bash
# 一次：安装 nfpm
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
export PATH="$(go env GOPATH)/bin:$PATH"

make package
make package-gui      # 在执行 make gui-build 之后，如果需要 GUI
ls dist/*.deb
sudo apt install ./dist/torall_0.2.0~dev0-1_amd64.deb \
                  ./dist/torall-gui_0.2.0~dev0-1_amd64.deb
```

`make package-all` 用一条命令构建 GUI 二进制文件和两个 `.deb`（需要 GTK4/WebKitGTK 开发包）。

默认版本为 `0.2.0~dev0-1`。发行版构建：`make package VERSION=0.2.0-1`。

`apt install` 会自动拉取依赖：`tor`、`nftables`、`polkitd`、`dbus`、`systemd`、`ca-certificates`、`apparmor`。

软件包会安装：

- `/usr/bin/torall`, `/usr/bin/toralld`
- `/usr/lib/systemd/system/torall*.service`
- `/etc/torall/config.json` (conffile)
- `/etc/dbus-1/system.d/org.torall.conf`
- `/usr/share/dbus-1/system-services/org.torall.Control1.service`
- `/usr/share/polkit-1/actions/org.torall.policy`
- `/usr/lib/torall/on-failure.sh`
- `/etc/apparmor.d/usr.bin.toralld`
- `/usr/share/man/man1/torall.1`
- `/usr/share/doc/torall/README.md`, `LICENSE`, `copyright`,
  `emergency-restore.sh`

`torall-gui` 还会安装：

- `/usr/bin/torall-gui`
- `/usr/share/applications/torall-gui.desktop`
- `/usr/share/icons/hicolor/scalable/apps/torall.svg`
- `/usr/share/man/man1/torall-gui.1`

软件包**不会**在开机时启用服务。守护进程通过 D-Bus activation 在首次请求时启动，因此不必手动执行 `systemctl start`：

```bash
torall doctor
torall status        # 第一次请求会启动 toralld
torall-gui           # 或从应用菜单启动
torall on
```

如果希望提前启动守护进程：

```bash
sudo systemctl start torall
```

默认情况下开机不会自启动：重启后守护进程不会运行，直到 GUI/CLI 请求它。可以通过单独的「开机自启动」开关启用；它默认关闭。

卸载：

- `sudo apt remove torall-gui` — 仅移除 GUI，`~/.config/torall/gui.json` 中的设置保留。
- `sudo apt remove torall` — 停止 units，移除表 `inet torall`，清除 state；conffile 和 Tor 数据保留。
- `sudo apt purge torall-gui torall` — 额外删除 `/etc/torall`、`/etc/tor/torall`、`/var/lib/torall`、`/var/lib/tor/torall`。

如果安装后 `torall on` 因 AppArmor 失败，请临时禁用该配置文件并报告错误：

```bash
sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld
```

### arm64

软件包目前只为 `amd64` 构建。`arm64` 尚未构建和测试：需要一位拥有 ARM 机器或 ARM 虚拟机的测试者。在 amd64 主机上运行 `make package ARCH=arm64` 会故意拒绝构建，以免打包他架构的二进制文件。在 ARM 上验证之后，我们会加入完整支持并运行同样的检查清单。

### GitHub Releases 与 CI

CI 在每次 push 时构建 `.deb`，并与 `SHA256SUMS` 一起放入 artifact（而不是 Releases）。GitHub Release 只在打 `v*` 标签时创建，例如 `v0.2.0-1`。这样向 `main` 的 `git push` 不会刷屏发布。

## 从源码安装（开发版）

```bash
make build
sudo systemctl stop torall 2>/dev/null || true
sudo ./packaging/install-dev.sh
sudo systemctl start torall
torall doctor
torall status        # 活动用户无需 sudo
torall on
```

`install-dev.sh` 会安装：

- `/usr/bin/torall`, `/usr/bin/toralld`
- `/etc/systemd/system/torall*.service`
- `/etc/torall/config.json`（如果文件尚不存在）
- `/etc/tor/torall/`
- `/etc/dbus-1/system.d/org.torall.conf`
- `/usr/share/dbus-1/system-services/org.torall.Control1.service`
- `/usr/share/polkit-1/actions/org.torall.policy`
- `/usr/lib/torall/on-failure.sh`
- `/etc/apparmor.d/usr.bin.toralld`
- `/usr/share/man/man1/torall.1`

它**不会**启动也**不会**启用服务，这由你来完成。如果 `dbus` 处于活动状态，脚本会重新加载 D-Bus 策略，并加载 AppArmor 配置文件。

## GUI（M5）

GUI 是一个独立的非特权进程，基于 Wails v3.1.0。它只通过 system D-Bus 与守护进程通信。

从 `.deb` 安装：

```bash
sudo apt install ./torall_0.2.0~dev0-1_amd64.deb ./torall-gui_0.2.0~dev0-1_amd64.deb
torall-gui
```

`torall-gui` 依赖 `torall`、`libgtk-4-1` 和 `libwebkitgtk-6.0-4`。应用会以 `TorAll` 的名称出现在 KDE 菜单中。

构建：

```bash
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev
make gui-build
make gui-run
# 或者一次构建两个 .deb：
make package-all
```

已具备的功能：

- 托盘：状态、开启/关闭、打开、检查、退出；
- 窗口：大开关、真实状态、确认、「检查防护」、详情、设置、「关于防护」；
- RU/EN、深色主题、`degraded` 检测；
- `allow_lan` 以只读方式显示：只有 root 才能修改 `/etc/torall/config.json`；
- 单独的「开机自启动」开关，默认关闭；
- 通知目前是应用内 toast，系统通知稍后实现。

### 防止误开启

- 在 `开启` 之前，GUI 会显示带有警告的单独确认。
- 托盘不会一键开启防护：它会打开带确认的窗口。
- 守护进程保持 `pending_confirm` 60 秒；如果没有确认，防护会自动关闭。
- 如果在 `arming`/`pending_confirm` 时打开窗口，会看到带有「立即关闭」按钮的恢复横幅。
- **关闭窗口不会改变防护状态。** 如果 Tor 原本已开启，它会保持开启。这是有意为之：意外关闭 GUI 不应重置防护。关闭只能通过显式开关/`torall off`。
- 如果托盘不可用（GNOME，或系统没有 StatusNotifierItem），关闭窗口会退出应用，而不是留下一个不可见的进程。
- GUI 不会修改 KDE/Plasma 配置、nftables、DNS 和 sysctl。
- 应急路径仍然是控制台方式：`sudo torall restore`。

### GNOME

GNOME Shell 没有原生托盘：图标由 AppIndicator/KStatusNotifierItem 扩展提供。在 Ubuntu 26.04（GNOME Shell 50）中该扩展目前不稳定——条目注册后会被丢弃（`ubuntu/gnome-shell-extension-appindicator#628`），因此许多应用的托盘图标会消失。

为了避免留下不可见的进程，`torall-gui` 在 GNOME 上默认以**纯窗口模式**运行：

- 不创建托盘；
- 关闭窗口会退出 GUI（防护本身不变：如果原来是 `ON`，仍然是 `ON`）；
- 从应用菜单再次启动会重新打开窗口（single instance）；
- 如果你有修复后的 AppIndicator 扩展或其他可用的 StatusNotifierItem host，可用 `TORALL_GUI_TRAY=1 torall-gui` 启用托盘。

检查扩展：`gnome-extensions list --enabled | grep -i appindicator`。在 Ubuntu 26.04 中它由 `gnome-shell-ubuntu-extensions` 软件包提供。

在 Kubuntu/Plasma、XFCE 等具有可用 StatusNotifierItem 的桌面上，托盘照常工作。这是 GNOME/Ubuntu 的限制，与防护无关：`toralld`、nftables 和 Tor 不依赖桌面环境。

### 开机自启动

GUI 设置中的单独开关。默认**关闭**。

启用时：

- `torall.service` 在 systemd 中启用；
- 写入 marker `/var/lib/torall/autostart`；
- 下次启动时，守护进程在 `network-online.target` 之前启动；
- 先应用 fail-closed firewall，然后启动 Tor；
- 在 bootstrap 和检查完成后，防护无需人工干预自动进入 `ON`；
- 如果 Tor 或检查失败——回滚，网络开放。

警告：不要在你通过 SSH 访问的远程机器上启用此功能。Tor 故障时，SSH 可能在自动回滚之前断开。

关闭该开关不会改变防护的当前状态——只影响下一次 boot。

## Tor Browser

普通 Tor Browser 会启动**自己的 Tor**。如果在透明 Tor 开启时启动它，它自带的 Tor 会通过我们的 TransPort 访问外部——结果就是 Tor over Tor 或故障。因此不能「直接一起启动」。

目前尚未实现。在 M6/Q5 中需要选择以下方案之一：

1. 为 Tor Browser 使用单独的 cgroup + 在 nftables 中临时例外；
2. 使用我们 Tor 的本地 `SocksPort`，通过系统 Tor 启动 Tor Browser；
3. 在 Tor Browser 运行期间临时关闭防护。

选定方案后，GUI 中会出现单独的「Tor Browser」按钮。在此之前，请单独使用 Tor Browser，不要开启防护。

普通的 `go build ./...` 会构建不带 GTK 的 stub，因此 `make check` 不需要 GUI 库。构建 GUI 需要 `-tags gui` 和 CGO。

尚未完成：系统通知、AllowLAN 编辑、stock Kubuntu ISO、Plasma Wayland 和 HiDPI。GNOME 仅覆盖纯窗口模式：出于上述原因，那里没有托盘。

### 在真实 KDE 上验证（M5）

2026-12-04，Ubuntu 26.04.1 + `kubuntu-desktop`，Plasma 6.6.7，X11：

- GUI 启动，assets 和 Wails runtime 加载；
- 第一次 `torall status` 通过 D-Bus activation 在无 sudo 的情况下拉起 `toralld`；
- GUI 和托盘在真实 Plasma 桌面上工作；
- polkit 路径 `org.torall.control` 对活跃会话通过；
- 关闭窗口不会关闭防护。

这不是 stock Kubuntu ISO，也不是 Wayland 会话：它们应单独验证，但对 M5 而言 KDE 相关部分已经覆盖。GNOME 未作为托盘环境测试：GUI 在那里以纯窗口模式运行（见「GNOME」），托盘取决于发行版 AppIndicator 扩展的状态。

### 已验证：开机自启动

2026-12-04，Ubuntu 26.04 的 systemd 容器：

- 通过 D-Bus 调用 `SetAutostart(true)` 会启用 `torall.service` 并写入 `/var/lib/torall/autostart`；
- 容器重启后，守护进程自行启动，应用 firewall，启动 Tor，自动确认 `pending_confirm`；
- 结果：`phase: on`、`protected: true`、`torall check` → `IsTor: true`；
- `SetAutostart(false)` 禁用 unit 并删除 marker。

### 手动检查清单（在 VM 中）

1. `torall on`，确认，`torall status` → `on`。
2. `curl -sS https://check.torproject.org/api/ip` → `"IsTor": true`。
3. `curl -6 -sS https://ifconfig.me` → 报错/超时。
4. 在浏览器中打开网站 → 可用，但更慢。
5. `sudo systemctl stop torall-tor` → 几秒后状态变为 `degraded`，互联网断开，规则保留。
6. `torall off` → 网络恢复，状态为 `off`。
7. 如果防护已关闭——先 `torall on`，然后 `sudo kill -9 $(pidof toralld)` → systemd 重启守护进程，状态恢复；发生 crash-loop 时 `torall-restore` 会触发。
8. `sudo reboot` → 网络恢复原状，防护关闭。
9. `sudo torall restore` → 干净状态。

无 root 的 D-Bus 检查：`make dbus-smoke`（session bus，dry-run）。

**不要在主力机器上测试这些。** 实验请使用带快照的 VM。

### 在 KVM VM 中通过

2026-12-03，Ubuntu 26.04.1，`allow_lan: true`（以便 SSH 不掉线）：

- `on` → `IsTor: true`，外部 IPv6 不可达，DNS 工作；
- `systemctl stop torall-tor` → `degraded`，流量被封锁，SSH 存活；
- `off` → 直连 IP，`IsTor: false`，表已删除；
- 对守护进程执行 `kill -9` → systemd 已重启，防护保留；
- 守护进程二进制损坏 → guard 约 35 秒后开放网络（应急阀门）；
- reboot → units inactive，表不存在，互联网直连；
- 重启后启动守护进程 → `off`（boot-id），网络保持直连；
- `restore` → 干净。

### 在 systemd 容器中验证（M4）

2026-12-04，Ubuntu 26.04，带独立 netns 的特权 systemd 容器（非主力机器）：

- `apt install ./torall_0.2.0~dev0-1_amd64.deb` — 依赖已拉取；
- `torall on` → `on`，`protected: true`，经 Tor 的 HTTP 200，`IsTor: true`，IPv6 被封锁；
- 在防护开启时执行 `apt remove` → 表 `inet torall` 已删除，units 已停止，直连 HTTP 200，conffile 保留；
- `apt purge` → 配置和 Tor 数据已删除；
- AppArmor enforce 配置文件已在 AppArmor namespace 中加载：`on/off` 通过，无 denials；
- 对活跃会话执行 `pkcheck` 检查 `org.torall.control` 返回 0（免密码授权）。

### 在主机上验证（M3）

2026-12-03，Ubuntu 26.04：

- 无 sudo 执行 `torall status` → `on`，D-Bus 服务 `org.torall.Control1` 活跃；
- 无 sudo 执行 `torall newnym` → polkit 已允许，请求了新的 circuits；
- `torall check` → `IsTor: true`，IPv6 被封锁，HTTP 200；
- `torall logs` 和 `status --json` 正常工作；
- policy 文件已安装到 `/etc/dbus-1/system.d` 和 `/usr/share/polkit-1/actions`。

---

## 安全性

- 只有 `toralld` 拥有 root；没有 setuid 二进制文件。
- `toralld` 受 AppArmor 配置文件限制；`nft`、`systemctl`、`pkcheck` 和 `tor` 作为独立工具启动（`Ux`）。因此 unit 中设置了 `NoNewPrivileges=no`：否则 AppArmor 会禁止这些转换。其余 systemd-hardening 保持不变。如果配置文件造成阻碍，可以临时卸载它：`sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld`。
- 只操作自己的表 `inet torall`；禁止全局 `flush ruleset`。
- 管理：polkit `org.torall.control`（`allow_active=yes`）以及作为 fallback 的 0600 root 套接字。
- 没有遥测。
- 透明 Tor 不会让普通浏览器变得匿名：fingerprint、cookies、WebRTC 依然存在。要获得匿名性，请使用 Tor Browser/Tails/Whonix。
- 新构建最好先在 VM 中试用。

---

## 无 root 的 Dry-run

可以在不做任何更改的情况下跑完守护进程和 CLI 的完整循环：

```bash
make smoke
```

脚本在临时套接字上启动 `toralld --dry-run`，执行 `status → on --yes → status → off → status` 并清理所有内容。不会触碰 nftables、systemd 或 `/etc`。

D-Bus 路径在私有 session bus 上单独检查：

```bash
make dbus-smoke
```

手动：

```bash
./bin/toralld --dry-run --socket /tmp/torall.sock \
  --state-dir /tmp/torall-state --log-level debug
# 在另一个终端中：
./bin/torall status --socket /tmp/torall.sock
./bin/torall on --socket /tmp/torall.sock --yes
./bin/torall off --socket /tmp/torall.sock
```

---

## 配置

`/etc/torall/config.json`：

```json
{
  "instance": "torall",
  "trans_port": 9040,
  "dns_port": 9053,
  "control_port": 9051,
  "virtual_network": "10.192.0.0/10",
  "allow_lan": false
}
```

- `allow_lan: false` — 包括本地网络在内的全部流量都经 Tor。更安全，但会破坏打印机、NAS 以及到自有机器的 SSH。
- `allow_lan: true` — RFC1918、link-local、CGNAT 和 multicast 直接连接。
- `instance` — v1 中只允许 `torall`：unit 和 AppArmor 路径都硬编码为它。配置文件（profiles）稍后推出。

---

## 限制

- **UDP 不经过 Tor。** QUIC/HTTP3、WireGuard、游戏、VoIP、NTP 会被封锁。浏览器通常会回退到 TCP。
- **IPv6 被完全封锁**（loopback 除外）。
- **DNS**：Tor `DNSPort` 只接受 UDP，且只处理 A/AAAA/PTR。TCP/53 经由 `TransPort`（不是泄漏，但更慢）。系统 DNS 配置不变。
- **浏览器 fingerprint 不变。** Tor Browser 会启动自己的 Tor，与透明 Tor 冲突（Tor over Tor）；它需要单独模式，参见「Tor Browser」一节。
- **Root-malware、内核、DMA** — 不在范围内。TorAll 不能替代 Whonix/Qubes。
- **Captive portal、VPN、Docker/libvirt** 可能需要例外规则。
- **自启动** — 仅通过单独开关 opt-in，默认 off；`.deb` 不会启用 units。原因：fail-closed 和 captive portal 使默认 auto-on 变得危险。

---

## 测试

```bash
make check         # gofmt + vet + go test
go test -race ./...
make smoke         # 通过 Unix 套接字的端到端 dry-run
make dbus-smoke    # 通过 session D-Bus 的端到端 dry-run
make package       # 通过 nfpm 构建 .deb
make package-check # dpkg-deb --info/--contents
make gui-build     # Wails GUI；需要 GTK4/WebKitGTK 6.0 开发包
```

GitHub Actions 在每次 push 时构建 `.deb`，并在干净的 `ubuntu:26.04` 容器中检查 install/remove（不执行 `torall on`，以保持测试确定性）。完整的 `on/off` 由 `make smoke` 和单独的 systemd 容器覆盖。Release 仅在打 `v*` 标签时创建。

- `internal/engine` — 状态转换、回滚、confirm-timeout、reconcile、崩溃后恢复。
- `internal/torctl` — ControlPort 协议（AUTHENTICATE/GETINFO）。
- `internal/ipc` — Unix 套接字、SO_PEERCRED、拒绝陌生 UID，以及处理「响应先于客户端写完请求」的竞态。
- `internal/dbusapi` — system/session D-Bus、通过 `pkcheck` 的 polkit、未授权调用被拒绝。
- `internal/torrc` — 真实的 `tor --verify-config`。
- `internal/firewall` — 在私有 netns（`unshare -rn`）中解析 `nft`。
- `internal/state` — 原子写入以及对 `prev.json` 的 fallback。
- `internal/checks` — `torall check`：exit IP、DNS、IPv6、HTTP timings。
- `cmd/torall` — plan/doctor/logs 和管理命令的 `--json`，包括针对模拟 IPC 守护进程的测试。
- `internal/gui` — GUI 的 headless 逻辑：D-Bus 客户端、设置、检查、状态映射；无 GTK 的测试。
- `internal/boot` — opt-in 自启动：marker、`systemctl enable/disable`、有效状态检查。
- `cmd/torall-gui` — Wails v3、托盘和窗口；由 `make gui-build` 构建，普通 `go build ./...` 使用 stub。

---

## 结构

```
cmd/torall/          CLI
cmd/toralld/         守护进程
cmd/torall-gui/      GUI (Wails v3, M5)
internal/config/     配置与校验
internal/torrc/      torrc 生成 + 校验
internal/firewall/   nftables 生成与应用
internal/torctl/     systemd + ControlPort
internal/engine/     state machine, rollback, reconcile
internal/ipc/        Unix 套接字
internal/dbusapi/    D-Bus service/client + polkit
internal/checks/     exit IP, DNS, IPv6, HTTP timings
internal/state/      state.json / prev.json
internal/doctor/     诊断
internal/dryrun/     --dry-run 的模拟后端
internal/gui/        无界面 GUI 逻辑（不依赖 Wails/GTK）
internal/boot/       opt-in 自启动：marker + systemctl enable
packaging/           nfpm, systemd, config, D-Bus/polkit, AppArmor, GUI, icons, man
scripts/             socket/D-Bus smoke, emergency restore
.github/workflows/   CI
```

计划和决策见 workspace 根目录下的 `AGENTS.md`。仓库中有一份 `AGENTS.md` 镜像；规范文件是根目录下那份。

---

## 许可证

GPL-3.0-or-later。完整文本见 `LICENSE`。这意味着可以自由使用、修改和分发 TorAll；分发修改后的版本需要以同一许可证提供其源代码。
