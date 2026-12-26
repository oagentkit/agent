// Package agentrun ReAct agent 运行样板：封装 eino ADK 的
// ChatModelAgent + Runner 构造、事件流 drain、最终文本提取与失败重试。
//
// 生命周期: Experimental——ReAct 运行样板未过一个 minor 无 breaking 窗口
// （api-compat.md 晋级条件一），初值如实记为不承诺兼容。
//
// 从 Argus 的 R3 执行模式提炼——任何"单 agent 带工具自主循环"的场景
// 都可以直接用，不必重写 ADK 样板：
//
//	out, err := agentrun.Run(ctx, agentrun.Config{
//	    Name:        "reviewer",
//	    Instruction: instruction,
//	    Model:       chatModel,           // llm.Generator.RawModel()
//	    Tools:       tools,               // eino 工具表（mcp/rag/skill...）
//	    MaxIterations: 12,
//	}, query)
//
// ReAct 出口判定：assistant 消息且不带 tool_calls 即最终答复；
// MaxIterations 耗尽仍未出口 → 报错（调用方可决定降级）。
//
// ⚠️ MaxIterations 计的是**模型调用次数**（含产出终稿的那一次），不是工具轮数
// （agent#60）。一次工具轮 = 1 次返回 tool_calls 的调用，终稿还要再 1 次 ⇒
// 「工具轮 + 终稿」至少需要 MaxIterations ≥ MinIterationsForToolRound(2)。
// 按「循环轮数」直觉填 1 的配置能跑通纯问答（1 次调用即终稿），但任何需要工具的
// 任务都会在工具轮之后的第二次调用处被 eino 拒（`exceeds max iterations`），
// 整轮失败而错误文案看着像「模型没产出终稿」——预算不足与模型失语是两回事，
// 用 ErrIterationBudgetExhausted 区分。
package agentrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/oagentkit/llm"
	"github.com/oagentkit/llm/port"
)

// 默认迭代上限（**模型调用次数**，含终稿轮；防失控循环）。
//
// 历史注释写的是「ADK ReAct 循环轮数」——ADK 那个字段其实是 ChatModel
// generation cycles（每次模型调用一次），按「循环轮数」理解会低估一半
// （工具轮还要再花一次出终稿，agent#60）。
const DefaultMaxIterations = 12

// MinIterationsForToolRound 完成「一轮工具调用 + 终稿」所需的最小 MaxIterations。
//
// 不是经验值而是算术下界：1 次调用产出 tool_calls、1 次调用产出终稿 ⇒ 至少 2。
// 低于它的配置在纯问答下仍能用（1 次调用即终稿），但一旦模型决定调工具就必然
// 在第二次调用处撞上限（agent#60：MaxIterations=1 + [工具轮, 终稿] 直接整轮失败）。
// 装配期防线由 Config.Validate 兜住（agent#144）：配置了工具（Tools/ToolsFactory）
// 且 MaxIterations 低于本常量时在 run 第一行直接拒绝；未配工具的纯问答路径不受
// 限制（保留 MaxIterations=1 的能力）。
const MinIterationsForToolRound = 2

// ErrIterationBudgetExhausted 迭代预算耗尽（MaxIterations 次模型调用已用完）。
//
// 与「模型调用失败」是两回事，必须能分开判：前者是**预算配小了**（调大重跑即可，
// 且往往说明任务确实需要更多轮），后者是模型/网关/工具故障（重试同样的预算是
// 合理的——调大预算重跑只会放大成本并掩盖真实根因）。
//
// 判据是**成因分类**而不是计数（agent#88）：eino 对「预算用尽后的下一次模型
// 调用」以哨兵错误 adk.ErrExceedMaxIterations 明确拒绝——drain 错误链能
// errors.Is 判别到它才算预算耗尽。不能用「数出来的 assistant 消息数达到预算」
// 当判据：数到 budget 恰好说明「末轮模型已发出 tool_calls」，此时工具执行失败
// （MCP 超时/ToolsNode 报错）同样满足该计数，任何工具故障都会被盖上预算耗尽的
// 帽子，把消费方引向「调大预算重跑」的错误处置。也不匹配错误文案——那是上游
// 实现细节，改一个字判据就静默失效；哨兵值是 eino 的公开 API，随库升级稳定。
var ErrIterationBudgetExhausted = errors.New("agentrun: 迭代预算耗尽（MaxIterations 次模型调用已用完）")

// iterationBudgetError 预算耗尽标记：Error()/Unwrap() **逐字透传**原错误
// （既有按文案判断的消费方零感知），只额外让 errors.Is(err,
// ErrIterationBudgetExhausted) 成立。
type iterationBudgetError struct{ err error }

func (e *iterationBudgetError) Error() string { return e.err.Error() }
func (e *iterationBudgetError) Unwrap() error { return e.err }
func (e *iterationBudgetError) Is(target error) bool {
	return target == ErrIterationBudgetExhausted
}

