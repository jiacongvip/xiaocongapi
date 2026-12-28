package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

const (
	XiaocongGatewayErrCodeInvalidParams       = 40001
	XiaocongGatewayErrCodeWorkflowNotFound    = 40401
	XiaocongGatewayErrCodeWorkflowDisabled    = 40402
	XiaocongGatewayErrCodeLineNotFound        = 40403
	XiaocongGatewayErrCodeTaskNotFound        = 40404
	XiaocongGatewayErrCodeOperationConflict   = 40901
	XiaocongGatewayErrCodeOperationPending    = 40902
	XiaocongGatewayErrCodeBillingStateConflict = 40903
	XiaocongGatewayErrCodeAllLinesFailed      = 50201
	XiaocongGatewayErrCodeBillingUnavailable  = 50301
	XiaocongGatewayErrCodeUpstreamTimeout     = 50401
	XiaocongGatewayErrCodeInternal            = 50000

	XiaocongGatewayOutcomeTimeout = "timeout"

	// 提交受理判定（内部任务记录 / 下游接口字段使用）
	XiaocongGatewayAcceptanceNotAccepted   = "not_accepted"
	XiaocongGatewayAcceptancePendingReview = "pending_review"
	XiaocongGatewayAcceptanceAccepted      = "accepted"

	xiaocongGatewayMaxConcurrency   = 32
	xiaocongGatewayTaskRetentionDay = 30
)

// XiaocongGatewayError carries the stable downstream business error code.
type XiaocongGatewayError struct {
	Code int
	Msg  string
}

func (e *XiaocongGatewayError) Error() string {
	return e.Msg
}

// XiaocongGatewayAttemptLog records one upstream line attempt inside a task.
type XiaocongGatewayAttemptLog struct {
	LineCode     string `json:"lineCode"`
	RemoteTaskID string `json:"remoteTaskId,omitempty"`
	Status       string `json:"status"`
	Error        string `json:"error,omitempty"`
	StartedAt    int64  `json:"startedAt"`
	FinishedAt   int64  `json:"finishedAt"`
}

type gatewayCandidate struct {
	Line    XiaocongGatewayLine
	Binding XiaocongGatewayBinding
}

type gatewayAttemptOutcome struct {
	outcome          string
	remoteTaskID     string
	errMsg           string
	resultJSON       string
	upstreamRequest  string
	upstreamResponse string
	submitStage      string
	acceptance       string
	pendingReview    bool
	stale            bool
}

var (
	gatewayRunnerOnce sync.Once
	gatewaySemaphore  = make(chan struct{}, xiaocongGatewayMaxConcurrency)
	gatewayInflight   sync.Map
)

func findGatewayGroup(cfg XiaocongGatewayConfig, id string) (XiaocongGatewayGroup, bool) {
	id = strings.TrimSpace(id)
	for _, group := range cfg.Groups {
		if group.ID == id {
			return group, true
		}
	}
	return XiaocongGatewayGroup{}, false
}

func findGatewayLine(cfg XiaocongGatewayConfig, code string) (XiaocongGatewayLine, bool) {
	code = strings.TrimSpace(code)
	for _, line := range cfg.Lines {
		if line.Code == code {
			return line, true
		}
	}
	return XiaocongGatewayLine{}, false
}

func findGatewayWorkflow(cfg XiaocongGatewayConfig, apiCode string) *XiaocongGatewayWorkflow {
	apiCode = strings.TrimSpace(apiCode)
	for i := range cfg.Workflows {
		if cfg.Workflows[i].ApiCode == apiCode {
			return &cfg.Workflows[i]
		}
	}
	return nil
}

func findGatewayCandidate(candidates []gatewayCandidate, lineCode string) (gatewayCandidate, bool) {
	for _, candidate := range candidates {
		if candidate.Line.Code == lineCode {
			return candidate, true
		}
	}
	return gatewayCandidate{}, false
}

// buildGatewayCandidates returns the ordered lines to try for a workflow.
// A specified xianlu goes first; remaining lines in the same group follow by
// weight desc when polling is enabled and maxAttempts allows more attempts.
func buildGatewayCandidates(cfg XiaocongGatewayConfig, wf XiaocongGatewayWorkflow, xianlu string) ([]gatewayCandidate, error) {
	bindings := make(map[string]XiaocongGatewayBinding, len(wf.Bindings))
	for _, binding := range wf.Bindings {
		if binding.Enabled {
			bindings[binding.LineCode] = binding
		}
	}
	if code := strings.TrimSpace(xianlu); code != "" {
		line, ok := findGatewayLine(cfg, code)
		if !ok || !line.Enabled {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeLineNotFound, Msg: "线路不存在或已停用：" + code}
		}
		binding, ok := bindings[code]
		if !ok {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeLineNotFound, Msg: "工作流未绑定该线路或分支已停用：" + code}
		}
		candidates := []gatewayCandidate{{Line: line, Binding: binding}}
		group, ok := findGatewayGroup(cfg, line.GroupID)
		if ok && group.Enabled && group.PollingEnabled && group.MaxAttempts > 1 {
			others := make([]XiaocongGatewayLine, 0, len(cfg.Lines))
			for _, candidateLine := range cfg.Lines {
				if candidateLine.ID == line.ID || candidateLine.GroupID != group.ID || !candidateLine.Enabled {
					continue
				}
				if _, bound := bindings[candidateLine.Code]; !bound {
					continue
				}
				others = append(others, candidateLine)
			}
			others = SortedGatewayLinesByWeight(others)
			for _, other := range others {
				if len(candidates) >= group.MaxAttempts {
					break
				}
				candidates = append(candidates, gatewayCandidate{Line: other, Binding: bindings[other.Code]})
			}
		}
		return candidates, nil
	}

	group, ok := findGatewayGroup(cfg, wf.DefaultGroupID)
	if !ok || !group.Enabled {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeLineNotFound, Msg: "未指定线路且工作流默认分组不存在或已停用"}
	}
	lines := make([]XiaocongGatewayLine, 0, len(cfg.Lines))
	for _, line := range cfg.Lines {
		if line.GroupID != group.ID || !line.Enabled {
			continue
		}
		if _, bound := bindings[line.Code]; !bound {
			continue
		}
		lines = append(lines, line)
	}
	lines = SortedGatewayLinesByWeight(lines)
	limit := 1
	if group.PollingEnabled && group.MaxAttempts > 1 {
		limit = group.MaxAttempts
	}
	candidates := make([]gatewayCandidate, 0, limit)
	for _, line := range lines {
		if len(candidates) >= limit {
			break
		}
		candidates = append(candidates, gatewayCandidate{Line: line, Binding: bindings[line.Code]})
	}
	if len(candidates) == 0 {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeLineNotFound, Msg: "默认分组下没有可用线路"}
	}
	return candidates, nil
}

// gatewayInputFieldDefault converts a configured default value into the JSON
// type declared by the field. Invalid literals are ignored so they never send
// malformed upstream payloads.
func gatewayInputFieldDefault(field XiaocongGatewayInputField) (any, bool) {
	raw := strings.TrimSpace(field.DefaultValue)
	if raw == "" {
		return nil, false
	}
	if field.Type == "string" {
		return field.DefaultValue, true
	}
	var parsed any
	if err := common.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, false
	}
	switch field.Type {
	case "number":
		if value, ok := parsed.(float64); ok {
			return value, true
		}
	case "boolean":
		if value, ok := parsed.(bool); ok {
			return value, true
		}
	case "object":
		if value, ok := parsed.(map[string]any); ok {
			return value, true
		}
	case "array":
		if value, ok := parsed.([]any); ok {
			return value, true
		}
	}
	return nil, false
}

