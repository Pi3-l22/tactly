<div align="center">

<img src="frontend/public/favicon.svg" width="96" alt="Tactly logo" />

# Tactly · 妙回

**开源、私密的高情商聊天助手 —— 用你自己的 AI 模型，把话说得恰到好处。**

[![CI](https://github.com/Pi3-l22/tactly/actions/workflows/ci.yml/badge.svg)](https://github.com/Pi3-l22/tactly/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Pi3-l22/tactly?include_prereleases&sort=semver)](https://github.com/Pi3-l22/tactly/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-f0436b.svg)](LICENSE)
![Platforms](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux%20%7C%20Web-555)

简体中文 · [English](README.en.md)

<img src="docs/images/chat-light.png" alt="Tactly 聊天界面" width="860" />

</div>

---

不知道怎么回 TA 的消息？想说的话总是词不达意？看不懂对方的言外之意？
Tactly 结合你们的关系、聊天记录和你自己的说话习惯，帮你写出**像你本人会说的**得体回复。

- 🔐 **数据只在你手里**：没有账号、没有云端、没有遥测。聊天记录存在本地数据库，API Key 用系统钥匙串加密保存，请求直接发往你配置的模型服务。
- 🔌 **自带模型（BYOK）**：OpenAI、Claude、Gemini、DeepSeek、通义千问、Kimi、智谱 GLM、豆包、硅基流动、OpenRouter、Groq、xAI、Mistral，以及 Ollama / LM Studio 本地模型，或任意 OpenAI 兼容接口。
- 🖥️ **桌面三端 + 自托管 Web**：Windows / macOS / Linux 原生桌面应用；也可以一条 Docker 命令部署到 NAS 或服务器，在手机浏览器里使用（支持 PWA 安装到桌面）。

## ✨ 功能

| | |
|---|---|
| 💬 **四种模式** | **帮我回**（回复对方）· **帮我润色**（改写你的原话）· **帮我开场**（主动开启话题）· **读懂 TA**（分析情绪、意图、潜台词并给出回应方向） |
| ⚡ **流式输出 + 多候选** | 逐字显示生成过程；一次生成 1–3 条候选，左右切换挑选，不满意就「再来一条」 |
| 🎭 **20 种风格** | 高情商、幽默、温柔、直球、稳重、深情……以及情圣、狗头军师、暗恋对象、白月光等特色角色；支持**自定义风格**并**导入/导出风格包**与朋友分享 |
| 👥 **聊天对象档案** | 关系阶段、主动程度、性格、相处方式、共同经历……回复会自动把握分寸，资料只做隐性参考、不会被复述 |
| 🧠 **上下文记忆** | 每个对象一条独立时间线，自动引用最近的聊天记录；可手动记录真实聊天，或**从微信/QQ 截图一键识别导入** |
| 🎓 **口吻学习** | 修改 AI 的回复并「采纳并学习」，Tactly 会提炼你的用词、句式和长度偏好，越用越像你（默认关闭，数据只在本机） |
| 🛡️ **隐私与质量护栏** | 自动拦截资料泄露、提示词注入、「作为 AI」元话语、说话人颠倒、动作旁白等问题，必要时自动修正一次 |
| 🌏 **中英双语** | 界面中文 / English；回复语言可跟随对方自动切换 |
| 🌗 **现代界面** | 深色/浅色主题、响应式布局（桌面双栏 / 手机单栏）、全局搜索（Ctrl/⌘ K） |
| 💾 **备份迁移** | 一键导出加密备份（scrypt + AES-256-GCM），可选择是否包含 API Key；合并或覆盖导入 |

<div align="center">
<img src="docs/images/analysis-dark.png" alt="读懂 TA" width="49%" /> <img src="docs/images/settings-models.png" alt="模型服务设置" width="49%" />
</div>

## 🚀 快速开始

### 桌面版

在 [Releases](https://github.com/Pi3-l22/tactly/releases) 下载对应平台的安装包：

| 平台 | 文件 |
|---|---|
| Windows 10/11 | `Tactly-x.y.z-windows-amd64-setup.exe`（安装版）或 `…-portable.exe`（便携版） |
| macOS 12+ | `Tactly-x.y.z-macos-universal.zip`（Intel 与 Apple Silicon 通用） |
| Linux | `.AppImage` / `.deb` / `.tar.gz` |

首次启动按向导选择模型服务、填入 API Key 即可开始。

> macOS 版本暂未公证，首次打开请在「访达」中右键 → 打开。Windows 便携版：在 exe 旁新建 `data` 文件夹，数据就会保存在其中。

### 自托管 Web 版（Docker）

```bash
docker run -d --name tactly -p 8080:8080 -v tactly-data:/data ghcr.io/pi3-l22/tactly:latest
docker logs tactly   # 首次启动会打印随机登录密码
```

打开 `http://服务器IP:8080` 登录即可。手机浏览器可「添加到主屏幕」作为 App 使用。
更多部署方式（docker compose、HTTPS 反向代理、systemd、环境变量）见 [自托管指南](docs/self-hosting.md)。

### 没有 API Key？

- 本地运行：安装 [Ollama](https://ollama.com) 后 `ollama pull qwen3`，在 Tactly 中选择 Ollama 即可，完全离线。
- 国内可选：DeepSeek、通义千问、Kimi、智谱、豆包、硅基流动等均有免费额度或低价模型，详见 [模型服务配置](docs/providers.md)。

## 🧭 使用技巧

1. **为常聊的人建档**：关系和主动度决定回复的分寸，比任何提示词都管用。
2. **先导入聊天记录**：截图导入或手动记录几轮对话，回复会自然承接上下文。
3. **不确定对方意思时先「读懂 TA」**，再点「按这个方向回复」。
4. **把 AI 回复改成你会说的话，再点「采纳并学习」**，5 条之后它就开始模仿你的口吻。
5. **建立自己的风格**：例如「像认识十年的老朋友，偶尔互怼但关键时刻很真诚」，并导出分享给朋友。

## 🏗️ 技术架构

```
┌──────────────── React 19 + TypeScript + Tailwind v4 + Radix UI ────────────────┐
│               同一套前端，同一套 JSON API（桌面内嵌 / Web 通过 HTTP）            │
└───────────────┬──────────────────────────────────────────┬────────────────────┘
        Wails v3 桌面壳（WebView）                     tactly-server（纯 Go，无 CGO）
        · 原生窗口/对话框/单实例                         · 密码登录、CSRF 防护、SSE 流式
        · 流式事件经 Wails Events                        · Docker / systemd / PWA
                └──────────────────┬──────────────────────┘
                       internal/app  用例编排（生成、对象、风格、学习、备份）
     ┌──────────┬──────────────┬───────────┬────────────┬──────────┬───────────┐
   llm/      prompt/         guard/     learning/     store/     backup/    secrets/
 OpenAI 兼容  提示词与风格模板  输出护栏    口吻学习     SQLite      加密备份    AES-GCM +
 Anthropic   (templates/*.md)  与一次修复  样本与提炼   (modernc)              系统钥匙串
 Gemini
```

详见 [架构说明](docs/architecture.md)。

## 🛠️ 开发

需要 Go 1.26+、Node.js 22+。

```bash
git clone https://github.com/Pi3-l22/tactly && cd tactly
cd frontend && npm ci && npm run build && cd ..

go run ./cmd/mockllm &                         # 无需 API Key 的模拟模型（http://127.0.0.1:11435/v1）
go run ./cmd/tactly-server -addr 127.0.0.1:8080 -no-auth -data ./data
# 另开终端：cd frontend && npm run dev          # 前端热更新（代理 /api 到 8080）

go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 dev                                     # 桌面版开发模式
wails3 build                                   # 构建桌面版到 bin/
```

测试与检查：`go test ./...`、`cd frontend && npm test && npx biome check src && npx tsc --noEmit`。
完整说明见 [开发指南](docs/development.md) 与 [贡献指南](CONTRIBUTING.md)。

## 📚 文档

- [模型服务配置](docs/providers.md) — 各家服务的地址、模型与常见报错
- [自托管指南](docs/self-hosting.md) — Docker、反向代理、环境变量、备份
- [风格编写](docs/styles.md) — 自定义风格与风格包格式、内置风格模板
- [隐私与安全](docs/privacy.md) — 数据存放位置、加密方式、威胁模型
- [架构说明](docs/architecture.md) · [HTTP API](docs/api.md) · [开发指南](docs/development.md)

## 🤝 参与贡献

欢迎提交 Issue 和 PR！特别欢迎：新的风格模板、提示词改进、翻译、模型服务适配。请先阅读 [贡献指南](CONTRIBUTING.md) 和 [行为准则](CODE_OF_CONDUCT.md)。安全问题请通过 [安全策略](SECURITY.md) 私下报告。

## ⚖️ 许可与声明

[MIT](LICENSE) © 2026 Pi3-l22 and Tactly contributors.
特色风格的表达规则参考并改写自多个开源项目，详见 [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES.md)。特色角色为娱乐化表达，不代表任何现实人物观点。

> Tactly 是沟通辅助工具，不是情感操控工具。它的提示词和护栏都以真诚、尊重边界为原则——请同样如此使用它。