// Config ReAct agent 运行配置。
type Config struct {
	// Name agent 名（trace/日志标识）。
	Name string
	// Description 角色描述（进 agent 元信息）。
	Description string
	// Instruction 系统提示词（含方法论/工具策略等注入产物）。
	Instruction string
	// Model eino ChatModel（llm.Generator 的 RawModel()）。
	Model model.BaseChatModel
	// Tools 工具表（建议经 toolprior.Table.Ordered(ctx) 产出）。
	// 与 ToolsFactory 二选一；两者都设置时 ToolsFactory 优先。
	// 工具可在执行中调 adk.SetToolReturnDirectly(ctx)（eino v0.9.24+）请求
	// 「本次结果直接作为终稿」——结果原文不经模型总结即 Run 返回值。
	Tools []tool.BaseTool
	// ToolsFactory 工具表工厂：每次 run 调用新建一份工具表。
	// WithRetry 场景建议设置——工具表含 toolprior.LimitCalls 等
	// 有状态包装时，复用同一实例会让限流计数跨重试累计（重试继承 0 余额，
	// 每次调用立即被拒）。工厂内每次重新包装即可让预算按尝试重置。
	ToolsFactory func() []tool.BaseTool
	// ToolAliases 工具**名别名**表（可选）：键=工具的规范名（即工具表里
	// `tool.Info().Name` 的值，MCP 场景为 `server.工具名`），值=别名配置。
	// 模型用别名调用时会被解析回规范名，两种写法都命中。
	//
	// 为什么需要（实测 2026-10-30，扁鹊生产实弹 215）：MCP 工具的暴露名带
	// server 命名空间（`ask-ops.run_readonly_commands`），而模型常按直觉发
	// **裸名**（`run_readonly_commands`）⇒ eino ToolsNode 直接报
	// `tool ... not found in toolsNode indexes`，该步骤**整步失败**
	// （事件错误向上抛、链路降级；变更类工具已执行时连整步重试都被跳过）。
	// 下游把裸名注册成别名 ⇒ 不必依赖模型自我纠正。
	//
	// 注意：别名若与**另一个工具的规范名或已注册别名**冲突，eino 侧
	// `applyAliasConfigs` 会让整个 ToolsNode 构造失败 ⇒ 装配期就要避免
	// （同名裸名来自两个 server 时只能择一，或改用 UnknownToolsHandler 兜底）。
	// nil/空=零行为（存量路径不变，eino 侧 aliasConfigs==nil 时跳过）。
	ToolAliases map[string]compose.ToolAliasConfig
	// UnknownToolsHandler **幻觉工具兜底**（可选）：模型调用了工具表里
	// 不存在的工具时，由本处理器接管而不是让 eino 报错。返回的字符串会
	// 作为该次工具调用的结果回给模型，返回 error 则该步失败。
	//
	// 与 ToolAliases 的分工：别名解决**已知**的写法差异（首选——两种写法
	// 都命中，模型不必自我纠正）；兜底解决**未知**的幻觉（模型编了个工具名），
	// 让它拿到一句可解释的观察而不是整步失败。
	//
	// 签名与 eino `compose.ToolsNodeConfig.UnknownToolsHandler` 一致：
	// name=模型请求的工具名，input=该次调用的参数原文（JSON 字符串）。
	// nil/空=零行为（存量路径不变：eino 侧未设时直接报错）。
	UnknownToolsHandler func(ctx context.Context, name, input string) (string, error)
	// MaxIterations **模型调用次数**上限（默认 12），含产出终稿的那一次。
	//
	// 不是「工具轮数」：一轮工具 = 1 次返回 tool_calls 的调用，之后还要一次调用
	// 才出终稿 ⇒ 「工具轮 + 终稿」需 ≥ MinIterationsForToolRound(2)（agent#60）。
	// 预算耗尽与模型调用失败可用 errors.Is(err, ErrIterationBudgetExhausted) 区分。
	MaxIterations int
	// RetryAfterMutation 变更类工具已执行后仍允许整体重试（默认 false=守卫生效：
	// 首轮调过变更类工具后失败不再重跑——重复副作用风险，如实上抛交调用方降级）。
	// 只读/幂等工具场景可置 true 恢复无条件重试。
	RetryAfterMutation bool
	// NonMutatingTools 工具名豁免集（键=工具名，裸名与 `server.工具名` 规范名皆可
	// 填——查找按原样/小写/剥前缀裸名三形态归一比对，agent#90）：表内工具即使命中
	// 动词段启发式也不计变更类。消费方以 MCP ReadOnlyHint 注解/curated 白名单为据
	// 填充——动词启发式对 run_readonly_command 类「run*」只读执行器命名误报，实弹
	// （bianque 429 限流轮）首轮合法只读采集即挡死整轮重试，专家失败收场。
	// 与 RetryAfterMutation 正交：豁免集修正「哪些调用算变更」的判定输入，
	// RetryAfterMutation 决定「已判定变更后是否仍重试」。nil/空=零行为（纯启发式）。
	NonMutatingTools map[string]bool
	// MutabilityClassifier 显式变更性判定（nil=不启用）：非空时**整体接管**
	// IsMutatingTool 启发式与 NonMutatingTools 豁免集——返回 true 计变更类。
	// 动词段启发式对 run_readonly_commands 类命名误判（bianque 两轮生产实弹，
	// oagentkit/agent#45），数据单源的消费方（如 mcpkit Pool.Hints.ReadOnly）
	// 经此把显式注解喂进来，不再靠名字重猜。
	MutabilityClassifier func(name string) bool
	// DisableStreaming 关闭流式（默认 false=开）：开流时思考/正文以 *_delta 增量事件
	// 外发（真流式观测面），每轮收流后仍按完整消息走既有派发与终稿判定——消费方
	// 语义不变，只多出增量通道。模型/网关不兼容流式时的逃生开关。
	DisableStreaming bool
	// OnUsage 流式调用的每轮用量回调（可选）：开流后 eino callbacks OnEnd 拿到的是
	// StreamReader（无法在回调侧消费取 Usage），由 reactHandler 收流 concat 后从
	// ResponseMeta 提取并回调，每轮一次。非流式路径不触发（消费方沿用既有
	// callbacks 用量面板，两路不会双计）。ctx 为 run 的调用 ctx（归因取值用）。
	OnUsage func(ctx context.Context, u Usage)
	// ModelOptions 每次模型调用的 per-call eino Option（可选，批次 extra_body 透传缝）：
	// 经 adk.WithChatModelOptions 注入 runner.Query——ADK 图执行时分发到 chat model
	// 节点的 Generate/Stream，随装饰链下钻到真实 ChatModel（openai.WithExtraFields
	// 等实现专属项即经此生效）。nil/空=零行为（存量路径不变）。流式与非流式两分支
	// 共用 Query 入口故一并覆盖；FailoverModel 会把同一批 opts 转发给主/备链——
	// 端点特定的扩展字段需调用侧自觉仅对认得它的档位设置（多数 OpenAI 兼容网关忽略
	// 未知字段，严格网关可能 400）。
	ModelOptions []model.Option
	// ModelRetryConfig eino ADK ChatModel 调用级重试配置（可选，nil=不启用，agent#235）。
	// 由 ADK 在每次模型调用内部消费完整流副本判 mid-stream 错误后重试/切换，
	// 补上 llm 装饰器（RateLimitRetryModel 只在建流前重试）结构性做不到的
	// 「流中失败恢复」；WillRetryError 事件映射为 EventAttemptRetry。
	//
	// 与 llm.WithRateLimitRetry 装饰器互斥（Validate 构造期拒绝）：双层重试
	// 会对同一次失败做两层退避/计数，重试次数与观测双计。
	//
	// BackoffFunc 口径注入：用 NewModelRetryBackoffFunc(curve) 把
	// llm/port.BackoffCurve 平移为 adk 的 BackoffFunc（attempt 1 基）。
	ModelRetryConfig *adk.ModelRetryConfig
	// ModelFailoverConfig eino ADK 模型级 failover 配置（可选，nil=不启用，
	// agent#235）——每次模型调用先试 lastSuccessModel，失败按 ShouldFailover
	// 判定并调 GetFailoverModel 切备模型，带 lastSuccessModel 粘滞。
	//
	// 与 llm.NewFailoverModel 装饰器互斥（Validate 构造期拒绝，防双层切换双计）。
	// 注意：retry 与 failover 可同时配置，此时 ShouldFailover 收到的 outputErr
	// 可能是 *adk.RetryExhaustedError（原错误经其 LastErr 取）。
	ModelFailoverConfig *adk.ModelFailoverConfig[*schema.Message]
}

