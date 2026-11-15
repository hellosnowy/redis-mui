package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"

	"redis-mui/internal/model"
)

// TestReloadClearsCollectionEditIdentity 检查结果变更后不把旧行内容写入新选中行。
func TestReloadClearsCollectionEditIdentity(t *testing.T) {
	for _, kind := range []model.KeyType{model.KeyTypeHash, model.KeyTypeList, model.KeyTypeSet, model.KeyTypeZSet, model.KeyTypeStream} {
		t.Run(string(kind), func(t *testing.T) {
			tab := &WorkspaceTab{SelectedRow: 0, EditOriginalKey: "old-member", EditFieldKey: "old-field", EditFieldVal: "old-value", EditFieldTTL: "60", EditZSetScore: "8"}
			detail := &model.KeyDetail{Key: "sample:key", Type: kind, TTL: 120, ListItems: []model.ListElementItem{{Index: 8, Value: "new-value"}}}
			applyLoadedKeyDetail(tab, detail)
			if tab.Detail != detail || tab.SelectedRow != -1 || tab.EditOriginalKey != "" || tab.EditFieldKey != "" || tab.EditFieldVal != "" {
				t.Fatal("刷新后仍保留旧行的选中编辑身份")
			}
			if tab.KeyRenameInput != detail.Key || tab.KeyTTLInput != "120" {
				t.Fatal("键元信息未同步")
			}
		})
	}
}

// TestActionButtonsKeepNativeSemantics 检查图标按钮没有多生成空控件，且保留原生名称与点击。
func TestActionButtonsKeepNativeSemantics(t *testing.T) {
	clicked := false
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			if primaryActionButton(c, "保存修改").Clicked() {
				clicked = true
			}
			actionButton(c, "刷新").Disabled(true)
		})
	}, 400, 160)
	count := 0
	for _, node := range tester.AccessAll() {
		if node.Role == ui.RoleButton {
			count++
			if node.Name == "" {
				t.Fatal("图标按钮生成了无名称的空按钮")
			}
		}
	}
	if count != 2 {
		t.Fatalf("预期2个原生按钮，实际%d", count)
	}
	if err := tester.Click("保存修改"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Fatal("图标包装影响了原生按钮点击")
	}
	refresh, ok := tester.AccessByRole(ui.RoleButton, "刷新")
	if !ok || !refresh.Disabled {
		t.Fatal("图标包装丢失禁用状态")
	}
}

// TestConnectionTestResultIsolation 检查旧测试结果与修改后的参数不能覆盖当前表单。
func TestConnectionTestResultIsolation(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewConnectionModal()
	app.syncConnFormNumbers()
	oldGeneration := app.ConnModalGeneration
	cfg := app.ConnForm.Clone()
	inputs := app.connectionTestInputs()
	app.closeConnectionModal()
	app.OpenNewConnectionModal()
	app.TestingConn = true
	app.TestConnStatus = "new session"
	app.finishConnectionTest(oldGeneration, cfg, inputs, time.Millisecond, nil)
	if !app.TestingConn || app.TestConnStatus != "new session" {
		t.Fatal("旧会话测试结果覆盖了新弹窗")
	}
	generation := app.ConnModalGeneration
	cfg = app.ConnForm.Clone()
	inputs = app.connectionTestInputs()
	app.ConnForm.Host = "changed.example"
	app.finishConnectionTest(generation, cfg, inputs, time.Millisecond, nil)
	if app.TestingConn || !strings.Contains(app.TestConnStatus, "参数已更改") {
		t.Fatal("参数修改后仍显示旧测试成功")
	}
	app.TestingConn = true
	generation = app.ConnModalGeneration
	app.invalidateConnectionTest()
	app.TestConnStatus = "失败: 保存连接配置"
	app.finishConnectionTest(generation, cfg, inputs, time.Millisecond, nil)
	if app.TestConnStatus != "失败: 保存连接配置" {
		t.Fatal("旧测试结果覆盖了保存错误")
	}
}

// TestConnectionNumericValidation 检查非法数字不会被静默替换为上一次配置。
func TestConnectionNumericValidation(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewConnectionModal()
	app.ConnPortStr = "invalid"
	if app.validateConnFormNumbers() == "" {
		t.Fatal("非法端口未拦截")
	}
	app.ConnPortStr = "6379"
	app.ConnScanCountStr = "0"
	if app.validateConnFormNumbers() == "" {
		t.Fatal("非法扫描步长未拦截")
	}
	app.ConnScanCountStr = "500"
	app.ConnDefaultDBStr = "-1"
	if app.validateConnFormNumbers() == "" {
		t.Fatal("非法数据库未拦截")
	}
	app.ConnDefaultDBStr = "99"
	if app.validateConnFormNumbers() != "" {
		t.Fatal("不应把自定义数据库数量限制为16")
	}
	tester := ui.NewTester(app.View, 980, 640)
	if err := tester.Click("保存连接配置"); err != nil {
		t.Fatal(err)
	}
	if app.ShowConnModal || app.Store.Config.Connections[len(app.Store.Config.Connections)-1].DefaultDB != 99 {
		t.Fatal("自定义数据库连接配置未正确保存")
	}
}

