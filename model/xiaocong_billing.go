package model

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// xiaocongBillingEventKey 生成稳定且不超过 64 字符的账单事件键（Log.RequestId 列宽 64）。
// 同一业务对象 + 动作永远得到同一键，重复投递/补写不会重复入账或重复写日志。
func xiaocongBillingEventKey(scope, ref, action string) string {
	sum := sha256.Sum256([]byte(ref + "|" + action))
	return "xcy:" + scope + ":" + hex.EncodeToString(sum[:16])
}

// ---------------------------------------------------------------------------
// 小葱计费统一事务层（A1 / A2）
//
// 设计约束：
//  1. 所有余额变更、任务状态、唯一流水、待记日志事件都在主库同一个事务里完成，
//     每一步检查 RowsAffected；任一步失败整体回滚。
//  2. 事务内不调用旧方法（TryReserveUserQuota / DecreaseUserQuota / DecreaseTokenQuota /
//     addNewRecord 等），这些方法仍会写全局 DB、先动 Redis 缓存或走内存批量队列。
//  3. 其他消费路径尚未落库的批量增量（BatchUpdateEnabled）先排干并在同一事务内结清，
//     失败时放回队列；已提交的余额在提交后再同步缓存（仅在 Redis 模式下用于退款/恢复，
//     新扣费在 Redis 模式下直接拒绝，避免两套余额真相并行）。
//  4. 日志走主库 outbox（稳定唯一键），提交后投递到 LOG_DB；重复投递只补日志不重复入账。
// ---------------------------------------------------------------------------

const (
	XiaocongTaskChargeStatePending       = "pending"
	XiaocongTaskChargeStateSettled       = "settled"
	XiaocongTaskChargeStatePendingReview = "pending_review"
	XiaocongTaskChargeStateZero          = "zero"

	XiaocongBillingOperationStateProcessing    = "processing"
	XiaocongBillingOperationStateSubmitted     = "submitted"
	XiaocongBillingOperationStateRejected      = "rejected"
	XiaocongBillingOperationStatePendingReview = "pending_review"

	XiaocongBillingOutboxStatusPending    = "pending"
	XiaocongBillingOutboxStatusDelivering = "delivering"
	XiaocongBillingOutboxStatusDelivered  = "delivered"

	xiaocongBillingOutboxDeliveringStaleSec = 300
	xiaocongBillingOperationStaleSec        = 600
)

var (
	ErrXiaocongBillingModeUnavailable     = errors.New("xiaocong atomic billing unavailable in current runtime mode")
	ErrXiaocongBillingDuplicateEvent      = errors.New("duplicate xiaocong billing ledger event")
	ErrXiaocongBillingOperationConflict   = errors.New("operation_id already used with different request parameters")
	ErrXiaocongStaleBillingRound          = errors.New("stale xiaocong billing round")
	ErrXiaocongGatewayBillingReview       = errors.New("xiaocong gateway billing requires manual review")
	ErrXiaocongTokenQuotaInsufficient     = errors.New("令牌剩余额度不足")
	ErrXiaocongUserQuotaInsufficient      = errors.New("账户剩余额度不足")
	errXiaocongChargeAlreadySettled       = errors.New("xiaocong task charge already settled")
	errXiaocongChargePendingReview        = errors.New("xiaocong task charge pending review")
	errXiaocongConcurrentTerminal         = errors.New("xiaocong task already reached terminal state")
)

type xiaocongBillingBusinessStop struct {
	reason string
}

func (e *xiaocongBillingBusinessStop) Error() string {
	return e.reason
}

// XiaocongTaskCharge 对应既有 xiaocong_task_charges（按秒计费登记与结算表）。
// 兼容旧表：新增列为增量 AddColumn，不改旧列类型（旧库 created_at 可能为 timestamptz）。
type XiaocongTaskCharge struct {
	TaskID       string  `json:"task_id" gorm:"column:task_id;type:varchar(191);primaryKey"`
	UserID       int     `json:"user_id" gorm:"column:user_id;not null;default:0"`
	TokenID      int     `json:"token_id" gorm:"column:token_id;not null;default:0"`
	Kind         string  `json:"kind" gorm:"column:kind;type:varchar(64);not null;default:''"`
	ModelName    string  `json:"model_name" gorm:"column:model_name;type:varchar(128);not null;default:''"`
	Seconds      float64 `json:"seconds" gorm:"column:seconds;not null;default:0"`
	Quota        int64   `json:"quota" gorm:"column:quota;not null;default:0"`
	Charged      bool    `json:"charged" gorm:"column:charged;not null"`
	BillingState string  `json:"billing_state" gorm:"column:billing_state;type:varchar(24);not null;default:''"`
	Rate         int64   `json:"rate" gorm:"column:rate;not null;default:0"`
	OperationID  string  `json:"operation_id" gorm:"column:operation_id;type:varchar(128);not null;default:''"`
	BillingError string  `json:"billing_error" gorm:"column:billing_error;type:text"`
	// CreatedAt 只用于新建表；旧表读取时不查询该列，避免 timestamptz 与 bigint 的扫描差异。
	CreatedAt int64 `json:"-" gorm:"column:created_at;not null;default:0"`
}

func (XiaocongTaskCharge) TableName() string {
	return "xiaocong_task_charges"
}

// XiaocongBillingLedger 是唯一计费流水，event_key 全局唯一，重复事件由唯一索引拒绝。
type XiaocongBillingLedger struct {
	ID              uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	EventKey        string `json:"event_key" gorm:"type:varchar(191);uniqueIndex;not null"`
	UserID          int    `json:"user_id" gorm:"index;not null;default:0"`
	TokenID         int    `json:"token_id" gorm:"not null;default:0"`
	Kind            string `json:"kind" gorm:"type:varchar(40);index;not null;default:''"`
	RefType         string `json:"ref_type" gorm:"type:varchar(32);not null;default:''"`
	RefID           string `json:"ref_id" gorm:"type:varchar(191);index;not null;default:''"`
	Round           int    `json:"round" gorm:"not null;default:0"`
	DeltaUserQuota  int64  `json:"delta_user_quota" gorm:"not null;default:0"`
	DeltaTokenQuota int64  `json:"delta_token_quota" gorm:"not null;default:0"`
	Detail          string `json:"detail" gorm:"type:text"`
	CreatedAt       int64  `json:"created_at" gorm:"index;not null;default:0"`
}

func (XiaocongBillingLedger) TableName() string {
	return "xiaocong_billing_ledgers"
}