// NewModelRetryBackoffFunc 把 llm/port.BackoffCurve 平移为 eino adk
// ModelRetryConfig.BackoffFunc 口径（ctx 不用、attempt 1 基）——ADK 调模型
// 级重试与 llm 根包退避曲线共用同一套曲线实现（指数 + 单边向上抖动 + 软封顶）。
func NewModelRetryBackoffFunc(curve port.BackoffCurve) func(context.Context, int) time.Duration {
	return func(_ context.Context, attempt int) time.Duration {
		return curve.Delay(attempt)
	}
}

// Usage 单轮 LLM 调用用量（流式 OnUsage 回调载荷；字段与 eino TokenUsage 同义）。
type Usage struct {
	PromptTokens     int
	CachedTokens     int
	CompletionTokens int
	ReasoningTokens  int
	TotalTokens      int
	FinishReason     string
	// DurationMS 本轮 LLM 调用的墙钟耗时（毫秒）——流式路径自模型流交付
	// （拿到本轮 ResponseMeta 的流）到收流 concat 完成的时长，口径与
	// llm.UsageRecord.DurationMS 同义（time.Since(start).Milliseconds()）。
	//
	// 0 = 未采集。消费方据此区分「零耗时」与「没采到耗时」——字段缺失时两者
	// 不可区分（消费侧只能记 0，看板上表现为「数据全 0」，比没有数据更坏）。
	//
	// 口径边界：起点是模型流交付时刻，**不含**「请求发出到首帧到达」的排队
	// 与首字延迟（TTFB）；终点是末帧收齐并 concat 完成的时刻。
	DurationMS int64
}

// Event agent 运行过程事件（OnEvent 回调载荷，观测/进度展示用）。
type Event struct {
	Type   string // reasoning | reasoning_delta | text | text_delta | tool_call | tool_result
	Text   string // *_delta 时为增量分片（非累积快照）
	Tool   string // tool_call/tool_result 的工具名
	Args   string // tool_call 的 JSON 参数串
	CallID string // tool_call/tool_result 的原生调用 ID（声明 tc.ID / 结果 ToolCallID）——观测面精确配对依据
}

// 事件类型词表。
// 注意与 acpx 包事件词表（text/tool_call/tool_result）互为平行词汇：
// 两侧有意保持同名字面量以便消费方对译；改动任一侧词表时同步检查另一侧。
//
// 流式语义（默认开流）：reasoning_delta/text_delta 在生成过程中逐分片到达
// （真流式），同轮收束后仍发完整 reasoning/text 快照（权威口径，回放/对账以它为
// 准；增量只服务实况渲染）。消费方以「同轮快照到达即吸收增量缓冲」去重——
// 中间**调用轮**无 text 快照（终稿窗口才有），其 text_delta 缓冲以该轮的
// tool_call 事件为吸收锚（调用轮前导正文不构成终稿；reasoning 逐轮有快照），
// 拼接口径=各轮窗口正文按序拼接、终稿窗口与 EventText 快照严格一致（第八轮
// 审计钉住的词表契约）。
const (
	EventReasoning      = "reasoning"
	EventText           = "text"
	EventToolCall       = "tool_call"
	EventToolResult     = "tool_result"
	EventReasoningDelta = "reasoning_delta"
	EventTextDelta      = "text_delta"
	// EventPlan 计划产出（Plan-and-Execute 的规划器产出计划，agent#201）。
	// Text = 计划 JSON（eino planexecute 的 plan 工具参数原文）。
	EventPlan = "plan"
	// EventReplan 修订计划产出（Plan-and-Execute 的重规划器改计划，agent#201）。
	// Text = 修订后的计划 JSON。终稿不走此型（终稿是 EventText）。
	EventReplan = "replan"
	// EventAttemptRetry 内部整程重跑标记（v0.14.7）：WithRetry 的首跑失败→重试边界
	// 此前完全静默，时间线上只剩「两段近似重复环节」无从解释（bianque 批次二百九十五
	// 为协议级重试补过同款留痕，内部级是词表缺口）。Text=首跑失败原因（含救回标注）。
	EventAttemptRetry = "attempt_retry"
)