// TestModalBlocksWorkspaceMenus 检查四类弹窗的原生菜单与快捷键都遵守模态边界。
func TestModalBlocksWorkspaceMenus(t *testing.T) {
	for _, kind := range []string{"connection", "key", "transfer", "delete"} {
		t.Run(kind, func(t *testing.T) {
			app := newKeyEditorTestApp(t, true, nil)
			app.OpenCLITab(app.ActiveConnID)
			app.nativeMenu = app.buildNativeMenu()
			switch kind {
			case "connection":
				app.ShowConnModal = true
			case "key":
				app.ShowNewKeyModal = true
			case "transfer":
				app.ShowImportExportModal = true
			case "delete":
				app.ShowBatchDeleteModal = true
			}
			app.syncNativeMenu()
			for _, id := range []string{"new", "import", "new-key", "status", "cli", "pubsub", "slowlog", "logs", "close-tab", "close-all"} {
				item := app.nativeMenu.ItemByID(id)
				if item.IsEnabled() {
					t.Fatalf("弹窗打开时菜单仍可操作背景: %s", id)
				}
				item.Click(nil, nil)
			}
			if len(app.Tabs) != 1 || app.Tabs[0].Kind != TabKindCLI {
				t.Fatal("快捷键回调越过弹窗改变工作区")
			}
			if !app.nativeMenu.ItemByID("theme").IsEnabled() {
				t.Fatal("弹窗中应保留主题切换")
			}
		})
	}
}

// TestTabSelectionIdentity 检查关闭左侧标签不切走当前内容，并同步连接上下文。
func TestTabSelectionIdentity(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	first := app.ActiveConnID
	second := app.Store.Config.Connections[0].Clone()
	second.ID = "another-connection"
	app.Store.Config.Connections = append(app.Store.Config.Connections, second)
	app.Tabs = []*WorkspaceTab{{ID: "a", ConnID: first}, {ID: "b", ConnID: first}, {ID: "c", ConnID: second.ID}}
	app.ActiveTabIdx = 1
	app.CloseTabByID("a")
	if app.Tabs[app.ActiveTabIdx].ID != "b" {
		t.Fatal("关闭左侧标签导致当前标签意外切换")
	}
	app.activateTab(1)
	if app.ActiveConnID != second.ID {
		t.Fatal("标签切换后实例工具仍指向另一个连接")
	}
	app.CloseTabByID("b")
	if app.Tabs[app.ActiveTabIdx].ID != "c" || app.ActiveConnID != second.ID {
		t.Fatal("关闭其他标签破坏当前上下文")
	}
}

