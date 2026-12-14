package app

import "github.com/egoist/mygo"

// buildNativeMenu 统一系统菜单的中文文案、快捷键和当前连接操作。
func (app *Application) buildNativeMenu() *mygo.Menu {
	action := func(id, label, shortcut string, run func()) *mygo.MenuItem {
		return &mygo.MenuItem{ID: id, Label: label, Accelerator: shortcut,
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				app.RunUI(func() {
					if app.hasOpenModal() && id != "theme" {
						return
					}
					run()
				})
			}}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "连接", Submenu: []*mygo.MenuItem{
			action("new", "新建连接…", "CmdOrCtrl+N", app.OpenNewConnectionModal),
			action("import", "导入 / 导出…", "", app.OpenImportExportModal),
			mygo.Separator(),
			{Label: "退出", Accelerator: "CmdOrCtrl+Q", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { mygo.App.Quit() }},
		}},
		{Label: "编辑", Submenu: []*mygo.MenuItem{
			{Label: "撤销", Role: mygo.RoleUndo}, {Label: "重做", Role: mygo.RoleRedo},
			mygo.Separator(),
			{Label: "剪切", Role: mygo.RoleCut}, {Label: "复制", Role: mygo.RoleCopy},
			{Label: "粘贴", Role: mygo.RolePaste}, {Label: "全选", Role: mygo.RoleSelectAll},
		}},
		{Label: "工具", Submenu: []*mygo.MenuItem{
			action("new-key", "新建 Key…", "CmdOrCtrl+Shift+N", func() { app.OpenNewKeyModal(app.ActiveConnID.Peek(), "") }),
			mygo.Separator(),
			action("status", "实例监控", "CmdOrCtrl+1", func() { app.openInstanceTool(TabKindStatus) }),
			action("cli", "CLI 控制台", "CmdOrCtrl+2", func() { app.openInstanceTool(TabKindCLI) }),
			action("pubsub", "Pub/Sub", "CmdOrCtrl+3", func() { app.openInstanceTool(TabKindPubSub) }),
			action("slowlog", "慢查询日志", "CmdOrCtrl+4", func() { app.openInstanceTool(TabKindSlowLog) }),
			mygo.Separator(),
			action("logs", "命令日志", "CmdOrCtrl+L", app.OpenExecLogTab),
		}},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			action("theme", "切换深色 / 浅色主题", "CmdOrCtrl+T", app.ToggleTheme),
			mygo.Separator(),
			action("close-tab", "关闭当前标签", "CmdOrCtrl+W", func() {
				tabs := app.Tabs.Peek()
				idx := app.ActiveTabIdx.Peek()
				if idx >= 0 && idx < len(tabs) {
					app.CloseTabByID(tabs[idx].ID)
				}
			}),
			action("close-all", "关闭全部标签", "CmdOrCtrl+Shift+W", app.closeAllTabs),
		}},
	})
}

// syncNativeMenu 仅在状态变化时更新系统菜单，避免无谓更新原生菜单。
func (app *Application) syncNativeMenu() {
	if app.nativeMenu == nil {
		return
	}
	connID := app.ActiveConnID.Get()
	rt := app.Runtimes[connID]
	connected := rt != nil && rt.Connected.Get()
	connecting := rt != nil && rt.Connecting.Get()
	_ = app.ConnectionsVersion.Get()
	tabsCount := len(app.Tabs.Get())
	newKeyBusy := app.NewKeyBusy.Get()
	modalOpen := app.hasOpenModal()
	for _, id := range []string{"new", "import", "new-key", "status", "cli", "pubsub", "slowlog", "logs", "close-tab", "close-all"} {
		enabled := connected && !modalOpen
		if id == "new" || id == "import" {
			enabled = !modalOpen
		}
		if id == "close-tab" || id == "close-all" {
			enabled = tabsCount > 0 && !modalOpen
		}
		if id == "logs" {
			enabled = !modalOpen
		}
		if id == "new-key" {
			cfg, ok := app.findConnectionConfig(connID)
			enabled = connected && ok && !cfg.ReadOnly && !connecting && !newKeyBusy && !modalOpen
		}
		if item := app.nativeMenu.ItemByID(id); item != nil && item.IsEnabled() != enabled {
			item.SetEnabled(enabled)
		}
	}
}

// hasOpenModal 为原生菜单和窗口内对话框复用同一个模态边界。
func (app *Application) hasOpenModal() bool {
	return app.ShowConnModal.Get() ||
		app.ShowNewKeyModal.Get() ||
		app.ShowImportExportModal.Get() ||
		app.ShowBatchDeleteModal.Get() ||
		app.ShowSingleDeleteModal.Get()
}

// openInstanceTool 为工具栏和系统菜单复用在线检查与入口行为。
func (app *Application) openInstanceTool(kind TabKind) {
	connID := app.ActiveConnID.Peek()
	rt := app.Runtimes[connID]
	if rt == nil || !rt.Connected.Peek() {
		return
	}
	switch kind {
	case TabKindStatus:
		app.RefreshServerStatusAsync(connID)
	case TabKindCLI:
		app.OpenCLITab(connID)
	case TabKindPubSub:
		app.OpenPubSubTab(connID)
	case TabKindSlowLog:
		app.OpenSlowLogTab(connID)
	}
}

// closeAllTabs 同步释放订阅，与工作区关闭全部操作保持一致。
func (app *Application) closeAllTabs() {
	for _, tab := range app.Tabs.Peek() {
		if tab.CancelPubSub != nil {
			tab.CancelPubSub()
		}
	}
	app.Tabs.Set(nil)
	app.ActiveTabIdx.Set(0)
}
