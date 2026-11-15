package app

import "github.com/egoist/mygo/ui"

// dialogSurface 为原生弹窗提供受窗口约束的尺寸，正文可分配剩余空间滚动。
func dialogSurface(c *ui.Context, pal Palette, width, height float32) ui.Element {
	windowWidth, windowHeight := c.Size()
	return ui.Column(c).Width(min(width, windowWidth-64)).Height(min(height, windowHeight-64)).Background(pal.CardBg).Border(1, pal.Border).Radius(8).Padding(24).Gap(10)
}

// dialogHeader 保持标题及关闭操作稳定可达。
func dialogHeader(c *ui.Context, pal Palette, title, description string, close func()) {
	ui.Row(c).FillWidth().Shrink(0).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, title).FontSize(16).Bold().TextColor(pal.TextPrimary)
			ui.Text(c, description).FontSize(12).TextColor(pal.TextSecondary).MaxLines(2)
		})
		if actionButton(c, "×").Label("关闭" + title).Tooltip("关闭" + title).Clicked() {
			close()
		}
	})
}

// dialogFeedback 统一固定位置的局部反馈，失败不会挤动底部操作。
func dialogFeedback(c *ui.Context, pal Palette, message string, isError bool) {
	ui.Column(c).FillWidth().Height(40).Shrink(0).Children(func() {
		if message != "" {
			color := pal.TextSecondary
			if isError {
				color = pal.Danger
			}
			ui.Text(c, message).FontSize(12).TextColor(color).MaxLines(2).Tooltip(message)
		}
	})
}
