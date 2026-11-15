package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// Palette 定义应用在深色或浅色模式下的语义化颜色配置
type Palette struct {
	// WindowBg 主窗口背景色
	WindowBg ui.Color
	// SidebarBg 左侧导航栏背景色
	SidebarBg ui.Color
	// HeaderBg 顶部工具栏与标签栏背景色
	HeaderBg ui.Color
	// CardBg 卡片与面板容器背景色
	CardBg ui.Color
	// ElevatedBg 悬浮弹窗或次级高亮块背景色
	ElevatedBg ui.Color
	// Border 分割线与边框颜色
	Border ui.Color
	// TextPrimary 主文本颜色
	TextPrimary ui.Color
	// TextSecondary 次要说明文本颜色
	TextSecondary ui.Color
	// Accent 主题强调色
	Accent ui.Color
	// AccentSoft 选中项柔和背景色
	AccentSoft ui.Color
	// Success 成功或在线状态颜色
	Success ui.Color
	// Warning 警告或慢日志高亮颜色
	Warning ui.Color
	// Danger 危险或删除操作颜色
	Danger ui.Color
	// TerminalBg CLI 终端背景色
	TerminalBg ui.Color
	// TerminalFg CLI 终端文字颜色
	TerminalFg ui.Color
}

// GetPalette 根据是否开启深色模式返回对应的调色板
func GetPalette(dark bool) Palette {
	if dark {
		return Palette{
			WindowBg:      ui.Hex("#1c1f24"),
			SidebarBg:     ui.Hex("#20242a"),
			HeaderBg:      ui.Hex("#252930"),
			CardBg:        ui.Hex("#252930"),
			ElevatedBg:    ui.Hex("#2d323a"),
			Border:        ui.Hex("#3c434e"),
			TextPrimary:   ui.Hex("#e5e9ef"),
			TextSecondary: ui.Hex("#a6afbc"),
			Accent:        ui.Hex("#8bb4f3"),
			AccentSoft:    ui.Hex("#2c3c53"),
			Success:       ui.Hex("#82c5a3"),
			Warning:       ui.Hex("#e4bb76"),
			Danger:        ui.Hex("#f19b9b"),
			TerminalBg:    ui.Hex("#1c1f24"),
			TerminalFg:    ui.Hex("#d4dce8"),
		}
	}
	return Palette{
		WindowBg:      ui.Hex("#f8f9fb"),
		SidebarBg:     ui.Hex("#eef1f5"),
		HeaderBg:      ui.Hex("#f3f5f8"),
		CardBg:        ui.Hex("#fdfdfe"),
		ElevatedBg:    ui.Hex("#e8ecf2"),
		Border:        ui.Hex("#cbd2dd"),
		TextPrimary:   ui.Hex("#252d39"),
		TextSecondary: ui.Hex("#596576"),
		Accent:        ui.Hex("#315f9f"),
		AccentSoft:    ui.Hex("#dfe9f7"),
		Success:       ui.Hex("#28724e"),
		Warning:       ui.Hex("#8c601c"),
		Danger:        ui.Hex("#ad3939"),
		TerminalBg:    ui.Hex("#f3f5f8"),
		TerminalFg:    ui.Hex("#303f54"),
	}
}

// NativeTheme 将应用语义色映射至 MyGo 控件，统一输入框、弹出菜单和键盘焦点。
func NativeTheme(dark bool) *ui.Theme {
	pal := GetPalette(dark)
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t.Background = pal.WindowBg
	t.Surface = pal.CardBg
	t.SurfaceHover = pal.ElevatedBg
	t.SurfacePressed = pal.AccentSoft
	t.Border = pal.Border
	t.Text = pal.TextPrimary
	t.TextMuted = pal.TextSecondary
	t.Accent = pal.Accent
	t.AccentHover = pal.Accent.Mix(pal.TextPrimary, 0.12)
	t.AccentPressed = pal.Accent.Mix(pal.WindowBg, 0.15)
	t.AccentText = ui.Hex("#fdfdfe")
	if dark {
		t.AccentText = ui.Hex("#1c1f24")
	}
	t.Danger, t.Warning, t.Success = pal.Danger, pal.Warning, pal.Success
	t.Selection, t.Focus = pal.AccentSoft, pal.Accent
	t.Scrollbar = pal.TextSecondary
	t.Radius, t.Spacing, t.FontSize = 5, 3.5, 13
	if runtime.GOOS == "windows" {
		t.Font = "Microsoft YaHei UI"
	}
	return t
}

// keyListTheme 为键列表提供柔和选中底色，并保持窗口失焦后的文字对比度。
func keyListTheme(base *ui.Theme, pal Palette) *ui.Theme {
	t := *base
	t.Accent, t.InactiveAccent = pal.AccentSoft, pal.AccentSoft
	t.AccentText = pal.TextPrimary
	return &t
}

// KeyTypeBadgeColor 返回不同 Redis 数据类型对应的视觉徽章颜色（复刻 ARDM 经典配色）
func KeyTypeBadgeColor(kType model.KeyType) ui.Color {
	switch kType {
	case model.KeyTypeString:
		return ui.Hex("#315f9f") // 蓝色
	case model.KeyTypeHash:
		return ui.Hex("#775392") // 紫色
	case model.KeyTypeList:
		return ui.Hex("#28724e") // 绿色
	case model.KeyTypeSet:
		return ui.Hex("#8c601c") // 橙色
	case model.KeyTypeZSet:
		return ui.Hex("#a13e68") // 品红色
	case model.KeyTypeStream:
		return ui.Hex("#27717e") // 青色
	default:
		return ui.Hex("#596576")
	}
}

// RenderTypeBadge 在视图中绘制带圆角底色的 Redis 数据类型彩色标签
func RenderTypeBadge(c *ui.Context, kType model.KeyType) ui.Element {
	color := KeyTypeBadgeColor(kType)
	label := strings.ToUpper(string(kType))
	if label == "" {
		label = "KEY"
	}
	return ui.Row(c).
		Background(color).
		Radius(4).
		PaddingX(8).
		PaddingY(3).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, label).
				FontSize(11).
				Bold().
				TextColor(ui.Hex("#fdfdfe"))
		})
}

// RenderMetricCard 绘制 Server Status 仪表盘中的指标统计卡片
func RenderMetricCard(c *ui.Context, pal Palette, title string, mainVal string, subLine1 string, subLine2 string, accentColor ui.Color) ui.Element {
	return ui.Column(c).
		Grow(1).
		Basis(180).
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(6).
		Padding(16).
		Gap(8).
		Children(func() {
			ui.Text(c, title).FontSize(12).TextColor(pal.TextSecondary)
			ui.Text(c, mainVal).Font("Consolas").FontSize(25).Bold().TextColor(pal.TextPrimary).SingleLine()
			if subLine1 != "" {
				ui.Text(c, subLine1).FontSize(12).TextColor(pal.TextSecondary).SingleLine()
			}
			if subLine2 != "" {
				ui.Text(c, subLine2).FontSize(12).TextColor(pal.TextSecondary).SingleLine()
			}
		})
}
