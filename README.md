<div align="center">

<img src="media/banner.png" alt="XUI 中文进化版 — 免费开源、小白也能用的中文代理面板" width="100%">

<p>
  <a href="https://github.com/Human1-12/xui-cn-evolved/releases/latest"><img src="https://img.shields.io/github/v/release/Human1-12/xui-cn-evolved?style=flat-square&label=%E7%89%88%E6%9C%AC&color=0f6b5c" alt="最新版本"></a>
  <a href="https://github.com/Human1-12/xui-cn-evolved/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Human1-12/xui-cn-evolved/ci.yml?branch=main&style=flat-square&label=CI" alt="CI"></a>
  <a href="https://github.com/Human1-12/xui-cn-evolved/releases"><img src="https://img.shields.io/github/downloads/Human1-12/xui-cn-evolved/total?style=flat-square&label=%E4%B8%8B%E8%BD%BD&color=18a383" alt="下载量"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/Human1-12/xui-cn-evolved?style=flat-square&logo=go&logoColor=white&label=Go" alt="Go 版本">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Human1-12/xui-cn-evolved?style=flat-square&label=%E8%AE%B8%E5%8F%AF%E8%AF%81" alt="GPLv3"></a>
  <img src="https://img.shields.io/github/last-commit/Human1-12/xui-cn-evolved?style=flat-square&label=%E6%9C%80%E8%BF%91%E6%9B%B4%E6%96%B0" alt="最近更新">
</p>

