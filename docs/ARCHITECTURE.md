# FamilyAgent 系统架构说明

> **项目定位**：一款轻量、私有化、开源通用的家庭 AI 助手，严格拆分为 **后端服务端（Go 单二进制 + 内嵌 Admin Web）** 与 **前端客户端（Android 原生 App）** 两大部分。

---

## 1. 核心架构原则

1. **纯前后端分离、零外部运行时依赖**：
   * `server/`（后端）：纯 **Go 单静态二进制 + SQLite (WAL) + 内嵌静态 Admin Web (`//go:embed`)**，跨平台运行于 **Windows / macOS / Linux (`amd64` / `arm64`)**。
   * `android/`（前端）：**Kotlin + Jetpack Compose** 原生 Android App，不写死任何个人域名、Key 或证书，首次启动凭服务端地址与一次性邀请码绑定。
2. **标准单机轻量部署**：
   * Go 单二进制常驻内存仅 **15 ~ 35 MB**，无 Python / Node.js / 独立数据库服务负担，可在低内存 VPS / NAS / Docker 中配合 `systemd MemoryMax=180M` 长期平稳运行。
   * 兼容标准反向代理（Caddy / Nginx）与 `TRUSTED_PROXIES`，支持可选 mTLS 双向证书，Admin Web 默认仅监听本机回环 `127.0.0.1`。
3. **高可用多源路由与容灾**：
   * 支持多供应商按优先级排序、单供应商多模型有序降级、单供应商多 API Key 自动冷却轮换。
   * 同时兼容 Gemini 原生协议（含 Gemini 3 `toolConfig.includeServerSideToolInvocations` 联合工具协议）与 OpenAI 兼容协议。

---

## 2. 系统结构图

```mermaid
flowchart LR
    subgraph Android["前端客户端: android/ (Kotlin + Compose)"]
        Chat["多模态流式对话 (原生 Markdown / 实时阶段进度)"]
        Voice["模式 B 免提电话 (端侧 VAD + 分句 TTS)"]
        FamilyUI["个人设置 / 家庭共享记忆与行程 / 应用内 OTA 更新"]
        ClientTool["端侧工具 (12306 本地查票 / 系统闹钟 / 地图跳转)"]
    end

    subgraph Server["后端服务端: server/ (Go 单二进制, Win/Linux 跨平台)"]
        API["App API (HTTPS/SSE / 鉴权 / 预算熔断 / OTA 中转缓存)"]
        Admin["内嵌 Admin Web (//go:embed, 默认监听 127.0.0.1)"]
        Router["三级容灾编排器 (多 Key → 多模型 → 多供应商)"]
        Profiler["成员习惯画像增量中枢"]
        Updater["GitHub 增量更新器 (ETag / Range / SHA-256 / 回滚)"]
        DB["SQLite WAL 单文件数据库"]
        CloudTool["全球可插拔云端工具 (天气双源竞速 / 汇率 / 联网搜索)"]
        API --- Router
        API --- DB
        Admin --- DB
        Router --- CloudTool
        Router --- Profiler
        Admin --- Updater
        API --- Updater
    end

    subgraph External["外部服务"]
        LLM["Gemini / OpenAI / DeepSeek / Ollama 等多供应商"]
        OpenAPI["Open-Meteo / wttr.in / 汇率 / 搜索源"]
        GH["GitHub Releases (二进制 + APK + checksums.txt)"]
        CN12306["12306 (手机本地网络直查)"]
    end

    Android -- "HTTPS / SSE" --> API
    Router --> LLM
    CloudTool --> OpenAPI
    Updater --> GH
    ClientTool -. "端侧执行并回传结果" .-> CN12306
```

---

## 3. 核心设计亮点

### 3.1 前后端记录分离与成员习惯中枢
* **软删除分离**：手机端删除对话时仅写入 `conversations.user_deleted_at`，手机列表与消息接口自动隐藏；后端数据库保留完整归档，Admin Web 标注「前端已删」并允许按需恢复到手机端或彻底清除。
* **增量画像与严格隔离**：对话结束后异步评估新消息数，以极低成本增量总结成员的习惯、偏好与近期情况，并保存管理员不被覆盖的置顶备注；成员个人画像仅静默注入**该成员本人**的后续对话，严格防止跨成员串味。

### 3.2 端侧工具暂停-回传协议
* 当模型决定调用端侧工具（如 `client_set_alarm`、`client_query_12306`、`client_open_map`）时，后端暂存上下文并通过 SSE 下发 `client_tool_request` + `turn_token`。
* Android 客户端在本地直接执行系统 Intent 或本地网络请求，将结构化结果回传 `/api/v1/chat/tool-result` 唤醒对话继续生成最终回答。

### 3.3 前后端增量更新机制
* **服务端自更新**：通过 GitHub Releases API `If-None-Match` (ETag) 实现低开销增量检查，使用 `HTTP Range` 断点续传拉取对应 `OS/Arch` 二进制并校验 `checksums.txt` SHA-256，保留 `.bak` 备份后原子替换并优雅重启，支持一键回滚。
* **手机端免梯子 OTA**：服务端统一从 GitHub 拉取并校验一次 Android Release APK 后缓存到本地，家庭内所有手机通过已鉴权的 `/api/v1/app/update-apk` 按 `HTTP Range` 断点续传高速下载，本地二次校验 SHA-256 后拉起系统覆盖安装。

### 3.4 集中式数据与 5 分钟迁移
* 所有运行状态集中在单一数据目录（含 SQLite WAL 数据库与更新缓存），支持不停服 `VACUUM INTO` + `scrypt` + `AES-256-GCM` 加密热导出（`.fabak`）与命令行一键还原。
