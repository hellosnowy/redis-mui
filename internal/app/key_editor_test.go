package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
	"redis-mui/internal/model"
)

type keyEditorFixture struct {
	typeName model.KeyType
	badge    string
	key      string
	ttl      string
	editText string
	detail   *model.KeyDetail
	tab      *WorkspaceTab
}

func makeKeyEditorFixture(keyType model.KeyType) keyEditorFixture {
	key := "tenant:production:europe-west:payments:customer-profile:long-key-editor-fixture-0123456789"
	ttl := "7200"
	loadedAt := time.Date(2026, 11, 15, 9, 30, 0, 0, time.Local)
	detail := &model.KeyDetail{
		Key:         key,
		Type:        keyType,
		TTL:         7200,
		MemoryBytes: 1024,
		Length:      2,
		LoadedAt:    loadedAt,
	}
	tab := NewWorkspaceTab("key:"+string(keyType), key, TabKindKeyDetail, "", "UI fixture connection")
	tab.KeyRenameInput.Set(key)
	tab.KeyTTLInput.Set(ttl)
	tab.StringFormatMode.Set("JSON")
	tab.SelectedRow.Set(0)
	tab.EditFieldTTL.Set("1800")
	tab.EditZSetScore.Set("2.5")
	editText := ""
	switch keyType {
	case model.KeyTypeString:
		detail.StringVal = `{"name":"Ada","active":true}`
		detail.Length = int64(len(detail.StringVal))
		tab.StringEditorText.Set(detail.StringVal)
		editText = detail.StringVal
	case model.KeyTypeHash:
		editText = `{"role":"admin","enabled":true}`
		detail.HashItems = []model.HashFieldItem{
			{Field: "profile", Value: editText, TTL: 1800},
			{Field: "email", Value: "ada@example.test", TTL: -1},
		}
		tab.EditOriginalKey.Set("profile")
		tab.EditFieldKey.Set("profile")
		tab.EditFieldVal.Set(editText)
	case model.KeyTypeList:
		editText = `{"job":"reconcile","attempt":2}`
		detail.ListItems = []model.ListElementItem{
			{Index: 0, Value: editText},
			{Index: 1, Value: "queued"},
		}
		tab.EditFieldVal.Set(editText)
	case model.KeyTypeSet:
		editText = "member:customer-1042"
		detail.SetItems = []string{editText, "member:customer-1043"}
		tab.EditOriginalKey.Set(editText)
		tab.EditFieldVal.Set(editText)
	case model.KeyTypeZSet:
		editText = "customer:1042"
		detail.ZSetItems = []model.ZSetMemberItem{
			{Rank: 1, Member: editText, Score: 2.5},
			{Rank: 2, Member: "customer:1043", Score: 1.5},
		}
		tab.EditOriginalKey.Set(editText)
		tab.EditFieldVal.Set(editText)
	case model.KeyTypeStream:
		editText = `{"event":"payment.created","customer":"1042"}`
		detail.StreamItems = []model.StreamEntryItem{
			{ID: "1731663000000-0", FieldsJson: editText},
			{ID: "1731663001000-0", FieldsJson: `{"event":"payment.queued"}`},
		}
		tab.EditFieldKey.Set("*")
		tab.EditFieldVal.Set(editText)
	}
	tab.Detail.Set(detail)
	return keyEditorFixture{
		typeName: keyType,
		badge:    strings.ToUpper(string(keyType)),
		key:      key,
		ttl:      ttl,
		editText: editText,
		detail:   detail,
		tab:      tab,
	}
}

func newKeyEditorTestApp(t *testing.T, dark bool, tab *WorkspaceTab) *Application {
	t.Helper()
	store, err := config.NewStoreWithPath(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("create temporary config store: %v", err)
	}
	app := NewApplicationWithStore(store)
	app.DarkMode.Set(dark)
	connID := store.Config.Connections[0].ID
	rt := app.ensureRuntime(connID)
	rt.Connected.Set(true)
	// 界面状态渲染不应依赖 Redis 客户端或联系真实服务器。
	if tab != nil {
		tab.ConnID = connID
		app.Tabs.Set([]*WorkspaceTab{tab})
		app.ActiveTabIdx.Set(0)
	}
	return app
}

