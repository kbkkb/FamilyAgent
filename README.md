# FamilyAgent

一款轻量、私有化、开源通用的家庭 AI 助手，严格拆分为 **跨平台 Go 服务端（含内嵌 Web 管理后台）** 与 **Android 原生客户端（Kotlin + Jetpack Compose）** 两大部分。

---

## 核心特性

- **多供应商优先级 + 多模型队列 + 多 Key 池三级容灾（全 Web 后台管理）**：
  - 支持在浏览器后台自由添加、排序、启停多个 AI 供应商（**Gemini 原生协议** 与 **OpenAI 兼容协议**：Google Gemini、OpenAI、DeepSeek、OpenRouter、硅基流动、通义千问、火山方舟、智谱、Kimi、本地 Ollama 等），支持一键拉取可用模型列表与连通性测速。
  - 每个供应商支持配置多个有序备选模型与多个 API Key 池；单 Key 限流（429）、失效（401/403）或欠费（402）时自动冷却并按 **同供应商切下一健康 Key → 同供应商切下一备选模型 → 跨供应商按优先级切换** 三级无缝容灾。
  - 支持在 Web 后台热配置服务端出站 HTTP 代理，无需修改配置文件。
- **流畅原生多模态对话 + 模式 B 免提语音通话**：
  - 原生 Jetpack Compose 流式 Markdown 排版（标题、加粗、列表、表格、代码块、流式防闪烁），气泡内实时展示当前处理阶段与耗时秒数。
  - 支持文字 / 语音 / 图片 / 短视频（端侧自动压 `480p` ≤20s，服务端流式透传阅后即焚）。
  - **模式 B 免提电话**：端侧实时静音检测（VAD）自动收音 + 流式分句 TTS 播报（播报时闭麦零回声）+ 一键打断。
- **全球 / 全国通用可插拔工具（均在后台自由开关）**：
  - **全球实时天气与预报**（Open-Meteo + `wttr.in` 双源并发竞速 + 10 分钟缓存，免 Key）；
  - **全球 150+ 货币实时汇率换算**（免 Key）；
  - **全球实时联网搜索**（支持 Tavily / Brave / 自建 SearXNG，默认免费 DuckDuckGo 兜底，Gemini 原生自带 Google Search Grounding）；
  - **全国铁路 12306 余票查询**（端侧工具，通过手机本地真实网络直查）；
  - **手机原生动作接力**：一键唤起系统闹钟、通用地图导航与出行 App 跳转、家庭共享行程归档。
- **前后端记录分离 + 成员习惯画像中枢 + 家庭账户风控**：
  - 关闭公开注册，凭 10 分钟一次性 8 位邀请码绑定（免输横杠）；成员个人聊天记录在 App 端严格隔离，删除前弹窗确认防误触。
  - **前后端记录分离**：手机端删除对话仅隐藏手机列表，后端数据库完整归档并标注「前端已删」，管理员可按需恢复到手机端或彻底清除。
  - **成员习惯与情况中枢**：后台基于成员完整归档按轮次异步增量提炼个人习惯、偏好与近期关注（支持人工置顶备注且不被 AI 覆盖），仅静默注入该成员本人对话。
  - 管理员后台支持首次启动自动生成随机密码、`reset-password` 子命令、2FA (TOTP)、按日/按月预算硬熔断、秒级踢出丢失设备，以及 SQLite `VACUUM INTO` + `AES-256-GCM` 一键加密热导出/还原。
- **GitHub 前后端增量更新（含手机免梯子中转 OTA）**：
  - 后端支持 ETag 304 增量检测、HTTP Range 断点续传、SHA-256 校验、跨平台原子自更新与一键回滚，并支持配置可选下载镜像前缀。
  - 手机端通过自家服务端中转缓存按 `HTTP Range` 断点续传下载 Release APK，本地二次 SHA-256 校验后拉起系统覆盖安装。

---

## 仓库结构

```text
FamilyAgent/
├── .github/workflows/      # GitHub Actions 自动测试、跨平台编译与发布 Release 流水线
├── server/                 # Go 服务端 + 内嵌 Admin Web + certgen/export/restore/reset-password
├── android/                # Kotlin + Jetpack Compose 开源通用 Android 客户端
├── bin/                    # 本地编译输出目录（.gitignore 已屏蔽，不入库）
├── deploy/                 # 标准单机 Linux systemd 与 Caddyfile (含可选 mTLS) 示例
├── scripts/                # 本地一键跨平台构建脚本 (build-release.ps1)
└── docs/ARCHITECTURE.md    # 系统架构设计说明
```

---

## 快速开始：本机运行与联调

### 1. 编译产物到 `bin/`

```powershell
# 仅编译 Windows / Linux(amd64, arm64) 服务端单二进制
.\scripts\build-release.ps1

# 同时编译三平台服务端 + Android Debug/Release APK + checksums.txt
.\scripts\build-release.ps1 -BuildAndroid -Version v0.2.0 -VersionCode 2
```

### 2. 启动服务端（无需手写 `.env`）

```powershell
.\bin\familyagent-server-windows-amd64.exe
```

- 首次启动会自动在控制台打印随机生成的管理员初始密码（如忘记密码可运行 `.\bin\familyagent-server-windows-amd64.exe reset-password` 重置）。
- 浏览器访问 `http://127.0.0.1:8081` 进入管理后台：
  1. 在 **⚡ 供应商切换 (Switch)** 添加一个或多个 AI 供应商与 API Key（支持拉取模型、多模型队列、多 Key 池与出站代理配置）；
  2. 在 **👨‍👩‍👧 成员 / 设备 / 邀请码** 生成一次性邀请码。

### 3. 安装 Android 客户端并连接

```powershell
adb install -r .\bin\familyagent-android-release.apk
adb reverse tcp:8080 tcp:8080
```

打开手机上的 **FamilyAgent**，服务器地址填入 `http://127.0.0.1:8080`（或你的正式 HTTPS 域名）与 8 位邀请码即可配对使用。

---

## 生产部署、5 分钟换机与 GitHub 自动发版

1. **标准单台 Linux 部署**：将 `familyagent-server-linux-amd64`（或 `arm64`）部署至 `/opt/familyagent/familyagent-server`，参考 [deploy/familyagent.service.example](deploy/familyagent.service.example)（内置 `MemoryMax=180M` 硬限额）和 [deploy/Caddyfile.example](deploy/Caddyfile.example)（HTTPS + 可选 mTLS）。
2. **私密访问管理后台**：管理端口默认仅绑定 `127.0.0.1:8081`，推荐通过 SSH 隧道访问：`ssh -L 18081:127.0.0.1:8081 user@your-server`。
3. **无痛迁移换机**：在管理台 **🔐 2FA 与一键导出** 导出加密 `.fabak` 迁移包（含全部供应商 Key、记录、成员画像与共享记忆），在新机器执行 `./familyagent-server restore -in xxx.fabak -passphrase ... -target /opt/familyagent` 即可无缝恢复。
4. **GitHub Actions 自动发版**：推送语义化版本标签（例如 `git tag v0.2.0 && git push origin v0.2.0`），CI 会自动运行测试、交叉编译全平台后端与 Android Release APK、生成 `checksums.txt` 并发布 GitHub Release；已部署的服务端与家庭成员手机即可在后台/App 内一键增量更新。
