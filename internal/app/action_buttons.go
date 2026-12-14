package app

import (
	"embed"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// actionButtonIconFiles 将静态 SVG 与应用图标打包进原生程序，无运行时下载。
//
//go:embed icons/*.svg icons/icon.png
var actionButtonIconFiles embed.FS

// AppLogoSVG 是内嵌的 RM 终端窗口矢量 Logo，与 resources/logo.svg 保持一致。
var AppLogoSVG = loadAppLogoSVG()

// AppIconPNG 是内嵌的 Redis-MUI 256×256 PNG 图标字节流，供原生窗口标题栏、任务栏与 Dock 设置图标。
var AppIconPNG = loadAppIconPNG()

func loadAppLogoSVG() *ui.SVG {
	data, err := actionButtonIconFiles.ReadFile("icons/logo.svg")
	if err != nil {
		panic(fmt.Sprintf("read embedded app logo svg: %v", err))
	}
	return ui.MustParseSVG(data)
}

func loadAppIconPNG() []byte {
	data, err := actionButtonIconFiles.ReadFile("icons/icon.png")
	if err != nil {
		panic(fmt.Sprintf("read embedded app icon png: %v", err))
	}
	return data
}

var actionButtonIcons = loadActionButtonIcons()

// loadActionButtonIcons 仅在进程启动时解析一次统一图标资源。
func loadActionButtonIcons() map[string]*ui.SVG {
	names := []string{
		"plus", "pencil", "copy", "trash", "eraser", "refresh", "search", "x",
		"device-floppy", "player-play", "broadcast", "player-stop", "terminal-2",
		"chart-line", "file-text", "upload", "download", "clipboard", "clipboard-copy",
		"plug", "plug-off", "clock", "code",
		"chevrons-down", "chevrons-up",
	}
	icons := make(map[string]*ui.SVG, len(names))
	for _, name := range names {
		data, err := actionButtonIconFiles.ReadFile("icons/" + name + ".svg")
		if err != nil {
			panic(fmt.Sprintf("read embedded action icon %q: %v", name, err))
		}
		icons[name] = ui.MustParseSVG(data)
	}
	return icons
}

// actionButton 为普通原生按钮添加语义图标，保留完整操作名称。
func actionButton(label string) ui.Element {
	return buildActionButton(label, false)
}

// primaryActionButton 复用 MyGo 主按钮的焦点、禁用与按压行为。
func primaryActionButton(label string) ui.Element {
	return buildActionButton(label, true)
}

// dynamicActionButton 构建支持动态文案和动态语义图标的普通原生按钮。
func dynamicActionButton(labelFn func() string) ui.Element {
	return buildDynamicActionButton(labelFn, false)
}

// dynamicPrimaryActionButton 构建支持动态文案和动态语义图标的主操作按钮。
func dynamicPrimaryActionButton(labelFn func() string) ui.Element {
	return buildDynamicActionButton(labelFn, true)
}

// buildActionButton 组合原生按钮、图标和单行文字，不创建额外输入目标。
func buildActionButton(label string, primary bool) ui.Element {
	iconName, displayLabel := actionButtonIconForLabel(label)
	var button ui.Element
	if primary {
		button = ui.PrimaryButton("")
	} else {
		button = ui.Button("")
	}
	attrs := []s.Attr{s.Gap(6)}
	if displayLabel == "" {
		attrs = append(attrs, s.MinWidth(28), s.MinHeight(28))
	}
	button = button.Label(label).Tooltip(label).Style(attrs...)
	button.Children(func() {
		if icon, ok := actionButtonIcons[iconName]; ok {
			ui.Icon(icon).Style(s.FontSize(14))
		}
		if displayLabel != "" {
			ui.Text(displayLabel).Style(s.SingleLine(true))
		}
	})
	return button
}

// buildDynamicActionButton 组合响应信号变化的图标与单行标签文本，同时保持单一按钮语义节点。
func buildDynamicActionButton(labelFn func() string, primary bool) ui.Element {
	var button ui.Element
	if primary {
		button = ui.PrimaryButton("")
	} else {
		button = ui.Button("")
	}
	button = button.Label(labelFn).Tooltip(labelFn).Style(s.Gap(6))
	button.Children(func() {
		ui.DynamicOn(func() string {
			iconName, _ := actionButtonIconForLabel(labelFn())
			return iconName
		}, func(iconName string) {
			if icon, ok := actionButtonIcons[iconName]; ok {
				ui.Icon(icon).Style(s.FontSize(14))
			}
		})
		ui.Show(func() bool {
			_, displayLabel := actionButtonIconForLabel(labelFn())
			return displayLabel != ""
		}, func() {
			ui.Text(func() string {
				_, displayLabel := actionButtonIconForLabel(labelFn())
				return displayLabel
			}).Style(s.SingleLine(true))
		})
	})
	return button
}

// actionButtonIconForLabel 让同类动作使用相同图标，未知动作保留文字。
func actionButtonIconForLabel(label string) (iconName, displayLabel string) {
	trimmed := strings.TrimSpace(label)
	if trimmed == "+" {
		return "plus", ""
	}
	if strings.HasPrefix(trimmed, "+") {
		if text := strings.TrimSpace(strings.TrimPrefix(trimmed, "+")); text != "" {
			return "plus", text
		}
	}
	if trimmed == "×" || trimmed == "x" {
		return "x", ""
	}

	lower := strings.ToLower(trimmed)
	switch {
	case trimmed == "展开":
		return "chevrons-down", trimmed
	case trimmed == "折叠":
		return "chevrons-up", trimmed
	case strings.Contains(trimmed, "插入"):
		return "plus", trimmed
	case strings.HasPrefix(trimmed, "替换"):
		return "pencil", trimmed
	case strings.HasPrefix(trimmed, "投递"):
		return "broadcast", trimmed
	case strings.HasPrefix(trimmed, "立即刷新"):
		return "refresh", trimmed
	case trimmed == "连接" || strings.HasPrefix(trimmed, "测试连接") || strings.HasPrefix(trimmed, "测试中"):
		return "plug", trimmed
	case trimmed == "断开":
		return "plug-off", trimmed
	case strings.Contains(trimmed, "TTL") || trimmed == "上一条":
		return "clock", trimmed
	case strings.Contains(trimmed, "开始订阅") || trimmed == "Pub/Sub":
		return "broadcast", trimmed
	case trimmed == "批量扫描" || trimmed == "继续扫描":
		return "search", trimmed
	case trimmed == "还原初始值":
		return "refresh", trimmed
	case trimmed == "复制 JSON":
		return "clipboard-copy", trimmed
	case strings.HasPrefix(trimmed, "粘贴") || strings.HasPrefix(lower, "paste"):
		return "clipboard", trimmed
	case strings.HasPrefix(trimmed, "新增") || strings.HasPrefix(trimmed, "新建") || strings.HasPrefix(trimmed, "创建") || strings.HasPrefix(trimmed, "添加") || strings.HasPrefix(trimmed, "插入") || lower == "new" || lower == "create" || lower == "add":
		return "plus", trimmed
	case strings.HasPrefix(trimmed, "编辑") || strings.HasPrefix(trimmed, "重命名") || lower == "edit" || lower == "rename":
		return "pencil", trimmed
	case strings.HasPrefix(trimmed, "复制") || strings.HasPrefix(trimmed, "克隆") || lower == "copy" || lower == "clone":
		return "copy", trimmed
	case strings.HasPrefix(trimmed, "清空") || strings.HasPrefix(trimmed, "清除") || lower == "clear":
		return "eraser", trimmed
	case strings.HasPrefix(trimmed, "删除") || strings.HasPrefix(trimmed, "确认删除") || strings.HasPrefix(trimmed, "正在删除") || strings.HasPrefix(trimmed, "批量删") || strings.HasPrefix(trimmed, "删") || strings.HasPrefix(trimmed, "移除") || lower == "delete" || lower == "remove":
		return "trash", trimmed
	case strings.HasPrefix(trimmed, "刷新") || strings.HasPrefix(trimmed, "重试") || lower == "refresh" || lower == "retry":
		return "refresh", trimmed
	case strings.HasPrefix(trimmed, "搜索") || strings.HasPrefix(trimmed, "筛选") || strings.HasPrefix(trimmed, "过滤") || strings.HasPrefix(trimmed, "扫描") || lower == "search" || lower == "filter":
		return "search", trimmed
	case strings.HasPrefix(trimmed, "取消") || strings.HasPrefix(trimmed, "关闭") || lower == "cancel" || lower == "close":
		return "x", trimmed
	case strings.HasPrefix(trimmed, "保存") || lower == "save":
		return "device-floppy", trimmed
	case strings.HasPrefix(trimmed, "执行") || strings.HasPrefix(trimmed, "运行") || lower == "run" || lower == "execute":
		return "player-play", trimmed
	case strings.HasPrefix(trimmed, "订阅") || strings.HasPrefix(trimmed, "发布") || lower == "subscribe" || lower == "publish":
		return "broadcast", trimmed
	case strings.HasPrefix(trimmed, "停止") || lower == "stop":
		return "player-stop", trimmed
	case trimmed == "CLI" || strings.Contains(trimmed, "CLI") || strings.Contains(trimmed, "终端") || lower == "terminal" || lower == "command":
		return "terminal-2", trimmed
	case strings.Contains(trimmed, "监控") || strings.Contains(trimmed, "统计") || lower == "monitor" || lower == "stats":
		return "chart-line", trimmed
	case strings.Contains(trimmed, "日志") || strings.Contains(trimmed, "慢查询") || lower == "log" || lower == "logs":
		return "file-text", trimmed
	case strings.HasPrefix(trimmed, "导入") || lower == "import":
		return "upload", trimmed
	case strings.HasPrefix(trimmed, "导出") || lower == "export":
		return "download", trimmed
	case strings.HasPrefix(trimmed, "JSON "):
		return "code", trimmed
	case isCLIShortcut(trimmed):
		return "terminal-2", trimmed
	default:
		return "", trimmed
	}
}

// isCLIShortcut 将原生命令快捷按钮识别为终端操作。
func isCLIShortcut(label string) bool {
	fields := strings.Fields(label)
	if len(fields) == 0 {
		return false
	}
	command := fields[0]
	if command == "JSON" {
		return false
	}
	for _, r := range command {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return command != ""
}
