package app

import (
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"redis-mui/internal/model"
)

// Palette 定义应用在深色或浅色模式下的语义化颜色配置
type Palette struct {
	// WindowBg 主窗口背景色
	WindowBg s.Color
	// SidebarBg 第一栏连接列表背景色
	SidebarBg s.Color
	// KeyspaceBg 第二栏键空间面板背景色
	KeyspaceBg s.Color
	// HeaderBg 顶部工具栏与标签栏背景色
	HeaderBg s.Color
	// CardBg 卡片与面板容器背景色
	CardBg s.Color
	// ElevatedBg 悬浮弹窗或次级高亮块背景色
	ElevatedBg s.Color
	// Border 分割线与边框颜色
	Border s.Color
	// TextPrimary 主文本颜色
	TextPrimary s.Color
	// TextSecondary 次要说明文本颜色
	TextSecondary s.Color
	// Accent 主题强调色
	Accent s.Color
	// AccentSoft 选中项柔和背景色
	AccentSoft s.Color
	// Success 成功或在线状态颜色
	Success s.Color
	// Warning 警告或慢日志高亮颜色
	Warning s.Color
	// Danger 危险或删除操作颜色
	Danger s.Color
	// TerminalBg CLI 终端背景色
	TerminalBg s.Color
	// TerminalFg CLI 终端文字颜色
	TerminalFg s.Color
}

var (
	lightPalette = GetPalette(false)
	darkPalette  = GetPalette(true)

	// 以下为随窗口明暗主题自动解析的语义色令牌（不需绑定即可跟随主题切换）
	colWindowBg       = s.LightDark(lightPalette.WindowBg, darkPalette.WindowBg)
	colSidebarBg      = s.LightDark(lightPalette.SidebarBg, darkPalette.SidebarBg)
	colKeyspaceBg     = s.LightDark(lightPalette.KeyspaceBg, darkPalette.KeyspaceBg)
	colHeaderBg       = s.LightDark(lightPalette.HeaderBg, darkPalette.HeaderBg)
	colCardBg         = s.LightDark(lightPalette.CardBg, darkPalette.CardBg)
	colElevatedBg     = s.LightDark(lightPalette.ElevatedBg, darkPalette.ElevatedBg)
	colBorder         = s.LightDark(lightPalette.Border, darkPalette.Border)
	colTextPrimary    = s.LightDark(lightPalette.TextPrimary, darkPalette.TextPrimary)
	colTextSecondary  = s.LightDark(lightPalette.TextSecondary, darkPalette.TextSecondary)
	colAccent         = s.LightDark(lightPalette.Accent, darkPalette.Accent)
	colAccentSoft     = s.LightDark(lightPalette.AccentSoft, darkPalette.AccentSoft)
	colSuccess        = s.LightDark(lightPalette.Success, darkPalette.Success)
	colWarning        = s.LightDark(lightPalette.Warning, darkPalette.Warning)
	colDanger         = s.LightDark(lightPalette.Danger, darkPalette.Danger)
	colTerminalBg     = s.LightDark(lightPalette.TerminalBg, darkPalette.TerminalBg)
	colTerminalFg     = s.LightDark(lightPalette.TerminalFg, darkPalette.TerminalFg)
	colDangerBannerBg = s.LightDark(
		lightPalette.Danger.Alpha(0.15).Over(lightPalette.CardBg),
		darkPalette.Danger.Alpha(0.15).Over(darkPalette.CardBg),
	)

	// 常用卡片容器与文本样式属性包
	styleCardBox     = s.Of(s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8))
	styleCardPad14   = s.Of(styleCardBox, s.Padding(14), s.Gap(10))
	styleCardPad10   = s.Of(styleCardBox, s.Padding(10), s.Gap(8))
	styleLabelMuted  = s.Of(s.FontSize(12), s.TextColor(colTextSecondary))
	styleHeading13   = s.Of(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
	styleTabInactive = s.Of(s.Background(colWindowBg), s.BorderWidth(1), s.BorderColor(colWindowBg))
	styleTabActive   = s.Of(s.Background(colAccentSoft), s.BorderWidth(1), s.BorderColor(colAccent))
)

