package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dialogSurface 为原生弹窗 panel 配置受窗口约束的尺寸并覆盖 Dialog 默认的最大宽度限制。
func dialogSurface(panel ui.Element, width, height float32) ui.Element {
	size := ui.Current().Size()
	return panel.Style(
		s.Width(func() float32 { return min(width, size.Get().Width-64) }),
		s.Height(func() float32 { return min(height, size.Get().Height-64) }),
		s.MaxWidth(s.Fill),
		s.Background(colCardBg),
		s.BorderWidth(1),
		s.BorderColor(colBorder),
		s.Radius(8),
		s.Padding(24),
		s.Gap(10),
	)
}

// dialogHeader 保持标题及关闭操作稳定可达。
func dialogHeader(title, description string, onClose func()) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(12), s.Align(s.Start)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
			ui.Text(description).Style(s.FontSize(12), s.TextColor(colTextSecondary), s.MaxLines(2))
		})
		actionButton("×").Label("关闭" + title).Tooltip("关闭" + title).OnClick(func() {
			onClose()
		})
	})
}

// dialogFeedback 统一固定位置的局部反馈，失败不会挤动底部操作。
func dialogFeedback(message func() string, isError func() bool) {
	ui.Column().Style(s.Width(s.Fill), s.Height(40), s.NoShrink(true)).Children(func() {
		ui.Show(func() bool { return message() != "" }, func() {
			ui.Text(message).
				Style(
					s.FontSize(12),
					s.MaxLines(2),
					s.TextColor(func() s.Color {
						if isError() {
							return colDanger
						}
						return colTextSecondary
					}),
				).
				Tooltip(message)
		})
	})
}
