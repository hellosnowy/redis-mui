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

func accessWithValue(t *testing.T, tester *ui.Tester, role ui.Role, value string) ui.AccessInfo {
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
				tester := ui.NewTester(app.View, size.width, size.height)
				key := accessWithValue(t, tester, ui.RoleTextField, fixture.key)
				ttl := accessWithValue(t, tester, ui.RoleTextField, fixture.ttl)
				ttlButton := buttonContaining(t, tester, "TTL")
				for _, node := range []ui.AccessInfo{key, ttl, ttlButton} {
					requireOnScreen(t, node, size.width, size.height)
				}
				if math.Abs(float64(centerY(ttl.Bounds)-centerY(ttlButton.Bounds))) > 12 {
					t.Fatalf("TTL input and action split across rows: input=%+v button=%+v", ttl.Bounds, ttlButton.Bounds)
				}
				if size.width >= 1100 && math.Abs(float64(centerY(key.Bounds)-centerY(ttl.Bounds))) > 12 {
					t.Fatalf("key and TTL metadata no longer share a row at %dx%d: key=%+v ttl=%+v", size.width, size.height, key.Bounds, ttl.Bounds)
				}
				saveTestScreenshot(t, tester, fmt.Sprintf("keyspace_metadata_%s_%dx%d.png", theme, size.width, size.height))
			})
		}
	}
}

// TestKeyspaceSidebarLayoutAndSelectedFolderColor 检查工具分组及窗口失焦后的柔和目录选中色。
func TestKeyspaceSidebarLayoutAndSelectedFolderColor(t *testing.T) {
	sizes := []struct{ width, height, sidebar int }{
		{1400, 880, 336},
		{1400, 880, 280},
		{980, 640, 280},
	}
	for _, dark := range []bool{true, false} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s_%dx%d_sidebar%d", theme, size.width, size.height, size.sidebar), func(t *testing.T) {
				fixture := makeKeyEditorFixture(model.KeyTypeString)
				app := newKeyEditorTestApp(t, dark, fixture.tab)
				app.SidebarWidth = float32(size.sidebar)
				rt := app.ensureRuntime(app.ActiveConnID)
				rt.Keys = []string{"f:alpha", "f:beta"}
				rt.TreeRoots = util.BuildKeyTree(rt.Keys, ":")
				rt.ExpandedFolders = map[string]bool{"f": true}
				rt.FlatRows = util.FlattenVisibleTree(rt.TreeRoots, rt.ExpandedFolders)
				rt.SelectedRowIdx = 0
				rt.HasMoreKeys = false
				tester := ui.NewTester(app.View, size.width, size.height)
				tester.SetWindowActive(false)
				saveTestScreenshot(t, tester, fmt.Sprintf("keyspace_folder_%s_%dx%d_sidebar%d.png", theme, size.width, size.height, size.sidebar))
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
				buttons := make([]ui.AccessInfo, 0)
				for _, node := range tester.AccessAll() {
					if node.Role != ui.RoleButton || node.Offscreen || node.Bounds.X >= float32(size.sidebar) || node.Bounds.Y < headingBounds.Y {
						continue
					}
					requireOnScreen(t, node, size.width, size.height)
					if node.Bounds.X+node.Bounds.W > float32(size.sidebar)+2 {
						t.Fatalf("sidebar button extends beyond its %dpx bound: %q at %+v", size.sidebar, node.Name, node.Bounds)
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
					t.Fatal("new-key button was not found inside the sidebar")
				}
				if math.Abs(float64(centerY(newKey.Bounds)-centerY(refresh.Bounds))) > 3 || refresh.Bounds.X < newKey.Bounds.X+newKey.Bounds.W {
					t.Fatalf("new-key and refresh controls are not grouped on one row: new=%+v refresh=%+v", newKey.Bounds, refresh.Bounds)
				}
				if !continueScan.Disabled || !batchScan.Disabled || math.Abs(float64(centerY(continueScan.Bounds)-centerY(batchScan.Bounds))) > 3 {
					t.Fatalf("continue/batch scan controls are not grouped on one row: continue=%+v batch=%+v", continueScan, batchScan)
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
			})
		}
	}
}
