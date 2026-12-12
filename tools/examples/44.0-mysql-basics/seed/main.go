// 44.0 灌数据：1000 个用户 + 10 万笔订单
// random source 固定为 42，每次跑出来的数据一致，EXPLAIN 的行数估计才可比。
package main

import (
	"fmt"
	"log"
	"math/rand"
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

type Order struct {
	ID        uint
	UserID    uint
	Status    string
	Amount    float64
	CreatedAt time.Time
}

func main() {
	dsn := "lab:Lab44mysql@tcp(127.0.0.1:3306)/shop?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		log.Fatal(err)
	}

	rng := rand.New(rand.NewSource(42))

	users := make([]User, 0, 1000)
	for i := 1; i <= 1000; i++ {
		users = append(users, User{
			Name:  fmt.Sprintf("u%04d", i),
			Phone: fmt.Sprintf("139%08d", i),
		})
	}
	if err := db.CreateInBatches(&users, 500).Error; err != nil {
		log.Fatal(err)
	}

	statuses := []string{"pending", "paid", "paid", "refunded"} // paid 占一半
	orders := make([]Order, 0, 100000)
	for i := 0; i < 100000; i++ {
		orders = append(orders, Order{
			UserID: uint(rng.Intn(1000) + 1),
			Status: statuses[rng.Intn(len(statuses))],
			Amount: float64(rng.Intn(50000)) / 100,
		})
	}
	start := time.Now()
	if err := db.CreateInBatches(&orders, 1000).Error; err != nil {
		log.Fatal(err)
	}
	fmt.Printf("users=%d orders=%d 插入耗时=%s\n", len(users), len(orders), time.Since(start).Round(time.Millisecond))
}
