# agent CHANGELOG

> 本文件由 `matrix-tools/scripts/gen_changelogs.py` 从 git 历史生成，按 tag 切段、取每段内的 conventional commit 渲染。

## [v0.21.1] — 2026-12-26

### 修复(agentrun)：流式重试/failover 的残缺尝试先判空再解引用——OnUsage 与 ModelRetry 同开不再 panic（agent#248）

Config.OnUsage（流式每轮用量回调）与 ModelRetryConfig/ModelFailoverConfig（流中
失败恢复）是正交的文档化能力。mid-stream 失败的尝试在事件副本流尾部以
*adk.WillRetryError 收口，streamDeltas 对其返回 (nil, nil) 丢弃残缺消息；handle
却在 err==nil 分支里、跳过判空之前先解引用 full.ResponseMeta——full 为 nil 时
nil 指针 panic，把可恢复的失败升级成整 Run 崩溃（OnUsage 为 nil 时 h.onUsage!=nil
短路侥幸不炸，既有恢复测试都没挂 OnUsage 故全绿）。
修法：streamDeltas 返回后立即判 full == nil 即 return nil（丢弃本次残缺尝试，
后续重试/切备事件随后到达），先于耗时计算与 ResponseMeta 解引用。
回归测试：issue_235_test.go 新增 ModelRetryConfig / ModelFailoverConfig 两个
mid-stream 恢复 + OnUsage 用例（stub 成功轮附 ResponseMeta 用量）——修复前
agentrun.go:676 nil 指针 panic 实测复现，修复后恢复终稿且 OnUsage 仅在成功轮
回调一次。

### 修复(agentrun)：TestRunStreamingUsageDuration 下界加容差——墙钟取整/调度边界差不再随机判红（agent#247）

用例守的是「用量耗时测量点覆盖生成窗口、耗时非恒 0」，却拿注入的 120ms 帧间隔当
无容差硬下界。DurationMS = time.Since(start).Milliseconds() 为整数毫秒向下取整，
且测量起点（handler 拿到模型流）与 mock 睡眠起点存在调度边界差——并行测试负载下
实测 118ms < 120ms 判红（测量点本身正常）。
下界改为 chunkDelayMS/2（60ms）：留出墙钟取整与调度容差，仍远高于 0、足以守住
「测量点被改坏 / 耗时恒 0」的回归面；同步更新用例注释写明容差理由。

### 修复(agentrun)：直接返回判据改用末条角色事实位——空/空白工具结果归 EmptyContent=true（agent#245 #246）

SetToolReturnDirectly 的直接返回判定原先写成 `!sawFinal && lastToolText != ""`：
工具结果为 "" / 仅空白时判据被空文本挡掉，sawFinal 保持 false，最终流入
FinalMissingError{EmptyContent:false}（文案「未产出最终文本」），与注释承诺的
「空结果按空终稿口径走 finalMissingError(true)」相反，消费方按 EmptyContent 分流
重试策略时会把空工具结果误判成「没终稿」。
修法：reactHandler 新增独立事实位 lastWasTool（tool 结果消息置 true、assistant
消息复位 false），直接返回判据改为 `!sawFinal && lastWasTool`，进入后允许
lastToolText == ""，统一由既有 TrimSpace(finalText)=="" 产出
finalMissingError(true)。EventText 与 assistant 终稿同口径——仅非空文本外发。
回归测试：TestRunToolReturnDirectly_EmptyResultEmptyContent 覆盖 "" 与仅空白
两形态，断言 *FinalMissingError{EmptyContent:true}；既有非空直接返回的
EventText 恰一次断言保持通过。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.17.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.16.0` | `v0.17.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.28.2

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.28.1` | `v0.28.2` |
| `github.com/oekit/logx` | `v0.19.0` | `v0.19.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.28.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.28.0` | `v0.28.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(agentrun)：格式化漏网测试 + 删掉误提交的无断言探针

现象
agent 的 main CI 从 78df269（feat(agentrun): 采纳 adk.SetToolReturnDirectly，
#241）起红在 Lint job：
    以下文件需要格式化（请运行 make fmt）：
    agentrun/return_directly_test.go
    agentrun/zz_probe_rd_test.go
Test / CHANGELOG coverage / Receipts / Matrix registration / API lifecycle
全绿——红的只是 gofmt 一道。
根因
#241 提交时带进两个未格式化文件，其中 agentrun/zz_probe_rd_test.go 是**探索用
探针**（74 行、零断言，只有 t.Logf 打印事件流）：它恒真通过，在测试二进制里
冒充一条「覆盖」，同时把 Lint 判红。
改了什么
- agentrun/return_directly_test.go：gofmt（纯格式化，断言一字未动）。
- agentrun/zz_probe_rd_test.go：删除——零断言探针不进仓。它引用的 directIn /
  directOut 定义在 return_directly_test.go（真测试，带 t.Fatalf 断言），
  删除后类型仍有使用者，编译面不变。
判据与自证
本 PR 不改行为，判据即门禁本身：
- gofmt -l . 无输出（修复前：agentrun/return_directly_test.go、
  agentrun/zz_probe_rd_test.go 两处未格式化）；
- go vet ./... 通过；
- go test ./... -race -count=1 全绿（删除探针后断言数不变——它本就没有断言）；
- 矩阵级扫描：origin/main 上按 (^|/)zz_[^/]*\.go$、probe_、scratch 全量检索，
  修复前仅 agentrun/zz_probe_rd_test.go 一处命中，修复后零命中。
未核验边界
- 本 PR 修的是他人 PR（#241）留下的残留，不含任何功能改动；#241 的行为变更
  （adk.SetToolReturnDirectly 接入终稿判定）未在本 PR 触碰。
- 仅 darwin/arm64 实跑，linux 未验证。


## [v0.21.0] — 2026-12-25

### 新增(agentrun)：采纳 adk.SetToolReturnDirectly——工具直接返回语义接入终稿判定（eino v0.9.24+）

eino v0.9.24 新特性采纳（探针实测发现采纳缺口）：
- 工具执行中调 adk.SetToolReturnDirectly(ctx) 请求「本次结果直接作为
  终稿」——eino 运行在工具结果后自然终止，此前 reactHandler 的终稿
  判据（assistant 且无 tool_calls）不覆盖该形态，Run 误报
  「未产出最终文本」
- 采纳：handler 记录末条 tool 结果原文，干净结束 + 末条=tool 消息
  ⇒ 直接返回形态成立，结果原文即终稿（判据排他性：正常流程 tool 之后
  必有下一轮模型调用，走到这里只可能是直接返回）
- 语义如实声明：终稿=结果原文 JSON 直通（不做解包，结构化提取归调用方）
- 事件面：EventToolResult 照常外发 + EventText 恰好一次等于终稿
- Tools 字段 godoc 补能力说明；测试钉住全链（事件形态+原文直通语义）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.90.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.89.1` | `v0.90.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）


## [v0.20.0] — 2026-12-24

### 新增(agentrun)：透传 adk ModelRetryConfig/ModelFailoverConfig——补流中失败恢复（agent#235）

- Config 新增 ModelRetryConfig / ModelFailoverConfig，原样喂给 adk.ChatModelAgentConfig
- NewModelRetryBackoffFunc 把 llm/port.BackoffCurve 平移为 adk BackoffFunc（attempt 1 基）
- Validate 双层门控：与 llm RateLimitRetryModel / FailoverModel 装饰器互斥（构造期拒绝防双计）
- 流式事件流尾部 *adk.WillRetryError 映射为 EventAttemptRetry 并丢弃残缺尝试消息（不误判失败/不计数）；
  mid-stream 失败可经 ADK 重试/切备模型恢复
- 测试：双层门控、回调必填、mid-stream retry/failover 恢复、退避曲线平移

- 杂务(fmt)：gofmt -s 对齐 reactHandler/planEventHandler 字段对齐

## [v0.19.1] — 2026-12-24

### 重构(agentrun)：工具结果事件改读消息自带 ToolName——删两份 id→name 回填 map

eino 的 ToolsNode（compose/tool_node.go）与 adk 工具包装（wrappers.go）在
构造 tool 结果消息时恒填 schema.WithToolName（含 UnknownToolsHandler 兜底
路径）——reactHandler 与 planEventHandler 此前各自维护 toolCalled map
（assistant 声明到达时记、tool 结果到达时查表回填），纯手搓上游已有能力：
两份状态、两条回填循环，且流式窗口内依赖 assistant 声明先到。改为直接读
mv.Message.ToolName：删约 14 行状态与代码，事件语义增量=流式下 tool 事件
不再依赖声明先到。既有事件配对测试全量通过（工具名从桩模型经真实
ToolsNode 填充，钉住了上游行为）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.28.0

## [v0.19.0] — 2026-12-24

### 修复(agentrun)：PlanAndExecute 重试接上副作用守卫与限流退避门控

P&E 的 WithRetry 此前整程重跑不接 SideEffectTracker——事件出口（agent#201）
就绪后守卫才接得上，但重试分支没跟上：首轮已真机生效的变更类工具随
「计划重来一遍」整体重放（邮件重发/部署重跑）。守卫语义与 Run 的
runWithRetry 对齐（godoc 本就承诺 WithRetry 语义一致）：
- SideEffectTracker.Wrap 观测首轮事件，重跑前判 MutatingTool；
  判定输入经 PlanExecuteConfig 新增的 NonMutatingTools/MutabilityClassifier
  校正（与 Config 同名三字段语义一致），RetryAfterMutation=true 放行
- 限流退避同门控：Retry-After 仅限流失败采信、超钳制不重跑
- 刻意差异如实声明：无「思考救回」（P&E 错误形态不携带末轮思考）
测试四用例：守卫主路径（工具不重放+无重试痕）/ RetryAfterMutation 放行 /
豁免集校正 / 无工具调用不误伤。
* style: gofmt

### 修复(agentrun)：错误路径上取消后台 ADK 运行——drain 提前报错不再让后台继续烧钱/跑工具

## 问题（现象）
agentrun 的 Run / PlanAndExecute 在 drain ADK 事件流时一旦**提前返回错误**
（模型故障、工具故障、流式读取失败等），只把错误抛给调用方，**从不取消这次
ADK 运行**。ADK 的事件通道是无界的（生产者不阻塞），所以错误返回之后后台那次
运行仍在继续：继续调模型（烧钱）并继续执行工具（有副作用——变更类工具的
副作用不可回滚）。调用方拿到错误时，既不知道后台还在跑，也没有任何手段叫停它。
## 根因
两处 runner.Query 都没取 ADK 的取消句柄（eino adk.WithCancel），错误路径直接
return——ADK 运行没有任何被叫停的入口。事件通道无界只决定了「后台能继续跑」，
「没人叫停」才是洞本身。
## 改动
- agentrun/cancel.go（新增）：newRunCancel 接缝。生产取 eino 真句柄
  adk.WithCancel；单独成文件是为了给「错误路径上是否真的叫停了后台运行」留一个
  可观测点（测试替换它即可断言调用与否与取消模式，不必去观测 eino 内部状态）。
- agentrun/agentrun.go 的 run()：Query 挂上取消句柄；drainEvents 返回非 nil
  error 之后、**把错误返回给调用方之前**，调用
  cancelFn(adk.WithAgentCancelMode(adk.CancelImmediate))。
- agentrun/planexecute.go 的 planExecuteOnce()：同上（Query 带上 cancelOpt）。
三条纪律：
- **只在错误路径取消**。成功路径不取消——那时迭代器已耗尽，ADK 运行本已结束，
  取消是无意义的空操作。
- **不等**。CancelHandle.Wait() 是阻塞的，错误路径上等它会把调用方挂住；
  取消函数的返回值最多忽略掉。
- **不拿取消错误替换原错误**。原错误才是调用方要的诊断信息（错误分类块
  errors.Is(err, adk.ErrExceedMaxIterations) 的语义一字未动）。
## 验收判据（接线层 + 取消手段有效性）
新增 agentrun/cancel_test.go：
① TestRunCancelsBackgroundADKOnError——Run 错误路径确实调用取消 1 次，且模式为
   adk.CancelImmediate；
② TestRunDoesNotCancelOnSuccess——成功路径不调用取消；
③ TestPlanExecuteCancelsBackgroundADKOnError——P&E 错误路径同①；
④ TestCancelImmediateStopsRunningADKRun——取消手段本身有效：叫停一次**在飞的**
   ADK 运行（模型第二次调用阻塞在流上）后，该运行终止，解除阻塞后也**不再发起
   新的模型调用、不再执行新的工具**（模型调用数与工具副作用计数均不增长）。
变异自证（判据有牙齿，/tmp/c_teeth：把 agentrun.go / planexecute.go 恢复成
18f9e08 = origin/main，保留新测试与接缝文件，实跑）：
- 指向基线实现：① 红，错误原文「错误路径上应当取消后台 ADK 运行 1 次，实际 0 次」；
  ③ 红，错误原文「P&E 错误路径上应当取消后台 ADK 运行 1 次，实际 0 次」；
  ② 与 ④ 绿（这两条本就不依赖修复，② 是①的正对照）。
- 另做对照组（把④里的 cancelFn 调用去掉）：④ 红，错误原文「取消后 ADK 运行
  没有终止（事件流未收口）」——证明④不是恒真断言。
- 修复后：四条全绿。
全量校验：gofmt -l . 无输出；go vet ./... 干净；go test ./... -race -count=1
全绿（agentrun/blackboard/clarify/dispatch/msg/reflection/roundguard/router）。
## 未核验边界（明确未核验，不是「绿的」）
- **端到端层未覆盖**：「agentrun 真实错误路径下后台 ADK 仍在发起新的模型调用 /
  执行新的工具」这一层没有直接测到。原因是 eino v0.9.21 上 drain 的错误来源
  只有 ADK 错误事件与流式 handler 错误（零分片 / 接收失败 / 合并失败），而这两
  类错误在 ADK 侧几乎**同步**终止该次运行：实测模型故障、工具故障、角色不匹配
  等场景，Run 返回后模型调用数与工具副作用计数均不再增长——构造不出稳定的
  「ADK 仍在跑」的窗口。故本次交付的是①~④覆盖的两层（接线层 + 取消手段有效性），
  端到端层如实留白，不用恒真测试充数。
