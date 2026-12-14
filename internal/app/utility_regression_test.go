package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
	"redis-mui/internal/model"
)

// TestLogSelectionFollowsRecord 检查日志插入和淘汰后，详情不会指向不同记录。
func TestLogSelectionFollowsRecord(t *testing.T) {
	store, err := config.NewStoreWithPath(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := NewApplicationWithStore(store)
	app.LogCollector.Append(model.ExecLogEntry{Time: "10:20:30", Command: "GET customer:12", Error: "connection closed"})
	app.OpenExecLogTab()
	tab := app.Tabs.Peek()[0]
	tab.SelectedRow.Set(0)
	tester := ui.NewTester(app.View, 980, 640)
	app.LogCollector.Append(model.ExecLogEntry{Time: "10:20:31", Command: "INFO"})
	tester.Frame()
	if tab.SelectedRow.Peek() != 1 || tab.ExecLogSelected == nil || tab.ExecLogSelected.Command != "GET customer:12" {
		t.Fatal("新日志插入后选中记录发生漂移")
	}
	app.LogCollector.Clear()
	tester.Frame()
	if tab.ExecLogSelected != nil || tab.SelectedRow.Peek() != -1 {
		t.Fatal("已移除的日志不应保留选中详情")
	}
	assertNoReactiveIssues(t, tester)
}

// TestConnectionSaveFailureKeepsDialog 检查本地保存失败不会关闭弹窗或留下半保存连接。
func TestConnectionSaveFailureKeepsDialog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := config.NewStoreWithPath(path)
	if err != nil {
		t.Fatal(err)
	}
	app := NewApplicationWithStore(store)
	before := len(store.Config.Connections)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	app.OpenNewConnectionModal()
	tester := ui.NewTester(app.View, 980, 640)
	if err := tester.Click("保存连接配置"); err != nil {
		t.Fatal(err)
	}
	if !app.ShowConnModal.Peek() || len(store.Config.Connections) != before || app.TestConnStatus.Peek() == "" {
		t.Fatal("保存失败应留在弹窗中，并还原连接列表")
	}
	assertNoReactiveIssues(t, tester)
}

// TestPubSubPublisherReachable 检查短窗口中消息详情和发布正文仍可滚动访问。
func TestPubSubPublisherReachable(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenPubSubTab(app.ActiveConnID.Peek())
	tab := app.Tabs.Peek()[0]
	tab.PubSubMessages.Set([]model.PubSubMessage{{Time: "10:20:30", Channel: "sample:events", Payload: `{"event":"ready"}`}})
	tab.PubSubSelectedRow.Set(0)
	tester := ui.NewTester(app.View, 980, 640)
	tester.Scroll(ui.Point{X: 940, Y: 450}, 0, 1000)
	tester.Frame()
	field, ok := tester.AccessByRole(ui.RoleTextField, "消息正文")
	if !ok || field.Bounds.H <= 0 || field.Bounds.Y < 0 || field.Bounds.Y+field.Bounds.H > 610 {
		t.Fatalf("发布正文未能滚动到可见区域: %+v", field.Bounds)
	}
	saveTestScreenshot(t, tester, "pubsub_compact_scrolled.png")
	assertNoReactiveIssues(t, tester)
}
