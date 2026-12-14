package model

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	XiaocongDHAssetTypeVoice  = "voice"
	XiaocongDHAssetTypeAvatar = "avatar"

	XiaocongDHSourceStatusReady         = "ready"
	XiaocongDHSourceStatusLegacyMissing = "legacy_missing"

	XiaocongDHBindingStatusReady   = "ready"
	XiaocongDHBindingStatusCloning = "cloning"
	XiaocongDHBindingStatusFailed  = "failed"
)

// XiaocongDHAsset is the permanent tenant-owned "asset passport" for a cloned
// digital-human voice or avatar. Clients store and submit AssetID (ast_v_* /
// ast_a_*) while upstream channel-scoped IDs live in XiaocongDHAssetBinding.
type XiaocongDHAsset struct {
	ID              uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	AssetID         string `json:"asset_id" gorm:"type:varchar(64);uniqueIndex;not null"`
	UserId          int    `json:"user_id" gorm:"index;not null"`
	Type            string `json:"type" gorm:"type:varchar(16);index;not null"`
	Name            string `json:"name" gorm:"type:varchar(128);not null;default:''"`
	ModelCode       string `json:"model_code" gorm:"type:varchar(32);not null;default:''"`
	SourceURL       string `json:"source_url" gorm:"type:text"`
	SourceSHA256    string `json:"source_sha256" gorm:"type:varchar(64);index;default:''"`
	SourceStatus    string `json:"source_status" gorm:"type:varchar(24);not null;default:'ready'"`
	CloneParamsJSON string `json:"clone_params_json" gorm:"type:text"`
	LastUsedAt      int64  `json:"last_used_at" gorm:"index;not null;default:0"`
	CreatedAt       int64  `json:"created_at" gorm:"not null;default:0"`
	UpdatedAt       int64  `json:"updated_at" gorm:"not null;default:0"`
}

func (XiaocongDHAsset) TableName() string {
	return "dh_assets"
}

// XiaocongDHAssetBinding maps one permanent asset passport to a specific
// upstream channel (NiwaAI appId). Keeping bindings in a separate table allows
// zero-downtime migration, affinity routing, and safe rollback.
type XiaocongDHAssetBinding struct {
	ID              uint64 `json:"id" gorm:"primaryKey;autoIncrement"`
	AssetID         string `json:"asset_id" gorm:"type:varchar(64);uniqueIndex:idx_dh_asset_channel;not null"`
	ChannelId       int    `json:"channel_id" gorm:"uniqueIndex:idx_dh_asset_channel;index;not null"`
	AppID           string `json:"app_id" gorm:"type:varchar(128);index;not null;default:''"`
	UpstreamAssetID string `json:"upstream_asset_id" gorm:"type:varchar(128);index;not null;default:''"`
	Status          string `json:"status" gorm:"type:varchar(24);index;not null;default:'ready'"`
	UpstreamTaskID  string `json:"upstream_task_id" gorm:"type:varchar(128);not null;default:''"`
	LastError       string `json:"last_error" gorm:"type:text"`
	LastVerifiedAt  int64  `json:"last_verified_at" gorm:"not null;default:0"`
	CreatedAt       int64  `json:"created_at" gorm:"not null;default:0"`
	UpdatedAt       int64  `json:"updated_at" gorm:"not null;default:0"`
}

func (XiaocongDHAssetBinding) TableName() string {
	return "dh_asset_bindings"
}

// IsXiaocongDHAssetID reports whether id uses the internal passport prefix.
func IsXiaocongDHAssetID(id string) bool {
	trimmed := strings.TrimSpace(id)
	return strings.HasPrefix(trimmed, "ast_v_") || strings.HasPrefix(trimmed, "ast_a_")
}

// NewXiaocongDHAssetID generates a collision-resistant permanent passport ID.
func NewXiaocongDHAssetID(assetType string) string {
	prefix := "ast_a_"
	if strings.TrimSpace(assetType) == XiaocongDHAssetTypeVoice {
		prefix = "ast_v_"
	}
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return prefix + hex.EncodeToString([]byte(time.Now().Format("20060102150405.000")))
	}
	return prefix + hex.EncodeToString(buf[:])
}

