package service

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const (
	XiaocongGatewayOutcomePending = "pending"
	XiaocongGatewayOutcomeSuccess = "success"
	XiaocongGatewayOutcomeFailed  = "failed"
)

var gatewayTemplatePlaceholder = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// RenderXiaocongGatewayRequest renders the per-line request mapping template
// with the downstream input. A value that is exactly one placeholder keeps the
// original JSON type; mixed strings are concatenated.
func RenderXiaocongGatewayRequest(mapping map[string]any, input map[string]any) any {
	if mapping == nil {
		return map[string]any{}
	}
	return renderGatewayTemplateValue(mapping, input)
}

// RenderXiaocongGatewayOutput renders the unified downstream output template
// with the extracted upstream fields.
func RenderXiaocongGatewayOutput(template map[string]any, ctx map[string]any) any {
	if template == nil {
		return map[string]any{}
	}
	return renderGatewayTemplateValue(template, ctx)
}

func renderGatewayTemplateValue(value any, ctx map[string]any) any {
	switch typed := value.(type) {
	case map[string]any:
		if _, ok := typed["$concat"]; ok {
			return renderGatewayConcat(typed["$concat"], ctx)
		}
		if _, ok := typed["$switch"]; ok {
			return renderGatewaySwitch(typed, ctx)
		}
		if sourceExpr, ok := typed["$map"].(string); ok && strings.TrimSpace(sourceExpr) != "" {
			return renderGatewayMapArray(typed, ctx)
		}
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			if subMap, ok := item.(map[string]any); ok && gatewayMapOmitWhenEmpty(subMap) {
				if array, ok := renderGatewayTemplateValue(subMap, ctx).([]any); ok && len(array) == 0 {
					continue
				}
			}
			out[key] = renderGatewayTemplateValue(item, ctx)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = renderGatewayTemplateValue(item, ctx)
		}
		return out
	case string:
		return renderGatewayTemplateString(typed, ctx)
	default:
		return value
	}
}

func gatewayMapOmitWhenEmpty(value map[string]any) bool {
	if _, ok := value["$concat"]; !ok {
		if _, ok := value["$map"].(string); !ok {
			return false
		}
	}
	flag, _ := value["$omitWhenEmpty"].(bool)
	return flag
}

// renderGatewayMapArray maps an input array into an upstream-specific element
// shape, e.g. {"$map":"{{imgs}}","$as":{"type":"image","url":"{{item.url}}"}}.
// Optional $filter keeps only matching elements (e.g. {"type":"image"}), and
// $as may contain $switch to render different item shapes by media type.
// Each element is normalized first so templates can rely on item.url,
// item.image_url and item.type regardless of how the caller structured it.
func renderGatewayMapArray(mapping map[string]any, ctx map[string]any) any {
	sourceExpr, _ := mapping["$map"].(string)
	template := mapping["$as"]
	defaultValue := mapping["$default"]
	var source any
	trimmed := strings.TrimSpace(sourceExpr)
	if strings.Contains(trimmed, "{{") {
		source = renderGatewayTemplateString(trimmed, ctx)
	} else {
		source = LookupGatewayJSONPath(ctx, trimmed)
	}

	items := gatewayMapArrayItems(source)
	usedDefault := false
	if len(items) == 0 {
		items = gatewayMapDefaultItems(defaultValue)
		usedDefault = true
	}
	if filter, ok := mapping["$filter"].(map[string]any); ok && len(filter) > 0 && !usedDefault {
		items = gatewayFilterMappedItems(items, filter, ctx)
	}

	out := make([]any, 0, len(items))
	for index, raw := range items {
		item := normalizeGatewayMappedItem(raw)
		childCtx := make(map[string]any, len(ctx)+2)
		for key, value := range ctx {
			childCtx[key] = value
		}
		childCtx["item"] = item
		childCtx["index"] = index
		childCtx["index1"] = index + 1
		if template == nil {
			out = append(out, item)
			continue
		}
		out = append(out, renderGatewayTemplateValue(template, childCtx))
	}
	return out
}

