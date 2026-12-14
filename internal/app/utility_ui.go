package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// utilityPanel 为终端、消息和日志页面提供统一的原生面板。
func utilityPanel(tab *WorkspaceTab) ui.Element {
	return ui.Column().Key("utility:"+tab.ID).Style(s.Width(s.Fill), s.Height(s.Fill), styleCardPad14)
}

// utilityScrollablePanel 在短窗口中为表格与详情分别保留空间。
func utilityScrollablePanel(tab *WorkspaceTab, minimum float32, content func()) {
	size := ui.Current().Size()
	ui.ScrollView().Key("utility-scroll:"+tab.ID).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		utilityPanel(tab).Style(s.Height(func() float32 { return max(minimum, size.Get().Height-240) })).Children(content)
	})
}

// utilityHeading 保留完整上下文，同时允许长连接名在窄窗口换行。
func utilityHeading(title string, contextFn func() string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colTextPrimary))
		ui.Text(contextFn).Style(s.FontSize(11), s.TextColor(colTextSecondary), s.SingleLine(true)).Tooltip(contextFn)
	})
}

// utilityError 使用统一语义色显示当前页面的错误。
func utilityError(message *ui.Signal[string]) {
	ui.Show(func() bool { return message.Get() != "" }, func() {
		ui.Text(func() string { return "错误: " + message.Get() }).
			Style(s.FontSize(12), s.TextColor(colDanger), s.MaxLines(2)).
			Tooltip(message)
	})
}

// utilityCellColor 保证选中行上的状态和次级文字仍清晰可读。
func utilityCellColor(selected bool, normal s.Color) s.Color {
	if selected {
		return s.Palette.AccentText
	}
	return normal
}

// utilityDetail 以可选择和复制的多行原生控件展示完整内容。
func utilityDetail(title string, valueFn func() string) {
	textSig := ui.NewSignal("")
	ui.Watch(valueFn, func(v, _ string) {
		textSig.Set(v)
	})
	ui.Field(title, func() {
		ui.TextArea(textSig).ReadOnly(true).Style(s.Font("Consolas"), s.Width(s.Fill), s.Height(100))
	}).Style(s.Width(s.Fill))
}
