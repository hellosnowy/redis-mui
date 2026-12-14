package app

import (
	"context"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// TestReloadClearsCollectionEditIdentity 检查结果变更后不把旧行内容写入新选中行。
func TestReloadClearsCollectionEditIdentity(t *testing.T) {
	for _, kind := range []model.KeyType{model.KeyTypeHash, model.KeyTypeList, model.KeyTypeSet, model.KeyTypeZSet, model.KeyTypeStream} {
		t.Run(string(kind), func(t *testing.T) {
			tab := NewWorkspaceTab("key:"+string(kind), "sample:key", TabKindKeyDetail, "", "")
			tab.SelectedRow.Set(0)
			tab.EditOriginalKey.Set("old-member")
			tab.EditFieldKey.Set("old-field")
			tab.EditFieldVal.Set("old-value")
			tab.EditFieldTTL.Set("60")
			tab.EditZSetScore.Set("8")
			detail := &model.KeyDetail{Key: "sample:key", Type: kind, TTL: 120, ListItems: []model.ListElementItem{{Index: 8, Value: "new-value"}}}
			applyLoadedKeyDetail(tab, detail)
			wantFieldKey := ""
			if kind == model.KeyTypeStream {
				wantFieldKey = "*"
			}
			if tab.Detail.Peek() != detail || tab.SelectedRow.Peek() != -1 || tab.EditOriginalKey.Peek() != "" || tab.EditFieldKey.Peek() != wantFieldKey || tab.EditFieldVal.Peek() != "" {
				t.Fatal("刷新后仍保留旧行的选中编辑身份")
			}
			if tab.KeyRenameInput.Peek() != detail.Key || tab.KeyTTLInput.Peek() != "120" {
				t.Fatal("键元信息未同步")
			}
		})
	}
}

// TestActionButtonsKeepNativeSemantics 检查图标按钮没有多生成空控件，且保留原生名称与点击。
func TestActionButtonsKeepNativeSemantics(t *testing.T) {
	clicked := ui.NewSignal(false)
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			primaryActionButton("保存修改").OnClick(func() {
				clicked.Set(true)
			})
			actionButton("刷新").Disabled(true)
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
	if !clicked.Peek() {
		t.Fatal("图标包装影响了原生按钮点击")
	}
	refresh, ok := tester.AccessByRole(ui.RoleButton, "刷新")
	if !ok || !refresh.Disabled {
		t.Fatal("图标包装丢失禁用状态")
	}
	assertNoReactiveIssues(t, tester)
}

// TestConnectionTestResultIsolation 检查旧测试结果与修改后的参数不能覆盖当前表单。
func TestConnectionTestResultIsolation(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewConnectionModal()
	app.syncConnFormNumbers()
	oldGeneration := app.ConnModalGeneration
	cfg := app.buildConnFormFromSignals()
	inputs := app.connectionTestInputs()
	app.closeConnectionModal()
	app.OpenNewConnectionModal()
	app.TestingConn.Set(true)
	app.TestConnStatus.Set("new session")
	app.finishConnectionTest(oldGeneration, cfg, inputs, time.Millisecond, nil)
	if !app.TestingConn.Peek() || app.TestConnStatus.Peek() != "new session" {
		t.Fatal("旧会话测试结果覆盖了新弹窗")
	}
	generation := app.ConnModalGeneration
	cfg = app.buildConnFormFromSignals()
	inputs = app.connectionTestInputs()
	app.ConnHost.Set("changed.example")
	app.finishConnectionTest(generation, cfg, inputs, time.Millisecond, nil)
	if app.TestingConn.Peek() || !strings.Contains(app.TestConnStatus.Peek(), "参数已更改") {
		t.Fatal("参数修改后仍显示旧测试成功")
	}
	app.TestingConn.Set(true)
	generation = app.ConnModalGeneration
	app.invalidateConnectionTest()
	app.TestConnStatus.Set("失败: 保存连接配置")
	app.finishConnectionTest(generation, cfg, inputs, time.Millisecond, nil)
	if app.TestConnStatus.Peek() != "失败: 保存连接配置" {
		t.Fatal("旧测试结果覆盖了保存错误")
	}
}

// TestConnectionNumericValidation 检查非法数字不会被静默替换为上一次配置。
func TestConnectionNumericValidation(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewConnectionModal()
	app.ConnPortStr.Set("invalid")
	if app.validateConnFormNumbers() == "" {
		t.Fatal("非法端口未拦截")
	}
	app.ConnPortStr.Set("6379")
	app.ConnScanCountStr.Set("0")
	if app.validateConnFormNumbers() == "" {
		t.Fatal("非法扫描步长未拦截")
	}
	app.ConnScanCountStr.Set("500")
	app.ConnDefaultDBStr.Set("-1")
	if app.validateConnFormNumbers() == "" {
		t.Fatal("非法数据库未拦截")
	}
	app.ConnDefaultDBStr.Set("99")
	if app.validateConnFormNumbers() != "" {
		t.Fatal("不应把自定义数据库数量限制为16")
	}
	tester := ui.NewTester(app.View, 980, 640)
	if err := tester.Click("保存连接配置"); err != nil {
		t.Fatal(err)
	}
	if app.ShowConnModal.Peek() || app.Store.Config.Connections[len(app.Store.Config.Connections)-1].DefaultDB != 99 {
		t.Fatal("自定义数据库连接配置未正确保存")
	}
	assertNoReactiveIssues(t, tester)
}

// TestModalBlocksWorkspaceMenus 检查四类弹窗的原生菜单与快捷键都遵守模态边界。
func TestModalBlocksWorkspaceMenus(t *testing.T) {
	for _, kind := range []string{"connection", "key", "transfer", "delete"} {
		t.Run(kind, func(t *testing.T) {
			app := newKeyEditorTestApp(t, true, nil)
			app.OpenCLITab(app.ActiveConnID.Peek())
			app.nativeMenu = app.buildNativeMenu()
			switch kind {
			case "connection":
				app.ShowConnModal.Set(true)
			case "key":
				app.ShowNewKeyModal.Set(true)
			case "transfer":
				app.ShowImportExportModal.Set(true)
			case "delete":
				app.ShowBatchDeleteModal.Set(true)
			}
			app.syncNativeMenu()
			for _, id := range []string{"new", "import", "new-key", "status", "cli", "pubsub", "slowlog", "logs", "close-tab", "close-all"} {
				item := app.nativeMenu.ItemByID(id)
				if item.IsEnabled() {
					t.Fatalf("弹窗打开时菜单仍可操作背景: %s", id)
				}
				item.Click(nil, nil)
			}
			tabs := app.Tabs.Peek()
			if len(tabs) != 1 || tabs[0].Kind != TabKindCLI {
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
	first := app.ActiveConnID.Peek()
	second := app.Store.Config.Connections[0].Clone()
	second.ID = "another-connection"
	app.Store.Config.Connections = append(app.Store.Config.Connections, second)
	app.syncConnections()
	app.Tabs.Set([]*WorkspaceTab{
		NewWorkspaceTab("a", "a", TabKindCLI, first, ""),
		NewWorkspaceTab("b", "b", TabKindCLI, first, ""),
		NewWorkspaceTab("c", "c", TabKindCLI, second.ID, ""),
	})
	app.ActiveTabIdx.Set(1)
	app.CloseTabByID("a")
	if app.Tabs.Peek()[app.ActiveTabIdx.Peek()].ID != "b" {
		t.Fatal("关闭左侧标签导致当前标签意外切换")
	}
	app.activateTab(1)
	if app.ActiveConnID.Peek() != second.ID {
		t.Fatal("标签切换后实例工具仍指向另一个连接")
	}
	app.CloseTabByID("b")
	if app.Tabs.Peek()[app.ActiveTabIdx.Peek()].ID != "c" || app.ActiveConnID.Peek() != second.ID {
		t.Fatal("关闭其他标签破坏当前上下文")
	}
}

// TestSingleViewReplacementAndNoTabBar 检查已移除多标签切换栏，保留实例工具栏且打开视图以替换方式切换并清理旧订阅。
func TestSingleViewReplacementAndNoTabBar(t *testing.T) {
	for _, size := range [][2]int{{1400, 880}, {980, 640}} {
		app := newKeyEditorTestApp(t, true, nil)
		connID := app.ActiveConnID.Peek()
		conn := app.Store.Config.Connections[0]
		tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))

		app.OpenOrUpdateStatusTab(conn, &model.ServerStatus{RedisVersion: "7.4"})
		tester.Frame()
		if len(app.Tabs.Peek()) != 1 || app.Tabs.Peek()[0].Kind != TabKindStatus {
			t.Fatalf("打开 Status 后视图数量或类型异常: %d", len(app.Tabs.Peek()))
		}

		// 打开 Pub/Sub 并挂载一个可观测取消状态的上下文
		app.OpenPubSubTab(connID)
		tester.Frame()
		if len(app.Tabs.Peek()) != 1 || app.Tabs.Peek()[0].Kind != TabKindPubSub {
			t.Fatalf("打开 Pub/Sub 后未替换前一个视图: %d", len(app.Tabs.Peek()))
		}
		ctx, cancel := context.WithCancel(context.Background())
		app.Tabs.Peek()[0].CancelPubSub = cancel

		// 切换到 CLI，旧 Pub/Sub 应被替换且取消订阅协程
		app.OpenCLITab(connID)
		tester.Frame()
		if len(app.Tabs.Peek()) != 1 || app.Tabs.Peek()[0].Kind != TabKindCLI {
			t.Fatalf("打开 CLI 后未替换 Pub/Sub 视图: %d", len(app.Tabs.Peek()))
		}
		if ctx.Err() == nil {
			t.Fatal("替换离开 Pub/Sub 视图后未取消订阅协程")
		}

		// 切换到 SlowLog、ExecLog 始终维持单视图替换
		app.OpenSlowLogTab(connID)
		tester.Frame()
		if len(app.Tabs.Peek()) != 1 || app.Tabs.Peek()[0].Kind != TabKindSlowLog {
			t.Fatalf("打开 SlowLog 后视图未替换: %d", len(app.Tabs.Peek()))
		}
		app.OpenExecLogTab()
		tester.Frame()
		if len(app.Tabs.Peek()) != 1 || app.Tabs.Peek()[0].Kind != TabKindExecLog {
			t.Fatalf("打开 ExecLog 后视图未替换: %d", len(app.Tabs.Peek()))
		}

		// 再切换回 Status，确保多标签关闭按钮不存在且 4 个实例工具入口全在屏内可见
		app.OpenOrUpdateStatusTab(conn, &model.ServerStatus{RedisVersion: "7.4"})
		tester.Frame()
		for _, node := range tester.AccessAll() {
			if node.Role == ui.RoleButton && (node.Name == "关闭标签页" || node.Name == "关闭全部") {
				t.Fatalf("不应再渲染多标签关闭按钮: %s", node.Name)
			}
		}
		for _, tool := range []string{"Status 监控", "CLI 控制台", "Pub/Sub", "慢查询日志"} {
			btn, ok := tester.AccessByRole(ui.RoleButton, tool)
			if !ok || btn.Offscreen || btn.Bounds.W <= 0 || btn.Bounds.H <= 0 {
				t.Fatalf("%dx%d 下实例工具 %q 不可见或被折叠: ok=%v node=%+v", size[0], size[1], tool, ok, btn)
			}
		}
		assertNoReactiveIssues(t, tester)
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
	app.syncConnections()
	app.OpenOrUpdateStatusTab(a, &model.ServerStatus{RedisVersion: "7.4"})
	app.OpenCLITab(b.ID)
	activeID := app.Tabs.Peek()[app.ActiveTabIdx.Peek()].ID
	if app.ActiveConnID.Peek() != b.ID {
		t.Fatal("打开连接B标签后仍指向连接A")
	}
	app.updateStatusTab(a, &model.ServerStatus{RedisVersion: "8.0"}, false)
	if app.ActiveConnID.Peek() != b.ID || app.Tabs.Peek()[app.ActiveTabIdx.Peek()].ID != activeID {
		t.Fatal("后台监控响应抢走当前连接或标签")
	}
	app.OpenOrUpdateStatusTab(a, &model.ServerStatus{RedisVersion: "8.1"})
	if app.ActiveConnID.Peek() != a.ID || app.Tabs.Peek()[app.ActiveTabIdx.Peek()].ConnID != a.ID {
		t.Fatal("主动打开监控页时连接上下文未同步")
	}
}