func hasTextFieldValue(tester *ui.Tester, value string) bool {
	return textFieldValueCount(tester, value) > 0
}

func textFieldValueCount(tester *ui.Tester, value string) int {
	count := 0
	for _, node := range tester.AccessAll() {
		if node.Role == ui.RoleTextField && node.Value == value {
			count++
		}
	}
	return count
}

func requireNamedTextField(t *testing.T, tester *ui.Tester, name, value string) {
	t.Helper()
	field, ok := tester.AccessByRole(ui.RoleTextField, name)
	if !ok {
		t.Fatalf("text field named %q was not found", name)
	}
	if field.Value != value {
		t.Fatalf("text field %q has value %q, want %q", name, field.Value, value)
	}
}

func hasNamedButtonContaining(tester *ui.Tester, token string) bool {
	for _, node := range tester.AccessAll() {
		if node.Role == ui.RoleButton && strings.Contains(node.Name, token) {
			return true
		}
	}
	return false
}

func buttonNameContaining(tester *ui.Tester, tokens ...string) string {
	for _, node := range tester.AccessAll() {
		if node.Role != ui.RoleButton {
			continue
		}
		matches := true
		for _, token := range tokens {
			if !strings.Contains(node.Name, token) {
				matches = false
				break
			}
		}
		if matches {
			return node.Name
		}
	}
	return ""
}

func clickNamedButtonContaining(t *testing.T, tester *ui.Tester, tokens ...string) string {
	t.Helper()
	name := buttonNameContaining(tester, tokens...)
	if name == "" {
		// 原生工具栏在窄窗口收起次要操作，必须实际通过溢出菜单验证入口。
		for _, node := range tester.AccessAll() {
			if node.Role != ui.RoleMenuButton || (node.Name != "More" && node.Name != "更多") {
				continue
			}
			if err := tester.Click(node.Name); err != nil {
				t.Fatal(err)
			}
			for _, item := range tester.Menu() {
				match := true
				for _, token := range tokens {
					if !strings.Contains(item, token) {
						match = false
					}
				}
				if match {
					if err := tester.ChooseMenuItem(item); err != nil {
						t.Fatal(err)
					}
					tester.Frame()
					return item
				}
			}
			tester.CloseMenu()
		}
		t.Fatalf("button or toolbar menu item containing %q was not found", tokens)
	}
	if err := tester.Click(name); err != nil {
		t.Fatalf("click button %q: %v", name, err)
	}
	return name
}

