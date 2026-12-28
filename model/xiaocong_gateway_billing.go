package model

import (
	"errors"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// 小葱智能网关任务账务（A3）
//
// 1. 创建任务与最高候选价预扣在同一主库事务里完成；
// 2. 任务终态（success/failed）与财务结果（退差价 / 全退 / 待核对）共同提交；
// 3. 每轮重试递增 billing_round，工作线程、恢复、结果更新全部携带轮次，
//    旧轮次迟到写入影响 0 行后停止，不覆盖新轮次结果；
// 4. 流水与待记日志事件使用“任务号 + 轮次 + 动作”的稳定唯一键，重复调用不重复入账/记日志。
// ---------------------------------------------------------------------------

var (
	ErrXiaocongGatewayTaskNotFailed         = errors.New("只有失败的任务可以重试")
	ErrXiaocongGatewayBillingStateConflict  = errors.New("上一轮预扣未确认退回或账务状态异常，请先完成人工对账")
	errXiaocongGatewayOperationTxStop       = errors.New("xiaocong gateway operation stop")
	errXiaocongGatewayDuplicateOperation    = errors.New("xiaocong gateway operation already exists")
)

type XiaocongGatewayCreateOutcome struct {
	Task           *XiaocongGatewayTask
	ExistingTaskID string
	OperationState string
	Conflict       bool
}

type XiaocongGatewayFinalizeOutcome struct {
	Task            *XiaocongGatewayTask
	Finalized       bool
	PendingReview   bool
	AlreadyTerminal bool
}

func gatewayBillingLogPayload(task *XiaocongGatewayTask, logType int, quota int, content, lineCode string, actualQuota int64) XiaocongBillingLogPayload {
	other := NewLogOther()
	other.SetPublic("billing_scope", "xiaocong_gateway")
	other.SetPublic("gateway_task_id", task.ID)
	other.SetPublic("api_code", task.ApiCode)
	if lineCode != "" {
		other.SetPublic("line_code", lineCode)
	}
	other.SetPublic("pre_consumed_quota", task.PreConsumedQuota)
	other.SetPublic("actual_quota", actualQuota)
	other.SetPublic("released_quota", task.PreConsumedQuota-actualQuota)
	text := other.setContent([]*common.Message{common.NewMessage(content)})
	return XiaocongBillingLogPayload{
		UserID:    task.UserId,
		TokenID:   task.TokenId,
		LogType:   logType,
		ModelName: "xiaocong-gateway",
		Quota:     quota,
		Content:   text,
		Other:     other.JSONString(),
	}
}

func gatewayPrechargeLedgerDetail(task *XiaocongGatewayTask) string {
	raw, _ := common.Marshal(map[string]any{
		"api_code":      task.ApiCode,
		"xianlu":        task.Xianlu,
		"input_length":  len(task.InputData),
		"precharge":     task.PreConsumedQuota,
		"billing_round": task.BillingRound,
	})
	return string(raw)
}

// CreateXiaocongGatewayTaskWithReservation 在同一事务里创建任务、预扣令牌/用户额度
// 并写入预扣流水（可选同时登记 operation_id）。
func CreateXiaocongGatewayTaskWithReservation(task *XiaocongGatewayTask, tokenUnlimited bool, tokenKey string, precharge int64, operationID, requestHash string) (XiaocongGatewayCreateOutcome, error) {
	var outcome XiaocongGatewayCreateOutcome
	if DB == nil {
		return outcome, errors.New("database not initialized")
	}
	if task == nil || strings.TrimSpace(task.ID) == "" {
		return outcome, errors.New("invalid gateway task")
	}
	if precharge < 0 {
		precharge = 0
	}
	if precharge > 0 {
		if reason := XiaocongAtomicBillingUnavailableReason(); reason != "" {
			return outcome, fmt.Errorf("%w: %s", ErrXiaocongBillingModeUnavailable, reason)
		}
	}
	operationID = strings.TrimSpace(operationID)
	now := common.GetTimestamp()
	if task.CreatedAt == 0 {
		task.CreatedAt = now
	}
	task.UpdatedAt = now
	task.BillingRound = 1
	task.PreConsumedQuota = precharge
	task.Quota = 0
	task.BillingError = ""
	if precharge > 0 {
		task.BillingStatus = XiaocongGatewayBillingStatusPrecharged
	} else {
		task.BillingStatus = XiaocongGatewayBillingStatusFree
	}
	if task.Status == "" {
		task.Status = XiaocongGatewayStatusPending
	}

	var stopExistingID, stopOpState string
	var stopConflict bool
	var reuseOperationRowID uint64
	err := withXiaocongBillingTx(task.UserId, task.TokenId, func(tx *gorm.DB) error {
		if operationID != "" {
			var op XiaocongBillingOperation
			findErr := tx.Where("user_id = ? AND operation_key = ? AND operation_id = ?", task.UserId, "gateway", operationID).
				Take(&op).Error
			if findErr == nil {
				if op.RequestHash != requestHash {
					stopConflict = true
					return errXiaocongGatewayOperationTxStop
				}
				if op.State == XiaocongBillingOperationStateRejected {
					upd := tx.Model(&XiaocongBillingOperation{}).
						Where("id = ? AND state = ?", op.ID, XiaocongBillingOperationStateRejected).
						Updates(map[string]any{
							"state":        XiaocongBillingOperationStateProcessing,
							"request_hash": requestHash,
							"task_id":      "",
							"error":        "",
							"updated_at":   now,
						})
					if upd.Error != nil {
						return upd.Error
					}
					if upd.RowsAffected != 1 {
						stopExistingID = op.TaskID
						stopOpState = op.State
						return errXiaocongGatewayOperationTxStop
					}
					reuseOperationRowID = op.ID
				} else {
					stopExistingID = op.TaskID
					stopOpState = op.State
					return errXiaocongGatewayOperationTxStop
				}
			} else if !errors.Is(findErr, gorm.ErrRecordNotFound) {
				return findErr
			}
		}

		if err := tx.Create(task).Error; err != nil {
			return err
		}

		if precharge > 0 {
			reserved, err := ReserveXiaocongTokenQuotaTx(tx, task.TokenId, int(precharge), tokenUnlimited)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &xiaocongBillingBusinessStop{reason: "令牌不存在"}
				}
				return err
			}
			if !reserved {
				return ErrXiaocongTokenQuotaInsufficient
			}
			reserved, err = ReserveXiaocongUserQuotaTx(tx, task.UserId, int(precharge))
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &xiaocongBillingBusinessStop{reason: "用户不存在"}
				}
				return err
			}
			if !reserved {
				return ErrXiaocongUserQuotaInsufficient
			}
			if err := insertXiaocongBillingLedgerTx(tx, &XiaocongBillingLedger{
				EventKey:        xiaocongBillingEventKey("gateway", task.ID, "r1:precharge"),
				UserID:          task.UserId,
				TokenID:         task.TokenId,
				Kind:            "gateway_precharge",
				RefType:         "xiaocong_gateway_task",
				RefID:           task.ID,
				Round:           task.BillingRound,
				DeltaUserQuota:  -precharge,
				DeltaTokenQuota: -precharge,
				Detail:          gatewayPrechargeLedgerDetail(task),
			}); err != nil {
				return err
			}
		}

		if operationID != "" {
			if reuseOperationRowID > 0 {
				res := tx.Model(&XiaocongBillingOperation{}).
					Where("id = ? AND state = ?", reuseOperationRowID, XiaocongBillingOperationStateProcessing).
					Updates(map[string]any{
						"state":      XiaocongBillingOperationStateSubmitted,
						"task_id":    task.ID,
						"error":      "",
						"updated_at": common.GetTimestamp(),
					})
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected != 1 {
					return errXiaocongGatewayDuplicateOperation
				}
			} else {
				row := &XiaocongBillingOperation{
					UserID:       task.UserId,
					OperationKey: "gateway",
					OperationID:  operationID,
					RequestHash:  requestHash,
					TaskID:       task.ID,
					State:        XiaocongBillingOperationStateSubmitted,
					CreatedAt:    now,
					UpdatedAt:    now,
				}
				if err := tx.Create(row).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errXiaocongGatewayOperationTxStop) {
			return XiaocongGatewayCreateOutcome{
				ExistingTaskID: stopExistingID,
				OperationState: stopOpState,
				Conflict:       stopConflict,
			}, nil
		}
		// 并发同标识插入撞唯一索引：回查已有登记，按重复请求或冲突处理。
		if operationID != "" {
			if existing, findErr := GetXiaocongBillingOperation(task.UserId, "gateway", operationID); findErr == nil && existing != nil {
				return XiaocongGatewayCreateOutcome{
					ExistingTaskID: existing.TaskID,
					OperationState: existing.State,
					Conflict:       existing.RequestHash != requestHash,
				}, nil
			}
		}
		return outcome, err
	}

	if precharge > 0 {
		syncXiaocongQuotaCacheAfterCommit(task.UserId, task.TokenId, -precharge, -precharge, tokenKey)
	}
	outcome.Task = task
	return outcome, nil
}

