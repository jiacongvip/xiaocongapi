package model

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	XiaocongGatewayStatusPending = "pending"
	XiaocongGatewayStatusRunning = "running"
	XiaocongGatewayStatusSuccess = "success"
	XiaocongGatewayStatusFailed  = "failed"

	XiaocongGatewayBillingStatusFree          = "free"
	XiaocongGatewayBillingStatusPrecharged    = "precharged"
	XiaocongGatewayBillingStatusSettled       = "settled"
	XiaocongGatewayBillingStatusRefunded      = "refunded"
	XiaocongGatewayBillingStatusPendingReview = "pending_review"

	// 上游提交阶段：在发出付费 POST 前先落盘，防止进程重启/断线后重复提交。
	XiaocongGatewaySubmitStageSubmitting    = "submitting"
	XiaocongGatewaySubmitStageNotAccepted   = "not_accepted"
	XiaocongGatewaySubmitStageAccepted      = "accepted"
	XiaocongGatewaySubmitStagePendingReview = "pending_review"
)

// XiaocongGatewayTask records one downstream task submitted through the
// intelligent API gateway, including every upstream line attempt.
type XiaocongGatewayTask struct {
	ID               string `json:"id" gorm:"type:varchar(64);primaryKey"`
	UserId           int    `json:"user_id" gorm:"index;not null;default:0"`
	TokenId          int    `json:"token_id" gorm:"not null;default:0"`
	ApiCode          string `json:"api_code" gorm:"type:varchar(64);index;not null;default:''"`
	Xianlu           string `json:"xianlu" gorm:"type:varchar(64);not null;default:''"`
	LineCode         string `json:"line_code" gorm:"type:varchar(64);not null;default:''"`
	RemoteTaskID     string `json:"remote_task_id" gorm:"type:varchar(191);not null;default:''"`
	Status           string `json:"status" gorm:"type:varchar(20);index;not null;default:'pending'"`
	BillingStatus    string `json:"billing_status" gorm:"type:varchar(20);index;not null;default:''"`
	BillingRound     int    `json:"billing_round" gorm:"not null;default:0"`
	BillingError     string `json:"billing_error" gorm:"type:text"`
	SubmitStage      string `json:"submit_stage" gorm:"type:varchar(32);not null;default:''"`
	SubmitStartedAt  int64  `json:"submit_started_at" gorm:"not null;default:0"`
	SubmitFinishedAt int64  `json:"submit_finished_at" gorm:"not null;default:0"`
	PreConsumedQuota int64  `json:"pre_consumed_quota" gorm:"not null;default:0"`
	Quota            int64  `json:"quota" gorm:"not null;default:0"`
	Attempts         int    `json:"attempts" gorm:"not null;default:0"`
	InputData        string `json:"input_data" gorm:"type:text"`
	UpstreamRequest  string `json:"upstream_request" gorm:"type:text"`
	UpstreamResponse string `json:"upstream_response" gorm:"type:text"`
	Result           string `json:"result" gorm:"type:text"`
	Error            string `json:"error" gorm:"type:text"`
	AttemptsLog      string `json:"attempts_log" gorm:"type:text"`
	CreatedAt        int64  `json:"created_at" gorm:"index;not null;default:0"`
	UpdatedAt        int64  `json:"updated_at" gorm:"not null;default:0"`
	FinishedAt       int64  `json:"finished_at" gorm:"not null;default:0"`
}

func (XiaocongGatewayTask) TableName() string {
	return "xiaocong_gateway_tasks"
}

// NewXiaocongGatewayTaskID generates a gateway task ID with the gw_ prefix.
func NewXiaocongGatewayTaskID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "gw_" + hex.EncodeToString([]byte(common.GetTimeString()))
	}
	return "gw_" + hex.EncodeToString(buf)
}

func CreateXiaocongGatewayTask(task *XiaocongGatewayTask) error {
	now := common.GetTimestamp()
	if task.CreatedAt == 0 {
		task.CreatedAt = now
	}
	if task.UpdatedAt == 0 {
		task.UpdatedAt = now
	}
	if task.Status == "" {
		task.Status = XiaocongGatewayStatusPending
	}
	return DB.Create(task).Error
}

func GetXiaocongGatewayTask(id string) (*XiaocongGatewayTask, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var task XiaocongGatewayTask
	if err := DB.Where("id = ?", id).First(&task).Error; err != nil {
		return nil, err
	}
	return &task, nil
}

// UpdateXiaocongGatewayTaskFields patches the given columns and refreshes
// updated_at. An empty update map is a no-op.
func UpdateXiaocongGatewayTaskFields(id string, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	fields["updated_at"] = common.GetTimestamp()
	return DB.Model(&XiaocongGatewayTask{}).Where("id = ?", id).Updates(fields).Error
}

// UpdateXiaocongGatewayTaskProgressForRound 只允许任务当前轮次且仍处于非终态时更新进度；
// 旧轮次工作线程的迟到写入影响 0 行，由调用方停止后续处理。
func UpdateXiaocongGatewayTaskProgressForRound(id string, round int, fields map[string]any) (bool, error) {
	if len(fields) == 0 {
		return true, nil
	}
	fields["updated_at"] = common.GetTimestamp()
	res := DB.Model(&XiaocongGatewayTask{}).
		Where("id = ? AND billing_round = ? AND status IN ?", id, round,
			[]string{XiaocongGatewayStatusPending, XiaocongGatewayStatusRunning}).
		Updates(fields)
	return res.RowsAffected == 1, res.Error
}

// ListXiaocongGatewayTasksByStatusBilling lists tasks in one terminal/status and
// biling state for restart recovery.
func ListXiaocongGatewayTasksByStatusBilling(status, billingStatus string, limit int) ([]*XiaocongGatewayTask, error) {
	if limit <= 0 {
		limit = 200
	}
	var tasks []*XiaocongGatewayTask
	err := DB.Where("status = ? AND billing_status = ?", status, billingStatus).
		Order("updated_at asc").Limit(limit).Find(&tasks).Error
	return tasks, err
}

func ListXiaocongGatewayTasks(apiCode, status string, offset, limit int) ([]*XiaocongGatewayTask, int64, error) {
	query := DB.Model(&XiaocongGatewayTask{})
	if code := strings.TrimSpace(apiCode); code != "" {
		query = query.Where("api_code = ?", code)
	}
	if st := strings.TrimSpace(status); st != "" {
		query = query.Where("status = ?", st)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var tasks []*XiaocongGatewayTask
	if err := query.Order("created_at desc, id desc").Offset(offset).Limit(limit).Find(&tasks).Error; err != nil {
		return nil, 0, err
	}
	return tasks, total, nil
}

// ListUnfinishedXiaocongGatewayTasks returns pending and running tasks so the
// runner can resume them after a restart.
func ListUnfinishedXiaocongGatewayTasks() ([]*XiaocongGatewayTask, error) {
	var tasks []*XiaocongGatewayTask
	err := DB.Where("status IN ?", []string{XiaocongGatewayStatusPending, XiaocongGatewayStatusRunning}).
		Order("created_at asc").
		Find(&tasks).Error
	return tasks, err
}

// DeleteFinishedXiaocongGatewayTasksBefore removes retained task logs that
// finished before the given unix timestamp.
func DeleteFinishedXiaocongGatewayTasksBefore(before int64) (int64, error) {
	result := DB.Where("status IN ? AND finished_at > 0 AND finished_at < ?",
		[]string{XiaocongGatewayStatusSuccess, XiaocongGatewayStatusFailed}, before).
		Delete(&XiaocongGatewayTask{})
	return result.RowsAffected, result.Error
}