// Validate 校验配置必需项与装配期约束（工具预算下界见 MinIterationsForToolRound）。
func (c Config) Validate() error {
	if c.Model == nil {
		return fmt.Errorf("agentrun: Model 不能为空")
	}
	if c.Instruction == "" {
		return fmt.Errorf("agentrun: Instruction 不能为空")
	}
	// 装配期防线（agent#144）：MinIterationsForToolRound 的成对承诺——配了工具
	// 却把 MaxIterations 填成 1（「循环轮数」直觉）时，纯问答能跑通、任何工具
	// 任务的终稿调用必然撞上限（agent#60 实弹形态）。这是本包唯一的装配期入口
	// （run 第一行调用），在此直接拒绝比运行期报「模型没产出终稿」便宜得多。
	// 未配工具时 1 是合法配置（一次调用即终稿），不在此列。
	// 双层重试/切换门控（agent#235）：ADK 内置 ModelRetryConfig/ModelFailoverConfig
	// 与 llm 装饰器（RateLimitRetryModel/FailoverModel）叠在同一模型上时，同一次
	// 失败会被两层各自退避/切换并各自计数 ⇒ 重试次数与事件双计。构造期直接拒绝，
	// 二者只能选其一。
	if c.ModelRetryConfig != nil {
		if _, ok := c.Model.(*llm.RateLimitRetryModel); ok {
			return fmt.Errorf("agentrun: ModelRetryConfig 与 llm RateLimitRetryModel 装饰器只能选其一（双层重试会双计退避与次数，agent#235）——去掉 WithRateLimitRetry 或清空 ModelRetryConfig")
		}
	}
	if c.ModelFailoverConfig != nil {
		if _, ok := c.Model.(*llm.FailoverModel); ok {
			return fmt.Errorf("agentrun: ModelFailoverConfig 与 llm FailoverModel 装饰器只能选其一（双层切换会双计，agent#235）——传未装饰的主模型或清空 ModelFailoverConfig")
		}
		if c.ModelFailoverConfig.ShouldFailover == nil {
			return fmt.Errorf("agentrun: ModelFailoverConfig.ShouldFailover 不能为空（eino ADK 要求）")
		}
		if c.ModelFailoverConfig.GetFailoverModel == nil {
			return fmt.Errorf("agentrun: ModelFailoverConfig.GetFailoverModel 不能为空（eino ADK 要求）")
		}
	}
	if c.MaxIterations > 0 && c.MaxIterations < MinIterationsForToolRound &&
		(len(c.Tools) > 0 || c.ToolsFactory != nil) {
		return fmt.Errorf("agentrun: MaxIterations=%d 小于 MinIterationsForToolRound=%d——配置了工具时「工具轮 + 终稿」至少需要 %d 次模型调用，当前预算在工具轮之后的终稿调用处必然耗尽（agent#60）",
			c.MaxIterations, MinIterationsForToolRound, MinIterationsForToolRound)
	}
	return nil
}

func (c Config) maxIterations() int {
	if c.MaxIterations > 0 {
		return c.MaxIterations
	}
	return DefaultMaxIterations
}

// RunOption Run 入口的可选行为（v0.10.38 破坏式收敛：此前 Run/RunWithEvents/
// RunWithRetry/RunWithEventsAndRetry 四个导出入口层层包裹——retryQuery 是
// 独立参数而 RetryAfterMutation 却在 Config，签名不对称；入口唯一后行为
// 正交组合，守卫逻辑只此一份）。
type RunOption func(*runOpts)

type runOpts struct {
	onEvent    func(Event)
	retryQuery string
}

// WithOnEvent 过程事件回调（可多传，末个生效；nil 回调等价不传）。
// 契约：回调在事件 drain 循环内同步执行——不得阻塞（阻塞会拖停整轮 agent）；
// **回调 panic 会击穿调用方 goroutine，本包不代为 recover**（与 acpx OnEvent
// 同契约）——消费方必须自行 recover。事件在回调触发前已固化：回调内的消费
// 失败不影响事件面完整性，但 panic 例外（见上）。
func WithOnEvent(fn func(Event)) RunOption {
	return func(o *runOpts) { o.onEvent = fn }
}

// WithRetry 失败回喂重试一次：首次失败（或产出空文本）时以 retryQuery 再跑，
// 两次均失败返回末次错误。副作用守卫：首轮已调用变更类工具（见
// IsMutatingTool）后不整体重跑，除非 Config.RetryAfterMutation=true——重跑会
// 重复副作用（脚本执行/服务操作类工具在首轮已生效）。429 服务端退避建议
// （Retry-After，经 llm.WithRetryAfterSink sink 透出）**仅限流失败采信**：等待
// 后重试或建议超钳制（>5min）时不重跑——非限流失败不受陈旧建议影响照常重试
// （agent#91，sink 不随尝试清除，门控归本重试策略）。
// ⚠ retryQuery 是**完整替换** query 而非追加（2026-09-19 bianque 实弹教训：
// 消费者若传纯提示语，重试轮将丢失全部任务材料——工单/合议上下文全空，模型
// 输出「未收到输入」类空心合规报告）。消费方应传 query+提示语的拼接串。
// 注意：两次尝试共用 cfg.Tools 实例——工具表含 toolprior.LimitCalls 等有状态
// 包装时，限流计数会跨尝试累计；需要按尝试重置预算请设置 ToolsFactory。
func WithRetry(retryQuery string) RunOption {
	return func(o *runOpts) { o.retryQuery = retryQuery }
}

// Run 执行一次 ReAct 查询，返回最终 assistant 文本；过程事件与失败重试经
// RunOption 正交组合（WithOnEvent / WithRetry）。
func Run(ctx context.Context, cfg Config, query string, opts ...RunOption) (string, error) {
	var o runOpts
	for _, opt := range opts {
		opt(&o)
	}
	if o.retryQuery == "" {
		return run(ctx, cfg, query, o.onEvent)
	}
	return runWithRetry(ctx, cfg, query, o.retryQuery, o.onEvent)
}