// gatewayFilterMappedItems filters items by field equality. A filter value can
// be a scalar or an array of accepted values, e.g. {"type":["image","video"]}.
func gatewayFilterMappedItems(items []any, filter map[string]any, ctx map[string]any) []any {
	out := make([]any, 0, len(items))
	for _, raw := range items {
		normalized := normalizeGatewayMappedItem(raw)
		matched := true
		for key, expected := range filter {
			actual := LookupGatewayJSONPath(normalized, key)
			if expr, ok := expected.(string); ok && strings.Contains(expr, "{{") {
				expected = renderGatewayTemplateString(expr, ctx)
			}
			if !gatewayFilterValueMatches(actual, expected) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, raw)
		}
	}
	return out
}

func gatewayFilterValueMatches(actual, expected any) bool {
	switch typed := expected.(type) {
	case []any:
		for _, item := range typed {
			if gatewayFilterValueMatches(actual, item) {
				return true
			}
		}
		return false
	case []string:
		for _, item := range typed {
			if gatewayFilterValueMatches(actual, item) {
				return true
			}
		}
		return false
	}
	if actual == nil || expected == nil {
		return actual == nil && expected == nil
	}
	return strings.EqualFold(strings.TrimSpace(gatewayValueToString(actual)), strings.TrimSpace(gatewayValueToString(expected)))
}

// renderGatewaySwitch selects one template from cases by evaluating $switch
// (typically "{{item.type}}"), falling back to default when nothing matches.
func renderGatewaySwitch(mapping map[string]any, ctx map[string]any) any {
	selector := mapping["$switch"]
	var keyValue any
	if text, ok := selector.(string); ok {
		trimmed := strings.TrimSpace(text)
		if strings.Contains(trimmed, "{{") {
			keyValue = renderGatewayTemplateString(trimmed, ctx)
		} else if value := LookupGatewayJSONPath(ctx, trimmed); value != nil {
			keyValue = value
		} else {
			keyValue = trimmed
		}
	} else {
		keyValue = renderGatewayTemplateValue(selector, ctx)
	}
	key := strings.TrimSpace(gatewayValueToString(keyValue))
	if cases, ok := mapping["cases"].(map[string]any); ok {
		if selected, exists := cases[key]; exists {
			return renderGatewayTemplateValue(selected, ctx)
		}
		for caseKey, selected := range cases {
			if strings.EqualFold(strings.TrimSpace(caseKey), key) {
				return renderGatewayTemplateValue(selected, ctx)
			}
		}
	}
	if fallback, exists := mapping["default"]; exists {
		return renderGatewayTemplateValue(fallback, ctx)
	}
	return nil
}

// renderGatewayConcat builds an array from mixed fragments. Array fragments
// (nested $map or literal arrays) are flattened, enabling structures such as
// Volcengine content: [{type:"text",...}, image items..., audio items...].
func renderGatewayConcat(spec any, ctx map[string]any) any {
	parts := gatewayMapArrayItems(spec)
	out := make([]any, 0)
	for _, part := range parts {
		rendered := renderGatewayTemplateValue(part, ctx)
		switch typed := rendered.(type) {
		case nil:
			continue
		case []any:
			out = append(out, typed...)
		default:
			out = append(out, rendered)
		}
	}
	return out
}

func gatewayMapArrayItems(source any) []any {
	items := make([]any, 0)
	switch typed := source.(type) {
	case nil:
	case []any:
		items = append(items, typed...)
	case []string:
		for _, item := range typed {
			items = append(items, item)
		}
	default:
		if !isGatewayEmptyValue(source) {
			items = append(items, source)
		}
	}
	return items
}

