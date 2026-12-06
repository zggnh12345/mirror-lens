package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
)

// firstLegacyField 按给定顺序检查 JSON 顶层是否出现旧字段，返回第一个命中的字段名。
func firstLegacyField(raw []byte, fields ...string) string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	for _, f := range fields {
		if _, ok := obj[f]; ok {
			return f
		}
	}
	return ""
}

// firstUnknownField 返回 JSON 对象中第一个不在允许集合中的字段名。
// path 为空表示顶层；path 非空时检查 obj[path] 这个嵌套对象。
func firstUnknownField(raw []byte, allowed []string, path []string) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	cur := obj
	for _, key := range path {
		nested, ok := cur[key]
		if !ok {
			return ""
		}
		cur = nil
		if json.Unmarshal(nested, &cur) != nil {
			return ""
		}
	}
	okset := map[string]bool{}
	for _, a := range allowed {
		okset[a] = true
	}
	for k := range cur {
		if !okset[k] {
			return k
		}
	}
	return ""
}

// rawEqualNull 判断原始 JSON 值是否为显式 null。
func rawEqualNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// firstUnknownArrayField 检查数组对象的字段；返回首个未知字段及下标。
func firstUnknownArrayField(raw []byte, key string, allowed []string) (string, int) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return "", -1
	}
	nested, ok := obj[key]
	if !ok {
		return "", -1
	}
	var arr []map[string]json.RawMessage
	if json.Unmarshal(nested, &arr) != nil {
		return "", -1
	}
	okset := make(map[string]bool, len(allowed))
	for _, a := range allowed {
		okset[a] = true
	}
	for i, item := range arr {
		for k := range item {
			if !okset[k] {
				return k, i
			}
		}
	}
	return "", -1
}

// parseEndpointAddress 把地址栏输入（Host 或 Host:Port，支持 IPv6 方括号）
// 统一解析为 Endpoint。裸 IPv6 [fd00::1] 不带端口时补 Scheme 默认端口。
func parseEndpointAddress(scheme, address string) (endpoint.Endpoint, error) {
	raw := strings.TrimSpace(address)
	if raw == "" || strings.Contains(raw, "://") || strings.ContainsAny(raw, "/@?#\t\r\n") {
		return endpoint.Endpoint{}, fmt.Errorf("address 只接受 Host 与可选 Port，不含 Scheme")
	}
	ep, err := endpoint.ParseOrigin(scheme + "://" + raw)
	if err != nil {
		return endpoint.Endpoint{}, err
	}
	return ep, nil
}

// requireExplicitBooleans 要求数组对象中指定字段是显式 JSON boolean。
func requireExplicitBooleans(raw []byte, key string, fields ...string) (string, int, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return "", -1, false
	}
	nested, ok := obj[key]
	if !ok {
		return "", -1, false
	}
	var arr []map[string]json.RawMessage
	if json.Unmarshal(nested, &arr) != nil {
		return "", -1, false
	}
	for i, item := range arr {
		for _, f := range fields {
			v, ok := item[f]
			if !ok {
				return f, i, false
			}
			s := strings.TrimSpace(string(v))
			if s != "true" && s != "false" {
				return f, i, false
			}
		}
	}
	return "", -1, true
}