// runWithRetry 失败回喂重试核心（Run + WithRetry 的执行体；重试过程可观测——
// 观测事件照常全量回调，副作用守卫见 WithRetry）。
func runWithRetry(ctx context.Context, cfg Config, query, retryQuery string, onEvent func(Event)) (string, error) {
	// Retry-After sink（批次四十五）：传输层捕获 429 服务端建议（Retry-After 头），
	// 供重跑前的等待决策。
	ctx = llm.WithRetryAfterSink(ctx)
	out, mutating, err := runWithMeta(ctx, cfg, query, onEvent)
	if err == nil {
		return out, nil
	}
	if mutating != "" && !cfg.RetryAfterMutation {
		return "", mutationSkipErr(mutating, err)
	}
	// 服务端退避建议优先（钳制 ≤5min，ctx 取消即止）：429 时端点知道限流窗口还剩
	// 多久——对仍在限流窗口的端点立即重跑只会再吃一个 429（对标 ZCode runner-retry
	// 的服务端建议优先语义）。建议超出钳制（>5min 且长于本地曲线）= 超长限流窗口，
	// 原地等待与立即重跑都没有意义——返回首轮错误交调用方/failover 处置（此前
	// SelectRetryDelay 返回 0 时跳过等待但照常立即重跑，恰是注释论证过要避免的
	// 动作；第六轮审计）。
	//
	// ⚠️ 仅当本次失败确为限流才采信（agent#91）：sink 不随尝试清除（httpjson
	// retryafter.go 明言「sink 不随尝试清除：仅对本次失败确为限流的场景采信……
	// 门控归调用方的重试策略」），而 sink 每 run 仅一份——Config.Model 挂
	// FailoverModel 时链节 HTTP client 的 RetryAfterTransport 会把被 failover
	// 吸收的中途 429 建议写进 sink，运行继续后末次失败往往与限流无关（空终稿/
	// 工具故障），不分成因的采信会污染重试决策：建议超钳制时直接吞掉重试（返回
	// 首轮错误）、未超钳制则先白等一轮再重跑一个与限流无关的失败。分类判据与
	// llm 自家重试环同门控（ClassifyLLMError：结构化状态码 + 文本 marker），
	// sink 内的陈旧建议只对「本次失败也是限流」的后续尝试仍然可见——那正是
	// 「最近一次 429 建议」语义合理的场景。
	if llm.IsRateLimitError(err) {
		if hint := llm.RetryAfterFrom(ctx); hint > 0 {
			if wait := llm.SelectRetryDelay(0, hint); wait > 0 {
				// 计时器随 ctx 取消**即刻释放**（agent#204）：time.After 的计时器
				// 在 ctx 先取消时仍 armed 到自然触发——wait 经 SelectRetryDelay +
				// Retry-After 采信可到分钟级，高并发取消场景下滞留 timer 堆积。
				if err := waitCtx(ctx, wait); err != nil {
					return "", err
				}
			} else {
				return "", err // 建议超钳制：超长限流窗口，不原地重跑
			}
		}
	}
	// 思考救回（v0.14.7）：首跑失败但分析已（部分）完成时，把末轮思考附进重试
	// 查询——全新上下文的重试不再从头重放工具采集（bianque 实弹：空终稿整程重跑
	// 32 次只读调用重放，2x 成本收敛回 1x+）。
	rq := retryQuery
	reasoning := lastReasoningOf(err)
	salvaged := strings.TrimSpace(reasoning) != ""
	if salvaged {
		rq += salvageSection(reasoning)
	}
	// 内部整程重跑留痕：时间线可解释「两段近似重复环节」（此前静默重跑无标记）。
	if onEvent != nil {
		mark := ""
		if salvaged {
			mark = "（已附上轮思考存档救回）"
		}
		onEvent(Event{Type: EventAttemptRetry, Text: err.Error() + mark})
	}
	return run(ctx, cfg, rq, onEvent)
}

// waitCtx 等待 d 时长；ctx 先取消则立即返回 ctx.Err()。
//
// 计时器用 NewTimer 而非 time.After（agent#204）：time.After 的计时器在 ctx
// 先取消时仍 armed 到自然触发——重试等待经 SelectRetryDelay + Retry-After
// 采信可到分钟级，高并发取消场景下滞留 timer 堆积（每次取消留一个分钟级
// 定时器，量随取消次数线性涨）。NewTimer + Stop 让计时器随取消即刻释放。
//
// 延迟值语义逐字不变（等满 d 才返回 nil；ctx 取消优先）。
func waitCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// run 核心：构造 ADK agent → Runner.Query → drain 事件流。
func run(ctx context.Context, cfg Config, query string, onEvent func(Event)) (string, error) {
	if err := cfg.Validate(); err != nil {
		return "", err
	}

	tools := cfg.Tools
	if cfg.ToolsFactory != nil {
		tools = cfg.ToolsFactory()
	}
	// 预算只算一次：喂给 eino 的与「是否耗尽」判据必须是同一个数，否则
	// 改一处漏一处就会出现「日志说 12、实际 10」这种自相矛盾（agent#60）。
	// 预算只算一次：喂给 eino 的与「是否耗尽」判据必须是同一个数，否则
	// 改一处漏一处就会出现「日志说 12、实际 10」这种自相矛盾（agent#60）。
	budget := cfg.maxIterations()

	// 双计防线（llm#266）：Config.OnUsage 是**流式专用**的每轮用量出口——它由本包
	// 在收流后从 ResponseMeta 提取。若宿主同时挂了 llm.NewUsageHandler（eino
	// callbacks 面板），两路记的是**同一次物理调用**：agentrun 侧从尾帧取 usage，
	// handler 侧从 eino 的 OnEnd / OnEndWithStreamOutput 取 usage ⇒ 同一笔被记两次
	// ⇒ token 账单翻倍，且没有任何运行期信号。
	//
	// llm 侧已把 Client 私有的防重标记泛化为导出原语 llm.SkipCallbacksUsage
	//（llm v0.27.3 起）；本包在流式路径且 OnUsage 非空时于 run ctx 打这**同一枚**
	// 标记 ⇒ NewUsageHandler 认它 ⇒ 同一笔只记一次（防重判据只此一份）。
	//
	// ⚠️ 只在**流式路径**打标：Config.OnUsage 按 godoc 是流式专用（非流式路径
	// 不触发），非流式路径打标会让 callbacks 侧的用量记录被静默吞掉（token 看板
	// 失明）。⇒ 非流式路径下本包不记账，callbacks 侧照常记。
	if !cfg.DisableStreaming && cfg.OnUsage != nil {
		ctx = llm.SkipCallbacksUsage(ctx)
	}

	agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:                cfg.Name,
		Description:         cfg.Description,
		Instruction:         cfg.Instruction,
		Model:               cfg.Model,
		MaxIterations:       budget,
		ModelRetryConfig:    cfg.ModelRetryConfig,
		ModelFailoverConfig: cfg.ModelFailoverConfig,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools:               tools,
				ToolAliases:         cfg.ToolAliases,
				UnknownToolsHandler: cfg.UnknownToolsHandler,
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("agentrun: 构造 agent 失败: %w", err)
	}
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent, EnableStreaming: !cfg.DisableStreaming})
	var runOpts []adk.AgentRunOption
	if len(cfg.ModelOptions) > 0 {
		runOpts = append(runOpts, adk.WithChatModelOptions(cfg.ModelOptions))
	}
	// 取消句柄：ADK 的事件通道是无界的（生产者不阻塞），drain 一旦提前返回错误，
	// 后台那次 ADK 运行**不会**自己停——它会继续调模型（烧钱）并继续执行工具
	// （有副作用）。故本次 Query 挂上取消句柄：错误路径上在把错误返回给调用方
	// **之前**立即叫停它（成功路径不取消：那时迭代器已耗尽，ADK 运行本已结束）。
	cancelOpt, cancelFn := newRunCancel()
	runOpts = append(runOpts, cancelOpt)
	iter := runner.Query(ctx, query, runOpts...)

	h := &reactHandler{ctx: ctx, onEvent: onEvent, onUsage: cfg.OnUsage}
	err = drainEvents(iter, "agent", h.handle)
	if err != nil {
		// 先叫停后台运行，再把错误返回出去——调用方拿到错误时后台已经被按住。
		// 不等（CancelHandle.Wait 是阻塞的，会把调用方挂在这儿）；也不用取消
		// 错误替换原错误：原错误才是调用方要的诊断信息。
		cancelFn(adk.WithAgentCancelMode(adk.CancelImmediate))
		werr := err
		// 预算耗尽 vs 上游故障：前者是配置配小了，后者是模型/网关/工具故障，重跑
		// 策略不同（agent#60）。判据是**成因分类**：eino 拒绝预算外的下一次模型
		// 调用时以公开哨兵 adk.ErrExceedMaxIterations 报错，错误链 errors.Is 可判；
		// 此前用「数出来的 assistant 消息数 >= 预算」——但数到 budget 恰好说明末轮
		// 模型已发 tool_calls，随后的工具执行失败（MCP 超时/ToolsNode 报错）同样
		// 满足该计数，被误标成预算耗尽会把消费方引向「调大预算重跑」（agent#88：
		// 重放整轮采集放大成本、掩盖真实根因）。
		if errors.Is(err, adk.ErrExceedMaxIterations) || h.modelCalls > budget {
			werr = &iterationBudgetError{err: err}
		}
		// 运行错误（迭代耗尽/LLM 调用失败等）同样携带末轮思考——重试侧救回的
		// 数据源不限于「终稿缺失」形态（迭代耗尽时分析往往已大部分完成）。
		return "", &runError{err: werr, lastReasoning: h.lastReasoning}
	}
	// 直接返回形态采纳（eino v0.9.24 adk.SetToolReturnDirectly）：干净结束
	// 且末条消息为 tool 结果 ⇒ 工具请求了「结果直接作为终稿」。结果原文即
	// 终稿（不经模型总结）；空结果按空终稿口径走 finalMissingError(true)。
	// 判据成立的排他性：正常流程 tool 之后必有下一轮模型调用（assistant
	// 终稿或调用失败/迭代耗尽走错误路径），不会以「末条=tool 消息」干净收场。
	// 判据只看末条消息角色（lastWasTool），不看结果文本是否为空：空/仅空白
	// 工具结果同样是直接返回形态，须落入下方 TrimSpace 判空的 EmptyContent=
	// true 口径（agent#245/#246：此前用 lastToolText != "" 当判据，空结果被
	// 挡掉后误报「未产出最终文本」）。EventText 与 assistant 终稿同口径——
	// 仅非空文本外发。
	if !h.sawFinal && h.lastWasTool {
		h.sawFinal = true
		h.finalText = h.lastToolText
		if h.onEvent != nil && h.finalText != "" {
			h.onEvent(Event{Type: EventText, Text: h.finalText})
		}
	}
	if !h.sawFinal {
		return "", h.finalMissingError(false)
	}
	if strings.TrimSpace(h.finalText) == "" {
		return "", h.finalMissingError(true)
	}
	return h.finalText, nil
}

