package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	XiaocongGatewayConfigOptionKey = "XiaocongGatewayConfig"

	XiaocongGatewayTypeVideo = "video"
	XiaocongGatewayTypeAudio = "audio"
	XiaocongGatewayTypeImage = "image"
	XiaocongGatewayTypeText  = "text"
	XiaocongGatewayTypeOther = "other"

	XiaocongGatewayProtocolHTTP = "http"
	XiaocongGatewayProtocolNiwa = "niwa"

	XiaocongGatewayAuthModeHeader = "header"
	XiaocongGatewayAuthModeQuery  = "query"

	XiaocongGatewayResponseModeAuto  = "auto"
	XiaocongGatewayResponseModeSync  = "sync"
	XiaocongGatewayResponseModeAsync = "async"

	XiaocongGatewayDefaultMaxAttempts     = 1
	XiaocongGatewayDefaultWeight          = 100
	XiaocongGatewayDefaultTimeoutSec      = 30
	XiaocongGatewayMaxTimeoutSec          = 300
	XiaocongGatewayDefaultPollIntervalSec = 3
	XiaocongGatewayDefaultPollMaxSec      = 1800
	XiaocongGatewayDefaultTaskPath        = "/v1/generate"
	XiaocongGatewayDefaultPollPath        = "/v1/tasks/{remote_id}"
)

type XiaocongGatewayProviderAuth struct {
	Mode       string `json:"mode,omitempty"`
	HeaderName string `json:"headerName,omitempty"`
	Prefix     string `json:"prefix,omitempty"`
	QueryKey   string `json:"queryKey,omitempty"`
}

type XiaocongGatewayProvider struct {
	BaseURL        string                       `json:"baseUrl"`
	Protocol       string                       `json:"protocol"`
	ApiKey         string                       `json:"apiKey,omitempty"`
	ApiSecret      string                       `json:"apiSecret,omitempty"`
	CallbackSecret string                       `json:"callbackSecret,omitempty"`
	TaskPath       string                       `json:"taskPath"`
	PollPath       string                       `json:"pollPath"`
	Auth           *XiaocongGatewayProviderAuth `json:"auth,omitempty"`
	Headers        map[string]string            `json:"headers,omitempty"`
	TimeoutSec     int                          `json:"timeoutSec,omitempty"`
}

type XiaocongGatewayGroup struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	PollingEnabled bool   `json:"pollingEnabled"`
	MaxAttempts    int    `json:"maxAttempts"`
	Enabled        bool   `json:"enabled"`
}

type XiaocongGatewayLine struct {
	ID       string                  `json:"id"`
	Code     string                  `json:"code"`
	Name     string                  `json:"name"`
	Type     string                  `json:"type"`
	GroupID  string                  `json:"groupId"`
	Weight   int                     `json:"weight"`
	Enabled  bool                    `json:"enabled"`
	Provider XiaocongGatewayProvider `json:"provider"`
}

type XiaocongGatewayInputField struct {
	Key          string                      `json:"key"`
	Type         string                      `json:"type"`
	Required     bool                        `json:"required,omitempty"`
	DefaultValue string                      `json:"defaultValue,omitempty"`
	Children     []XiaocongGatewayInputField `json:"children,omitempty"`
}

type XiaocongGatewayStatusMap struct {
	Pending []string `json:"pending,omitempty"`
	Success []string `json:"success,omitempty"`
	Failed  []string `json:"failed,omitempty"`
}

type XiaocongGatewayResponseFields struct {
	Code     string `json:"code,omitempty"`
	ID       string `json:"id,omitempty"`
	Status   string `json:"status,omitempty"`
	VideoURL string `json:"videoUrl,omitempty"`
	YsData   string `json:"ysData,omitempty"`
}

// XiaocongGatewayResponseFieldNames lets each line rename the five extracted
// variables used in output templates. Empty values fall back to the defaults.
type XiaocongGatewayResponseFieldNames struct {
	Code     string `json:"code,omitempty"`
	ID       string `json:"id,omitempty"`
	Status   string `json:"status,omitempty"`
	VideoURL string `json:"videoUrl,omitempty"`
	YsData   string `json:"ysData,omitempty"`
}