- **生产语义变化未实测**：本次给每次 Query 都挂了取消句柄（adk.WithCancel 会在
  图里注册取消检查点）。既有回归测试全绿，但真实模型/网关下的行为差异未实测。
- **取消是协作式的**：eino 文档明言「忽略 ctx 取消的用户代码无法被框架强杀」。
  已在执行的工具若自身不理会 ctx，其副作用仍可能发生——取消保证的是「不再发起
  新的模型调用、不再进入新的工具节点」。

### 修复(clarify)：否定判定与选项匹配统一为「按出现位置」口径——否定词不再靠整串相等

组件体检（2026-12-11）点名的方向性错误：否定判定用整串相等（a == neg+opt），而选项
匹配走宽松 Contains，两套口径打架 ⇒「不是第一个」「我觉得不是删除数据库」被解析成
肯定；二元翻转还会选中用户明确拒绝的选项。
改法：
- 否定判定与选项匹配看同一批出现位置：否定词覆盖该次出现首字符 / 否定词之后的同子句
  作用域（句读即止，逗号后不受影响）/ 否定词紧接其后（顺序变化）；
- 选项文本以否定词开头 ⇒ 该次出现是选项的否定形态本身（「不确定」之于「确定」、
  「不可以」之于「可以」），算肯定命中；否定词紧邻其前时（「不」+「不可以」）则是对
  该选项的否定；
- 二元翻转加护栏：被否选项与翻转目标互为子串（{删除数据库,删除}，同一动作的粗细两种
  说法）时禁止翻转；否定与肯定线索并存 ⇒ 歧义走放弃（ok=false），不猜；
- 保留上游既有语义：英文否定（agent#146 的整串拼接口径）、多位序数（agent#147）。
新增 clarify/clarify_negation_test.go：表格驱动 19 例 + 翻转安全 7 例 + helper 单测 +
固定种子（20261211 / 3000 例）属性测试，性质为 P1「被用户否定的选项永不会被选中」、
P2「否定表达不会被解析成肯定」、P3「纯肯定仍命中目标」。
判据有牙齿：同一条属性判据指向修复前的实现即判出违例（首个：选项
[第二个 同意 知道] + 答案「不支持知道哦」⇒ 旧实现 picked=「知道」），修复后 0 违例。
验证：gofmt -l 无输出；go vet ./... 通过；go test -race -count=1 ./... 全绿（9 包）。

### 修复(go.mod)：go 指令回落 1.24.0——上一 bump 提交被本地 go 1.27 顺手抬高，CI（GOTOOLCHAIN=local, go 1.24）无法 download

- 4d79612

### 修复(test)：并发 swap 用例的 hits 通道容量对齐读者数（4）——不足则 close(stop) 后 chan send 死锁（CI 10min 超时实证）

- 2af0933

### 修复(router)：否定钩子原子快照——热路径无锁读与替换构成无竞态读写对（agentkit#168 上游收口）

- SetOnNegationHit 原子替换（nil 注销），OnNegationHit var 保留为初始化缺省镜像
  （llm#130 同款语义：包外直写不再生效也不再构成 data race）
- 经门面注册（agentkit/router.SetOnNegationHit）此后走上游 setter

### 修复(agentrun)：WithRetry 仅限流失败采信 Retry-After——陈旧建议不得吞掉非限流失败的重试（#91）

- a39bf4a

### 修复(agentrun)：IsMutatingTool 分段覆盖规范名形态（server.工具名），豁免集跨形态互认（#90）

- 8a9680d

### 修复(dispatch)：NewGuard 对 maxDepth<=0 构造期 panic——深度漏配装配期暴露而非运行期静默全拒（#89）

- c0bf400

### 修复(agentrun)：ErrIterationBudgetExhausted 改成因分类判据——末轮工具失败不再误标为预算耗尽（#88）

- 386f8dc

### 修复(agentrun)：streamDeltas 全部退出路径 exactly-once Close 流（#77）

eino 契约（schema/stream.go）：reader 必须恰好 Close 一次——无论循环正常
结束还是 break/return 提前退出；且 Close 不幂等（裸 Pipe 流 double-close
会 panic）。streamDeltas 此前只有 Recv 错误路径关流，干净 EOF break、零
分片与 concat 错误 return 三条路径全漏——与 llm#80 同缺陷形态（llm
v0.21.0 发版注记点名移交本仓）。ADK 事件流是 Copy 扇出的子副本：子流不
Close 则父流 closedNum 永不收口，上游生产者 goroutine 挂死在 Send 上；
每个流式轮次还滞留一个未关副本。
修法：defer + sync.Once——EOF/错误/取消/panic 全部退出路径恰好关一次，
once 兜住 Close 不幂等（Recv 错误路径的手动关流移除，统一由 once 收口），
defer 兜住 panic 路径。
失败测试先行（Copy(2) 扇出桩，llm#80 同款探针——已关子流再 Recv 报
ErrRecvAfterClosed，未关子流恒可重复 Recv 出缓存 io.EOF）：
TestStreamDeltasClosesOnEveryExitPath 钉住四条退出路径
① 干净 EOF（正常完成）② 零分片（agent#46 形态）
③ Recv 错误（回归不退化）  ④ concat 错误（分片角色不一致）。
close #77

### 修复(clarify)：选项匹配精确优先+否定前缀防护——「不是」不再命中「是」（#69）

- 5ae9061

- 构建：oekit 依赖地板追平——github.com/oekit/concurrency@v0.52.0 github.com/oekit/logx@v0.16.0（跨 org 地板波 reverse_floors）
- 构建：依赖地板对齐——pkg → v0.61.4
- 构建：依赖地板对齐——pkg → v0.61.3
- 构建：解决 go.sum 冲突（rebase 时同 module 两版本取高者）
- 构建：解决 go.mod 地板冲突（rebase 时同 module 两行版本取高者）
- 构建：依赖地板对齐——pkg → v0.61.2
- 构建：依赖地板对齐——pkg v0.60.0 → v0.61.1

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.5

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.27.4` | `v0.27.5` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）
* docs(changelog): 重刷待发版段——纳入本次地板 bump
由 bump_dep_floors.py 自动重刷（matrix-tools#350）。
本提交**只**改 CHANGELOG.md——生成器按「实际改了哪些文件」剔除零信息量
提交，混入别的文件会让该判据失效。

- 杂务(changelog)：预写 v0.19.0 待发版段

* chore(deps): 依赖地板追到最新——github.com/oekit/pkg v0.89.1
| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.89.0` | `v0.89.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）
* docs(changelog): 预写 v0.19.0 待发版段
由 release.py prewrite 生成。
本提交**只**改 CHANGELOG.md——混入别的文件会被 squash 合成一个提交，
生成器按「实际改了哪些文件」剔除零信息量提交的判据就会失效。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.89.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.88.1` | `v0.89.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.55.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.54.0` | `v0.55.0` |
| `github.com/oekit/logx` | `v0.18.0` | `v0.19.0` |
| `github.com/oekit/pkg` | `v0.87.0` | `v0.88.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.54.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.52.0` | `v0.54.0` |
| `github.com/oekit/logx` | `v0.16.0` | `v0.18.0` |
| `github.com/oekit/pkg` | `v0.85.0` | `v0.87.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.52.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.51.0` | `v0.52.0` |
| `github.com/oekit/logx` | `v0.15.1` | `v0.16.0` |
| `github.com/oekit/pkg` | `v0.82.0` | `v0.85.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.85.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.84.0` | `v0.85.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：三方依赖全量升级到最新（2026-12-20）

- .
由三方依赖升至最新兼容版 + go mod tidy 生成；本地 go build/vet/test 全绿。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.84.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.83.0` | `v0.84.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.51.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.49.0` | `v0.51.0` |
| `github.com/oekit/pkg` | `v0.79.0` | `v0.83.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.4

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.27.3` | `v0.27.4` |
| `github.com/oekit/concurrency` | `v0.48.0` | `v0.51.0` |
| `github.com/oekit/pkg` | `v0.79.0` | `v0.82.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG **条目**（版本段由发版的 `prewrite` 生成；本仓已有待发版段时，同 PR 会把它重刷到含本次提交——见 PR 正文「待发版段」一节）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.12

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.11` | `v0.21.12` |
| `github.com/oekit/concurrency` | `v0.34.0` | `v0.35.0` |
| `github.com/oekit/pkg` | `v0.46.0` | `v0.47.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.11

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.10` | `v0.21.11` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.10.7

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.10.6` | `v0.10.7` |
| `github.com/oekit/concurrency` | `v0.31.1` | `v0.31.2` |
| `github.com/oekit/logx` | `v0.9.0` | `v0.9.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.6

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.5` | `v0.21.6` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.4

llm v0.21.4（WithRateLimitRetry 模型级 429 退避装饰，llm#100）落地，地板同步追平。
兼容性实测：go build / go vet / go test -race -count=1 ./... 全绿，go mod tidy -diff 无漂移。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/logx v0.8.10

logx v0.8.10 落地，发版时刻地板时效门禁要求追平（matrix-tools#188 发版链）。
兼容性实测：go build / go vet / go test -race -count=1 ./... 全绿，go mod tidy -diff 无漂移。

- 杂务(deps)：依赖地板追到最新——concurrency v0.28.4 / logx v0.8.9 / pkg v0.37.4 + 矩阵新 tag（按本仓依赖取齐）

发版时刻地板时效门禁（verify_tag_floor --ref HEAD）要求追平（matrix-tools#188 发版链）。
兼容性实测：go build / go vet / go test -race -count=1 ./... 全绿，go mod tidy -diff 无漂移。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.0` | `v0.21.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(build)：补统一 Makefile——本地 ci 门禁与共享 CI 同口径（agentkit#138）

- 测试(agentrun)：Retry-After 超钳制用例对齐 pkg#343 语义（oekit/pkg v0.42 起传输层弃置超长建议）

pkg v0.42.0 的 parseRetryAfter 对 >5min 建议返回 0（防 int64 溢出），700s 建议
不再进 sink——「建议超钳制不重跑」用例的前提不可达。改写为钉新栈语义：建议
被传输层弃置后 WithRetry 按本地退避重跑一次、恒 429 仍如实上抛。Run 侧门控
（agent#91）保留为纵深防御，注释同步。


## [v0.18.3] — 2026-12-12

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.4

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.27.3` | `v0.27.4` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.49.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.48.0` | `v0.49.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.3

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.27.2` | `v0.27.3` |
| `github.com/oagentkit/textx` | `v0.14.1` | `v0.16.0` |
| `github.com/oekit/concurrency` | `v0.46.0` | `v0.48.0` |
| `github.com/oekit/pkg` | `v0.78.0` | `v0.79.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）


## [v0.18.2] — 2026-12-12

### 修复(agentrun)：双计防线接线——流式路径打 llm.SkipCallbacksUsage 标记（#266）

llm 侧已把 Client 私有的防重标记泛化为导出原语 llm.SkipCallbacksUsage
（llm v0.27.3 起，PR #272）。本 PR 是 agent 侧的**消费方接线**。
## 问题
Config.OnUsage 是**流式专用**的每轮用量出口——由本包收流后从 ResponseMeta
提取。若宿主同时挂了 llm.NewUsageHandler（eino callbacks 面板），两路记的是
**同一次物理调用**：agentrun 侧从尾帧取 usage、handler 侧从 eino 的
OnEnd / OnEndWithStreamOutput 取 usage ⇒ 同一笔被记两次 ⇒ token 账单翻倍，
且没有任何运行期信号。此前这层防线只存在于 llm/usage.go 的注释纪律里
（「择一装配」），没有任何机制化保证。
## 改动
- agentrun/agentrun.go：run() 里在**流式路径**（!cfg.DisableStreaming）且
  cfg.OnUsage 非空时，于 run ctx 打 llm.SkipCallbacksUsage(ctx)——
  与 llm 侧 Client 打标落到**同一枚** ctx 标记（usageAccountedCtxKey），
  防重判据只此一份。
- agentrun/issue_266_test.go：两条契约用例（见下）。
⚠️ 只在流式路径打标：Config.OnUsage 按 godoc 是流式专用（非流式路径不触发），
非流式路径打标会让 callbacks 侧的用量记录被静默吞掉（token 看板失明）。
## 验收判据（llm#266：标记机制 + 双挂场景不双计）
① TestRunStreamingUsageNoDoubleCount——流式 + 双挂（OnUsage 与 handler 同时
   装配）：agentrun 侧记满 2 轮，callbacks 侧一条都不记（同一次物理调用只记一次）。
② TestRunNonStreamingUsageNotSuppressed——非流式 + 双挂：agentrun 侧 0 轮
   （OnUsage 流式专用），callbacks 侧**照常记**。② 是①的**正对照**：它证明
   handler 在本链路里真的会触发（否则①的「0 条」是空断言、什么都证明不了），
   同时钉住「非流式不得打标」。
变异自证（判据有牙齿，两次都按预期转红）：
- 抽掉标记（条件恒假）⇒ ① 红，错误原文「callbacks 侧不得再记同一笔（会双计）:
  got 2」——handler 确实记了 2 笔，正是真实双计形态；
- 标记恒真 ⇒ ② 红，错误原文「非流式路径不得打标——callbacks 侧应照常记」。
## 依赖地板
go get github.com/oagentkit/llm@v0.27.3 顺带把 textx v0.14.1 → v0.15.0、
oekit/concurrency v0.46.0 → v0.47.0 一并追平（发版时刻地板时效门禁要求）。
## 门禁（本地实跑）
GOWORK=off go build ./... ✅
GOWORK=off go vet ./... ✅
GOWORK=off go test -race -count=1 ./... ✅ 8 个包全绿
gofmt -l . ✅ 空

### 修复(agent)：补齐编排入口的观测面与取消感知（agent#201-#205）