// finalMissingError 构造终稿缺失错误（agent#148）：Iterations 报**实际模型
// 调用数** h.modelCalls，而不是配置预算 budget——流提前断/空终稿时实际只跑了
// 1~3 次，报 budget=12 会让排障者按「12 轮都没出终稿」查模型行为，掩盖传输面
// 的真正根因。
func (h *reactHandler) finalMissingError(emptyContent bool) *FinalMissingError {
	return &FinalMissingError{EmptyContent: emptyContent, Iterations: h.modelCalls, LastReasoning: h.lastReasoning}
}

// FinalMissingError 终稿缺失错误（可重试形态）：迭代耗尽未出口（EmptyContent=false）
// 或最终消息正文为空（EmptyContent=true——推理型模型把终稿只写进思考过程的形态，
// 2026-10-13 bianque kylin-insight 实弹：qwen3.8-flash 12.7k 字分析全在 reasoning，
// content 空 → 整程重跑 32 次只读调用重放）。携带最后一段思考片段供重试侧救回：
// 分析已完成时重试查询附上存档，模型直接产出终稿，不再从头重放工具采集。
type FinalMissingError struct {
	EmptyContent bool
	// Iterations 实际发生的模型调用次数（不是配置的 MaxIterations 预算；
	// agent#148：流提前断时旧实现报预算，错误文案把排障引向「模型耗费了
	// 全部轮次」而非传输面根因）。
	Iterations    int
	LastReasoning string // 最后一轮 assistant 消息的 reasoning_content（可能为空）
}

func (e *FinalMissingError) Error() string {
	if e.EmptyContent {
		return fmt.Sprintf("agentrun: agent 最终答复为空（iterations=%d）", e.Iterations)
	}
	return fmt.Sprintf("agentrun: agent 未产出最终文本（iterations=%d）", e.Iterations)
}

// runError run 运行错误的思考携带包装：Error()/Unwrap() 逐字透传原错误（既有
// errors.Is/文案消费方零感知），仅对重试侧多暴露末轮思考片段（lastReasoningOf）。
type runError struct {
	err           error
	lastReasoning string
}

func (e *runError) Error() string { return e.err.Error() }
func (e *runError) Unwrap() error { return e.err }

// lastReasoningOf 从运行错误提取末轮思考片段（两种载体都认；无载体/无思考返回空）。
func lastReasoningOf(err error) string {
	var fme *FinalMissingError
	if errors.As(err, &fme) {
		return fme.LastReasoning
	}
	var re *runError
	if errors.As(err, &re) {
		return re.lastReasoning
	}
	return ""
}

// salvageCapRunes 思考存档进重试查询的上限（24k rune ≈ 12k token：完整保留常见
// 终稿级思考，防失控长链撑爆重试上下文）。
const salvageCapRunes = 24000