type XiaocongGatewayBinding struct {
	LineCode           string                            `json:"lineCode"`
	Enabled            bool                              `json:"enabled"`
	PriceQuota         int64                             `json:"priceQuota,omitempty"`
	RequestMapping     map[string]any                    `json:"requestMapping"`
	ResponseFields     XiaocongGatewayResponseFields     `json:"responseFields"`
	ResponseFieldNames XiaocongGatewayResponseFieldNames `json:"responseFieldNames,omitempty"`
	StatusMap          XiaocongGatewayStatusMap          `json:"statusMap"`
}

type XiaocongGatewayPollConfig struct {
	IntervalSec    int `json:"intervalSec"`
	MaxDurationSec int `json:"maxDurationSec"`
}

type XiaocongGatewayWorkflow struct {
	ID             string                      `json:"id"`
	ApiCode        string                      `json:"apiCode"`
	Name           string                      `json:"name"`
	Type           string                      `json:"type"`
	Enabled        bool                        `json:"enabled"`
	DefaultGroupID string                      `json:"defaultGroupId"`
	ResponseMode   string                      `json:"responseMode,omitempty"`
	PriceQuota     int64                       `json:"priceQuota,omitempty"`
	InputSchema    []XiaocongGatewayInputField `json:"inputSchema"`
	Bindings       []XiaocongGatewayBinding    `json:"bindings"`
	OutputTemplate map[string]any              `json:"outputTemplate"`
	Poll           XiaocongGatewayPollConfig   `json:"poll"`
}

type XiaocongGatewayConfig struct {
	Version   int                       `json:"version"`
	UpdatedAt int64                     `json:"updatedAt"`
	Groups    []XiaocongGatewayGroup    `json:"groups"`
	Lines     []XiaocongGatewayLine     `json:"lines"`
	Workflows []XiaocongGatewayWorkflow `json:"workflows"`
}

func DefaultXiaocongGatewayConfig() XiaocongGatewayConfig {
	return XiaocongGatewayConfig{
		Version:   1,
		Groups:    []XiaocongGatewayGroup{},
		Lines:     []XiaocongGatewayLine{},
		Workflows: []XiaocongGatewayWorkflow{},
	}
}

func newGatewayID(prefix string) string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return prefix + common.GetTimeString()
	}
	return prefix + hex.EncodeToString(buf)
}

func isValidGatewayType(t string) bool {
	switch t {
	case XiaocongGatewayTypeVideo, XiaocongGatewayTypeAudio, XiaocongGatewayTypeImage, XiaocongGatewayTypeText, XiaocongGatewayTypeOther:
		return true
	}
	return false
}

func normalizeGatewayType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	if !isValidGatewayType(t) {
		return XiaocongGatewayTypeOther
	}
	return t
}

func normalizeGatewayProviderAuth(auth *XiaocongGatewayProviderAuth) *XiaocongGatewayProviderAuth {
	if auth == nil {
		return &XiaocongGatewayProviderAuth{Mode: XiaocongGatewayAuthModeHeader, HeaderName: "Authorization", Prefix: "Bearer "}
	}
	mode := strings.ToLower(strings.TrimSpace(auth.Mode))
	if mode != XiaocongGatewayAuthModeQuery {
		mode = XiaocongGatewayAuthModeHeader
	}
	out := &XiaocongGatewayProviderAuth{Mode: mode}
	if mode == XiaocongGatewayAuthModeQuery {
		out.QueryKey = strings.TrimSpace(auth.QueryKey)
		if out.QueryKey == "" {
			out.QueryKey = "api_key"
		}
		return out
	}
	out.HeaderName = strings.TrimSpace(auth.HeaderName)
	if out.HeaderName == "" {
		out.HeaderName = "Authorization"
	}
	out.Prefix = auth.Prefix
	if out.Prefix == "" && strings.EqualFold(out.HeaderName, "Authorization") {
		out.Prefix = "Bearer "
	}
	return out
}

