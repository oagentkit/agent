// Package router 路由（Router）架构原语：LLM 意图分类 → 选路 → 分发执行。
//
// 生命周期: Experimental——意图选路与门槛判定面未过一个 minor 无 breaking 窗口
// （api-compat.md 晋级条件一），初值如实记为不承诺兼容。
//
// 与 skill 包"agent 自主 use_skill"（隐式路由，决策权在执行 agent）不同，
// router 是显式路由：先用一次廉价分类调用决定走哪条处理链，再交给对应 handler
// （handler 可以是 ReAct agent、Plan-and-Execute、单轮生成——任意编排）。
// 适用：入口流量可枚举为有限意图类别、各类别处理链差异大的场景。
package router

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/oagentkit/llm"
)

// Route 一条路由：意图类别 + 处理链。
type Route struct {
	// Name 路由名（分类目标词，须唯一；小写短横线风格，如 "bug-fix"）。
	Name string
	// Description 意图描述（分类依据——写清"什么样的问题走这条"）。
	Description string
	// Handle 处理链（任意编排：单轮生成 / ReAct / P&E / 纯函数）。
	Handle func(ctx context.Context, input string) (string, error)
}

// SlotSpec 意图槽位定义：分类调用在选路的同时顺带提取的附加意图维度
// （如「是否要方案」）。与选路共用一次 LLM 调用（零额外延迟/费用）；
// 槽位是选路之外的正交维度——「要方案」不改变走哪条链，只改变链内行为。
type SlotSpec struct {
	// Name 槽位名（回复 JSON slots 对象的 key；短横线/字母风格，如 "plan"）。
	Name string
	// Description 取值语义（合法值与判据，值一律字符串，如 "true"/"false"）。
	Description string
}

// Config 路由器配置。
type Config struct {
	// Model 分类模型（一次 GenerateJSON 调用；用快模型即可）。
	Model model.BaseChatModel
	// ModelName 分类调用记账标识。
	ModelName string
	// Routes 路由表（≥1 条；Name 唯一）。
	Routes []Route
	// MinConfidence 置信度下限（0~1；低于则走 Fallback。0 = 不设门槛）。
	// 构造期校验值域（agent#130）：负值 / >1 / NaN 直接报错——负值会把
	// 「置信度 < 阈值」恒置假（门槛被静默关掉，低置信度全放行）。
	MinConfidence float64
	// Fallback 兜底处理链（nil = 低置信/无法分类时报错）。
	Fallback func(ctx context.Context, input string, reason string) (string, error)
	// Slots 意图槽位（nil = 纯选路：提示词与解析保持原样，模型多给的 slots 一律丢弃）。
	Slots []SlotSpec

	// DecisionFace 决策面（System One 等非自回归判定模型；nil = 不启用）。
	//
	// 启用后**先问决策面**：达门槛即采纳（省一次 LLM 分类调用）；未达门槛 / 端点
	// 故障 ⇒ 回落 LLM 面（fail-open：判定面是加速件，不得阻断主链）。
	// 不启用时行为与从前**逐字节一致**。
	DecisionFace DecisionFace
	// DecisionMinConfidence 决策面置信门槛（0 = 不设；0-1）。未达门槛 ⇒ 回落 LLM 面。
	// 构造期校验值域（agent#130）：负值 / >1 / NaN 直接报错（与 MinConfidence 同口径）。
	//
	// 注意口径**随候选集规模变化**（判定模型的置信度是分布集中度：候选越多、同一
	// p_top 折出的置信度越低）⇒ 门槛须随候选集标定，不能跨候选集移植。
	DecisionMinConfidence float64
	// DecisionShadow 影子模式：调用决策面但**只记不采**（结果进 DecisionObserver，
	// 行为面零变更）——上线前量一致率与延迟的标准姿势。
	DecisionShadow bool
	// DecisionObserver 决策面结果观察钩子（nil = 不观察）。每次决策面调用后回调一次
	// （采纳时 err=nil；未过门槛/故障时 err 非 nil；影子模式时 err=影子标记）。
	DecisionObserver DecisionObserver
}

