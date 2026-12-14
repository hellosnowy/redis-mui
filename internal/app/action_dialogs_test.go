package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/config"
	"redis-mui/internal/model"
	"redis-mui/internal/redis"
)

// TestActionDialogLayouts 检查六种新建类型、导入导出和删除预览在双主题下的布局。
func TestActionDialogLayouts(t *testing.T) {
	for _, dark := range []bool{true, false} {
		for _, size := range [][2]int{{1400, 880}, {980, 640}} {
			t.Run(fmt.Sprintf("dark_%v_%d", dark, size[0]), func(t *testing.T) {
				app := newKeyEditorTestApp(t, dark, nil)
				for _, kind := range []model.KeyType{model.KeyTypeString, model.KeyTypeHash, model.KeyTypeList, model.KeyTypeSet, model.KeyTypeZSet, model.KeyTypeStream} {
					app.OpenNewKeyModal(app.ActiveConnID.Peek(), "")
					app.NewKeyTypeInput.Set(string(kind))
					app.NewKeyValueInput.Set(`{"event":"ready"}`)
					tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
					assertDialogCancelVisible(t, tester, size[1])
					saveTestScreenshot(t, tester, fmt.Sprintf("action_%v_%d_new_%s.png", dark, size[0], kind))
					if err := tester.Click("取消"); err != nil {
						t.Fatal(err)
					}
					if app.ShowNewKeyModal.Peek() {
						t.Fatal("取消未关闭新建 Key 弹窗")
					}
					assertNoReactiveIssues(t, tester)
				}
				app.OpenImportExportModal()
				app.ImportExportText.Set("[invalid json")
				tester := ui.NewTester(app.View, float32(size[0]), float32(size[1]))
				assertDialogCancelVisible(t, tester, size[1])
				saveTestScreenshot(t, tester, fmt.Sprintf("action_%v_%d_transfer.png", dark, size[0]))
				assertNoReactiveIssues(t, tester)

				app.ShowImportExportModal.Set(false)
				app.ShowBatchDeleteModal.Set(true)
				app.BatchDeleteConnID.Set(app.ActiveConnID.Peek())
				app.BatchDeletePattern.Set("cache:*")
				app.BatchDeletePreview.Set([]string{"cache:session:12", "cache:session:14"})
				app.BatchDeletePreviewConnID = app.ActiveConnID.Peek()
				app.BatchDeletePreviewPattern = "cache:*"
				app.BatchDeletePreviewDB = 0
				cw := &redis.ClientWrapper{CurrentDB: 0}
				app.ensureRuntime(app.ActiveConnID.Peek()).Client = cw
				app.BatchDeletePreviewClient = cw
				app.BatchDeletePreviewPartial.Set(true)
				tester = ui.NewTester(app.View, float32(size[0]), float32(size[1]))
				assertDialogCancelVisible(t, tester, size[1])
				for _, node := range tester.AccessAll() {
					if strings.Contains(node.Name, "我已核对上述键名") && (node.Bounds.Y < 0 || node.Bounds.Y+node.Bounds.H > float32(size[1])-80) {
						t.Fatalf("不可撤销确认被滚动区裁切: %+v", node.Bounds)
					}
				}
				saveTestScreenshot(t, tester, fmt.Sprintf("action_%v_%d_delete.png", dark, size[0]))
				assertNoReactiveIssues(t, tester)
			})
		}
	}
}

// assertDialogCancelVisible 检查底部取消操作位于可视窗口内。
func assertDialogCancelVisible(t *testing.T, tester *ui.Tester, height int) {
	t.Helper()
	node, ok := tester.AccessByRole(ui.RoleButton, "取消")
	if !ok {
		node, ok = tester.AccessByRole(ui.RoleButton, "关闭")
	}
	if !ok || node.Bounds.Y < 0 || node.Bounds.H <= 0 || node.Bounds.Y+node.Bounds.H > float32(height) {
		t.Fatalf("弹窗底部操作不可达: %+v", node.Bounds)
	}
}

// TestDeletePreviewScope 检查条件、数据库和连接改变后不能继续使用旧预览。
func TestDeletePreviewScope(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.ShowBatchDeleteModal.Set(true)
	cw := &redis.ClientWrapper{CurrentDB: 0}
	connID := app.ActiveConnID.Peek()
	rt := app.ensureRuntime(connID)
	rt.Client = cw
	app.BatchDeleteConnID.Set(connID)
	app.BatchDeletePattern.Set("cache:*")
	app.BatchDeletePreview.Set([]string{"cache:1"})
	app.BatchDeletePreviewConnID = connID
	app.BatchDeletePreviewDB = 0
	app.BatchDeletePreviewPattern = "cache:*"
	app.BatchDeletePreviewClient = cw
	if !app.batchPreviewValid() {
		t.Fatal("一致的预览应有效")
	}
	app.BatchDeletePattern.Set("user:*")
	if app.batchPreviewValid() {
		t.Fatal("改变条件后旧预览仍有效")
	}
	app.BatchDeletePattern.Set("cache:*")
	cw.CurrentDB = 1
	if app.batchPreviewValid() {
		t.Fatal("改变数据库后旧预览仍有效")
	}
	cw.CurrentDB = 0
	rt.Client = &redis.ClientWrapper{CurrentDB: 0}
	if app.batchPreviewValid() {
		t.Fatal("重连后旧预览仍有效")
	}
	rt.Client = cw
	rt.Connecting.Set(true)
	app.BatchDeleteConfirmed.Set(true)
	if app.batchDeleteCanExecute() {
		t.Fatal("切换数据库期间不应确认删除")
	}
}