// NormalizeXiaocongGatewayConfig trims values, fills defaults, assigns missing
// IDs and validates uniqueness and required fields.
func NormalizeXiaocongGatewayConfig(cfg *XiaocongGatewayConfig) error {
	if cfg == nil {
		return errors.New("网关配置不能为空")
	}
	if cfg.Version <= 0 {
		cfg.Version = 1
	}
	if cfg.Groups == nil {
		cfg.Groups = []XiaocongGatewayGroup{}
	}
	if cfg.Lines == nil {
		cfg.Lines = []XiaocongGatewayLine{}
	}
	if cfg.Workflows == nil {
		cfg.Workflows = []XiaocongGatewayWorkflow{}
	}

	groupIDs := map[string]bool{}
	for i := range cfg.Groups {
		g := &cfg.Groups[i]
		g.ID = strings.TrimSpace(g.ID)
		if g.ID == "" {
			g.ID = newGatewayID("grp_")
		}
		if groupIDs[g.ID] {
			return fmt.Errorf("线路分组 ID 重复：%s", g.ID)
		}
		groupIDs[g.ID] = true
		g.Name = strings.TrimSpace(g.Name)
		if g.Name == "" {
			return errors.New("线路分组名称不能为空")
		}
		g.Type = normalizeGatewayType(g.Type)
		if !g.PollingEnabled {
			g.MaxAttempts = 1
		}
		if g.MaxAttempts < 1 {
			g.MaxAttempts = XiaocongGatewayDefaultMaxAttempts
		}
	}

	lineCodes := map[string]bool{}
	for i := range cfg.Lines {
		l := &cfg.Lines[i]
		l.ID = strings.TrimSpace(l.ID)
		if l.ID == "" {
			l.ID = newGatewayID("line_")
		}
		l.Code = strings.TrimSpace(l.Code)
		if l.Code == "" {
			return errors.New("上游线路编码不能为空")
		}
		if lineCodes[l.Code] {
			return fmt.Errorf("上游线路编码重复：%s", l.Code)
		}
		lineCodes[l.Code] = true
		l.Name = strings.TrimSpace(l.Name)
		if l.Name == "" {
			l.Name = l.Code
		}
		l.Type = normalizeGatewayType(l.Type)
		l.GroupID = strings.TrimSpace(l.GroupID)
		if l.GroupID == "" || !groupIDs[l.GroupID] {
			return fmt.Errorf("线路「%s」所属分组不存在", l.Code)
		}
		if l.Weight <= 0 {
			l.Weight = XiaocongGatewayDefaultWeight
		}

		p := &l.Provider
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		if p.BaseURL == "" {
			return fmt.Errorf("线路「%s」接口地址不能为空", l.Code)
		}
		parsed, err := url.Parse(p.BaseURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("线路「%s」接口地址必须是有效的 http/https 地址", l.Code)
		}
		p.Protocol = strings.ToLower(strings.TrimSpace(p.Protocol))
		if p.Protocol != XiaocongGatewayProtocolNiwa {
			p.Protocol = XiaocongGatewayProtocolHTTP
		}
		p.TaskPath = strings.TrimSpace(p.TaskPath)
		if p.TaskPath == "" {
			p.TaskPath = XiaocongGatewayDefaultTaskPath
		}
		if !strings.HasPrefix(p.TaskPath, "/") && !strings.HasPrefix(p.TaskPath, "http") {
			p.TaskPath = "/" + p.TaskPath
		}
		p.PollPath = strings.TrimSpace(p.PollPath)
		if p.PollPath == "" {
			p.PollPath = XiaocongGatewayDefaultPollPath
		}
		if !strings.HasPrefix(p.PollPath, "/") && !strings.HasPrefix(p.PollPath, "http") {
			p.PollPath = "/" + p.PollPath
		}
		p.TimeoutSec = normalizeGatewayTimeout(p.TimeoutSec)
		p.Auth = normalizeGatewayProviderAuth(p.Auth)
		if len(p.Headers) > 0 {
			headers := map[string]string{}
			for k, v := range p.Headers {
				key := strings.TrimSpace(k)
				if key == "" {
					continue
				}
				headers[key] = v
			}
			p.Headers = headers
		}
	}

	apiCodes := map[string]bool{}
	for i := range cfg.Workflows {
		w := &cfg.Workflows[i]
		w.ID = strings.TrimSpace(w.ID)
		if w.ID == "" {
			w.ID = newGatewayID("wf_")
		}
		w.ApiCode = strings.TrimSpace(w.ApiCode)
		if w.ApiCode == "" {
			return errors.New("工作流编码 api_code 不能为空")
		}
		if apiCodes[w.ApiCode] {
			return fmt.Errorf("工作流编码重复：%s", w.ApiCode)
		}
		apiCodes[w.ApiCode] = true
		w.Name = strings.TrimSpace(w.Name)
		if w.Name == "" {
			w.Name = w.ApiCode
		}
		w.Type = normalizeGatewayType(w.Type)
		w.DefaultGroupID = strings.TrimSpace(w.DefaultGroupID)
		if w.DefaultGroupID != "" && !groupIDs[w.DefaultGroupID] {
			return fmt.Errorf("工作流「%s」默认分组不存在", w.ApiCode)
		}
		w.ResponseMode = normalizeGatewayResponseMode(w.ResponseMode)
		if w.PriceQuota < 0 {
			return fmt.Errorf("工作流「%s」扣费额度不能为负数", w.ApiCode)
		}
		if w.PriceQuota > int64(common.MaxQuota) {
			return fmt.Errorf("工作流「%s」扣费额度不能超过 %d", w.ApiCode, common.MaxQuota)
		}
		w.InputSchema = normalizeGatewayInputFields(w.InputSchema)
		if w.OutputTemplate == nil {
			w.OutputTemplate = map[string]any{}
		}
		if w.Poll.IntervalSec <= 0 {
			w.Poll.IntervalSec = XiaocongGatewayDefaultPollIntervalSec
		}
		if w.Poll.IntervalSec > 300 {
			w.Poll.IntervalSec = 300
		}
		if w.Poll.MaxDurationSec <= 0 {
			w.Poll.MaxDurationSec = XiaocongGatewayDefaultPollMaxSec
		}
		if w.Poll.MaxDurationSec > 86400 {
			w.Poll.MaxDurationSec = 86400
		}
		if w.Bindings == nil {
			w.Bindings = []XiaocongGatewayBinding{}
		}
		seenLines := map[string]bool{}
		for j := range w.Bindings {
			b := &w.Bindings[j]
			b.LineCode = strings.TrimSpace(b.LineCode)
			if b.LineCode == "" {
				return fmt.Errorf("工作流「%s」存在未选择线路的字段分支", w.ApiCode)
			}
			if seenLines[b.LineCode] {
				return fmt.Errorf("工作流「%s」重复绑定线路：%s", w.ApiCode, b.LineCode)
			}
			seenLines[b.LineCode] = true
			if !lineCodes[b.LineCode] {
				return fmt.Errorf("工作流「%s」绑定的线路「%s」不存在", w.ApiCode, b.LineCode)
			}
			if b.PriceQuota < 0 {
				return fmt.Errorf("工作流「%s」线路「%s」扣费额度不能为负数", w.ApiCode, b.LineCode)
			}
			if b.PriceQuota > int64(common.MaxQuota) {
				return fmt.Errorf("工作流「%s」线路「%s」扣费额度不能超过 %d", w.ApiCode, b.LineCode, common.MaxQuota)
			}
			if b.RequestMapping == nil {
				b.RequestMapping = map[string]any{}
			}
			b.ResponseFields.ID = strings.TrimSpace(b.ResponseFields.ID)
			b.ResponseFields.Code = strings.TrimSpace(b.ResponseFields.Code)
			b.ResponseFields.Status = strings.TrimSpace(b.ResponseFields.Status)
			b.ResponseFields.VideoURL = strings.TrimSpace(b.ResponseFields.VideoURL)
			b.ResponseFields.YsData = strings.TrimSpace(b.ResponseFields.YsData)
			b.ResponseFieldNames = resolveGatewayResponseFieldNames(b.ResponseFieldNames)
			if err := validateGatewayResponseFieldNames(b.ResponseFieldNames); err != nil {
				return fmt.Errorf("工作流「%s」线路「%s」：%s", w.ApiCode, b.LineCode, err.Error())
			}
			b.StatusMap.Pending = cleanGatewayStringList(b.StatusMap.Pending)
			b.StatusMap.Success = cleanGatewayStringList(b.StatusMap.Success)
			b.StatusMap.Failed = cleanGatewayStringList(b.StatusMap.Failed)
		}
	}
	return nil
}

