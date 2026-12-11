// Package msg —— Agent 与模型之间的**中立消息数据面**（agent#193 大档
// 落地件，goagent-runtime ADR-0021 修订 ADR-0003/0009 的类型面归属）。
//
// # 为什么这个面在本仓
//
// 同一语义形状此前在家族里长了四份（chat.Message / agentrun.Usage /
// acpx.Usage / externalharness.Usage，Cached/Reasoning 字段有无已在分叉，
// 实测见 agent#193）——交换格式住在某个装配层的后果就是只增不减的分叉。
// 数据面归执行语义的家：tools（tier2）可依赖本仓、runtime 已依赖本仓，
// 消费面全通；kernel 纪律「内核不调 LLM」不沾，textx（tier0）不迁。
//
// # 边界（ADR-0021 写死的四条）
//
//   - 本包是**传输词与数据形状**：Role/DeltaKind 是与主流 chat API 同形的
//     传输词，**不是事件词表**——事件词表冻结在宿主入口（ADR-0011），本包
//     不定义任何事件类型常量；
//   - 模型调用**接口**（窄接口 Chat 方法）不归本包——接缝判据归宿主
//     （goagent-runtime ADR-0003：chat.Model 是唯一模型接缝），本包只供形状；
//   - 域形状保留：成本（acpx）、int64 计量（externalharness）、耗时/结束
//     原因（agentrun）是域关切，跨面消费时对译到本包 Usage，不强行合一；
//   - 本包零依赖（stdlib only）——形状与算法不背任何 SDK。
//
// 生命周期: Experimental（新立包，消费方打磨后随家族纪律定级）。
package msg

// 消息角色词表（与主流 chat API 同形；本包不解释语义，只做传输）。
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// ToolCall 模型请求的一次工具调用。
type ToolCall struct {
	// ID 本次调用的标识——**编排侧铸造**（不是模型编的），
	// 它同时是副作用幂等键的原材料：恢复重放时同一调用必须带同一 ID。
	ID string
	// Name 工具名（pipeline 注册表查它）。
	Name string
	// Arguments JSON 文本，原样传给工具的 Handler。
	Arguments string
}

// Message 一轮对话中的一条消息。
type Message struct {
	Role    string
	Content string
	// ToolCalls assistant 消息携带的工具调用请求。
	ToolCalls []ToolCall
	// ToolCallID tool 消息回填时对应的调用 ID。
	ToolCallID string
}

// ToolSpec 暴露给模型的工具面（描述 + 参数模式 + 变更性声明）。
type ToolSpec struct {
	Name        string
	Description string
	// Parameters JSON Schema 文本；空串 = 不声明参数模式。
	Parameters string
	// Mutating 变更性声明（可选）：true = 变更类（非幂等，重跑会重复施加
	// 副作用）、false = 只读/幂等；nil = **未声明**（消费方回落各自的启发式
	// 判据，如 agentrun 的动词词表）。
	//
	// 为什么要有这个字段（agent#205）：变更性判据此前只有「工具名动词启发式」
	// 一条路——跨语言工具名、含动词却只读的名字（get_or_create）、复合名都会
	// 漂，而漏判的方向是**重复施加副作用**（邮件重发/资金重复转账）。工具
	// 自己知道它改不改变世界，声明比猜名字可靠。
	//
	// nil（未声明）与 false（声明为只读）**不是一回事**：前者让消费方回落启发式，
	// 后者是明确的只读声明。
	Mutating *bool
}

// Response 一次模型调用响应（数据面形状；宿主的接缝接口签名引用它——
// 归并器 DeltaAggregator.Response() 的返回类型，agent 仓不反向依赖宿主）。
type Response struct {
	// Content 终答文本（ToolCalls 为空时即最终回答）。
	Content string
	// ToolCalls 非空 = 模型请求执行工具，编排侧进入工具回合。
	ToolCalls []ToolCall
	// Usage 可选计量（模型/适配层上报时填；nil = 未上报）。
	Usage *Usage
}

// Usage token 计量（增量语义；见 aggregator.go 边界）。
//
// canonical 含 CachedTokens/ReasoningTokens——止住「四份 Usage 各自加字段」
// 的口径分叉（agent#193）；宿主只关心三字段时其余自然为零。
type Usage struct {
	PromptTokens     int
	CachedTokens     int
	CompletionTokens int
	ReasoningTokens  int
	TotalTokens      int
}

// Delta 流式增量（push 回调输入；模型支持流式时逐片调用）。
//
// 结构化片段（工具调用 / 计量）是**可选**字段：只吐文本的实现不必构造它们；
// 归并规则见 aggregator.go 的 DeltaAggregator（框架与宿主共用同一份）。
type Delta struct {
	// Kind 增量种类："text" 正文 / "reasoning" 推理过程 / "tool_call"
	// 工具调用片段 / "usage" 计量。词表开放——模型不产某类即不回调，
	// 宿主按 Kind 分流即可。
	Kind string
	// Text 本片增量文本（非累积）。
	Text string
	// ToolCall 工具调用片段（Kind=DeltaKindToolCall 时带；Text 留空）。
	ToolCall *ToolCallFragment
	// Usage 计量片段（Kind=DeltaKindUsage 时带）。
	Usage *Usage
}

// 增量种类词表（Kind 取值；开放集，宿主可识别未知 Kind 透传）。
const (
	DeltaKindText      = "text"
	DeltaKindReasoning = "reasoning"
	DeltaKindToolCall  = "tool_call"
	DeltaKindUsage     = "usage"
)

// ToolCallFragment 工具调用的流式片段：一次调用的参数跨多个片段到达，
// 同一 Index 的片段属于同一次调用。
type ToolCallFragment struct {
	// Index 分组键（≥ 0）：同一 Index 的片段归并成一次调用。
	Index int
	// ID 调用标识（首个片段带，后续片段可空）。
	ID string
	// Name 工具名（首个片段带，后续片段可空）。
	Name string
	// Arguments 参数片段（JSON 文本，按到达顺序拼接）。
	Arguments string
}