func TestKeyEditorTypeMatrix(t *testing.T) {
	types := []model.KeyType{
		model.KeyTypeString,
		model.KeyTypeHash,
		model.KeyTypeList,
		model.KeyTypeSet,
		model.KeyTypeZSet,
		model.KeyTypeStream,
	}
	themes := []struct {
		name string
		dark bool
	}{
		{name: "dark", dark: true},
		{name: "light", dark: false},
	}
	sizes := [][2]int{{1400, 880}, {980, 640}}

	for _, theme := range themes {
		for _, size := range sizes {
			for _, keyType := range types {
				t.Run(fmt.Sprintf("%s_%dx%d_%s", theme.name, size[0], size[1], keyType), func(t *testing.T) {
					fixture := makeKeyEditorFixture(keyType)
					app := newKeyEditorTestApp(t, theme.dark, fixture.tab)
					tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))

					if !tester.HasText(fixture.badge) {
						t.Fatalf("type badge %q was not rendered", fixture.badge)
					}
					requireNamedTextField(t, tester, "Key 名称", fixture.key)
					requireNamedTextField(t, tester, "TTL 秒（-1 永不过期）", fixture.ttl)
					if fixture.editText != "" {
						minimumEditors := 1
						if keyType != model.KeyTypeString {
							minimumEditors = 2
						}
						if count := textFieldValueCount(tester, fixture.editText); count < minimumEditors {
							t.Fatalf("selected row edit value %q appears in %d text editors, want at least %d", fixture.editText, count, minimumEditors)
						}
					}
					if token := map[model.KeyType]string{
						model.KeyTypeString: "保存",
						model.KeyTypeHash:   "保存字段修改",
						model.KeyTypeList:   "保存索引",
						model.KeyTypeSet:    "替换成员",
						model.KeyTypeZSet:   "新增 / 更新",
						model.KeyTypeStream: "投递消息",
					}[keyType]; !hasNamedButtonContaining(tester, token) {
						t.Fatalf("%s save or operation entry containing %q is missing", keyType, token)
					}
					if !hasNamedButtonContaining(tester, "设置 TTL") {
						t.Fatal("key TTL action entry is missing from the rendered controls")
					}

					filename := fmt.Sprintf("key_editor_%s_%dx%d_%s.png", theme.name, size[0], size[1], keyType)
					saveTestScreenshot(t, tester, filename)
					if size[0] == 980 {
						tester.Scroll(ui.Point{X: 950, Y: 400}, 0, 500)
						tester.Frame()
						saveTestScreenshot(t, tester, "scrolled_"+filename)
					}
					assertNoReactiveIssues(t, tester)
				})
			}
		}
	}
}

// TestReadOnlyKeyActions 检查只读连接禁止远端写入，同时保留本地格式化与复制。
func TestReadOnlyKeyActions(t *testing.T) {
	fixture := makeKeyEditorFixture(model.KeyTypeString)
	app := newKeyEditorTestApp(t, true, fixture.tab)
	app.Store.Config.Connections[0].ReadOnly = true
	app.syncConnections()
	tester := ui.NewTester(app.View, 1400, 880)
	for _, name := range []string{"保存 (SET)", "设置 TTL", "删除 Key"} {
		found := false
		for _, node := range tester.AccessAll() {
			if node.Role == ui.RoleButton && node.Name == name {
				found = true
				if !node.Disabled {
					t.Fatalf("只读连接写入操作未禁用: %s", name)
				}
			}
		}
		if !found {
			t.Fatalf("缺少写入操作入口: %s", name)
		}
	}
	clickNamedButtonContaining(t, tester, "JSON", "美化")
	if !strings.Contains(fixture.tab.StringEditorText.Peek(), "\n") {
		t.Fatal("只读连接仍应允许本地格式化")
	}
	clickNamedButtonContaining(t, tester, "复制", "内容")
	if tester.Clipboard() != fixture.tab.StringEditorText.Peek() {
		t.Fatal("只读连接仍应允许复制")
	}
	saveTestScreenshot(t, tester, "key_editor_readonly.png")
	assertNoReactiveIssues(t, tester)
}

func TestKeyEditorEmptyCollections(t *testing.T) {
	collectionTypes := []model.KeyType{
		model.KeyTypeHash,
		model.KeyTypeList,
		model.KeyTypeSet,
		model.KeyTypeZSet,
		model.KeyTypeStream,
	}
	emptyHeadings := map[model.KeyType]string{
		model.KeyTypeHash:   "Hash 字段 · 0",
		model.KeyTypeList:   "List 元素 · 0",
		model.KeyTypeSet:    "Set 成员 · 0",
		model.KeyTypeZSet:   "ZSet 成员 · 0",
		model.KeyTypeStream: "Stream 消息 · 0",
	}
	for _, dark := range []bool{true, false} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		for _, size := range [][2]int{{1400, 880}, {980, 640}} {
			for _, keyType := range collectionTypes {
				t.Run(fmt.Sprintf("%s_%dx%d_%s", mode, size[0], size[1], keyType), func(t *testing.T) {
					fixture := makeKeyEditorFixture(keyType)
					fixture.detail.Length = 0
					fixture.detail.HashItems = nil
					fixture.detail.ListItems = nil
					fixture.detail.SetItems = nil
					fixture.detail.ZSetItems = nil
					fixture.detail.StreamItems = nil
					fixture.tab.SelectedRow.Set(-1)
					fixture.tab.EditOriginalKey.Set("")
					fixture.tab.EditFieldKey.Set("")
					fixture.tab.EditFieldVal.Set("")
					app := newKeyEditorTestApp(t, dark, fixture.tab)
					tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
					if !tester.HasText(emptyHeadings[keyType]) {
						t.Fatalf("empty %s collection count is not shown", keyType)
					}
					if !tester.HasText(fixture.badge) {
						t.Fatalf("empty %s collection lost its type badge", keyType)
					}
					saveTestScreenshot(t, tester, fmt.Sprintf("key_editor_empty_%s_%dx%d_%s.png", mode, size[0], size[1], keyType))
					assertNoReactiveIssues(t, tester)
				})
			}
		}
	}
}

