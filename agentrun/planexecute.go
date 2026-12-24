// Plan-and-Execute 编排样板（架构模式 3）：封装 eino adk prebuilt/planexecute 的
// 三件套（Planner / Executor / Replanner）——Planner 把目标拆解为分步计划，
// Executor 带工具执行单步，Replanner 评估进度决定"完成任务"或"修订计划"，
// "执行→重规划"循环直至收敛。
//
// 与 ReAct（agentrun.Run）的分工：ReAct 适合"边想边做"的短链路任务；P&E 适合
// 目标明确、步骤可预规划的长链路任务（计划先行，每步执行结果可审计）。
// 需要定制 Planner/Replanner 提示词或输入整形时，直接使用 eino planexecute 原语。
package agentrun

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/adk"
	planexecute "github.com/cloudwego/eino/adk/prebuilt/planexecute"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/oagentkit/llm"
)

// PlanExecuteConfig Plan-and-Execute 运行配置。
type PlanExecuteConfig struct {
	// Planner 规划模型（须支持 tool calling——eino-ext openai ChatModel 均满足）。
	// 计划结构经默认 Plan ToolInfo 以 tool-calling 形态强制产出。
	Planner model.ToolCallingChatModel
	// Replanner 重规划/完成判定模型（须支持 tool calling；空 = 复用 Planner
	// 模型——eino planexecute.Config 的 Replanner 是必填项，agentrun 在此
	// 兜底装配。生产可配更便宜的模型跑判定）。
	Replanner model.ToolCallingChatModel
	// Executor 执行模型（带工具时同样须支持 tool calling）。
	Executor model.ToolCallingChatModel
	// Tools 执行器可用工具（nil = 纯推理执行）。
	Tools []tool.BaseTool
	// ToolAliases 工具**名别名**表（可选）：语义同 Config.ToolAliases——
	// 键=规范名（`tool.Info().Name`，MCP 场景为 `server.工具名`），
	// 值=别名配置；模型用别名调用时解析回规范名。
	// MCP 暴露名带 server 命名空间、模型常发裸名 ⇒ 不注册别名则该步整步失败
	// （eino 报 `tool ... not found in toolsNode indexes`）。
	// nil/空=零行为（存量路径不变）。
	ToolAliases map[string]compose.ToolAliasConfig
	// UnknownToolsHandler 幻觉工具兜底（可选）：语义同 Config.UnknownToolsHandler——
	// 模型调用不存在的工具时由它接管，返回的字符串作为该次调用的结果回给模型。
	// nil/空=零行为（存量路径不变：eino 侧未设时直接报错）。
	UnknownToolsHandler func(ctx context.Context, name, input string) (string, error)
	// RetryAfterMutation 变更类工具已执行后仍允许整体重试（语义与 Config.RetryAfterMutation
	// 一致；默认 false=守卫生效：首轮调过变更类工具后失败不再整程重跑——计划重来
	// 一遍会重复执行首轮已真机生效的变更类工具，重复副作用风险，如实上抛交调用方
	// 降级）。只读/幂等工具场景可置 true 恢复无条件重试。
	RetryAfterMutation bool
	// NonMutatingTools 工具名豁免集（语义与 Config.NonMutatingTools 一致）：表内
	// 工具即使命中动词段启发式也不计变更类。nil/空=零行为（纯启发式）。
	NonMutatingTools map[string]bool
	// MutabilityClassifier 显式变更性判定（语义与 Config.MutabilityClassifier 一致；
	// nil=不启用）：非空时整体接管 IsMutatingTool 启发式与 NonMutatingTools 豁免集
	// ——返回 true 计变更类。
	MutabilityClassifier func(name string) bool
	// MaxSteps "执行-重规划"循环上限（默认 10）。
	MaxSteps int
	// PlannerInstruction 追加给规划器的约束/背景（可空；经输入整形注入，
	// 不覆盖 planexecute 默认的计划格式提示词）。
	PlannerInstruction string
}