// applyGatewayInputDefaults fills missing or empty downstream input fields with
// their configured defaults, including nested object children.
func applyGatewayInputDefaults(fields []XiaocongGatewayInputField, input map[string]any) {
	for _, field := range fields {
		value, exists := input[field.Key]
		if !exists || isGatewayEmptyValue(value) {
			if def, ok := gatewayInputFieldDefault(field); ok {
				input[field.Key] = def
				value = def
				exists = true
			}
		}
		if len(field.Children) == 0 {
			continue
		}
		if field.Type == "array" {
			if items, ok := value.([]any); ok {
				for _, item := range items {
					if child, ok := item.(map[string]any); ok {
						applyGatewayInputDefaults(field.Children, child)
					}
				}
			}
			continue
		}
		if child, ok := value.(map[string]any); ok {
			applyGatewayInputDefaults(field.Children, child)
			continue
		}
		if !exists || isGatewayEmptyValue(value) {
			child := map[string]any{}
			applyGatewayInputDefaults(field.Children, child)
			if len(child) > 0 {
				input[field.Key] = child
			}
		}
	}
}

func validateGatewayInput(fields []XiaocongGatewayInputField, input map[string]any, prefix string) error {
	for _, field := range fields {
		path := field.Key
		if prefix != "" {
			path = prefix + "." + field.Key
		}
		value, exists := input[field.Key]
		missing := !exists || value == nil
		if !missing {
			if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
				missing = true
			}
		}
		if field.Required && missing {
			return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInvalidParams, Msg: "缺少必填字段：" + path}
		}
		if len(field.Children) == 0 || !exists {
			continue
		}
		if child, ok := value.(map[string]any); ok {
			if err := validateGatewayInput(field.Children, child, path); err != nil {
				return err
			}
		}
	}
	return nil
}

func mapGatewayBillingError(err error) error {
	if err == nil {
		return nil
	}
	var gatewayErr *XiaocongGatewayError
	if errors.As(err, &gatewayErr) {
		return err
	}
	switch {
	case errors.Is(err, model.ErrXiaocongTokenQuotaInsufficient):
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInsufficientQuota, Msg: "令牌剩余额度不足"}
	case errors.Is(err, model.ErrXiaocongUserQuotaInsufficient):
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInsufficientQuota, Msg: "账户剩余额度不足"}
	case errors.Is(err, model.ErrXiaocongBillingModeUnavailable):
		reason := model.XiaocongAtomicBillingUnavailableReason()
		if reason == "" {
			reason = err.Error()
		}
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeBillingUnavailable, Msg: reason}
	case errors.Is(err, model.ErrXiaocongGatewayTaskNotFailed):
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInvalidParams, Msg: "只有失败的任务可以重试"}
	case errors.Is(err, model.ErrXiaocongGatewayBillingStateConflict):
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeBillingStateConflict, Msg: err.Error()}
	case errors.Is(err, gorm.ErrRecordNotFound):
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeTaskNotFound, Msg: "任务不存在"}
	default:
		return &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: err.Error()}
	}
}

func takeGatewayOperationID(input map[string]any) string {
	if input == nil {
		return ""
	}
	for _, key := range []string{"operation_id", "operationId"} {
		raw, ok := input[key]
		if !ok {
			continue
		}
		delete(input, key)
		text := strings.TrimSpace(gatewayValueToString(raw))
		if text != "" {
			return text
		}
	}
	return ""
}

func gatewaySubmitRequestHash(apiCode, xianlu, inputJSON string) string {
	sum := sha256.Sum256([]byte(apiCode + "|" + strings.TrimSpace(xianlu) + "|" + inputJSON))
	return hex.EncodeToString(sum[:])
}

// SubmitXiaocongGatewayTask validates the downstream request, stores a pending
// task record and reserves its precharge in one transaction, then launches the
// background runner. input.operation_id (optional) makes repeated submissions
// idempotent: same params return the existing task, different params conflict.
func SubmitXiaocongGatewayTask(userID, tokenID int, apiCode, xianlu string, input map[string]any) (*model.XiaocongGatewayTask, error) {
	apiCode = strings.TrimSpace(apiCode)
	if apiCode == "" {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInvalidParams, Msg: "缺少必填字段：api_code"}
	}
	if input == nil {
		input = map[string]any{}
	}
	operationID := takeGatewayOperationID(input)
	cfg := ReadXiaocongGatewayConfig()
	workflow := findGatewayWorkflow(cfg, apiCode)
	if workflow == nil {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeWorkflowNotFound, Msg: "工作流不存在：" + apiCode}
	}
	if !workflow.Enabled {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeWorkflowDisabled, Msg: "工作流已停用：" + apiCode}
	}
	applyGatewayInputDefaults(workflow.InputSchema, input)
	if err := validateGatewayInput(workflow.InputSchema, input, ""); err != nil {
		return nil, err
	}
	candidates, err := buildGatewayCandidates(cfg, *workflow, xianlu)
	if err != nil {
		return nil, err
	}
	inputJSON, err := common.Marshal(input)
	if err != nil {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "序列化输入参数失败"}
	}
	precharge := gatewayPrechargeQuota(*workflow, candidates)
	if precharge > 0 {
		if reason := model.XiaocongAtomicBillingUnavailableReason(); reason != "" {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeBillingUnavailable, Msg: reason}
		}
	}
	requestHash := gatewaySubmitRequestHash(apiCode, strings.TrimSpace(xianlu), string(inputJSON))
	if operationID != "" {
		existing, findErr := model.GetXiaocongBillingOperation(userID, "gateway", operationID)
		if findErr == nil && existing != nil {
			if existing.RequestHash != requestHash {
				return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeOperationConflict, Msg: "operation_id 冲突：相同标识已用于不同参数的请求，请使用新的 operation_id 重新提交"}
			}
			switch existing.State {
			case model.XiaocongBillingOperationStateSubmitted:
				if task, taskErr := model.GetXiaocongGatewayTask(existing.TaskID); taskErr == nil && task != nil && task.UserId == userID {
					return task, nil
				}
				return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeOperationPending, Msg: "相同操作标识的请求已受理，但关联任务暂不可读，请稍后用相同标识重试或查询任务"}
			case model.XiaocongBillingOperationStateRejected:
				// 上次明确被上游拒绝：允许用同一标识重新提交（由事务内条件重置）。
			default:
				return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeOperationPending, Msg: "相同操作标识的请求正在处理中或待核对，请勿重复提交"}
			}
		} else if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "查询操作标识失败：" + findErr.Error()}
		}
	}
	tokenUnlimited := false
	tokenKey := ""
	if precharge > 0 {
		token, tokenErr := model.GetTokenById(tokenID)
		if tokenErr != nil {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "读取令牌失败：" + tokenErr.Error()}
		}
		if token == nil {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "读取令牌失败：令牌不存在"}
		}
		if token.UserId != userID {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInsufficientQuota, Msg: "令牌不属于当前用户"}
		}
		tokenUnlimited = token.UnlimitedQuota
		tokenKey = token.Key
	}
	task := &model.XiaocongGatewayTask{
		ID:        model.NewXiaocongGatewayTaskID(),
		UserId:    userID,
		TokenId:   tokenID,
		ApiCode:   apiCode,
		Xianlu:    strings.TrimSpace(xianlu),
		Status:    model.XiaocongGatewayStatusPending,
		InputData: string(inputJSON),
	}
	outcome, err := model.CreateXiaocongGatewayTaskWithReservation(task, tokenUnlimited, tokenKey, precharge, operationID, requestHash)
	if err != nil {
		return nil, mapGatewayBillingError(err)
	}
	if outcome.Conflict {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeOperationConflict, Msg: "operation_id 冲突：相同标识已用于不同参数的请求，请使用新的 operation_id 重新提交"}
	}
	if outcome.ExistingTaskID != "" {
		if existingTask, taskErr := model.GetXiaocongGatewayTask(outcome.ExistingTaskID); taskErr == nil && existingTask != nil && existingTask.UserId == userID {
			return existingTask, nil
		}
	}
	if outcome.Task == nil {
		switch outcome.OperationState {
		case model.XiaocongBillingOperationStateSubmitted, model.XiaocongBillingOperationStateProcessing, model.XiaocongBillingOperationStatePendingReview:
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeOperationPending, Msg: "相同操作标识的请求正在处理中或待核对，请勿重复提交"}
		default:
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "创建网关任务失败"}
		}
	}
	launchGatewayTaskAtRound(outcome.Task.ID, outcome.Task.BillingRound, false)
	return outcome.Task, nil
}

