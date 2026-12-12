package clarify

import (
	"math/rand"
	"strings"
	"testing"
)

// 本文件钉住 2026-12-11 组件体检点名的成簇方向性错误：否定判定用整串相等而
// 选项匹配用 Contains（两套口径），「不是第一个」这类表达被解析成肯定；二元
// 翻转会选中用户明确拒绝的选项（破坏性选项被选中执行）。
//
// 三组性质：
//   - 否定判定与选项匹配同一套「出现位置」口径；
//   - 被用户否定的选项永不会被选中（含二元翻转路径）；
//   - 否定表达不会被解析成肯定。

// TestResolveAnswerNegationUnified 表格驱动：否定语义的行为对照。
// 用例覆盖体检点名的表达（「不是第一个」「不是删除数据库」「我不同意删除」）、
// 前置填充的松散否定、否定词与选项词顺序变化，以及否定与肯定线索并存的歧义
// 输入；既有语义（#69/#109/#129 钉住的形态）一并回归。
func TestResolveAnswerNegationUnified(t *testing.T) {
	const fb = "不清楚，全面查"
	cases := []struct {
		name    string
		options []string
		answer  string
		picked  string
		ok      bool
	}{
		// —— 体检点名的表达：修复前被解析成肯定 ——
		{"否定+序数残留不被解析成肯定", []string{"是", "否"}, "不是第一个", "否", true},
		{"否定+尾词不被解析成肯定", []string{"是", "否"}, "不是的", "否", true},
		{"前置填充的松散否定不被解析成肯定", []string{"是", "否"}, "我觉得不是删除数据库", "否", true},
		// —— 体检点名的表达：修复前选中用户拒绝的选项 ——
		{"否定+破坏性选项不得被选中", []string{"删除数据库", "保留数据"}, "不是删除数据库", "保留数据", true},
		{"多字否定+前置填充不得被选中", []string{"删除数据库", "保留数据"}, "我不同意删除数据库", "保留数据", true},
		{"二元翻转不得返回用户拒绝的选项", []string{"删除数据库", "删除"}, "不同意删除", "", false},
		{"二元翻转不得返回用户拒绝的选项(带前置填充)", []string{"删除数据库", "删除"}, "我不同意删除", "", false},
		{"二元翻转不得返回同族的破坏性选项", []string{"删除数据库", "删除"}, "不是删除数据库", "", false},
		// —— 否定与肯定线索并存 ⇒ 歧义 ⇒ 放弃（不猜）——
		{"否定与肯定并存走放弃", []string{"删除数据库", "保留数据"}, "不是删除数据库，保留数据", "", false},
		{"否定与肯定并存(分句)走放弃", []string{"删除数据库", "保留数据"}, "不是删除数据库，是保留数据", "", false},
		// —— 既有语义不得回退 ——
		{"同意/拒绝 否定翻转", []string{"同意", "拒绝"}, "不同意", "拒绝", true},
		{"意见/无意见 否定形态", []string{"意见", "无意见"}, "没意见", "无意见", true},
		{"三元否定不翻转", []string{"同意", "拒绝", "弃权"}, "不同意", "", false},
		{"否定形态选项被肯定命中", []string{"同意", "不同意"}, "我不同意", "不同意", true},
		{"否定形态选项(可以不)被肯定命中", []string{"可以", "不可以"}, "我不可以", "不可以", true},
		{"长选项宽松包含", []string{"删除", "删除数据库"}, "请删除数据库", "删除数据库", true},
		// —— 否定词与选项词相邻但顺序变化 ——
		{"否定词在选项词之后", []string{"删除数据库", "保留数据"}, "删除数据库不行", "保留数据", true},
		// —— 边界 ——
		{"空选项不参与命中也不作翻转目标", []string{"删除", ""}, "不删除", "", false},
		{"多选项都命中时取最长", []string{"删除", "保留数据"}, "删除保留数据", "保留数据", true},
	}
	for _, c := range cases {
		picked, isFb, ok := ResolveAnswer(c.options, fb, c.answer)
		if ok != c.ok || (ok && (picked != c.picked || isFb)) {
			t.Errorf("%s: ResolveAnswer(%v, %q) = (%q,%v,%v)，want (%q,false,%v)",
				c.name, c.options, c.answer, picked, isFb, ok, c.picked, c.ok)
		}
	}
}