// TestActiveTabRevealedInNarrowWorkspace 检查窄工作区或侧栏变化后活动标签仍可见。
func TestActiveTabRevealedInNarrowWorkspace(t *testing.T) {
	app := newKeyEditorTestApp(t, false, nil)
	connID := app.ActiveConnID
	conn := app.Store.Config.Connections[0]
	app.Tabs = []*WorkspaceTab{
		{ID: "status:" + connID, Title: "Status: Native UI local test", Kind: TabKindStatus, ConnID: connID, ConnName: conn.Name, Status: &model.ServerStatus{RedisVersion: "7.4"}},
		{ID: "key:audit", Title: "new_key", Kind: TabKindKeyDetail, ConnID: connID, ConnName: conn.Name, Detail: &model.KeyDetail{Key: "new_key", Type: model.KeyTypeString, TTL: -1}, KeyRenameInput: "new_key", KeyTTLInput: "-1"},
		{ID: "cli:" + connID, Title: "CLI: Native UI local test", Kind: TabKindCLI, ConnID: connID, ConnName: conn.Name},
		{ID: "pubsub:" + connID, Title: "Pub/Sub: Native UI local test", Kind: TabKindPubSub, ConnID: connID, ConnName: conn.Name},
	}
	app.ActiveTabIdx = 0
	app.SidebarWidth = 200
	tester := ui.NewTester(app.View, 1400, 880)
	app.activateTab(3)
	tester.Frame()
	activeName := app.Tabs[app.ActiveTabIdx].Title
	if err := tester.Click(activeName); err != nil {
		t.Fatalf("宽窗口中的活动标签无法点击: %v", err)
	}

	// 窗口尺寸不变时，拖宽侧栏缩小工作区也要重新显示当前标签。
	app.SidebarWidth = 750
	tester.Frame()
	active, ok := tester.AccessByRole(ui.RoleButton, activeName)
	if !ok || active.Offscreen {
		t.Fatalf("侧栏变宽后活动标签仍不可见: found=%v offscreen=%v", ok, active.Offscreen)
	}
	if app.TabBarScroll.MaxX <= 0 || app.TabBarScroll.X <= 0 {
		t.Fatalf("侧栏变宽后活动标签未滚入工作区: X=%v MaxX=%v", app.TabBarScroll.X, app.TabBarScroll.MaxX)
	}
	if err := tester.Click(activeName); err != nil {
		t.Fatalf("侧栏变宽后活动标签无法点击: %v", err)
	}

	app.SidebarWidth = 336
	tester.SetSize(980, 640)
	tester.Frame()

	active, ok = tester.AccessByRole(ui.RoleButton, activeName)
	if !ok || active.Offscreen {
		t.Fatalf("激活标签 %q 后仍不可见: found=%v offscreen=%v", activeName, ok, active.Offscreen)
	}
	if app.TabBarScroll.X <= 0 {
		t.Fatalf("窄窗口的活动末尾标签未滚入视野，横向位置=%v", app.TabBarScroll.X)
	}
	if err := tester.Click(activeName); err != nil {
		t.Fatalf("活动标签标题无法点击: %v", err)
	}
	if app.ActiveTabIdx != 3 {
		t.Fatal("点击可见的活动标签后切换到了其他正文")
	}

	// 复现最小窗口下拖宽侧栏的原生交互，标签栏不能因父级几何变化而塌空。
	app.SidebarWidth = 455
	tester.Frame()
	active, ok = tester.AccessByRole(ui.RoleButton, activeName)
	if !ok || active.Offscreen || active.Bounds.W <= 0 || active.Bounds.H <= 0 {
		t.Fatalf("980 宽窗口拖宽侧栏后活动标签消失或没有布局边界: found=%v offscreen=%v bounds=%+v", ok, active.Offscreen, active.Bounds)
	}
	if err := tester.Click(activeName); err != nil {
		t.Fatalf("980 宽窗口拖宽侧栏后活动标签无法点击: %v", err)
	}

	app.activateTab(0)
	tester.Frame()
	firstName := app.Tabs[0].Title
	first, ok := tester.AccessByRole(ui.RoleButton, firstName)
	if !ok || first.Offscreen {
		t.Fatalf("切回首个标签后仍不可见: found=%v offscreen=%v", ok, first.Offscreen)
	}
	if err := tester.Click(firstName); err != nil {
		t.Fatalf("切回首个可见标签后标题无法点击: %v", err)
	}

	// 模拟横向容器收到用户的新滚动位置；后续普通帧不应反复拉回活动标签。
	manual := app.TabBarScroll.MaxX
	if manual <= 0 {
		t.Fatalf("窄窗口没有形成可滚动的标签栏: MaxX=%v", manual)
	}
	app.TabBarScroll.X = manual
	app.activateTab(0)
	tester.Frame()
	if app.TabBarScroll.X != manual {
		t.Fatalf("普通重绘覆盖了用户标签栏滚动: got %v, want %v", app.TabBarScroll.X, manual)
	}
}

// TestAppLogoAndIconEmbedded 验证内嵌的 "RM" + Redis 客户端主题 SVG Logo 与 PNG 图标资源可正常解析与渲染。
func TestAppLogoAndIconEmbedded(t *testing.T) {
	if AppLogoSVG == nil {
		t.Fatal("AppLogoSVG 未成功加载")
	}
	w, h := AppLogoSVG.Size()
	if w != 1024 || h != 1024 {
		t.Fatalf("AppLogoSVG 尺寸异常: %vx%v", w, h)
	}
	if len(AppIconPNG) == 0 {
		t.Fatal("AppIconPNG 未成功内嵌")
	}
	bmp, err := ui.DecodeBitmap(AppIconPNG)
	if err != nil || bmp == nil {
		t.Fatalf("AppIconPNG 解码失败: %v", err)
	}
	if bw, bh := bmp.Size(); bw != 256 || bh != 256 {
		t.Fatalf("AppIconPNG 尺寸应为 256x256，实际为 %vx%v", bw, bh)
	}
}

// TestStatusResultKeepsWorkspaceContext 检查监控页激活与背景刷新都不混用连接上下文。
func TestStatusResultKeepsWorkspaceContext(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	a := app.Store.Config.Connections[0]
	b := a.Clone()
	b.ID = "connection-b"
	app.Store.Config.Connections = append(app.Store.Config.Connections, b)
	app.OpenOrUpdateStatusTab(a, &model.ServerStatus{RedisVersion: "7.4"})
	app.OpenCLITab(b.ID)
	activeID := app.Tabs[app.ActiveTabIdx].ID
	if app.ActiveConnID != b.ID {
		t.Fatal("打开连接B标签后仍指向连接A")
	}
	app.updateStatusTab(a, &model.ServerStatus{RedisVersion: "8.0"}, false)
	if app.ActiveConnID != b.ID || app.Tabs[app.ActiveTabIdx].ID != activeID {
		t.Fatal("后台监控响应抢走当前连接或标签")
	}
	app.OpenOrUpdateStatusTab(a, &model.ServerStatus{RedisVersion: "8.1"})
	if app.ActiveConnID != a.ID || app.Tabs[app.ActiveTabIdx].ConnID != a.ID {
		t.Fatal("主动打开监控页时连接上下文未同步")
	}
}