// salvageSection 失败重试的救回段：把首跑末轮思考附进重试查询。重试是全新上下文，
// 不带存档时模型只能从头重采集——而失败形态（终稿只写进思考/迭代耗尽/中途调用
// 失败）下既有分析多半已可复用。文案不预设失败原因，由模型按存档完备度自行决定
// 直接产出还是少量补采。
func salvageSection(reasoning string) string {
	r := []rune(reasoning)
	suffix := ""
	if len(r) > salvageCapRunes {
		reasoning = string(r[:salvageCapRunes])
		suffix = "\n（思考片段超长已截断）"
	}
	return "\n\n【上轮思考存档】上轮运行未能正常完成（未产出有效最终答复）。以下是上轮最后一段思考片段" +
		"——若其中的证据与分析已足以支撑结论，请直接据此产出最终答复，不要从头重跑工具采集；" +
		"仅当关键事实确实缺失时才补少量调用：\n" + reasoning + suffix
}

// reactHandler ReAct 事件流消费：工具声明/结果/思考/最终答复分路派发。
type reactHandler struct {
	ctx       context.Context
	onEvent   func(Event)
	onUsage   func(context.Context, Usage)
	finalText string
	sawFinal  bool
	// lastReasoning 最后一轮 assistant 消息的思考片段（终稿缺失救回的数据源：
	// FinalMissingError 携带它供重试侧附档，见 salvageSection）。
	lastReasoning string
	// lastToolText 最后一条 tool 结果消息的原文——直接返回形态
	// （adk.SetToolReturnDirectly，eino v0.9.24+）的终稿数据源：工具执行中
	// 请求直接返回时，运行在工具结果后自然终止，终稿=结果原文（不经模型
	// 总结）。正常流程 tool 之后必有下一轮模型调用（assistant 终稿或错误
	// 路径），干净结束 + 末条为 tool 消息 ⇒ 直接返回形态的唯一判据。
	lastToolText string
	// lastWasTool 末条消息是否为 tool 结果消息：直接返回形态的判据事实位。
	// 不能用 lastToolText 是否为空代替（agent#245/#246：空/仅空白工具结果
	// 同样是直接返回形态，应走 EmptyContent=true 的「最终答复为空」口径）。
	// tool 结果消息置 true；assistant 消息（tool_calls 调用轮/终稿）置 false。
	lastWasTool bool
	// modelCalls 收到的 assistant 消息数 = 模型调用次数（一轮生成一条）。
	// MaxIterations 计的就是这个量（agent#60）。它**不再单独**当「预算是否耗尽」
	// 的判据（agent#88：数到 budget 只说明末轮模型已发 tool_calls，随后的工具
	// 失败同样满足该计数）——预算耗尽以 eino 哨兵 ErrExceedMaxIterations 分类，
	// 计数仅保留防御判据（异常超出预算仍打标）。
	modelCalls int
}

func (h *reactHandler) handle(mv *adk.MessageVariant) error {
	if mv == nil {
		return nil
	}
	// 流式消息：先消费分片流发增量事件（真流式观测面），收流后以完整消息走下方
	// 既有派发逻辑——tool_calls 派发/终稿判定/最终文本事件语义与关流时完全一致。
	if mv.IsStreaming && mv.MessageStream != nil {
		// 起点：本轮模型流交付时刻（拿到流即计）。终点在收流 concat 完成后取。
		start := time.Now()
		full, err := h.streamDeltas(mv)
		if err != nil {
			return err
		}
		// 本次流式尝试被 ADK 内置重试/failover 拒绝收口（streamDeltas 的
		// *adk.WillRetryError 路径返回 (nil, nil)，agent#235/#248）：残缺尝试的
		// 消息丢弃，后续重试/切备模型的新事件随后到达。判空必须先于
		// full.ResponseMeta 解引用——否则 OnUsage 与 ModelRetryConfig/
		// ModelFailoverConfig 同时启用时，mid-stream 失败（可恢复）会被 nil 指针
		// panic 升级成整 Run 崩溃（agent#248）。
		if full == nil {
			return nil
		}
		durationMS := time.Since(start).Milliseconds()
		mv.Message = full
		mv.IsStreaming = false
		mv.MessageStream = nil
		// 流式用量（OnUsage）：callbacks OnEnd 在流式下拿不到 TokenUsage（StreamReader
		// 无法在回调侧消费），concat 后 ResponseMeta 自带——每轮一次，非流式不触发。
		if h.onUsage != nil && full.ResponseMeta != nil && full.ResponseMeta.Usage != nil {
			u := full.ResponseMeta.Usage
			h.onUsage(h.ctx, Usage{
				PromptTokens:     u.PromptTokens,
				CachedTokens:     u.PromptTokenDetails.CachedTokens,
				CompletionTokens: u.CompletionTokens,
				ReasoningTokens:  u.CompletionTokensDetails.ReasoningTokens,
				TotalTokens:      u.TotalTokens,
				FinishReason:     full.ResponseMeta.FinishReason,
				DurationMS:       durationMS,
			})
		}
	}
	if mv.Message == nil {
		return nil
	}
	// 工具结果消息：外发 tool_result 事件（观测/进度展示需要工具返回）。
	// 工具名直接读消息自带的 ToolName——eino 的 ToolsNode 与 adk 工具包装
	// 在构造 tool 结果消息时恒填 schema.WithToolName（含 UnknownToolsHandler
	// 兜底路径），不再自维护 id→name 回填 map（此前两 handler 各一份，
	// 流式窗口内还依赖 assistant 声明先到）。
	if mv.Role == schema.Tool {
		h.lastToolText = mv.Message.Content
		h.lastWasTool = true
		if h.onEvent != nil {
			h.onEvent(Event{Type: EventToolResult, CallID: mv.Message.ToolCallID,
				Tool: mv.Message.ToolName, Text: mv.Message.Content})
		}
		return nil
	}
	if mv.Role != schema.Assistant {
		return nil
	}
	// 一条 assistant 消息 = 一次模型调用（流式在收流 concat 后只走一遍这里）
	h.modelCalls++
	// 末条消息不再是 tool 结果（调用轮或终稿）——直接返回判据事实位复位。
	h.lastWasTool = false
	// 思考过程先于动作/答复（同一 assistant 消息内 reasoning_content 先产出）；
	// 末轮思考留存供终稿缺失救回（不依赖 onEvent 是否装配）。
	if mv.Message.ReasoningContent != "" {
		h.lastReasoning = mv.Message.ReasoningContent
		if h.onEvent != nil {
			h.onEvent(Event{Type: EventReasoning, Text: mv.Message.ReasoningContent})
		}
	}
	// ReAct 出口判定：assistant 且无 tool_calls 即最终答复——
	// 空内容也记录（部分推理型模型会有空最终消息），错误文案区分"空答复"与"没答复"
	if len(mv.Message.ToolCalls) == 0 {
		h.sawFinal = true
		h.finalText = mv.Message.Content
		if h.onEvent != nil && h.finalText != "" {
			h.onEvent(Event{Type: EventText, Text: h.finalText})
		}
		return nil
	}
	// 中间过程：tool_calls 声明 → 工具调用事件（含参数与原生 ID，观测面需要看到调用命令并精确配对）
	if h.onEvent != nil {
		for _, tc := range mv.Message.ToolCalls {
			h.onEvent(Event{Type: EventToolCall, CallID: tc.ID, Tool: tc.Function.Name, Args: tc.Function.Arguments})
		}
	}
	return nil
}