func normalizeGatewayTimeout(timeoutSec int) int {
	if timeoutSec <= 0 {
		return XiaocongGatewayDefaultTimeoutSec
	}
	if timeoutSec > XiaocongGatewayMaxTimeoutSec {
		return XiaocongGatewayMaxTimeoutSec
	}
	return timeoutSec
}

func resolveGatewayResponseFieldNames(names XiaocongGatewayResponseFieldNames) XiaocongGatewayResponseFieldNames {
	names.Code = strings.TrimSpace(names.Code)
	names.ID = strings.TrimSpace(names.ID)
	names.Status = strings.TrimSpace(names.Status)
	names.VideoURL = strings.TrimSpace(names.VideoURL)
	names.YsData = strings.TrimSpace(names.YsData)
	if names.Code == "" {
		names.Code = "code"
	}
	if names.ID == "" {
		names.ID = "id"
	}
	if names.Status == "" {
		names.Status = "status"
	}
	if names.VideoURL == "" {
		names.VideoURL = "video_url"
	}
	if names.YsData == "" {
		names.YsData = "ys_data"
	}
	return names
}

func validateGatewayResponseFieldNames(names XiaocongGatewayResponseFieldNames) error {
	pairs := []struct {
		role string
		name string
	}{
		{"code", names.Code},
		{"id", names.ID},
		{"status", names.Status},
		{"video_url", names.VideoURL},
		{"ys_data", names.YsData},
	}
	seen := map[string]string{}
	for _, pair := range pairs {
		if strings.ContainsAny(pair.name, " \t\r\n.{}|[]") {
			return fmt.Errorf("返回变量名「%s」不能包含空格、点号或括号", pair.name)
		}
		if pair.role != "status" && pair.name == "status" {
			return fmt.Errorf("返回变量名「status」为系统保留字段")
		}
		if previous, exists := seen[pair.name]; exists {
			return fmt.Errorf("返回变量名重复：%s（%s 与 %s）", pair.name, previous, pair.role)
		}
		seen[pair.name] = pair.role
	}
	return nil
}

func normalizeGatewayResponseMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case XiaocongGatewayResponseModeSync:
		return XiaocongGatewayResponseModeSync
	case XiaocongGatewayResponseModeAsync:
		return XiaocongGatewayResponseModeAsync
	default:
		return XiaocongGatewayResponseModeAuto
	}
}

func normalizeGatewayInputFields(fields []XiaocongGatewayInputField) []XiaocongGatewayInputField {
	if fields == nil {
		return []XiaocongGatewayInputField{}
	}
	out := make([]XiaocongGatewayInputField, 0, len(fields))
	for _, f := range fields {
		f.Key = strings.TrimSpace(f.Key)
		if f.Key == "" {
			continue
		}
		switch f.Type {
		case "string", "number", "boolean", "object", "array":
		default:
			f.Type = "string"
		}
		if f.Type != "string" {
			f.DefaultValue = strings.TrimSpace(f.DefaultValue)
		}
		f.Children = normalizeGatewayInputFields(f.Children)
		out = append(out, f)
	}
	return out
}

func cleanGatewayStringList(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, item := range list {
		value := strings.TrimSpace(item)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ReadXiaocongGatewayConfig loads the stored config from the option map. A
// missing or invalid stored value yields the empty default configuration.
func ReadXiaocongGatewayConfig() XiaocongGatewayConfig {
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[XiaocongGatewayConfigOptionKey])
	common.OptionMapRWMutex.RUnlock()
	cfg := DefaultXiaocongGatewayConfig()
	if raw == "" {
		return cfg
	}
	if err := common.Unmarshal([]byte(raw), &cfg); err != nil {
		return DefaultXiaocongGatewayConfig()
	}
	if cfg.Groups == nil {
		cfg.Groups = []XiaocongGatewayGroup{}
	}
	if cfg.Lines == nil {
		cfg.Lines = []XiaocongGatewayLine{}
	}
	if cfg.Workflows == nil {
		cfg.Workflows = []XiaocongGatewayWorkflow{}
	}
	return cfg
}

// maskGatewaySecret keeps a short recognisable tail so admins can tell which
// secret is stored without exposing it.
func maskGatewaySecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= 8 {
		return "••••••••"
	}
	return value[:3] + "••••" + value[len(value)-4:]
}