func CreateXiaocongDHAsset(asset *XiaocongDHAsset) error {
	if DB == nil || asset == nil {
		return errors.New("database not initialized")
	}
	now := time.Now().Unix()
	if asset.AssetID == "" {
		asset.AssetID = NewXiaocongDHAssetID(asset.Type)
	}
	if asset.SourceStatus == "" {
		if strings.TrimSpace(asset.SourceURL) != "" {
			asset.SourceStatus = XiaocongDHSourceStatusReady
		} else {
			asset.SourceStatus = XiaocongDHSourceStatusLegacyMissing
		}
	}
	if asset.CreatedAt == 0 {
		asset.CreatedAt = now
	}
	asset.UpdatedAt = now
	if asset.LastUsedAt == 0 {
		asset.LastUsedAt = now
	}
	return DB.Create(asset).Error
}

func GetXiaocongDHAssetByAssetID(assetID string) (*XiaocongDHAsset, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	var item XiaocongDHAsset
	err := DB.Where("asset_id = ?", strings.TrimSpace(assetID)).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindXiaocongDHAssetByUpstreamID looks up an existing passport when a legacy
// desktop client submits a raw NiwaAI voice_id or model_id directly.
func FindXiaocongDHAssetByUpstreamID(userID int, assetType, upstreamID string) (*XiaocongDHAsset, *XiaocongDHAssetBinding, error) {
	if DB == nil {
		return nil, nil, errors.New("database not initialized")
	}
	upstreamID = strings.TrimSpace(upstreamID)
	if upstreamID == "" {
		return nil, nil, nil
	}
	var bindings []XiaocongDHAssetBinding
	if err := DB.Where("upstream_asset_id = ?", upstreamID).Order("updated_at DESC").Find(&bindings).Error; err != nil {
		return nil, nil, err
	}
	for i := range bindings {
		asset, err := GetXiaocongDHAssetByAssetID(bindings[i].AssetID)
		if err != nil {
			return nil, nil, err
		}
		if asset == nil {
			continue
		}
		if userID > 0 && asset.UserId != userID {
			continue
		}
		if assetType != "" && asset.Type != assetType {
			continue
		}
		b := bindings[i]
		return asset, &b, nil
	}
	return nil, nil, nil
}

func ListXiaocongDHAssetsByUser(userID int, assetType string) ([]XiaocongDHAsset, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	query := DB.Where("user_id = ?", userID)
	if strings.TrimSpace(assetType) != "" {
		query = query.Where("type = ?", strings.TrimSpace(assetType))
	}
	var items []XiaocongDHAsset
	err := query.Order("updated_at DESC").Limit(500).Find(&items).Error
	return items, err
}

func ListXiaocongDHBindingsByAssetID(assetID string) ([]XiaocongDHAssetBinding, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	var items []XiaocongDHAssetBinding
	err := DB.Where("asset_id = ?", strings.TrimSpace(assetID)).Order("updated_at DESC").Find(&items).Error
	return items, err
}

func GetXiaocongDHAssetBinding(assetID string, channelID int) (*XiaocongDHAssetBinding, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	var item XiaocongDHAssetBinding
	err := DB.Where("asset_id = ? AND channel_id = ?", strings.TrimSpace(assetID), channelID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func UpsertXiaocongDHAssetBinding(binding *XiaocongDHAssetBinding) error {
	if DB == nil || binding == nil {
		return errors.New("database not initialized")
	}
	now := time.Now().Unix()
	if binding.CreatedAt == 0 {
		binding.CreatedAt = now
	}
	binding.UpdatedAt = now
	if binding.Status == XiaocongDHBindingStatusReady && binding.LastVerifiedAt == 0 {
		binding.LastVerifiedAt = now
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "asset_id"}, {Name: "channel_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"app_id", "upstream_asset_id", "status", "upstream_task_id",
			"last_error", "last_verified_at", "updated_at",
		}),
	}).Create(binding).Error
}