// PlanExecuteResult 运行结果。
type PlanExecuteResult struct {
	// Text 最终答复（Replanner 判定任务完成时产出）——与 acpx.RunResult.Text、
	// reflection.RefineResult.Text 同词表。
	Text string
}

// PlanAndExecute 运行 Plan-and-Execute。
//
// 事件出口（agent#201）：opts 与 Run 入口同构（WithOnEvent 过程事件 / WithRetry
// 失败回喂重试一次）。P&E 是同包第二编排入口，此前**零事件出口**——长链路任务
// （默认 MaxSteps=10，每步 planner+executor+replanner 多次模型调用）跑几分钟
// 宿主看不到任何进度信号；事件出口就绪后，重试路径才接得上 SideEffectTracker
// （它依赖事件里的工具调用）。
//
// 事件映射（新增 plan/replan 两型，执行器走既有词表）：
//
//	EventPlan       规划器产出的计划（Text = 计划 JSON）
//	EventReplan     重规划器产出的修订计划（Text = 计划 JSON）
//	EventToolCall   执行器的工具调用声明
//	EventToolResult 执行器的工具结果
//	EventReasoning  执行器的思考
//	EventText       终稿（成功收尾时**一次**；执行器每步的收束正文不外发——
//	                步骤产出已由工具调用/结果覆盖，EventText 保持「终稿」单义，
//	                与 Run 路径「EventText = 终稿」同义）
//
// 计量出口：**不新增第二份计量通道**——P&E 恒非流式，计量与 Run 的非流式路径
// 同口径（经 llm 的 callbacks 计量面采集）；Run 式的 Config.OnUsage 是**流式专用**
// （流式下 callbacks 拿不到 usage），对本入口不适用。
//
// WithRetry 语义与 Run 一致：retryQuery **完整替换** goal（不是追加）；
// 副作用守卫与限流退避门控同 runWithRetry——首轮已调用变更类工具（判定输入
// 经 NonMutatingTools/MutabilityClassifier 校正）后不整程重跑，除非
// RetryAfterMutation=true；429 的 Retry-After 建议仅限流失败采信（超钳制
// 不重跑）。与 Run 的一处刻意差异：无「思考救回」——P&E 的错误形态
// （planner/executor/replanner 裸 error）不携带末轮思考，无从救回。
func PlanAndExecute(ctx context.Context, cfg PlanExecuteConfig, goal string, opts ...RunOption) (*PlanExecuteResult, error) {
	var o runOpts
	for _, opt := range opts {
		opt(&o)
	}
	if cfg.Planner == nil || cfg.Executor == nil {
		return nil, fmt.Errorf("agentrun: Planner/Executor 不能为空")
	}
	maxSteps := maxStepsOr(cfg.MaxSteps)

	// Retry-After sink（与 runWithRetry 同口径）：传输层捕获 429 服务端建议供
	// 重跑前的等待决策；sink 不随尝试清除，门控归下面的重试分支。
	ctx = llm.WithRetryAfterSink(ctx)
	// 副作用守卫（与 runWithMeta 同机制）：首轮事件经 tracker 观测，重跑前判
	// 「首轮已调过变更类工具」——否则计划重来一遍会把首轮已真机生效的变更类
	// 工具整程重放（邮件重发/部署重跑）。
	tracker := SideEffectTracker{exempt: cfg.NonMutatingTools, classifier: cfg.MutabilityClassifier}
	res, err := planExecuteOnce(ctx, cfg, maxSteps, goal, tracker.Wrap(o.onEvent))
	if err != nil && o.retryQuery != "" {
		if t := tracker.MutatingTool(); t != "" && !cfg.RetryAfterMutation {
			return nil, mutationSkipErr(t, err)
		}
		// 服务端退避建议优先（与 runWithRetry 同门控同钳制）：仅限流失败采信，
		// 超钳制（>5min）返回首轮错误交调用方/failover 处置，不原地白等。
		if llm.IsRateLimitError(err) {
			if hint := llm.RetryAfterFrom(ctx); hint > 0 {
				if wait := llm.SelectRetryDelay(0, hint); wait > 0 {
					if werr := waitCtx(ctx, wait); werr != nil {
						return nil, werr
					}
				} else {
					return nil, err
				}
			}
		}
		// 失败回喂重试：整程重跑（计划重来一遍），retryQuery 完整替换 goal。
		// 留痕事件与 Run 同型（EventAttemptRetry）——时间线上不出现「两段近似
		// 重复的环节」而无解释。
		if o.onEvent != nil {
			o.onEvent(Event{Type: EventAttemptRetry, Text: err.Error()})
		}
		res, err = planExecuteOnce(ctx, cfg, maxSteps, o.retryQuery, o.onEvent)
	}
	if err != nil {
		return nil, err
	}
	if o.onEvent != nil {
		o.onEvent(Event{Type: EventText, Text: res.Text})
	}
	return res, nil
}

