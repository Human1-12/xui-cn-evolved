<div align="center">

# XUI 中文进化版

**免费开源 · 无授权码 · 小白也能用的中文代理面板**

A free, open-source, beginner-friendly Xray panel made for Chinese-speaking users.

<p>
  <img src="https://img.shields.io/badge/license-GPLv3-blue.svg" alt="License: GPLv3">
  <img src="https://img.shields.io/badge/based%20on-3X--UI-brightgreen.svg" alt="Based on 3X-UI">
  <img src="https://img.shields.io/badge/core-Xray-orange.svg" alt="Xray-core">
</p>

<img src="media/xui-cn-overview.png" alt="XUI 中文进化版 系统状态页" width="860">

[中文](#中文说明) · [English](#english)

</div>

---

## 中文说明

XUI 中文进化版基于开源项目 [3X-UI](https://github.com/MHSanaei/3x-ui) 继续开发，目标很简单：**让第一次买 VPS 的人，也能在几分钟内把面板和节点搭好**。

- 全中文界面和中文管理菜单，每一项都写了一句用途说明；
- 一条命令安装，安装时直接回车就是“一键模式”；
- 所有功能免费开源（GPLv3），没有授权码，不联网验权。

### 主要功能

**安装与运维**

- 一键安装：自动开启 BBR 加速，开启防火墙并放行常用端口（80、443、面板 40001-40005、节点 50001-50005、当前 SSH 端口），自动识别实际在用的 SSH 端口，不会把自己锁在外面；
- 域名证书二选一：普通方式（默认，大多数 VPS 选这个）或 Cloudflare DNS 方式（80/443 被商家封了就选这个）；申请一次，之后自动续期；
- 证书申请失败时，用中文说明真实原因（域名没解析、80 端口不通、解析到了别的 IP、端口被占用、申请次数超限）；
- `x-ui` 中文管理菜单：证书、防火墙、BBR、IP 限制、更新、重置密码等；输入端口时全角数字和中文逗号也能识别。

**面板**

- 清新浅色绿色主题（深色模式一键切换），侧边栏显示中文菜单名；
- 首页：CPU、内存、硬盘、网速、连接数、系统负载；
- **端口检测**：一眼看出面板、订阅和每个节点端口有没有在监听、防火墙有没有放行，没放行的可以一键放行；
- **网络测速**：测服务器到 Cloudflare 的延迟、下载和上传速度；
- **一键配置**：一次批量生成 1—100 个节点（VLESS REALITY Vision / Shadowsocks 2022 / VMess / VLESS TCP），免证书，端口自动分配、自动放行；
- **中转（端口转发）**：添加入站时选“tunnel（中转 / 端口转发）”，只填落地机地址和端口，全程保持加密；入站菜单里还有“一键中转”；
- 新加的入站端口自动在防火墙放行；
- **按客户端真限速**（上传、下载分别设置，KB/s，基于 Linux 内核 nftables + tc）；
- **设备数量限制**：超出后断开一段时间，不依赖 fail2ban；
- 流量配额、到期时间、每月 1—31 日任意一天重置流量；
- 多节点管理（mTLS）、订阅（通用 / JSON / Clash）、Telegram 机器人通知、REST API。

**支持的协议**：VLESS（含 REALITY）、VMess、Trojan、Shadowsocks / SS2022、Hysteria2、TUIC、WireGuard、AmneziaWG、MTProto、SOCKS / HTTP 等。

### 一键安装

需要一台 Linux VPS（Debian / Ubuntu 等）和 root 权限：

```bash
bash <(curl -Ls https://raw.githubusercontent.com/Human1-12/xui-cn-evolved/main/install.sh)
```

安装开始时：

- **直接回车 = 一键安装（推荐新手）**：BBR、防火墙、面板端口 40001 全部自动设好；只会问一句“有域名就输入”，没有域名直接回车；
- **输入 2 = 自定义安装（老手）**：面板端口、防火墙、SSH 端口、数据库、证书逐项自己选。

安装完成后，终端会显示面板地址、用户名和密码（同时保存在 `/etc/x-ui/install-result.env`，只有 root 能读）。之后在服务器上输入 `x-ui` 就能打开中文管理菜单。

体验最新测试版：

```bash
bash <(curl -Ls https://raw.githubusercontent.com/Human1-12/xui-cn-evolved/main/install.sh) dev
```

无人值守安装：设置 `XUI_NONINTERACTIVE=1`，可用 `XUI_PANEL_PORT`、`XUI_SSH_PORT`、`XUI_NO_FIREWALL=1`、`XUI_SSL_MODE`（`ip` / `domain` / `none`）覆盖默认值。

### 新手三步

> 第一次用 VPS？看更详细的 **[新手教程](TUTORIAL.md)**：从登录 VPS、装面板、建节点、申请证书到换钥匙登录，一步一步来。

1. 浏览器打开安装时显示的面板地址，用显示的用户名和密码登录；
2. 进入“入站”，点“⚡ 一键配置”，选协议和数量，点确定；
3. 在入站或客户端里复制分享链接 / 二维码 / 订阅地址，导入 v2rayN、v2rayNG、NekoBox、Shadowrocket 等客户端。

> 第一次登录后，建议在“面板设置”里修改用户名、密码和面板路径。

### 常见问题

- **面板打不开？** 在服务器上运行 `x-ui` 看服务是否在运行；能进面板的话用首页的“端口检测”看端口有没有放行。很多商家后台还有一层“安全组”，也要放行同样的端口。
- **证书申请失败？** 看脚本给出的中文原因；如果是 80 端口被封，用 `x-ui` 菜单 21（Cloudflare 方式）。
- **升级后页面空白？** 浏览器按 Ctrl+F5 强制刷新，清掉旧缓存。

### 从源码构建

需要 Go 1.27+、Node.js 26、支持 CGO 的 C 编译器：

```bash
git clone https://github.com/Human1-12/xui-cn-evolved.git
cd xui-cn-evolved
make build
```

更多开发说明见 [CONTRIBUTING.md](CONTRIBUTING.md)。

---

## English

XUI 中文进化版 ("XUI Chinese Evolved") is a community fork of [3X-UI](https://github.com/MHSanaei/3x-ui) for Chinese-speaking beginners: a fully Chinese UI and management menu, a one-press installer (BBR, firewall, SSH-port detection, certificates with automatic renewal), a port checker, a network speed test, batch node creation, port-forwarding relays, real per-client speed limits and device limits. Everything is free under GPLv3, with no license keys.

Install on a Linux VPS as root, then press Enter at the first prompt for the one-click install:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/Human1-12/xui-cn-evolved/main/install.sh)
```

The other UI languages inherited from upstream remain available in the panel settings.

---

## 致谢 / Credits

- [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) 及其所有贡献者 / and all its contributors
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core)

## 许可证 / License

[GPLv3](LICENSE)。本项目仅供合法的自建、自用、运维和学习研究使用；使用者应自行遵守所在地法律、云服务商规则和网络服务条款。

This project is for lawful self-hosting, operations and research only. Users are responsible for complying with applicable laws and provider terms.