**[快速开始](#-一条命令安装)** · **[功能一览](#-功能一览)** · **[新手教程](TUTORIAL.md)** · **[网络入门科普](https://github.com/Human1-12/kexue-shangwang-rumen)** · **[常见问题](#-常见问题)** · **[English](#-english)**

</div>

<br>

> [!TIP]
> **第一次买 VPS？** 复制下面一条命令，安装时一路回车，几分钟后就能在浏览器里管理节点。
> 不懂的词，[新手教程](TUTORIAL.md) 里都有解释。

> [!NOTE]
> **完全零基础？** 先看配套科普仓库 **[科学上网入门](https://github.com/Human1-12/kexue-shangwang-rumen)**：
> 网页里能直接播放的 6 分钟讲解视频 + 图文教程，讲清楚代理原理、机场与订阅、直连 / 中转 / 专线、客户端怎么用、怎么防骗。
> 看懂之后再回来用这个面板自己搭节点。

## ✨ 为什么选它

<table>
<tr>
<td width="33%" valign="top">

### ⚡ 一条命令装好
安装时直接回车就是**一键模式**：BBR 加速、防火墙、面板端口一次设好，自动识别你在用的 SSH 端口，不会把自己锁在外面。

</td>
<td width="33%" valign="top">

### 🀄 从里到外全中文
面板、`x-ui` 管理菜单、报错信息全是中文。证书申请失败时，直接告诉你**真实原因**，而不是一串英文日志。

</td>
<td width="33%" valign="top">

### 🆓 完全免费开源
基于 GPLv3，**没有授权码，不联网验权**，所有功能都开放。代码全部公开，欢迎审阅和贡献。

</td>
</tr>
</table>

<div align="center">
  <img src="media/xui-cn-overview.png" alt="XUI 中文进化版 系统状态页" width="92%">
  <br>
  <sub>系统状态页：CPU、内存、网速、连接数一目了然，端口检测和网络测速一键直达</sub>
</div>

## 🚀 一条命令安装

需要一台 Linux VPS（Debian / Ubuntu 等）和 root 权限：

```bash
bash <(curl -Ls https://raw.githubusercontent.com/Human1-12/xui-cn-evolved/main/install.sh)
```

| 安装时 | 适合谁 | 会发生什么 |
| :--: | :-- | :-- |
| **直接回车** | 🟢 新手（推荐） | BBR、防火墙、面板端口 40001 全部自动设好；只问一句“有域名就输入”，没有就回车 |
| **输入 2** | 🔧 老手 | 面板端口、防火墙、SSH 端口、数据库、证书逐项自己选 |

装好后终端会显示**面板地址、用户名和密码**（同时保存在 `/etc/x-ui/install-result.env`，只有 root 能读）。
之后在服务器上输入 `x-ui`，就能打开中文管理菜单。

<details>
<summary><b>测试版 / 无人值守安装</b></summary>

<br>

体验最新测试版：

```bash
bash <(curl -Ls https://raw.githubusercontent.com/Human1-12/xui-cn-evolved/main/install.sh) dev
```

无人值守安装：设置 `XUI_NONINTERACTIVE=1`，可用下面的变量覆盖默认值：

| 变量 | 作用 |
| :-- | :-- |
| `XUI_PANEL_PORT` | 面板端口 |
| `XUI_SSH_PORT` | SSH 端口 |
| `XUI_NO_FIREWALL=1` | 不配置防火墙 |
| `XUI_SSL_MODE` | 证书方式：`ip` / `domain` / `none` |

</details>

## 🧭 新手三步

```text
① 登录面板  →  ② 一键配置节点  →  ③ 导入客户端
```

1. 浏览器打开安装时显示的面板地址，用显示的用户名和密码登录；
2. 进入 **入站**，点 **⚡ 一键配置**，选协议和数量，点确定；
3. 复制分享链接 / 二维码 / 订阅地址，导入 v2rayN、v2rayNG、NekoBox、Shadowrocket 等客户端。

> [!IMPORTANT]
> 第一次登录后，请在 **面板设置** 里修改用户名、密码和面板路径。

## 🧩 功能一览

<table>
<tr>
<td width="50%" valign="top">

#### 🛠 安装与运维
- **一键安装**：自动开启 BBR，开启防火墙并放行常用端口（80、443、面板 40001-40005、节点 50001-50005、当前 SSH 端口）
- **域名证书二选一**：普通方式（大多数 VPS）或 Cloudflare DNS 方式（80/443 被封时用），申请一次自动续期
- **中文报错**：证书失败时说明真实原因（域名没解析、80 端口不通、解析到别的 IP、端口被占用、申请次数超限）
- **`x-ui` 中文菜单**：证书、防火墙、BBR、IP 限制、更新、重置密码；全角数字和中文逗号也能识别

</td>
<td width="50%" valign="top">

#### 📊 面板
- **清新主题**：浅色绿色主题，深色模式一键切换，侧边栏中文菜单名
- **系统状态**：CPU、内存、硬盘、网速、连接数、系统负载
- **🔍 端口检测**：一眼看出面板、订阅和每个节点端口是否在监听、是否放行，没放行可一键放行
- **📶 网络测速**：测服务器到 Cloudflare 的延迟、下载和上传速度

</td>
</tr>
<tr>
<td width="50%" valign="top">

#### ⚡ 节点与转发
- **一键配置**：一次批量生成 1—100 个节点（VLESS REALITY Vision / Shadowsocks 2022 / VMess / VLESS TCP），免证书，端口自动分配、自动放行
- **中转（端口转发）**：添加入站时选“tunnel”，只填落地机地址和端口，全程保持加密；入站菜单里还有“一键中转”
- 新加的入站端口**自动在防火墙放行**

</td>
<td width="50%" valign="top">

#### 👥 用户管理
- **按客户端真限速**：上传、下载分别设置（KB/s），基于 Linux 内核 nftables + tc
- **设备数量限制**：超出后断开一段时间，不依赖 fail2ban
- **流量与到期**：流量配额、到期时间、每月 1—31 日任意一天重置
- **多节点（mTLS）**、订阅（通用 / JSON / Clash）、Telegram 机器人、REST API

</td>
</tr>
</table>

**支持的协议**

![VLESS](https://img.shields.io/badge/VLESS-REALITY-0f6b5c?style=flat-square)
![VMess](https://img.shields.io/badge/VMess-0f6b5c?style=flat-square)
![Trojan](https://img.shields.io/badge/Trojan-0f6b5c?style=flat-square)
![Shadowsocks](https://img.shields.io/badge/Shadowsocks-SS2022-0f6b5c?style=flat-square)
![Hysteria2](https://img.shields.io/badge/Hysteria2-0f6b5c?style=flat-square)
![TUIC](https://img.shields.io/badge/TUIC-0f6b5c?style=flat-square)
![WireGuard](https://img.shields.io/badge/WireGuard-0f6b5c?style=flat-square)
![AmneziaWG](https://img.shields.io/badge/AmneziaWG-0f6b5c?style=flat-square)
![MTProto](https://img.shields.io/badge/MTProto-0f6b5c?style=flat-square)
![SOCKS](https://img.shields.io/badge/SOCKS%20%2F%20HTTP-0f6b5c?style=flat-square)

## ❓ 常见问题

<details>
<summary><b>面板打不开？</b></summary>

<br>

在服务器上运行 `x-ui` 看服务是否在运行；能进面板的话，用首页的 **端口检测** 看端口有没有放行。
很多商家后台还有一层“安全组”，也要放行同样的端口。

</details>

<details>
<summary><b>证书申请失败？</b></summary>

<br>

看脚本给出的中文原因；如果是 80 端口被封，用 `x-ui` 菜单 21（Cloudflare 方式）。

</details>

<details>
<summary><b>升级后页面空白？</b></summary>

<br>

浏览器按 <kbd>Ctrl</kbd> + <kbd>F5</kbd> 强制刷新，清掉旧缓存。

</details>

## 🔨 从源码构建

需要 Go 1.27+、Node.js 26、支持 CGO 的 C 编译器：

```bash
git clone https://github.com/Human1-12/xui-cn-evolved.git
cd xui-cn-evolved
make build
```

更多开发说明见 [CONTRIBUTING.md](CONTRIBUTING.md)。发现安全问题请按 [SECURITY.md](SECURITY.md) 私下报告。

## 🌐 English

**XUI 中文进化版** ("XUI Chinese Evolved") is a community fork of [3X-UI](https://github.com/MHSanaei/3x-ui) for Chinese-speaking beginners:

- a fully Chinese UI and management menu;
- a one-press installer (BBR, firewall, SSH-port detection, certificates with automatic renewal);
- a port checker, a network speed test, batch node creation and port-forwarding relays;
- real per-client speed limits and device limits.

Everything is free under GPLv3, with no license keys. Install on a Linux VPS as root, then press <kbd>Enter</kbd> at the first prompt:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/Human1-12/xui-cn-evolved/main/install.sh)
```

The other UI languages inherited from upstream remain available in the panel settings.

## 🙏 致谢 / Credits

- [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) 及其所有贡献者 / and all its contributors
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core)

## 📄 许可证 / License

[GPLv3](LICENSE)。本项目仅供合法的自建、自用、运维和学习研究使用；使用者应自行遵守所在地法律、云服务商规则和网络服务条款。

This project is for lawful self-hosting, operations and research only. Users are responsible for complying with applicable laws and provider terms.

<div align="center">
<br>
<sub>如果这个项目帮到了你，点个 ⭐ Star 就是最好的支持。</sub>
</div>