// XiaocongBillingOutbox 保存待写入消费日志库的事件，提交后投递，失败可重启续办。
type XiaocongBillingOutbox struct {
	ID          uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	EventKey    string `json:"event_key" gorm:"type:varchar(191);uniqueIndex;not null"`
	Status      string `json:"status" gorm:"type:varchar(16);index;not null;default:'pending'"`
	Payload     string `json:"payload" gorm:"type:text"`
	Attempts    int    `json:"attempts" gorm:"not null;default:0"`
	LastError   string `json:"last_error" gorm:"type:text"`
	CreatedAt   int64  `json:"created_at" gorm:"index;not null;default:0"`
	UpdatedAt   int64  `json:"updated_at" gorm:"not null;default:0"`
	DeliveredAt int64  `json:"delivered_at" gorm:"not null;default:0"`
}

func (XiaocongBillingOutbox) TableName() string {
	return "xiaocong_billing_outbox"
}

// XiaocongBillingOperation 登记可选操作标识（operation_id），在请求上游前占位，
// 用于防重复提交与安全找回已有任务。
type XiaocongBillingOperation struct {
	ID           uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	UserID       int    `json:"user_id" gorm:"not null;uniqueIndex:idx_xcy_billing_op_user_key"`
	OperationKey string `json:"operation_key" gorm:"type:varchar(64);not null;uniqueIndex:idx_xcy_billing_op_user_key"`
	OperationID  string `json:"operation_id" gorm:"type:varchar(128);not null;uniqueIndex:idx_xcy_billing_op_user_key"`
	RequestHash  string `json:"request_hash" gorm:"type:varchar(64);not null;default:''"`
	TaskID       string `json:"task_id" gorm:"type:varchar(191);index;not null;default:''"`
	State        string `json:"state" gorm:"type:varchar(24);index;not null;default:''"`
	Error        string `json:"error" gorm:"type:text"`
	CreatedAt    int64  `json:"created_at" gorm:"not null;default:0"`
	UpdatedAt    int64  `json:"updated_at" gorm:"not null;default:0"`
}

func (XiaocongBillingOperation) TableName() string {
	return "xiaocong_billing_operations"
}

// XiaocongBillingLogPayload 是 outbox 中保存的日志写入参数；投递时按当前用户/令牌名
// 组装 Log，RequestId 固定使用事件的唯一键以保证补写幂等。
type XiaocongBillingLogPayload struct {
	UserID    int    `json:"user_id"`
	TokenID   int    `json:"token_id"`
	LogType   int    `json:"log_type"`
	ModelName string `json:"model_name"`
	Quota     int    `json:"quota"`
	Content   string `json:"content"`
	Other     string `json:"other"`
	Group     string `json:"group,omitempty"`
	NodeName  string `json:"node_name,omitempty"`
}

// ---------------------------------------------------------------------------
// 迁移与运行模式
// ---------------------------------------------------------------------------

var (
	xiaocongBillingTableMu  sync.Mutex
	xiaocongBillingReadyDBs sync.Map
)

// migrateXiaocongTaskChargesTable 增量迁移既有 xiaocong_task_charges 表：
// 旧表已存在时只 AddColumn 缺失的新列，不修改旧列类型；新库则直接建表。
func migrateXiaocongTaskChargesTable() error {
	if DB == nil {
		return nil
	}
	return ensureXiaocongTaskChargesTableOn(DB)
}

func ensureXiaocongTaskChargesTableOn(db *gorm.DB) error {
	if db == nil {
		return errors.New("database not initialized")
	}
	migrator := db.Migrator()
	if !migrator.HasTable(&XiaocongTaskCharge{}) {
		return migrator.CreateTable(&XiaocongTaskCharge{})
	}
	for _, field := range []string{"BillingState", "Rate", "OperationID", "BillingError"} {
		if migrator.HasColumn(&XiaocongTaskCharge{}, field) {
			continue
		}
		if err := migrator.AddColumn(&XiaocongTaskCharge{}, field); err != nil {
			return err
		}
	}
	return nil
}

// ensureXiaocongBillingTables 在启动迁移已执行的环境中只做一次探测；
// 对未跑迁移的旧库/测试库按需补齐新表与 xiaocong_task_charges 的新增列。
func ensureXiaocongBillingTables(db *gorm.DB) error {
	if db == nil {
		return errors.New("database not initialized")
	}
	if _, ok := xiaocongBillingReadyDBs.Load(db); ok {
		return nil
	}
	xiaocongBillingTableMu.Lock()
	defer xiaocongBillingTableMu.Unlock()
	if _, ok := xiaocongBillingReadyDBs.Load(db); ok {
		return nil
	}
	if err := db.AutoMigrate(&XiaocongBillingLedger{}, &XiaocongBillingOutbox{}, &XiaocongBillingOperation{}); err != nil {
		return err
	}
	if err := ensureXiaocongTaskChargesTableOn(db); err != nil {
		return err
	}
	xiaocongBillingReadyDBs.Store(db, struct{}{})
	return nil
}

// XiaocongAtomicBillingUnavailableReason 返回新原子计费入口不可用的原因。
// 运行模式无法保证共用余额一致时返回非空字符串，由调用方对受影响的新付费操作
// 返回明确不可用（保留查询与历史账本），不并行启用两套扣款。
//
// 部署/启用条件（不要为了方便删除这里的拦截，也不要直接改线上 Redis 配置）：
//  1. 允许启用新原子计费模式的前提是 common.RedisEnabled == false，即部署环境不设置
//     REDIS_CONN_STRING、BATCH_UPDATE_ENABLED=false。仓库自带 docker-compose.yml /
//     docker-compose.dev.yml 默认即为该收费安全模式；如追加 docker-compose.redis-cache.yml
//     或 docker-compose.dev.redis-cache.yml 启用 Redis，则会走“拦截”分支；
//     部署步骤与模式选择见 docs/xiaocong-billing-deployment.md；
//  2. 原子计费依赖主库事务（withXiaocongBillingTx）对用户/令牌余额行加锁、写唯一流水与 outbox，
//     所有共享同一用户/令牌的扣费/退款路径都必须回到主库读写；仅给部分入口开启原子计费、
//     其它入口仍用 Redis 缓存余额/批量异步回写属于不支持的混合模式：缓存里的旧余额会覆盖或
//     绕过数据库扣减，预扣与退款无法保证一致，必须先解决缓存与数据库双写一致性再合并；
//  3. 受影响入口（Redis 启用时均返回明确不可用，不并行扣款）：
//     - 小葱智能网关提交/重试/失败退款恢复（CreateXiaocongGatewayTaskWithReservation、
//       RetryXiaocongGatewayTaskWithReservation、gateway pending-review 人工结清）；
//     - IndexTTS / ComfyUI 按秒计费入口（PostXiaocongIndexTTS、PostXiaocongComfyRun、
//       xiaocongBillTask / SettleXiaocongTaskCharge）；
//     - 普通查询、历史账本、素材同步、非小葱接口不受该限制。
//     对账接口 /api/xiaocong/gateway/billing/reconciliation 的 atomic_billing_unavailable
//     字段会返回当前原因，便于部署时先确认模式。
func XiaocongAtomicBillingUnavailableReason() string {
	if common.RedisEnabled {
		return "当前运行模式启用了 Redis 缓存余额（共用余额由缓存异步记账），新的原子计费入口暂不可用；已保留查询与历史账本，请关闭 REDIS_CONN_STRING 后再提交付费任务"
	}
	return ""
}