// RetryXiaocongGatewayTaskWithReservation 为失败任务开启新一轮：递增轮次、事务内预扣并重置状态。
// 旧轮次预扣未确认退回（precharged / pending_review / settled）时拒绝开启第二笔预扣。
func RetryXiaocongGatewayTaskWithReservation(taskID string, precharge int64, tokenUnlimited bool, tokenKey string) (*XiaocongGatewayTask, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	task, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return nil, err
	}
	if precharge < 0 {
		precharge = 0
	}
	if precharge > 0 {
		if reason := XiaocongAtomicBillingUnavailableReason(); reason != "" {
			return nil, fmt.Errorf("%w: %s", ErrXiaocongBillingModeUnavailable, reason)
		}
	}
	if task.Status != XiaocongGatewayStatusFailed {
		return nil, ErrXiaocongGatewayTaskNotFailed
	}
	switch task.BillingStatus {
	case XiaocongGatewayBillingStatusRefunded, XiaocongGatewayBillingStatusFree, "":
	default:
		return nil, ErrXiaocongGatewayBillingStateConflict
	}
	var newRound int
	err = withXiaocongBillingTx(task.UserId, task.TokenId, func(tx *gorm.DB) error {
		var locked XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&locked).Error; err != nil {
			return err
		}
		if locked.Status != XiaocongGatewayStatusFailed {
			return ErrXiaocongGatewayTaskNotFailed
		}
		switch locked.BillingStatus {
		case XiaocongGatewayBillingStatusRefunded, XiaocongGatewayBillingStatusFree, "":
		default:
			return ErrXiaocongGatewayBillingStateConflict
		}
		oldRound := locked.BillingRound
		nextRound := oldRound + 1
		newBillingStatus := XiaocongGatewayBillingStatusFree
		preConsumed := int64(0)
		if precharge > 0 {
			reserved, err := ReserveXiaocongTokenQuotaTx(tx, locked.TokenId, int(precharge), tokenUnlimited)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &xiaocongBillingBusinessStop{reason: "令牌不存在"}
				}
				return err
			}
			if !reserved {
				return ErrXiaocongTokenQuotaInsufficient
			}
			reserved, err = ReserveXiaocongUserQuotaTx(tx, locked.UserId, int(precharge))
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &xiaocongBillingBusinessStop{reason: "用户不存在"}
				}
				return err
			}
			if !reserved {
				return ErrXiaocongUserQuotaInsufficient
			}
			locked.BillingRound = nextRound
			locked.PreConsumedQuota = precharge
			if err := insertXiaocongBillingLedgerTx(tx, &XiaocongBillingLedger{
				EventKey:        xiaocongBillingEventKey("gateway", locked.ID, fmt.Sprintf("r%d:precharge", nextRound)),
				UserID:          locked.UserId,
				TokenID:         locked.TokenId,
				Kind:            "gateway_precharge",
				RefType:         "xiaocong_gateway_task",
				RefID:           locked.ID,
				Round:           nextRound,
				DeltaUserQuota:  -precharge,
				DeltaTokenQuota: -precharge,
				Detail:          gatewayPrechargeLedgerDetail(&locked),
			}); err != nil {
				return err
			}
			newBillingStatus = XiaocongGatewayBillingStatusPrecharged
			preConsumed = precharge
		}
		now := common.GetTimestamp()
		fields := map[string]any{
			"status":             XiaocongGatewayStatusPending,
			"line_code":          "",
			"remote_task_id":     "",
			"attempts":           0,
			"upstream_request":   "",
			"upstream_response":  "",
			"result":             "",
			"error":              "",
			"attempts_log":       "",
			"finished_at":         0,
			"submit_stage":        "",
			"submit_started_at":   0,
			"submit_finished_at":  0,
			"billing_status":     newBillingStatus,
			"billing_round":      nextRound,
			"billing_error":      "",
			"pre_consumed_quota": preConsumed,
			"quota":              0,
			"updated_at":         now,
		}
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND status = ? AND billing_round = ? AND billing_status IN ?",
				taskID, XiaocongGatewayStatusFailed, oldRound,
				[]string{XiaocongGatewayBillingStatusRefunded, XiaocongGatewayBillingStatusFree, ""}).
			Updates(fields)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		newRound = nextRound
		return nil
	})
	if err != nil {
		if errors.Is(err, errXiaocongConcurrentTerminal) || errors.Is(err, ErrXiaocongGatewayTaskNotFailed) {
			if latest, loadErr := GetXiaocongGatewayTask(taskID); loadErr == nil && latest != nil && latest.Status != XiaocongGatewayStatusFailed {
				return nil, ErrXiaocongGatewayTaskNotFailed
			}
			return nil, ErrXiaocongGatewayBillingStateConflict
		}
		return nil, err
	}
	if newRound > 0 && precharge > 0 {
		syncXiaocongQuotaCacheAfterCommit(task.UserId, task.TokenId, -precharge, -precharge, tokenKey)
	}
	updated, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// settleGatewayPrechargedTx 在事务里完成预扣任务的结算：退回差价、累加用量、唯一流水、待记日志。
