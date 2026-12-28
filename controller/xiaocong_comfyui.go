package controller

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AutoDL.Art ComfyUI 工作流网关：把「配音(IndexTTS2)」和「通用 ComfyUI 工作流」
// 包成小葱 API 的自定义接口，用普通 sk- 令牌鉴权。
//
// 配置来源（优先级从高到低）：
//  1. 环境变量 XCY_COMFY_BASE_URL / XCY_COMFY_TOKEN
//  2. 后台选项 xiaocong.comfy_base_url / xiaocong.comfy_token
//
// base 默认 https://www.autodl.art/api
const (
	xiaocongComfyDefaultBase     = "https://www.autodl.art/api"
	xiaocongComfyDefaultWorkflow = "indextts2-v1"
	xiaocongComfyPollInterval    = 5 * time.Second
	xiaocongComfyMaxWait         = 900 * time.Second
)

func xiaocongOption(key string) string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap[key])
}

func xiaocongComfySetting(envKey, optionKey, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v
	}
	if v := xiaocongOption(optionKey); v != "" {
		return v
	}
	return fallback
}

func xiaocongComfyConfig() (base string, token string, err error) {
	base = strings.TrimRight(xiaocongComfySetting("XCY_COMFY_BASE_URL", "xiaocong.comfy_base_url", xiaocongComfyDefaultBase), "/")
	token = xiaocongComfySetting("XCY_COMFY_TOKEN", "xiaocong.comfy_token", "")
	if base == "" {
		return "", "", fmt.Errorf("ComfyUI 网关地址没配置（xiaocong.comfy_base_url）")
	}
	if token == "" {
		return "", "", fmt.Errorf("ComfyUI 令牌没配置（xiaocong.comfy_token），请在后台系统设置里填 ComfyUI 分组的令牌")
	}
	return base, token, nil
}

var xiaocongComfyClient = &http.Client{Timeout: 300 * time.Second}

func xiaocongComfyCall(method, url, token string, body any) (map[string]any, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := xiaocongComfyClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("ComfyUI 返回的不是 JSON（HTTP %d）: %s", resp.StatusCode, truncateForError(raw))
	}
	return data, resp.StatusCode, nil
}

func truncateForError(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 200 {
		return text[:200]
	}
	return text
}

func xiaocongComfyStringField(value any) string {
	if value == nil {
		return ""
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "<nil>" || strings.EqualFold(text, "null") {
		return ""
	}
	return text
}

// xiaocongComfyErrorMessage 统一从上游响应里提取可读错误。
// AutoDL.Art 的错误格式是 {"error":{"message":"Insufficient account balance",...}}，
// 旧实现只看 msg/code，缺失时会用 fmt.Sprint(nil) 生成 "<nil>"。
func xiaocongComfyErrorMessage(data map[string]any, status int) string {
	if data != nil {
		if errObj, ok := data["error"].(map[string]any); ok {
			if msg := xiaocongComfyStringField(errObj["message"]); msg != "" {
				return msg
			}
			if msg := xiaocongComfyStringField(errObj["msg"]); msg != "" {
				return msg
			}
		}
		for _, key := range []string{"msg", "message", "detail", "error"} {
			if msg := xiaocongComfyStringField(data[key]); msg != "" {
				return msg
			}
		}
	}
	if status >= 400 {
		return fmt.Sprintf("HTTP %d", status)
	}
	return ""
}

func xiaocongComfyUpstreamError(action string, status int, message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		message = fmt.Sprintf("HTTP %d", status)
	}
	lower := strings.ToLower(message)
	if status == http.StatusPaymentRequired || status == http.StatusForbidden || status == http.StatusUnauthorized ||
		strings.Contains(lower, "insufficient") || strings.Contains(lower, "balance") || strings.Contains(lower, "quota") || strings.Contains(lower, "余额") {
		return fmt.Sprintf("AutoDL.Art 上游不可用（%s HTTP %d：%s），请充值或在 xiaocongapi 后台「上游服务开关」关闭后改用 NiwaAI", action, status, message)
	}
	return fmt.Sprintf("AutoDL.Art %s失败（HTTP %d：%s）", action, status, message)
}

const (
	xiaocongAcceptanceNotAccepted   = "not_accepted"
	xiaocongAcceptancePendingReview = "pending_review"
	xiaocongAcceptanceProcessing    = "processing"
	xiaocongAcceptanceExistingTask  = "existing_task"
	xiaocongAcceptanceConflict      = "conflict"

	xiaocongSubmitErrNotAccepted     = "XIAOCONG_SUBMIT_NOT_ACCEPTED"
	xiaocongSubmitErrPendingReview   = "XIAOCONG_SUBMIT_PENDING_REVIEW"
	xiaocongOperationErrConflict     = "XIAOCONG_OPERATION_CONFLICT"
	xiaocongOperationErrProcessing   = "XIAOCONG_OPERATION_PROCESSING"
	xiaocongOperationErrPending      = "XIAOCONG_OPERATION_PENDING_REVIEW"
	xiaocongOperationErrExistingTask = "XIAOCONG_OPERATION_EXISTING_TASK"
	xiaocongOperationErrRegisterFail = "XIAOCONG_OPERATION_REGISTER_FAILED"
	xiaocongOperationErrStateUnknown = "XIAOCONG_OPERATION_STATE_UNKNOWN"
)

