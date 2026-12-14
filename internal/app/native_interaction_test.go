package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestNewKeyTypeSwitchKeepsValueEditor 检查动态字段不把占位提示传给初始内容编辑器。
func TestNewKeyTypeSwitchKeepsValueEditor(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewKeyModal(app.ActiveConnID.Peek(), "")
	tester := ui.NewTester(app.View, 980, 640)
	for _, label := range []string{"ZSet", "Stream", "List", "Hash", "Set", "String"} {
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		node, ok := tester.AccessByRole(ui.RoleTextField, "初始内容（Value / Member）")
		if !ok {
			t.Fatalf("%s 缺少初始内容编辑器", label)
		}
		if node.Placeholder != "" || node.Value != "" || app.NewKeyValueInput.Peek() != "" {
			t.Fatalf("%s 复用了其他字段的提示或内容: %+v, value=%q", label, node, app.NewKeyValueInput.Peek())
		}
	}
	assertNoReactiveIssues(t, tester)
}