func settleGatewayPrechargedTx(tx *gorm.DB, task *XiaocongGatewayTask, round int, actualQuota int64, lineCode string) (string, error) {
	pre := task.PreConsumedQuota
	if pre < 0 {
		pre = 0
	}
	actual := actualQuota
	if actual < 0 {
		actual = 0
	}
	if actual > pre {
		actual = pre
	}
	refund := pre - actual
	if refund > 0 {
		if err := IncreaseXiaocongUserQuotaTx(tx, task.UserId, int(refund)); err != nil {
			return "", &xiaocongBillingBusinessStop{reason: "退回账户额度失败，待核对：" + err.Error()}
		}
		if err := IncreaseXiaocongTokenQuotaTx(tx, task.TokenId, int(refund)); err != nil {
			return "", &xiaocongBillingBusinessStop{reason: "退回令牌额度失败，待核对：" + err.Error()}
		}
	}
	if actual > 0 {
		if err := RecordXiaocongUserUsageTx(tx, task.UserId, int(actual), 1); err != nil {
			return "", &xiaocongBillingBusinessStop{reason: "累加用户用量失败，待核对：" + err.Error()}
		}
	}
	detail, _ := common.Marshal(map[string]any{
		"api_code":            task.ApiCode,
		"line_code":           lineCode,
		"pre_consumed_quota":  pre,
		"actual_quota":        actual,
		"released_quota":      refund,
		"billing_round":       round,
	})
	if err := insertXiaocongBillingLedgerTx(tx, &XiaocongBillingLedger{
		EventKey:        xiaocongBillingEventKey("gateway", task.ID, fmt.Sprintf("r%d:settle", round)),
		UserID:          task.UserId,
		TokenID:         task.TokenId,
		Kind:            "gateway_settle",
		RefType:         "xiaocong_gateway_task",
		RefID:           task.ID,
		Round:           round,
		DeltaUserQuota:  refund,
		DeltaTokenQuota: refund,
		Detail:          string(detail),
	}); err != nil {
		if errors.Is(err, ErrXiaocongBillingDuplicateEvent) {
			return "", &xiaocongBillingBusinessStop{reason: "结算流水已存在但任务未结算，待核对"}
		}
		return "", err
	}
	outboxKey := ""
	if actual > 0 && common.LogConsumeEnabled {
		content := fmt.Sprintf("小葱智能网关任务扣费 · %s · %s", task.ApiCode, lineCode)
		payload := gatewayBillingLogPayload(task, LogTypeConsume, int(actual), content, lineCode, actual)
		eventKey := xiaocongBillingEventKey("gateway", task.ID, fmt.Sprintf("r%d:settle:consume", round))
		if err := insertXiaocongBillingLogEventTx(tx, eventKey, payload); err != nil {
			if errors.Is(err, ErrXiaocongBillingDuplicateEvent) {
				return "", &xiaocongBillingBusinessStop{reason: "结算日志事件重复，待核对"}
			}
			return "", err
		}
		outboxKey = eventKey
	}
	return outboxKey, nil
}

