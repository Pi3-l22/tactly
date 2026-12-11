# 模型服务配置 / Provider setup

Tactly 不提供内置模型，需要使用你自己的 API。Key 在本机加密保存，请求直接发往服务商。
Tactly has no built-in model — bring your own key. Keys are encrypted locally and requests go straight to the provider.

在 **设置 → 模型服务 → 添加服务** 中选择服务商，填入 API Key，点击「获取模型列表」选择模型，再「测试连接」。第一个添加的服务会自动成为当前使用的服务。

## 预设一览 / Presets

| 服务商 | 协议 | API 地址 | 推荐模型（示例） | 获取 Key |
|---|---|---|---|---|
| OpenAI | OpenAI | `https://api.openai.com/v1` | gpt-5-mini, gpt-5 | platform.openai.com |
| Anthropic Claude | Anthropic | `https://api.anthropic.com` | claude-sonnet-5-5, claude-haiku-5-5 | console.anthropic.com |
| Google Gemini | Gemini | `https://generativelanguage.googleapis.com/v1beta` | gemini-2.5-flash | aistudio.google.com |
| DeepSeek | OpenAI | `https://api.deepseek.com` | deepseek-chat | platform.deepseek.com |
| Moonshot Kimi | OpenAI | `https://api.moonshot.cn/v1` | kimi-k2-turbo-preview | platform.moonshot.cn |
| 阿里云百炼 Qwen | OpenAI | `https://dashscope.aliyuncs.com/compatible-mode/v1` | qwen-plus, qwen-vl-plus | bailian.console.aliyun.com |
| 智谱 GLM | OpenAI | `https://open.bigmodel.cn/api/paas/v4` | glm-4.5, glm-4-flash | open.bigmodel.cn |
| 火山方舟 豆包 | OpenAI | `https://ark.cn-beijing.volces.com/api/v3` | 推理接入点 ID 或模型名 | console.volcengine.com |
| 硅基流动 | OpenAI | `https://api.siliconflow.cn/v1` | deepseek-ai/DeepSeek-V3 | cloud.siliconflow.cn |
| OpenRouter | OpenAI | `https://openrouter.ai/api/v1` | 任意 `vendor/model` | openrouter.ai |
| Groq · xAI · Mistral | OpenAI | 见应用内预设 | | |
| Ollama（本地） | OpenAI | `http://localhost:11434/v1` | qwen3, llama3.2 | 无需 Key |
| LM Studio（本地） | OpenAI | `http://localhost:1234/v1` | 已加载的模型 | 无需 Key |
| 自定义 | OpenAI / Anthropic / Gemini | 任意 | | |

推荐模型名仅供参考，服务商会不断更新；以「获取模型列表」的结果为准。

## 选择模型的建议

- **日常回复**：选择响应快、中文自然的对话模型即可，例如 deepseek-chat、qwen-plus、glm-4.5、gpt-5-mini、claude-haiku、gemini-flash。
- **推理模型**（DeepSeek R1、QwQ 等）也可用，Tactly 会自动隐藏 `<think>` 思考内容，但速度更慢、费用更高。
- **截图导入**需要支持图片输入的模型（GPT-4o/5、Claude、Gemini、qwen-vl、glm-4v 等）。可在「截图识别模型」中单独指定，平时聊天用便宜模型。
- **多候选**会成倍消耗 Token，按需开启。

## 高级选项

- **Temperature**：默认不发送，使用模型默认值。部分推理模型（如 OpenAI o 系列 / GPT-5）不接受该参数，设置后会报 400。
- **最大输出 Tokens**：默认不发送（Anthropic 协议必须提供，Tactly 自动使用 1024）。
- **自定义请求头**：例如 OpenRouter 的 `HTTP-Referer` / `X-Title`。出于安全考虑，`Authorization` 等鉴权头会被忽略，请使用 API Key 字段。

## 安全限制

公网地址必须使用 **HTTPS**，防止 API Key 明文传输。`http://` 只允许用于 localhost、局域网地址（192.168.x.x、10.x.x.x 等）、`.local` / `.lan` 域名以及 Docker 内部服务名（如 `http://ollama:11434/v1`）。

## 常见错误

| 提示 | 原因与解决 |
|---|---|
| API Key 无效或没有权限（401/403） | Key 填错、过期，或该 Key 没有此模型的权限 |
| 请求太频繁或额度不足（429） | 触发限流或余额不足，稍后重试或充值 |
| AI 服务拒绝了请求（400/404） | 模型名错误、模型不存在，或参数（如 temperature）不被支持。错误详情会显示服务商返回的原因 |
| 无法连接到 AI 服务 | 地址错误、网络不通、需要代理、证书问题；本地模型请确认 Ollama/LM Studio 已启动 |
| 模型的输出不符合要求 | 模型连续两次输出了不合规内容（如泄露资料、多个候选）。重试、换模型，或在「设置 → 通用」关闭「隐私与质量检查」 |
| 当前模型不支持图片 | 截图导入请换用视觉模型 |

### Docker 中访问宿主机的 Ollama

```yaml
services:
  tactly:
    extra_hosts: ["host.docker.internal:host-gateway"]
```

然后在 Tactly 中使用 `http://host.docker.internal:11434/v1`。
