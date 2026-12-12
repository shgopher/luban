// 44.0 生产版：用 GORM 把同一套增删改查再走一遍
// go run . 会把 GORM 实际生成的 SQL 打印出来（logger.Info），
// 和手写 SQL 一一对照，这就是「GORM 调用 ⇄ SQL」的桥。
package main

import (
	"fmt"
	"log"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type User struct {
	ID        uint
	Name      string
	Phone     string
	CreatedAt time.Time
}

func main() {
	dsn := "lab:Lab44mysql@tcp(127.0.0.1:3306)/shop?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		log.Fatal(err)
	}

	// ① 新增：等价于 INSERT INTO users (name, phone, created_at) VALUES (...)
	u := User{Name: "gorm-user", Phone: "13800009999"}
	if err := db.Create(&u).Error; err != nil {
		log.Fatal(err)
	}
	fmt.Printf(">> 插入成功，自增主键回填为 id=%d\n\n", u.ID)

	// ② 按主键查一条：等价于 SELECT * FROM users WHERE id = <u.ID> LIMIT 1
	var got User
	if err := db.First(&got, u.ID).Error; err != nil {
		log.Fatal(err)
	}
	fmt.Printf(">> 查到 id=%d name=%s phone=%s\n\n", got.ID, got.Name, got.Phone)

	// ③ 按条件改一条：等价于 UPDATE users SET name='gorm-renamed' WHERE id = <u.ID>
	res := db.Model(&User{}).Where("id = ?", u.ID).Update("name", "gorm-renamed")
	fmt.Printf(">> UPDATE 影响行数=%d\n\n", res.RowsAffected)

	// ④ 删一条：等价于 DELETE FROM users WHERE id = <u.ID>
	res = db.Delete(&User{}, u.ID)
	fmt.Printf(">> DELETE 影响行数=%d\n\n", res.RowsAffected)

	// ⑤ 删除后再查一次：应该查不到（ErrRecordNotFound）
	err = db.First(&got, u.ID).Error
	fmt.Printf(">> 删除后再查: err=%v\n", err)
}
