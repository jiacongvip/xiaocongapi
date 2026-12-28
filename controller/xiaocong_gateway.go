package controller

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const xiaocongGatewaySubmitMaxBytes = 4 << 20

func respondXiaocongGatewayError(c *gin.Context, err error) {
	var gatewayErr *service.XiaocongGatewayError
	if errors.As(err, &gatewayErr) {
		c.JSON(http.StatusOK, gin.H{
			"code": gatewayErr.Code,
			"msg":  gatewayErr.Msg,
			"data": nil,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": service.XiaocongGatewayErrCodeInternal,
		"msg":  err.Error(),
		"data": nil,
	})
}

// SubmitXiaocongGatewayTask is the downstream unified entry point. Callers
// pass api_code + xianlu together with the workflow input fields.
func SubmitXiaocongGatewayTask(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, xiaocongGatewaySubmitMaxBytes+1))
	if err != nil {
		respondXiaocongGatewayError(c, &service.XiaocongGatewayError{Code: service.XiaocongGatewayErrCodeInvalidParams, Msg: "读取请求体失败"})
		return
	}
	if len(raw) == 0 || len(raw) > xiaocongGatewaySubmitMaxBytes {
		respondXiaocongGatewayError(c, &service.XiaocongGatewayError{Code: service.XiaocongGatewayErrCodeInvalidParams, Msg: "请求体为空或过大"})
		return
	}
	var body map[string]any
	if err := common.Unmarshal(raw, &body); err != nil {
		respondXiaocongGatewayError(c, &service.XiaocongGatewayError{Code: service.XiaocongGatewayErrCodeInvalidParams, Msg: "请求体必须是 JSON 对象"})
		return
	}
	apiCode, _ := body["api_code"].(string)
	xianlu, _ := body["xianlu"].(string)
	if strings.TrimSpace(apiCode) == "" {
		respondXiaocongGatewayError(c, &service.XiaocongGatewayError{Code: service.XiaocongGatewayErrCodeInvalidParams, Msg: "缺少必填字段：api_code"})
		return
	}
	task, err := service.SubmitXiaocongGatewayTask(c.GetInt("id"), c.GetInt("token_id"), apiCode, xianlu, body)
	if err != nil {
		respondXiaocongGatewayError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"msg":  "ok",
		"data": gin.H{
			"task_id":           task.ID,
			"status":            task.Status,
			"acceptance_status": service.XiaocongGatewayTaskAcceptanceStatus(task),
			"submit_stage":      task.SubmitStage,
			"remote_task_id":    task.RemoteTaskID,
			"line_code":         task.LineCode,
			"billing_status":    task.BillingStatus,
			"billing_round":     task.BillingRound,
			"billing_error":     task.BillingError,
		},
	})
}

// GetXiaocongGatewayTask returns the task status and rendered result to the
// downstream caller that owns the task.
func GetXiaocongGatewayTask(c *gin.Context) {
	task, err := model.GetXiaocongGatewayTask(c.Param("id"))
	if err != nil || task.UserId != c.GetInt("id") {
		respondXiaocongGatewayError(c, &service.XiaocongGatewayError{Code: service.XiaocongGatewayErrCodeTaskNotFound, Msg: "任务不存在"})
		return
	}
	data := gin.H{
		"task_id":           task.ID,
		"status":            task.Status,
		"acceptance_status": service.XiaocongGatewayTaskAcceptanceStatus(task),
		"submit_stage":      task.SubmitStage,
		"remote_task_id":    task.RemoteTaskID,
		"line_code":         task.LineCode,
		"xianlu":            task.Xianlu,
		"attempts":          task.Attempts,
		"billing_status":    task.BillingStatus,
		"billing_round":     task.BillingRound,
		"billing_error":     task.BillingError,
		"quota":             task.Quota,
		"created_at":        task.CreatedAt,
		"updated_at":        task.UpdatedAt,
		"finished_at":       task.FinishedAt,
	}
	if task.Status == model.XiaocongGatewayStatusSuccess && strings.TrimSpace(task.Result) != "" {
		var result any
		if err := common.Unmarshal([]byte(task.Result), &result); err == nil {
			data["result"] = result
		} else {
			data["result"] = task.Result
		}
	}
	if task.Error != "" && task.Status == model.XiaocongGatewayStatusFailed {
		data["error"] = task.Error
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"msg":  "ok",
		"data": data,
	})
}

// GetXiaocongGatewayConfig returns the masked gateway config for the admin UI.
func GetXiaocongGatewayConfig(c *gin.Context) {
	cfg := service.ReadXiaocongGatewayConfig()
	common.ApiSuccess(c, gin.H{"config": service.MaskXiaocongGatewayConfig(cfg)})
}