// planExecuteOnce 单次 P&E 执行：装配 → 跑 → drain 事件 → 定稿。
func planExecuteOnce(ctx context.Context, cfg PlanExecuteConfig, maxSteps int, goal string, onEvent func(Event)) (*PlanExecuteResult, error) {
	pe, err := buildPlanExecute(ctx, cfg, maxSteps)
	if err != nil {
		return nil, err
	}

	// 取消句柄：同 Run 路径——ADK 事件通道无界，drain 提前返回错误后后台那次
	// 运行会继续调模型/跑工具；错误路径上在返回错误之前把它叫停。
	cancelOpt, cancelFn := newRunCancel()
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: pe, EnableStreaming: false})
	iter := runner.Query(ctx, goal, cancelOpt)

	// 完成判定走框架信号（第十轮落地）：replanner respond 命中时 eino ADK
	// 发 BreakLoopAction（runLoop 转发上抛、图内唯一发射源）——此前用
	// unwrapRespond 内容嗅探，executor 步骤输出恰为 {"response":...} JSON
	// 形态时会被误认（MaxSteps 耗尽时中间步骤输出被当最终答复静默返回）。
	// 信封解包降级为格式还原：drain 结束后对流末 assistant 做一次。
	//
	// ⚠️ 只看流末一个（不扫全部消息）是刻意的：扫全部会把中间步骤的
	// {"response":...} 输出认成终稿。代价是「流末恰好不是信封」时拿不到信封，
	// 那种情况按纯文本终稿处理（agent#58）。
	h := &planEventHandler{onEvent: onEvent, toolCalled: map[string]string{}}
	err = drainEventsFull(iter, "plan-execute", h.handle)
	if err != nil {
		// 先叫停后台 ADK 运行，再把错误返回出去（不等、不替换原错误）。
		cancelFn(adk.WithAgentCancelMode(adk.CancelImmediate))
		return nil, err
	}
	if !h.sawRespond {
		return nil, fmt.Errorf("agentrun: plan-execute 未产出最终答复（max_steps=%d，replanner 未判定完成）", maxSteps)
	}
	// 非信封形态是合法的终稿（agent#58）：`respond` 是**期望**的收尾方式，
	// 不是唯一方式——模型直接给纯文本答复是常见形态，此时 sawRespond 已为真
	// （任务确实完成），而旧实现把「没嗅到信封」当成「信封异常」整轮失败，
	// 把已经跑完的全部结果丢掉上抛错误。
	//
	// 空文本是另一回事：那是真的没有终稿，得单独报（且不能报成「信封异常」，
	// 那句话会把人指向错误的排查方向）。判空取**解包后**的答案——信封里装
	// 空白（`{"response":"   "}`）同样是没给答案，只判原文会把它当成非空终稿
	// 原样返回一串空白。
	answer := unwrapRespond(h.lastAssistant)
	if strings.TrimSpace(answer) == "" {
		return nil, fmt.Errorf("agentrun: plan-execute 未产出终稿（max_steps=%d，最终答复为空）", maxSteps)
	}
	return &PlanExecuteResult{Text: answer}, nil
}

