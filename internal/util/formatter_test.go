package util

import (
	"strings"
	"testing"
)

// TestFormatValueJSON 验证 JSON 格式化与压缩功能
func TestFormatValueJSON(t *testing.T) {
	raw := `{"name":"redis-mui","count":42,"nested":{"ok":true}}`
	formatted, err := FormatValue(raw, FormatJSON)
	if err != nil {
		t.Fatalf("期望 JSON 格式化成功，实际报错: %v", err)
	}
	if !strings.Contains(formatted, "\n  \"name\": \"redis-mui\"") {
		t.Fatalf("JSON 缩进结果不符合预期: %s", formatted)
	}

	compact, err := CompactJSON(formatted)
	if err != nil {
		t.Fatalf("期望 JSON 压缩成功，实际报错: %v", err)
	}
	if compact != raw {
		t.Fatalf("压缩后 JSON 不一致，期望 %s，实际 %s", raw, compact)
	}
}

// TestFormatValueHexAndBase64 验证 Hex 转储与 Base64 转换功能
func TestFormatValueHexAndBase64(t *testing.T) {
	hexStr, err := FormatValue("Hello", FormatHex)
	if err != nil {
		t.Fatalf("Hex 格式化失败: %v", err)
	}
	if !strings.Contains(hexStr, "48 65 6c 6c 6f") {
		t.Fatalf("Hex 输出不包含预期字节序列: %s", hexStr)
	}

	b64Str, err := FormatValue("Hello Redis", FormatBase64)
	if err != nil {
		t.Fatalf("Base64 格式化失败: %v", err)
	}
	if b64Str != "SGVsbG8gUmVkaXM=" {
		t.Fatalf("Base64 输出不匹配: %s", b64Str)
	}
}

// TestParseCliArgs 验证 Redis CLI 命令行词法解析器对引号和转义符的处理
func TestParseCliArgs(t *testing.T) {
	cmd := `SET "user:100:profile" "{\"name\":\"张三\",\"role\":\"admin\"}" EX 3600`
	args, err := ParseCliArgs(cmd)
	if err != nil {
		t.Fatalf("解析命令行失败: %v", err)
	}
	if len(args) != 5 {
		t.Fatalf("期望解析出 5 个参数，实际得到 %d 个: %#v", len(args), args)
	}
	if args[0] != "SET" || args[1] != "user:100:profile" || args[2] != `{"name":"张三","role":"admin"}` || args[3] != "EX" || args[4] != "3600" {
		t.Fatalf("解析参数内容不匹配: %#v", args)
	}

	// 验证未闭合引号报错
	_, err = ParseCliArgs(`GET "unclosed_key`)
	if err == nil {
		t.Fatal("期望未闭合引号返回错误，但返回了 nil")
	}
}
