# AGENTS.md — oagentkit/agent

> Agent 编排——ReAct 运行样板/计划先行/反思循环/意图路由/多专家黑板/派发守卫
> module：`github.com/oagentkit/agent` · org：[oagentkit = Open Agent Kit](https://github.com/oagentkit)
> 矩阵分层：**tier 3**（编排层，依赖 llm 等 tier2 门面）

## 本仓包含

```
`iface/`
`msg/`         ← 新增（agent#193 / runtime ADR-0021）：Agent↔模型中立消息数据面
                 （Message/ToolCall/ToolSpec/Delta/Response/Usage + Role/DeltaKind
                 传输词 + DeltaAggregator 归并器；ToolSpec.Mutating 变更性**声明面**
                 agent#205——声明优先、词表兜底）；零依赖（stdlib only），
                 事件词表与模型接口不归本包
`agentrun/`
`roundguard/`
`reflection/`
`router/`
`blackboard/`
`dispatch/`
`clarify/`
```

## 硬规则

### 分层与依赖

- 依赖严格自底向上，**禁止反向依赖**。本仓是 tier 3，只允许依赖 tier ≤ 3 的仓。
- 本仓依赖的矩阵内仓：`llm`、`textx`。
- 改 module 路径必须同步：全部 import、go.mod、README 安装行。

### 错误处理

- 错误哨兵一律 Err 前缀 + stdlib 同型 errors（oekit/pkg/errors 与 stdlib 在 New/Is/As/Unwrap 上同型透传，`errors.Is` 跨包判定成立）；本 org 是纯库层、无 HTTP 业务面，**不使用 BizError**（那是 oekit 有 HTTP 出口宿主的错误载体）——需要结构化错误分类时用各包既有分类学（guardx/toolfail.Class、mcpkit ErrorKind），宿主侧 HTTP 层自行对接 oekit/pkg/errors BizError。
- 所有 error 禁止 `_` 忽略。

### 并发安全

- 禁止裸 `go func`：用 `github.com/oekit/concurrency/async` 的 GoSafe 系列（panic 被 recover）。
- 共享状态用 mutex / atomic 保护；包级全局可变状态用 `atomic.Pointer[T]`。

### API 设计

- 函数选项模式命名 `XxxOption`（禁止裸 `Option`，多包 co-import 会冲突）。
- 导出符号 PascalCase + godoc 注释；包文档放 `doc.go`。

### 日志

- 日志走 `oekit/logx`，组件 logger 用 `logx.Delegating("oagentkit-agent")`。
- 面向用户的最终输出落日志前过 `guardx/fence` 的不可信文本中和。

### 发版顺序

本仓的 `CHANGELOG.md` 由 `matrix-tools/scripts/gen_changelogs.py` 从 git 历史生成，
**不要手改**。发版顺序的**单一副本**见 org 规则仓
[CONTRIBUTING §发版](https://github.com/oagentkit/.github/blob/main/CONTRIBUTING.md#发版)：
**预写待发版段 → 提交 CHANGELOG.md → 在那个提交上打 annotated tag**。
tag 必须落在 CHANGELOG 提交**之后** —— 下游 `go get` 拿到的是 tag 快照，
快照里的 CHANGELOG.md 若缺自己那一段，发布说明就是残缺的。

⚠️ 无参重生成 CHANGELOG 会**吞掉待发版段**：生成器只按已存在的 tag 切段，
`--next-version` 是唯一能产出待发版段的开关。**预写之后、打 tag 之前，
不要跑无参重生成。**

打 tag 前自检依赖地板：内部 `require` 要钉在**打 tag 那一刻**各依赖仓的最新 tag
（`matrix-tools/scripts/verify_tag_floor.py`）。本仓 v0.6.1 段记过实测：tag 被改写后
同名 tag 对应新内容，而下游 `go.sum` 仍记旧 h1 → `checksum mismatch` 硬失败；
tag 不可重打，只能补发新 tag。

## 仓特有纪律

- **编排层不得直连底层实现。** 所有能力经 `llm`/`mcpkit`/`toolgate` 等门面进入，
  不得绕过门面直接调 provider/MCP client。
- 反思循环与黑板协作必须有**深度上限与终止条件**，防止无限循环。
- 派发守卫的 allow 矩阵是白名单，默认拒绝；并有**自派发拒绝**（防止无限递归）。
- **防过度抽象红线（agent#177）：多 Agent ≠ 多个 ReAct 循环。** 新增「多专家
  协作」类能力时，确定性调度判据（可达性 / 递归上限 / 并发 / 优先级 / 预算 /
  上下文可见性）**一律进既有归属面**（`agent/dispatch`、`agent/blackboard`、
  `toolgate/toolsched`、`goagent-kernel/scheduling`、`llm` 预算面、`promptx`
  注入面），只有**决策内容**（派谁、给多少预算、共享什么、失败降级到哪）留在
  宿主编排代码——禁止在 agent 层新建第二份调度判定。判据级归属表见
  [`matrix-tools` ADR-001 附录 §六](https://github.com/oagentkit/matrix-tools/blob/main/docs/adr/ADR-001-三层边界与八机制归属.md)，
  机读单源 `modules.json` `mechanisms.scheduling.criteria`，落点越界由
  `verify_mechanism_ownership.py` 判红。

## 明确不属于本仓的

| 能力 | 归属 |
|---|---|
| 文本/差异/会话/报告 | `github.com/oagentkit/textx` |
| 事件总线/流控/子进程/热插拔/钩子 | `github.com/oagentkit/runtime` |
| 脱敏/出口围栏/权限/沙箱解析/审计 | `github.com/oagentkit/guardx` |
| DB 队列与选主 | `github.com/oagentkit/queue` |
| 通用 errors/stringx/encoding/mathx | `github.com/oekit/pkg` |
| goroutine 池/单飞/重试/令牌桶 | `github.com/oekit/concurrency` |