// GetPalette 根据是否开启深色模式返回对应的调色板
func GetPalette(dark bool) Palette {
	if dark {
		return Palette{
			WindowBg:      s.Hex("#1d2127"),
			SidebarBg:     s.Hex("#1a1d23"),
			KeyspaceBg:    s.Hex("#20242b"),
			HeaderBg:      s.Hex("#252930"),
			CardBg:        s.Hex("#252a32"),
			ElevatedBg:    s.Hex("#2d323a"),
			Border:        s.Hex("#3c434e"),
			TextPrimary:   s.Hex("#e5e9ef"),
			TextSecondary: s.Hex("#a6afbc"),
			Accent:        s.Hex("#8bb4f3"),
			AccentSoft:    s.Hex("#2c3c53"),
			Success:       s.Hex("#82c5a3"),
			Warning:       s.Hex("#e4bb76"),
			Danger:        s.Hex("#f19b9b"),
			TerminalBg:    s.Hex("#1c1f24"),
			TerminalFg:    s.Hex("#d4dce8"),
		}
	}
	return Palette{
		WindowBg:      s.Hex("#f8f9fb"),
		SidebarBg:     s.Hex("#ebeef3"),
		KeyspaceBg:    s.Hex("#f3f5f9"),
		HeaderBg:      s.Hex("#f3f5f8"),
		CardBg:        s.Hex("#fdfdfe"),
		ElevatedBg:    s.Hex("#e8ecf2"),
		Border:        s.Hex("#cbd2dd"),
		TextPrimary:   s.Hex("#252d39"),
		TextSecondary: s.Hex("#596576"),
		Accent:        s.Hex("#315f9f"),
		AccentSoft:    s.Hex("#dfe9f7"),
		Success:       s.Hex("#28724e"),
		Warning:       s.Hex("#8c601c"),
		Danger:        s.Hex("#ad3939"),
		TerminalBg:    s.Hex("#f3f5f8"),
		TerminalFg:    s.Hex("#303f54"),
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
	t.AccentText = s.Hex("#fdfdfe")
	if dark {
		t.AccentText = s.Hex("#1c1f24")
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
func KeyTypeBadgeColor(kType model.KeyType) s.Color {
	switch kType {
	case model.KeyTypeString:
		return s.Hex("#315f9f") // 蓝色
	case model.KeyTypeHash:
		return s.Hex("#775392") // 紫色
	case model.KeyTypeList:
		return s.Hex("#28724e") // 绿色
	case model.KeyTypeSet:
		return s.Hex("#8c601c") // 橙色
	case model.KeyTypeZSet:
		return s.Hex("#a13e68") // 品红色
	case model.KeyTypeStream:
		return s.Hex("#27717e") // 青色
	default:
		return s.Hex("#596576")
	}
}

// RenderTypeBadge 在视图中绘制带圆角底色的 Redis 数据类型彩色标签
func RenderTypeBadge(kType model.KeyType) ui.Element {
	color := KeyTypeBadgeColor(kType)
	label := strings.ToUpper(string(kType))
	if label == "" {
		label = "KEY"
	}
	return ui.Row().
		Style(s.Background(color), s.Radius(4), s.Padding(3, 8, 3, 8), s.Align(s.Center)).
		Children(func() {
			ui.Text(label).
				Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Hex("#fdfdfe")))
		})
}

// RenderMetricCard 绘制 Server Status 仪表盘中的指标统计卡片（支持绑定动态刷新数值）
func RenderMetricCard(title string, mainVal func() string, subLine1 func() string, subLine2 func() string) ui.Element {
	return ui.Column().
		Style(s.Grow(1), s.Basis(180), s.Background(colCardBg), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(6), s.Padding(16), s.Gap(8)).
		Children(func() {
			ui.Text(title).Style(styleLabelMuted)
			ui.Text(mainVal).Style(s.Font("Consolas"), s.FontSize(25), s.FontWeight(s.Bold), s.TextColor(colTextPrimary), s.SingleLine(true))
			if subLine1 != nil {
				ui.Text(subLine1).
					Hidden(func() bool { return subLine1() == "" }).
					Style(s.FontSize(12), s.TextColor(colTextSecondary), s.SingleLine(true))
			}
			if subLine2 != nil {
				ui.Text(subLine2).
					Hidden(func() bool { return subLine2() == "" }).
					Style(s.FontSize(12), s.TextColor(colTextSecondary), s.SingleLine(true))
			}
		})
}