// ---------------------------------------------------------------------------
// 批量写入队列排干（其他消费路径的未入库变化）
// ---------------------------------------------------------------------------

type xiaocongPendingBatchDeltas struct {
	userQuota    int
	userUsed     int
	userRequests int
	tokenQuota   int
}

func takeXiaocongBatchStoreDelta(type_ int, id int) int {
	if id == 0 {
		return 0
	}
	batchUpdateLocks[type_].Lock()
	defer batchUpdateLocks[type_].Unlock()
	value := batchUpdateStores[type_][id]
	if value != 0 {
		delete(batchUpdateStores[type_], id)
	}
	return value
}

// drainXiaocongPendingBatchDeltas 在 batchFlushMu 保护下取走指定用户/令牌的待落库增量。
// 提交失败时由 release(false) 放回队列，保证不丢账。
func drainXiaocongPendingBatchDeltas(userID, tokenID int) (deltas xiaocongPendingBatchDeltas, release func(commit bool)) {
	if !common.BatchUpdateEnabled {
		return deltas, func(bool) {}
	}
	batchFlushMu.Lock()
	deltas = xiaocongPendingBatchDeltas{
		userQuota:    takeXiaocongBatchStoreDelta(BatchUpdateTypeUserQuota, userID),
		userUsed:     takeXiaocongBatchStoreDelta(BatchUpdateTypeUsedQuota, userID),
		userRequests: takeXiaocongBatchStoreDelta(BatchUpdateTypeRequestCount, userID),
		tokenQuota:   takeXiaocongBatchStoreDelta(BatchUpdateTypeTokenQuota, tokenID),
	}
	release = func(commit bool) {
		if !commit {
			if deltas.userQuota != 0 {
				addNewRecord(BatchUpdateTypeUserQuota, userID, deltas.userQuota)
			}
			if deltas.userUsed != 0 {
				addNewRecord(BatchUpdateTypeUsedQuota, userID, deltas.userUsed)
			}
			if deltas.userRequests != 0 {
				addNewRecord(BatchUpdateTypeRequestCount, userID, deltas.userRequests)
			}
			if deltas.tokenQuota != 0 {
				addNewRecord(BatchUpdateTypeTokenQuota, tokenID, deltas.tokenQuota)
			}
		}
		batchFlushMu.Unlock()
	}
	return deltas, release
}

func applyXiaocongPendingBatchDeltasTx(tx *gorm.DB, userID, tokenID int, deltas xiaocongPendingBatchDeltas) error {
	if deltas.userQuota != 0 || deltas.userUsed != 0 || deltas.userRequests != 0 {
		res := tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
			"quota":         gorm.Expr("quota + ?", deltas.userQuota),
			"used_quota":    gorm.Expr("used_quota + ?", deltas.userUsed),
			"request_count": gorm.Expr("request_count + ?", deltas.userRequests),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
	}
	if deltas.tokenQuota != 0 {
		res := tx.Model(&Token{}).Where("id = ?", tokenID).Updates(map[string]any{
			"remain_quota":  gorm.Expr("remain_quota + ?", deltas.tokenQuota),
			"used_quota":    gorm.Expr("used_quota - ?", deltas.tokenQuota),
			"accessed_time": common.GetTimestamp(),
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
	}
	return nil
}

// withXiaocongBillingTx 在排干批量增量、补齐计费表后执行单个主库事务。
func withXiaocongBillingTx(userID, tokenID int, fn func(tx *gorm.DB) error) error {
	if DB == nil {
		return errors.New("database not initialized")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return err
	}
	deltas, release := drainXiaocongPendingBatchDeltas(userID, tokenID)
	committed := false
	defer func() { release(committed) }()
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := applyXiaocongPendingBatchDeltasTx(tx, userID, tokenID, deltas); err != nil {
			return err
		}
		return fn(tx)
	})
	if err == nil {
		committed = true
	}
	return err
}

// ---------------------------------------------------------------------------
// 接收同一 tx 的余额方法（逐项检查 RowsAffected）
// ---------------------------------------------------------------------------

// ReserveXiaocongUserQuotaTx 条件扣减用户余额；余额不足返回 false,nil。
func ReserveXiaocongUserQuotaTx(tx *gorm.DB, userID, amount int) (bool, error) {
	if amount < 0 {
		return false, errors.New("quota cannot be negative")
	}
	if amount == 0 {
		return true, nil
	}
	res := tx.Model(&User{}).
		Where("id = ? AND quota >= ?", userID, amount).
		Update("quota", gorm.Expr("quota - ?", amount))
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 1 {
		return true, nil
	}
	var count int64
	if err := tx.Model(&User{}).Where("id = ?", userID).Count(&count).Error; err != nil {
		return false, err
	}
	if count == 0 {
		return false, gorm.ErrRecordNotFound
	}
	return false, nil
}