func refundPrechargedGatewayTx(tx *gorm.DB, task *XiaocongGatewayTask, round int) (string, error) {
	pre := task.PreConsumedQuota
	if pre < 0 {
		pre = 0
	}
	outboxKey := ""
	if pre > 0 {
		if err := IncreaseXiaocongUserQuotaTx(tx, task.UserId, int(pre)); err != nil {
			return "", &xiaocongBillingBusinessStop{reason: "退回账户额度失败，待核对：" + err.Error()}
		}
		if err := IncreaseXiaocongTokenQuotaTx(tx, task.TokenId, int(pre)); err != nil {
			return "", &xiaocongBillingBusinessStop{reason: "退回令牌额度失败，待核对：" + err.Error()}
		}
	}
	detail, _ := common.Marshal(map[string]any{
		"api_code":           task.ApiCode,
		"line_code":          task.LineCode,
		"pre_consumed_quota": pre,
		"billing_round":      round,
	})
	if err := insertXiaocongBillingLedgerTx(tx, &XiaocongBillingLedger{
		EventKey:        xiaocongBillingEventKey("gateway", task.ID, fmt.Sprintf("r%d:refund", round)),
		UserID:          task.UserId,
		TokenID:         task.TokenId,
		Kind:            "gateway_refund",
		RefType:         "xiaocong_gateway_task",
		RefID:           task.ID,
		Round:           round,
		DeltaUserQuota:  pre,
		DeltaTokenQuota: pre,
		Detail:          string(detail),
	}); err != nil {
		if errors.Is(err, ErrXiaocongBillingDuplicateEvent) {
			return "", &xiaocongBillingBusinessStop{reason: "退款流水已存在但任务未退款，待核对"}
		}
		return "", err
	}
	if pre > 0 {
		content := fmt.Sprintf("小葱智能网关任务失败退回预扣 · %s", task.ApiCode)
		payload := gatewayBillingLogPayload(task, LogTypeRefund, int(pre), content, task.LineCode, 0)
		eventKey := xiaocongBillingEventKey("gateway", task.ID, fmt.Sprintf("r%d:refund:log", round))
		if err := insertXiaocongBillingLogEventTx(tx, eventKey, payload); err != nil {
			if errors.Is(err, ErrXiaocongBillingDuplicateEvent) {
				return "", &xiaocongBillingBusinessStop{reason: "退款日志事件重复，待核对"}
			}
			return "", err
		}
		outboxKey = eventKey
	}
	return outboxKey, nil
}

func markGatewayTerminalPendingReview(taskID string, round int, status string, fields map[string]any, reason string) (bool, error) {
	update := make(map[string]any, len(fields)+4)
	for k, v := range fields {
		update[k] = v
	}
	update["status"] = status
	update["billing_status"] = XiaocongGatewayBillingStatusPendingReview
	update["billing_error"] = reason
	update["updated_at"] = common.GetTimestamp()
	res := DB.Model(&XiaocongGatewayTask{}).
		Where("id = ? AND billing_round = ? AND status IN ?", taskID, round,
			[]string{XiaocongGatewayStatusPending, XiaocongGatewayStatusRunning}).
		Updates(update)
	return res.RowsAffected == 1, res.Error
}

// MarkXiaocongGatewayTaskPendingReview 把已终态但预扣未确认处理的旧任务列为待人工核对。
func MarkXiaocongGatewayTaskPendingReview(taskID, reason string) error {
	if DB == nil {
		return errors.New("database not initialized")
	}
	res := DB.Model(&XiaocongGatewayTask{}).
		Where("id = ? AND billing_status = ? AND status IN ?", taskID, XiaocongGatewayBillingStatusPrecharged,
			[]string{XiaocongGatewayStatusSuccess, XiaocongGatewayStatusFailed}).
		Updates(map[string]any{
			"billing_status": XiaocongGatewayBillingStatusPendingReview,
			"billing_error":  reason,
			"updated_at":     common.GetTimestamp(),
		})
	return res.Error
}