// UpdateXiaocongGatewayConfig validates, merges secrets and stores the config.
func UpdateXiaocongGatewayConfig(c *gin.Context) {
	var next service.XiaocongGatewayConfig
	if err := common.DecodeJson(c.Request.Body, &next); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	current := service.ReadXiaocongGatewayConfig()
	if next.UpdatedAt != 0 && current.UpdatedAt != 0 && next.UpdatedAt != current.UpdatedAt {
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Gateway config was changed by another admin, please refresh and retry"))
		return
	}
	saved, err := service.SaveXiaocongGatewayConfig(next)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"config": saved})
}

// TestRunXiaocongGateway previews the candidate chain and rendered request,
// optionally calling the first upstream line for real.
func TestRunXiaocongGateway(c *gin.Context) {
	var request service.XiaocongGatewayTestRunRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	result, err := service.TestRunXiaocongGateway(request)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"result": result})
}

// ListXiaocongGatewayTasks returns a paginated task log list without heavy
// request/response payloads.
func ListXiaocongGatewayTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	tasks, total, err := model.ListXiaocongGatewayTasks(c.Query("apiCode"), c.Query("status"), (page-1)*pageSize, pageSize)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items := make([]gin.H, 0, len(tasks))
	for _, task := range tasks {
		items = append(items, gin.H{
			"id":                 task.ID,
			"user_id":            task.UserId,
			"api_code":           task.ApiCode,
			"xianlu":             task.Xianlu,
			"line_code":          task.LineCode,
			"remote_task_id":     task.RemoteTaskID,
			"status":             task.Status,
			"acceptance_status":  service.XiaocongGatewayTaskAcceptanceStatus(task),
			"submit_stage":       task.SubmitStage,
			"billing_status":     task.BillingStatus,
			"billing_round":      task.BillingRound,
			"billing_error":      task.BillingError,
			"pre_consumed_quota": task.PreConsumedQuota,
			"quota":              task.Quota,
			"attempts":           task.Attempts,
			"error":              task.Error,
			"created_at":         task.CreatedAt,
			"updated_at":         task.UpdatedAt,
			"finished_at":        task.FinishedAt,
		})
	}
	common.ApiSuccess(c, gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	})
}

// GetXiaocongGatewayTaskDetail returns one task with all upstream payloads and
// attempt logs for troubleshooting.
func GetXiaocongGatewayTaskDetail(c *gin.Context) {
	task, err := model.GetXiaocongGatewayTask(c.Param("id"))
	if err != nil {
		common.ApiError(c, &service.XiaocongGatewayError{Code: service.XiaocongGatewayErrCodeTaskNotFound, Msg: "任务不存在"})
		return
	}
	common.ApiSuccess(c, gin.H{"task": task})
}

// RetryXiaocongGatewayTask resets a failed task and launches it again.
func RetryXiaocongGatewayTask(c *gin.Context) {
	task, err := service.RetryXiaocongGatewayTask(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"task": task})
}

// ResolveXiaocongGatewayPendingReview 人工核对后的恢复/结清入口：
// action=rebind 仅绑定远端任务号并续查；action=refund 人工确认未受理后退回预扣；
// action=settle 人工确认上游成功并按 actual_quota 结算。所有动作都不重新提交上游生成。
func ResolveXiaocongGatewayPendingReview(c *gin.Context) {
	var request struct {
		Action       string `json:"action"`
		RemoteTaskID string `json:"remote_task_id"`
		ResultJSON   string `json:"result"`
		ActualQuota  int64  `json:"actual_quota"`
		Note         string `json:"note"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	task, err := service.ResolveXiaocongGatewayPendingReview(c.Param("id"), request.Action, request.RemoteTaskID, request.ResultJSON, request.Note, request.ActualQuota)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"task": task, "acceptance_status": service.XiaocongGatewayTaskAcceptanceStatus(task)})
}

// GetXiaocongBillingReconciliation 返回计费对账快照（待补写日志事件、待核对任务/操作标识、
// 已成功待结算、失败待退款、处理超时操作标识），供人工对账与运维排查。
func GetXiaocongBillingReconciliation(c *gin.Context) {
	snapshot, err := model.GetXiaocongBillingReconciliationSnapshot()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, snapshot)
}

// RunXiaocongBillingRecovery 手动触发一次账务恢复：待结算/待退款兜底、补写待投递日志事件、
// 将长停 processing 的操作标识标为待核对。服务启动时与每小时也会自动执行。
func RunXiaocongBillingRecovery(c *gin.Context) {
	common.ApiSuccess(c, service.RunXiaocongBillingRecovery())
}