// ReserveXiaocongTokenQuotaTx 扣减令牌额度。
// 受限令牌按余额条件更新；无限额度令牌只更新 remain/used 记账（与 TryReserveTokenQuota 一致）。
func ReserveXiaocongTokenQuotaTx(tx *gorm.DB, tokenID, amount int, unlimited bool) (bool, error) {
	if amount < 0 {
		return false, errors.New("quota cannot be negative")
	}
	if amount == 0 {
		return true, nil
	}
	updates := map[string]any{
		"remain_quota":  gorm.Expr("remain_quota - ?", amount),
		"used_quota":    gorm.Expr("used_quota + ?", amount),
		"accessed_time": common.GetTimestamp(),
	}
	query := tx.Model(&Token{}).Where("id = ?", tokenID)
	if !unlimited {
		query = query.Where("remain_quota >= ?", amount)
	}
	res := query.Updates(updates)
	if res.Error != nil {
		return false, res.Error
	}
	if res.RowsAffected == 1 {
		return true, nil
	}
	var count int64
	if err := tx.Model(&Token{}).Where("id = ?", tokenID).Count(&count).Error; err != nil {
		return false, err
	}
	if count == 0 {
		return false, gorm.ErrRecordNotFound
	}
	return false, nil
}

// IncreaseXiaocongUserQuotaTx 退回/增加用户余额，带钱包上限保护。
func IncreaseXiaocongUserQuotaTx(tx *gorm.DB, userID, amount int) error {
	if amount < 0 {
		return errors.New("quota cannot be negative")
	}
	if amount == 0 {
		return nil
	}
	if err := common.ValidateWalletQuota(amount); err != nil {
		return ErrWalletQuotaLimitExceeded
	}
	res := tx.Model(&User{}).
		Where("id = ? AND quota <= ?", userID, common.MaxWalletQuota-amount).
		Update("quota", gorm.Expr("quota + ?", amount))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		return nil
	}
	var count int64
	if err := tx.Model(&User{}).Where("id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return gorm.ErrRecordNotFound
	}
	return ErrWalletQuotaLimitExceeded
}

