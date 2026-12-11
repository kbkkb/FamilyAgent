# FamilyAgent

一款轻量、私有化、开源通用的家庭 AI 助手，严格拆分为 **跨平台 Go 服务端（含内嵌 Web 管理后台）** 与 **Android 原生客户端（Kotlin + Jetpack Compose）** 两大部分。

---

## 核心特性

- **Apple Liquid Glass 全端液态玻璃 UI**：Web 管理后台与 Android 全部 7 个页面（含长辈关怀模式与深海曜石极光语音通话页）统一采用浅雾通透玻璃材质、菲涅尔高光折边与无障碍/低透明度优雅降级。
- **多供应商优先级 + 多模型队列 + 多 Key 池三级容灾（全 Web 后台管理）**：
  - 支持在浏览器后台自由添加、排序、启停多个 AI 供应商（**Gemini 原生协议** 与 **OpenAI 兼容协议**：Google Gemini、OpenAI、DeepSeek、OpenRouter、硅基流动、通义千问、火山方舟、智谱、Kimi、本地 Ollama 等），支持一键拉取可用模型列表与连通性测速。
  - 每个供应商支持配置多个有序备选模型与多个 API Key 池；单 Key 限流（429）、失效（401/403）或欠费（402）时自动冷却并按 **同供应商切下一健康 Key → 同供应商切下一备选模型 → 跨供应商按优先级切换** 三级无缝容灾。
  - 支持在 Web 后台热配置服务端出站 HTTP 代理，无需修改配置文件。
- **流畅原生多模态对话 + 富媒体交互 + 长辈关怀模式 + 模式 B 免提语音通话**：
  - 原生 Jetpack Compose 流式 Markdown 排版（标题、加粗、列表、表格、代码块、流式防闪烁），气泡内实时展示当前处理阶段与耗时秒数；支持 AI 重答、用户编辑重发、对话首轮自动精炼标题与侧栏历史实时搜索。
  - 支持文字 / 按住说话（上滑取消，兼容轻点录音）/ 拍照与相册图片（气泡内缩略图 + 点击全屏大图预览）/ **PDF 与文本文档（≤12MB 原生解析）** / 短视频（端侧自动压 `480p` ≤20s，服务端流式透传阅后即焚）。
  - 支持 Android 系统全局「分享到 FamilyAgent」（微信文章链接、图片、PDF 一键转入解析）与本地离线缓存（弱网/地铁秒开历史记录）。
  - **长辈关怀模式**：一键开启超大字体 + 语音优先极简首页（超大「点我说话」圆钮与 4 个高对比快捷大卡片）。
  - **模式 B 免提电话 + 可选云端拟真 TTS**：端侧实时静音检测（VAD）自动收音 + 流式分句播报（播报时闭麦零回声）+ 一键打断；后台可热配任意 OpenAI 兼容 `/audio/speech` 云端语音引擎（未配置或不可用时无感回退手机免费 TTS）。
- **全球 / 全国通用可插拔工具（均在后台自由开关）**：
  - **全球实时天气与预报**（Open-Meteo + `wttr.in` 双源并发竞速 + 10 分钟缓存，免 Key）；
  - **全球 150+ 货币实时汇率换算**（免 Key）；
  - **全球实时联网搜索**（支持 Tavily / Brave / 自建 SearXNG，默认免费 DuckDuckGo 兜底，Gemini 原生自带 Google Search Grounding；输入栏常驻一键联网按钮）；
  - **网页链接正文读取**（`fetch_webpage`，内置私网 IP 与重定向逐跳 SSRF 拦截）；
  - **对话中自动记忆 + 一键撤销**（`save_shared_memory`，按家庭标题去重，手机端气泡下弹出「🧠 已记住 · 撤销」芯片）；
  - **全国铁路 12306 余票查询**（端侧工具，通过手机本地真实网络直查）；
  - **手机原生动作接力**：一键唤起系统闹钟、**倒计时定时器**、**系统日历预填日程**、**安全拨号盘/短信草稿**（绝不自动拨出/发送）、**常用 App 快捷启动器**、通用地图导航与家庭共享行程归档。
  - **专属「实时公交看板」界面（中国大陆 + 香港双城插件化多源引擎）**：
    - 默认自动定位并展示**最近公交车站**及**全部经停车辆班次**，支持一键切换周边站台、按站名/线路号精准搜索、收藏常坐站台与班次（云端按成员隔离同步）；
    - 支持点进任意线路查看**完整竖向沿途站点线路图**（双向切换、当前站高亮、实时进站车辆标注、一键跳转高德/车来了、一键问 AI）；
    - **香港**内置九巴 KMB + 城巴 Citybus 官方免 Key 实时分钟级到站；**中国大陆**内置 WGS-84→GCJ-02 坐标纠偏、高德附近站与完整线路站点、零 Key OpenStreetMap 兜底，并支持在后台热配自定义第三方实时公交 API 叠加层。
  - **主动出行与天气提醒**：无需 FCM/谷歌推送，通过 Android `WorkManager` 周期拉取今明两天家庭共享行程 + 目的地实时天气并发送本机通知。