// xiaocongSubmitAcceptanceFields 返回 B/客户端可机器判定的受理字段；
// 保留旧的 success/message 字段不变，仅追加字段以兼容老客户端。
func xiaocongSubmitAcceptanceFields(acceptance, errorCode string, retryable bool) gin.H {
	fields := gin.H{
		"acceptance":        acceptance,
		"acceptance_status": acceptance,
		"acceptance_state":  acceptance,
		"error_code":        errorCode,
		"code":              errorCode,
		"retryable":         retryable,
		"not_accepted":      acceptance == xiaocongAcceptanceNotAccepted,
		"pending_review":    acceptance == xiaocongAcceptancePendingReview,
		"processing":        acceptance == xiaocongAcceptanceProcessing,
		"already_submitted": acceptance == xiaocongAcceptanceExistingTask,
		"conflict":          acceptance == xiaocongAcceptanceConflict,
	}
	if acceptance == xiaocongAcceptancePendingReview {
		fields["may_have_accepted"] = true
	}
	return fields
}

func xiaocongComfyHttpFailureAcceptance(status int) (string, bool) {
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden,
		http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusRequestEntityTooLarge,
		http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		return xiaocongAcceptanceNotAccepted, false
	case http.StatusTooManyRequests:
		return xiaocongAcceptanceNotAccepted, true
	default:
		// 408 / 409 / 425 / 5xx 及未知状态：上游可能已受理，不能当作明确拒绝。
		return xiaocongAcceptancePendingReview, false
	}
}

// xiaocongComfyNormalizeCode 统一业务码格式，用于显式成功/显式拒绝白名单判断。
func xiaocongComfyNormalizeCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	return strings.NewReplacer("_", "", "-", "", " ", "", ".", "").Replace(code)
}

// xiaocongComfySuccessCode：只有明确成功业务码才允许按“已受理”继续；未知/缺失业务码保守进入待核对。
func xiaocongComfySuccessCode(code string) bool {
	code = strings.TrimSpace(code)
	return strings.EqualFold(code, "Success")
}

// xiaocongComfyExplicitRejectCode：仅明确表示请求被拒绝/参数错误的业务码才可归为 not_accepted，
// 允许客户端按规则重试或转分段；未知业务码一律 pending_review。
func xiaocongComfyExplicitRejectCode(code string) (explicit bool, retryable bool) {
	normalized := xiaocongComfyNormalizeCode(code)
	switch normalized {
	case "429", "ratelimited", "toomanyrequests":
		return true, true
	case "400", "401", "402", "403", "404", "405", "413", "415", "422",
		"badrequest", "invalidrequest", "invalidparameter", "invalidparameters", "invalidparam",
		"paramerror", "validationerror", "unauthorized", "forbidden", "notfound",
		"workflownotfound", "tasknotfound", "invalidworkflow", "invalidworkflowparams",
		"paymentrequired", "insufficientbalance", "balanceinsufficient", "insufficientquota", "quotaexceeded",
		"invalidtext", "texttoolong", "unsupportedmediatype", "rejected":
		return true, false
	default:
		// 408（超时/请求处理中）及 409/425/5xx 业务码与未知业务码无法确认是否已受理，统一待核对。
		return false, false
	}
}

// xiaocongComfySubmit 返回 (data, taskID, acceptance, retryable, err)。
// acceptance=not_accepted 表示明确未受理（仅此时可用同一 operation_id 重试/切引擎）；
// pending_review 表示网络中断、响应损坏、5xx 或上游未返回 task_id，任务可能已受理，必须核对。
func xiaocongComfySubmit(workflow string, payload any) (map[string]any, string, string, bool, error) {
	if !xiaocongComfyServiceEnabled() {
		return nil, "", xiaocongAcceptanceNotAccepted, false, fmt.Errorf("AutoDL.Art 的 ComfyUI / IndexTTS2 服务已在 xiaocongapi 后台「上游服务开关」关闭，请改用 NiwaAI 或重新开启开关")
	}
	base, token, err := xiaocongComfyConfig()
	if err != nil {
		return nil, "", xiaocongAcceptanceNotAccepted, false, err
	}
	workflow = strings.TrimSpace(workflow)
	if workflow == "" {
		workflow = xiaocongComfyDefaultWorkflow
	}
	url := fmt.Sprintf("%s/v1/comfyui/comfyui_workflow/%s", base, workflow)
	data, status, err := xiaocongComfyCall("POST", url, token, payload)
	if err != nil {
		acceptance, retryable := xiaocongComfyHttpFailureAcceptance(status)
		msg := xiaocongComfyUpstreamError("提交任务", status, err.Error())
		if acceptance != xiaocongAcceptanceNotAccepted {
			msg += "（提交结果可能已受理，待核对）"
		}
		xiaocongComfyRecordLastError(msg, status)
		return nil, "", acceptance, retryable, fmt.Errorf("%s", msg)
	}
	taskID := ""
	if d, ok := data["data"].(map[string]any); ok {
		taskID = xiaocongComfyStringField(d["task_id"])
	}
	code := xiaocongComfyStringField(data["code"])
	if status >= 400 {
		acceptance, retryable := xiaocongComfyHttpFailureAcceptance(status)
		msg := xiaocongComfyUpstreamError("提交任务", status, xiaocongComfyErrorMessage(data, status))
		if acceptance != xiaocongAcceptanceNotAccepted {
			msg += "（提交结果可能已受理，待核对）"
		}
		xiaocongComfyRecordLastError(msg, status)
		return nil, taskID, acceptance, retryable, fmt.Errorf("%s", msg)
	}
	if code == "" {
		// 缺失业务码：即使带了 task_id 也不能按正常成功放行；保守返回 pending_review（附带 task_id 供只续查，不重提）。
		msg := "AutoDL.Art 提交任务响应缺失业务码，无法确认是否受理（提交结果待核对：请勿重复提交）"
		if taskID != "" {
			msg = fmt.Sprintf("AutoDL.Art 提交任务响应缺失业务码，无法确认是否受理（task_id=%s，提交结果待核对：请只续查，勿重复提交）", taskID)
		}
		xiaocongComfyRecordLastError(msg, status)
		return nil, taskID, xiaocongAcceptancePendingReview, false, fmt.Errorf("%s", msg)
	}
	if !xiaocongComfySuccessCode(code) {
		explicitReject, retryable := xiaocongComfyExplicitRejectCode(code)
		if explicitReject {
			// HTTP 200 且命中明确拒绝业务码白名单：上游明确拒绝本次提交。
			reason := xiaocongComfyErrorMessage(data, status)
			if strings.TrimSpace(reason) == "" {
				reason = "业务码 " + code
			} else {
				reason = fmt.Sprintf("%s（业务码 %s）", reason, code)
			}
			msg := xiaocongComfyUpstreamError("提交任务", status, reason)
			xiaocongComfyRecordLastError(msg, status)
			return nil, "", xiaocongAcceptanceNotAccepted, retryable, fmt.Errorf("%s", msg)
		}
		// 未知业务码：无法确定上游是否已受理，统一进入待核对；不自动重试、不转分段/换引擎。
		reason := xiaocongComfyErrorMessage(data, status)
		if strings.TrimSpace(reason) == "" {
			reason = "未知业务码 " + code
		}
		msg := fmt.Sprintf("AutoDL.Art 提交任务返回未知业务码（%s：%s），无法确认是否受理（提交结果待核对：请勿重复提交）", code, reason)
		if taskID != "" {
			msg += fmt.Sprintf("；上游 task_id=%s", taskID)
		}
		xiaocongComfyRecordLastError(msg, status)
		return nil, taskID, xiaocongAcceptancePendingReview, false, fmt.Errorf("%s", msg)
	}
	if taskID == "" {
		msg := xiaocongComfyUpstreamError("提交任务", status, "上游没有返回 task_id") + "（提交结果待核对：请勿重复提交）"
		xiaocongComfyRecordLastError(msg, status)
		return nil, "", xiaocongAcceptancePendingReview, false, fmt.Errorf("%s", msg)
	}
	xiaocongComfyClearLastError()
	return data, taskID, "accepted", false, nil
}