// Decision 分类决策（可观测）。
type Decision struct {
	Route      string  `json:"route"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	// Slots 槽位提取结果（仅含已配置槽位；未配置/模型未给 = nil）。
	Slots map[string]string `json:"slots,omitempty"`
	// Source 判定来源：llm（**零值即 llm**，向后兼容既有消费方）| decision
	// （决策面，System One 等非自回归判定模型）。
	Source string `json:"source,omitempty"`
}

// Router 路由器（构建后只读，并发安全）。
type Router struct {
	client      *llm.Client
	routes      []Route
	byName      map[string]Route
	slots       []SlotSpec
	slotByName  map[string]bool
	minCF       float64
	fb          func(ctx context.Context, input string, reason string) (string, error)
	decFace     DecisionFace
	decMinCF    float64
	decShadow   bool
	decObserver DecisionObserver
}

// New 创建路由器。
func New(cfg *Config) (*Router, error) {
	if cfg == nil || cfg.Model == nil {
		return nil, fmt.Errorf("router: Model 不能为空")
	}
	if err := checkThreshold("MinConfidence", cfg.MinConfidence); err != nil {
		return nil, err
	}
	if err := checkThreshold("DecisionMinConfidence", cfg.DecisionMinConfidence); err != nil {
		return nil, err
	}
	if len(cfg.Routes) == 0 {
		return nil, fmt.Errorf("router: Routes 不能为空")
	}
	// typed-nil 决策面（接口非 nil、持有 nil 指针）与未配置同口径：归一为
	// nil 回落 LLM 面，而不是进入 r.decFace != nil 分支后调 nil 接收者方法 panic。
	if isNilValue(cfg.DecisionFace) {
		cfg.DecisionFace = nil
	}
	byName := map[string]Route{}
	for _, r := range cfg.Routes {
		if r.Name == "" || r.Handle == nil {
			return nil, fmt.Errorf("router: 路由 %q 缺 Name 或 Handle", r.Name)
		}
		if r.Name != strings.ToLower(r.Name) {
			return nil, fmt.Errorf("router: 路由名 %q 含大写——Classify 对模型输出强制小写后查表，大写名永远不可达", r.Name)
		}
		if _, dup := byName[r.Name]; dup {
			return nil, fmt.Errorf("router: 路由名重复 %q", r.Name)
		}
		byName[r.Name] = r
	}
	slotByName := map[string]bool{}
	for _, s := range cfg.Slots {
		if s.Name == "" || s.Description == "" {
			return nil, fmt.Errorf("router: 槽位 %q 缺 Name 或 Description", s.Name)
		}
		if slotByName[s.Name] {
			return nil, fmt.Errorf("router: 槽位名重复 %q", s.Name)
		}
		slotByName[s.Name] = true
	}
	return &Router{
		client:      llm.NewClient(cfg.Model, cfg.ModelName, nil),
		routes:      cfg.Routes,
		byName:      byName,
		slots:       cfg.Slots,
		slotByName:  slotByName,
		minCF:       cfg.MinConfidence,
		fb:          cfg.Fallback,
		decFace:     cfg.DecisionFace,
		decMinCF:    cfg.DecisionMinConfidence,
		decShadow:   cfg.DecisionShadow,
		decObserver: cfg.DecisionObserver,
	}, nil
}

// isNilValue 接口值的 nil 判定（含包装在接口里的 typed-nil 指针）：只判
// face == nil 会把 typed-nil DecisionFace 当成已配置。
func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func:
		return rv.IsNil()
	}
	return false
}

// checkThreshold 门槛值域构造期校验（agent#130）：「门槛自守」承诺此前只覆盖
// 运行期判定，值域本身不设防——
//   - 负值（本意 0.5 手滑写成 -0.5）让「置信度 < 阈值」恒假 ⇒ 门槛被静默关掉，
//     低置信度分类直接分发；
//   - >1（百分比误填 85）让一切分类永远低于门槛 ⇒ 无差别永远 fallback，
//     错误要到运行期才以「低于阈值 85.00」的怪异文案暴露；
//   - NaN 同样拒绝（NaN < 阈值恒假，与负值同为「恒放行」形态；运行期 globalGate
//     另有 NaN 拦截，构造期先 fail-fast）。
//
// 0 = 不设门槛（既有语义保留），与本包「非法值构造期报错」的既有哲学一致。
func checkThreshold(name string, v float64) error {
	if math.IsNaN(v) || v < 0 || v > 1 {
		return fmt.Errorf("router: %s 须在 [0,1]（0 = 不设门槛），got %v", name, v)
	}
	return nil
}

// Classify 意图分类（不执行）。
// 门槛自守：分类合法性（结果不在路由表，含 "none"）与 MinConfidence 置信度下限
// 在本方法统一校验，未过门槛返回携带原因的错误（Decision 仍返回，供调用方可观测）——
// 只取 Classify 的编排器与 Do 分发共用同一闸门，不会出现"配置了阈值但没人校验"的死配置。
// 决策面采纳路径同样过这两道闸（oagentkit/agent#107）：决策面自带 decMinCF（其
// 自有口径），但**全局 MinConfidence 与路由表校验不豁免**——采纳即分发，非法
// 路由名/低于全局门槛的结果不得绕过 LLM 面要过的同一闸门直达分发面。
// 配置了 Slots 时同一调用顺带提取槽位（提示词追加槽位说明；模型未给的槽位不出现在结果里，
// 未配置的槽位名一律丢弃——槽位提取失败不影响选路本身）。
func (r *Router) Classify(ctx context.Context, input string) (Decision, error) {
	// 决策面优先（System One 等非自回归判定模型）：达门槛即采纳——省一次 LLM 分类
	// 调用；未达门槛 / 端点故障 / 影子模式 ⇒ 回落下面的 LLM 面（fail-open：
	// 判定面是加速件，**不得阻断主链**）。
	if r.decFace != nil {
		d, derr := r.classifyByDecisionFace(ctx, input)
		// 全局面复检（agent#107）：classifyByDecisionFace 只过决策面自己的
		// decMinCF 与路由表；全局 MinConfidence 是另一道闸（两个门槛语义不同
		// ——全局门槛约束**所有来源**的采纳，决策面门槛只约束决策面自身的
		// 置信口径），NaN 也无条件在此拦下（clamp01 不拦 NaN：NaN < 阈值恒假；
		// agent#145）。
		if derr == nil {
			derr = r.globalGate(d)
		}
		if derr == nil && !r.decShadow {
			r.observeDecision(d, nil)
			return d, nil
		}
		if derr == nil {
			// 影子模式：结果只进观察钩子，**不采纳**（行为面零变更）。
			derr = errDecisionShadow
		}
		r.observeDecision(d, derr)
	}

	var b strings.Builder
	b.WriteString("把用户输入路由到最合适的处理类别。\n\n可用类别：\n")
	for _, rt := range r.routes {
		fmt.Fprintf(&b, "- %s: %s\n", rt.Name, rt.Description)
	}
	if len(r.slots) > 0 {
		b.WriteString("\n同时从输入提取以下意图槽位，放进 slots 对象（无法判断的槽位省略，值用字符串）：\n")
		for _, s := range r.slots {
			fmt.Fprintf(&b, "- %s: %s\n", s.Name, s.Description)
		}
		b.WriteString("\n只输出 JSON：{\"route\":\"类别名\",\"confidence\":0到1,\"reason\":\"一句话依据\",\"slots\":{\"槽位名\":\"值\"}}。" +
			"没有合适类别时 route 填 \"none\"。")
	} else {
		b.WriteString("\n只输出 JSON：{\"route\":\"类别名\",\"confidence\":0到1,\"reason\":\"一句话依据\"}。" +
			"没有合适类别时 route 填 \"none\"。")
	}

	var d Decision
	err := r.client.GenerateJSON(ctx, "router:classify", []*schema.Message{
		schema.SystemMessage(b.String()), schema.UserMessage(input),
	}, &d)
	if err != nil {
		return Decision{}, fmt.Errorf("router: 分类失败: %w", err)
	}
	d.Source = SourceLLM
	d.Route = strings.ToLower(strings.TrimSpace(d.Route))
	d.Confidence = clamp01(d.Confidence) // LLM 幻觉防护：越界置信度统一钳位
	d.Slots = sanitizeSlots(d.Slots, r.slotByName)
	if err := r.globalGate(d); err != nil {
		return d, err
	}
	return d, nil
}

// globalGate 全局门槛（路由表合法性 + 全局 MinConfidence，agent#107）：
// LLM 面与决策面采纳路径共用同一道闸——「门槛自守」承诺对两个判定面同时成立。
// NaN 置信度**无论是否设门槛**都在此拦下（agent#145）：NaN 不是「低置信」而是
// 「无效值」，clamp01 不拦它（NaN < 阈值恒假），而此前 IsNaN 裹在 minCF>0 内
// ⇒ 缺省门槛（0）时 NaN 穿过所有闸门静默采纳，进观测钩子与 json.Marshal
// （NaN 非合法 JSON 值，序列化直接报错）。
func (r *Router) globalGate(d Decision) error {
	if _, ok := r.byName[d.Route]; !ok {
		return fmt.Errorf("router: 分类结果 %q 不在路由表", d.Route)
	}
	if math.IsNaN(d.Confidence) {
		return fmt.Errorf("router: 置信度为 NaN（无效值，拒绝采纳）")
	}
	if r.minCF > 0 && d.Confidence < r.minCF {
		return fmt.Errorf("router: 置信度 %.2f 低于阈值 %.2f", d.Confidence, r.minCF)
	}
	return nil
}

// slotValueCap 单个槽位值长度上限（LLM 幻觉防护：槽位值是短枚举/布尔，不是内容字段）。
// 计量口径是 **rune**，不是字节——按字节切会把多字节字符切成非法 UTF-8
// （agent#57）。仓内其余截断（clarify 的 `utf8.RuneCountInString` 判定等）
// 同为 rune 口径，这里是与之一致。
const slotValueCap = 64

// sanitizeSlots 槽位提取结果自守恒：只保留已配置槽位名，去空白、丢空值、截断超长值。
func sanitizeSlots(in map[string]string, configured map[string]bool) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if !configured[k] {
			continue
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		// rune 口径截断：`v[:64]` 在中文槽位值上会切在第 22 个字的中间，
		// 产出的字符串连 utf8.ValidString 都过不了 ⇒ 下游按字符串处理的
		// 任何环节（JSON 编码、日志、匹配）都会拿到坏数据。
		if utf8.RuneCountInString(v) > slotValueCap {
			v = string([]rune(v)[:slotValueCap])
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Run 分类 + 分发执行：门槛未过（Classify 报错）时走 Fallback 处理链。
// （v0.10.11 自 Do 改名——全仓主执行方法词表统一为 Run，与 acpx.Registry.Run、
// agentrun 同词表。）
func (r *Router) Run(ctx context.Context, input string) (Decision, string, error) {
	d, err := r.Classify(ctx, input)
	if err != nil {
		if r.fb != nil {
			out, ferr := r.fb(ctx, input, err.Error())
			return d, out, ferr
		}
		return d, "", err
	}
	out, err := r.byName[d.Route].Handle(ctx, input)
	return d, out, err
}

// clamp01 把置信度钳位到 [0,1]。
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
