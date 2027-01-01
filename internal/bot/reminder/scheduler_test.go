package reminder

import (
	"errors"
	"os"
	"testing"
	"time"

	"swift/internal/agent/queue"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 使用已执行迁移的 MySQL 测试库，在同一连接的临时表中验证回滚与重试。
func TestAdvanceTaskAndCreateJob(t *testing.T) {
	dsn := os.Getenv("BOT_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("设置 BOT_TEST_MYSQL_DSN 以运行 MySQL 集成测试")
	}
	db, err := gorm.Open(mysql.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	err = db.Connection(func(conn *gorm.DB) error {
		conn = conn.Session(&gorm.Session{NewDB: true})
		for _, table := range []string{"bot_tasks", "bot_jobs"} {
			if err := conn.Exec("CREATE TEMPORARY TABLE tpl_" + table + " LIKE " + table).Error; err != nil {
				return err
			}
			if err := conn.Exec("CREATE TEMPORARY TABLE " + table + " LIKE tpl_" + table).Error; err != nil {
				return err
			}
		}
		repo := NewRepository(conn)
		task := Task{BotID: 1, UserID: 1, Prompt: "提醒", Enabled: true, NextRunAt: time.Now().Truncate(time.Second)}
		if err := repo.Create(t.Context(), &task); err != nil {
			return err
		}
		if err := conn.Create(&cronJob{BotID: task.BotID, Status: "pending"}).Error; err != nil {
			return err
		}

		next := task.NextRunAt.Add(time.Hour)
		if _, err := repo.AdvanceAndCreateJob(t.Context(), task, next, true, 1); !errors.Is(err, queue.ErrBusy) {
			t.Fatalf("队列已满，应回滚事务，得到 %v", err)
		}

		jobID, err := repo.AdvanceAndCreateJob(t.Context(), task, next, true, 2)
		if err != nil || jobID == 0 {
			t.Fatalf("重试入队失败: jobID=%d, %v", jobID, err)
		}
		if jobID, err := repo.AdvanceAndCreateJob(t.Context(), task, next, true, 2); err != nil || jobID != 0 {
			t.Fatalf("已提交的周期应跳过: jobID=%d, %v", jobID, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