func xiaocongComfyResult(taskID string) (map[string]any, string, error) {
	base, token, err := xiaocongComfyConfig()
	if err != nil {
		return nil, "", err
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, "", fmt.Errorf("task_id 不能为空")
	}
	url := fmt.Sprintf("%s/v1/comfyui/comfyui_workflow/result/%s", base, taskID)
	data, status, err := xiaocongComfyCall("GET", url, token, nil)
	if err != nil {
		msg := xiaocongComfyUpstreamError("查询任务", status, err.Error())
		xiaocongComfyRecordLastError(msg, status)
		return nil, "", fmt.Errorf("%s", msg)
	}
	code := xiaocongComfyStringField(data["code"])
	if status >= 400 || !xiaocongComfySuccessCode(code) {
		reason := xiaocongComfyErrorMessage(data, status)
		if strings.TrimSpace(code) == "" {
			reason = "响应缺失业务码，无法确认任务状态"
		} else if !strings.EqualFold(strings.TrimSpace(code), "Success") {
			reason = fmt.Sprintf("未知业务码（%s：%s）", code, reason)
		}
		msg := xiaocongComfyUpstreamError("查询任务", status, reason)
		xiaocongComfyRecordLastError(msg, status)
		return nil, "", fmt.Errorf("%s", msg)
	}
	result, _ := data["data"].(map[string]any)
	state := strings.ToUpper(xiaocongComfyStringField(result["status"]))
	return data, state, nil
}

// 从结果 JSON 里猜一个成品地址（音频/视频/图片）。
func xiaocongComfyOutputURL(node any) string {
	switch value := node.(type) {
	case map[string]any:
		for _, key := range []string{"url", "output_url", "audio_url", "video_url", "file_url", "result_url"} {
			if text, ok := value[key].(string); ok && strings.HasPrefix(text, "http") {
				return text
			}
		}
		for _, child := range value {
			if found := xiaocongComfyOutputURL(child); found != "" {
				return found
			}
		}
	case []any:
		for _, child := range value {
			if found := xiaocongComfyOutputURL(child); found != "" {
				return found
			}
		}
	case string:
		if strings.HasPrefix(value, "http") && (strings.Contains(value, ".wav") || strings.Contains(value, ".mp3") || strings.Contains(value, ".mp4") || strings.Contains(value, ".png") || strings.Contains(value, ".jpg")) {
			return value
		}
	}
	return ""
}

func xiaocongComfyWait(taskID string, timeout time.Duration) (map[string]any, string, string, error) {
	if timeout <= 0 {
		timeout = 300 * time.Second
	}
	if timeout > xiaocongComfyMaxWait {
		timeout = xiaocongComfyMaxWait
	}
	deadline := time.Now().Add(timeout)
	for {
		data, state, err := xiaocongComfyResult(taskID)
		if err != nil {
			return nil, "", "", err
		}
		if state == "SUCCESS" || state == "FAILED" || state == "ERROR" || state == "CANCELED" {
			result, _ := data["data"].(map[string]any)
			return data, state, xiaocongComfyOutputURL(result), nil
		}
		if time.Now().After(deadline) {
			return data, state, "", fmt.Errorf("等任务超时（%s），task_id=%s 仍在 %s", timeout, taskID, state)
		}
		time.Sleep(xiaocongComfyPollInterval)
	}
}

