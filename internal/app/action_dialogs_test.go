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
					app.OpenNewKeyModal(app.ActiveConnID, "")
					app.NewKeyTypeInput = string(kind)
					app.NewKeyValueInput = `{"event":"ready"}`
					tester := ui.NewTester(app.View, size[0], size[1])
					assertDialogCancelVisible(t, tester, size[1])
					saveTestScreenshot(t, tester, fmt.Sprintf("action_%v_%d_new_%s.png", dark, size[0], kind))
					if err := tester.Click("取消"); err != nil {
						t.Fatal(err)
					}
					if app.ShowNewKeyModal {
						t.Fatal("取消未关闭新建 Key 弹窗")
					}
				}
				app.OpenImportExportModal()
				app.ImportExportText = "[invalid json"
				tester := ui.NewTester(app.View, size[0], size[1])
				assertDialogCancelVisible(t, tester, size[1])
				saveTestScreenshot(t, tester, fmt.Sprintf("action_%v_%d_transfer.png", dark, size[0]))
				app.ShowImportExportModal = false
				app.ShowBatchDeleteModal = true
				app.BatchDeleteConnID = app.ActiveConnID
				app.BatchDeletePattern = "cache:*"
				app.BatchDeletePreview = []string{"cache:session:12", "cache:session:14"}
				app.BatchDeletePreviewConnID = app.ActiveConnID
				app.BatchDeletePreviewPattern = "cache:*"
				app.BatchDeletePreviewDB = 0
				cw := &redis.ClientWrapper{CurrentDB: 0}
				app.ensureRuntime(app.ActiveConnID).Client = cw
				app.BatchDeletePreviewClient = cw
				app.BatchDeletePreviewPartial = true
				tester = ui.NewTester(app.View, size[0], size[1])
				assertDialogCancelVisible(t, tester, size[1])
				for _, node := range tester.AccessAll() {
					if strings.Contains(node.Name, "我已核对上述键名") && (node.Bounds.Y < 0 || node.Bounds.Y+node.Bounds.H > float32(size[1])-80) {
						t.Fatalf("不可撤销确认被滚动区裁切: %+v", node.Bounds)
					}
				}
				saveTestScreenshot(t, tester, fmt.Sprintf("action_%v_%d_delete.png", dark, size[0]))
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
	app.ShowBatchDeleteModal = true
	cw := &redis.ClientWrapper{CurrentDB: 0}
	rt := app.ensureRuntime(app.ActiveConnID)
	rt.Client = cw
	app.BatchDeleteConnID = app.ActiveConnID
	app.BatchDeletePattern = "cache:*"
	app.BatchDeletePreview = []string{"cache:1"}
	app.BatchDeletePreviewConnID = app.ActiveConnID
	app.BatchDeletePreviewDB = 0
	app.BatchDeletePreviewPattern = "cache:*"
	app.BatchDeletePreviewClient = cw
	if !app.batchPreviewValid() {
		t.Fatal("一致的预览应有效")
	}
	app.BatchDeletePattern = "user:*"
	if app.batchPreviewValid() {
		t.Fatal("改变条件后旧预览仍有效")
	}
	app.BatchDeletePattern = "cache:*"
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
	rt.Connecting = true
	app.BatchDeleteConfirmed = true
	if app.batchDeleteCanExecute() {
		t.Fatal("切换数据库期间不应确认删除")
	}
}

// TestNewKeyOfflineFeedback 检查不可写时错误留在弹窗，用户输入不会丢失。
func TestNewKeyOfflineFeedback(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewKeyModal(app.ActiveConnID, "")
	app.NewKeyNameInput = "sample:key"
	app.NewKeyValueInput = "preserved"
	app.createNewKeyAsync()
	if app.NewKeyError == "" || !app.ShowNewKeyModal || app.NewKeyValueInput != "preserved" {
		t.Fatal("离线创建未提供保留输入的局部错误")
	}
	if strings.TrimSpace(app.NewKeyNameInput) == "" {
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
		app.OpenNewKeyModal(app.ActiveConnID, "")
		app.NewKeyNameInput = tc.name
		app.NewKeyTypeInput = tc.kind
		app.NewKeyTTLInput = tc.ttl
		app.NewKeyExtraInput = tc.score
		app.createNewKeyAsync()
		if !strings.Contains(app.NewKeyError, tc.want) || app.NewKeyBusy || !app.ShowNewKeyModal {
			t.Fatalf("输入校验错误: %q", app.NewKeyError)
		}
	}
}

// TestNewKeyTypeInteraction 检查原生分段选择器能更新表单类型及相关输入。
func TestNewKeyTypeInteraction(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewKeyModal(app.ActiveConnID, "")
	tester := ui.NewTester(app.View, 980, 640)
	if err := tester.Click("Hash"); err != nil {
		t.Fatal(err)
	}
	if app.NewKeyTypeInput != "hash" {
		t.Fatalf("点击类型后未更新表单: %s", app.NewKeyTypeInput)
	}
	tester.Frame()
	if !tester.HasText("初始 Hash 字段名（Field）") {
		t.Fatal("切换Hash后缺少字段名输入")
	}
}

// TestActionModalDismissal 检查原生 Esc 关闭同样遵守 generation 与忙碌保护。
func TestActionModalDismissal(t *testing.T) {
	app := newKeyEditorTestApp(t, true, nil)
	app.OpenNewKeyModal(app.ActiveConnID, "")
	generation := app.NewKeyGeneration
	tester := ui.NewTester(app.View, 980, 640)
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if app.ShowNewKeyModal || app.NewKeyGeneration <= generation {
		t.Fatal("Esc 关闭没有使新建 Key 旧回调失效")
	}
	app.OpenNewKeyModal(app.ActiveConnID, "")
	app.NewKeyBusy = true
	app.NewKeyNameInput = "keep:pending"
	generation = app.NewKeyGeneration
	app.OpenNewKeyModal(app.ActiveConnID, "other:")
	if app.NewKeyGeneration != generation || app.NewKeyNameInput != "keep:pending" || !app.NewKeyBusy {
		t.Fatal("忙碌期间新建入口重置了正在进行的表单")
	}
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !app.ShowNewKeyModal || !app.NewKeyBusy {
		t.Fatal("忙碌期间 Esc 关闭了新建Key")
	}
	app.NewKeyBusy = false
	app.closeNewKeyModal()
	app.ShowBatchDeleteModal = true
	app.BatchDeleteConnID = app.ActiveConnID
	app.BatchDeleteBusy = true
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !app.ShowBatchDeleteModal || !app.BatchDeleteBusy {
		t.Fatal("忙碌时 Esc 不应关闭批量删除弹窗")
	}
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
	app.ImportExportText = "[invalid"
	app.importConnectionsJSON()
	if !app.ImportExportError || app.ImportExportMsg == "" || len(store.Config.Connections) != before {
		t.Fatal("非法JSON未提供正确反馈")
	}
	app.ImportExportText = `[{"id":"new-local-fixture","name":"fixture","host":"127.0.0.1","port":6379}]`
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	app.importConnectionsJSON()
	if !app.ImportExportError || len(store.Config.Connections) != before || !app.ShowImportExportModal {
		t.Fatal("保存失败没有还原配置并保留弹窗")
	}
}