// FinalizeXiaocongGatewaySuccess 把任务成功终态与财务结算放进同一个主库事务。
func FinalizeXiaocongGatewaySuccess(taskID string, round int, terminalFields map[string]any, actualQuota int64) (XiaocongGatewayFinalizeOutcome, error) {
	var outcome XiaocongGatewayFinalizeOutcome
	if DB == nil {
		return outcome, errors.New("database not initialized")
	}
	current, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return outcome, err
	}
	if current.Status == XiaocongGatewayStatusSuccess || current.Status == XiaocongGatewayStatusFailed {
		outcome.Task = current
		outcome.AlreadyTerminal = true
		return outcome, nil
	}
	if current.BillingRound != round {
		outcome.Task = current
		outcome.AlreadyTerminal = true
		return outcome, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return outcome, err
	}
	var (
		outboxKeys    []string
		pendingReview bool
		pendingReason string
		preConsumed   int64
		cacheRefund   int64
	)
	err = withXiaocongBillingTx(current.UserId, current.TokenId, func(tx *gorm.DB) error {
		var task XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&task).Error; err != nil {
			return err
		}
		if task.BillingRound != round {
			return ErrXiaocongStaleBillingRound
		}
		if task.Status == XiaocongGatewayStatusSuccess || task.Status == XiaocongGatewayStatusFailed {
			return errXiaocongConcurrentTerminal
		}
		fields := make(map[string]any, len(terminalFields)+6)
		for k, v := range terminalFields {
			fields[k] = v
		}
		fields["status"] = XiaocongGatewayStatusSuccess
		fields["updated_at"] = common.GetTimestamp()
		if _, ok := fields["finished_at"]; !ok {
			fields["finished_at"] = common.GetTimestamp()
		}
		lineCode := task.LineCode
		if v, ok := fields["line_code"].(string); ok && strings.TrimSpace(v) != "" {
			lineCode = v
		}
		preConsumed = task.PreConsumedQuota
		switch task.BillingStatus {
		case XiaocongGatewayBillingStatusFree, "":
			fields["quota"] = 0
		case XiaocongGatewayBillingStatusPrecharged:
			actual := actualQuota
			if actual < 0 {
				actual = 0
			}
			if preConsumed >= 0 && actual > preConsumed {
				actual = preConsumed
			}
			key, err := settleGatewayPrechargedTx(tx, &task, round, actual, lineCode)
			if err != nil {
				return err
			}
			if key != "" {
				outboxKeys = append(outboxKeys, key)
			}
			fields["billing_status"] = XiaocongGatewayBillingStatusSettled
			fields["quota"] = actual
			fields["billing_error"] = ""
			cacheRefund = preConsumed - actual
		default:
			// 已结算/已退款/待核对的非终态任务属于矛盾数据，只落终态并标记待核对，不再动钱。
			pendingReview = true
			pendingReason = "任务成功但账务状态异常：" + task.BillingStatus
			fields["billing_status"] = XiaocongGatewayBillingStatusPendingReview
			fields["billing_error"] = pendingReason
			fields["quota"] = 0
		}
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND billing_round = ? AND status IN ?", taskID, round,
				[]string{XiaocongGatewayStatusPending, XiaocongGatewayStatusRunning}).
			Updates(fields)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		return nil
	})
	if err != nil {
		var stop *xiaocongBillingBusinessStop
		if errors.As(err, &stop) {
			stopFields := copyGatewayFields(terminalFields)
			stopFields["status"] = XiaocongGatewayStatusSuccess
			if _, ok := stopFields["finished_at"]; !ok {
				stopFields["finished_at"] = common.GetTimestamp()
			}
			if _, ok := stopFields["billing_error"]; !ok {
				stopFields["billing_error"] = stop.reason
			}
			_, markErr := markGatewayTerminalPendingReview(taskID, round, XiaocongGatewayStatusSuccess, stopFields, stop.reason)
			if markErr != nil {
				common.SysLog(common.LogText("mark gateway success pending review failed: task=%s err=%s", taskID, markErr.Error()))
			}
			outcome.Task, _ = GetXiaocongGatewayTask(taskID)
			outcome.PendingReview = true
			return outcome, markErr
		}
		if errors.Is(err, ErrXiaocongStaleBillingRound) || errors.Is(err, errXiaocongConcurrentTerminal) {
			outcome.Task, _ = GetXiaocongGatewayTask(taskID)
			outcome.AlreadyTerminal = true
			return outcome, nil
		}
		return outcome, err
	}
	outcome.Task, _ = GetXiaocongGatewayTask(taskID)
	outcome.Finalized = true
	outcome.PendingReview = pendingReview
	if common.RedisEnabled && cacheRefund > 0 {
		tokenKey := ""
		if token, tokenErr := GetTokenById(current.TokenId); tokenErr == nil && token != nil {
			tokenKey = token.Key
		}
		syncXiaocongQuotaCacheAfterCommit(current.UserId, current.TokenId, cacheRefund, cacheRefund, tokenKey)
	}
	if len(outboxKeys) > 0 {
		DeliverXiaocongBillingOutboxByKeys(outboxKeys...)
	}
	return outcome, nil
}