func xiaocongComfyRespond(c *gin.Context, data map[string]any, taskID, state, output string, billing map[string]any) {
	payload := gin.H{
		"success":           true,
		"acceptance_status": "accepted",
		"task_id":           taskID,
		"status":            state,
		"output":            output,
		"result":            data,
	}
	if billing != nil {
		payload["billing"] = billing
	}
	c.JSON(http.StatusOK, payload)
}

// ---------- 可选操作标识（operation_id）防重复提交 ----------

func xiaocongBillingRequestHash(value any) string {
	raw, err := common.Marshal(value)
	if err != nil {
		raw = []byte(fmt.Sprint(value))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func xiaocongRespondExistingComfyOperation(c *gin.Context, op *model.XiaocongBillingOperation) {
	taskID := strings.TrimSpace(op.TaskID)
	if taskID == "" {
		c.JSON(http.StatusOK, gin.H{
			"success":           true,
			"task_id":           "",
			"status":            "PROCESSING",
			"output":            "",
			"result":            nil,
			"already_submitted": true,
			"acceptance_status": xiaocongAcceptanceExistingTask,
			"operation_state":   op.State,
		})
		return
	}
	data, state, err := xiaocongComfyResult(taskID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success":           true,
			"task_id":           taskID,
			"status":            "PROCESSING",
			"output":            "",
			"result":            nil,
			"already_submitted": true,
			"acceptance_status": xiaocongAcceptanceExistingTask,
			"operation_state":   op.State,
		})
		return
	}
	result, _ := data["data"].(map[string]any)
	output := xiaocongComfyOutputURL(result)
	var billing map[string]any
	if state == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "", "", output)
	}
	payload := gin.H{
		"success":           true,
		"task_id":           taskID,
		"status":            state,
		"output":            output,
		"result":            data,
		"already_submitted": true,
		"acceptance_status": xiaocongAcceptanceExistingTask,
		"operation_state":   op.State,
	}
	if billing != nil {
		payload["billing"] = billing
	}
	c.JSON(http.StatusOK, payload)
}

// xiaocongPrepareComfyOperation 先登记再请求上游；重复/冲突/待核对时直接响应并返回 proceed=false。
func xiaocongPrepareComfyOperation(c *gin.Context, operationKey, operationID, requestHash string) (*model.XiaocongBillingOperation, bool) {
	operationID = strings.TrimSpace(operationID)
	if operationID == "" {
		return nil, true
	}
	userID := c.GetInt("id")
	op, created, conflict, err := model.RegisterXiaocongBillingOperation(userID, operationKey, operationID, requestHash)
	if err != nil {
		common.ApiErrorMsg(c, "登记操作标识失败："+err.Error(),
			xiaocongSubmitAcceptanceFields(xiaocongAcceptanceNotAccepted, xiaocongOperationErrRegisterFail, false))
		return nil, false
	}
	if conflict {
		common.ApiErrorMsg(c, "operation_id 冲突：相同标识已用于不同参数的请求，请使用新的 operation_id 重新提交",
			xiaocongSubmitAcceptanceFields(xiaocongAcceptanceConflict, xiaocongOperationErrConflict, false))
		return nil, false
	}
	if created {
		return op, true
	}
	switch op.State {
	case model.XiaocongBillingOperationStateSubmitted:
		xiaocongRespondExistingComfyOperation(c, op)
	case model.XiaocongBillingOperationStatePendingReview:
		fields := xiaocongSubmitAcceptanceFields(xiaocongAcceptancePendingReview, xiaocongOperationErrPending, false)
		if strings.TrimSpace(op.TaskID) != "" {
			fields["task_id"] = op.TaskID
		}
		common.ApiErrorMsg(c, "相同操作标识的上一次提交结果待核对（上游可能已受理但未拿到任务号），请先到后台人工核对，勿重复提交", fields)
	case model.XiaocongBillingOperationStateProcessing:
		fields := xiaocongSubmitAcceptanceFields(xiaocongAcceptanceProcessing, xiaocongOperationErrProcessing, false)
		if strings.TrimSpace(op.TaskID) != "" {
			fields["task_id"] = op.TaskID
		}
		common.ApiErrorMsg(c, "相同操作标识的请求正在处理中，请稍后查询结果，勿重复提交", fields)
	default:
		common.ApiErrorMsg(c, "相同操作标识的请求状态异常（"+op.State+"），请先核对后再提交",
			xiaocongSubmitAcceptanceFields(xiaocongAcceptancePendingReview, xiaocongOperationErrStateUnknown, false))
	}
	return nil, false
}

func xiaocongHandleComfySubmitError(c *gin.Context, op *model.XiaocongBillingOperation, acceptance string, retryable bool, err error, taskID string) {
	if op != nil && op.ID > 0 {
		if acceptance == xiaocongAcceptanceNotAccepted {
			_ = model.MarkXiaocongOperationState(op.ID, model.XiaocongBillingOperationStateRejected, err.Error(), model.XiaocongBillingOperationStateProcessing)
		} else {
			_ = model.MarkXiaocongOperationState(op.ID, model.XiaocongBillingOperationStatePendingReview, "上游可能已受理但尚未确认受理结果："+err.Error(), model.XiaocongBillingOperationStateProcessing)
		}
	}
	if acceptance == xiaocongAcceptanceNotAccepted {
		common.ApiErrorMsg(c, err.Error(), xiaocongSubmitAcceptanceFields(xiaocongAcceptanceNotAccepted, xiaocongSubmitErrNotAccepted, retryable))
		return
	}
	fields := xiaocongSubmitAcceptanceFields(xiaocongAcceptancePendingReview, xiaocongSubmitErrPendingReview, false)
	if strings.TrimSpace(taskID) != "" {
		fields["task_id"] = strings.TrimSpace(taskID)
		// 上游已返回 task_id 时仅用于原任务续查；仍保持 pending_review 语义，客户端不得自动重新提交。
		fields["accepted_task_id"] = strings.TrimSpace(taskID)
	}
	common.ApiErrorMsg(c, err.Error()+"（提交结果待核对：请勿用相同操作标识重复提交，先只读查询/续查或人工核对）", fields)
}