// P&E 内部 agent 名（eino adk/prebuilt/planexecute 的 agent 名）——事件面按
// 产出方分派：规划器=计划、重规划器=修订计划或终稿。
const (
	planAgentName   = "planner"
	replanAgentName = "replanner"
)

// planEventHandler P&E 事件消费：终稿判定（lastAssistant/sawRespond）+ 三路产出
// 的观测面映射（agent#201）。
//
// 终稿判定口径与既有实现**逐字一致**（计划 JSON / 步骤收束正文 / respond 信封
// 都经 lastAssistant 这一个口子，末条为准）——本次只加事件出口，不改判定。
type planEventHandler struct {
	onEvent    func(Event)
	toolCalled map[string]string // tool_call id → 工具名（回填 tool_result）
	// lastAssistant 末条「assistant 且无工具调用且正文非空」的消息正文（终稿候选）。
	lastAssistant string
	// sawRespond 是否收到框架的 BreakLoop 信号（replanner 判定完成）。
	sawRespond bool
}

// handle 消费一个 ADK 事件。
func (h *planEventHandler) handle(event *adk.AgentEvent) error {
	// 框架信号：replanner 判定完成（BreakLoop）——终稿判定与事件面共用它。
	if event.Action != nil && event.Action.BreakLoop != nil {
		h.sawRespond = true
		return nil
	}
	if event.Output == nil || event.Output.MessageOutput == nil {
		return nil
	}
	mv := event.Output.MessageOutput
	if mv.Message == nil {
		return nil
	}
	// 工具结果消息：回填工具名（配对依据是原生调用 ID）。
	if mv.Role == schema.Tool {
		if h.onEvent != nil {
			h.onEvent(Event{Type: EventToolResult, CallID: mv.Message.ToolCallID,
				Tool: h.toolCalled[mv.Message.ToolCallID], Text: mv.Message.Content})
		}
		return nil
	}
	if mv.Role != schema.Assistant {
		return nil
	}
	// 工具调用声明（执行器）：记 id→工具名（回填 tool_result 用）并外发。
	for _, tc := range mv.Message.ToolCalls {
		h.toolCalled[tc.ID] = tc.Function.Name
		if h.onEvent != nil {
			h.onEvent(Event{Type: EventToolCall, CallID: tc.ID, Tool: tc.Function.Name, Args: tc.Function.Arguments})
		}
	}
	if len(mv.Message.ToolCalls) > 0 {
		return nil
	}
	// 无工具调用的 assistant 正文：终稿候选（口径同既有实现）+ 按产出方分派。
	content := mv.Message.Content
	if content == "" {
		return nil
	}
	h.lastAssistant = content // 只缓存：drain 结束后才定稿
	switch event.AgentName {
	case planAgentName:
		h.emit(Event{Type: EventPlan, Text: content})
	case replanAgentName:
		// 重规划器：产出修订计划或终稿（respond 信封）。终稿在收尾处按
		// EventText 外发（一次），这里不重复外发。
		if !isRespondEnvelope(content) {
			h.emit(Event{Type: EventReplan, Text: content})
		}
	}
	// 执行器的步骤收束正文：不外发——步骤产出已由工具调用/结果覆盖，
	// EventText 保持「终稿」单义（与 Run 路径同义）。
	return nil
}

// emit 外发事件（回调为空时零行为）。
func (h *planEventHandler) emit(ev Event) {
	if h.onEvent != nil {
		h.onEvent(ev)
	}
}