// IncreaseXiaocongTokenQuotaTx 退回令牌额度（同步扣减 used_quota 记账）。
func IncreaseXiaocongTokenQuotaTx(tx *gorm.DB, tokenID, amount int) error {
	if amount < 0 {
		return errors.New("quota cannot be negative")
	}
	if amount == 0 {
		return nil
	}
	res := tx.Model(&Token{}).Where("id = ?", tokenID).Updates(map[string]any{
		"remain_quota":  gorm.Expr("remain_quota + ?", amount),
		"used_quota":    gorm.Expr("used_quota - ?", amount),
		"accessed_time": common.GetTimestamp(),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// RecordXiaocongUserUsageTx 累加用户已用额度与请求数。
func RecordXiaocongUserUsageTx(tx *gorm.DB, userID, usedQuota, requestCount int) error {
	if usedQuota == 0 && requestCount == 0 {
		return nil
	}
	res := tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
		"used_quota":    gorm.Expr("used_quota + ?", usedQuota),
		"request_count": gorm.Expr("request_count + ?", requestCount),
	})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// syncXiaocongQuotaCacheAfterCommit 在主库提交后把余额变化同步到缓存（仅退款/恢复路径会走到）。
// 缓存 hash 不存在时跳过，下次水合会直接从已提交的主库读取，避免旧缓存覆盖已提交额度。
func syncXiaocongQuotaCacheAfterCommit(userID, tokenID int, userDelta, tokenDelta int64, tokenKey string) {
	if !common.RedisEnabled {
		return
	}
	if userDelta != 0 && userID > 0 {
		if _, err := cacheApplyUserQuotaDelta(userID, userDelta); err != nil {
			common.SysLog(common.LogText("sync xiaocong user quota cache failed: user=%d delta=%d err=%s", userID, userDelta, err.Error()))
		}
	}
	if tokenDelta != 0 && tokenID > 0 && strings.TrimSpace(tokenKey) != "" {
		if _, err := cacheApplyTokenQuotaDelta(tokenID, tokenKey, tokenDelta); err != nil {
			common.SysLog(common.LogText("sync xiaocong token quota cache failed: token=%d delta=%d err=%s", tokenID, tokenDelta, err.Error()))
		}
	}
}

// ---------------------------------------------------------------------------
// 唯一流水与 outbox
// ---------------------------------------------------------------------------

func insertXiaocongBillingLedgerTx(tx *gorm.DB, row *XiaocongBillingLedger) error {
	if row.CreatedAt == 0 {
		row.CreatedAt = common.GetTimestamp()
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrXiaocongBillingDuplicateEvent
	}
	return nil
}

func insertXiaocongBillingLogEventTx(tx *gorm.DB, eventKey string, payload XiaocongBillingLogPayload) error {
	raw, err := common.Marshal(payload)
	if err != nil {
		return err
	}
	now := common.GetTimestamp()
	row := &XiaocongBillingOutbox{
		EventKey:  eventKey,
		Status:    XiaocongBillingOutboxStatusPending,
		Payload:   string(raw),
		CreatedAt: now,
		UpdatedAt: now,
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrXiaocongBillingDuplicateEvent
	}
	return nil
}

// DeliverXiaocongBillingOutboxByKeys 在提交后立即尝试投递指定事件（失败留给重启/定时补写）。
func DeliverXiaocongBillingOutboxByKeys(keys ...string) {
	if len(keys) == 0 || DB == nil || LOG_DB == nil {
		return
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		common.SysLog(common.LogText("deliver xiaocong billing outbox skipped: %s", err.Error()))
		return
	}
	filtered := make([]string, 0, len(keys))
	for _, key := range keys {
		if strings.TrimSpace(key) != "" {
			filtered = append(filtered, key)
		}
	}
	if len(filtered) == 0 {
		return
	}
	var rows []*XiaocongBillingOutbox
	if err := DB.Where("event_key IN ? AND status <> ?", filtered, XiaocongBillingOutboxStatusDelivered).
		Order("id asc").Find(&rows).Error; err != nil {
		common.SysLog(common.LogText("load xiaocong billing outbox failed: %s", err.Error()))
		return
	}
	for _, row := range rows {
		if err := deliverXiaocongBillingOutboxRow(row); err != nil {
			common.SysLog(common.LogText("deliver xiaocong billing outbox event failed: key=%s err=%s", row.EventKey, err.Error()))
		}
	}
}

// DeliverPendingXiaocongBillingOutbox 补写待投递日志事件，返回本次成功数与剩余待处理数。
func DeliverPendingXiaocongBillingOutbox(limit int) (delivered int, pending int64, err error) {
	if DB == nil || LOG_DB == nil {
		return 0, 0, errors.New("database not initialized")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return 0, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	now := common.GetTimestamp()
	staleBefore := now - xiaocongBillingOutboxDeliveringStaleSec
	_ = DB.Model(&XiaocongBillingOutbox{}).
		Where("status = ? AND updated_at < ?", XiaocongBillingOutboxStatusDelivering, staleBefore).
		Updates(map[string]any{"status": XiaocongBillingOutboxStatusPending, "updated_at": now}).Error

	var rows []*XiaocongBillingOutbox
	if err = DB.Where("status = ?", XiaocongBillingOutboxStatusPending).
		Order("id asc").Limit(limit).Find(&rows).Error; err != nil {
		return 0, 0, err
	}
	for _, row := range rows {
		if deliverErr := deliverXiaocongBillingOutboxRow(row); deliverErr == nil {
			delivered++
		}
	}
	if err = DB.Model(&XiaocongBillingOutbox{}).
		Where("status <> ?", XiaocongBillingOutboxStatusDelivered).
		Count(&pending).Error; err != nil {
		return delivered, 0, err
	}
	return delivered, pending, nil
}

func deliverXiaocongBillingOutboxRow(row *XiaocongBillingOutbox) error {
	if row == nil || row.ID == 0 {
		return nil
	}
	now := common.GetTimestamp()
	claim := DB.Model(&XiaocongBillingOutbox{}).
		Where("id = ? AND status = ?", row.ID, XiaocongBillingOutboxStatusPending).
		Updates(map[string]any{
			"status":     XiaocongBillingOutboxStatusDelivering,
			"attempts":   gorm.Expr("attempts + 1"),
			"updated_at": now,
		})
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected != 1 {
		return nil
	}
	markPending := func(reason string) {
		_ = DB.Model(&XiaocongBillingOutbox{}).Where("id = ?", row.ID).Updates(map[string]any{
			"status":     XiaocongBillingOutboxStatusPending,
			"last_error": reason,
			"updated_at": common.GetTimestamp(),
		}).Error
	}
	var payload XiaocongBillingLogPayload
	if err := common.Unmarshal([]byte(row.Payload), &payload); err != nil {
		markPending("解析日志事件失败：" + err.Error())
		return err
	}
	var existing int64
	if err := LOG_DB.Model(&Log{}).Where("request_id = ?", row.EventKey).Count(&existing).Error; err != nil {
		markPending("查询日志是否已写入失败：" + err.Error())
		return err
	}
	if existing == 0 {
		username, _ := GetUsernameById(payload.UserID, false)
		tokenName := ""
		if payload.TokenID > 0 {
			if token, err := GetTokenById(payload.TokenID); err == nil && token != nil {
				tokenName = token.Name
			}
		}
		createdAt := common.GetTimestamp()
		log := &Log{
			UserId:    payload.UserID,
			Username:  username,
			CreatedAt: createdAt,
			Type:      payload.LogType,
			Content:   payload.Content,
			TokenName: tokenName,
			ModelName: payload.ModelName,
			Quota:     payload.Quota,
			TokenId:   payload.TokenID,
			Group:     payload.Group,
			Other:     payload.Other,
			RequestId: row.EventKey,
		}
		if err := LOG_DB.Create(log).Error; err != nil {
			markPending("写入日志失败：" + err.Error())
			return err
		}
		if payload.LogType == LogTypeConsume && common.DataExportEnabled {
			nodeName := payload.NodeName
			if nodeName == "" {
				nodeName = common.NodeName
			}
			LogQuotaData(QuotaDataLogParams{
				UserID:    payload.UserID,
				Username:  username,
				ModelName: payload.ModelName,
				Quota:     payload.Quota,
				CreatedAt: createdAt,
				UseGroup:  payload.Group,
				TokenID:   payload.TokenID,
				NodeName:  nodeName,
			})
		}
	}
	doneAt := common.GetTimestamp()
	return DB.Model(&XiaocongBillingOutbox{}).Where("id = ?", row.ID).Updates(map[string]any{
		"status":       XiaocongBillingOutboxStatusDelivered,
		"delivered_at": doneAt,
		"updated_at":   doneAt,
		"last_error":   "",
	}).Error
}

// ---------------------------------------------------------------------------
// 操作标识（operation_id）防重复提交
// ---------------------------------------------------------------------------

func GetXiaocongBillingOperation(userID int, operationKey, operationID string) (*XiaocongBillingOperation, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return nil, err
	}
	var op XiaocongBillingOperation
	err := DB.Where("user_id = ? AND operation_key = ? AND operation_id = ?", userID, operationKey, operationID).
		Take(&op).Error
	if err != nil {
		return nil, err
	}
	return &op, nil
}

// RegisterXiaocongBillingOperation 登记操作标识。返回 created=true 表示本次拿到执行权；
// created=false 时返回已存在的登记（由调用方按同参/异参分别处理）。
func RegisterXiaocongBillingOperation(userID int, operationKey, operationID, requestHash string) (op *XiaocongBillingOperation, created bool, conflict bool, err error) {
	if DB == nil {
		return nil, false, false, errors.New("database not initialized")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return nil, false, false, err
	}
	operationKey = strings.TrimSpace(operationKey)
	operationID = strings.TrimSpace(operationID)
	for attempt := 0; attempt < 2; attempt++ {
		existing, findErr := GetXiaocongBillingOperation(userID, operationKey, operationID)
		if findErr == nil && existing != nil {
			if existing.RequestHash != requestHash {
				return existing, false, true, nil
			}
			if existing.State == XiaocongBillingOperationStateRejected {
				now := common.GetTimestamp()
				res := DB.Model(&XiaocongBillingOperation{}).
					Where("id = ? AND state = ?", existing.ID, XiaocongBillingOperationStateRejected).
					Updates(map[string]any{
						"state":        XiaocongBillingOperationStateProcessing,
						"request_hash": requestHash,
						"task_id":      "",
						"error":        "",
						"updated_at":   now,
					})
				if res.Error != nil {
					return nil, false, false, res.Error
				}
				if res.RowsAffected == 1 {
					existing.State = XiaocongBillingOperationStateProcessing
					existing.RequestHash = requestHash
					existing.TaskID = ""
					existing.Error = ""
					existing.UpdatedAt = now
					return existing, true, false, nil
				}
				continue
			}
			return existing, false, false, nil
		}
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return nil, false, false, findErr
		}
		now := common.GetTimestamp()
		row := &XiaocongBillingOperation{
			UserID:       userID,
			OperationKey: operationKey,
			OperationID:  operationID,
			RequestHash:  requestHash,
			State:        XiaocongBillingOperationStateProcessing,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		res := DB.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
		if res.Error == nil && res.RowsAffected == 1 {
			return row, true, false, nil
		}
		// 唯一索引冲突（并发同标识）：回到查询分支确认已有登记。
		if res.Error != nil && attempt == 1 {
			return nil, false, false, res.Error
		}
	}
	return nil, false, false, errors.New("failed to register operation id")
}

// MarkXiaocongOperationState 条件更新操作状态（仅允许从 fromStates 迁移）。
func MarkXiaocongOperationState(opID uint64, toState, errMsg string, fromStates ...string) error {
	if opID == 0 || DB == nil {
		return nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return err
	}
	query := DB.Model(&XiaocongBillingOperation{}).Where("id = ?", opID)
	if len(fromStates) > 0 {
		query = query.Where("state IN ?", fromStates)
	}
	return query.Updates(map[string]any{
		"state":      toState,
		"error":      errMsg,
		"updated_at": common.GetTimestamp(),
	}).Error
}

// BindXiaocongComfyTask 把上游回执 task_id 与操作标识、计费登记行在同一事务里绑定。
func BindXiaocongComfyTask(opID uint64, taskID string, userID, tokenID int, kind, modelName, operationID string) error {
	if DB == nil {
		return errors.New("database not initialized")
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return errors.New("task_id is empty")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		now := common.GetTimestamp()
		if opID > 0 {
			res := tx.Model(&XiaocongBillingOperation{}).
				Where("id = ? AND state = ? AND task_id = ?", opID, XiaocongBillingOperationStateProcessing, "").
				Updates(map[string]any{
					"state":      XiaocongBillingOperationStateSubmitted,
					"task_id":    taskID,
					"error":      "",
					"updated_at": now,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return errors.New("operation 状态已变化，未能绑定任务号")
			}
		}
		row := map[string]any{
			"task_id":       taskID,
			"user_id":       userID,
			"token_id":      tokenID,
			"kind":          kind,
			"model_name":    modelName,
			"seconds":       0,
			"quota":         0,
			"charged":       false,
			"billing_state": XiaocongTaskChargeStatePending,
			"rate":          0,
			"operation_id":  operationID,
			"billing_error": "",
		}
		return tx.Table("xiaocong_task_charges").Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
	})
}

// ReconcileStaleXiaocongBillingOperations 把长时间停在 processing 的操作标识标为待核对：
// 上游可能已受理但本地没拿到任务号，不能自动重提，也不自动扣费。
func ReconcileStaleXiaocongBillingOperations(staleBefore int64) (int64, error) {
	if DB == nil {
		return 0, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return 0, err
	}
	if staleBefore <= 0 {
		staleBefore = common.GetTimestamp() - xiaocongBillingOperationStaleSec
	}
	res := DB.Model(&XiaocongBillingOperation{}).
		Where("state = ? AND updated_at < ?", XiaocongBillingOperationStateProcessing, staleBefore).
		Updates(map[string]any{
			"state":      XiaocongBillingOperationStatePendingReview,
			"error":      "提交结果待核对：已登记但本地未记录任务号，请人工核对上游是否已受理，勿重复提交",
			"updated_at": common.GetTimestamp(),
		})
	return res.RowsAffected, res.Error
}

// ---------------------------------------------------------------------------
// 按秒计费登记与结算（A2）
// ---------------------------------------------------------------------------

const xiaocongTaskChargeSelectColumns = "task_id, user_id, token_id, kind, model_name, seconds, quota, charged, billing_state, rate, operation_id, billing_error"

// RegisterXiaocongTaskCharge 登记任务归属（幂等，重复任务号不改变原登记）。
func RegisterXiaocongTaskCharge(taskID string, userID, tokenID int, kind, modelName string) error {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || DB == nil {
		return errors.New("invalid task charge registration")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return err
	}
	row := map[string]any{
		"task_id":       taskID,
		"user_id":       userID,
		"token_id":      tokenID,
		"kind":          kind,
		"model_name":    modelName,
		"seconds":       0,
		"quota":         0,
		"charged":       false,
		"billing_state": XiaocongTaskChargeStatePending,
		"rate":          0,
		"operation_id":  "",
		"billing_error": "",
	}
	return DB.Table("xiaocong_task_charges").Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

// GetXiaocongTaskCharge 读取登记行（不查询 created_at，兼容旧库列类型差异）。
func GetXiaocongTaskCharge(taskID string) (*XiaocongTaskCharge, error) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || DB == nil {
		return nil, gorm.ErrRecordNotFound
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return nil, err
	}
	var row XiaocongTaskCharge
	err := DB.Table("xiaocong_task_charges").Select(xiaocongTaskChargeSelectColumns).
		Where("task_id = ?", taskID).Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// IsXiaocongTaskChargeConflicting 判断旧记录状态是否自相矛盾（只列待核对，不自动追扣）。
func IsXiaocongTaskChargeConflicting(row *XiaocongTaskCharge) bool {
	if row == nil {
		return false
	}
	if row.Charged && row.Quota <= 0 {
		return true
	}
	if !row.Charged && row.BillingState == XiaocongTaskChargeStateSettled {
		return true
	}
	if row.Charged && row.BillingState == XiaocongTaskChargeStatePendingReview {
		return true
	}
	return false
}

// MarkUnknownXiaocongTaskCharge 为归属不明的任务落一条待核对标记，禁止自动算到当前查询人名下。
func MarkUnknownXiaocongTaskCharge(taskID, reason string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || DB == nil {
		return
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		common.SysLog(common.LogText("mark unknown xiaocong task charge skipped: %s", err.Error()))
		return
	}
	row := map[string]any{
		"task_id":       taskID,
		"user_id":       0,
		"token_id":      0,
		"kind":          "",
		"model_name":    "",
		"seconds":       0,
		"quota":         0,
		"charged":       false,
		"billing_state": XiaocongTaskChargeStatePendingReview,
		"rate":          0,
		"operation_id":  "",
		"billing_error": reason,
	}
	if err := DB.Table("xiaocong_task_charges").Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error; err != nil {
		common.SysLog(common.LogText("insert unknown xiaocong task charge marker failed: task=%s err=%s", taskID, err.Error()))
	}
}

// MarkXiaocongTaskChargePendingReview 条件标记待核对（已扣费记录不覆盖）。
func MarkXiaocongTaskChargePendingReview(taskID, reason string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || DB == nil {
		return
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		common.SysLog(common.LogText("mark xiaocong task charge pending review skipped: %s", err.Error()))
		return
	}
	if err := DB.Table("xiaocong_task_charges").
		Where("task_id = ? AND charged = ?", taskID, false).
		Updates(map[string]any{
			"billing_state": XiaocongTaskChargeStatePendingReview,
			"billing_error": reason,
		}).Error; err != nil {
		common.SysLog(common.LogText("mark xiaocong task charge pending review failed: task=%s err=%s", taskID, err.Error()))
	}
}

// MarkXiaocongTaskChargeZero 记录零价/零时长结算结果，避免后续重复下载计量。
func MarkXiaocongTaskChargeZero(taskID string, seconds float64, rate int64) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" || DB == nil {
		return
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return
	}
	_ = DB.Table("xiaocong_task_charges").
		Where("task_id = ? AND charged = ? AND (billing_state = ? OR billing_state = ?)", taskID, false, "", XiaocongTaskChargeStatePending).
		Updates(map[string]any{
			"seconds":       seconds,
			"rate":          rate,
			"billing_state": XiaocongTaskChargeStateZero,
			"billing_error": "",
		}).Error
}

type XiaocongTaskChargeSettlement struct {
	TaskID         string
	UserID         int
	TokenID        int
	TokenKey       string
	TokenName      string
	TokenUnlimited bool
	Kind           string
	ModelName      string
	Seconds        float64
	Quota          int
	Rate           int64
}

type XiaocongTaskChargeOutcome struct {
	Charged       bool
	Already       bool
	PendingReview bool
	Seconds       float64
	Quota         int64
	Rate          int64
	ModelName     string
	Reason        string
}

// SettleXiaocongTaskCharge 原子完成按秒结算：占位（防并发重复扣费）、扣令牌/用户额度、
// 累加已用额度与请求数、写唯一流水与待记日志事件。任一步失败整体回滚。
func SettleXiaocongTaskCharge(params XiaocongTaskChargeSettlement) (XiaocongTaskChargeOutcome, error) {
	outcome := XiaocongTaskChargeOutcome{
		Seconds:   params.Seconds,
		Quota:     int64(params.Quota),
		Rate:      params.Rate,
		ModelName: params.ModelName,
	}
	if DB == nil {
		return outcome, errors.New("database not initialized")
	}
	if reason := XiaocongAtomicBillingUnavailableReason(); reason != "" {
		outcome.Reason = reason
		return outcome, nil
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return outcome, err
	}
	modelName := strings.TrimSpace(params.ModelName)
	var (
		settledRow   *XiaocongTaskCharge
		alreadyRow   *XiaocongTaskCharge
		reviewReason string
		outboxKey    string
		ledgerEvent  = xiaocongBillingEventKey("comfy", params.TaskID, "charge")
		outboxEvent  = xiaocongBillingEventKey("comfy", params.TaskID, "charge:log")
	)
	err := withXiaocongBillingTx(params.UserID, params.TokenID, func(tx *gorm.DB) error {
		var row XiaocongTaskCharge
		if err := lockForUpdate(tx).Table("xiaocong_task_charges").
			Select(xiaocongTaskChargeSelectColumns).
			Where("task_id = ?", params.TaskID).Take(&row).Error; err != nil {
			return err
		}
		if IsXiaocongTaskChargeConflicting(&row) {
			reviewReason = "计费记录状态矛盾，待人工核对"
			return errXiaocongChargePendingReview
		}
		if row.Charged {
			alreadyRow = &row
			return errXiaocongChargeAlreadySettled
		}
		if row.BillingState == XiaocongTaskChargeStatePendingReview {
			reviewReason = strings.TrimSpace(row.BillingError)
			if reviewReason == "" {
				reviewReason = "任务已标记待核对"
			}
			return errXiaocongChargePendingReview
		}
		if row.BillingState == XiaocongTaskChargeStateZero {
			alreadyRow = &row
			alreadyRow.Quota = 0
			return errXiaocongChargeAlreadySettled
		}
		if row.UserID != params.UserID || row.TokenID != params.TokenID {
			reviewReason = "计费登记归属与结算请求不一致，待人工核对"
			return errXiaocongChargePendingReview
		}
		res := tx.Model(&XiaocongTaskCharge{}).
			Where("task_id = ? AND charged = ? AND (billing_state = ? OR billing_state = ?)",
				params.TaskID, false, "", XiaocongTaskChargeStatePending).
			Updates(map[string]any{
				"charged":       true,
				"billing_state": XiaocongTaskChargeStateSettled,
				"seconds":       params.Seconds,
				"quota":         params.Quota,
				"rate":          params.Rate,
				"model_name":    modelName,
				"billing_error": "",
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errXiaocongConcurrentTerminal
		}
		reserved, err := ReserveXiaocongTokenQuotaTx(tx, row.TokenID, params.Quota, params.TokenUnlimited)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &xiaocongBillingBusinessStop{reason: "令牌不存在，待核对"}
			}
			return err
		}
		if !reserved {
			return &xiaocongBillingBusinessStop{reason: "令牌剩余额度不足，待核对"}
		}
		reserved, err = ReserveXiaocongUserQuotaTx(tx, row.UserID, params.Quota)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &xiaocongBillingBusinessStop{reason: "用户不存在，待核对"}
			}
			return err
		}
		if !reserved {
			return &xiaocongBillingBusinessStop{reason: "账户剩余额度不足，待核对"}
		}
		if err := RecordXiaocongUserUsageTx(tx, row.UserID, params.Quota, 1); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &xiaocongBillingBusinessStop{reason: "用户不存在，待核对"}
			}
			return err
		}
		detail, _ := common.Marshal(map[string]any{
			"seconds":    params.Seconds,
			"rate":       params.Rate,
			"kind":       params.Kind,
			"model_name": modelName,
		})
		if err := insertXiaocongBillingLedgerTx(tx, &XiaocongBillingLedger{
			EventKey:        ledgerEvent,
			UserID:          row.UserID,
			TokenID:         row.TokenID,
			Kind:            "task_charge",
			RefType:         "xiaocong_task_charge",
			RefID:           row.TaskID,
			DeltaUserQuota:  -int64(params.Quota),
			DeltaTokenQuota: -int64(params.Quota),
			Detail:          string(detail),
		}); err != nil {
			if errors.Is(err, ErrXiaocongBillingDuplicateEvent) {
				return &xiaocongBillingBusinessStop{reason: "计费流水已存在但任务未结算，待核对"}
			}
			return err
		}
		if common.LogConsumeEnabled {
			payload := XiaocongBillingLogPayload{
				UserID:    row.UserID,
				TokenID:   row.TokenID,
				LogType:   LogTypeConsume,
				ModelName: modelName,
				Quota:     params.Quota,
				Content:   "",
				Other:     "",
			}
			if err := insertXiaocongBillingLogEventTx(tx, outboxEvent, payload); err != nil {
				if errors.Is(err, ErrXiaocongBillingDuplicateEvent) {
					return &xiaocongBillingBusinessStop{reason: "消费日志事件重复，待核对"}
				}
				return err
			}
			outboxKey = outboxEvent
		}
		settledRow = &row
		return nil
	})
	if err != nil {
		var stop *xiaocongBillingBusinessStop
		if errors.As(err, &stop) {
			MarkXiaocongTaskChargePendingReview(params.TaskID, stop.reason)
			outcome.PendingReview = true
			outcome.Reason = stop.reason
			return outcome, nil
		}
		if errors.Is(err, errXiaocongChargePendingReview) {
			outcome.PendingReview = true
			outcome.Reason = reviewReason
			return outcome, nil
		}
		if errors.Is(err, errXiaocongChargeAlreadySettled) {
			if alreadyRow != nil {
				outcome.Charged = alreadyRow.Charged
				outcome.Already = true
				outcome.Seconds = alreadyRow.Seconds
				outcome.Quota = alreadyRow.Quota
				outcome.Rate = alreadyRow.Rate
				outcome.ModelName = alreadyRow.ModelName
			}
			return outcome, nil
		}
		if errors.Is(err, errXiaocongConcurrentTerminal) {
			if row, loadErr := GetXiaocongTaskCharge(params.TaskID); loadErr == nil && row != nil {
				outcome.Charged = row.Charged
				outcome.Already = row.Charged
				outcome.PendingReview = row.BillingState == XiaocongTaskChargeStatePendingReview
				outcome.Seconds = row.Seconds
				outcome.Quota = row.Quota
				outcome.Rate = row.Rate
				outcome.ModelName = row.ModelName
				outcome.Reason = row.BillingError
				return outcome, nil
			}
		}
		return outcome, err
	}
	if settledRow != nil {
		syncXiaocongQuotaCacheAfterCommit(settledRow.UserID, settledRow.TokenID, -int64(params.Quota), -int64(params.Quota), params.TokenKey)
	}
	if outboxKey != "" {
		DeliverXiaocongBillingOutboxByKeys(outboxKey)
	}
	outcome.Charged = true
	outcome.Already = false
	outcome.PendingReview = false
	outcome.Seconds = params.Seconds
	outcome.Quota = int64(params.Quota)
	outcome.Rate = params.Rate
	outcome.ModelName = modelName
	return outcome, nil
}