// RetryXiaocongGatewayTask resets a failed task into a new billing round and runs it again.
func RetryXiaocongGatewayTask(taskID string) (*model.XiaocongGatewayTask, error) {
	task, err := model.GetXiaocongGatewayTask(taskID)
	if err != nil {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeTaskNotFound, Msg: "任务不存在：" + taskID}
	}
	if task.Status != model.XiaocongGatewayStatusFailed {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInvalidParams, Msg: "只有失败的任务可以重试"}
	}
	cfg := ReadXiaocongGatewayConfig()
	workflow := findGatewayWorkflow(cfg, task.ApiCode)
	if workflow == nil {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeWorkflowNotFound, Msg: "工作流不存在：" + task.ApiCode}
	}
	if !workflow.Enabled {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeWorkflowDisabled, Msg: "工作流已停用：" + task.ApiCode}
	}
	candidates, err := buildGatewayCandidates(cfg, *workflow, task.Xianlu)
	if err != nil {
		return nil, err
	}
	precharge := gatewayPrechargeQuota(*workflow, candidates)
	tokenUnlimited := false
	tokenKey := ""
	if precharge > 0 {
		if reason := model.XiaocongAtomicBillingUnavailableReason(); reason != "" {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeBillingUnavailable, Msg: reason}
		}
		token, tokenErr := model.GetTokenById(task.TokenId)
		if tokenErr != nil {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "读取令牌失败：" + tokenErr.Error()}
		}
		if token == nil {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInternal, Msg: "读取令牌失败：令牌不存在"}
		}
		if token.UserId != task.UserId {
			return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInsufficientQuota, Msg: "令牌不属于当前用户"}
		}
		tokenUnlimited = token.UnlimitedQuota
		tokenKey = token.Key
	}
	updated, err := model.RetryXiaocongGatewayTaskWithReservation(task.ID, precharge, tokenUnlimited, tokenKey)
	if err != nil {
		return nil, mapGatewayBillingError(err)
	}
	launchGatewayTaskAtRound(updated.ID, updated.BillingRound, false)
	return updated, nil
}

// XiaocongGatewayTaskAcceptanceStatus maps persisted task state to a stable,
// machine-readable acceptance status for downstream clients.
func XiaocongGatewayTaskAcceptanceStatus(task *model.XiaocongGatewayTask) string {
	if task == nil {
		return ""
	}
	switch {
	case task.Status == model.XiaocongGatewayStatusSuccess:
		return XiaocongGatewayAcceptanceAccepted
	case task.BillingStatus == model.XiaocongGatewayBillingStatusPendingReview ||
		task.SubmitStage == model.XiaocongGatewaySubmitStageSubmitting ||
		task.SubmitStage == model.XiaocongGatewaySubmitStagePendingReview:
		return XiaocongGatewayAcceptancePendingReview
	case strings.TrimSpace(task.RemoteTaskID) != "" || task.SubmitStage == model.XiaocongGatewaySubmitStageAccepted:
		return XiaocongGatewayAcceptanceAccepted
	case task.SubmitStage == model.XiaocongGatewaySubmitStageNotAccepted:
		return XiaocongGatewayAcceptanceNotAccepted
	case task.Status == model.XiaocongGatewayStatusFailed:
		return XiaocongGatewayAcceptanceNotAccepted
	default:
		return "processing"
	}
}

// ResolveXiaocongGatewayPendingReview exposes the admin/manual settlement path:
// rebind -> only poll a known remote task; refund -> confirm not accepted;
// settle -> confirm upstream success and finalize local billing.
func ResolveXiaocongGatewayPendingReview(taskID, action, remoteTaskID, resultJSON, note string, actualQuota int64) (*model.XiaocongGatewayTask, error) {
	action = strings.TrimSpace(strings.ToLower(action))
	switch action {
	case "rebind", "refund", "settle":
	default:
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInvalidParams, Msg: "不支持的人工核对动作：" + action + "（仅支持 rebind / refund / settle）"}
	}
	updated, err := model.ResolveXiaocongGatewayPendingReview(taskID, action, remoteTaskID, resultJSON, actualQuota, note)
	if err != nil {
		return nil, mapGatewayBillingError(err)
	}
	if action == "rebind" && updated != nil && updated.Status == model.XiaocongGatewayStatusRunning {
		launchGatewayTaskAtRound(updated.ID, updated.BillingRound, true)
	}
	return updated, nil
}

func launchGatewayTask(taskID string, resume bool) {
	task, err := model.GetXiaocongGatewayTask(taskID)
	if err != nil {
		return
	}
	launchGatewayTaskAtRound(task.ID, task.BillingRound, resume)
}

func launchGatewayTaskAtRound(taskID string, round int, resume bool) {
	inflightKey := fmt.Sprintf("%s#%d", taskID, round)
	if _, loaded := gatewayInflight.LoadOrStore(inflightKey, struct{}{}); loaded {
		return
	}
	go func() {
		defer gatewayInflight.Delete(inflightKey)
		gatewaySemaphore <- struct{}{}
		defer func() { <-gatewaySemaphore }()
		defer func() {
			if recovered := recover(); recovered != nil {
				common.SysError(common.LogText("xiaocong gateway task panic: %v", recovered))
				handleGatewayTaskPanic(taskID, round, fmt.Sprintf("网关任务执行异常：%v", recovered))
			}
		}()
		executeGatewayTaskAtRound(taskID, round, resume)
	}()
}

func decodeGatewayAttemptLogs(raw string) []XiaocongGatewayAttemptLog {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var logs []XiaocongGatewayAttemptLog
	if err := common.Unmarshal([]byte(raw), &logs); err != nil {
		return nil
	}
	return logs
}

func failGatewayTask(taskID, reason string) {
	task, err := model.GetXiaocongGatewayTask(taskID)
	if err != nil {
		return
	}
	failGatewayTaskAtRound(taskID, task.BillingRound, reason)
}

func finalizeGatewaySubmissionPendingReview(taskID string, round int, fields map[string]any, reason string) {
	if fields == nil {
		fields = map[string]any{}
	}
	if strings.TrimSpace(reason) != "" {
		fields["error"] = reason
	}
	if _, ok := fields["finished_at"]; !ok {
		fields["finished_at"] = common.GetTimestamp()
	}
	outcome, err := model.FinalizeXiaocongGatewaySubmissionPendingReview(taskID, round, fields, reason)
	if err != nil {
		common.SysError(common.LogText("failed to finalize xiaocong gateway pending review: task=%s round=%d err=%s", taskID, round, err.Error()))
		return
	}
	if outcome.PendingReview {
		common.SysLog(common.LogText("xiaocong gateway submit recorded as pending review: task=%s round=%d", taskID, round))
	}
}

func gatewaySubmitStageUncertain(task *model.XiaocongGatewayTask) bool {
	if task == nil {
		return false
	}
	stage := strings.TrimSpace(task.SubmitStage)
	if stage == model.XiaocongGatewaySubmitStageSubmitting || stage == model.XiaocongGatewaySubmitStagePendingReview {
		return true
	}
	// 旧数据没有 submit_stage：只要已有远端任务号就必须续查，不能重发。
	if stage == "" && strings.TrimSpace(task.RemoteTaskID) != "" {
		return true
	}
	return false
}

