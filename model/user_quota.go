package model

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SetUserQuota replaces the wallet balance and invalidates its cached snapshot
// before returning. Applied distinguishes a committed write from a database
// failure, so callers can still audit a write whose cache invalidation failed.
func SetUserQuota(id, quota int) (previous int, applied bool, err error) {
	if id <= 0 {
		return 0, false, gorm.ErrRecordNotFound
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "quota").First(&user, id).Error; err != nil {
			return err
		}
		previous = user.Quota
		return tx.Model(&user).Update("quota", quota).Error
	})
	if err != nil {
		return previous, false, err
	}
	if err = invalidateUserCache(id); err != nil {
		return previous, true, fmt.Errorf("用户额度已保存，但余额缓存失效失败：%w", err)
	}
	return previous, true, nil
}