// AcquireXiaocongDHBindingCloneLock atomically transitions a binding into
// "cloning" state so concurrent requests for the same (asset_id, channel_id)
// never trigger duplicate upstream clones. Stale locks older than lockTTLSec
// can be reclaimed safely.
func AcquireXiaocongDHBindingCloneLock(assetID string, channelID int, appID string, lockTTLSec int64) (acquired bool, existing *XiaocongDHAssetBinding, err error) {
	if DB == nil {
		return false, nil, errors.New("database not initialized")
	}
	if lockTTLSec <= 0 {
		lockTTLSec = 300
	}
	now := time.Now().Unix()
	staleBefore := now - lockTTLSec
	assetID = strings.TrimSpace(assetID)

	err = DB.Transaction(func(tx *gorm.DB) error {
		var row XiaocongDHAssetBinding
		findErr := tx.Where("asset_id = ? AND channel_id = ?", assetID, channelID).First(&row).Error
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			fresh := XiaocongDHAssetBinding{
				AssetID:   assetID,
				ChannelId: channelID,
				AppID:     appID,
				Status:    XiaocongDHBindingStatusCloning,
				CreatedAt: now,
				UpdatedAt: now,
			}
			if createErr := tx.Create(&fresh).Error; createErr != nil {
				return createErr
			}
			acquired = true
			existing = &fresh
			return nil
		}
		if findErr != nil {
			return findErr
		}
		existing = &row
		if row.Status == XiaocongDHBindingStatusReady && strings.TrimSpace(row.UpstreamAssetID) != "" {
			acquired = false
			return nil
		}
		if row.Status == XiaocongDHBindingStatusCloning && row.UpdatedAt > staleBefore {
			acquired = false
			return nil
		}
		res := tx.Model(&XiaocongDHAssetBinding{}).
			Where("id = ? AND (status <> ? OR updated_at <= ?)", row.ID, XiaocongDHBindingStatusCloning, staleBefore).
			Updates(map[string]any{
				"app_id":     appID,
				"status":     XiaocongDHBindingStatusCloning,
				"last_error": "",
				"updated_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 1 {
			acquired = true
			row.Status = XiaocongDHBindingStatusCloning
			row.AppID = appID
			row.LastError = ""
			row.UpdatedAt = now
			existing = &row
		}
		return nil
	})
	return acquired, existing, err
}

func MarkXiaocongDHBindingReady(assetID string, channelID int, appID, upstreamAssetID, upstreamTaskID string) error {
	now := time.Now().Unix()
	return UpsertXiaocongDHAssetBinding(&XiaocongDHAssetBinding{
		AssetID:         strings.TrimSpace(assetID),
		ChannelId:       channelID,
		AppID:           strings.TrimSpace(appID),
		UpstreamAssetID: strings.TrimSpace(upstreamAssetID),
		Status:          XiaocongDHBindingStatusReady,
		UpstreamTaskID:  strings.TrimSpace(upstreamTaskID),
		LastError:       "",
		LastVerifiedAt:  now,
		UpdatedAt:       now,
	})
}

func MarkXiaocongDHBindingFailed(assetID string, channelID int, errMsg string) error {
	if DB == nil {
		return errors.New("database not initialized")
	}
	now := time.Now().Unix()
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	return DB.Model(&XiaocongDHAssetBinding{}).
		Where("asset_id = ? AND channel_id = ?", strings.TrimSpace(assetID), channelID).
		Updates(map[string]any{
			"status":     XiaocongDHBindingStatusFailed,
			"last_error": errMsg,
			"updated_at": now,
		}).Error
}

func TouchXiaocongDHAssetUsed(assetID string) {
	if DB == nil || strings.TrimSpace(assetID) == "" {
		return
	}
	now := time.Now().Unix()
	_ = DB.Model(&XiaocongDHAsset{}).
		Where("asset_id = ?", strings.TrimSpace(assetID)).
		Update("last_used_at", now).Error
}

// ListActiveXiaocongDHAssetsForMigration returns assets used since sinceUnix
// (or all assets if sinceUnix <= 0) for offline precheck / batch migration.
func ListActiveXiaocongDHAssetsForMigration(sinceUnix int64, assetType string, limit int) ([]XiaocongDHAsset, error) {
	if DB == nil {
		return nil, errors.New("database not initialized")
	}
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	query := DB.Model(&XiaocongDHAsset{})
	if sinceUnix > 0 {
		query = query.Where("last_used_at >= ? OR created_at >= ?", sinceUnix, sinceUnix)
	}
	if strings.TrimSpace(assetType) != "" {
		query = query.Where("type = ?", strings.TrimSpace(assetType))
	}
	var items []XiaocongDHAsset
	err := query.Order("last_used_at DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}
