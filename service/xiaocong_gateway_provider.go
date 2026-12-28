package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const xiaocongGatewayMaxResponseBytes = 16 << 20 // 16 MB

type XiaocongGatewayHTTPRequest struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    []byte
}

type XiaocongGatewayExtracted struct {
	Code     any
	ID       any
	Status   any
	VideoURL any
	YsData   any
	IDString string
}

// BuildXiaocongGatewayTaskRequest renders the mapping into the JSON body and
// assembles the upstream task submission request for one line.
//
// Both protocols currently share the generic HTTP flow; the niwa preset is a
// dedicated protocol value so provider-specific differences can be added here
// without changing stored configs.
func BuildXiaocongGatewayTaskRequest(line XiaocongGatewayLine, binding XiaocongGatewayBinding, input map[string]any) (*XiaocongGatewayHTTPRequest, error) {
	rendered := RenderXiaocongGatewayRequest(binding.RequestMapping, input)
	body, err := common.Marshal(rendered)
	if err != nil {
		return nil, fmt.Errorf("渲染上游请求体失败：%w", err)
	}
	targetURL, err := gatewayJoinURL(line.Provider.BaseURL, line.Provider.TaskPath)
	if err != nil {
		return nil, err
	}
	headers := gatewayRequestHeaders(line.Provider)
	if auth := line.Provider.Auth; auth != nil && auth.Mode == XiaocongGatewayAuthModeQuery && strings.TrimSpace(line.Provider.ApiKey) != "" {
		targetURL = gatewayAppendQuery(targetURL, auth.QueryKey, line.Provider.ApiKey)
	} else if auth := line.Provider.Auth; auth != nil && strings.TrimSpace(line.Provider.ApiKey) != "" {
		headerName := strings.TrimSpace(auth.HeaderName)
		if headerName == "" {
			headerName = "Authorization"
		}
		headers[headerName] = auth.Prefix + line.Provider.ApiKey
	}
	return &XiaocongGatewayHTTPRequest{
		Method:  http.MethodPost,
		URL:     targetURL,
		Headers: headers,
		Body:    body,
	}, nil
}

// BuildXiaocongGatewayPollRequest builds the status polling request, replacing
// {remote_id} / {id} placeholders in the configured poll path.
func BuildXiaocongGatewayPollRequest(line XiaocongGatewayLine, remoteID string) (*XiaocongGatewayHTTPRequest, error) {
	escaped := url.PathEscape(strings.TrimSpace(remoteID))
	pollPath := strings.ReplaceAll(line.Provider.PollPath, "{remote_id}", escaped)
	pollPath = strings.ReplaceAll(pollPath, "{task_id}", escaped)
	pollPath = strings.ReplaceAll(pollPath, "{id}", escaped)
	targetURL, err := gatewayJoinURL(line.Provider.BaseURL, pollPath)
	if err != nil {
		return nil, err
	}
	headers := gatewayRequestHeaders(line.Provider)
	if auth := line.Provider.Auth; auth != nil && auth.Mode == XiaocongGatewayAuthModeQuery && strings.TrimSpace(line.Provider.ApiKey) != "" {
		targetURL = gatewayAppendQuery(targetURL, auth.QueryKey, line.Provider.ApiKey)
	} else if auth := line.Provider.Auth; auth != nil && strings.TrimSpace(line.Provider.ApiKey) != "" {
		headerName := strings.TrimSpace(auth.HeaderName)
		if headerName == "" {
			headerName = "Authorization"
		}
		headers[headerName] = auth.Prefix + line.Provider.ApiKey
	}
	return &XiaocongGatewayHTTPRequest{
		Method:  http.MethodGet,
		URL:     targetURL,
		Headers: headers,
	}, nil
}

func gatewayJoinURL(baseURL, path string) (string, error) {
	path = strings.TrimSpace(path)
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}
	if baseURL == "" {
		return "", errors.New("上游接口地址未配置")
	}
	if path == "" {
		return baseURL, nil
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return baseURL + path, nil
}

func gatewayAppendQuery(rawURL, key, value string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	query := parsed.Query()
	query.Set(key, value)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func gatewayRequestHeaders(provider XiaocongGatewayProvider) map[string]string {
	headers := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
	}
	for key, value := range provider.Headers {
		if strings.TrimSpace(key) == "" {
			continue
		}
		headers[key] = value
	}
	return headers
}

// MaskXiaocongGatewayRequestHeaders hides auth values before a request is
// shown in the admin test-run panel or stored in logs.
func MaskXiaocongGatewayRequestHeaders(headers map[string]string) map[string]string {
	out := make(map[string]string, len(headers))
	for key, value := range headers {
		lower := strings.ToLower(key)
		if lower == "authorization" || strings.Contains(lower, "key") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			out[key] = maskGatewaySecret(value)
			continue
		}
		out[key] = value
	}
	return out
}

func CallXiaocongGatewayUpstream(ctx context.Context, line XiaocongGatewayLine, req *XiaocongGatewayHTTPRequest) (int, []byte, error) {
	timeoutSec := normalizeGatewayTimeout(line.Provider.TimeoutSec)
	client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	var bodyReader io.Reader
	if len(req.Body) > 0 {
		bodyReader = bytes.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, xiaocongGatewayMaxResponseBytes))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, raw, nil
}

func DecodeXiaocongGatewayJSON(raw []byte) (any, error) {
	var out any
	if err := common.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ExtractXiaocongGatewayFields pulls the unified fields out of decoded
// upstream JSON using the per-line dot paths. An empty ysData path keeps the
// full raw payload, matching "所有返回的原始 json 信息".
func ExtractXiaocongGatewayFields(raw any, fields XiaocongGatewayResponseFields) XiaocongGatewayExtracted {
	ysData := raw
	if strings.TrimSpace(fields.YsData) != "" {
		ysData = LookupGatewayJSONPath(raw, fields.YsData)
	}
	extracted := XiaocongGatewayExtracted{
		Code:     extractGatewayField(raw, fields.Code),
		ID:       extractGatewayField(raw, fields.ID),
		Status:   extractGatewayField(raw, fields.Status),
		VideoURL: extractGatewayField(raw, fields.VideoURL),
		YsData:   ysData,
	}
	extracted.IDString = strings.TrimSpace(gatewayValueToString(extracted.ID))
	return extracted
}

func extractGatewayField(raw any, path string) any {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return LookupGatewayJSONPath(raw, path)
}
