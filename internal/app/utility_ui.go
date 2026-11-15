package app

import "github.com/egoist/mygo/ui"

// utilityPanel 为终端、消息和日志页面提供统一的原生面板。
func utilityPanel(c *ui.Context, pal Palette, tab *WorkspaceTab) ui.Element {
	return ui.Column(c).Key("utility:"+tab.ID).Fill().Background(pal.CardBg).Border(1, pal.Border).Radius(8).Padding(14).Gap(10)
}

// utilityScrollablePanel 在短窗口中为表格与详情分别保留空间。
func utilityScrollablePanel(c *ui.Context, pal Palette, tab *WorkspaceTab, minimum float32, content func()) {
	_, height := c.Size()
	ui.Scroll(c).Key("utility-scroll:" + tab.ID).Fill().Children(func() {
		utilityPanel(c, pal, tab).Height(max(minimum, height-240)).Children(content)
	})
}

// utilityHeading 保留完整上下文，同时允许长连接名在窄窗口换行。
func utilityHeading(c *ui.Context, pal Palette, title, context string) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, title).FontSize(15).Bold().TextColor(pal.TextPrimary)
		ui.Text(c, context).FontSize(11).TextColor(pal.TextSecondary).SingleLine().Tooltip(context)
	})
}

// utilityError 使用统一语义色显示当前页面的错误。
func utilityError(c *ui.Context, pal Palette, message string) {
	if message != "" {
		ui.Text(c, "错误: "+message).FontSize(12).TextColor(pal.Danger).MaxLines(2).Tooltip(message)
	}
}

// utilityCellColor 保证选中行上的状态和次级文字仍清晰可读。
func utilityCellColor(c *ui.Context, selected bool, normal ui.Color) ui.Color {
	if selected {
		return c.Theme().AccentText
	}
	return normal
}

// utilityDetail 以可选择和复制的多行原生控件展示完整内容。
func utilityDetail(c *ui.Context, pal Palette, title, value string) {
	ui.Field(c, title, func() { ui.TextArea(c, &value).ReadOnly(true).Font("Consolas").FillWidth().Height(100) }).FillWidth()
}
