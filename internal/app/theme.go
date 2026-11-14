package app

import (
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
			WindowBg:      ui.RGB(18, 20, 26),
			SidebarBg:     ui.RGB(24, 27, 34),
			HeaderBg:      ui.RGB(28, 31, 40),
			CardBg:        ui.RGB(30, 34, 44),
			ElevatedBg:    ui.RGB(38, 43, 56),
			Border:        ui.RGB(48, 54, 68),
			TextPrimary:   ui.RGB(230, 234, 242),
			TextSecondary: ui.RGB(145, 155, 175),
			Accent:        ui.RGB(64, 158, 255),
			AccentSoft:    ui.RGBA(64, 158, 255, 0.18),
			Success:       ui.RGB(103, 194, 58),
			Warning:       ui.RGB(230, 162, 60),
			Danger:        ui.RGB(245, 108, 108),
			TerminalBg:    ui.RGB(13, 15, 20),
			TerminalFg:    ui.RGB(168, 230, 207),
		}
	}
	return Palette{
		WindowBg:      ui.RGB(245, 247, 250),
		SidebarBg:     ui.RGB(255, 255, 255),
		HeaderBg:      ui.RGB(238, 241, 246),
		CardBg:        ui.RGB(255, 255, 255),
		ElevatedBg:    ui.RGB(248, 250, 252),
		Border:        ui.RGB(218, 224, 233),
		TextPrimary:   ui.RGB(48, 49, 51),
		TextSecondary: ui.RGB(120, 126, 138),
		Accent:        ui.RGB(64, 158, 255),
		AccentSoft:    ui.RGBA(64, 158, 255, 0.14),
		Success:       ui.RGB(82, 176, 48),
		Warning:       ui.RGB(212, 136, 6),
		Danger:        ui.RGB(224, 72, 72),
		TerminalBg:    ui.RGB(24, 27, 34),
		TerminalFg:    ui.RGB(168, 230, 207),
	}
}

// KeyTypeBadgeColor 返回不同 Redis 数据类型对应的视觉徽章颜色（复刻 ARDM 经典配色）
func KeyTypeBadgeColor(kType model.KeyType) ui.Color {
	switch kType {
	case model.KeyTypeString:
		return ui.RGB(64, 158, 255) // 蓝色
	case model.KeyTypeHash:
		return ui.RGB(155, 89, 182) // 紫色
	case model.KeyTypeList:
		return ui.RGB(103, 194, 58) // 绿色
	case model.KeyTypeSet:
		return ui.RGB(230, 162, 60) // 橙色
	case model.KeyTypeZSet:
		return ui.RGB(235, 87, 131) // 品红色
	case model.KeyTypeStream:
		return ui.RGB(23, 162, 184) // 青色
	default:
		return ui.RGB(144, 147, 153)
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
				TextColor(ui.RGB(255, 255, 255))
		})
}

// RenderMetricCard 绘制 Server Status 仪表盘中的指标统计卡片
func RenderMetricCard(c *ui.Context, pal Palette, title string, mainVal string, subLine1 string, subLine2 string, accentColor ui.Color) ui.Element {
	return ui.Column(c).
		Grow(1).
		Basis(210).
		Background(pal.CardBg).
		Border(1, pal.Border).
		Radius(8).
		Padding(14).
		Gap(6).
		Children(func() {
			ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(12).Bold().TextColor(pal.TextSecondary)
				ui.Box(c).Size(8, 8).Radius(4).Background(accentColor)
			})
			ui.Text(c, mainVal).FontSize(22).Bold().TextColor(pal.TextPrimary).SingleLine()
			if subLine1 != "" {
				ui.Text(c, subLine1).FontSize(12).TextColor(pal.TextSecondary).SingleLine()
			}
			if subLine2 != "" {
				ui.Text(c, subLine2).FontSize(12).TextColor(pal.TextSecondary).SingleLine()
			}
		})
}
