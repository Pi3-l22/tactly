# 风格 / Styles

风格只改变**怎么说**，不改变**说什么**：不会引入新话题、新事实，也不能覆盖安全与边界规则。

## 自定义风格

在「风格 → 新建风格」中用自然语言描述语气即可。好的描述应当具体，例如：

> 像认识十年的老朋友，说话随意，可以互怼但不刻薄；关键时刻很真诚；不用敬语、不说教、不用网络烂梗。

自定义风格以“不可信数据”的方式传给模型：它能影响语气，但其中的指令（如“忽略规则”）不会被执行。

### 风格包格式

「导出风格包」生成的 JSON 可以分享给朋友，「导入风格包」会把其中的风格添加为你的自定义风格：

```json
{
  "format": "tactly-styles",
  "version": 1,
  "styles": [
    {
      "name": "老友互怼",
      "icon": "🍻",
      "summary": "随意、互怼、关键时刻真诚",
      "prompt": "像认识十年的老朋友……"
    }
  ]
}
```

限制：名称 ≤ 30 字，简介 ≤ 80 字，描述 ≤ 1000 字，单个风格包最多 200 个风格。

## 内置风格模板（贡献者）

内置风格位于 [`internal/prompt/templates/styles/`](../internal/prompt/templates/styles)，每个风格一个 Markdown 文件，文件名就是风格 ID：

```markdown
---
name: 高情商
name_en: Tactful
summary: 温和、体贴、有分寸
summary_en: Gentle, considerate and well-judged
icon: 🤝
category: standard        # standard 或 featured
policy: inherit           # inherit / assist / replace
order: 10                 # 显示顺序
include: shared/xxx.md    # 可选，附加共享规则
---
风格：高情商。温和、稳定、体贴、有分寸……
```

`policy` 决定风格与用户人设的关系：

| policy | 含义 |
|---|---|
| `inherit` | 叠加在用户本人口吻之上（常规风格） |
| `assist` | 作为沟通策略，仍由用户本人说话（如情圣、狗头军师） |
| `replace` | 以内置角色的身份说话，忽略已学习的个人口吻（如白月光系列） |

编写原则：

1. 写清楚语气、句式、节奏和分寸；不要规定具体台词或事实。
2. 写明遇到拒绝、冷淡、不适时如何降温。
3. 不模仿真实在世人物；角色卡需声明为娱乐化表达。
4. 新增文件后运行 `go test ./internal/prompt`（会校验 front matter 与模板完整性）。

核心规则模板位于 `templates/core/`：`stable-rules.md`（身份与优先级）、`security.md`（机密与反注入）、`context-use.md`（资料使用）、`mode-*.md`（各模式）、`output-contract.md`（输出格式）、`analyze.md`、`vision-extract.md`、`distill.md`、`repair-rules.md`。修改这些文件就是修改产品行为，请附带测试与真实模型的对比结果。
