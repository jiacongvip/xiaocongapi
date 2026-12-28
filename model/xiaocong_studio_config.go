package model

import (
	"errors"
	"strings"

	"gorm.io/gorm"
)

// UpdateOptionIfUnchanged 以「读取时的原始值」为条件做数据库条件保存（CAS）：
//   - expectedRaw 非空：仅当数据库中该 key 的 value 仍等于 expectedRaw 时才写入 nextRaw；
//     被其他管理员或其他实例改过则返回 (false, nil)，由调用方提示刷新合并。
//   - expectedRaw 为空：表示读取时该配置尚未创建；仅当数据库不存在该 key 时才插入，
//     并发插入冲突（唯一键）同样视为条件写失败 (false, nil)。
//
// 成功后同步刷新进程内 OptionMap，保证本实例后续读取立即看到新值。
func UpdateOptionIfUnchanged(key string, expectedRaw string, nextRaw string) (bool, error) {
	if DB == nil {
		return false, errors.New("database not initialized")
	}
	updated := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		if expectedRaw == "" {
			var count int64
			if err := tx.Model(&Option{}).Where(map[string]any{"key": key}).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return nil
			}
			opt := Option{Key: key, Value: nextRaw}
			if err := tx.Create(&opt).Error; err != nil {
				return err
			}
			updated = true
			return nil
		}
		res := tx.Model(&Option{}).
			Where(map[string]any{"key": key, "value": expectedRaw}).
			Update("value", nextRaw)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 1 {
			updated = true
		}
		return nil
	})
	if err != nil {
		if expectedRaw == "" && isOptionUniqueConstraintErr(err) {
			return false, nil
		}
		return false, err
	}
	if !updated {
		return false, nil
	}
	if err := updateOptionMap(key, nextRaw); err != nil {
		return true, err
	}
	return true, nil
}

func isOptionUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") || strings.Contains(msg, "constraint")
}