// PostXiaocongIndexTTS 配音接口：文本 + 参考音频 -> IndexTTS2 克隆声音。
// POST /v1/xiaocong/digital-human/indextts
// body: {text, ref_audio|prompt_simple, emo_ref_audio?, emo_control_method?, emo_*, wait?, timeout_sec?, workflow?}
// xiaocongAcceptedWaitFields 表示上游已受理（已有 task_id），等待阶段出错不能当作“明确未受理”自动重提。
func xiaocongAcceptedWaitFields(taskID string) gin.H {
	return gin.H{
		"task_id":           taskID,
		"acceptance":        "accepted",
		"acceptance_status": "accepted",
		"acceptance_state":  "accepted",
		"error_code":        "XIAOCONG_SUBMIT_ACCEPTED_WAIT_INCOMPLETE",
		"code":              "XIAOCONG_SUBMIT_ACCEPTED_WAIT_INCOMPLETE",
		"retryable":         false,
		"not_accepted":      false,
		"pending_review":    false,
		"processing":        true,
		"already_submitted": true,
		"conflict":          false,
		"may_have_accepted": true,
	}
}

func PostXiaocongIndexTTS(c *gin.Context) {
	var request struct {
		Text             string   `json:"text"`
		Prompt           string   `json:"prompt_text"`
		RefAudio         string   `json:"ref_audio"`
		PromptSimple     string   `json:"prompt_simple"`
		EmoRefAudio      string   `json:"emo_ref_audio"`
		EmoControlMethod string   `json:"emo_control_method"`
		EmoCalm          *float64 `json:"emo_calm"`
		EmoHappy         *float64 `json:"emo_happy"`
		EmoSad           *float64 `json:"emo_sad"`
		EmoAngry         *float64 `json:"emo_angry"`
		EmoAfraid        *float64 `json:"emo_afraid"`
		EmoDisgusted     *float64 `json:"emo_disgusted"`
		EmoMelancholic   *float64 `json:"emo_melancholic"`
		EmoSurprised     *float64 `json:"emo_surprised"`
		EmoRandom        *bool    `json:"emo_random"`
		Wait             bool     `json:"wait"`
		TimeoutSec       int      `json:"timeout_sec"`
		Workflow         string   `json:"workflow"`
		OperationID      string   `json:"operation_id"`
		OperationIDCamel string   `json:"operationId"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorMsg(c, "请求体不是合法 JSON："+err.Error())
		return
	}
	text := strings.TrimSpace(request.Text)
	if text == "" {
		text = strings.TrimSpace(request.Prompt)
	}
	if text == "" {
		common.ApiErrorMsg(c, "text 不能为空")
		return
	}
	ref := strings.TrimSpace(request.PromptSimple)
	if ref == "" {
		ref = strings.TrimSpace(request.RefAudio)
	}
	if ref == "" {
		common.ApiErrorMsg(c, "ref_audio 不能为空：给一段参考音频的 URL 或 data:audio/wav;base64,...")
		return
	}
	// 裸 base64 自动补 data URL 头，避免上游把 wav 标成 audio/wave 拒收。
	if !strings.HasPrefix(ref, "http") && !strings.HasPrefix(ref, "data:") {
		ref = "data:audio/wav;base64," + ref
	}
	payload := map[string]any{
		"prompt_text":   text,
		"prompt_simple": ref,
	}
	if method := strings.TrimSpace(request.EmoControlMethod); method != "" {
		payload["emo_control_method"] = method
	} else {
		payload["emo_control_method"] = "与音色参考音频相同"
	}
	if strings.TrimSpace(request.EmoRefAudio) != "" {
		payload["emo_ref_audio"] = strings.TrimSpace(request.EmoRefAudio)
	}
	emo := map[string]*float64{
		"emo_calm":        request.EmoCalm,
		"emo_happy":       request.EmoHappy,
		"emo_sad":         request.EmoSad,
		"emo_angry":       request.EmoAngry,
		"emo_afraid":      request.EmoAfraid,
		"emo_disgusted":   request.EmoDisgusted,
		"emo_melancholic": request.EmoMelancholic,
		"emo_surprised":   request.EmoSurprised,
	}
	for _, key := range []string{"emo_calm", "emo_happy", "emo_sad", "emo_angry", "emo_afraid", "emo_disgusted", "emo_melancholic", "emo_surprised"} {
		if value := emo[key]; value != nil {
			payload[key] = *value
		}
	}
	if request.EmoRandom != nil {
		payload["emo_random"] = *request.EmoRandom
	}
	if _, ok := payload["emo_calm"]; !ok {
		payload["emo_calm"] = 0.3
	}
	if _, ok := payload["emo_happy"]; !ok {
		payload["emo_happy"] = 0.5
	}
	if _, ok := payload["emo_random"]; !ok {
		payload["emo_random"] = false
	}
	workflow := strings.TrimSpace(request.Workflow)
	if workflow == "" {
		workflow = xiaocongComfyDefaultWorkflow
	}
	if xiaocongPerSecond("tts") > 0 {
		if reason := model.XiaocongAtomicBillingUnavailableReason(); reason != "" {
			common.ApiErrorMsg(c, reason)
			return
		}
	}
	operationID := strings.TrimSpace(request.OperationID)
	if operationID == "" {
		operationID = strings.TrimSpace(request.OperationIDCamel)
	}
	var op *model.XiaocongBillingOperation
	if operationID != "" {
		requestHash := xiaocongBillingRequestHash(map[string]any{"workflow": workflow, "payload": payload})
		var proceed bool
		op, proceed = xiaocongPrepareComfyOperation(c, "indextts", operationID, requestHash)
		if !proceed {
			return
		}
	}
	data, taskID, acceptance, retryable, err := xiaocongComfySubmit(workflow, payload)
	if err != nil {
		xiaocongHandleComfySubmitError(c, op, acceptance, retryable, err, taskID)
		return
	}
	state := "QUEUED"
	if d, ok := data["data"].(map[string]any); ok {
		state = strings.ToUpper(strings.TrimSpace(fmt.Sprint(d["status"])))
	}
	if op != nil {
		if bindErr := model.BindXiaocongComfyTask(op.ID, taskID, c.GetInt("id"), c.GetInt("token_id"), "tts", "xdh-index-tts", operationID); bindErr != nil {
			common.SysError(common.LogText("bind xiaocong operation task failed: task=%s err=%s", taskID, bindErr.Error()))
			xiaocongRegisterTask(c, taskID, "tts", "xdh-index-tts")
		}
	} else {
		xiaocongRegisterTask(c, taskID, "tts", "xdh-index-tts")
	}
	if !request.Wait {
		xiaocongComfyRespond(c, data, taskID, state, "", nil)
		return
	}
	timeout := time.Duration(request.TimeoutSec) * time.Second
	final, finalState, output, err := xiaocongComfyWait(taskID, timeout)
	if err != nil {
		common.ApiErrorMsg(c, err.Error(), xiaocongAcceptedWaitFields(taskID))
		return
	}
	billing := map[string]any(nil)
	if finalState == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "tts", "xdh-index-tts", output)
	}
	xiaocongComfyRespond(c, final, taskID, finalState, output, billing)
}

// PostXiaocongComfyRun 通用 ComfyUI 工作流：body 里的 params 原样转给上游工作流。
// POST /v1/xiaocong/digital-human/comfyui/run
// body: {workflow, params:{...}, wait?, timeout_sec?}
func PostXiaocongComfyRun(c *gin.Context) {
	var request struct {
		Workflow         string         `json:"workflow"`
		Params           map[string]any `json:"params"`
		Wait             bool           `json:"wait"`
		TimeoutSec       int            `json:"timeout_sec"`
		OperationID      string         `json:"operation_id"`
		OperationIDCamel string         `json:"operationId"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		common.ApiErrorMsg(c, "请求体不是合法 JSON："+err.Error())
		return
	}
	workflow := strings.TrimSpace(request.Workflow)
	if workflow == "" {
		common.ApiErrorMsg(c, "workflow 不能为空：比如 \"indextts2-v1\" 或 \"H3图生视频-音频同步(自动对口型)\"")
		return
	}
	if len(request.Params) == 0 {
		common.ApiErrorMsg(c, "params 不能为空：按上游工作流的入参传")
		return
	}
	if xiaocongPerSecond("comfy") > 0 {
		if reason := model.XiaocongAtomicBillingUnavailableReason(); reason != "" {
			common.ApiErrorMsg(c, reason)
			return
		}
	}
	operationID := strings.TrimSpace(request.OperationID)
	if operationID == "" {
		operationID = strings.TrimSpace(request.OperationIDCamel)
	}
	var op *model.XiaocongBillingOperation
	if operationID != "" {
		requestHash := xiaocongBillingRequestHash(map[string]any{"workflow": workflow, "params": request.Params})
		var proceed bool
		op, proceed = xiaocongPrepareComfyOperation(c, "comfy_run", operationID, requestHash)
		if !proceed {
			return
		}
	}
	data, taskID, acceptance, retryable, err := xiaocongComfySubmit(workflow, request.Params)
	if err != nil {
		xiaocongHandleComfySubmitError(c, op, acceptance, retryable, err, taskID)
		return
	}
	state := "QUEUED"
	if d, ok := data["data"].(map[string]any); ok {
		state = strings.ToUpper(strings.TrimSpace(fmt.Sprint(d["status"])))
	}
	if op != nil {
		if bindErr := model.BindXiaocongComfyTask(op.ID, taskID, c.GetInt("id"), c.GetInt("token_id"), "comfy", workflow, operationID); bindErr != nil {
			common.SysError(common.LogText("bind xiaocong operation task failed: task=%s err=%s", taskID, bindErr.Error()))
			xiaocongRegisterTask(c, taskID, "comfy", workflow)
		}
	} else {
		xiaocongRegisterTask(c, taskID, "comfy", workflow)
	}
	if !request.Wait {
		xiaocongComfyRespond(c, data, taskID, state, "", nil)
		return
	}
	timeout := time.Duration(request.TimeoutSec) * time.Second
	final, finalState, output, err := xiaocongComfyWait(taskID, timeout)
	if err != nil {
		common.ApiErrorMsg(c, err.Error(), xiaocongAcceptedWaitFields(taskID))
		return
	}
	billing := map[string]any(nil)
	if finalState == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "comfy", workflow, output)
	}
	xiaocongComfyRespond(c, final, taskID, finalState, output, billing)
}