// handleGatewayTaskPanic 处理执行协程 panic：已受理（有远端任务号）或提交阶段未确认的任务
// 不能按普通失败自动退款/重来，必须转为待人工核对，保留原预扣。
func handleGatewayTaskPanic(taskID string, round int, reason string) {
	var task *model.XiaocongGatewayTask
	if current, err := model.GetXiaocongGatewayTask(taskID); err == nil {
		task = current
	}
	acceptedUnfinished := task != nil &&
		task.BillingRound == round &&
		task.Status != model.XiaocongGatewayStatusSuccess &&
		task.Status != model.XiaocongGatewayStatusFailed &&
		(strings.TrimSpace(task.RemoteTaskID) != "" || task.SubmitStage == model.XiaocongGatewaySubmitStageAccepted)
	if acceptedUnfinished {
		fields := map[string]any{
			"error":       reason,
			"finished_at": common.GetTimestamp(),
		}
		finalizeGatewaySubmissionPendingReview(taskID, round, fields, reason+"；任务已受理或可能已受理，已停止自动重发并保留预扣待人工核对")
		return
	}
	failGatewayTaskAtRound(taskID, round, reason)
}

func failGatewayTaskAtRound(taskID string, round int, reason string) {
	var task *model.XiaocongGatewayTask
	if current, err := model.GetXiaocongGatewayTask(taskID); err == nil {
		task = current
	}
	fields := map[string]any{
		"error":       reason,
		"finished_at": common.GetTimestamp(),
	}
	// 提交阶段未确认（submitting / pending_review）或已有远端任务号：禁止按失败自动退款。
	if task != nil && task.BillingRound == round &&
		(task.SubmitStage == model.XiaocongGatewaySubmitStageSubmitting || task.SubmitStage == model.XiaocongGatewaySubmitStagePendingReview) {
		finalizeGatewaySubmissionPendingReview(taskID, round, fields, reason)
		return
	}
	outcome, err := model.FinalizeXiaocongGatewayFailure(taskID, round, fields, reason)
	if err != nil {
		common.SysError(common.LogText("failed to finalize xiaocong gateway failure: task=%s round=%d err=%s", taskID, round, err.Error()))
		return
	}
	if outcome.PendingReview {
		common.SysLog(common.LogText("xiaocong gateway failure recorded as pending review: task=%s round=%d", taskID, round))
	}
}

func persistGatewayAttempt(taskID string, logs []XiaocongGatewayAttemptLog, candidate gatewayCandidate, outcome gatewayAttemptOutcome, startedAt int64) (map[string]any, []XiaocongGatewayAttemptLog) {
	logs = append(logs, XiaocongGatewayAttemptLog{
		LineCode:     candidate.Line.Code,
		RemoteTaskID: outcome.remoteTaskID,
		Status:       outcome.outcome,
		Error:        outcome.errMsg,
		StartedAt:    startedAt,
		FinishedAt:   common.GetTimestamp(),
	})
	logJSON, _ := common.Marshal(logs)
	fields := map[string]any{
		"attempts":          len(logs),
		"attempts_log":      string(logJSON),
		"line_code":         candidate.Line.Code,
		"remote_task_id":    outcome.remoteTaskID,
		"upstream_request":  outcome.upstreamRequest,
		"upstream_response": outcome.upstreamResponse,
	}
	if outcome.outcome == XiaocongGatewayOutcomeSuccess {
		fields["status"] = model.XiaocongGatewayStatusSuccess
		fields["result"] = outcome.resultJSON
		fields["error"] = ""
		fields["finished_at"] = common.GetTimestamp()
	} else {
		fields["error"] = outcome.errMsg
	}
	if outcome.submitStage != "" {
		fields["submit_stage"] = outcome.submitStage
		if outcome.submitStage != model.XiaocongGatewaySubmitStageSubmitting {
			fields["submit_finished_at"] = common.GetTimestamp()
		}
	}
	return fields, logs
}

func finalizeGatewayTaskSuccess(taskID string, round int, workflow XiaocongGatewayWorkflow, candidate gatewayCandidate, fields map[string]any) {
	actual := gatewayEffectivePriceQuota(workflow, candidate.Binding)
	outcome, err := model.FinalizeXiaocongGatewaySuccess(taskID, round, fields, actual)
	if err != nil {
		common.SysError(common.LogText("failed to finalize xiaocong gateway success: task=%s round=%d err=%s", taskID, round, err.Error()))
		return
	}
	if outcome.PendingReview {
		common.SysLog(common.LogText("xiaocong gateway success recorded as pending review: task=%s round=%d", taskID, round))
	}
}

func executeGatewayTask(taskID string, resume bool) {
	task, err := model.GetXiaocongGatewayTask(taskID)
	if err != nil {
		return
	}
	executeGatewayTaskAtRound(taskID, task.BillingRound, resume)
}