// FinalizeXiaocongGatewayFailure 把任务失败终态与全额退款（或待核对）放进同一个主库事务。
func FinalizeXiaocongGatewayFailure(taskID string, round int, terminalFields map[string]any, failureReason string) (XiaocongGatewayFinalizeOutcome, error) {
	var outcome XiaocongGatewayFinalizeOutcome
	if DB == nil {
		return outcome, errors.New("database not initialized")
	}
	current, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return outcome, err
	}
	if current.Status == XiaocongGatewayStatusSuccess || current.Status == XiaocongGatewayStatusFailed {
		outcome.Task = current
		outcome.AlreadyTerminal = true
		return outcome, nil
	}
	if current.BillingRound != round {
		outcome.Task = current
		outcome.AlreadyTerminal = true
		return outcome, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return outcome, err
	}
	var (
		outboxKeys    []string
		pendingReview bool
		preConsumed   int64
		refundedNow   bool
	)
	err = withXiaocongBillingTx(current.UserId, current.TokenId, func(tx *gorm.DB) error {
		var task XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&task).Error; err != nil {
			return err
		}
		if task.BillingRound != round {
			return ErrXiaocongStaleBillingRound
		}
		if task.Status == XiaocongGatewayStatusSuccess || task.Status == XiaocongGatewayStatusFailed {
			return errXiaocongConcurrentTerminal
		}
		fields := copyGatewayFields(terminalFields)
		fields["status"] = XiaocongGatewayStatusFailed
		if strings.TrimSpace(failureReason) != "" {
			fields["error"] = failureReason
		}
		fields["updated_at"] = common.GetTimestamp()
		if _, ok := fields["finished_at"]; !ok {
			fields["finished_at"] = common.GetTimestamp()
		}
		preConsumed = task.PreConsumedQuota
		switch task.BillingStatus {
		case XiaocongGatewayBillingStatusFree, "":
			fields["quota"] = 0
		case XiaocongGatewayBillingStatusPrecharged:
			key, err := refundPrechargedGatewayTx(tx, &task, round)
			if err != nil {
				return err
			}
			if key != "" {
				outboxKeys = append(outboxKeys, key)
			}
			fields["billing_status"] = XiaocongGatewayBillingStatusRefunded
			fields["quota"] = 0
			fields["billing_error"] = ""
			refundedNow = true
		case XiaocongGatewayBillingStatusRefunded:
			// 旧数据补偿：预扣已退但状态未落终态，只补终态不再退一次。
			fields["quota"] = 0
			fields["billing_error"] = ""
		default:
			pendingReview = true
			fields["billing_status"] = XiaocongGatewayBillingStatusPendingReview
			fields["billing_error"] = "任务失败但账务状态异常：" + task.BillingStatus
			fields["quota"] = 0
		}
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND billing_round = ? AND status IN ?", taskID, round,
				[]string{XiaocongGatewayStatusPending, XiaocongGatewayStatusRunning}).
			Updates(fields)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		return nil
	})
	if err != nil {
		var stop *xiaocongBillingBusinessStop
		if errors.As(err, &stop) {
			stopFields := copyGatewayFields(terminalFields)
			stopFields["status"] = XiaocongGatewayStatusFailed
			if strings.TrimSpace(failureReason) != "" {
				stopFields["error"] = failureReason
			}
			if _, ok := stopFields["finished_at"]; !ok {
				stopFields["finished_at"] = common.GetTimestamp()
			}
			_, markErr := markGatewayTerminalPendingReview(taskID, round, XiaocongGatewayStatusFailed, stopFields, stop.reason)
			if markErr != nil {
				common.SysLog(common.LogText("mark gateway failed pending review failed: task=%s err=%s", taskID, markErr.Error()))
			}
			outcome.Task, _ = GetXiaocongGatewayTask(taskID)
			outcome.PendingReview = true
			return outcome, markErr
		}
		if errors.Is(err, ErrXiaocongStaleBillingRound) || errors.Is(err, errXiaocongConcurrentTerminal) {
			outcome.Task, _ = GetXiaocongGatewayTask(taskID)
			outcome.AlreadyTerminal = true
			return outcome, nil
		}
		return outcome, err
	}
	outcome.Task, _ = GetXiaocongGatewayTask(taskID)
	outcome.Finalized = true
	outcome.PendingReview = pendingReview
	if common.RedisEnabled && refundedNow && preConsumed > 0 {
		tokenKey := ""
		if token, tokenErr := GetTokenById(current.TokenId); tokenErr == nil && token != nil {
			tokenKey = token.Key
		}
		syncXiaocongQuotaCacheAfterCommit(current.UserId, current.TokenId, preConsumed, preConsumed, tokenKey)
	}
	if len(outboxKeys) > 0 {
		DeliverXiaocongBillingOutboxByKeys(outboxKeys...)
	}
	return outcome, nil
}

// FinalizeXiaocongGatewaySubmissionPendingReview 把“上游提交结果未知/已受理但原文无法确认”的任务
// 落为 failed + pending_review：保留原预扣与核对记录，不退款、不清零账务、不允许自动开新轮次。
func FinalizeXiaocongGatewaySubmissionPendingReview(taskID string, round int, terminalFields map[string]any, reason string) (XiaocongGatewayFinalizeOutcome, error) {
	var outcome XiaocongGatewayFinalizeOutcome
	if DB == nil {
		return outcome, errors.New("database not initialized")
	}
	current, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return outcome, err
	}
	if current.Status == XiaocongGatewayStatusSuccess || current.Status == XiaocongGatewayStatusFailed {
		outcome.Task = current
		outcome.AlreadyTerminal = true
		outcome.PendingReview = current.BillingStatus == XiaocongGatewayBillingStatusPendingReview
		return outcome, nil
	}
	if current.BillingRound != round {
		outcome.Task = current
		outcome.AlreadyTerminal = true
		return outcome, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return outcome, err
	}
	now := common.GetTimestamp()
	err = withXiaocongBillingTx(current.UserId, current.TokenId, func(tx *gorm.DB) error {
		var task XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&task).Error; err != nil {
			return err
		}
		if task.BillingRound != round {
			return ErrXiaocongStaleBillingRound
		}
		if task.Status == XiaocongGatewayStatusSuccess || task.Status == XiaocongGatewayStatusFailed {
			return errXiaocongConcurrentTerminal
		}
		fields := copyGatewayFields(terminalFields)
		fields["status"] = XiaocongGatewayStatusFailed
		if strings.TrimSpace(reason) != "" {
			fields["error"] = reason
			fields["billing_error"] = reason
		}
		fields["billing_status"] = XiaocongGatewayBillingStatusPendingReview
		fields["submit_stage"] = XiaocongGatewaySubmitStagePendingReview
		if _, ok := fields["submit_finished_at"]; !ok {
			fields["submit_finished_at"] = now
		}
		if _, ok := fields["finished_at"]; !ok {
			fields["finished_at"] = now
		}
		fields["updated_at"] = now
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND billing_round = ? AND status IN ?", taskID, round,
				[]string{XiaocongGatewayStatusPending, XiaocongGatewayStatusRunning}).
			Updates(fields)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrXiaocongStaleBillingRound) || errors.Is(err, errXiaocongConcurrentTerminal) {
			outcome.Task, _ = GetXiaocongGatewayTask(taskID)
			outcome.AlreadyTerminal = true
			outcome.PendingReview = outcome.Task != nil && outcome.Task.BillingStatus == XiaocongGatewayBillingStatusPendingReview
			return outcome, nil
		}
		return outcome, err
	}
	outcome.Task, _ = GetXiaocongGatewayTask(taskID)
	outcome.Finalized = true
	outcome.PendingReview = true
	return outcome, nil
}