// MaskXiaocongGatewayConfig returns a copy safe to send to the admin console:
// secrets are masked and presence flags are attached in provider headers.
func MaskXiaocongGatewayConfig(cfg XiaocongGatewayConfig) XiaocongGatewayConfig {
	out := cfg
	out.Groups = make([]XiaocongGatewayGroup, len(cfg.Groups))
	copy(out.Groups, cfg.Groups)
	out.Lines = make([]XiaocongGatewayLine, len(cfg.Lines))
	for i, line := range cfg.Lines {
		copied := line
		if copied.Provider.Auth != nil {
			auth := *copied.Provider.Auth
			copied.Provider.Auth = &auth
		}
		if len(copied.Provider.Headers) > 0 {
			headers := make(map[string]string, len(copied.Provider.Headers))
			for k, v := range copied.Provider.Headers {
				headers[k] = v
			}
			copied.Provider.Headers = headers
		}
		copied.Provider.ApiKey = maskGatewaySecret(line.Provider.ApiKey)
		copied.Provider.ApiSecret = maskGatewaySecret(line.Provider.ApiSecret)
		copied.Provider.CallbackSecret = maskGatewaySecret(line.Provider.CallbackSecret)
		out.Lines[i] = copied
	}
	out.Workflows = make([]XiaocongGatewayWorkflow, len(cfg.Workflows))
	for i, wf := range cfg.Workflows {
		copied := wf
		copied.InputSchema = make([]XiaocongGatewayInputField, len(wf.InputSchema))
		copy(copied.InputSchema, wf.InputSchema)
		copied.Bindings = make([]XiaocongGatewayBinding, len(wf.Bindings))
		for j, b := range wf.Bindings {
			bCopy := b
			bCopy.RequestMapping = cloneGatewayJSONMap(b.RequestMapping)
			copied.Bindings[j] = bCopy
		}
		copied.OutputTemplate = cloneGatewayJSONMap(wf.OutputTemplate)
		out.Workflows[i] = copied
	}
	return out
}

func cloneGatewayJSONMap(src map[string]any) map[string]any {
	if src == nil {
		return map[string]any{}
	}
	data, err := common.Marshal(src)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := common.Unmarshal(data, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

// SaveXiaocongGatewayConfig merges masked secrets with the stored values,
// normalizes and persists the configuration, returning the masked result.
func SaveXiaocongGatewayConfig(next XiaocongGatewayConfig) (XiaocongGatewayConfig, error) {
	// Deep-copy first because merging secrets mutates the slice elements in
	// place and callers keep referencing their input value.
	copied := DefaultXiaocongGatewayConfig()
	if data, err := common.Marshal(next); err == nil {
		if err := common.Unmarshal(data, &copied); err != nil {
			return XiaocongGatewayConfig{}, err
		}
	}
	current := ReadXiaocongGatewayConfig()
	mergeGatewaySecrets(&copied, current)
	if err := NormalizeXiaocongGatewayConfig(&copied); err != nil {
		return XiaocongGatewayConfig{}, err
	}
	copied.UpdatedAt = common.GetTimestamp()
	payload, err := common.Marshal(copied)
	if err != nil {
		return XiaocongGatewayConfig{}, err
	}
	if err := model.UpdateOption(XiaocongGatewayConfigOptionKey, string(payload)); err != nil {
		return XiaocongGatewayConfig{}, err
	}
	return MaskXiaocongGatewayConfig(copied), nil
}

func mergeGatewaySecrets(next *XiaocongGatewayConfig, current XiaocongGatewayConfig) {
	currentByID := make(map[string]XiaocongGatewayLine, len(current.Lines))
	currentByCode := make(map[string]XiaocongGatewayLine, len(current.Lines))
	for _, l := range current.Lines {
		currentByID[l.ID] = l
		currentByCode[l.Code] = l
	}
	for i := range next.Lines {
		line := &next.Lines[i]
		prev, ok := currentByID[line.ID]
		if !ok {
			prev = currentByCode[line.Code]
		}
		line.Provider.ApiKey = mergeGatewaySecretValue(line.Provider.ApiKey, prev.Provider.ApiKey)
		line.Provider.ApiSecret = mergeGatewaySecretValue(line.Provider.ApiSecret, prev.Provider.ApiSecret)
		line.Provider.CallbackSecret = mergeGatewaySecretValue(line.Provider.CallbackSecret, prev.Provider.CallbackSecret)
	}
}

func mergeGatewaySecretValue(incoming, existing string) string {
	incoming = strings.TrimSpace(incoming)
	if incoming == "" {
		return existing
	}
	if existing != "" && incoming == maskGatewaySecret(existing) {
		return existing
	}
	return incoming
}

// SortedGatewayLinesByWeight returns lines sorted by weight desc, stable for
// equal weights by original order.
func SortedGatewayLinesByWeight(lines []XiaocongGatewayLine) []XiaocongGatewayLine {
	out := append([]XiaocongGatewayLine(nil), lines...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Weight > out[j].Weight })
	return out
}
