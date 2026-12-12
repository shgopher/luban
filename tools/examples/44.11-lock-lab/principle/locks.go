package main

// 原理版辅助：悲观锁 vs 乐观锁的最小 Go 表达（示意，需 GORM 环境）。
// 正文用它对照两种并发控制思想；真正可跑的死锁检测见 main.go。

import "gorm.io/gorm"

type Order struct {
	ID      int
	Status  string
	Version int
}

// pessimistic 悲观锁：SELECT ... FOR UPDATE 把行锁住，直到 commit 才放。
func pessimistic(db *gorm.DB, id int) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var o Order
		// Strength:"UPDATE" 翻译成 SQL 就是 select ... for update
		if err := tx.Set("gorm:query_option", "FOR UPDATE").Where("id = ?", id).First(&o).Error; err != nil {
			return err
		}
		o.Status = "paid"
		return tx.Save(&o).Error
	})
}

// optimistic 乐观锁：不加锁，改的时候带上旧 version 核对。
// RowsAffected==0 说明版本号被别人改过，调用方要重读重试。
func optimistic(db *gorm.DB, id, version int) (bool, error) {
	res := db.Model(&Order{}).
		Where("id = ? AND version = ?", id, version).
		Updates(map[string]interface{}{"status": "paid", "version": version + 1})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
