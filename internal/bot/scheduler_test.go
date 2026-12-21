package bot

import (
	"errors"
	"os"
	"testing"
	"time"

	"gin-learn/internal/agent/queue"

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
		repo := NewBotRepository(conn)
		task := BotTask{BotID: 1, UserID: 1, Prompt: "提醒", Enabled: true, NextRunAt: time.Now().Truncate(time.Second)}
		if err := repo.CreateTask(t.Context(), &task); err != nil {
			return err
		}
		if err := conn.Create(&BotJob{BotID: task.BotID, Status: JobStatusPending}).Error; err != nil {
			return err
		}

		next := task.NextRunAt.Add(time.Hour)
		if _, err := repo.AdvanceTaskAndCreateJob(t.Context(), task, next, true, 1); !errors.Is(err, queue.ErrBusy) {
			t.Fatalf("队列已满，应回滚事务，得到 %v", err)
		}

		// 放宽队列上限后，用原来的 next_run_at 重试，只有上次更新回滚了才能抢占成功。
		job, err := repo.AdvanceTaskAndCreateJob(t.Context(), task, next, true, 2)
		if err != nil || job == nil || job.ID == 0 || job.Source != SourceCron {
			t.Fatalf("重试入队失败: %+v, %v", job, err)
		}
		if job, err := repo.AdvanceTaskAndCreateJob(t.Context(), task, next, true, 2); err != nil || job != nil {
			t.Fatalf("已提交的周期应跳过: %+v, %v", job, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