agent#201 agentrun: PlanAndExecute 加 RunOption 事件出口——planner/executor/replanner
三路产出映射进观测面（新增 plan/replan 两型，执行器走既有词表）；WithRetry 同构支持
（retryQuery 完整替换 goal），重试留 EventAttemptRetry 痕迹。
agent#202 msg: DeltaAggregator.Response() 回填已累计 Usage——计量与内容同一出口；
未上报仍为 nil（Response.Usage 契约不变）。
agent#203 blackboard: Convene 每轮边界与每位专家前查 ctx.Err()——取消后不再烧满
MaxRounds 与全部专家调用。
agent#204 agentrun: 重试等待改 NewTimer+Stop（waitCtx）——ctx 先取消时计时器即刻释放，
不滞留到自然触发。
agent#205 msg/agentrun: ToolSpec 增 Mutating 声明字段（nil=未声明）；新增
IsMutatingSpec（声明优先、词表兜底）与 MutabilityFromSpecs——未声明工具的词表行为
逐字不变。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.46.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.45.0` | `v0.46.0` |
| `github.com/oekit/pkg` | `v0.76.0` | `v0.78.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）


## [v0.18.1] — 2026-12-11

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.2

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.27.1` | `v0.27.2` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）


## [v0.18.0] — 2026-12-10

### 新增(msg)：中立消息数据面——Message/Usage 四重身 canonical（agent#193 / runtime ADR-0021）

- Message/ToolCall/ToolSpec/Delta/ToolCallFragment/Response/Usage +
  Role/DeltaKind 传输词 + DeltaAggregator 归并器（判据随迁：按 Index 归组、
  usage 增量累加、Index<0 丢弃记账、零值可用）
- Usage canonical 五字段（含 CachedTokens/ReasoningTokens——止住四份
  Usage 各自加字段的口径分叉）；零依赖（stdlib only）
- 边界写进包文档：事件词表不归本包（ADR-0011 冻结面）、模型接口不归本包
  （ADR-0003 接缝判据）、域形状（CostUSD/int64/DurationMS）保留对译
- 登记 AGENTS 包清单 + api-lifecycle（Experimental, since v0.18.0）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/logx v0.15.1
- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.45.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.44.0` | `v0.45.0` |
| `github.com/oekit/pkg` | `v0.73.0` | `v0.76.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.44.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.44.0` | `v0.44.1` |
| `github.com/oekit/pkg` | `v0.73.0` | `v0.75.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.44.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.43.2` | `v0.44.0` |
| `github.com/oekit/pkg` | `v0.71.0` | `v0.73.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
无站点生成物（该仓不需要）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.71.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.70.1` | `v0.71.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.43.2

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.43.1` | `v0.43.2` |
| `github.com/oekit/logx` | `v0.14.0` | `v0.15.0` |
| `github.com/oekit/pkg` | `v0.70.0` | `v0.70.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.27.0` | `v0.27.1` |
| `github.com/oagentkit/textx` | `v0.14.0` | `v0.14.1` |
| `github.com/oekit/concurrency` | `v0.43.0` | `v0.43.1` |
| `github.com/oekit/pkg` | `v0.69.0` | `v0.70.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


## [v0.17.1] — 2026-12-05

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.69.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.68.2` | `v0.69.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.43.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.40.0` | `v0.43.0` |
| `github.com/oekit/logx` | `v0.12.1` | `v0.14.0` |
| `github.com/oekit/pkg` | `v0.61.5` | `v0.68.2` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.42.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.40.0` | `v0.42.0` |
| `github.com/oekit/logx` | `v0.12.1` | `v0.14.0` |
| `github.com/oekit/pkg` | `v0.61.5` | `v0.65.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


- 文档(agents)：防过度抽象红线——确定性调度判据进既有归属面（issue #177）
- 文档(adr)：ADR-001 分面声明——治理面 canon 指向 matrix-tools ADR-003（双 ADR 协调）

PR #179 评论所提方案 A 的本仓半边：ADR-001=仓内面 canon（对照表详版/
四条理由/适配器测试面），matrix-tools ADR-003=治理面 canon（三方案拒收面/
门禁接线）；反向指针在 matrix-tools#275。实现锚点两仓实际包路径为准。
Refs oagentkit/agent#174


- 测试(contract)：中断/恢复/介入三行为契约测试——消费方半边（issue #176）

两仓各跑一半：本仓钉消费方组合行为（事件面对账/终态词表/守卫拒绝），
机制半边归 kernel#523 故障注入矩阵，分工成文在测试头注释。


## [v0.17.0] — 2026-11-28

### 新增(iface)：Agent 窄接口归属裁决 + agentrun 适配器（#174）

评审 2.3-问题一（Agent 层没有接口面）+ 阶段一（优先稳定 Agent 接口）：
- docs/adr/ADR-001：三入口**实测**对照表（参数/返回/事件/取消四列，含事实勘误
  ——contract 实测没有 Run/Step/Interrupt/Resume 四元组，它是边界接口+状态词表）
  + 归属裁决（接口放 Agent 层四条理由、拒收装配层三条、窄接口三自我约束）
  + 三适配器落点与不强迁存量
- agent/iface：纯声明零依赖——Input/Result/Event/Agent（Run(ctx, Input)
  (Result, error)）；状态词表不另立（遵循 contract，本包不定义常量）、
  事件透传原生词表不做翻译层
- agentrun/iface.go：agentrun.Agent 适配器（参数/结果/事件三映射 + 状态分类）
  + 编译期断言 var _ iface.Agent = (*Agent)(nil)——接口归 Agent 层的核心收益
- agentrun/iface_test.go：成功/失败/事件透传/SessionID 忽略/状态分类（含 wrap
  穿透），复用本包 httptest 网关替身
- api-lifecycle：iface 定级 Experimental（since v0.17.0，#256 判据）
- README/AGENTS 包面登记
跨仓后续：runtime bridge/agentiface 出 agentloop+contract 两个适配器
（agent 先发版 v0.17.0 后 bump 地板，基座先行）。
Fixes #174

### 新增(api-lifecycle)：接入定级清单（7 包，判据同源 ADR-002）

- 5fba65e

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.61.5

chore(deps): 依赖地板追到最新（github.com/oekit/pkg v0.61.5）。


## [v0.16.0] — 2026-11-26

### 新增：承接 kernel 回合守卫（roundguard）

* feat: 承接 goagent-kernel 回合守卫——roundguard 上抛 agent
自 goagent-kernel 平移（归属评测 2026-11-26，kernel#504 同 wave）：roundguard
判据对象是「单 agent 模型侧循环」的结局分类/次数预算/无进展检测——循环本体
已收敛、差异在循环周边，与多智能体编排无关，按概念域分派归 agent（与
agentrun 的迭代语义同层）。
- 导出面与判据逐字未变（零 kernel 内部依赖，仅 oekit/pkg/errors）；
- 设计 spec（2026-11-21-roundguard-agent-loop-design.md）随包迁入
  docs/superpowers/specs/——变异矩阵与 spec 指纹测试锚定该文件防漂移；
- 测试 import 路径改指本仓；生命周期注释改为 org 通行约定。
* fix: go.mod 回退 go 指令漂移——tidy 与 CI（GOTOOLCHAIN=local）对齐

### 修复：批报 5 单(#144-#148)——装配期预算闸、NaN 门槛、双语否定、多位序数与错误计量