func executeGatewayTaskAtRound(taskID string, round int, resume bool) {
	task, err := model.GetXiaocongGatewayTask(taskID)
	if err != nil {
		return
	}
	if task.BillingRound != round {
		return
	}
	if task.Status == model.XiaocongGatewayStatusSuccess || task.Status == model.XiaocongGatewayStatusFailed {
		return
	}
	uncertainSubmit := gatewaySubmitStageUncertain(task)
	hasRemoteTask := strings.TrimSpace(task.RemoteTaskID) != ""

	cfg := ReadXiaocongGatewayConfig()
	workflowPtr := findGatewayWorkflow(cfg, task.ApiCode)
	if workflowPtr == nil || !workflowPtr.Enabled {
		reason := "工作流不存在或已停用：" + task.ApiCode
		if hasRemoteTask || uncertainSubmit {
			finalizeGatewaySubmissionPendingReview(taskID, round, nil, reason+"；任务可能已受理，已停止自动重发并保留预扣待人工核对")
		} else {
			failGatewayTaskAtRound(taskID, round, reason)
		}
		return
	}
	workflow := *workflowPtr
	input := map[string]any{}
	if strings.TrimSpace(task.InputData) != "" {
		if err := common.Unmarshal([]byte(task.InputData), &input); err != nil {
			if hasRemoteTask || uncertainSubmit {
				finalizeGatewaySubmissionPendingReview(taskID, round, nil, "任务输入数据损坏且提交/受理状态未确认，已转待人工核对")
			} else {
				failGatewayTaskAtRound(taskID, round, "任务输入数据损坏")
			}
			return
		}
	}
	candidates, err := buildGatewayCandidates(cfg, workflow, task.Xianlu)
	if err != nil {
		if hasRemoteTask || uncertainSubmit {
			finalizeGatewaySubmissionPendingReview(taskID, round, nil, "原线路候选解析失败（"+err.Error()+"），已受理任务只允许续查，已转待人工核对")
		} else {
			failGatewayTaskAtRound(taskID, round, err.Error())
		}
		return
	}
	logs := decodeGatewayAttemptLogs(task.AttemptsLog)
	tried := make(map[string]bool, len(logs))
	for _, entry := range logs {
		tried[entry.LineCode] = true
	}
	// 上次已明确未受理且轮次已落盘：允许跳过该线路继续尝试其它候选。
	if task.SubmitStage == model.XiaocongGatewaySubmitStageNotAccepted && strings.TrimSpace(task.LineCode) != "" {
		tried[task.LineCode] = true
	}

	// 提交阶段已落盘但未确认结果（例如 POST 期间断线/重启）：绝不再次发送 POST。
	if !hasRemoteTask && (task.SubmitStage == model.XiaocongGatewaySubmitStageSubmitting || task.SubmitStage == model.XiaocongGatewaySubmitStagePendingReview) {
		reason := strings.TrimSpace(task.Error)
		if reason == "" {
			reason = "上次提交阶段未确认（可能已到达上游），已停止自动重发并保留原预扣，待人工核对"
		}
		finalizeGatewaySubmissionPendingReview(taskID, round, map[string]any{
			"submit_stage": model.XiaocongGatewaySubmitStagePendingReview,
		}, reason)
		return
	}

	if !updateGatewayTaskProgress(taskID, round, map[string]any{
		"status": model.XiaocongGatewayStatusRunning,
	}) {
		return
	}

	// 已有远端任务号：只续查原线路，不切换线路、不重新提交。
	if hasRemoteTask || task.SubmitStage == model.XiaocongGatewaySubmitStageAccepted {
		remoteID := strings.TrimSpace(task.RemoteTaskID)
		if remoteID == "" {
			finalizeGatewaySubmissionPendingReview(taskID, round, nil, "任务已标记受理但缺少远端任务号，已停止自动重发，待人工核对")
			return
		}
		if strings.TrimSpace(task.LineCode) == "" {
			finalizeGatewaySubmissionPendingReview(taskID, round, nil, "任务已受理但缺少原线路编码（远端任务 ID："+remoteID+"），已转待人工核对")
			return
		}
		candidate, ok := findGatewayCandidate(candidates, task.LineCode)
		if !ok {
			finalizeGatewaySubmissionPendingReview(taskID, round, nil, "原线路已不可用或未绑定（line_code="+task.LineCode+"，远端任务 ID："+remoteID+"），已停止自动切换线路，待人工核对")
			return
		}
		resumeStartedAt := common.GetTimestamp()
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(normalizedGatewayPollSeconds(workflow)+60)*time.Second)
		outcome := pollGatewayTask(ctx, workflow, candidate, remoteID, taskID, round)
		cancel()
		if outcome.stale {
			return
		}
		var fields map[string]any
		fields, logs = persistGatewayAttempt(taskID, logs, candidate, outcome, resumeStartedAt)
		if outcome.outcome == XiaocongGatewayOutcomeSuccess {
			finalizeGatewayTaskSuccess(taskID, round, workflow, candidate, fields)
			return
		}
		if outcome.pendingReview || outcome.outcome == XiaocongGatewayOutcomeTimeout {
			if outcome.submitStage == "" {
				outcome.submitStage = model.XiaocongGatewaySubmitStagePendingReview
			}
			fields["submit_stage"] = outcome.submitStage
			reason := outcome.errMsg
			if strings.TrimSpace(reason) == "" {
				reason = gatewayAcceptedTimeoutMessage(candidate, outcome)
			}
			finalizeGatewaySubmissionPendingReview(taskID, round, fields, reason)
			return
		}
		// 远端任务明确返回失败：不再切换其它线路重发，只按已确认结果收尾。
		if !updateGatewayTaskProgress(taskID, round, fields) {
			return
		}
		failGatewayTaskAtRound(taskID, round, outcome.errMsg)
		return
	}

	for _, candidate := range candidates {
		if tried[candidate.Line.Code] {
			continue
		}
		if !updateGatewayTaskProgress(taskID, round, map[string]any{
			"line_code":          candidate.Line.Code,
			"attempts":           len(logs) + 1,
			"remote_task_id":     "",
			"upstream_request":   "",
			"upstream_response":  "",
			"error":              "",
			"status":             model.XiaocongGatewayStatusRunning,
			"submit_stage":       "",
			"submit_started_at":  0,
			"submit_finished_at": 0,
		}) {
			return
		}
		attemptStartedAt := common.GetTimestamp()
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(normalizedGatewayPollSeconds(workflow)+normalizeGatewayTimeout(candidate.Line.Provider.TimeoutSec)+120)*time.Second)
		outcome := runGatewayAttempt(ctx, workflow, candidate, input, taskID, round)
		cancel()
		if outcome.stale {
			return
		}
		var fields map[string]any
		fields, logs = persistGatewayAttempt(taskID, logs, candidate, outcome, attemptStartedAt)
		if outcome.outcome == XiaocongGatewayOutcomeSuccess {
			finalizeGatewayTaskSuccess(taskID, round, workflow, candidate, fields)
			return
		}
		if outcome.pendingReview {
			if outcome.submitStage == "" {
				outcome.submitStage = model.XiaocongGatewaySubmitStagePendingReview
			}
			fields["submit_stage"] = outcome.submitStage
			finalizeGatewaySubmissionPendingReview(taskID, round, fields, outcome.errMsg)
			return
		}
		if !updateGatewayTaskProgress(taskID, round, fields) {
			return
		}
		if strings.TrimSpace(outcome.remoteTaskID) != "" {
			failGatewayTaskAtRound(taskID, round, outcome.errMsg)
			return
		}
	}

	failGatewayTaskAtRound(taskID, round, buildGatewayFailureSummary(logs))
}

func gatewayAcceptedTimeoutMessage(candidate gatewayCandidate, outcome gatewayAttemptOutcome) string {
	remoteID := strings.TrimSpace(outcome.remoteTaskID)
	if remoteID == "" {
		remoteID = "未知"
	}
	return fmt.Sprintf("线路 %s 已受理任务（上游任务 ID：%s），轮询超时；已停止自动切换其他线路以避免重复创建任务，请先到上游核实任务状态", candidate.Line.Code, remoteID)
}

func normalizedGatewayPollSeconds(workflow XiaocongGatewayWorkflow) int {
	if workflow.Poll.MaxDurationSec <= 0 {
		return XiaocongGatewayDefaultPollMaxSec
	}
	return workflow.Poll.MaxDurationSec
}

func buildGatewayFailureSummary(logs []XiaocongGatewayAttemptLog) string {
	if len(logs) == 0 {
		return "没有可用的上游线路"
	}
	parts := make([]string, 0, len(logs))
	for _, entry := range logs {
		reason := entry.Error
		if reason == "" {
			reason = entry.Status
		}
		parts = append(parts, entry.LineCode+"："+reason)
	}
	return "所有候选线路均失败（" + strings.Join(parts, "；") + "）"
}

func updateGatewayTaskProgress(taskID string, round int, fields map[string]any) bool {
	if strings.TrimSpace(taskID) == "" || len(fields) == 0 {
		return true
	}
	ok, err := model.UpdateXiaocongGatewayTaskProgressForRound(taskID, round, fields)
	if err != nil {
		common.SysLog(common.LogText("update xiaocong gateway task progress failed: task=%s round=%d err=%s", taskID, round, err.Error()))
		return false
	}
	return ok
}

func classifyGatewayHttpSubmitFailure(status int) (string, bool) {
	switch status {
	case 400, 401, 402, 403, 404, 405, 413, 415, 422, 429:
		// 明确在受理前被拒绝：允许记录后切换候选线路重试，但仍属于同一计费轮次。
		return model.XiaocongGatewaySubmitStageNotAccepted, false
	default:
		// 408/409/425/5xx 等可能已被上游受理或仍在处理：禁止切线、禁止自动退款。
		return model.XiaocongGatewaySubmitStagePendingReview, true
	}
}