// gatewayMapDefaultItems parses the optional $default array. It accepts a JSON
// array (the normal visual-editor form) as well as a JSON-encoded array string
// for hand-written mappings.
func gatewayMapDefaultItems(value any) []any {
	switch typed := value.(type) {
	case nil:
		return nil
	case []any:
		return append([]any(nil), typed...)
	case []string:
		items := make([]any, 0, len(typed))
		for _, item := range typed {
			items = append(items, item)
		}
		return items
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil
		}
		if strings.HasPrefix(trimmed, "[") {
			var parsed any
			if err := common.Unmarshal([]byte(trimmed), &parsed); err == nil {
				return gatewayMapDefaultItems(parsed)
			}
		}
		return []any{typed}
	default:
		return []any{value}
	}
}

func normalizeGatewayMappedItem(item any) any {
	switch typed := item.(type) {
	case string:
		url := strings.TrimSpace(typed)
		return map[string]any{"type": "image", "url": url, "image_url": url}
	case map[string]any:
		out := make(map[string]any, len(typed)+3)
		for key, value := range typed {
			out[key] = value
		}
		url := extractGatewayItemURL(typed)
		if url != "" {
			if _, exists := out["url"]; !exists {
				out["url"] = url
			}
			if _, exists := out["image_url"]; !exists {
				out["image_url"] = url
			}
		}
		if _, exists := out["type"]; !exists {
			out["type"] = "image"
		}
		return out
	default:
		return item
	}
}

func extractGatewayItemURL(item map[string]any) string {
	for _, key := range []string{"image_url", "url", "imageUrl", "src"} {
		if value, ok := item[key]; ok {
			if url := strings.TrimSpace(gatewayValueToString(value)); url != "" {
				return url
			}
		}
	}
	if source, ok := item["source"]; ok {
		switch typed := source.(type) {
		case string:
			return strings.TrimSpace(typed)
		case map[string]any:
			return extractGatewayItemURL(typed)
		}
	}
	return ""
}

func renderGatewayTemplateString(tpl string, ctx map[string]any) any {
	matches := gatewayTemplatePlaceholder.FindAllStringSubmatchIndex(tpl, -1)
	if len(matches) == 0 {
		return tpl
	}
	if len(matches) == 1 && matches[0][0] == 0 && matches[0][1] == len(tpl) {
		expr := tpl[matches[0][2]:matches[0][3]]
		return evalGatewayTemplateExpr(expr, ctx)
	}
	var builder strings.Builder
	last := 0
	for _, match := range matches {
		builder.WriteString(tpl[last:match[0]])
		expr := tpl[match[2]:match[3]]
		builder.WriteString(gatewayValueToString(evalGatewayTemplateExpr(expr, ctx)))
		last = match[1]
	}
	builder.WriteString(tpl[last:])
	return builder.String()
}

// evalGatewayTemplateExpr evaluates "path | default: literal" expressions.
// Missing values yield nil so a single-placeholder template preserves null.
func evalGatewayTemplateExpr(expr string, ctx map[string]any) any {
	parts := strings.Split(expr, "|")
	path := strings.TrimSpace(parts[0])
	value := LookupGatewayJSONPath(ctx, path)
	for _, filter := range parts[1:] {
		name, arg, hasArg := strings.Cut(filter, ":")
		if strings.ToLower(strings.TrimSpace(name)) != "default" || !hasArg {
			continue
		}
		if isGatewayEmptyValue(value) {
			value = parseGatewayTemplateLiteral(arg)
		}
	}
	return value
}

// isGatewayEmptyValue treats a missing value, blank text and empty JSON
// containers as empty so "default" filters also kick in for explicit "".
func isGatewayEmptyValue(value any) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	}
	return false
}

func parseGatewayTemplateLiteral(raw string) any {
	literal := strings.TrimSpace(raw)
	if len(literal) >= 2 {
		first, last := literal[0], literal[len(literal)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return literal[1 : len(literal)-1]
		}
	}
	var parsed any
	if err := common.Unmarshal([]byte(literal), &parsed); err == nil {
		return parsed
	}
	return literal
}