// ResolveXiaocongGatewayPendingReview 提供人工核对后的结清/恢复通道：
//   - “rebind”: 人工已核实远端已受理，绑定远端任务号并只续查（不重新提交生成）
//   - “refund”: 人工确认上游未受理，退回预扣（不重提）
//   - “settle”: 人工确认上游已成功，按给定实际额度结算（不重提）
func ResolveXiaocongGatewayPendingReview(taskID, action, remoteTaskID, resultJSON string, actualQuota int64, note string) (*XiaocongGatewayTask, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	task, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return nil, err
	}
	if task.Status != XiaocongGatewayStatusFailed || task.BillingStatus != XiaocongGatewayBillingStatusPendingReview {
		return nil, ErrXiaocongGatewayBillingStateConflict
	}
	action = strings.TrimSpace(strings.ToLower(action))
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	var outboxKeys []string
	var refundDelta int64
	err = withXiaocongBillingTx(task.UserId, task.TokenId, func(tx *gorm.DB) error {
		var locked XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&locked).Error; err != nil {
			return err
		}
		if locked.Status != XiaocongGatewayStatusFailed || locked.BillingStatus != XiaocongGatewayBillingStatusPendingReview {
			return errXiaocongConcurrentTerminal
		}
		fields := map[string]any{"updated_at": now}
		switch action {
		case "rebind":
			remoteID := strings.TrimSpace(remoteTaskID)
			if remoteID == "" {
				return errors.New("人工恢复续查必须提供 remote_task_id")
			}
			fields["status"] = XiaocongGatewayStatusRunning
			fields["remote_task_id"] = remoteID
			fields["submit_stage"] = XiaocongGatewaySubmitStageAccepted
			fields["submit_finished_at"] = now
			fields["finished_at"] = 0
			fields["error"] = ""
			fields["billing_error"] = ""
			if locked.PreConsumedQuota > 0 {
				fields["billing_status"] = XiaocongGatewayBillingStatusPrecharged
			} else {
				fields["billing_status"] = XiaocongGatewayBillingStatusFree
			}
		case "refund":
			if locked.PreConsumedQuota > 0 {
				key, refundErr := refundPrechargedGatewayTx(tx, &locked, locked.BillingRound)
				if refundErr != nil {
					return refundErr
				}
				if key != "" {
					outboxKeys = append(outboxKeys, key)
				}
				refundDelta = locked.PreConsumedQuota
			}
			fields["status"] = XiaocongGatewayStatusFailed
			fields["billing_status"] = XiaocongGatewayBillingStatusRefunded
			fields["billing_error"] = ""
			fields["quota"] = 0
			if strings.TrimSpace(note) != "" {
				fields["error"] = strings.TrimSpace(note)
			}
		case "settle":
			actual := actualQuota
			if actual < 0 {
				actual = 0
			}
			if locked.PreConsumedQuota >= 0 && actual > locked.PreConsumedQuota {
				actual = locked.PreConsumedQuota
			}
			if locked.PreConsumedQuota > 0 {
				key, settleErr := settleGatewayPrechargedTx(tx, &locked, locked.BillingRound, actual, locked.LineCode)
				if settleErr != nil {
					return settleErr
				}
				if key != "" {
					outboxKeys = append(outboxKeys, key)
				}
				refundDelta = locked.PreConsumedQuota - actual
			}
			fields["status"] = XiaocongGatewayStatusSuccess
			fields["billing_status"] = XiaocongGatewayBillingStatusSettled
			fields["billing_error"] = ""
			fields["quota"] = actual
			fields["error"] = ""
			fields["submit_stage"] = XiaocongGatewaySubmitStageAccepted
			if _, ok := fields["finished_at"]; !ok {
				fields["finished_at"] = now
			}
			if strings.TrimSpace(resultJSON) != "" {
				fields["result"] = strings.TrimSpace(resultJSON)
			}
		default:
			return errors.New("不支持的人工核对动作：" + action + "（仅支持 rebind / refund / settle）")
		}
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND status = ? AND billing_status = ?", taskID, XiaocongGatewayStatusFailed, XiaocongGatewayBillingStatusPendingReview).
			Updates(fields)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if refundDelta > 0 && common.RedisEnabled {
		tokenKey := ""
		if token, tokenErr := GetTokenById(task.TokenId); tokenErr == nil && token != nil {
			tokenKey = token.Key
		}
		syncXiaocongQuotaCacheAfterCommit(task.UserId, task.TokenId, refundDelta, refundDelta, tokenKey)
	}
	if len(outboxKeys) > 0 {
		DeliverXiaocongBillingOutboxByKeys(outboxKeys...)
	}
	return GetXiaocongGatewayTask(taskID)
}