func runGatewayAttempt(ctx context.Context, workflow XiaocongGatewayWorkflow, candidate gatewayCandidate, input map[string]any, taskID string, round int) gatewayAttemptOutcome {
	request, err := BuildXiaocongGatewayTaskRequest(candidate.Line, candidate.Binding, input)
	if err != nil {
		// 请求体没构造出来，确定尚未发出付费 POST。
		return gatewayAttemptOutcome{
			outcome:     XiaocongGatewayOutcomeFailed,
			errMsg:      err.Error(),
			submitStage: model.XiaocongGatewaySubmitStageNotAccepted,
			acceptance:  XiaocongGatewayAcceptanceNotAccepted,
		}
	}
	outcome := gatewayAttemptOutcome{upstreamRequest: string(request.Body)}
	// 发出 POST 之前先按任务 + 计费轮次落盘 submitting：进程如果在此刻断线/重启，
	// 恢复时只能转待核对，禁止再次发送或切换线路。
	if !updateGatewayTaskProgress(taskID, round, map[string]any{
		"upstream_request":   outcome.upstreamRequest,
		"upstream_response":  "",
		"submit_stage":       model.XiaocongGatewaySubmitStageSubmitting,
		"submit_started_at":  common.GetTimestamp(),
		"submit_finished_at": 0,
	}) {
		return gatewayAttemptOutcome{stale: true}
	}
	httpStatus, raw, err := CallXiaocongGatewayUpstream(ctx, candidate.Line, request)
	if err != nil {
		// 连接中断、超时或响应读取失败：上游可能已受理，不能当作明确拒绝。
		outcome.outcome = gatewayAttemptOutcomeName(ctx)
		outcome.errMsg = "请求上游失败：" + err.Error()
		outcome.submitStage = model.XiaocongGatewaySubmitStagePendingReview
		outcome.acceptance = XiaocongGatewayAcceptancePendingReview
		outcome.pendingReview = true
		return outcome
	}
	outcome.upstreamResponse = string(raw)
	if !updateGatewayTaskProgress(taskID, round, map[string]any{"upstream_response": outcome.upstreamResponse}) {
		return gatewayAttemptOutcome{stale: true}
	}
	if httpStatus < 200 || httpStatus >= 300 {
		stage, pendingReview := classifyGatewayHttpSubmitFailure(httpStatus)
		outcome.outcome = XiaocongGatewayOutcomeFailed
		outcome.errMsg = fmt.Sprintf("上游返回 HTTP %d", httpStatus)
		if stage == model.XiaocongGatewaySubmitStageNotAccepted {
			outcome.submitStage = stage
			outcome.acceptance = XiaocongGatewayAcceptanceNotAccepted
		} else {
			outcome.errMsg = fmt.Sprintf("上游返回 HTTP %d（提交结果可能已受理，待核对）", httpStatus)
			outcome.submitStage = stage
			outcome.acceptance = XiaocongGatewayAcceptancePendingReview
			outcome.pendingReview = pendingReview
		}
		return outcome
	}
	parsed, err := DecodeXiaocongGatewayJSON(raw)
	if err != nil {
		outcome.outcome = XiaocongGatewayOutcomeFailed
		outcome.errMsg = "上游返回不是合法 JSON，提交结果待核对"
		outcome.submitStage = model.XiaocongGatewaySubmitStagePendingReview
		outcome.acceptance = XiaocongGatewayAcceptancePendingReview
		outcome.pendingReview = true
		return outcome
	}
	extracted := ExtractXiaocongGatewayFields(parsed, candidate.Binding.ResponseFields)
	status, failureMsg := resolveGatewaySubmissionOutcome(workflow, candidate.Binding, extracted)
	outcome.remoteTaskID = extracted.IDString
	if outcome.remoteTaskID != "" {
		if !updateGatewayTaskProgress(taskID, round, map[string]any{
			"remote_task_id":     outcome.remoteTaskID,
			"submit_stage":       model.XiaocongGatewaySubmitStageAccepted,
			"submit_finished_at": common.GetTimestamp(),
		}) {
			return gatewayAttemptOutcome{stale: true}
		}
		outcome.submitStage = model.XiaocongGatewaySubmitStageAccepted
		outcome.acceptance = XiaocongGatewayAcceptanceAccepted
	}
	switch status {
	case XiaocongGatewayOutcomeFailed:
		outcome.outcome = XiaocongGatewayOutcomeFailed
		if failureMsg != "" {
			outcome.errMsg = failureMsg
		} else {
			outcome.errMsg = gatewayUpstreamFailureMessage(extracted)
		}
		if outcome.remoteTaskID == "" {
			// 上游返回合法结构化失败且无任务号：视为明确未受理，可继续候选线路。
			outcome.submitStage = model.XiaocongGatewaySubmitStageNotAccepted
			outcome.acceptance = XiaocongGatewayAcceptanceNotAccepted
			outcome.pendingReview = false
		}
		return outcome
	case XiaocongGatewayOutcomeSuccess:
		jsonText, err := renderGatewaySuccessOutput(&workflow, extracted, candidate.Binding.ResponseFieldNames)
		if err != nil {
			outcome.outcome = XiaocongGatewayOutcomeFailed
			outcome.errMsg = err.Error() + "（上游已返回成功但结果渲染失败，待人工核对）"
			outcome.submitStage = model.XiaocongGatewaySubmitStagePendingReview
			outcome.acceptance = XiaocongGatewayAcceptancePendingReview
			outcome.pendingReview = true
			return outcome
		}
		outcome.outcome = XiaocongGatewayOutcomeSuccess
		outcome.resultJSON = jsonText
		outcome.submitStage = model.XiaocongGatewaySubmitStageAccepted
		outcome.acceptance = XiaocongGatewayAcceptanceAccepted
		return outcome
	}
	if extracted.IDString == "" {
		outcome.outcome = XiaocongGatewayOutcomeFailed
		outcome.errMsg = "上游未返回任务 ID，提交结果待核对"
		outcome.submitStage = model.XiaocongGatewaySubmitStagePendingReview
		outcome.acceptance = XiaocongGatewayAcceptancePendingReview
		outcome.pendingReview = true
		return outcome
	}
	pollOutcome := pollGatewayTask(ctx, workflow, candidate, extracted.IDString, taskID, round)
	if pollOutcome.stale {
		return gatewayAttemptOutcome{stale: true}
	}
	if pollOutcome.upstreamResponse != "" {
		outcome.upstreamResponse = pollOutcome.upstreamResponse
	}
	outcome.outcome = pollOutcome.outcome
	outcome.errMsg = pollOutcome.errMsg
	outcome.resultJSON = pollOutcome.resultJSON
	outcome.submitStage = pollOutcome.submitStage
	outcome.acceptance = pollOutcome.acceptance
	outcome.pendingReview = pollOutcome.pendingReview
	return outcome
}

func gatewayAttemptOutcomeName(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled) {
		return XiaocongGatewayOutcomeTimeout
	}
	return XiaocongGatewayOutcomeFailed
}

func gatewayWorkflowResponseMode(workflow XiaocongGatewayWorkflow) string {
	return normalizeGatewayResponseMode(workflow.ResponseMode)
}

// resolveGatewaySubmissionOutcome decides whether the initial upstream
// response is final, failed, or needs polling. Sync workflows never poll: a
// 2xx response is treated as final unless it reports a failure or an explicit
// pending status (which indicates the workflow was configured with the wrong
// mode).
func resolveGatewaySubmissionOutcome(workflow XiaocongGatewayWorkflow, binding XiaocongGatewayBinding, extracted XiaocongGatewayExtracted) (string, string) {
	status := ClassifyXiaocongGatewayOutcome(extracted.Code, extracted.Status, extracted.VideoURL, binding.StatusMap)
	if gatewayWorkflowResponseMode(workflow) != XiaocongGatewayResponseModeSync {
		return status, ""
	}
	if status == XiaocongGatewayOutcomeFailed {
		return XiaocongGatewayOutcomeFailed, gatewayUpstreamFailureMessage(extracted)
	}
	if status == XiaocongGatewayOutcomePending {
		statusText := strings.ToLower(strings.TrimSpace(gatewayValueToString(extracted.Status)))
		if statusText != "" && gatewayMatchStatus(statusText, binding.StatusMap.Pending) {
			return XiaocongGatewayOutcomeFailed, fmt.Sprintf("同步直出模式下上游仍返回等待状态（status=%s），请改用异步轮询模式", gatewayValueToString(extracted.Status))
		}
	}
	return XiaocongGatewayOutcomeSuccess, ""
}

func gatewayUpstreamFailureMessage(extracted XiaocongGatewayExtracted) string {
	codeText := strings.TrimSpace(gatewayValueToString(extracted.Code))
	statusText := strings.TrimSpace(gatewayValueToString(extracted.Status))
	if codeText != "" && statusText != "" {
		return fmt.Sprintf("上游返回失败（code=%s, status=%s）", codeText, statusText)
	}
	if statusText != "" {
		return "上游返回失败（status=" + statusText + "）"
	}
	if codeText != "" {
		return "上游返回失败（code=" + codeText + "）"
	}
	return "上游返回失败"
}