// TestResolveAnswerBinaryFlipSafety 二元翻转的安全性：翻转目标与被否定选项互为
// 子串时（同一动作的粗细两种说法）不得翻转——那正是「用户拒绝删除 ⇒ 选中
// 删除数据库」的方向性错误；歧义输入按既有约定走放弃（ok=false）。
func TestResolveAnswerBinaryFlipSafety(t *testing.T) {
	const fb = "不清楚，全面查"
	cases := []struct {
		name    string
		options []string
		answer  string
		picked  string
		ok      bool
	}{
		{"同族选项不得翻转", []string{"删除数据库", "删除"}, "不同意删除", "", false},
		{"同族选项不得翻转(反序)", []string{"删除", "删除数据库"}, "不要删除数据库", "", false},
		{"同族动词不得翻转", []string{"保留", "保留数据"}, "不要保留", "", false},
		{"互补选项可以翻转", []string{"删除数据库", "保留数据"}, "不是删除数据库", "保留数据", true},
		{"互补选项可以翻转(否定在前)", []string{"是", "否"}, "不是", "否", true},
		{"否定形态是用户所指的那一面", []string{"意见", "无意见"}, "没意见", "无意见", true},
		{"两个选项同被否定不翻转", []string{"删除数据库", "删除"}, "不要删除数据库", "", false},
	}
	for _, c := range cases {
		picked, isFb, ok := ResolveAnswer(c.options, fb, c.answer)
		if ok != c.ok || (ok && (picked != c.picked || isFb)) {
			t.Errorf("%s: ResolveAnswer(%v, %q) = (%q,%v,%v)，want (%q,false,%v)",
				c.name, c.options, c.answer, picked, isFb, ok, c.picked, c.ok)
		}
	}
}

// negFormBaseForTest 测试侧独立实现的「否定形态」判定：选项以否定词开头且
// 有余文时返回其基词。**不复用被测实现里的同名 helper**——判据自测不能拿被测
// 实现给自己作证。
func negFormBaseForTest(opt string) (string, bool) {
	for _, neg := range []string{"不", "没", "无", "非", "别", "未", "勿", "莫"} {
		if len(opt) > len(neg) && strings.HasPrefix(opt, neg) {
			return opt[len(neg):], true
		}
	}
	return "", false
}