// TestNewKeyOfflineFeedback 检查不可写时错误留在弹窗，用户输入不会丢失。
func TestNewKeyOfflineFeedback(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewKeyModal(app.ActiveConnID.Peek(), "")
	app.NewKeyNameInput.Set("sample:key")
	app.NewKeyValueInput.Set("preserved")
	app.createNewKeyAsync()
	if app.NewKeyError.Peek() == "" || !app.ShowNewKeyModal.Peek() || app.NewKeyValueInput.Peek() != "preserved" {
		t.Fatal("离线创建未提供保留输入的局部错误")
	}
	if strings.TrimSpace(app.NewKeyNameInput.Peek()) == "" {
		t.Fatal("创建失败后键名丢失")
	}
}

// TestNewKeyValidation 检查错误数字在提交前被拦截，并且保留输入。
func TestNewKeyValidation(t *testing.T) {
	for _, tc := range []struct{ name, kind, ttl, score, want string }{
		{"", "string", "-1", "", "名称"},
		{"sample:key", "string", "not-a-number", "", "TTL"},
		{"sample:key", "string", "-2", "", "TTL"},
		{"sample:key", "zset", "-1", "NaN", "分值"},
		{"sample:key", "zset", "-1", "+Inf", "分值"},
	} {
		app := newKeyEditorTestApp(t, true, nil)
		app.OpenNewKeyModal(app.ActiveConnID.Peek(), "")
		app.NewKeyNameInput.Set(tc.name)
		app.NewKeyTypeInput.Set(tc.kind)
		app.NewKeyTTLInput.Set(tc.ttl)
		app.NewKeyExtraInput.Set(tc.score)
		app.createNewKeyAsync()
		if !strings.Contains(app.NewKeyError.Peek(), tc.want) || app.NewKeyBusy.Peek() || !app.ShowNewKeyModal.Peek() {
			t.Fatalf("输入校验错误: %q", app.NewKeyError.Peek())
		}
	}
}

// TestNewKeyTypeInteraction 检查原生分段选择器能更新表单类型及相关输入。
func TestNewKeyTypeInteraction(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewKeyModal(app.ActiveConnID.Peek(), "")
	tester := ui.NewTester(app.View, 980, 640)
	if err := tester.Click("Hash"); err != nil {
		t.Fatal(err)
	}
	if app.NewKeyTypeInput.Peek() != "hash" {
		t.Fatalf("点击类型后未更新表单: %s", app.NewKeyTypeInput.Peek())
	}
	tester.Frame()
	if !tester.HasText("初始 Hash 字段名（Field）") {
		t.Fatal("切换Hash后缺少字段名输入")
	}
	assertNoReactiveIssues(t, tester)
}

// TestActionModalDismissal 检查原生 Esc 关闭同样遵守 generation 与忙碌保护。
func TestActionModalDismissal(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	connID := app.ActiveConnID.Peek()
	app.OpenNewKeyModal(connID, "")
	generation := app.NewKeyGeneration
	tester := ui.NewTester(app.View, 980, 640)
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.ShowNewKeyModal.Peek() || app.NewKeyGeneration <= generation {
		t.Fatal("Esc 关闭没有使新建 Key 旧回调失效")
	}
	app.OpenNewKeyModal(connID, "")
	app.NewKeyBusy.Set(true)
	app.NewKeyNameInput.Set("keep:pending")
	generation = app.NewKeyGeneration
	app.OpenNewKeyModal(connID, "other:")
	if app.NewKeyGeneration != generation || app.NewKeyNameInput.Peek() != "keep:pending" || !app.NewKeyBusy.Peek() {
		t.Fatal("忙碌期间新建入口重置了正在进行的表单")
	}
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !app.ShowNewKeyModal.Peek() || !app.NewKeyBusy.Peek() {
		t.Fatal("忙碌期间 Esc 关闭了新建Key")
	}
	app.NewKeyBusy.Set(false)
	app.closeNewKeyModal()
	app.ShowBatchDeleteModal.Set(true)
	app.BatchDeleteConnID.Set(connID)
	app.BatchDeleteBusy.Set(true)
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !app.ShowBatchDeleteModal.Peek() || !app.BatchDeleteBusy.Peek() {
		t.Fatal("忙碌时 Esc 不应关闭批量删除弹窗")
	}
	assertNoReactiveIssues(t, tester)
}

// TestImportFeedbackAndRollback 检查非法 JSON 与保存失败保持局部反馈和配置一致。
func TestImportFeedbackAndRollback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store, err := config.NewStoreWithPath(path)
	if err != nil {
		t.Fatal(err)
	}
	app := NewApplicationWithStore(store)
	app.OpenImportExportModal()
	before := len(store.Config.Connections)
	app.ImportExportText.Set("[invalid")
	app.importConnectionsJSON()
	if !app.ImportExportError.Peek() || app.ImportExportMsg.Peek() == "" || len(store.Config.Connections) != before {
		t.Fatal("非法JSON未提供正确反馈")
	}
	app.ImportExportText.Set(`[{"id":"new-local-fixture","name":"fixture","host":"127.0.0.1","port":6379}]`)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	app.importConnectionsJSON()
	if !app.ImportExportError.Peek() || len(store.Config.Connections) != before || !app.ShowImportExportModal.Peek() {
		t.Fatal("保存失败没有还原配置并保留弹窗")
	}
}
