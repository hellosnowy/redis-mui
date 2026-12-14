package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
)

// TestNativeMenuState 检查系统菜单只启用当前可用的实例和标签操作。
func TestNativeMenuState(t *testing.T) {
	store, err := config.NewStoreWithPath(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := NewApplicationWithStore(store)
	app.nativeMenu = app.buildNativeMenu()
	app.syncNativeMenu()
	for _, id := range []string{"new-key", "status", "cli", "pubsub", "slowlog", "close-tab", "close-all"} {
		if app.nativeMenu.ItemByID(id).IsEnabled() {
			t.Fatalf("未连接时菜单项应禁用: %s", id)
		}
	}
	app.openInstanceTool(TabKindCLI)
	if len(app.Tabs.Peek()) != 0 {
		t.Fatal("离线时不应打开实例标签")
	}
	app.ensureRuntime(app.ActiveConnID.Peek()).Connected.Set(true)
	app.openInstanceTool(TabKindCLI)
	app.syncNativeMenu()
	for _, id := range []string{"new-key", "status", "cli", "pubsub", "slowlog", "close-tab", "close-all"} {
		if !app.nativeMenu.ItemByID(id).IsEnabled() {
			t.Fatalf("在线时菜单项应可用: %s", id)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	subTab := NewWorkspaceTab("subscription", "", TabKindPubSub, "", "")
	subTab.CancelPubSub = cancel
	app.Tabs.Set(append(slices.Clone(app.Tabs.Peek()), subTab))
	app.closeAllTabs()
	if ctx.Err() == nil || len(app.Tabs.Peek()) != 0 {
		t.Fatal("关闭全部标签应同时取消订阅")
	}
	app.syncNativeMenu()
	if app.nativeMenu.ItemByID("close-tab").IsEnabled() || !app.nativeMenu.ItemByID("cli").IsEnabled() {
		t.Fatal("关闭标签不应禁用在线实例工具")
	}
	app.Store.Config.Connections[0].ReadOnly = true
	app.syncConnections()
	app.syncNativeMenu()
	if app.nativeMenu.ItemByID("new-key").IsEnabled() || !app.nativeMenu.ItemByID("cli").IsEnabled() {
		t.Fatal("只读连接应禁用新建 Key 菜单并保留实例工具")
	}
}

// TestGlobalActionsUseMenus 检查移除 logo 行后，全局动作仍通过原生菜单正常工作。
func TestGlobalActionsUseMenus(t *testing.T) {
	store, err := config.NewStoreWithPath(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := NewApplicationWithStore(store)
	tester := ui.NewTester(app.View, 980, 640)
	for _, node := range tester.AccessAll() {
		if node.Role != ui.RoleButton {
			continue
		}
		for _, label := range []string{"+ 新建连接", "导入 / 导出", "深色模式", "浅色模式", "命令日志"} {
			if node.Name == label {
				t.Fatalf("全局动作仍有重复按钮: %s", label)
			}
		}
	}
	menu := app.buildNativeMenu()
	menu.ItemByID("new").Click(nil, nil)
	if !app.ShowConnModal.Peek() {
		t.Fatal("菜单新建连接不可用")
	}
	app.ShowConnModal.Set(false)
	menu.ItemByID("import").Click(nil, nil)
	if !app.ShowImportExportModal.Peek() {
		t.Fatal("菜单导入导出不可用")
	}
	app.ShowImportExportModal.Set(false)
	dark := app.DarkMode.Peek()
	menu.ItemByID("theme").Click(nil, nil)
	if app.DarkMode.Peek() == dark {
		t.Fatal("菜单主题切换不可用")
	}
	menu.ItemByID("logs").Click(nil, nil)
	tabs := app.Tabs.Peek()
	if len(tabs) != 1 || tabs[0].Kind != TabKindExecLog {
		t.Fatal("菜单命令日志不可用")
	}
	saveTestScreenshot(t, tester, "menu_only_workspace.png")
	assertNoReactiveIssues(t, tester)
}