- **前后端记录分离 + 成员习惯画像中枢 + 家庭账户风控**：
  - 关闭公开注册，凭 10 分钟一次性 8 位邀请码绑定（免输横杠）；成员个人聊天记录在 App 端严格隔离，删除前弹窗确认防误触。
  - **前后端记录分离**：手机端删除对话仅隐藏手机列表，后端数据库完整归档并标注「前端已删」，管理员可按需恢复到手机端或彻底清除。
  - **成员习惯与情况中枢**：后台基于成员完整归档按轮次异步增量提炼个人习惯、偏好与近期关注（支持人工置顶备注且不被 AI 覆盖），仅静默注入该成员本人对话。
  - **手机端分级权限与随时拉人（RBAC）**：支持管理员与细粒度权限（可拉人、可改共享记忆/行程）；管理员与被授权成员无需打开电脑隧道，可直接在手机 App 签发、复制/分享或撤销一次性邀请码，管理员还可在手机端热调整成员权限、启停成员与吊销设备（内置防自锁、防清空最后管理员与主管理员保护）。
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
.\scripts\build-release.ps1 -BuildAndroid -Version v0.3.0 -VersionCode 300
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
4. **GitHub Actions 自动发版（按需打包 APK）**：推送语义化版本标签（例如 `git tag v0.3.2 && git push origin v0.3.2`），CI 会自动运行测试、交叉编译全平台后端、生成 `checksums.txt` 并发布 GitHub Release。**仅当 `android/` 有实质源码或依赖改动时才编译并上传 APK**（纯后端/网页后台发版跳过手机包，避免无效提醒，老版本手机仍会自动回溯追平最近一个含 APK 的版本）；如需强制重打 APK，可在标签说明中包含 `[build-android]` 或在 Actions 手动触发时勾选 `force_android`。
5. **Android 签名与覆盖安装（重要）**：
   - **普通自托管用户**：直接下载本仓库官方 Release 的 `familyagent-android-release.apk` 并连接自己的服务器即可。官方 Release 使用固定私钥签名，后续版本可直接原地覆盖更新（注意：官方 Release 包与你本机自编译的 debug 签名包证书不同，首次切换时需先卸载旧包一次再重新配对，聊天记录、共享记忆与画像均保存在服务端不丢失）。
   - **Fork 自建发版的开发者**：GitHub 不会向 Fork 同步 Secrets。若未配置固定密钥，CI 会打印警告并回退为每次随机的临时 debug 签名（导致无法跨版本覆盖安装）。请先在本机仓库外生成 25 年密钥库并写入 Fork 仓库的 4 个 Secrets（`ANDROID_KEYSTORE_BASE64`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`）：
     ```bash
     keytool -genkeypair -storetype PKCS12 -keystore familyagent-release.jks -alias familyagent -keyalg RSA -keysize 2048 -validity 9125
     # 导出 Base64（macOS/Linux 用 base64 -w 0 或 base64 -i；Windows PowerShell 用：）
     # [Convert]::ToBase64String([IO.File]::ReadAllBytes('familyagent-release.jks')) | Set-Clipboard
     ```
     切勿将 `.jks` 文件或口令提交到公开仓库，并在本机妥善留存一份备份。
