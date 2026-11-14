package util

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// FormatMode 表示键值查看器的格式化显示模式
type FormatMode string

const (
	// FormatPlainText 纯文本模式
	FormatPlainText FormatMode = "Text"
	// FormatJSON JSON 美化缩进模式
	FormatJSON FormatMode = "JSON"
	// FormatHex 十六进制字节转储模式
	FormatHex FormatMode = "Hex"
	// FormatBase64 Base64 编码或解码视图模式
	FormatBase64 FormatMode = "Base64"
)

// AllFormatModes 返回支持的所有格式化模式列表
func AllFormatModes() []string {
	return []string{
		string(FormatPlainText),
		string(FormatJSON),
		string(FormatHex),
		string(FormatBase64),
	}
}

// FormatValue 根据选定的格式模式将原始字符串转换为展示文本；若转换失败则返回友好的回退内容与错误提示
func FormatValue(raw string, mode FormatMode) (string, error) {
	switch mode {
	case FormatPlainText, "":
		return raw, nil

	case FormatJSON:
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return "", nil
		}
		var out bytes.Buffer
		if err := json.Indent(&out, []byte(trimmed), "", "  "); err != nil {
			return raw, fmt.Errorf("无效的 JSON 格式: %w", err)
		}
		return out.String(), nil

	case FormatHex:
		if raw == "" {
			return "", nil
		}
		// 核心关键算法：生成类似 hexdump -C 的标准十六进制 + ASCII 对照视图，也支持纯十六进制解析
		return hex.Dump([]byte(raw)), nil

	case FormatBase64:
		if raw == "" {
			return "", nil
		}
		// 若原文本身是合法的 Base64 且解码后为可打印文本，则展示解码结果，否则展示其 Base64 编码值
		trimmed := strings.TrimSpace(raw)
		if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) > 0 && isMostlyPrintable(decoded) {
			return fmt.Sprintf("[Base64 Decoded]\n%s\n\n[Base64 Encoded]\n%s", string(decoded), base64.StdEncoding.EncodeToString([]byte(raw))), nil
		}
		return base64.StdEncoding.EncodeToString([]byte(raw)), nil

	default:
		return raw, nil
	}
}

// CompactJSON 将美化后的 JSON 文本压缩为单行紧凑 JSON 字符串
func CompactJSON(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", nil
	}
	var out bytes.Buffer
	if err := json.Compact(&out, []byte(trimmed)); err != nil {
		return input, fmt.Errorf("JSON 语法校验失败: %w", err)
	}
	return out.String(), nil
}

// isMostlyPrintable 判断字节切片是否主要由可读 UTF-8/ASCII 字符组成
func isMostlyPrintable(data []byte) bool {
	printable := 0
	for _, b := range data {
		if (b >= 32 && b <= 126) || b == '\n' || b == '\r' || b == '\t' || b >= 128 {
			printable++
		}
	}
	return float64(printable)/float64(len(data)) >= 0.85
}

// FormatBytes 将字节数量转换为人类可读的单位字符串（B / KB / MB / GB）
func FormatBytes(bytesCount int64) string {
	if bytesCount < 0 {
		return "N/A"
	}
	const unit = 1024
	if bytesCount < unit {
		return fmt.Sprintf("%d B", bytesCount)
	}
	div, exp := int64(unit), 0
	for n := bytesCount / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(bytesCount)/float64(div), "KMGTPE"[exp])
}

// ParseCliArgs 将用户在 Redis CLI 终端输入的单行命令解析为参数切片
// 核心关键算法：有限状态机词法扫描，支持单引号、双引号以及反斜杠转义（如 \n, \t, \"）
func ParseCliArgs(line string) ([]string, error) {
	var args []string
	var current strings.Builder
	inSingleQuote := false
	inDoubleQuote := false
	escaped := false
	tokenStarted := false

	runes := []rune(strings.TrimSpace(line))
	for i := 0; i < len(runes); i++ {
		ch := runes[i]

		if escaped {
			switch ch {
			case 'n':
				current.WriteRune('\n')
			case 'r':
				current.WriteRune('\r')
			case 't':
				current.WriteRune('\t')
			default:
				current.WriteRune(ch)
			}
			escaped = false
			tokenStarted = true
			continue
		}

		if ch == '\\' && !inSingleQuote {
			escaped = true
			tokenStarted = true
			continue
		}

		if ch == '\'' && !inDoubleQuote {
			inSingleQuote = !inSingleQuote
			tokenStarted = true
			continue
		}

		if ch == '"' && !inSingleQuote {
			inDoubleQuote = !inDoubleQuote
			tokenStarted = true
			continue
		}

		if (ch == ' ' || ch == '\t') && !inSingleQuote && !inDoubleQuote {
			if tokenStarted {
				args = append(args, current.String())
				current.Reset()
				tokenStarted = false
			}
			continue
		}

		current.WriteRune(ch)
		tokenStarted = true
	}

	if escaped {
		return nil, fmt.Errorf("命令行末尾存在未闭合的转义符 '\\'")
	}
	if inSingleQuote || inDoubleQuote {
		return nil, fmt.Errorf("命令行存在未闭合的引号")
	}
	if tokenStarted {
		args = append(args, current.String())
	}
	return args, nil
}

// FormatRedisReply 将 go-redis Do() 返回的任意嵌套结果格式化为类似 redis-cli 的多行可读输出
func FormatRedisReply(val interface{}, indent string) string {
	if val == nil {
		return "(nil)"
	}
	switch v := val.(type) {
	case string:
		return fmt.Sprintf("%q", v)
	case []byte:
		return fmt.Sprintf("%q", string(v))
	case int64:
		return fmt.Sprintf("(integer) %d", v)
	case int:
		return fmt.Sprintf("(integer) %d", v)
	case float64:
		return fmt.Sprintf("(double) %g", v)
	case bool:
		if v {
			return "(boolean) true"
		}
		return "(boolean) false"
	case []interface{}:
		if len(v) == 0 {
			return "(empty array)"
		}
		var sb strings.Builder
		for i, item := range v {
			prefix := fmt.Sprintf("%s%d) ", indent, i+1)
			formatted := FormatRedisReply(item, indent+"   ")
			sb.WriteString(prefix)
			sb.WriteString(formatted)
			if i < len(v)-1 {
				sb.WriteString("\n")
			}
		}
		return sb.String()
	case map[interface{}]interface{}:
		if len(v) == 0 {
			return "(empty map)"
		}
		var sb strings.Builder
		idx := 1
		for k, item := range v {
			sb.WriteString(fmt.Sprintf("%s%d) %v => %s\n", indent, idx, k, FormatRedisReply(item, indent+"   ")))
			idx++
		}
		return strings.TrimRight(sb.String(), "\n")
	default:
		return fmt.Sprintf("%v", v)
	}
}