func TestKeyEditorLoadingAndErrorStates(t *testing.T) {
	for _, dark := range []bool{true, false} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		for _, size := range [][2]int{{1400, 880}, {980, 640}} {
			t.Run(fmt.Sprintf("%s_%dx%d", mode, size[0], size[1]), func(t *testing.T) {
				loadingTab := NewWorkspaceTab("key:loading", "loading:key", TabKindKeyDetail, "", "")
				loadingTab.Loading.Set(true)
				loadingApp := newKeyEditorTestApp(t, dark, loadingTab)
				loadingTester := ui.NewTester(loadingApp.View, float32(size[0]), float32(size[1]))
				if !loadingTester.HasText("正在加载键值与内存元数据") {
					t.Fatal("loading state text was not rendered")
				}
				saveTestScreenshot(t, loadingTester, fmt.Sprintf("key_editor_loading_%s_%dx%d.png", mode, size[0], size[1]))
				assertNoReactiveIssues(t, loadingTester)

				errorTab := NewWorkspaceTab("key:error", "error:key", TabKindKeyDetail, "", "")
				errorTab.ErrorMsg.Set("fixture read failed")
				errorApp := newKeyEditorTestApp(t, dark, errorTab)
				errorTester := ui.NewTester(errorApp.View, float32(size[0]), float32(size[1]))
				if !errorTester.HasText("fixture read failed") {
					t.Fatal("key loading error was not rendered")
				}
				if _, ok := errorTester.AccessByRole(ui.RoleButton, "重试"); !ok {
					t.Fatal("retry button was not discoverable by its accessible name")
				}
				saveTestScreenshot(t, errorTester, fmt.Sprintf("key_editor_error_%s_%dx%d.png", mode, size[0], size[1]))
				assertNoReactiveIssues(t, errorTester)
			})
		}
	}
}

func TestStringEditorLocalJSONAndClipboardActions(t *testing.T) {
	fixture := makeKeyEditorFixture(model.KeyTypeString)
	app := newKeyEditorTestApp(t, true, fixture.tab)
	tester := ui.NewTester(app.View, 1400, 880)

	clickNamedButtonContaining(t, tester, "JSON", "美化")
	if !strings.Contains(fixture.tab.StringEditorText.Peek(), "\n") {
		t.Fatal("JSON pretty action did not format the local editor value")
	}
	clickNamedButtonContaining(t, tester, "JSON", "压缩")
	if fixture.tab.StringEditorText.Peek() != fixture.detail.StringVal {
		t.Fatalf("JSON compact action produced %q, want %q", fixture.tab.StringEditorText.Peek(), fixture.detail.StringVal)
	}
	clickNamedButtonContaining(t, tester, "复制", "内容")
	if tester.Clipboard() != fixture.tab.StringEditorText.Peek() {
		t.Fatalf("copy action wrote %q to clipboard, want %q", tester.Clipboard(), fixture.tab.StringEditorText.Peek())
	}
	saveTestScreenshot(t, tester, "key_editor_string_json_actions.png")
	assertNoReactiveIssues(t, tester)
}