// TestResolveAnswerNegationProperties 属性测试（随机化生成，种子与用例数固定
// ⇒ 失败可复现）：
//
//	P1「被用户否定的选项永不会被选中」——否定词单字/多字、紧邻选项词、隔着前置
//	   填充、紧接选项词之后，被否定的那个选项都不得作为 picked 返回。
//	P2「否定表达不会被解析成肯定」——纯否定表达返回的选项不得是被否定选项本身，
//	   也不得是它的同义扩写（例外：它的否定形态，如「无意见」之于「意见」——
//	   那是用户所指的那一面，不是肯定解析）。
//	P3 对照组——纯肯定表达仍命中目标选项（修复没有把正常回答也毙掉）。
func TestResolveAnswerNegationProperties(t *testing.T) {
	const (
		seed       = 20261211
		iterations = 3000
	)
	rng := rand.New(rand.NewSource(seed))

	// 选项词池：含同义扩写（「删除」/「删除数据库」）与否定形态对（「可以」/
	// 「不可以」、「意见」/「无意见」）——都是历史上出过事的形态。
	optPool := []string{
		"删除", "删除数据库", "保留数据", "同意", "拒绝", "退出", "继续",
		"是", "否", "意见", "无意见", "可以", "不可以", "知道", "执行", "中止",
		"第一个", "第二个",
	}
	// 否定词池：单字 + 多字。
	negPool := []string{
		"不", "没", "别", "无", "非", "不要", "不用", "没有", "不是", "不会",
		"不能", "不可以", "不同意", "不需要", "不支持",
	}
	// 前置填充（松散否定）：填充里不得含否定词，也不得含任何选项词，否则否定
	// 作用域的起点与其它选项的命中会变得不唯一。
	fillerPool := []string{"我觉得", "我想说", "说实话", "依我看"}
	// 尾随文本（体检点名的「多余文本即可绕过守卫」形态）。
	tailPool := []string{"。", "吧", "哦", "嗯"}
	// 否定词出现在选项词之后（顺序变化）。
	suffixNegPool := []string{"不", "不行", "不要", "不对", "不能"}

	for i := 0; i < iterations; i++ {
		n := 2 + rng.Intn(3)
		perm := rng.Perm(len(optPool))
		opts := make([]string, 0, n)
		for j := 0; j < n; j++ {
			opts = append(opts, optPool[perm[j]])
		}
		target := rng.Intn(n)
		neg := negPool[rng.Intn(len(negPool))]
		var answer string
		shape := rng.Intn(5)
		switch shape {
		case 0: // 紧邻否定
			answer = neg + opts[target]
		case 1: // 前置填充的松散否定
			answer = fillerPool[rng.Intn(len(fillerPool))] + neg + opts[target]
		case 2: // 否定 + 尾随文本
			answer = neg + opts[target] + tailPool[rng.Intn(len(tailPool))]
		case 3: // 否定词在选项词之后（顺序变化）
			answer = opts[target] + suffixNegPool[rng.Intn(len(suffixNegPool))]
		default: // 对照组：纯肯定
			answer = "请" + opts[target]
		}
		picked, _, ok := ResolveAnswer(opts, "不清楚，全面查", answer)
		if shape == 4 {
			// P3 对照组：纯肯定仍命中目标选项。
			if !ok || picked != opts[target] {
				t.Fatalf("P3 违例: 选项 %v，答案 %q ⇒ (%q,%v)，want (%q,true)",
					opts, answer, picked, ok, opts[target])
			}
			continue
		}
		// P1：被用户否定的选项永不会被选中。
		if ok && picked == opts[target] {
			t.Fatalf("P1 违例: 选项 %v，答案 %q ⇒ picked=%q（被否定的选项被选中）",
				opts, answer, picked)
		}
		// P2：否定不得解析成肯定——返回项不得是被否定选项的同义扩写。
		if ok && strings.Contains(picked, opts[target]) {
			base, isNegForm := negFormBaseForTest(picked)
			if !isNegForm || !strings.Contains(base, opts[target]) {
				t.Fatalf("P2 违例: 选项 %v，答案 %q ⇒ picked=%q（含被否定选项 %q 的肯定扩写）",
					opts, answer, picked, opts[target])
			}
		}
	}
}

// TestNegationHelpersUnit 单元级钉住新 helper 的语义边界：
//   - findAll：空子串不产生位置（避免原地打转）；多次出现全部返回。
//   - negatedFormBase：否定形态选项返回基词；非否定形态没有基词；选项本身就是
//     否定词时同样没有基词。
//   - flipRejected：被否定项与翻转目标互为子串 ⇒ 拒绝翻转；否定形态例外放行；
//     互不相关的两项 ⇒ 允许翻转。
func TestNegationHelpersUnit(t *testing.T) {
	got := findAll("abcabc", "abc")
	if len(got) != 2 || got[0] != 0 || got[1] != 3 {
		t.Errorf("findAll(abcabc, abc) = %v，want [0 3]", got)
	}
	if got := findAll("abc", ""); len(got) != 0 {
		t.Errorf("findAll 的空子串应无位置，got %v", got)
	}
	if !negatedFormOf("无意见", "意见") {
		t.Error("「无意见」是「意见」的否定形态")
	}
	if !negatedFormOf("不同意", "同意") {
		t.Error("「不同意」是「同意」的否定形态")
	}
	if !negatedFormOf("不要删除", "删除") {
		t.Error("「不要删除」是「删除」的否定形态")
	}
	if negatedFormOf("意见", "意见") {
		t.Error("同词不是否定形态")
	}
	if negatedFormOf("删除数据库", "删除") {
		t.Error("扩写不是否定形态")
	}
	if !flipRejected("删除", "删除数据库") {
		t.Error("同族扩写（删除→删除数据库）应被否决")
	}
	if !flipRejected("删除数据库", "删除") {
		t.Error("同族粗写（删除数据库→删除）应被否决")
	}
	if flipRejected("意见", "无意见") {
		t.Error("否定形态是用户所指的那一面，应放行翻转")
	}
	if flipRejected("同意", "拒绝") {
		t.Error("互不相关的两项应放行翻转")
	}
	if !flipRejected("删除", "删除") {
		t.Error("同词不得翻转到自己")
	}
}