// LookupGatewayJSONPath resolves a dot-separated path against decoded JSON.
// "$" and an empty path return the root value.
func LookupGatewayJSONPath(root any, path string) any {
	path = strings.TrimSpace(path)
	if path == "" || path == "$" {
		return root
	}
	if strings.HasPrefix(path, "$.") {
		path = strings.TrimPrefix(path, "$.")
	}
	current := root
	for segment := range strings.SplitSeq(path, ".") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		switch container := current.(type) {
		case map[string]any:
			next, ok := container[segment]
			if !ok {
				return nil
			}
			current = next
		case []any:
			index, err := strconv.Atoi(segment)
			if err != nil || index < 0 || index >= len(container) {
				return nil
			}
			current = container[index]
		default:
			return nil
		}
	}
	return current
}

func gatewayValueToString(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(typed), 'f', -1, 32)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case int32:
		return strconv.FormatInt(int64(typed), 10)
	case uint:
		return strconv.FormatUint(uint64(typed), 10)
	case uint64:
		return strconv.FormatUint(typed, 10)
	default:
		data, err := common.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(data)
	}
}

func gatewayMatchStatus(status string, list []string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), status) {
			return true
		}
	}
	return false
}

func isGatewayCodeOK(code string) bool {
	switch strings.ToLower(code) {
	case "0", "0.0", "200", "ok", "success", "true":
		return true
	}
	return false
}

// ClassifyXiaocongGatewayOutcome turns the extracted upstream code, status and
// video URL into one of pending / success / failed.
func ClassifyXiaocongGatewayOutcome(codeValue, statusValue, videoURLValue any, statusMap XiaocongGatewayStatusMap) string {
	status := strings.ToLower(strings.TrimSpace(gatewayValueToString(statusValue)))
	if status != "" {
		if gatewayMatchStatus(status, statusMap.Failed) {
			return XiaocongGatewayOutcomeFailed
		}
		if gatewayMatchStatus(status, statusMap.Success) {
			return XiaocongGatewayOutcomeSuccess
		}
		if gatewayMatchStatus(status, statusMap.Pending) {
			return XiaocongGatewayOutcomePending
		}
	}
	if code := strings.TrimSpace(gatewayValueToString(codeValue)); code != "" && !isGatewayCodeOK(code) {
		return XiaocongGatewayOutcomeFailed
	}
	if strings.TrimSpace(gatewayValueToString(videoURLValue)) != "" {
		return XiaocongGatewayOutcomeSuccess
	}
	return XiaocongGatewayOutcomePending
}

// BuildXiaocongGatewayOutputContext assembles the variables exposed to the
// output template.
func BuildXiaocongGatewayOutputContext(code, id, videoURL, ysData any, outcome string) map[string]any {
	return map[string]any{
		"code":      code,
		"id":        id,
		"status":    outcome,
		"video_url": videoURL,
		"ys_data":   ysData,
	}
}

// BuildXiaocongGatewayOutputContextWithNames exposes both the legacy default
// variable names and the per-line custom names to the output template.
func BuildXiaocongGatewayOutputContextWithNames(extracted XiaocongGatewayExtracted, names XiaocongGatewayResponseFieldNames, outcome string) map[string]any {
	ctx := BuildXiaocongGatewayOutputContext(extracted.Code, extracted.ID, extracted.VideoURL, extracted.YsData, outcome)
	resolved := resolveGatewayResponseFieldNames(names)
	if resolved.Code != "code" {
		ctx[resolved.Code] = extracted.Code
	}
	if resolved.ID != "id" {
		ctx[resolved.ID] = extracted.ID
	}
	if resolved.Status != "status" {
		ctx[resolved.Status] = extracted.Status
	}
	if resolved.VideoURL != "video_url" {
		ctx[resolved.VideoURL] = extracted.VideoURL
	}
	if resolved.YsData != "ys_data" {
		ctx[resolved.YsData] = extracted.YsData
	}
	return ctx
}