// GetXiaocongComfyResult 查询任务：GET /v1/xiaocong/digital-human/comfyui/result?task_id=xxx
func GetXiaocongComfyResult(c *gin.Context) {
	taskID := strings.TrimSpace(c.Query("task_id"))
	if taskID == "" {
		taskID = strings.TrimSpace(c.Query("id"))
	}
	if taskID == "" {
		common.ApiErrorMsg(c, "task_id 不能为空")
		return
	}
	data, state, err := xiaocongComfyResult(taskID)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	result, _ := data["data"].(map[string]any)
	output := xiaocongComfyOutputURL(result)
	billing := map[string]any(nil)
	if state == "SUCCESS" {
		billing = xiaocongBillTask(c, taskID, "", "", output)
	}
	xiaocongComfyRespond(c, data, taskID, state, output, billing)
}

// ---------- 按秒计费 ----------

const (
	xiaocongTTSPerSecondDefault   = 100  // 额度/秒（配音）
	xiaocongComfyPerSecondDefault = 4000 // 额度/秒（视频等 ComfyUI 工作流）
	xiaocongMediaMaxBytes         = 200 << 20
)

func xiaocongPerSecond(kind string) int {
	key := "xiaocong.tts_quota_per_second"
	def := xiaocongTTSPerSecondDefault
	if kind != "tts" {
		key = "xiaocong.comfy_quota_per_second"
		def = xiaocongComfyPerSecondDefault
	}
	raw := xiaocongOption(key)
	if raw == "" {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return def
	}
	return value
}