func pollGatewayTask(ctx context.Context, workflow XiaocongGatewayWorkflow, candidate gatewayCandidate, remoteID string, taskID string, round int) gatewayAttemptOutcome {
	result := gatewayAttemptOutcome{
		remoteTaskID: remoteID,
		submitStage:  model.XiaocongGatewaySubmitStageAccepted,
		acceptance:   XiaocongGatewayAcceptanceAccepted,
	}
	pollRequest, err := BuildXiaocongGatewayPollRequest(candidate.Line, remoteID)
	if err != nil {
		result.outcome = XiaocongGatewayOutcomeFailed
		result.errMsg = err.Error() + "（原线路轮询配置不可用，任务已受理但无法续查，待人工核对）"
		result.submitStage = model.XiaocongGatewaySubmitStagePendingReview
		result.acceptance = XiaocongGatewayAcceptancePendingReview
		result.pendingReview = true
		return result
	}
	intervalSec := workflow.Poll.IntervalSec
	if intervalSec <= 0 {
		intervalSec = XiaocongGatewayDefaultPollIntervalSec
	}
	interval := time.Duration(intervalSec) * time.Second
	deadline := time.Now().Add(time.Duration(normalizedGatewayPollSeconds(workflow)) * time.Second)
	lastErr := ""
	for {
		wait := time.Until(deadline)
		if wait <= 0 {
			break
		}
		if wait > interval {
			wait = interval
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			result.outcome = XiaocongGatewayOutcomeTimeout
			result.errMsg = "轮询超时"
			result.submitStage = model.XiaocongGatewaySubmitStagePendingReview
			result.acceptance = XiaocongGatewayAcceptancePendingReview
			result.pendingReview = true
			return result
		case <-timer.C:
		}
		if time.Now().After(deadline) {
			break
		}
		httpStatus, raw, err := CallXiaocongGatewayUpstream(ctx, candidate.Line, pollRequest)
		if err != nil {
			lastErr = "轮询请求失败：" + err.Error()
			continue
		}
		if httpStatus < 200 || httpStatus >= 300 {
			lastErr = fmt.Sprintf("轮询返回 HTTP %d", httpStatus)
			continue
		}
		result.upstreamResponse = string(raw)
		if !updateGatewayTaskProgress(taskID, round, map[string]any{"upstream_response": result.upstreamResponse}) {
			return gatewayAttemptOutcome{stale: true}
		}
		parsed, err := DecodeXiaocongGatewayJSON(raw)
		if err != nil {
			lastErr = "轮询返回不是合法 JSON"
			continue
		}
		extracted := ExtractXiaocongGatewayFields(parsed, candidate.Binding.ResponseFields)
		status := ClassifyXiaocongGatewayOutcome(extracted.Code, extracted.Status, extracted.VideoURL, candidate.Binding.StatusMap)
		switch status {
		case XiaocongGatewayOutcomeSuccess:
			jsonText, err := renderGatewaySuccessOutput(&workflow, extracted, candidate.Binding.ResponseFieldNames)
			if err != nil {
				result.outcome = XiaocongGatewayOutcomeFailed
				result.errMsg = err.Error() + "（上游任务已成功但结果渲染失败，待人工核对）"
				result.submitStage = model.XiaocongGatewaySubmitStagePendingReview
				result.acceptance = XiaocongGatewayAcceptancePendingReview
				result.pendingReview = true
				return result
			}
			result.outcome = XiaocongGatewayOutcomeSuccess
			result.resultJSON = jsonText
			result.submitStage = model.XiaocongGatewaySubmitStageAccepted
			result.acceptance = XiaocongGatewayAcceptanceAccepted
			result.pendingReview = false
			return result
		case XiaocongGatewayOutcomeFailed:
			result.outcome = XiaocongGatewayOutcomeFailed
			result.errMsg = gatewayUpstreamFailureMessage(extracted)
			result.submitStage = model.XiaocongGatewaySubmitStageAccepted
			result.acceptance = XiaocongGatewayAcceptanceAccepted
			result.pendingReview = false
			return result
		}
		lastErr = ""
	}
	result.outcome = XiaocongGatewayOutcomeTimeout
	result.errMsg = "轮询超时"
	if lastErr != "" {
		result.errMsg += "：" + lastErr
	}
	result.submitStage = model.XiaocongGatewaySubmitStagePendingReview
	result.acceptance = XiaocongGatewayAcceptancePendingReview
	result.pendingReview = true
	return result
}

func renderGatewaySuccessOutput(workflow *XiaocongGatewayWorkflow, extracted XiaocongGatewayExtracted, customNames XiaocongGatewayResponseFieldNames) (string, error) {
	names := resolveGatewayResponseFieldNames(customNames)
	ctx := BuildXiaocongGatewayOutputContextWithNames(extracted, names, XiaocongGatewayOutcomeSuccess)
	var rendered any
	if workflow == nil || len(workflow.OutputTemplate) == 0 {
		rendered = map[string]any{
			names.Code:     extracted.Code,
			names.ID:       extracted.ID,
			names.Status:   XiaocongGatewayOutcomeSuccess,
			names.VideoURL: extracted.VideoURL,
			names.YsData:   extracted.YsData,
		}
	} else {
		rendered = RenderXiaocongGatewayOutput(workflow.OutputTemplate, ctx)
	}
	data, err := common.Marshal(rendered)
	if err != nil {
		return "", fmt.Errorf("渲染返回结构失败：%w", err)
	}
	return string(data), nil
}

// XiaocongGatewayTestRunRequest is the admin console dry-run payload.
type XiaocongGatewayTestRunRequest struct {
	ApiCode string         `json:"apiCode"`
	Xianlu  string         `json:"xianlu"`
	Input   map[string]any `json:"input"`
	Send    bool           `json:"send"`
}

type XiaocongGatewayTestRunCandidate struct {
	LineCode string `json:"lineCode"`
	Name     string `json:"name"`
	GroupID  string `json:"groupId"`
	Weight   int    `json:"weight"`
}

type XiaocongGatewayTestRunResult struct {
	Candidates         []XiaocongGatewayTestRunCandidate `json:"candidates"`
	ResponseMode       string                            `json:"responseMode,omitempty"`
	RequestMethod      string                            `json:"requestMethod,omitempty"`
	RequestURL         string                            `json:"requestUrl,omitempty"`
	RequestHeaders     map[string]string                 `json:"requestHeaders,omitempty"`
	RequestBody        string                            `json:"requestBody,omitempty"`
	UpstreamHTTPStatus int                               `json:"upstreamHttpStatus,omitempty"`
	UpstreamResponse   string                            `json:"upstreamResponse,omitempty"`
	Extracted          map[string]any                    `json:"extracted,omitempty"`
	Outcome            string                            `json:"outcome,omitempty"`
	Output             any                               `json:"output,omitempty"`
	Error              string                            `json:"error,omitempty"`
}