// isRespondEnvelope 判断文本是否是 eino respond 工具的信封（{"response":"..."}）。
//
// 判据是「信封键存在」而不是「载荷非空」（与 unwrapRespond 同口径）：空载荷
// （{"response":""}）同样是信封——否则空终稿会被误判成「修订计划」。
func isRespondEnvelope(s string) bool {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &envelope); err != nil {
		return false
	}
	_, ok := envelope["response"]
	return ok
}

// buildPlanExecute 装配 Planner/Executor/Replanner 并组合成 ADK planexecute。
func buildPlanExecute(ctx context.Context, cfg PlanExecuteConfig, maxSteps int) (adk.ResumableAgent, error) {
	planner, err := planexecute.NewPlanner(ctx, plannerConfig(cfg))
	if err != nil {
		return nil, fmt.Errorf("agentrun: 构造 Planner 失败: %w", err)
	}
	executor, err := planexecute.NewExecutor(ctx, &planexecute.ExecutorConfig{
		Model: cfg.Executor,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools:               cfg.Tools,
				ToolAliases:         cfg.ToolAliases,
				UnknownToolsHandler: cfg.UnknownToolsHandler,
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("agentrun: 构造 Executor 失败: %w", err)
	}

	// eino planexecute.Config 的 Replanner 必填（无默认构造）——agentrun 兜底
	// 装配：未显式配置时复用 Planner 模型（v0.10.13 前此处漏传 Replanner，
	// v0.8.0 起该 API 实际不可用，零测试掩盖）。
	replannerModel := cfg.Replanner
	if replannerModel == nil {
		replannerModel = cfg.Planner
	}
	replanner, err := planexecute.NewReplanner(ctx, &planexecute.ReplannerConfig{
		ChatModel: replannerModel,
	})
	if err != nil {
		return nil, fmt.Errorf("agentrun: 构造 Replanner 失败: %w", err)
	}

	return planexecute.New(ctx, &planexecute.Config{
		Planner:       planner,
		Executor:      executor,
		Replanner:     replanner,
		MaxIterations: maxSteps,
	})
}

// plannerConfig 装配 Planner 配置。GenInputFn 仅在调用方带 PlannerInstruction
// 时设置：eino 的 defaultGenPlannerInputFn（PlannerPrompt.Format——完整规划
// 方法论与格式要求）仅在 nil 时生效，恒传非 nil 会把它整体丢弃（规划器裸奔，
// v0.10.29 审计修复）。带指令时在默认提示词之前追加调用方约束——兑现
// 「追加注入、不覆盖格式提示词」的文档承诺。
func plannerConfig(cfg PlanExecuteConfig) *planexecute.PlannerConfig {
	plannerCfg := &planexecute.PlannerConfig{ToolCallingChatModel: cfg.Planner}
	if cfg.PlannerInstruction == "" {
		return plannerCfg
	}
	instr := cfg.PlannerInstruction
	plannerCfg.GenInputFn = func(ctx context.Context, userInput []adk.Message) ([]adk.Message, error) {
		base, err := planexecute.PlannerPrompt.Format(ctx, map[string]any{"input": userInput})
		if err != nil {
			return nil, err
		}
		return append([]adk.Message{schema.SystemMessage(instr)}, base...), nil
	}
	return plannerCfg
}

// unwrapRespond 解包 eino respond 工具调用的 {"response":"..."} 信封；
// 非该形态原样返回。
//
// 判据是「信封键存在」而不是「载荷非空」：旧实现要求 probe.Response != ""，
// 于是 {"response":""} 不被解包、原样把 JSON 文本当成终稿交出去——「空终稿」
// 因此永远识别不出来（agent#58）。
func unwrapRespond(s string) string {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &envelope); err != nil {
		return s
	}
	raw, ok := envelope["response"]
	if !ok {
		return s
	}
	var resp string
	if err := json.Unmarshal(raw, &resp); err != nil {
		return s
	}
	return resp
}

func maxStepsOr(n int) int {
	if n > 0 {
		return n
	}
	return 10
}
