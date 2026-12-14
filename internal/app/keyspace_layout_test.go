package app

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
	"redis-mui/internal/util"
)

func accessWithValue(t *testing.T, tester *ui.Tester, role ui.AccessRole, value string) ui.AccessInfo {
	t.Helper()
	for _, node := range tester.AccessAll() {
		if node.Role == role && node.Value == value {
			return node
		}
	}
	t.Fatalf("%v with value %q was not rendered", role, value)
	return ui.AccessInfo{}
}

func buttonContaining(t *testing.T, tester *ui.Tester, token string) ui.AccessInfo {
	t.Helper()
	for _, node := range tester.AccessAll() {
		if node.Role == ui.RoleButton && strings.Contains(node.Name, token) {
			return node
		}
	}
	t.Fatalf("button containing %q was not rendered", token)
	return ui.AccessInfo{}
}

func requireOnScreen(t *testing.T, node ui.AccessInfo, width, height int) {
	t.Helper()
	b := node.Bounds
	if node.Offscreen || b.W <= 0 || b.H <= 0 || b.X < 0 || b.Y < 0 || b.X+b.W > float32(width)+1 || b.Y+b.H > float32(height)+1 {
		t.Fatalf("%s is clipped or outside %dx%d: offscreen=%v bounds=%+v", node.Name, width, height, node.Offscreen, b)
	}
}

func centerY(r ui.Rect) float32 { return r.Y + r.H/2 }

// TestKeyMetadataLayoutAtWideAndCompactSizes 检查宽窗口同行、窄窗口整组换行及双主题控件边界。
func TestKeyMetadataLayoutAtWideAndCompactSizes(t *testing.T) {
	sizes := []struct{ width, height int }{{1400, 880}, {1100, 760}, {980, 640}}
	for _, dark := range []bool{true, false} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s_%dx%d", theme, size.width, size.height), func(t *testing.T) {
				fixture := makeKeyEditorFixture(model.KeyTypeString)
				app := newKeyEditorTestApp(t, dark, fixture.tab)
				tester := ui.NewTester(app.View, float32(size.width), float32(size.height))
				key := accessWithValue(t, tester, ui.RoleTextField, fixture.key)
				ttl := accessWithValue(t, tester, ui.RoleTextField, fixture.ttl)
				ttlButton := buttonContaining(t, tester, "TTL")
				for _, node := range []ui.AccessInfo{key, ttl, ttlButton} {
					requireOnScreen(t, node, size.width, size.height)
				}
				if math.Abs(float64(centerY(ttl.Bounds)-centerY(ttlButton.Bounds))) > 12 {
					t.Fatalf("TTL input and action split across rows: input=%+v button=%+v", ttl.Bounds, ttlButton.Bounds)
				}
				if app.workspaceWidth(float32(size.width)) >= 580 && math.Abs(float64(centerY(key.Bounds)-centerY(ttl.Bounds))) > 12 {
					t.Fatalf("key and TTL metadata no longer share a row at %dx%d: key=%+v ttl=%+v", size.width, size.height, key.Bounds, ttl.Bounds)
				}
				saveTestScreenshot(t, tester, fmt.Sprintf("keyspace_metadata_%s_%dx%d.png", theme, size.width, size.height))
				assertNoReactiveIssues(t, tester)
			})
		}
	}
}

