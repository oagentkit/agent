package agentrun

import (
	"testing"

	"github.com/oagentkit/agent/msg"
)

// mutFlag 取变更性声明的指针（nil = 未声明）。
func mutFlag(b bool) *bool { return &b }

// TestIsMutatingSpecTwoForms 两形态判定：**声明优先、词表兜底**（agent#205）。
func TestIsMutatingSpecTwoForms(t *testing.T) {
	cases := []struct {
		name string
		spec msg.ToolSpec
		want bool
	}{
		{"声明为变更类（名字不含动词）", msg.ToolSpec{Name: "lookup", Mutating: mutFlag(true)}, true},
		{"声明为只读（名字含动词）", msg.ToolSpec{Name: "delete_cache", Mutating: mutFlag(false)}, false},
		{"未声明回落词表（动词命中）", msg.ToolSpec{Name: "send_email"}, true},
		{"未声明回落词表（动词未命中）", msg.ToolSpec{Name: "lookup"}, false},
	}
	for _, c := range cases {
		if got := IsMutatingSpec(c.spec); got != c.want {
			t.Fatalf("%s：got %v want %v", c.name, got, c.want)
		}
	}
}

// TestIsMutatingSpecUndeclaredKeepsHeuristic 未声明工具的词表行为**逐字不变**
// （同一份词表、同一套分段规则）。
func TestIsMutatingSpecUndeclaredKeepsHeuristic(t *testing.T) {
	for _, name := range []string{"send_email", "exec_cmd", "srv.send_email", "get_commit", "use_skill"} {
		if got, want := IsMutatingSpec(msg.ToolSpec{Name: name}), IsMutatingTool(name); got != want {
			t.Fatalf("%s：未声明时应与词表判定一致：got %v want %v", name, got, want)
		}
	}
}

// TestMutabilityFromSpecs 声明面构造的分类器：声明优先、词表兜底；名称按
// 「原样 / 小写 / 剥前缀裸名」三形态命中。
func TestMutabilityFromSpecs(t *testing.T) {
	classify := MutabilityFromSpecs([]msg.ToolSpec{
		{Name: "lookup", Mutating: mutFlag(true)},
		{Name: "srv.delete_cache", Mutating: mutFlag(false)},
	})
	if !classify("lookup") {
		t.Fatal("声明为变更类的工具应判变更类")
	}
	if classify("srv.delete_cache") {
		t.Fatal("声明为只读的工具不应判变更类")
	}
	if classify("delete_cache") {
		t.Fatal("剥前缀裸名应命中只读声明")
	}
	if !classify("send_email") {
		t.Fatal("未声明工具应回落词表判定")
	}
	if classify("plain_read") {
		t.Fatal("未声明且词表未命中的工具不应判变更类")
	}
}

// TestMutabilityFromSpecsDrivesSideEffectGuard 声明面接进重试守卫：声明为
// 变更类的工具被守卫看见 ⇒ 首轮失败后不再整体重试（副作用不重复施加）。
func TestMutabilityFromSpecsDrivesSideEffectGuard(t *testing.T) {
	classify := MutabilityFromSpecs([]msg.ToolSpec{
		{Name: "lookup", Mutating: mutFlag(true)},
	})
	tracker := &SideEffectTracker{classifier: classify}
	tracker.Observe(Event{Type: EventToolCall, Tool: "lookup"})
	if !tracker.Called() {
		t.Fatal("声明为变更类的工具应被守卫记为已调用变更类工具")
	}
}