// xiaocongRegisterTask 登记任务计费归属；表迁移/建表由 model 统一增量处理。
func xiaocongRegisterTask(c *gin.Context, taskID, kind, modelName string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return
	}
	if err := model.RegisterXiaocongTaskCharge(taskID, c.GetInt("id"), c.GetInt("token_id"), kind, modelName); err != nil {
		common.SysError(common.LogText("register charge task %s failed: %s", taskID, err.Error()))
	}
}

func xiaocongWavSeconds(raw []byte) (float64, bool) {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return 0, false
	}
	byteRate := 0
	dataSize := 0
	for offset := 12; offset+8 <= len(raw); {
		id := string(raw[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(raw[offset+4 : offset+8]))
		body := offset + 8
		if id == "fmt " && body+12 <= len(raw) {
			byteRate = int(binary.LittleEndian.Uint32(raw[body+8 : body+12]))
		}
		if id == "data" {
			dataSize = size
			if body+dataSize > len(raw) {
				dataSize = len(raw) - body
			}
			break
		}
		if size <= 0 || body+size > len(raw) {
			break
		}
		offset = body + size
		if size%2 == 1 {
			offset++
		}
	}
	if byteRate <= 0 || dataSize <= 0 {
		return 0, false
	}
	return float64(dataSize) / float64(byteRate), true
}

func xiaocongFindMvhd(raw []byte, start, end int) (float64, bool) {
	for offset := start; offset+8 <= end; {
		size := int(binary.BigEndian.Uint32(raw[offset : offset+4]))
		kind := string(raw[offset+4 : offset+8])
		header := 8
		if size == 1 && offset+16 <= end {
			size = int(binary.BigEndian.Uint64(raw[offset+8 : offset+16]))
			header = 16
		}
		if size <= 0 {
			size = end - offset
		}
		if offset+size > end || size < header {
			return 0, false
		}
		if kind == "mvhd" {
			body := offset + header
			if body+4 > end {
				return 0, false
			}
			version := raw[body]
			if version == 0 && body+20 <= end {
				timescale := binary.BigEndian.Uint32(raw[body+12 : body+16])
				duration := binary.BigEndian.Uint32(raw[body+16 : body+20])
				if timescale == 0 {
					return 0, false
				}
				return float64(duration) / float64(timescale), true
			}
			if version == 1 && body+32 <= end {
				timescale := binary.BigEndian.Uint32(raw[body+20 : body+24])
				duration := binary.BigEndian.Uint64(raw[body+24 : body+32])
				if timescale == 0 {
					return 0, false
				}
				return float64(duration) / float64(timescale), true
			}
			return 0, false
		}
		if kind == "moov" || kind == "trak" || kind == "mdia" {
			if seconds, ok := xiaocongFindMvhd(raw, offset+header, offset+size); ok {
				return seconds, true
			}
		}
		offset += size
	}
	return 0, false
}

func xiaocongMp4Seconds(raw []byte) (float64, bool) {
	if len(raw) < 16 || string(raw[4:8]) != "ftyp" {
		return 0, false
	}
	return xiaocongFindMvhd(raw, 0, len(raw))
}

func xiaocongMediaSeconds(url string) (float64, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return 0, fmt.Errorf("没有成品地址，量不出时长")
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("下载成品失败（HTTP %d）", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, xiaocongMediaMaxBytes))
	if err != nil {
		return 0, err
	}
	if seconds, ok := xiaocongWavSeconds(raw); ok && seconds > 0 {
		return seconds, nil
	}
	if seconds, ok := xiaocongMp4Seconds(raw); ok && seconds > 0 {
		return seconds, nil
	}
	return 0, fmt.Errorf("认不出音频/视频时长（文件 %d 字节）", len(raw))
}

