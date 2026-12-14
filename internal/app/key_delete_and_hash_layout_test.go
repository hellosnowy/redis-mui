package app

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/redis"
	"redis-mui/internal/util"
)

// TestLeafKeyContextMenuDeleteAndCopy 检查树形视图叶子节点与平铺列表支持右键删除（含确认弹窗）和复制键名。
func TestLeafKeyContextMenuDeleteAndCopy(t *testing.T) {
	fixture := makeKeyEditorFixture(model.KeyTypeString)
	app := newKeyEditorTestApp(t, true, fixture.tab)
	connID := app.ActiveConnID.Peek()
	rt := app.ensureRuntime(connID)
	rt.Client = &redis.ClientWrapper{CurrentDB: 0}
	keys := []string{"user:alpha", "user:beta"}
	rt.Keys.Set(keys)
	rt.TreeRoots = util.BuildKeyTree(keys, ":")
	rt.ExpandedFolders = map[string]bool{"user": true}
	rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
	rt.ViewMode.Set(0)

	tester := ui.NewTester(app.View, 1400, 880)

	// 右键树形视图叶子节点 "alpha"
	if err := tester.RightClick("alpha"); err != nil {
		t.Fatalf("right click leaf node: %v", err)
	}
	menuItems := tester.Menu()
	hasCopy, hasDelete := false, false
	for _, item := range menuItems {
		if item == "复制键名" {
			hasCopy = true
		}
		if item == "删除 Key" {
			hasDelete = true
		}
	}
	if !hasCopy || !hasDelete {
		t.Fatalf("leaf context menu missing expected items: got %v", menuItems)
	}

	if err := tester.ChooseMenuItem("复制键名"); err != nil {
		t.Fatalf("choose copy key name: %v", err)
	}
	tester.Frame()
	if tester.Clipboard() != "user:alpha" {
		t.Fatalf("clipboard = %q, want %q", tester.Clipboard(), "user:alpha")
	}

	// 再次右键选择删除 Key，应弹出确认弹窗而不是直接删除
	if err := tester.RightClick("alpha"); err != nil {
		t.Fatalf("right click leaf node for delete: %v", err)
	}
	if err := tester.ChooseMenuItem("删除 Key"); err != nil {
		t.Fatalf("choose delete key: %v", err)
	}
	tester.Frame()
	if !app.ShowSingleDeleteModal.Peek() {
		t.Fatal("expected single-key delete confirmation modal to open")
	}
	if app.SingleDeleteKey.Peek() != "user:alpha" || app.SingleDeleteConnID.Peek() != connID {
		t.Fatalf("unexpected single delete target: conn=%q key=%q", app.SingleDeleteConnID.Peek(), app.SingleDeleteKey.Peek())
	}
	if !tester.HasText("确认删除 Key") || !tester.HasText("user:alpha") {
		t.Fatal("confirmation modal missing title or key name")
	}
	if !app.hasOpenModal() {
		t.Fatal("hasOpenModal should be true while single-key delete modal is open")
	}

	// 点击取消关闭弹窗
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tester.Frame()
	if app.ShowSingleDeleteModal.Peek() {
		t.Fatal("cancel did not close single-key delete confirmation modal")
	}

	// 平铺列表模式同样支持右键删除确认
	rt.ViewMode.Set(1)
	tester.Frame()
	if err := tester.RightClick("user:beta"); err != nil {
		t.Fatalf("right click flat key row: %v", err)
	}
	if err := tester.ChooseMenuItem("删除 Key"); err != nil {
		t.Fatalf("choose delete key in flat list: %v", err)
	}
	tester.Frame()
	if !app.ShowSingleDeleteModal.Peek() || app.SingleDeleteKey.Peek() != "user:beta" {
		t.Fatalf("flat list delete modal state invalid: open=%v key=%q", app.ShowSingleDeleteModal.Peek(), app.SingleDeleteKey.Peek())
	}
	assertNoReactiveIssues(t, tester)
}