- agentrun(#144): Config.Validate 消费 MinIterationsForToolRound——配了工具时拒绝
  MaxIterations < 2；未配工具的纯问答路径保留 MaxIterations=1
- agentrun(#148): FinalMissingError.Iterations 报实际模型调用数（h.modelCalls），
  不再报配置预算
- router(#145): 决策面 decMinCF 与 globalGate 均对 NaN 置信度显式拒绝，且与
  门槛是否为 0 无关
- clarify(#146): negWords 补英文否定词（not/no/never/dont/...），二元题英文
  否定翻转生效
- clarify(#147): 序数解析支持多位阿拉伯数字与汉字十位合成（第10个/第十一个/
  第二十三个）
每单带回归测试；go build / go test -race / go vet / gofmt / golangci-lint 全绿。

- 构建：依赖地板追平——textx → v0.14.0

* docs(changelog): 预写 v0.16.0 待发版段
由 release.py prewrite 生成。
本提交**只**改 CHANGELOG.md——混入别的文件会被 squash 合成一个提交，
生成器按「实际改了哪些文件」剔除零信息量提交的判据就会失效。
* build: 依赖地板追平——textx → v0.14.0

- 构建：依赖地板对齐——pkg → v0.61.4
- 构建：依赖地板对齐——pkg → v0.61.3
- 构建：依赖地板对齐——pkg → v0.61.2

* build: 解决 go.mod 地板冲突（rebase 时同 module 两行版本取高者）
* build: 解决 go.sum 冲突（rebase 时同 module 两版本取高者）

- 构建：依赖地板对齐——pkg v0.60.0 → v0.61.1

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.13.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.12.0` | `v0.13.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.60.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.59.0` | `v0.60.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.59.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.58.2` | `v0.59.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.58.2

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.58.0` | `v0.58.2` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.58.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.57.1` | `v0.58.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.57.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.56.0` | `v0.57.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.40.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.39.2` | `v0.40.0` |
| `github.com/oekit/logx` | `v0.12.0` | `v0.12.1` |
| `github.com/oekit/pkg` | `v0.55.1` | `v0.56.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.39.2

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.39.1` | `v0.39.2` |
| `github.com/oekit/pkg` | `v0.55.0` | `v0.55.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.39.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.38.1` | `v0.39.1` |
| `github.com/oekit/logx` | `v0.11.0` | `v0.12.0` |
| `github.com/oekit/pkg` | `v0.52.0` | `v0.55.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.27.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.26.1` | `v0.27.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.26.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.26.0` | `v0.26.1` |
| `github.com/oekit/concurrency` | `v0.38.0` | `v0.38.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.52.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.51.0` | `v0.52.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.26.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.25.0` | `v0.26.0` |
| `github.com/oekit/concurrency` | `v0.37.0` | `v0.38.0` |
| `github.com/oekit/pkg` | `v0.50.0` | `v0.51.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.25.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.24.0` | `v0.25.0` |
| `github.com/oekit/concurrency` | `v0.36.1` | `v0.37.0` |
| `github.com/oekit/pkg` | `v0.48.0` | `v0.50.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.24.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.22.0` | `v0.24.0` |
| `github.com/oagentkit/textx` | `v0.11.0` | `v0.12.0` |
| `github.com/oekit/concurrency` | `v0.36.0` | `v0.36.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.36.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.35.1` | `v0.36.0` |
| `github.com/oekit/logx` | `v0.10.0` | `v0.11.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.22.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.12` | `v0.22.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


- CI：tag push 也触发门禁（与 oekit 侧同口径）

各仓 CI 薄调用层此前只监听 main push / PR / manual ⇒ 打 tag 不触发 CI：
tag 那一刻没有独立证据（tag 受保护、不可重打，而「tag 后才暴露的错」一个都跑不到）。
本 PR 只加一行：on.push 下加 tags: ['v*']，让 tag 推送也跑共享 workflow
（Lint / Test / CHANGELOG coverage / Receipts / 矩阵登记检查），
与 oekit 侧的薄调用层同口径。
关联：oagentkit/.github 的 tag 面接线。


- 文档(AGENTS)：错误协议宣告对齐实际（stdlib 同型 sentinel；BizError 限 HTTP 宿主，本 org 库层不用）

## [v0.15.0] — 2026-11-13

### 修复(reflection)：Round.Critique 带上 Critic 原始 JSON——Raw 在解码时截获留痕（#131）

- 49f1105

### 修复(router)：MinConfidence/DecisionMinConfidence 值域构造期校验——负值/超 1/NaN fail-fast（#130）

- d7eff95

### 修复(clarify)：否定词表补多字形态——「不是/不同意/不可以 + 选项词」不再被 Contains 误命中（#129）

- 4bf9aa8

### 重构：删 router.OnNegationHit 死写入口——注册一律走 SetOnNegationHit（BREAKING）

`router.OnNegationHit`（否定守门命中钩子的导出 var，agent#168 引入的
「初始化缺省镜像」）已删除：init 时快照读该 var 的逻辑（init /
snapshotNegationHook）一并清理。运行时取值一直读 SetOnNegationHit
维护的原子快照——对本 var 赋值自 agent#168 起就是死写，保留只为了
编译兼容存量调用方与门面别名。
## BREAKING：下游要做什么
| 已删除 | 迁移到 | 迁移示例 |
|---|---|---|
| `router.OnNegationHit = fn`（死写） | `router.SetOnNegationHit(fn)` | `router.SetOnNegationHit(fn)`——原子替换、热路径无锁读；传 nil 注销 |
| `router.OnNegationHit`（读） | 无直接等价物（它本就不反映生效钩子） | 观测语义用 SetOnNegationHit 注册的回调本身表达 |
本地门禁：go build / go vet / go test ./... 全绿；go mod tidy -diff 无漂移。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.47.1 → v0.48.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.47.1` | `v0.48.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
pkg v0.48.0（2026-11-13 上线）带跨 org Errorf 迁移，本仓跟进地板为 guardx#170
同批迁移铺路。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。

- 杂务(deps)：依赖地板追到最新——concurrency v0.35.1 / pkg v0.47.1

## [v0.14.11] — 2026-11-13

### 修复(reflection)：Stalled 路径把重复稿记进 Rounds——Text 恒等于末条 Draft，留痕与交付不再脱节（#127）

- d67e84c

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.12

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.11` | `v0.21.12` |
| `github.com/oekit/concurrency` | `v0.34.0` | `v0.35.0` |
| `github.com/oekit/pkg` | `v0.46.0` | `v0.47.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.12

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.11` | `v0.21.12` |
| `github.com/oekit/concurrency` | `v0.34.0` | `v0.34.1` |
| `github.com/oekit/pkg` | `v0.46.0` | `v0.47.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.11

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.10` | `v0.21.11` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.46.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.45.0` | `v0.46.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——oekit 基座 wave（concurrency v0.34.0 等）

chore(deps): 依赖地板追到最新——github.com/oekit/concurrency v0.34.0
| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.33.0` | `v0.34.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.11.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.10.9` | `v0.11.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.10

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.9` | `v0.21.10` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


- CI：go-version 1.24 → 1.26——go 指令已被依赖地板顶至 1.26.0（oekit/pkg v0.45.0 要求），薄调用层同步

## [v0.14.10] — 2026-11-11

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.10.9

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.10.8` | `v0.10.9` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


## [v0.14.9] — 2026-11-11

### 修复(router,clarify)：三单清零——决策面全局闸、序数双层后缀、Contains 最长匹配（#107 #108 #109）

- #107 决策面采纳前补全局闸（路由表合法性 + 全局 MinConfidence，收口
  globalGate 单源供 LLM/决策两面共用）——「门槛自守」承诺对两个判定面
  同时成立，非法路由/低置信结果不再绕过 LLM 面要过的同一闸门直达分发面；
  NaN 置信度在闸内拦截（clamp01 不拦 NaN：NaN < 阈值恒假）
- #108 OrdinalIndex 前缀/后缀剥离循环至不动点（trimPrefixLoop/
  trimSuffixLoop）——「第一个。」「第1个、」双层后缀整类解析失败后用户
  明确选择被当换话题丢弃的形态修掉；普通句子不误伤语义保持
- #109 ResolveAnswer Contains 轮收集全部命中取最长——泛词在前（本包推荐
  声明序）时短选项截胡带前缀回答的形态修掉（精确轮修掉的截胡在宽松轮
  复发）；否定判定与二元翻转照旧对最终候选做
测试按 issue 号命名新增 3 条回归用例；全仓 go test ./... 全绿。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.44.0

* test(agentrun): Retry-After 用例对齐 pkg#363 语义——传输层透传、采信归 SelectRetryDelay
pkg v0.44.0（#363）撤销 v0.42 的传输层弃置（#343）：超上限建议原样进 sink，
SelectRetryDelay 判定超钳制 → 门控不重跑（calls=1，原用例恢复）。地板锁
pkg v0.44+，语义由地板保证。
---------
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——llm v0.21.9 / textx v0.10.8（2026-11-11 列车收官）

Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.10.7

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.10.6` | `v0.10.7` |
| `github.com/oekit/concurrency` | `v0.31.1` | `v0.31.2` |
| `github.com/oekit/logx` | `v0.9.0` | `v0.9.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


- chore(deps)+test: llm v0.21.9 / textx v0.10.8 地板 + oekit 三件套 + Retry-After 用例对齐 pkg#343

- go 指令保持 1.24.0（CI GOTOOLCHAIN=local + go 1.24）：x/sys 显式钉 v0.29.0，
  防 v0.47（声明 go 1.25）把指令抬过 CI 能跑的范围
- agentrun 门控测试对齐 oekit/pkg v0.42.0 的 parseRetryAfter 语义（pkg#343）：
  >5min 建议传输层弃置、不再进 sink，「建议超钳制不重跑」用例前提不可达；
  改写为钉新栈语义（建议弃置 → WithRetry 回喂重跑一次仍如实上抛），Run 侧
  门控（agent#91）保留为纵深防御
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>


## [v0.14.8] — 2026-11-10

### 修复(router)：否定钩子原子快照——热路径无锁读（agentkit#168 上游收口）

fix(test): 并发 swap 用例的 hits 通道容量对齐读者数（4）——不足则 close(stop) 后 chan send 死锁（CI 10min 超时实证）

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.8

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.7` | `v0.21.8` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.7

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.6` | `v0.21.7` |
| `github.com/oekit/concurrency` | `v0.31.0` | `v0.31.1` |
| `github.com/oekit/logx` | `v0.8.12` | `v0.9.0` |
| `github.com/oekit/pkg` | `v0.40.0` | `v0.41.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。


## [v0.14.7] — 2026-11-09

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.6

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.5` | `v0.21.6` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.10.6

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.10.5` | `v0.10.6` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>


## [v0.14.6] — 2026-11-09

### 修复：agent 第三轮 issue 清零（#88 #89 #90 #91）

* fix(agentrun): ErrIterationBudgetExhausted 改成因分类判据——末轮工具失败不再误标为预算耗尽（#88）
* fix(dispatch): NewGuard 对 maxDepth<=0 构造期 panic——深度漏配装配期暴露而非运行期静默全拒（#89）
* fix(agentrun): IsMutatingTool 分段覆盖规范名形态（server.工具名），豁免集跨形态互认（#90）
* fix(agentrun): WithRetry 仅限流失败采信 Retry-After——陈旧建议不得吞掉非限流失败的重试（#91）

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.40.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.39.0` | `v0.40.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.10.5

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.10.4` | `v0.10.5` |
| `github.com/oekit/concurrency` | `v0.30.1` | `v0.31.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.5

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.4` | `v0.21.5` |
| `github.com/oagentkit/textx` | `v0.10.3` | `v0.10.4` |
| `github.com/oekit/concurrency` | `v0.29.0` | `v0.30.1` |
| `github.com/oekit/logx` | `v0.8.11` | `v0.8.12` |
| `github.com/oekit/pkg` | `v0.38.0` | `v0.39.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>


## [v0.14.5] — 2026-11-08

- 与 v0.14.4 相比无代码差异（版本号/打包变更）

## [v0.14.4] — 2026-11-08

### 修复(agentrun)：streamDeltas 全部退出路径 exactly-once Close 流（#77）

eino 契约（schema/stream.go）：reader 必须恰好 Close 一次——无论循环正常
结束还是 break/return 提前退出；且 Close 不幂等（裸 Pipe 流 double-close
会 panic）。streamDeltas 此前只有 Recv 错误路径关流，干净 EOF break、零
分片与 concat 错误 return 三条路径全漏——与 llm#80 同缺陷形态（llm
v0.21.0 发版注记点名移交本仓）。ADK 事件流是 Copy 扇出的子副本：子流不
Close 则父流 closedNum 永不收口，上游生产者 goroutine 挂死在 Send 上；
每个流式轮次还滞留一个未关副本。
修法：defer + sync.Once——EOF/错误/取消/panic 全部退出路径恰好关一次，
once 兜住 Close 不幂等（Recv 错误路径的手动关流移除，统一由 once 收口），
defer 兜住 panic 路径。
失败测试先行（Copy(2) 扇出桩，llm#80 同款探针——已关子流再 Recv 报
ErrRecvAfterClosed，未关子流恒可重复 Recv 出缓存 io.EOF）：
TestStreamDeltasClosesOnEveryExitPath 钉住四条退出路径
① 干净 EOF（正常完成）② 零分片（agent#46 形态）
③ Recv 错误（回归不退化）  ④ concat 错误（分片角色不一致）。
close #77

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.4

llm v0.21.4（WithRateLimitRetry 模型级 429 退避装饰，llm#100）落地，地板同步追平。
兼容性实测：go build / go vet / go test -race -count=1 ./... 全绿，go mod tidy -diff 无漂移。


## [v0.14.3] — 2026-11-08

- 杂务(deps)：依赖地板追到最新——github.com/oekit/logx v0.8.10

logx v0.8.10 落地，发版时刻地板时效门禁要求追平（matrix-tools#188 发版链）。
兼容性实测：go build / go vet / go test -race -count=1 ./... 全绿，go mod tidy -diff 无漂移。

- 杂务(deps)：依赖地板追到最新——concurrency v0.28.4 / logx v0.8.9 / pkg v0.37.4 + 矩阵新 tag（按本仓依赖取齐）

发版时刻地板时效门禁（verify_tag_floor --ref HEAD）要求追平（matrix-tools#188 发版链）。
兼容性实测：go build / go vet / go test -race -count=1 ./... 全绿，go mod tidy -diff 无漂移。


## [v0.14.2] — 2026-11-08

- 杂务(deps)：依赖地板追平——基座 v0.28.3/v0.37.3/v0.8.8（oekit BOM v0.2.7 对齐轮）
- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.21.0` | `v0.21.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(build)：补统一 Makefile——本地 ci 门禁与共享 CI 同口径（agentkit#138）

Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>


## [v0.14.1] — 2026-11-07

### 修复(clarify)：选项匹配精确优先+否定前缀防护——「不是」不再命中「是」（#69）

Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.21.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.20.0` | `v0.21.0` |
| `github.com/oekit/concurrency` | `v0.27.0` | `v0.28.0` |
| `github.com/oekit/logx` | `v0.8.4` | `v0.8.6` |
| `github.com/oekit/pkg` | `v0.35.2` | `v0.37.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>


## [v0.14.0] — 2026-11-07

### 修复(agentrun)：钉死 MaxIterations 计的是模型调用次数，并让「预算耗尽」可判定（#60）

## 根因
`Config.MaxIterations` 的注释写「ReAct 循环轮数上限」，实现原样转发给 eino
`adk.ChatModelAgentConfig.MaxIterations`——而 eino 的语义是 **ChatModel
generation cycles**：每次模型调用计一次，**含产出终稿的那一次**。
于是按「循环轮数」直觉填 1 的配置：纯问答能跑通（1 次调用即终稿），但只要模型
决定调工具，工具轮之后那次出终稿的调用就会被 eino 拒（`exceeds max iterations`），
整轮失败——而最终错误文案「agent 未产出最终文本（iterations=1）」看着像模型失语，
实际是**预算配小了**。这不是转发的 off-by-one（转发是忠实的），是契约语义错位。
## 修法
三处各自钉一个面：
1. **文档钉语义**：包注释、`DefaultMaxIterations`、`Config.MaxIterations` 一律
   写明「模型调用次数（含终稿轮），不是工具轮数」；
2. **算术下界成常量**：新增 `MinIterationsForToolRound = 2`——1 次调用产出
   tool_calls、1 次出终稿，这是下界不是经验值，装配期可据此告警；
3. **预算耗尽可判定**：新增哨兵 `ErrIterationBudgetExhausted` +
   `iterationBudgetError` 包装（`Error()`/`Unwrap()` **逐字透传**原错误，只额外
   让 `errors.Is` 成立——既有按文案判断的消费方零感知）。
判据取**确定性计数**而非文案匹配：`reactHandler` 数 assistant 消息数（一轮生成
一条 = 一次模型调用），`modelCalls >= budget` 即耗尽。匹配 eino 的
`exceeds max iterations` 文案不行——那是上游实现细节，改一个字判据就静默失效。
顺带把 `cfg.maxIterations()` 在 `run` 内只算一次（`budget`）：喂给 eino 的与
耗尽判据用的必须是同一个数，否则会出现「日志说 12、实际 10」的自相矛盾。
## 反向验证（两条，均实测红）
| 注入 | 报错 |
|---|---|
| 去掉 `if h.modelCalls >= budget` 标记 | `应判定为预算耗尽（ErrIterationBudgetExhausted）` |
| 无条件标成预算耗尽 | `上游故障不是预算耗尽——误判会让调用方去调大 MaxIterations 而不是重试/换端点` |
## 用例（`agentrun/maxiterations_semantics_test.go`）
- `TestMaxIterationsCountsModelCallsNotToolRounds`：**成对**断言——同一脚本
  [工具轮, 终稿] 在预算 1 下报 `ErrIterationBudgetExhausted`、在预算
  `MinIterationsForToolRound`(=2) 下成功返回终稿。只断言「预算 1 失败」证明不了
  语义（任何 bug 都能让它失败）；
- `TestModelFailureIsNotBudgetExhaustion`：负对照——上游 500 不得被判成预算耗尽，
  否则调用方会去调大预算而不是重试/换端点；
- `TestBudgetExhaustedRequiresZeroToolRounds`：纯问答预算 1 仍成功——「够不够」
  取决于是否需要工具轮，不是数字本身。
`mockResponse` 顺带加 `status` 字段（非 0 时回该 HTTP 状态码）以表达「上游故障」
形态；`Error()` 文案兼容钉仍在既有 `TestRunWithRetrySalvageOnIterationsExhausted`
里逐字校验。

### 修复(agentrun)：非信封纯文本终稿不再判死——空终稿改报「未产出终稿」（#58）

`unwrapRespond` 的文档说「非该形态原样返回」，但调用方写的是
```go
answer := unwrapRespond(lastAssistant)
if answer == "" || answer == lastAssistant {
    return nil, fmt.Errorf("... respond 信封异常（%q）", ...)
}
```
即**任何**没解析成 `{"response":...}` 的终稿都整轮失败。而 `sawRespond` 此时
已为真（BreakLoopAction 已触发、任务确实完成），于是把已经跑完的全部结果丢掉、
只上抛一句「信封异常」。
`respond` 是**期望**的收尾方式，不是唯一方式：模型直接给纯文本答复是常见形态。
现在非信封形态按合法纯文本终稿返回。
「空」是另一回事——真的没有答案，当然要报；但旧实现报不出，因为
- 纯空白终稿（`"   "`）会被当成非空答案**静默返回一串空白**；
- `{"response":""}` 压根不解包（旧 `unwrapRespond` 要求 `probe.Response != ""`），
  于是把 `{"response":""}` 这段 **JSON 原文**当终稿交出去。
故本次一并把解包判据从「载荷非空」改成「信封键存在」：键存在即解包，空/空白/
`null` 载荷一律解包成空串，再由同一条 `strings.TrimSpace(answer) == ""` 判定
报「未产出终稿（max_steps=%d，最终答复为空）」。
错误文案也要换：旧那句「信封异常」会把人引向序列化/协议层，而真实情况是模型
没给答案——两句话指向完全不同的排查方向。
## 行为变更
`unwrapRespond({"response":""})` 由「原样返回」变为「返回空串」。既有用例
`TestUnwrapRespond` 里 `{"response":""}` 原本被钉在「不应改动」那组，本次移到
「应解包为空」那组——**改的是不变量本身**（信封键存在即解包），不是凑绿；
`{"response":null}` 同理（`encoding/json` 把 null 解进 string 是 no-op，故与
空串统一）。非信封形态（`纯文本`、`{"other":1}`、`""`、畸形 JSON）仍逐字原样
返回，未变。
## 反向验证
两处改动各自单独回退，都红：
1. 判定退回 `answer == "" || answer == lastAssistant`（解包修复保留）——
   ```
   TestPlanAndExecutePlainTextFinal: 纯文本终稿应视为合法，不得整轮失败:
       agentrun: plan-execute respond 信封异常（"最终答复：纯文本，未套信封"）
   TestPlanAndExecuteBlankFinalIsReportedAsMissing/{"response":""}:
       应报「未产出终稿」，实得: respond 信封异常（"{\"response\":\"\"}"）
   TestPlanAndExecuteBlankFinalIsReportedAsMissing/{"response":"___"}:
       空白终稿应报错，实得 Text="   "
   TestPlanAndExecuteWhitespaceOnlyContentIsNotAnAnswer:
       应报「未产出终稿」，实得: respond 信封异常（"   "）
   ```
   第一条与 issue 描述的失效形态逐字一致；第三条正是「静默返回空白」。
2. 解包退回「载荷非空才解包」（判定修复保留）——
   ```
   TestPlanAndExecuteBlankFinalIsReportedAsMissing/{"response":""}:
       空白终稿应报错，实得 Text="{\"response\":\"\"}"
   TestUnwrapRespond: "{\"response\":\"\"}" 应解包为空/空白，得到 "{\"response\":\"\"}"
   ```
   即 JSON 原文被当成终稿交出去。两条都红过才恢复。
## 用例
新增 `agentrun/planexecute_plaintext_test.go` 四条：
- `TestPlanAndExecutePlainTextFinal`：非信封终稿原样返回（issue 的主诉）。
- `TestPlanAndExecuteBlankFinalIsReportedAsMissing`：三个子用例覆盖
  全空 / 纯空白 / 换行制表符三种「空」，且断言**不得**再出现「信封异常」。
- `TestPlanAndExecuteWhitespaceOnlyContentIsNotAnAnswer`：非信封形态的纯空白
  内容同样不算答案（成对：非空纯文本仍合法，见第一条）。
- `TestPlanAndExecuteEnvelopeStillUnwrapped`：回归——正常信封仍解包。
`go vet` + `go test -race -count=1 ./...` 全绿。

### 修复(agentrun)：补 MutatingVerbs 的对外投递/写入/凭据动词——漏判即副作用重复执行（#56）

动词表缺 `send/post/publish/put/patch/transfer/grant/rotate/dispatch/emit`，
`send_email`、`publish_report`、`put_object`、`transfer_funds`、`rotate_keys`
这些工具的分段全不命中 ⇒ `IsMutatingTool` 判「非变更类」⇒ 首轮失败后重试守卫
**放行整体重跑** ⇒ 邮件重发 / 报告重发 / 资金重复转账。
这是**方向不对称**的缺陷：文档自认「漏判/误判都是必然的」，但
- 漏判 ⇒ 放行重跑 ⇒ 副作用重复执行（不可撤回）；
- 误判 ⇒ 放弃一次合法重试（代价小，且可经 `NonMutatingTools` /
  `MutabilityClassifier` 显式校正回来）。
所以词表侧的取舍必须是**宁可多收**。按此补三类：
- 对外投递/发布：`send` `post` `publish` `emit` `dispatch`
- 写入/覆写：`put` `patch` `upload`（REST 动词与对象存储命名法）
- 权限与凭据：`grant` `revoke` `transfer` `rotate`（改的都是「谁能做什么」）
已知的误判倾向写进注释：`post_process` / `get_commit` 这类「动词恰好撞上写动词
的读操作」会命中——属误判方向，按上面的取舍接受。
## 反向验证
只撤回这三行新增动词（其余不动）：
```
IsMutatingTool("send_email") = false，漏判会放行整体重跑 → send_email 重复执行
IsMutatingTool("publish_report") = false …
IsMutatingTool("transfer_funds") = false …
（11 条全红）
```
## 用例取舍
三个钉 + 两条端到端：
- `TestMutatingVerbsCoverOutboundSideEffects`：issue 点名的 15 个工具名逐个断言。
- `TestMutatingVerbsStillAvoidSubstringFalsePositives`：**这是本次最容易犯的错**
  —— 补 `send/post/put` 时顺手把分段匹配改成 `strings.Contains`，`use_skill`
  （含 kill）、`get_running_config`（含 run）、`list_posts`（含 post）、
  `get_input_schema`（含 put）会全部重新误判，而那正是 agent#45 花两轮生产
  实弹换来的修正。用例把它们逐条钉住。
- `TestMutatingVerbsAreLowercase`：`IsMutatingTool` 先 `ToLower` 再查表，
  表里混入大写项即**永不命中**（静默失效，看起来「加了」其实没加）。
- `TestRunWithRetrySkipsAfterOutboundVerb`：端到端——`send_email` 工具 + 首轮
  空答复，断言错误里点名 `send_email` 且**模型调用次数恰为 2**（出现第 3 次即
  证明守卫没拦住）。只断言「返回了错误」抓不到「错了但重试照跑」。
- `TestRunWithRetryKeepsReadOnlyToolRetryable`：**成对的反向对照**——`list_posts`
  必须仍可重试。否则把判定做坏成「一律算变更」也能让前面几条全绿，而重试能力
  整体消失。
`go vet` + `go test -race -count=1 ./agentrun/...` 绿。

### 修复(router)：槽位值截断改 rune 口径——中文槽位值不再被切成非法 UTF-8（#57）

`sanitizeSlots` 用 `len(v) > 64`（字节）判定后 `v[:64]` 切片。多字节字符被切在
中间 ⇒ 产出**非法 UTF-8**，而没有任何报错点：下游按字符串处理的环节
（JSON 编码、日志、匹配）拿到坏数据，只会表现为「奇怪的行为」。
仓内其余截断都是 rune 口径（`clarify` 的 `utf8.RuneCountInString` 判定），
此处是漏网之鱼。
## 改动
`if utf8.RuneCountInString(v) > slotValueCap { v = string([]rune(v)[:slotValueCap]) }`：
`RuneCountInString` 判定不分配，只有真的超限才付一次转换成本。
顺带在 `slotValueCap` 上写明计量口径是 rune 与理由——这个常量原来只写「长度上限」，
「长度」按字节还是按字符恰好是这次事故的缝隙。
## 既有断言也改了（这是改不变量本身，不是凑绿）
`router_test.go:193` 原来是 `len(got) != slotValueCap` —— 用字节数断言一个
**错误的口径**。它的输入正是 80 个中文，所以旧断言在旧实现下绿、
在新实现下红：这不是新代码破坏了契约，而是契约本身从「64 字节」改成
「64 个字符」。改成 `utf8.RuneCountInString` 并在注释里写明原因。
⚠️ 这是**行为变更**：64 字节 → 64 字符，多字节槽位值的实际上限随之变大
（中文从 21 字到 64 字）。发版说明需带上。
## 反向验证
逐字退回字节截断（含移除 `unicode/utf8` 导入）：
| 子用例 | 结果 |
|---|---|
| 超 rune 上限的中文（100 字） | 红 —— 结果尾部是悬挂字节 `…中\xe4`，非法 UTF-8 |
| **超字节上限但未超 rune 上限的中文（30 字）** | 红 —— 本不该被截断的值被截坏 |
| **恰好 64 rune 的中文** | 红 —— 正好在上限上的值也被切坏 |
| 超上限的 ASCII | 绿（ASCII 下两种口径等价，符合预期） |
`go vet` + `go test -race -count=1 ./...`（agent 全仓六包）绿。

### 修复(router)：空关键词不再命中一切，也不再让扫描原地挂死（#59）

根因：hitScan 的唯一前进量是 `start = pos + len(kw)`，而 kw=="" 时
`strings.Index(s,"")` 恒返回 0、前进量恒 0。于是同一条空词分出两种**静默**失效：
- 恒真族：boundary=false 的路径首轮就 `return true` ⇒ 词表里一个空项让这条意图
  吞掉全部输入（KeywordHit / KeywordHitExcept）；
- 挂死族：boundary=true 的变体（KeywordHitBoundary / KeywordHitBoundaryExcept）
  与被作废后「继续找下一处」的 KeywordPostNegated 都不 return，循环原地踏步
  ⇒ goroutine 永久占用 CPU 且永不返回。没有报错、没有日志，只有热路径 hang。
为什么在原语层守门而不是「加个校验」：router 的关键词是**包级纯函数**，词表由
消费方自己持有（router.New 校验的是路由名/槽位名），本包没有「词表」这个对象，
构造期无处可校验。故契约写进 keyword.go 文件头并在五个入口落守卫：
**空关键词不构成命中**（四个命中入口 + KeywordPostNegated 一律 false）。
理由不是「空串是任意串的子串」这条数学事实，而是词表语义：词表是数据面
（消费方从配置/yaml 加载），空串是装配错误，让它命中一切等于把整张词表退化成
恒真判定。判定从严——宁可某条意图不被词表兜底（还有 LLM 分类面兜），
不把一切都归给它。
顺带（同一类装配错误）：maskedAt 遇到空 mask 现在显式 `continue`。空区间容不下
任何非空命中，所以「跳过」与「放行」在**非空命中下结论相同**，但语义上必须写清
——把空 mask 当成「包含一切」会让整张排除表恒返回 false（已用成对用例钉住
「空 mask 不排除 / 非空 mask 照常排除」）。此处是语义澄清，不是行为修复。
反向验证（三处，各自只拆自家守卫）：
- 去掉 hitScan 的空词守门 ⇒ 恒真族三条打印「空关键词不得命中」，
  挂死族两条由看门狗打印「空关键词使扫描原地踏步（永不返回）」
- 去掉 KeywordPostNegated 的空词守门 ⇒ 该子用例 2.00s 后由看门狗判红
- 把空 mask 改成 `return true`（当作包含一切）⇒ 空 mask 用例红
用例设计说明：挂死族不直接写在测试体里，而是走 2s 看门狗 + t.Fatalf——
否则旧代码下整包要等 10 分钟 go test 超时，报错说不清是哪条入口。

- 杂务(deps)：依赖地板追到最新——textx v0.10.0 / concurrency v0.27.0 / logx v0.8.4 / pkg v0.35.2

## [v0.13.0] — 2026-11-06

### 修复(agentrun)：流式零分片成因区分——断流上抛重试，真空答复保持原形态（#46）

零分片此前直接 return (空消息, nil)——传输/网关断流（连接开即断）与模型
真空答复两类成因被合并成同一成功形态，下游据「空内容」触发整程重试重放
工具采集，瞬断被放大成完整重放。
- 零分片（干净 EOF 即断）显式报错「传输/网关侧断流」——走生成重试
- 有分片但内容空（真空答复）保持空消息成功——仍走既有「空答复」判定面
  （错误文案区分空答复/没答复的注释语义不变）
TestStreamDeltasZeroChunkCause：零分片报错含成因 + 空内容分片保持成功形态。
全仓 -race 绿。
关联 oagentkit/agent#46
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

### 修复(agentrun,router,clarify)：观察钩子 recover 兑现 + mutability 显式通道 + 词表严格解码（#42 #43 #44 #45）

agent#42/#44——「钩子 panic 不影响主链」注释与实现对齐：
- router.observeDecision 补 recover（此前裸调，宿主指标回调 panic 沿
  Classify/Run 击穿调用方 goroutine；恢复即静默终结该次观察——主链不受
  牵连是优先级）
- agentrun.WithOnEvent doc 消歧：明确「回调 panic 会击穿调用方 goroutine，
  本包不代为 recover，消费方自行 recover」——此前「消费失败不影响事件面
  完整性」的措辞给了错误的安全暗示
agent#43——clarify 词表 typo 静默降级两道修复：
- LoadVocab 改 yaml KnownFields 严格解码：terms: 误写 items:/term: 不再
  静默忽略（加载「成功」但注入段缺术语的慢性降级），拼错键解析层即报错
- 新增 ValidateTermsStrict（opt-in）：非 vague 条目 Terms 为空的结构层
  兜底。不并入 Validate——词条只做路由、无术语展示是合法形态（既有测试
  钉住的语义），需要注入完备性的宿主装配期显式调用
agent#45——变更性判定显式通道：Config.MutabilityClassifier 非 nil 时整体
接管 IsMutatingTool 启发式与 NonMutatingTools 豁免集（判定单源）——
run_readonly_commands 命中 run 段的误判（bianque 两轮生产实弹）不再要求
每个下游维护豁免集；名字拿不准的域外工具走显式声明而非重猜（mcpkit
ReadOnly 注解经此喂数据单源）。
测试：TestObserveDecisionPanicContained / TestLoadVocabStrictKeys（拼错键
报错+合法通过+严格检查两态）/ TestMutabilityClassifierOverrides（误判
基线复现+接管+豁免集不参与）。全仓 -race 绿。
关联 oagentkit/agent#42 oagentkit/agent#43 oagentkit/agent#44 oagentkit/agent#45
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.35.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.34.1` | `v0.35.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.20.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.19.0` | `v0.20.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.9.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.8.0` | `v0.9.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.25.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.24.0` | `v0.25.1` |
| `github.com/oekit/logx` | `v0.8.2` | `v0.8.3` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/textx v0.8.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/textx` | `v0.7.2` | `v0.8.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oekit/pkg v0.34.1

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/pkg` | `v0.34.0` | `v0.34.1` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>

- 杂务(deps)：依赖地板追到最新——github.com/oagentkit/llm v0.19.0

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oagentkit/llm` | `v0.18.1` | `v0.19.0` |
| `github.com/oagentkit/textx` | `v0.7.1` | `v0.7.2` |
| `github.com/oekit/concurrency` | `v0.23.2` | `v0.24.0` |
| `github.com/oekit/logx` | `v0.8.0` | `v0.8.2` |
| `github.com/oekit/pkg` | `v0.31.0` | `v0.34.0` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。
Co-authored-by: Murphy-Yi <zhangyi@Murphy-YideMac-Mini.local>


## [v0.12.0] — 2026-10-30

### 新增(agentrun)：暴露 ToolsNodeConfig.ToolAliases / UnknownToolsHandler

## 问题
模型调用工具时若用**裸名**（`run_readonly_commands`），而工具在 ToolsNode 索引里的键是
**带 server 前缀的暴露名**（`ask-ops.run_readonly_commands`），eino 直接报：
```
[NodeRunError] tool run_readonly_commands not found in toolsNode indexes
```
该步骤**整步失败**（agentrun 事件错误向上抛、链路降级）；变更类工具已执行时
连整步重试都会被跳过 ⇒ 一条链少一环结论。
（issue agent#36；实测 2026-10-30 扁鹊生产实弹 215。）
## 根因
`agentrun/agentrun.go` 与 `agentrun/planexecute.go` 两处 ToolsNode 硬编码：
```go
ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools},
```
⇒ 下游无法注入 eino 已有的两个正解。
## 方案
在 `Config` 与 `PlanExecuteConfig` 上**同时**暴露两个能力（两者互补，不是二选一）：
```go
// ToolAliases 工具名别名表（可选）：键=规范名（tool.Info().Name，MCP 场景为 server.工具名）
ToolAliases map[string]compose.ToolAliasConfig
// UnknownToolsHandler 幻觉工具兜底（可选）：签名与 eino 一致
UnknownToolsHandler func(ctx context.Context, name, input string) (string, error)
```
- **ToolAliases** 解决**已知**的写法差异 ⇒ 两种写法都命中，模型不必自我纠正（首选）；
- **UnknownToolsHandler** 解决**未知**的幻觉 ⇒ 模型编了个工具名时拿到可解释观察而非整步失败。
两处都接到 `compose.ToolsNodeConfig`：`agentrun.go` 的 ReAct 路径与 `planexecute.go` 的
Executor 路径——后者有独立的 `Tools` 字段与独立的构造点，只改一处会漏。
### 为什么本仓不自动推导裸名别名
本仓是**编排层**，不拥有 `server.工具名` 的命名约定——那是 mcpkit 的契约
（`mcp/catalog.go`：`info.Name` = 暴露名、`wireName` = 真实调用名）。
本仓拿不到「哪个前缀是 server 名」的知识 ⇒ 自动推导会变成猜。
故本仓的职责是**暴露能力**，由知道 server 命名的下游显式注册。
### 一处与 issue 原文的更正
issue 里方案 B 的签名写作
`func(ctx context.Context, toolName string, args map[string]any) (string, error)`，
而 eino v0.9.21 的真实签名是
`func(ctx context.Context, name, input string) (string, error)`
—— `name` 与 `input` **都是 string**（input 是参数原文 JSON，不是 map）。
按 issue 原文的签名实现会编译不过。此处按 eino 真实签名暴露。
## 兼容性
纯增量：默认 nil ⇒ 行为与现在完全一致
（eino 侧 `aliasConfigs == nil` 时跳过；`unknownToolHandler == nil` 时直接报错）。
⚠️ 装配期需注意：别名若与**另一个工具的规范名或已注册别名**冲突，
eino 的 `applyAliasConfigs` 会让整个 ToolsNode 构造失败
⇒ 同名裸名来自两个 server 时只能择一，或改用 `UnknownToolsHandler` 兜底。
## 验证
- `go build ./...` / `go vet ./...` / `gofmt -l` / `go mod tidy -diff` 全绿
- `go test ./...` 全绿；`go test -race ./...` 全绿
- 新增 5 个用例：
  - `TestRunToolAliasesResolveBareName` —— 模型发**裸名**、规范名带 `srv.` 前缀 ⇒ 别名命中、该步不失败
  - `TestRunWithoutToolAliasesUnknownToolFails` —— 未注册别名 ⇒ **保持原行为**（整步失败，钉住「nil = 零行为」）
  - `TestRunUnknownToolsHandler` —— 模型调不存在的工具 ⇒ 处理器被调 1 次、收到正确 name/input、该步不失败
  - `TestRunUnknownToolsHandlerError` —— 处理器返回 error ⇒ 该步仍失败（处理器是缝，不是吞一切的洞）
  - `TestPlanExecuteToolAliases` —— plan-execute 链路的 Executor 同样支持别名
- **变异验证**：把接线退回 `compose.ToolsNodeConfig{Tools: tools}`
  ⇒ 用例必须转红（实测报 `[NodeRunError] tool 不存在的工具 not found in toolsNode indexes`）
## 发版
本仓是发布件：本次发 **v0.12.0**（新增公共 API ⇒ minor 版本）。
按 org CONTRIBUTING 顺序：特性 PR 合入 main → 预写 CHANGELOG → 打 annotated tag。
🤖 Generated with [Claude Code](https://claude.com/claude-code)

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.23.2

| 依赖 | 现地板 | 抬到 |
|---|---|---|
| `github.com/oekit/concurrency` | `v0.23.1` | `v0.23.2` |
## 为什么
矩阵的**发版时刻地板时效**门禁（`verify_tag_floor --ref HEAD`）要求：各仓 HEAD
（= 下次发版会发出去的内容）的依赖地板，相对那一刻的依赖最新版本，不能已落后。
oekit 基座与矩阵模块都在高频发版 ⇒ 地板是**跑步机**，落后一格就会判红。
## 兼容性实测
本工具在提交前跑完 `go build` / `go vet` / `go test -race -count=1 ./...`（全绿才提交）
与 `go mod tidy -diff`（无漂移）⇒ 改动**只影响依赖版本**，零行为差异。
只改 `go.mod` / `go.sum` ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.23.1

oekit 基座又发了一版（`concurrency` v0.23.1，2026-10-29 02:19 CST）⇒ 上一轮抬到
v0.23.0 的地板已经落后 ⇒ 再抬一格。
本仓只用到 `concurrency` 的少量 API ⇒ 实测 go build / go vet / go test -race 全绿，
**零行为差异**；go 指令未被顶起。
只改 go.mod / go.sum ⇒ 不需要 CHANGELOG 条目（版本段由下次发版的 `prewrite` 生成）。

- 杂务(deps)：依赖地板追到最新——github.com/oekit/concurrency v0.23.0 github.com/oekit/logx v0.8.0 github.com/oekit/pkg v0.31.0

oekit 基座发了新版本（pkg v0.31.0 / concurrency v0.23.0 / logx v0.8.0）⇒ 本仓的
依赖地板落后 ⇒ 抬到最新，让**下一次发版**不再带出落后地板（打 tag 时刻的地板
必须是当时的最新——`verify_tag_floor` / `release.py doctor` 都在查这条）。
兼容性实测：本仓只用这些基座包的少量 API ⇒ go build / go vet / go test -race
全绿，**零行为差异**；go 指令未被顶起（本仓的 go 地板不动）。

- 杂务(deps)：依赖地板追平上游本轮新版本——github.com/oagentkit/llm@v0.18.1、github.com/oagentkit/textx@v0.7.1、github.com/oekit/concurrency@v0.22.0、github.com/oekit/pkg@v0.28.0

本仓 HEAD 的依赖地板已落后于各依赖的最新版本（`verify_tag_floor.py --org oagentkit --ref HEAD` 判红）。
本仓一旦发版，就会把落后地板发出去——而 tag 受 protect-tags ruleset 保护、打完不能重打，
只能靠后续版本补齐。
本版只抬依赖地板，不改任何行为：
- github.com/oagentkit/llm → v0.18.1
- github.com/oagentkit/textx → v0.7.1
- github.com/oekit/concurrency → v0.22.0
- github.com/oekit/pkg → v0.28.0
对应 issue matrix-tools#143。


- 文档(agent)：刷正 README 的外部依赖清单 —— 与 go.mod 实测对账

本仓 README 的「外部依赖」清单与**各仓 go.mod 的事实**对不上。
矩阵的单一数据源 `matrix-tools/modules.json` 也有同样漂移，已在
[matrix-tools#126](https://github.com/oagentkit/matrix-tools/pull/126) 同步刷正。
## 现状核实
```bash
$ grep -v indirect agent/go.mod | grep -E "^\s+[a-z].*/"
	github.com/cloudwego/eino v0.9.21
	github.com/cloudwego/eino-ext/components/model/openai v0.1.13
	github.com/oagentkit/llm v0.17.1
	github.com/oagentkit/textx v0.6.2
	gopkg.in/yaml.v3 v3.0.1
```
⇒ 第三方直接依赖是 **3 个**（eino、**eino-ext/components/model/openai**、**yaml.v3**），
本仓 README 只列了 1 个。
## 影响
`eino-ext/components/model/openai` 是重量级地板（拉 sonic 等）；漏列 ⇒ 读者低估依赖面。
## 改动
**只改清单那一行（`- `github.com/cloudwego/eino`` ⇒ 多两行 `- `github.com/cloudwego/eino-ext/components/model/openai`` 与 `- `gopkg.in/yaml.v3``）**，其余段落逐字未动。
## 验收
- [x] 清单与 `go.mod` 实测一致
- [x] 与 `matrix-tools/modules.json` 的登记一致（同期在 matrix-tools#126 刷正）
- [x] **纯 .md 改动** ⇒ 不需要 CHANGELOG 条目、不打 tag、不发版（无发版步骤）
关联 oagentkit/matrix-tools#125


## [v0.11.0] — 2026-10-23

- 杂务(deps)：依赖地板抬到 llm v0.17.1 / oekit/concurrency v0.20.2

抬 go.mod 的依赖地板，跟到本轮新版本：
- github.com/oagentkit/llm        v0.16.0 -> v0.17.1
- github.com/oekit/concurrency    v0.20.1 -> v0.20.2
本仓自身代码零改动，只改 go.mod / go.sum。
下游要做什么：**go mod tidy**——地板抬高对下游是**隐式破坏性变更**：
不跑就报 updates to go.mod needed，且报错不提真正原因。
为什么抬：本仓 tip（b91c82f，2026-10-22T22:19:17Z）的地板还钉在 llm v0.16.0 /
concurrency v0.20.1，而 llm 最新已是 v0.17.1（发布于 2026-10-23T07:58:26Z）、
基座 concurrency 最新已是 v0.20.2（发布于 2026-10-23T03:09:14Z）——**都比 tip 晚**。
矩阵的「发版时刻地板时效」门禁（verify_tag_floor.py --org oagentkit，默认 HEAD 口径）
此刻还绿，**只因 tip 的提交时刻早于这两个发布时刻**；用门禁自己的 check_ref() 复现
（同一份 go.mod、同一批 tag，只把 ref 时刻推进到现在）即刻报红：
llm 地板 v0.16.0 应为 v0.17.1、concurrency 地板 v0.20.1 应为 v0.20.2。
⇒ 下一次 push 到本仓就会把这条判据打红，而下一次打 tag 就会把落后地板发出去；
tag 受 protect-tags 保护不可重打（重打会让下游 go.sum 的 h1 对不上 ⇒ checksum mismatch）。
为什么无行为差异：llm v0.16.0 -> v0.17.1 的 diff 是**纯加法**——client.go 新增
Client.OnUsageDetailed 与 UsageRecord.CachedTokens（不碰 OnUsage 旧签名、不改 CostOf
计价口径），decision/ 与 port/ 是新包（本仓不 import）；本仓唯一 import 的 llm 根包
编译与测试在 v0.17.1 下全绿。concurrency v0.20.1 -> v0.20.2 的 diff 只动了 syncx/
（KeyedGate 的 release 幂等标记从裸 bool 改成 atomic CAS、新增 Gate.TryAcquire）
与它自己的 go.mod，而本仓只 import concurrency/async，一字未动。
门禁：go build / vet / test -race 通过，gofmt -l 空，go mod tidy -diff 空。
Closes #28


## [v0.10.6] — 2026-10-23

### 新增(router)：新增决策面 —— System One 等非自回归判定模型可先于 LLM 分类

router 此前只有一条分类执行体：LLM（自回归生成）。但「把输入路由到有限候选集」本身
不需要生成——它是非自回归判定模型（System One 协议：Jev/Laya/Kev/Clef/CLM）的主场：
一次前向 pass 答完全部问题，输出有限标签 + 概率分布 + 校准置信度，毫秒级、几乎免费。
⇒ router 有了三种执行体：词面（确定性 KeywordHit）→ 决策面（判定，毫秒级）→ LLM 面
（生成，秒级）。决策面比词面能理解语义，比 LLM 面快且便宜。
- DecisionFace 窄接口：实现方负责把候选集/槽位规格映射成判定题，并按自己的口径
  返回校准置信度；本包只管编排语义（不直连客户端实现，遵循「编排层不得直连底层
  实现」的仓纪律，且本仓不新增仓依赖边）。
- Config 新增 DecisionFace / DecisionMinConfidence / DecisionShadow /
  DecisionObserver；Decision 新增 Source（llm | decision，零值即 llm，向后兼容）。
- 编排：决策面先于 LLM 面；达门槛即采纳（省一次 LLM 分类调用），未达门槛/端点故障
  ⇒ 回落 LLM 面（fail-open：判定面是加速件，不得阻断主链）。
- 影子模式：调用决策面但只记不采（结果进 DecisionObserver，行为面零变更）——上线前
  量一致率与延迟的标准姿势。
- 自守恒：决策面给的路由名不在表内 ⇒ 拒（回落）；槽位只保留本包配置过的槽位名
  （防幻觉槽位名透传）；置信度越界钳位到 [0,1]。
取舍：决策面先行而非 LLM 先行——判定模型的输出可校准（概率分布算出的置信度），
而 LLM 的自评置信度不可靠；代价是「判定面自信但判错」时 LLM 无机会纠正 ⇒ 用影子
模式先量一致率、门槛随候选集标定来兜。门槛口径提示：判定置信度随候选集规模变化，
不可跨候选集移植。
门禁：gofmt -l（空）/ go vet / go build ./... / go test -race -count=1 ./... 全过
（router 新增 7 条用例）。

- 杂务(deps)：依赖地板跟到发版时刻的最新——oagentkit/llm v0.16.0（决策面客户端落地）/ oekit/concurrency v0.20.1 / oekit/pkg v0.22.0

## [v0.10.5] — 2026-10-22

### 修复(agentrun)：Usage 补 DurationMS —— 流式用量通道的耗时不再恒 0

agentrun.Usage 缺 duration 字段 ⇒ 消费方只能把本轮 LLM 调用耗时记成 0，
且「零耗时」与「没采到耗时」不可区分（面板上表现为「有数但全 0」，比没数据更坏）。
* Usage 新增 DurationMS int64 —— 与 llm.UsageRecord.DurationMS 同型，宿主映射闭包直接赋值
* 测量点：模型流交付 → 收流 concat 完成（生成窗口）；0 = 未采集
* 口径边界写进 godoc：不含「请求发出 → 首帧到达」的排队与首字延迟（TTFB）
测试：新增 TestRunStreamingUsageDuration —— mock 注入帧间隔（生成耗时），
断言每轮 DurationMS > 0 且 >= 注入的生成耗时；反证样本已验
（测量点改成恒 0 ⇒ 用例变红，还原 ⇒ 转绿）。
取舍：不用 eino callbacks 的 OnStart 起点 —— cfg.Model 由调用方构造、ADK 无
callbacks 注入点，llm 侧 NewUsageHandler 的起点写在模型调用的 ctx 里、在
agentrun 回填点不可见；要拿到它就得包一层模型（降级 ToolCallingChatModel
接口 + 模型调用与用量事件需 FIFO 对齐），代价大于收益。
本地：gofmt -l（空）/ go vet / go build ./... / go test -race -count=1 ./... 全过。

- 杂务(deps)：依赖地板跟到发版时刻的最新——oekit/pkg v0.21.0 / oekit/concurrency v0.20.0

打 tag 时刻的依赖地板必须是当时的最新（matrix-tools 的 verify_tag_floor 判据）。
agent 不直接 import 这两个模块（均为间接依赖），上游改动纯增量：
* oekit/pkg v0.20.0 -> v0.21.0：新增 pathx/filename.go（+243）与测试，无既有行为改动
* oekit/concurrency v0.19.0 -> v0.20.0：新增 syncx/gate.go（+49）与测试，
  既有文件仅 syncx/syncx.go 的包注释 1 行改写
⇒ 本仓行为零差异。
本地：gofmt -l（空）/ go vet / go build ./... / go test -race -count=1 ./... 全过 /
go mod tidy -diff（空）。


## [v0.10.4] — 2026-10-21

- 杂务(deps)：依赖地板跟到矩阵本轮新版本——llm v0.15.2

## 下游要做什么
**`go mod tidy`**。地板抬高对下游是**隐式破坏性变更**：不跑就报
`updates to go.mod needed`，且报错不提真正原因（**不是本仓的 API 变了**）。
本仓**自身代码零改动**——只看本仓的 diff 看不出这是一次地板抬高。
## 为什么抬
上一版 tag 打出去时，它依赖的模块的**新版已经先发出**了——
即「打 tag 那一刻地板就落后」。矩阵的「发版时刻地板时效」门禁
（`verify_tag_floor.py --org oagentkit --latest-only`）当场报红：
- github.com/oagentkit/llm@v0.15.2
门禁给的修法是「抬 go.mod 地板 → go mod tidy → 重新发 tag」。
本 PR 就是那条修法。
## 为什么无行为差异
被抬的这几个版本**自身也都是纯依赖地板追平**（各仓代码零改动，只抬
`oekit/pkg` / `oekit/concurrency` / `guardx` / `llm` 四类地板之一），
本仓用到的转发面与符号集一字未动。
## 门禁
```
go build / vet / test -race   ✅
gofmt -l .                    ✅ 空
```


## [v0.10.3] — 2026-10-21

- 杂务(deps)：依赖地板跟到矩阵本轮新版本——textx v0.6.2

## 下游要做什么
**`go mod tidy`**。地板抬高对下游是**隐式破坏性变更**：不跑就报
`updates to go.mod needed`，且报错不提真正原因（**不是本仓的 API 变了**）。
本仓**自身代码零改动**——只看本仓的 diff 看不出这是一次地板抬高。
## 为什么抬
上一版 tag 打出去时，它依赖的模块的**新版已经先发出**了——
即「打 tag 那一刻地板就落后」。矩阵的「发版时刻地板时效」门禁
（`verify_tag_floor.py --org oagentkit --latest-only`）当场报红：
- github.com/oagentkit/textx@v0.6.2
门禁给的修法是「抬 go.mod 地板 → go mod tidy → 重新发 tag」。
本 PR 就是那条修法。
## 为什么无行为差异
被抬的这几个版本**自身也都是纯依赖地板追平**（各仓代码零改动，只抬
`oekit/pkg` / `oekit/concurrency` / `guardx` / `llm` 四类地板之一），
本仓用到的转发面与符号集一字未动。
## 门禁
```
go build / vet / test -race   ✅
gofmt -l .                    ✅ 空
```


## [v0.10.2] — 2026-10-21

- 杂务(deps)：依赖地板追平上游本轮新版本——oagentkit/llm v0.15.0 oekit/concurrency v0.19.0 oekit/pkg v0.20.0

## 下游要做什么
**`go mod tidy`**。地板抬高对下游是隐式 breaking：不跑就报
`updates to go.mod needed`，且报错不提真正原因（**不是本仓的 API 变了**）。
本仓**自身代码零改动**——只看本仓的 diff 看不出这是一次地板抬高。
## 抬了哪几块、为什么无行为差异
**`github.com/oagentkit/llm` v0.14.2 → v0.15.0**
上游新增 `OpenAIProviderConfig.HTTPClient`（**可选**字段）：宿主可注入自己的
`*http.Client`，把出站守卫挂到 `Transport.DialContext` 上（写面校验拦不住
DNS rebinding，守卫必须在拨号层）。缺省 nil 时行为**逐字不变**。
**`github.com/oekit/concurrency` v0.18.0 → v0.19.0**
上游 diff 只动了 2 个包：
- `retry`：**抖动 panic 修复**——`rand.Int63n` 的契约是 n > 0，而「退避幅度为 0」
  是生产可达路径（cfg.Delay=0 / DelayHint 返回 0 / float64→int64 溢出成负数），
  旧实现在这些路径上直接 panic。改为钳到 [0, MaxInt64]。
- `syncx`：新增全局在飞闸门原语（`Gate`）+ 说明同步。
**`breaker` 与 `async` 两个包一字未动。**
**本仓实际 import 的 `oekit/concurrency` 子包：（本仓未直接 import oekit/concurrency 的任何子包）**
与上游改动相交的：**（无）**
**`github.com/oekit/pkg` v0.18.0 → v0.20.0**
上游 diff 只动了 5 个包：
- `errors`：**纯增量**——新增 `Errorf`（格式化 + `%w` 包装，nil-safe）。
  `New`/`As`/`Is`/`Unwrap`/`Wrap` 是同型透传，一字未动。
- `httpjson`：**退避溢出修复**——旧写法 `base << (attempt-1)` 在 attempt 较大时
  int64 溢出成负数，负数绕过 `MaxDelay` 封顶，`time.After(负数)` 立刻返回
  ⇒ **该轮退避彻底消失**。改为乘法 + 饱和封顶。正常 attempt 数（1..20）下
  结果**逐字相同**，差别只在溢出的病态路径。
- `urlguard`：**纯增量**——新增 `WithExactHosts`，未设置时行为与既有完全一致。
- `stringx`：**仅注释**（补 `TruncEllipsis` 的 n 语义说明）。
- `pathx`：新增包（`SanitizeRel` 等）。
**本仓实际 import 的 `oekit/pkg` 子包：（本仓未直接 import oekit/pkg 的任何子包）**
与上游改动相交的：**（无）**
## 门禁
```
go build / vet / test -race   ✅
gofmt -l .                    ✅ 空
```


- 文档(AGENTS)：补「发版顺序」小节，指向 org CONTRIBUTING 单一副本

13 个业务仓的 AGENTS.md 此前对发版顺序零覆盖（只有 textx 有个
「### 版本与发版」标题，但里面只讲 SemVer 与 module 路径），
发版顺序只写在 org 规则仓的 .github/CONTRIBUTING.md 里，单仓读者看不到。
本次只加**指针 + 本仓相关提醒**，runbook 本体保持**单一副本**
（CONTRIBUTING §发版），避免 13 份副本各自漂移。
覆盖四条：
- CHANGELOG.md 由 matrix-tools/scripts/gen_changelogs.py 从 git 历史生成，不要手改
- tag 必须落在 CHANGELOG 提交之后（下游 go get 拿到的是 tag 快照）
- 警告：无参重生成会吞掉待发版段，--next-version 是唯一能产出待发版段的开关
- 本仓相关提醒（见正文）


## [v0.10.1] — 2026-10-21

### 修复(go)：Go 地板降到 go 1.24.0，CI go-version 同步到 1.24

承接 matrix-tools#22（tier0 地板被无谓抬高）与 #34（tier1+ 排查结论）——
本仓是 tier3 编排层，但依赖链上**没有任何包要求高于 1.24 的 Go 版本**。
## 依据
- **依赖链全兼容**：llm v0.13.1 / textx v0.6.1 的 tag 快照都是 go 1.24.0
- **代码兼容 1.24**：真实 go1.24.0 工具链（`GOTOOLCHAIN=go1.24.0`）
  build + test 全绿——实跑，不是推断
- **门槛是 go 指令不是 toolchain**（编译器实证）
## toolchain 行的取舍：删掉
toolchain 不构成门槛，但 `toolchain go1.27.2` 会让 `go` 命令**自动下载**
1.27.2，与「最低支持版本是 1.24」相悖。删掉，也与基座 oekit 六个基础仓一致。
## 依赖地板同步重钉
`require` 抬到 **llm v0.13.1 / textx v0.6.1**（它们本轮刚发的、
tag 快照里才是 go 1.24.0 的新 tag）——否则 MVS 会拉到旧 tag 的 1.26 地板，
降级形同虚设。obs v0.9.2 经 `go mod tidy` 后不再是直接依赖，已移除。
## 改动
- `go.mod`：`go 1.26.0` → `go 1.24.0`；删 `toolchain go1.27.2`；
  内部 require 抬到 llm v0.13.1 / textx v0.6.1
- `.github/workflows/ci.yml`：`go-version: '1.26'` → `'1.24'`
CI 的 go-version 与 go.mod 的 go 指令**成对**——跨层通用纪律，不因本次降级而放松。
## 验证
- `GOTOOLCHAIN=go1.24.0 go build ./...` → exit 0
- `GOTOOLCHAIN=go1.24.0 go test ./...` → 全绿
- `go mod tidy` → 零差异
门禁见 oagentkit/matrix-tools#35（`scripts/verify_go_floor.py` 判据 4：
tier1+ 不得「依赖链全兼容却声明更高」）。
Closes oagentkit/matrix-tools#34

- 杂务(deps)：oagentkit/llm 依赖地板抬到 v0.14.2

llm v0.14.1 → v0.14.2 是**定价覆盖键归一化**的修复（oagentkit/llm#26 的续），
非破坏性变更，本仓无需改代码，只抬地板。
为什么必须先发这一版：agent 的 v0.10.1 待发版段里带着「Go 地板降到 1.24.0」
与「oekit 依赖地板抬到 v0.18.0」两项，但 go.mod 里 llm 还钉在 v0.14.1。
按矩阵的「打 tag 时刻地板必须是当时的最新」纪律，先补上这一处地板，
再打 v0.10.1 的 tag——否则 tag 快照会把一个已落后的地板钉死。
本地门禁：go mod tidy 无差异 / go build / go vet 通过。

- 杂务(deps)：oekit 依赖地板抬到 v0.18.0

oekit 姊妹矩阵的依赖地板对齐到最新：
- github.com/oekit/pkg        v0.17.0 → v0.18.0
- github.com/oekit/concurrency v0.17.1 → v0.18.0
- github.com/oekit/logx       已是最新 v0.7.1，不动
oekit v0.18.0 的两个发布都是**纯增量**，无破坏性变更：
- pkg：jsonrepair 补抽数组原语 ExtractArray；
- concurrency：新增 `DoValue[T]`（带返回值的重试），`Do` 改为委托给它——
  退避序列、抖动、MaxDelay 封顶、DelayHint 优先、Retryable 门控、ctx 取消
  **只有一份实现**（此前这类调用方只能自己重写一遍退避，且常丢掉 DelayHint 语义）。
依据 oagentkit/matrix-tools#44 的还债流程：依赖地板对齐到发版时刻的最新。
本仓本轮不发 tag（不在发版集内），地板在 main 上就位，下次发版自然带上。


## [v0.10.0] — 2026-10-19

- 杂务(deps)：依赖地板对齐远端最新（llm v0.11.0 / textx v0.5.0 / obs v0.7.0） (13)

matrix-tools 的 verify_dep_floors.py 首次全矩阵扫描查出的地板漂移，本仓是受影响仓之一。
本轮按 tier 拓扑顺序推进：tier0 → tier1 → tier2 依次先发，本仓最后把地板跟到
它们的新 tag——否则就是「发了新的、旧的立刻变落后」，永远收敛不了。
所升版本与原钉版本相比源码零改动，逐版实测确认：
- textx / obs / llm 的新旧版本 全树逐字节相同（diff -rq 退出码 0）
- oekit/pkg v0.14.0→v0.15.1  仅新增 urlguard 包（纯标准库，零新增三方依赖）
- oekit/concurrency v0.17.0→v0.17.1  仅三个文档文件
- oekit/logx v0.7.0→v0.7.1  仅 CI 配置与文档
无 API 变更、无兼容风险。
本地门禁：go mod tidy -diff 无输出 / go build / go vet / gofmt / go test -race 全通过。
关联 oagentkit/matrix-tools#13


## [v0.9.1] — 2026-10-19

- 杂务(deps)：oekit/logx 地板 v0.7.0 → v0.7.1

matrix-tools 的新守卫 verify_dep_floors.py 在本仓实跑时又查出一处 issue #8
未列出的漂移：logx v0.7.1 已在远端，本仓仍钉 v0.7.0。
实测两版差异：仅 .github/workflows/ci.yml、新增 issue-to-project.yml、
AGENTS.md / CHANGELOG.md / README.md —— **零 .go 改动**，无 API 变更。
补完后本仓 6 条第一方依赖地板全部等于远端最新。
本地门禁：go mod tidy -diff 无输出 / go build / go vet / go test -race 全通过。


## [v0.9.0] — 2026-10-19

- 杂务(deps)：依赖地板对齐远端最新（textx v0.4.0 / obs v0.5.0 / pkg v0.15.1 / concurrency v0.17.1）

llm 已由 v0.8.0 抬到 v0.9.0，本提交补齐剩余四处漂移。四者与仓库
当前钉住的版本相比，源码零改动，逐版实测确认：
- textx v0.3.0 → v0.4.0       全树逐字节相同（diff -rq 退出码 0）
- obs   v0.4.1 → v0.5.0       全树逐字节相同（退出码 0）
- oekit/pkg v0.14.0 → v0.15.1 仅新增 urlguard 包（纯标准库，pkg 的 go.mod
                             连 require 块都没有，零新增三方依赖）
- oekit/concurrency v0.17.0 → v0.17.1 仅三个文档文件，无 .go 改动
本地门禁：go mod tidy -diff 无输出 / go build / go vet / go test -race 全通过。


## [v0.8.0] — 2026-10-19

### 重构(agent)!：import 跟随 llm 包上移，依赖地板升到 v0.9.0

BREAKING CHANGE: 依赖 github.com/oagentkit/llm v0.9.0（该版起 import 路径为
github.com/oagentkit/llm，原 oagentkit/llm/llm 已移除）。
- agentrun/ reflection/ router/ 三处 import 由 llm/llm 改为 llm
- go.mod 地板 v0.7.2 → v0.9.0，go.sum 按直连 VCS 重算
llmtest 与 wrap 路径不变。

## [v0.7.0] — 2026-10-19

- 杂务(deps)：oekit 依赖升级 + 迁出被强推的 tag

两项改动：
1. oekit `concurrency` v0.16.0 → v0.17.0（姊妹矩阵依赖地板对齐）。
   v0.16.0...v0.17.0 仅 2 个提交：KeyedLimiter.Create 原子登记修复 + 文档，
   无 breaking，未触及任何已有导出签名。
2. 依赖迁到未被强推过的 tag。
   原先依赖的 tag 在发布后被 force 移到重写后的 main，内容与
   sum.golang.org 记录不一致，走 proxy.golang.org / GOPROXY=direct 的构建
   会 SECURITY ERROR。本地不报错是因为模块缓存预热 + goproxy.cn 还留着
   移动前的字节。已为这些模块重打不可变的附注 tag 并迁移过来。
   全部 14 个仓已启用 tag 保护规则集，禁止 tag 更新与删除。
go.sum 的 h1 全部取自 sum.golang.org，仅就地替换目标模块的两行。

- 杂务(deps)：oekit 依赖升级（llm v0.7.0→v0.7.1、obs v0.4.0→v0.4.1、concurrency v0.16.0→v0.17.0）

本 PR 含两项改动。
## 1. oekit 依赖地板
姊妹矩阵 oekit 的 `concurrency` 出了 v0.17.0，依赖地板一并对齐。
升级前已核对 `oekit/concurrency` v0.16.0...v0.17.0 的全部 2 个提交：
- `feat(ratelimit): KeyedLimiter.Create 护栏内原子登记 (Fixes #33)` — `ratelimit/keyed.go` +28 行
- `docs: 矩阵总览表 DESC 口径同步` — 仅 AGENTS.md / README.md / CHANGELOG.md
无 breaking / remove 标记，未触及任何已有导出签名，故为纯补丁式升级。
## 2. 迁出被 force 移动过的 tag
本仓原先依赖的姊妹仓 tag（发布后被强推到了重写后的 main）内容已与
sum.golang.org 记录不一致，于是任何走 `proxy.golang.org` 或 `GOPROXY=direct`
的构建都会 SECURITY ERROR。本地往往不报错——模块缓存预热 + goproxy.cn
还留着移动前的字节，把问题掩盖了。
已为 8 个模块重打不可变的**附注 tag**（内容与被移动 tag 指向同一 commit，
只换版本号，让校验和数据库重新记录一次正确哈希），并把依赖迁过去。
`go.sum` 的 h1 全部取自 sum.golang.org，仅就地替换目标模块的两行
（zip h1 + go.mod h1），其余行不动。


## [v0.6.2] — 2026-10-19

- 与 v0.6.1 相比无代码差异（版本号/打包变更）

## [v0.6.1] — 2026-10-19

### 修复(deps)：go.sum 里 llm v0.7.0、obs v0.4.0 的 h1 是 tag 重写**之前**算出来的

org 那次全量 tag/历史重写把同名 tag 指到了新提交，于是同名 tag 对应新内容，
而本仓 go.sum 仍记着重写前的 h1。后果是硬失败，不是「下载慢一点」：
    verifying github.com/oagentkit/<MOD>@<VER>: checksum mismatch
    SECURITY ERROR … the bits may have been replaced on the origin server
本仓最后一次 CI 绿在重写之前，所以这条红一直潜伏着，下次触发 CI 才会炸。
修法是**只替换陈旧的那几行**，不整体重算 go.sum。理由有二：
  1. 逐条比对后确认只有 llm v0.7.0、obs v0.4.0 这几个版本在本仓是陈旧的，整体 tidy 会把无关
     条目一起搅动；
  2. 重算时若沿用共享模块缓存，`tidy` 会复用重写前下载的副本，把旧哈希原样写回
     ——**命令成功、依据是错的**（门面仓 agentkit PR #5 第一次就这么被骗过：
     本地全绿、CI 仍红）。所以核对与验证都用空 GOMODCACHE + GOPRIVATE 直连 VCS，
     让每个第一方模块现取现算，再用 CI 报的 downloaded 哈希与本地 go.sum 逐字对账。
三方模块条目一条未动，sumdb 校验面没被关掉。

## [v0.6.0] — 2026-10-18

### 新增：agent 仓建立——Agent 编排（6 包）

从 agentkit 单仓切出 tier3 编排层模块，module 路径 github.com/oagentkit/agent。
收编 6 个包：agentrun（ReAct + 计划先行）/ reflection（反思循环）/ router（意图路由）/
blackboard（多专家黑板）/ dispatch（派发守卫）/ clarify（澄清词表内核）
矩阵内依赖：llm、textx；llm 的传递依赖 obs、runtime 自动正确解析。
AGENTS.md 三条纪律：编排层不得绕过 llm/mcpkit/toolgate 门面直连底层、
反思与黑板协作必须有深度上限与终止条件、派发 allow 矩阵默认拒绝且拒绝自派发。
门禁：go build / go vet / go test -race 6 包全绿，gofmt 干净。

- 杂务(deps)：依赖地板升到「历史最新 + 0.1.0」

本轮做了版本线重置：清空全部历史 tag，按「历史最新 + 0.1.0」重打新版本
（如 llm v0.6.0 → v0.7.0、toolgate v0.6.1 → v0.7.0、agentkit v1.3.0 → v1.4.0）。
各仓 go.mod 的矩阵内依赖地板同步跟进到新版本号。
**go.sum 的 oagentkit 行已整段删除**，由 CI 的 `go mod tidy` 重算：
新 tag 的内容与任何历史版本都不同，`h1` 必须现算；本地没有 Go 工具链，
且 `/go.mod` 的 dirhash 无法自行复现（zip hash 可复现，gomod hash 不可复现）。
重算依赖 `.github` 的 go-ci 配了 `GOPRIVATE=github.com/oagentkit/*` 直连 VCS：
goproxy.cn 缓存着旧版本，若走 proxy 会拉回**旧代码**并算出旧 hash，
门禁全绿但依赖是错的。
（第二个提交会补上重算好的 go.sum。）
* chore(deps): 依赖地板升到「历史最新 + 0.1.0」
chore(deps): 依赖地板升到「历史最新 + 0.1.0」
本轮做了版本线重置：清空全部历史 tag，按「历史最新 + 0.1.0」重打新版本
（如 llm v0.6.0 → v0.7.0、toolgate v0.6.1 → v0.7.0、agentkit v1.3.0 → v1.4.0）。
各仓 go.mod 的矩阵内依赖地板同步跟进到新版本号。
**go.sum 的 oagentkit 行已整段删除**，由 CI 的 `go mod tidy` 重算：
新 tag 的内容与任何历史版本都不同，`h1` 必须现算；本地没有 Go 工具链，
且 `/go.mod` 的 dirhash 无法自行复现（zip hash 可复现，gomod hash 不可复现）。
重算依赖 `.github` 的 go-ci 配了 `GOPRIVATE=github.com/oagentkit/*` 直连 VCS：
goproxy.cn 缓存着旧版本，若走 proxy 会拉回**旧代码**并算出旧 hash，
门禁全绿但依赖是错的。
（第二个提交会补上重算好的 go.sum。）
* chore(deps): 回填 CI 重算的 go.sum
`h1` 由 CI 里真实的 `go mod tidy` 算出后回填——本地没有 Go 工具链，
且 `/go.mod` 的 dirhash 无法自行复现（zip hash 可复现，gomod hash 不可复现），
所以这是唯一权威来源。
重算依赖 `.github` go-ci 里的 `GOPRIVATE=github.com/oagentkit/*` 直连 VCS：
goproxy.cn 仍缓存着版本线重置前的旧内容，走 proxy 会拉回**旧代码**并算出旧 hash，
门禁全绿但依赖是错的。
验证方式就是本 PR 的 `go mod tidy -diff`：若回填有任何偏差，它会照样报差异。
* chore(deps): 回填 CI 重算的 go.sum
`h1` 由 CI 里真实的 `go mod tidy` 算出后回填——本地没有 Go 工具链，
且 `/go.mod` 的 dirhash 无法自行复现（zip hash 可复现，gomod hash 不可复现），
所以这是唯一权威来源。
重算依赖 `.github` go-ci 里的 `GOPRIVATE=github.com/oagentkit/*` 直连 VCS：
goproxy.cn 仍缓存着版本线重置前的旧内容，走 proxy 会拉回**旧代码**并算出旧 hash，
门禁全绿但依赖是错的。
验证方式就是本 PR 的 `go mod tidy -diff`：若回填有任何偏差，它会照样报差异。
* chore(deps): 回填 CI 重算的 go.sum
`h1` 由 CI 里真实的 `go mod tidy` 算出后回填——本地没有 Go 工具链，
且 `/go.mod` 的 dirhash 无法自行复现（zip hash 可复现，gomod hash 不可复现），
所以这是唯一权威来源。
重算依赖 `.github` go-ci 里的 `GOPRIVATE=github.com/oagentkit/*` 直连 VCS：
goproxy.cn 仍缓存着版本线重置前的旧内容，走 proxy 会拉回**旧代码**并算出旧 hash，
门禁全绿但依赖是错的。
验证方式就是本 PR 的 `go mod tidy -diff`：若回填有任何偏差，它会照样报差异。

- 杂务(deps)：跟进最新 tag

oagentkit/llm v0.5.0→v0.6.0、oagentkit/textx v0.1.0→v0.2.0、oagentkit/obs v0.2.1→v0.3.0
go.sum 取 sumdb 权威 h1，仅就地替换目标 mod 两行。

- 杂务(deps)：oekit 依赖升级

concurrency v0.13.1→v0.16.0、pkg v0.13.0→v0.14.0
姊妹矩阵 oekit 的依赖地板此前被漏掉（上一轮只扫了 oagentkit 内部依赖），本次一并对齐到最新。
升级前已确认 oekit/concurrency v0.13.1..v0.16.0 的 8 个提交全是 feat/docs/chore，
无 breaking/remove 标记。其中 #28 订正了 `WithCooldown(0)` 的语义——
即 llms.txt 里警告过的那个陷阱，升上去正好拿到修正后的行为。
go.sum 的 h1 取自 sumdb，仅就地替换目标 mod 的两行、其余行不动。

- 杂务(deps)：llm v0.4.0 → v0.5.0（本轮新发 tag 的连锁升级）

llm v0.5.0 已发布（本次依赖地板升级），本仓跟进。
go.sum 的 h1 取自 sumdb，仅就地替换该 mod 的两行。

- 杂务(deps)：跨仓依赖 llm v0.4.0 / obs v0.2.1，并移除已不需要的 runtime

全 org 跨仓依赖地板统一升级。
llm v0.4.0 起不再依赖 runtime（熔断已全量委托 oekit/concurrency/breaker），
因此本仓的 runtime 传递依赖整条消失——go.mod 的 require 行与 go.sum 的两行一并删除。
这是 `go mod tidy` 的真实结果，不是手工猜测。
go.sum 的 h1 取自 sumdb（经 goproxy.cn 代理），即 `go mod tidy` 会写入的权威值。

- 杂务(deps)：oekit/concurrency v0.12.0 -> v0.13.1

本仓不使用上游 breaker（熔断只在 llm 仓），v0.13.0 的 #25 修复与
v0.13.1 的 #26（RetryableWithHeaders 头值 OWS 修剪）对本仓无直接影响，
本次为矩阵内版本对齐。
门禁：go mod tidy -diff / build / vet /
test -race / gofmt 全绿。

- 杂务(deps)：oekit 三模块升至最新（pkg v0.13.0 / concurrency v0.12.0 / logx v0.7.0）

拿到上游新增能力：
- concurrency #22 RetryableWithHeaders：403 头感知判定（次级限流 / 主限流耗尽）
- concurrency #23 FanInLimit：受限并发扇出
- concurrency #24 WithTokenClock、#21 Lockout（keyed lockout/penalty）
- logx #12 TraceHandler：给裸 slog.Handler 注入 trace_id
破坏性变更核对（均无影响）：
- logx v0.7.0 ParseLogLevel 签名改为 (Level, error) —— 我们未使用该函数
- concurrency v0.9.0 的 Slot.Panicked 废弃 —— rag 已迁到 Slot.Err + errors.As
门禁：go build / go vet / go test -race 全绿。

- 杂务(deps)：oekit/concurrency v0.6.0 -> v0.9.0

拿到上游显式三态状态机（#17）与 singleflight 可观测折叠（#18），并为本次
breaker 替换评估了语义差异。
用到的子包只有 async / singleflight / syncx —— 上游 breaker 包我们并未引用
（runtime/breaker 是本仓自己的三态实现），所以本次升级零 breaking。
关于 breaker 替换的现状：#17 已落地（closed/open/half-open + 代绑定 + 探测时限 +
开放期失败不延长冷却），但两侧的触发语义仍不对齐，已在上游补两个需求：
- #19 冷却期与探测失联时限共用 probeTimeout，无法独立配置
- #20 缺「连续失败 N 次即熔断」（trip）触发
因此本包暂不删除 —— llm.TestResilientBreakerTrips 钉的是 trip 语义，
上游 v0.9.0 只有速率型触发（dropRatio > 0），现在换会让该测试失败。


- CI：接入 org 共享门禁（规则本体在 oagentkit/.github）