// TestKeyspaceSidebarLayoutAndSelectedFolderColor 检查第二栏工具分组及窗口失焦后的柔和目录选中色。
func TestKeyspaceSidebarLayoutAndSelectedFolderColor(t *testing.T) {
	sizes := []struct{ width, height, connW, keyspaceW int }{
		{1400, 880, 350, 330},
		{1400, 880, 300, 260},
		{980, 640, 220, 260},
	}
	for _, dark := range []bool{true, false} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s_%dx%d_keyspace%d", theme, size.width, size.height, size.keyspaceW), func(t *testing.T) {
				fixture := makeKeyEditorFixture(model.KeyTypeString)
				app := newKeyEditorTestApp(t, dark, fixture.tab)
				app.ConnPaneWidth.Set(float32(size.connW))
				app.KeyspacePaneWidth.Set(float32(size.keyspaceW))
				rt := app.ensureRuntime(app.ActiveConnID.Peek())
				keys := []string{"f:alpha", "f:beta"}
				rt.Keys.Set(keys)
				rt.TreeRoots = util.BuildKeyTree(keys, ":")
				rt.ExpandedFolders = map[string]bool{"f": true}
				rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
				rt.SelectedRowIdx.Set(0)
				rt.HasMoreKeys.Set(false)
				tester := ui.NewTester(app.View, float32(size.width), float32(size.height))
				tester.SetWindowActive(false)
				saveTestScreenshot(t, tester, fmt.Sprintf("keyspace_folder_%s_%dx%d_kp%d.png", theme, size.width, size.height, size.keyspaceW))
				heading := ""
				for _, text := range tester.Texts() {
					if strings.Contains(text, "键空间") {
						heading = text
						break
					}
				}
				headingBounds, headingVisible := tester.Find(heading)
				if heading == "" || !headingVisible {
					t.Fatalf("keyspace heading is not visible; texts=%v", tester.Texts())
				}
				leftBound := app.effectiveConnPaneWidth(float32(size.width))
				rightBound := leftBound + app.effectiveKeyspacePaneWidth(float32(size.width)) + 3
				buttons := make([]ui.AccessInfo, 0)
				for _, node := range tester.AccessAll() {
					if node.Role != ui.RoleButton || node.Offscreen || node.Bounds.X < leftBound || node.Bounds.X >= rightBound || node.Bounds.Y < headingBounds.Y {
						continue
					}
					requireOnScreen(t, node, size.width, size.height)
					if node.Bounds.X+node.Bounds.W > rightBound+2 {
						t.Fatalf("keyspace button extends beyond its [%v,%v]px bound: %q at %+v", leftBound, rightBound, node.Name, node.Bounds)
					}
					buttons = append(buttons, node)
				}
				var newKey ui.AccessInfo
				for _, node := range buttons {
					if strings.Contains(node.Name, "新建Key") {
						newKey = node
					}
				}
				refresh := buttonContaining(t, tester, "键空间")
				continueScan := buttonContaining(t, tester, "继续扫描")
				batchScan := buttonContaining(t, tester, "批量扫描")
				if newKey.Name == "" {
					t.Fatal("new-key button was not found inside the keyspace pane")
				}
				if math.Abs(float64(centerY(newKey.Bounds)-centerY(refresh.Bounds))) > 3 || refresh.Bounds.X < newKey.Bounds.X+newKey.Bounds.W {
					t.Fatalf("new-key and refresh controls are not grouped on one row: new=%+v refresh=%+v", newKey.Bounds, refresh.Bounds)
				}
				if !continueScan.Disabled || !batchScan.Disabled || math.Abs(float64(centerY(continueScan.Bounds)-centerY(batchScan.Bounds))) > 3 {
					t.Fatalf("continue/batch scan controls are not grouped on one row: continue=%+v batch=%+v", continueScan, batchScan)
				}
				if continueScan.Bounds.X < leftBound || batchScan.Bounds.X+batchScan.Bounds.W > rightBound+2 {
					t.Fatalf("scan buttons outside keyspace pane bounds [%v,%v]: continue=%+v batch=%+v", leftBound, rightBound, continueScan.Bounds, batchScan.Bounds)
				}

				folderLabel := ""
				for _, text := range tester.Texts() {
					if strings.Contains(text, "f (2)") {
						folderLabel = text
						break
					}
				}
				folder, ok := tester.Find(folderLabel)
				if folderLabel == "" || !ok {
					t.Fatalf("selected folder row is not visible; texts=%v", tester.Texts())
				}
				img := tester.Image()
				want := GetPalette(dark).AccentSoft
				x0 := int(folder.X + folder.W + 10)
				y0 := int(centerY(folder))
				matched := false
				for y := y0 - 2; y <= y0+2; y++ {
					for x := x0; x < x0+12; x++ {
						got := img.RGBAAt(x, y)
						if got.R == want.R && got.G == want.G && got.B == want.B && got.A == want.A {
							matched = true
						}
					}
				}
				if !matched {
					t.Fatalf("selected folder row has no AccentSoft pixel near (%d,%d); want RGBA(%d,%d,%d,%d)", x0, y0, want.R, want.G, want.B, want.A)
				}
				assertNoReactiveIssues(t, tester)
			})
		}
	}
}