func copyGatewayFields(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src)+2)
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// RecoverXiaocongGatewaySuccessSettlement 续办“已收到结果待结算”（legacy: success + precharged），
// 只查本地结果账务，不调用上游生成服务。
func RecoverXiaocongGatewaySuccessSettlement(taskID string, actualQuota int64) (bool, error) {
	if DB == nil {
		return false, errors.New("database not initialized")
	}
	current, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return false, err
	}
	if current.Status != XiaocongGatewayStatusSuccess || current.BillingStatus != XiaocongGatewayBillingStatusPrecharged {
		return false, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return false, err
	}
	var outboxKeys []string
	var settledQuota int64
	round := current.BillingRound
	err = withXiaocongBillingTx(current.UserId, current.TokenId, func(tx *gorm.DB) error {
		var task XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&task).Error; err != nil {
			return err
		}
		if task.Status != XiaocongGatewayStatusSuccess || task.BillingStatus != XiaocongGatewayBillingStatusPrecharged {
			return errXiaocongConcurrentTerminal
		}
		round = task.BillingRound
		actual := actualQuota
		if actual < 0 {
			actual = 0
		}
		if task.PreConsumedQuota >= 0 && actual > task.PreConsumedQuota {
			actual = task.PreConsumedQuota
		}
		key, err := settleGatewayPrechargedTx(tx, &task, round, actual, task.LineCode)
		if err != nil {
			return err
		}
		if key != "" {
			outboxKeys = append(outboxKeys, key)
		}
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND billing_round = ? AND status = ? AND billing_status = ?",
				taskID, round, XiaocongGatewayStatusSuccess, XiaocongGatewayBillingStatusPrecharged).
			Updates(map[string]any{
				"billing_status": XiaocongGatewayBillingStatusSettled,
				"quota":          actual,
				"billing_error":  "",
				"updated_at":     common.GetTimestamp(),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		settledQuota = actual
		return nil
	})
	if err != nil {
		if errors.Is(err, errXiaocongConcurrentTerminal) {
			return false, nil
		}
		var stop *xiaocongBillingBusinessStop
		if errors.As(err, &stop) {
			_ = MarkXiaocongGatewayTaskPendingReview(taskID, stop.reason)
			return false, nil
		}
		return false, err
	}
	if common.RedisEnabled && current.PreConsumedQuota > settledQuota {
		refund := current.PreConsumedQuota - settledQuota
		tokenKey := ""
		if token, tokenErr := GetTokenById(current.TokenId); tokenErr == nil && token != nil {
			tokenKey = token.Key
		}
		syncXiaocongQuotaCacheAfterCommit(current.UserId, current.TokenId, refund, refund, tokenKey)
	}
	if len(outboxKeys) > 0 {
		DeliverXiaocongBillingOutboxByKeys(outboxKeys...)
	}
	return true, nil
}

// RecoverXiaocongGatewayFailureRefund 续办“失败待退款”（legacy: failed + precharged），
// 只退本地预扣，不调用上游生成服务。
func RecoverXiaocongGatewayFailureRefund(taskID string) (bool, error) {
	if DB == nil {
		return false, errors.New("database not initialized")
	}
	current, err := GetXiaocongGatewayTask(taskID)
	if err != nil {
		return false, err
	}
	if current.Status != XiaocongGatewayStatusFailed || current.BillingStatus != XiaocongGatewayBillingStatusPrecharged {
		return false, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return false, err
	}
	var outboxKeys []string
	err = withXiaocongBillingTx(current.UserId, current.TokenId, func(tx *gorm.DB) error {
		var task XiaocongGatewayTask
		if err := lockForUpdate(tx).Where("id = ?", taskID).Take(&task).Error; err != nil {
			return err
		}
		if task.Status != XiaocongGatewayStatusFailed || task.BillingStatus != XiaocongGatewayBillingStatusPrecharged {
			return errXiaocongConcurrentTerminal
		}
		key, err := refundPrechargedGatewayTx(tx, &task, task.BillingRound)
		if err != nil {
			return err
		}
		if key != "" {
			outboxKeys = append(outboxKeys, key)
		}
		res := tx.Model(&XiaocongGatewayTask{}).
			Where("id = ? AND billing_round = ? AND status = ? AND billing_status = ?",
				taskID, task.BillingRound, XiaocongGatewayStatusFailed, XiaocongGatewayBillingStatusPrecharged).
			Updates(map[string]any{
				"billing_status": XiaocongGatewayBillingStatusRefunded,
				"quota":          0,
				"billing_error":  "",
				"updated_at":     common.GetTimestamp(),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errXiaocongConcurrentTerminal) {
			return false, nil
		}
		var stop *xiaocongBillingBusinessStop
		if errors.As(err, &stop) {
			_ = MarkXiaocongGatewayTaskPendingReview(taskID, stop.reason)
			return false, nil
		}
		return false, err
	}
	if common.RedisEnabled && current.PreConsumedQuota > 0 {
		tokenKey := ""
		if token, tokenErr := GetTokenById(current.TokenId); tokenErr == nil && token != nil {
			tokenKey = token.Key
		}
		syncXiaocongQuotaCacheAfterCommit(current.UserId, current.TokenId, current.PreConsumedQuota, current.PreConsumedQuota, tokenKey)
	}
	if len(outboxKeys) > 0 {
		DeliverXiaocongBillingOutboxByKeys(outboxKeys...)
	}
	return true, nil
}