// TestKeyMetadataDeleteButtonTopRightAndConfirm 检查“删除 Key”按钮位于键元数据右上角右对齐并触发确认弹窗。
func TestKeyMetadataDeleteButtonTopRightAndConfirm(t *testing.T) {
	for _, size := range [][2]int{{1400, 880}, {980, 640}} {
		fixture := makeKeyEditorFixture(model.KeyTypeString)
		app := newKeyEditorTestApp(t, true, fixture.tab)
		rt := app.ensureRuntime(app.ActiveConnID.Peek())
		rt.Client = &redis.ClientWrapper{CurrentDB: 0}

		tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))

		metaHeading, ok := tester.Find("键元数据")
		if !ok {
			t.Fatal("键元数据 heading not found")
		}
		deleteBtn, ok := tester.AccessByRole(ui.RoleButton, "删除 Key")
		if !ok {
			t.Fatal("删除 Key button not found")
		}
		requireOnScreen(t, deleteBtn, size[0], size[1])

		// 位于“键元数据”同一行，且在右侧右对齐
		if math.Abs(float64(centerY(metaHeading)-centerY(deleteBtn.Bounds))) > 6 {
			t.Fatalf("删除 Key is not on the same header row as 键元数据 at %dx%d: heading=%+v btn=%+v",
				size[0], size[1], metaHeading, deleteBtn.Bounds)
		}
		if deleteBtn.Bounds.X <= metaHeading.X+metaHeading.W {
			t.Fatalf("删除 Key is not to the right of 键元数据: heading=%+v btn=%+v", metaHeading, deleteBtn.Bounds)
		}
		// 按钮右边缘应贴近右侧工作区卡片内边距（工作区右边界 - 16px padding - 14px card padding = ~30px）
		rightMargin := float32(size[0]) - (deleteBtn.Bounds.X + deleteBtn.Bounds.W)
		if rightMargin > 60 {
			t.Fatalf("删除 Key is not right-aligned in 键元数据 header at %dx%d: rightMargin=%.1f bounds=%+v",
				size[0], size[1], rightMargin, deleteBtn.Bounds)
		}

		// 点击“删除 Key”应打开确认弹窗而不是直接删除
		if err := tester.Click("删除 Key"); err != nil {
			t.Fatalf("click 删除 Key: %v", err)
		}
		tester.Frame()
		if !app.ShowSingleDeleteModal.Peek() || app.SingleDeleteKey.Peek() != fixture.key {
			t.Fatalf("clicking 删除 Key did not open confirm modal: open=%v key=%q", app.ShowSingleDeleteModal.Peek(), app.SingleDeleteKey.Peek())
		}
		confirmBtn, ok := tester.AccessByRole(ui.RoleButton, "确认删除")
		if !ok || confirmBtn.Disabled {
			t.Fatalf("确认删除 button missing or unexpectedly disabled: ok=%v node=%+v", ok, confirmBtn)
		}

		// Esc 关闭确认弹窗
		tester.Key(0, ui.KeyEscape)
		tester.Frame()
		if app.ShowSingleDeleteModal.Peek() {
			t.Fatal("Escape did not dismiss single-key delete modal")
		}
		assertNoReactiveIssues(t, tester)
	}
}

// TestHashSearchFieldNoVisibleTitleAndAligned 检查 Hash 列表搜索框移除“搜索字段”可见标题且与同行元素垂直对齐。
func TestHashSearchFieldNoVisibleTitleAndAligned(t *testing.T) {
	fixture := makeKeyEditorFixture(model.KeyTypeHash)
	app := newKeyEditorTestApp(t, true, fixture.tab)
	tester := ui.NewTester(app.View, 1400, 880)

	// 不应再渲染“搜索字段”可见静态文本/字段标题（输入框本身仅保留无障碍 Label）
	for _, node := range tester.AccessAll() {
		if node.Role != ui.RoleTextField && strings.TrimSpace(node.Name) == "搜索字段" {
			t.Fatalf("Hash 搜索框仍然渲染了可见标题: role=%v name=%q bounds=%+v", node.Role, node.Name, node.Bounds)
		}
	}

	heading, ok := tester.Find("Hash 字段 · 2")
	if !ok {
		t.Fatal("Hash 字段 heading not found")
	}
	searchInput, ok := tester.AccessByRole(ui.RoleTextField, "搜索字段")
	if !ok {
		t.Fatal("Hash search input with accessibility label 搜索字段 not found")
	}
	filterBtn, ok := tester.AccessByRole(ui.RoleButton, "过滤字段")
	if !ok {
		t.Fatal("过滤字段 button not found")
	}

	if math.Abs(float64(centerY(searchInput.Bounds)-centerY(filterBtn.Bounds))) > 3 {
		t.Fatalf("Hash search input and 过滤字段 button are not vertically aligned: input=%+v btn=%+v",
			searchInput.Bounds, filterBtn.Bounds)
	}
	if math.Abs(float64(centerY(heading)-centerY(searchInput.Bounds))) > 3 {
		t.Fatalf("Hash heading and search input are not vertically aligned: heading=%+v input=%+v",
			heading, searchInput.Bounds)
	}
	assertNoReactiveIssues(t, tester)
}