// TestThreeColumnHomeLayout 验证首页三栏（350/330 默认栏宽、顶部工具与多标签横跨键空间与键详情、树形多级子节点缩进）及交互联动。
func TestThreeColumnHomeLayout(t *testing.T) {
	for _, dark := range []bool{true, false} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range [][2]int{{1400, 880}, {980, 640}} {
			t.Run(fmt.Sprintf("%s_%dx%d", theme, size[0], size[1]), func(t *testing.T) {
				fixture := makeKeyEditorFixture(model.KeyTypeString)
				app := newKeyEditorTestApp(t, dark, fixture.tab)
				if app.ConnPaneWidth.Peek() != 350 || app.KeyspacePaneWidth.Peek() != 330 {
					t.Fatalf("默认三栏宽度应为 350 / 330，实际为 conn=%v keyspace=%v", app.ConnPaneWidth.Peek(), app.KeyspacePaneWidth.Peek())
				}

				primaryConn := app.Store.Config.Connections[0]
				primaryConn.Name = "主库集群节点"
				primaryConn.Group = "生产环境"
				primaryConn.Host = "192.168.58.14"
				_ = app.Store.UpsertConnection(primaryConn)

				secondaryConn := model.ConnectionConfig{
					ID:        "conn-dev-2",
					Name:      "本地测试实例",
					Group:     "开发环境",
					Mode:      model.ModeStandalone,
					Host:      "127.0.0.1",
					Port:      6380,
					DefaultDB: 0,
					Separator: ":",
					ScanCount: 500,
				}
				_ = app.Store.UpsertConnection(secondaryConn)
				app.syncConnections()
				app.ensureRuntime(secondaryConn.ID)

				rt := app.ensureRuntime(primaryConn.ID)
				rt.DBCounts.Set(map[int]int64{0: 3, 2: 18})
				rt.SelectedDBOption.Set("DB0 (3)")
				keys := []string{"user:1001:session_item", "user:1002:other", "app:config"}
				rt.Keys.Set(keys)
				rt.TreeRoots = util.BuildKeyTree(keys, ":")
				rt.ExpandedFolders = map[string]bool{"user": true, "user:1001": true}
				rt.FlatRows.Set(util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders))
				rt.HasMoreKeys.Set(true)

				tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
				saveTestScreenshot(t, tester, fmt.Sprintf("three_col_%s_%dx%d.png", theme, size[0], size[1]))

				// 1. 验证第一栏（连接列表）元素位于最左侧区间 [0, effConnW]
				connSearch, ok := tester.AccessByRole(ui.RoleTextField, "搜索连接")
				if !ok {
					t.Fatal("第一栏连接搜索框未渲染")
				}
				requireOnScreen(t, connSearch, size[0], size[1])
				effConnW := app.effectiveConnPaneWidth(float32(size[0]))
				effKeyspaceW := app.effectiveKeyspacePaneWidth(float32(size[0]))
				if connSearch.Bounds.X+connSearch.Bounds.W > effConnW+2 {
					t.Fatalf("连接搜索框越出第一栏边界 %v: %+v", effConnW, connSearch.Bounds)
				}
				if !tester.HasText("db0 (3)") || !tester.HasText("db2 (18)") {
					t.Fatal("第一栏未展示活动连接的在线数据库列表")
				}

				// 2. 验证第二栏（键空间数据）元素位于中间区间 [effConnW, effConnW+effKeyspaceW]
				newKeyBtn := buttonContaining(t, tester, "新建Key")
				requireOnScreen(t, newKeyBtn, size[0], size[1])
				if newKeyBtn.Bounds.X < effConnW || newKeyBtn.Bounds.X+newKeyBtn.Bounds.W > effConnW+effKeyspaceW+4 {
					t.Fatalf("键空间按钮未位于第二栏 [%v,%v]: %+v", effConnW, effConnW+effKeyspaceW, newKeyBtn.Bounds)
				}

				// 3. 验证第三栏（选中键详情）元素位于最右侧区间 [effConnW+effKeyspaceW, width]
				keyNameField, ok := tester.AccessByRole(ui.RoleTextField, "Key 名称")
				if !ok {
					t.Fatal("第三栏选中键详情未渲染")
				}
				requireOnScreen(t, keyNameField, size[0], size[1])
				if keyNameField.Bounds.X < effConnW+effKeyspaceW {
					t.Fatalf("键详情未位于第三栏起始边界 %v 之后: %+v", effConnW+effKeyspaceW, keyNameField.Bounds)
				}

				// 验证三栏严格的水平顺序：第一栏 < 第二栏 < 第三栏
				if connSearch.Bounds.X+connSearch.Bounds.W > newKeyBtn.Bounds.X ||
					newKeyBtn.Bounds.X+newKeyBtn.Bounds.W > keyNameField.Bounds.X {
					t.Fatalf("三栏水平顺序或边界异常: col1=%+v col2=%+v col3=%+v",
						connSearch.Bounds, newKeyBtn.Bounds, keyNameField.Bounds)
				}

				// 4. 验证已移除多标签栏且实例工具栏横跨在键空间与键详情上方
				for _, node := range tester.AccessAll() {
					if node.Role == ui.RoleButton && (node.Name == "关闭标签页" || node.Name == "关闭全部") {
						t.Fatalf("不应再显示多标签关闭按钮: %s", node.Name)
					}
				}
				keyspaceHeading, ok := tester.Find("键空间")
				if !ok {
					t.Fatal("键空间标题未渲染")
				}
				statusBtn := buttonContaining(t, tester, "Status 监控")
				slowlogBtn := buttonContaining(t, tester, "慢查询日志")
				for _, hdrNode := range []ui.AccessInfo{statusBtn, slowlogBtn} {
					requireOnScreen(t, hdrNode, size[0], size[1])
					if hdrNode.Bounds.X < effConnW {
						t.Fatalf("顶部横跨元素越入第一栏 %v: %+v", effConnW, hdrNode.Bounds)
					}
					if hdrNode.Bounds.Y+hdrNode.Bounds.H > keyspaceHeading.Y+2 || hdrNode.Bounds.Y+hdrNode.Bounds.H > keyNameField.Bounds.Y+2 {
						t.Fatalf("顶部横跨元素未位于键空间与键详情上方: hdr=%+v keyspace=%+v detail=%+v", hdrNode.Bounds, keyspaceHeading, keyNameField.Bounds)
					}
				}
				// 实例工具栏横跨范围应进入键空间与键详情两栏上方（左端在键空间区间内或连接名在其左，右端跨越到第三栏之上或工具条覆盖）
				if slowlogBtn.Bounds.X+slowlogBtn.Bounds.W <= effConnW+effKeyspaceW {
					t.Fatalf("实例工具栏未横跨至第三栏上方: slowlog=%+v detailStart=%v", slowlogBtn.Bounds, effConnW+effKeyspaceW)
				}

				// 5. 验证树形列表每下一层子节点都有明确递进缩进
				d0, ok0 := tester.Find("▼ user (2)")
				d1, ok1 := tester.Find("▼ 1001 (1)")
				d2, ok2 := tester.Find("session_item")
				if !ok0 || !ok1 || !ok2 {
					t.Fatalf("多级键树节点未完整渲染: ok0=%v ok1=%v ok2=%v texts=%v", ok0, ok1, ok2, tester.Texts())
				}
				if d1.X < d0.X+14 {
					t.Fatalf("第1层子目录未相对第0层缩进: d0=%+v d1=%+v", d0, d1)
				}
				if d2.X < d1.X+14 {
					t.Fatalf("第2层叶子节点未相对第1层子目录缩进: d1=%+v d2=%+v", d1, d2)
				}

				// 6. 在宽屏下验证连接搜索与切换联动
				if size[0] == 1400 {
					app.ConnFilter.Set("本地测试")
					tester.Frame()
					if !tester.HasText("127.0.0.1:6380") || tester.HasText("192.168.58.14:6379") {
						t.Fatal("第一栏连接搜索筛选未正确过滤列表")
					}
					clearBtn, ok := tester.AccessByRole(ui.RoleButton, "清除连接筛选")
					if !ok {
						t.Fatal("连接搜索框有内容时应显示清除按钮")
					}
					if err := tester.Click(clearBtn.Name); err != nil {
						t.Fatal(err)
					}
					tester.Frame()
					if !tester.HasText("192.168.58.14:6379") {
						t.Fatal("清除筛选后未恢复完整连接列表")
					}

					// 切换选中第二个未连接实例，第二栏应立即切换显示该实例的状态提示
					app.ActiveConnID.Set(secondaryConn.ID)
					tester.Frame()
					if !tester.HasText("本地测试实例") || !tester.HasText("连接尚未就绪") {
						t.Fatal("切换活动连接后第二栏未同步更新目标连接状态")
					}
				}
				assertNoReactiveIssues(t, tester)
			})
		}
	}
}