// xiaocongBillTask 在任务成功后按秒数扣额度。同一个 task_id 只扣一次。
// 结算由 model.SettleXiaocongTaskCharge 在单个事务内原子占位、扣令牌/用户额度、写流水与待记日志事件；
// 查不到登记记录时只标记待核对，禁止把旧任务自动归属到当前查询人。
func xiaocongBillTask(c *gin.Context, taskID, kindFallback, modelFallback, output string) map[string]any {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil
	}
	row, err := model.GetXiaocongTaskCharge(taskID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			model.MarkUnknownXiaocongTaskCharge(taskID, "任务没有计费登记记录，归属不明，待人工核对")
			return map[string]any{
				"charged": false,
				"status":  model.XiaocongTaskChargeStatePendingReview,
				"reason":  "没有计费记录，任务归属不明，待核对",
			}
		}
		return map[string]any{"charged": false, "reason": "读取计费记录失败：" + err.Error()}
	}
	if model.IsXiaocongTaskChargeConflicting(row) {
		model.MarkXiaocongTaskChargePendingReview(taskID, "计费记录状态矛盾，待人工核对")
		return map[string]any{
			"charged": row.Charged,
			"status":  model.XiaocongTaskChargeStatePendingReview,
			"seconds": row.Seconds,
			"reason":  "计费记录状态矛盾，待人工核对",
		}
	}
	if row.Charged {
		return map[string]any{"charged": true, "already": true, "seconds": row.Seconds, "quota": row.Quota}
	}
	if row.BillingState == model.XiaocongTaskChargeStatePendingReview {
		reason := strings.TrimSpace(row.BillingError)
		if reason == "" {
			reason = "任务已标记待核对"
		}
		return map[string]any{
			"charged": false,
			"status":  model.XiaocongTaskChargeStatePendingReview,
			"seconds": row.Seconds,
			"reason":  reason,
		}
	}
	if row.BillingState == model.XiaocongTaskChargeStateZero {
		return map[string]any{"charged": false, "seconds": row.Seconds, "reason": "单价为 0，未扣费"}
	}
	kind := row.Kind
	if kind == "" {
		kind = kindFallback
	}
	modelName := row.ModelName
	if modelName == "" {
		modelName = modelFallback
	}
	seconds, err := xiaocongMediaSeconds(output)
	if err != nil {
		return map[string]any{"charged": false, "reason": err.Error()}
	}
	rate := xiaocongPerSecond(kind)
	quota := 0
	if rate > 0 {
		raw := math.Ceil(seconds * float64(rate))
		if math.IsNaN(raw) || math.IsInf(raw, 0) || raw > float64(common.MaxQuota) {
			common.SysError(common.LogText("xiaocong task charge quota overflow: task=%s seconds=%.2f rate=%d", taskID, seconds, rate))
			quota = common.MaxQuota
		} else {
			quota = int(raw)
		}
	}
	if quota <= 0 {
		model.MarkXiaocongTaskChargeZero(taskID, seconds, int64(rate))
		return map[string]any{"charged": false, "seconds": seconds, "reason": "单价为 0，未扣费"}
	}
	if reason := model.XiaocongAtomicBillingUnavailableReason(); reason != "" {
		return map[string]any{"charged": false, "seconds": seconds, "reason": reason}
	}
	token, tokenErr := model.GetTokenById(row.TokenID)
	if tokenErr != nil || token == nil {
		if tokenErr == nil || errors.Is(tokenErr, gorm.ErrRecordNotFound) {
			model.MarkXiaocongTaskChargePendingReview(taskID, "令牌不存在，待人工核对")
			return map[string]any{
				"charged": false,
				"status":  model.XiaocongTaskChargeStatePendingReview,
				"seconds": seconds,
				"reason":  "令牌不存在，未扣费，待核对",
			}
		}
		return map[string]any{"charged": false, "seconds": seconds, "reason": "读取令牌失败：" + tokenErr.Error()}
	}
	if token.UserId != row.UserID {
		model.MarkXiaocongTaskChargePendingReview(taskID, "令牌归属与任务登记归属不一致，待人工核对")
		return map[string]any{
			"charged": false,
			"status":  model.XiaocongTaskChargeStatePendingReview,
			"seconds": seconds,
			"reason":  "令牌归属与任务登记归属不一致，待核对",
		}
	}
	outcome, settleErr := model.SettleXiaocongTaskCharge(model.XiaocongTaskChargeSettlement{
		TaskID:         row.TaskID,
		UserID:         row.UserID,
		TokenID:        row.TokenID,
		TokenKey:       token.Key,
		TokenName:      token.Name,
		TokenUnlimited: token.UnlimitedQuota,
		Kind:           kind,
		ModelName:      modelName,
		Seconds:        seconds,
		Quota:          quota,
		Rate:           int64(rate),
	})
	if settleErr != nil {
		return map[string]any{"charged": false, "seconds": seconds, "reason": "扣费失败：" + settleErr.Error()}
	}
	if outcome.Charged {
		if outcome.Already {
			return map[string]any{"charged": true, "already": true, "seconds": outcome.Seconds, "quota": outcome.Quota}
		}
		return map[string]any{
			"charged":    true,
			"seconds":    math.Round(seconds*10) / 10,
			"quota":      outcome.Quota,
			"rate":       rate,
			"model_name": modelName,
		}
	}
	if outcome.Already {
		// 并发下已被另一请求标记为零价（未扣费）。
		return map[string]any{"charged": false, "seconds": outcome.Seconds, "reason": "单价为 0，未扣费"}
	}
	if outcome.PendingReview {
		return map[string]any{
			"charged": false,
			"status":  model.XiaocongTaskChargeStatePendingReview,
			"seconds": math.Round(seconds*10) / 10,
			"reason":  outcome.Reason,
		}
	}
	reason := strings.TrimSpace(outcome.Reason)
	if reason == "" {
		reason = "未扣费"
	}
	return map[string]any{"charged": false, "seconds": seconds, "reason": reason}
}