// ---------------------------------------------------------------------------
// 待处理记录 / 人工对账快照
// ---------------------------------------------------------------------------

func GetXiaocongBillingReconciliationSnapshot() (map[string]any, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	if err := ensureXiaocongBillingTables(DB); err != nil {
		return nil, err
	}
	now := common.GetTimestamp()

	var outbox []*XiaocongBillingOutbox
	_ = DB.Where("status <> ?", XiaocongBillingOutboxStatusDelivered).
		Order("id asc").Limit(100).Find(&outbox).Error
	var outboxPendingCount int64
	_ = DB.Model(&XiaocongBillingOutbox{}).
		Where("status <> ?", XiaocongBillingOutboxStatusDelivered).
		Count(&outboxPendingCount).Error

	var charges []*XiaocongTaskCharge
	_ = DB.Table("xiaocong_task_charges").
		Select(xiaocongTaskChargeSelectColumns).
		Where("billing_state = ? OR (charged = ? AND quota <= 0) OR (charged = ? AND billing_state = ?)",
			XiaocongTaskChargeStatePendingReview, true, false, XiaocongTaskChargeStateSettled).
		Order("task_id asc").Limit(100).Find(&charges).Error
	var chargesPendingCount int64
	_ = DB.Table("xiaocong_task_charges").
		Where("billing_state = ? OR (charged = ? AND quota <= 0) OR (charged = ? AND billing_state = ?)",
			XiaocongTaskChargeStatePendingReview, true, false, XiaocongTaskChargeStateSettled).
		Count(&chargesPendingCount).Error

	var gatewayPending []*XiaocongGatewayTask
	_ = DB.Where("billing_status = ?", XiaocongGatewayBillingStatusPendingReview).
		Order("updated_at desc").Limit(100).Find(&gatewayPending).Error
	var gatewayPendingCount int64
	_ = DB.Model(&XiaocongGatewayTask{}).
		Where("billing_status = ?", XiaocongGatewayBillingStatusPendingReview).
		Count(&gatewayPendingCount).Error
	var gatewayRecoverableSettle int64
	_ = DB.Model(&XiaocongGatewayTask{}).
		Where("status = ? AND billing_status = ?", XiaocongGatewayStatusSuccess, XiaocongGatewayBillingStatusPrecharged).
		Count(&gatewayRecoverableSettle).Error
	var gatewayRecoverableRefund int64
	_ = DB.Model(&XiaocongGatewayTask{}).
		Where("status = ? AND billing_status = ?", XiaocongGatewayStatusFailed, XiaocongGatewayBillingStatusPrecharged).
		Count(&gatewayRecoverableRefund).Error

	var operations []*XiaocongBillingOperation
	_ = DB.Where("state IN ?", []string{XiaocongBillingOperationStateProcessing, XiaocongBillingOperationStatePendingReview}).
		Order("updated_at desc").Limit(100).Find(&operations).Error
	var operationsPendingCount int64
	_ = DB.Model(&XiaocongBillingOperation{}).
		Where("state IN ?", []string{XiaocongBillingOperationStateProcessing, XiaocongBillingOperationStatePendingReview}).
		Count(&operationsPendingCount).Error

	return map[string]any{
		"generated_at":                   now,
		"outbox_pending":                 outbox,
		"outbox_pending_count":           outboxPendingCount,
		"task_charges_pending_review":    charges,
		"task_charges_pending_count":     chargesPendingCount,
		"gateway_tasks_pending_review":   gatewayPending,
		"gateway_tasks_pending_count":    gatewayPendingCount,
		"gateway_waiting_settle_count":   gatewayRecoverableSettle,
		"gateway_waiting_refund_count":   gatewayRecoverableRefund,
		"operations_pending":             operations,
		"operations_pending_count":       operationsPendingCount,
		"atomic_billing_unavailable":     XiaocongAtomicBillingUnavailableReason(),
	}, nil
}