// TestRunXiaocongGateway previews the candidate chain and rendered request,
// and optionally sends one real submission request to the first line.
func TestRunXiaocongGateway(req XiaocongGatewayTestRunRequest) (*XiaocongGatewayTestRunResult, error) {
	cfg := ReadXiaocongGatewayConfig()
	workflow := findGatewayWorkflow(cfg, req.ApiCode)
	if workflow == nil {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeWorkflowNotFound, Msg: "工作流不存在：" + req.ApiCode}
	}
	candidates, err := buildGatewayCandidates(cfg, *workflow, req.Xianlu)
	if err != nil {
		return nil, err
	}
	result := &XiaocongGatewayTestRunResult{Candidates: make([]XiaocongGatewayTestRunCandidate, 0, len(candidates))}
	for _, candidate := range candidates {
		result.Candidates = append(result.Candidates, XiaocongGatewayTestRunCandidate{
			LineCode: candidate.Line.Code,
			Name:     candidate.Line.Name,
			GroupID:  candidate.Line.GroupID,
			Weight:   candidate.Line.Weight,
		})
	}
	input := req.Input
	if input == nil {
		input = map[string]any{}
	}
	applyGatewayInputDefaults(workflow.InputSchema, input)
	first := candidates[0]
	request, err := BuildXiaocongGatewayTaskRequest(first.Line, first.Binding, input)
	if err != nil {
		return nil, &XiaocongGatewayError{Code: XiaocongGatewayErrCodeInvalidParams, Msg: err.Error()}
	}
	result.RequestMethod = request.Method
	result.RequestURL = request.URL
	result.RequestHeaders = MaskXiaocongGatewayRequestHeaders(request.Headers)
	result.RequestBody = string(request.Body)
	if !req.Send {
		return result, nil
	}
	timeout := time.Duration(normalizeGatewayTimeout(first.Line.Provider.TimeoutSec)+5) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	httpStatus, raw, err := CallXiaocongGatewayUpstream(ctx, first.Line, request)
	if err != nil {
		result.Error = "请求上游失败：" + err.Error()
		return result, nil
	}
	result.UpstreamHTTPStatus = httpStatus
	result.UpstreamResponse = string(raw)
	if httpStatus < 200 || httpStatus >= 300 {
		result.Error = fmt.Sprintf("上游返回 HTTP %d", httpStatus)
		return result, nil
	}
	parsed, err := DecodeXiaocongGatewayJSON(raw)
	if err != nil {
		result.Error = "上游返回不是合法 JSON"
		return result, nil
	}
	extracted := ExtractXiaocongGatewayFields(parsed, first.Binding.ResponseFields)
	outcome, failureMsg := resolveGatewaySubmissionOutcome(*workflow, first.Binding, extracted)
	result.ResponseMode = gatewayWorkflowResponseMode(*workflow)
	result.Outcome = outcome
	names := resolveGatewayResponseFieldNames(first.Binding.ResponseFieldNames)
	result.Extracted = map[string]any{
		names.Code:     extracted.Code,
		names.ID:       extracted.ID,
		names.Status:   extracted.Status,
		names.VideoURL: extracted.VideoURL,
		names.YsData:   extracted.YsData,
	}
	if outcome == XiaocongGatewayOutcomeFailed && failureMsg != "" {
		result.Error = failureMsg
		return result, nil
	}
	if outcome == XiaocongGatewayOutcomeSuccess {
		output, err := renderGatewaySuccessOutput(workflow, extracted, first.Binding.ResponseFieldNames)
		if err != nil {
			result.Error = err.Error()
			return result, nil
		}
		var decoded any
		if err := common.Unmarshal([]byte(output), &decoded); err == nil {
			result.Output = decoded
		} else {
			result.Output = output
		}
	}
	return result, nil
}

// StartXiaocongGatewayRunner resumes unfinished tasks after a restart, recovers
// billing states left by crashes and retries pending billing-log outbox events.
func StartXiaocongGatewayRunner() {
	gatewayRunnerOnce.Do(func() {
		go func() {
			resumeXiaocongGatewayTasks()
			RunXiaocongBillingRecovery()
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				before := common.GetTimestamp() - int64(xiaocongGatewayTaskRetentionDay)*24*3600
				_, _ = model.DeleteFinishedXiaocongGatewayTasksBefore(before)
				resumeXiaocongGatewayTasks()
				RunXiaocongBillingRecovery()
			}
		}()
	})
}

func resumeXiaocongGatewayTasks() {
	tasks, err := model.ListUnfinishedXiaocongGatewayTasks()
	if err != nil {
		common.SysError(common.LogText("failed to list unfinished xiaocong gateway tasks: %s", err.Error()))
		return
	}
	for _, task := range tasks {
		launchGatewayTaskAtRound(task.ID, task.BillingRound, true)
	}
}

// RunXiaocongBillingRecovery 续办可自动恢复的账务状态并补写待处理日志事件：
//   - 长停在 processing 的操作标识 -> 待核对（不自动重提、不自动扣费）
//   - 已收到结果待结算（success + precharged，旧数据或异常中断）-> 只按本地结果结算，不再调用上游生成
//   - 上游结果待查（pending/running）由 resumeXiaocongGatewayTasks 只轮询/续办
//   - 失败待退款（failed + precharged）-> 只退预扣
//   - 待投递日志事件 -> 补写独立日志库（重复投递只补日志，不重复入账）
func RunXiaocongBillingRecovery() map[string]any {
	summary := map[string]any{}
	if marked, err := model.ReconcileStaleXiaocongBillingOperations(0); err != nil {
		common.SysLog(common.LogText("reconcile stale xiaocong billing operations failed: %s", err.Error()))
		summary["stale_operations_error"] = err.Error()
	} else {
		summary["stale_operations_marked"] = marked
	}

	settled := 0
	if tasks, err := model.ListXiaocongGatewayTasksByStatusBilling(model.XiaocongGatewayStatusSuccess, model.XiaocongGatewayBillingStatusPrecharged, 200); err != nil {
		common.SysLog(common.LogText("list xiaocong gateway settle-pending tasks failed: %s", err.Error()))
		summary["gateway_settle_error"] = err.Error()
	} else {
		cfg := ReadXiaocongGatewayConfig()
		for _, task := range tasks {
			workflow := findGatewayWorkflow(cfg, task.ApiCode)
			if workflow == nil {
				_ = model.MarkXiaocongGatewayTaskPendingReview(task.ID, "工作流不存在，已收到结果但无法自动结算，待人工核对")
				continue
			}
			candidates, err := buildGatewayCandidates(cfg, *workflow, task.Xianlu)
			if err != nil {
				_ = model.MarkXiaocongGatewayTaskPendingReview(task.ID, "候选线路解析失败，已收到结果但无法自动结算，待人工核对："+err.Error())
				continue
			}
			candidate, ok := findGatewayCandidate(candidates, task.LineCode)
			if !ok {
				_ = model.MarkXiaocongGatewayTaskPendingReview(task.ID, "成功线路配置不存在（line_code="+task.LineCode+"），已收到结果但无法自动结算，待人工核对")
				continue
			}
			actual := gatewayEffectivePriceQuota(*workflow, candidate.Binding)
			done, err := model.RecoverXiaocongGatewaySuccessSettlement(task.ID, actual)
			if err != nil {
				common.SysLog(common.LogText("recover xiaocong gateway success settlement failed: task=%s err=%s", task.ID, err.Error()))
				continue
			}
			if done {
				settled++
			}
		}
	}
	summary["gateway_success_settled"] = settled

	refunded := 0
	if tasks, err := model.ListXiaocongGatewayTasksByStatusBilling(model.XiaocongGatewayStatusFailed, model.XiaocongGatewayBillingStatusPrecharged, 200); err != nil {
		common.SysLog(common.LogText("list xiaocong gateway refund-pending tasks failed: %s", err.Error()))
		summary["gateway_refund_error"] = err.Error()
	} else {
		for _, task := range tasks {
			done, err := model.RecoverXiaocongGatewayFailureRefund(task.ID)
			if err != nil {
				common.SysLog(common.LogText("recover xiaocong gateway failure refund failed: task=%s err=%s", task.ID, err.Error()))
				continue
			}
			if done {
				refunded++
			}
		}
	}
	summary["gateway_failure_refunded"] = refunded

	if delivered, pending, err := model.DeliverPendingXiaocongBillingOutbox(200); err != nil {
		common.SysLog(common.LogText("deliver pending xiaocong billing outbox failed: %s", err.Error()))
		summary["outbox_error"] = err.Error()
	} else {
		summary["outbox_delivered"] = delivered
		summary["outbox_pending"] = pending
	}
	return summary
}