// streamDeltas 消费流式消息：assistant 的思考/正文以 *_delta 增量事件逐分片外发；
// 携带 tool_calls 分片的正文不外发（那是调用轮的片段拼接，非可读答复；其前导正文
// 分片不携带 tool_calls，会先行外发）。tool 角色结果流不外发增量，静默收流。
// 返回 concat 后的完整消息，交回既有完整消息逻辑。
func (h *reactHandler) streamDeltas(mv *adk.MessageVariant) (*schema.Message, error) {
	// eino 契约（schema/stream.go）：「the reader must be closed exactly once
	// (whether the loop finishes normally or exits early via break or return)」，
	// 且 Close 不幂等（裸 Pipe 流 double-close 会 panic）。此前只有 Recv 错误
	// 路径关流——干净 EOF break、零分片与 concat 错误 return 三条路径全漏
	// （oagentkit/agent#77，与 llm#80 同缺陷形态，llm v0.21.0 发版注记点名
	// 移交本仓）。ADK 事件流是 Copy 扇出的子副本——子流不 Close，父流
	// closedNum 永不收口，上游生产者 goroutine 挂死在 Send 上。defer +
	// sync.Once：EOF/错误/取消/panic 全部退出路径恰好关一次——once 兜住
	// Close 不幂等（Recv 错误路径不再手动关），defer 兜住 panic 路径。
	var closeOnce sync.Once
	sr := mv.MessageStream
	defer func() { closeOnce.Do(func() { sr.Close() }) }()
	var chunks []*schema.Message
	for {
		chunk, err := sr.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			// ADK 内置 retry/failover（agent#235）：被拒绝/失败的尝试在事件副本流
			// 尾部以 *adk.WillRetryError 收口（流中错误有 ErrStr/RetryAttempt，
			// ShouldRetry 质量拒绝则经 WithOnEOF 注入）。这不是终态错误——下一轮
			// 尝试的新事件随后到达。此处只映射为 EventAttemptRetry 观测事件并
			// 丢弃本次尝试的残缺消息（返回 nil 消息 ⇒ handle 跳过，不计 modelCalls）。
			var willRetry *adk.WillRetryError
			if errors.As(err, &willRetry) {
				if h.onEvent != nil {
					h.onEvent(Event{Type: EventAttemptRetry, Text: fmt.Sprintf("模型调用尝试 #%d 被拒绝/失败，将重试或切换: %s", willRetry.RetryAttempt, willRetry.ErrStr)})
				}
				return nil, nil
			}
			return nil, fmt.Errorf("agentrun: 流式消息接收失败: %w", err)
		}
		if chunk == nil {
			continue
		}
		chunks = append(chunks, chunk)
		if h.onEvent == nil || mv.Role != schema.Assistant {
			continue
		}
		if chunk.ReasoningContent != "" {
			h.onEvent(Event{Type: EventReasoningDelta, Text: chunk.ReasoningContent})
		}
		if chunk.Content != "" && len(chunk.ToolCalls) == 0 {
			h.onEvent(Event{Type: EventTextDelta, Text: chunk.Content})
		}
	}
	if len(chunks) == 0 {
		// 零分片成因区分（oagentkit/agent#46）：Recv 循环只在 err!=nil 时提前
		// 返回——走到这里说明流是**干净 EOF 即断**（连接开即断/网关瞬断），
		// 与「模型真空答复」（有响应帧、内容为空）是两类成因。瞬断此前被
		// 合并成空成功形态，下游据「空内容」触发整程重试重放工具采集——
		// 传输故障被放大成完整重放。此处显式上抛走生成重试；真空答复
		// （有分片但内容空）仍走下方合并形态。
		return nil, fmt.Errorf("agentrun: 流式读取零分片（传输/网关侧断流，非模型空答复）")
	}
	full, err := schema.ConcatMessages(chunks)
	if err != nil {
		return nil, fmt.Errorf("agentrun: 流式消息合并失败: %w", err)
	}
	return full, nil
}

// drainEvents ADK 事件流消费骨架（run 与 PlanAndExecute 共用）：迭代 → 空事件跳过 →
// 事件错误包装中止 → 非消息输出跳过 → 业务处理交给 handle（返回错误同样中止上抛）。
// 底层事件通道是 UnboundedChan（生产者不阻塞），提前返回不会泄漏。
func drainEvents(iter *adk.AsyncIterator[*adk.AgentEvent], errKind string, handle func(mv *adk.MessageVariant) error) error {
	return drainEventsFull(iter, errKind, func(event *adk.AgentEvent) error {
		if event.Output == nil || event.Output.MessageOutput == nil {
			return nil
		}
		return handle(event.Output.MessageOutput)
	})
}

// drainEventsFull drainEvents 的整事件形态（P&E 消费 BreakLoop 等非消息事件）。
func drainEventsFull(iter *adk.AsyncIterator[*adk.AgentEvent], errKind string, handle func(event *adk.AgentEvent) error) error {
	for {
		event, ok := iter.Next()
		if !ok {
			return nil
		}
		if event == nil {
			continue
		}
		if event.Err != nil {
			return fmt.Errorf("agentrun: %s 事件错误: %w", errKind, event.Err)
		}
		if err := handle(event); err != nil {
			return err
		}
	}
}