// TestKeyDetailToolbarAlignment 验证 String 格式栏、键元数据操作栏及 List/Set/ZSet 搜索栏在垂直方向严格居中对齐。
func TestKeyDetailToolbarAlignment(t *testing.T) {
	t.Run("string_and_metadata", func(t *testing.T) {
		fixture := makeKeyEditorFixture(model.KeyTypeString)
		app := newKeyEditorTestApp(t, true, fixture.tab)
		tester := ui.NewTester(app.View, 1400, 880)

		formatSel, ok := tester.AccessByRole(ui.RolePopUpButton, "格式")
		if !ok {
			t.Fatal("String 格式下拉选择框未找到")
		}
		prettyBtn := buttonContaining(t, tester, "JSON 美化")
		copyBtn := buttonContaining(t, tester, "复制内容")
		saveBtn := buttonContaining(t, tester, "保存 (SET)")
		baseY := centerY(formatSel.Bounds)
		for _, node := range []ui.AccessInfo{prettyBtn, copyBtn, saveBtn} {
			if diff := math.Abs(float64(centerY(node.Bounds) - baseY)); diff > 3 {
				t.Fatalf("String 工具栏控件 %q 垂直未对齐 (diff=%.2f): format=%+v node=%+v", node.Name, diff, formatSel.Bounds, node.Bounds)
			}
		}

		keyInput := accessWithValue(t, tester, ui.RoleTextField, fixture.key)
		ttlInput := accessWithValue(t, tester, ui.RoleTextField, fixture.ttl)
		copyKeyBtn := buttonContaining(t, tester, "复制键名")
		refreshBtn, ok := tester.AccessByRole(ui.RoleButton, "刷新")
		if !ok {
			t.Fatal("键元数据刷新按钮未找到")
		}
		setTTLBtn := buttonContaining(t, tester, "设置 TTL")
		metaBaseY := centerY(keyInput.Bounds)
		for _, node := range []ui.AccessInfo{ttlInput, copyKeyBtn, refreshBtn, setTTLBtn} {
			if diff := math.Abs(float64(centerY(node.Bounds) - metaBaseY)); diff > 3 {
				t.Fatalf("键元数据控件 %q 垂直未对齐 (diff=%.2f): key=%+v node=%+v", node.Name, diff, keyInput.Bounds, node.Bounds)
			}
		}
		assertNoReactiveIssues(t, tester)
	})

	for _, tc := range []struct {
		kind    model.KeyType
		heading string
		label   string
		btn     string
	}{
		{model.KeyTypeList, "List 元素 · 2", "搜索元素", "过滤"},
		{model.KeyTypeSet, "Set 成员 · 2", "搜索成员", "搜索"},
		{model.KeyTypeZSet, "ZSet 成员 · 2", "搜索成员", "搜索"},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			fixture := makeKeyEditorFixture(tc.kind)
			app := newKeyEditorTestApp(t, true, fixture.tab)
			tester := ui.NewTester(app.View, 1400, 880)

			heading, ok := tester.Find(tc.heading)
			if !ok {
				t.Fatalf("未找到标题 %q", tc.heading)
			}
			input, ok := tester.AccessByRole(ui.RoleTextField, tc.label)
			if !ok {
				t.Fatalf("未找到搜索输入框 %q", tc.label)
			}
			btn := ui.AccessInfo{}
			foundBtn := false
			detailStartX := app.effectiveConnPaneWidth(1400) + app.effectiveKeyspacePaneWidth(1400)
			for _, node := range tester.AccessAll() {
				if node.Role == ui.RoleButton && node.Name == tc.btn && node.Bounds.X >= detailStartX {
					btn = node
					foundBtn = true
					break
				}
			}
			if !foundBtn {
				t.Fatalf("未在第三栏找到操作按钮 %q", tc.btn)
			}
			if diff := math.Abs(float64(centerY(heading) - centerY(input.Bounds))); diff > 3 {
				t.Fatalf("%s 标题与搜索框垂直未对齐 (diff=%.2f): heading=%+v input=%+v", tc.kind, diff, heading, input.Bounds)
			}
			if diff := math.Abs(float64(centerY(input.Bounds) - centerY(btn.Bounds))); diff > 3 {
				t.Fatalf("%s 搜索框与按钮垂直未对齐 (diff=%.2f): input=%+v btn=%+v", tc.kind, diff, input.Bounds, btn.Bounds)
			}
			assertNoReactiveIssues(t, tester)
		})
	}
}
