package bot

import (
	"context"
	"time"

	"gin-learn/internal/agent/browser"

	"gorm.io/gorm"
)

// 预览只校验任务归属，Worker 还要校验执行节点。
func (repo *BotRepository) browserJobLease(ctx context.Context, job *BotJob, node string) (time.Time, error) {
	q := repo.db.WithContext(ctx).Model(&BotJob{}).Select("lease_until").
		Where("id = ? AND bot_id = ? AND user_id = ?", job.ID, job.BotID, job.UserID).
		Where("epoch = ? AND status = ? AND source = ?", job.Epoch, JobStatusRunning, SourceUser).
		Where("lease_until > ?", time.Now())
	if node != "" {
		q = q.Where("owner_node = ?", node)
	}
	var until time.Time
	if err := q.Row().Scan(&until); err != nil {
		return time.Time{}, ErrJobLeaseLost
	}
	return until, nil
}

// 在更新语句内校验任务，防止旧 Worker 在任务转移后继续写入。
const liveBrowserJob = `
	JOIN bot_jobs j ON j.id = @job AND j.user_id = p.user_id
		AND j.bot_id = @bot AND j.owner_node = @node AND j.epoch = @epoch
		AND j.source = 'user' AND j.status = 'running' AND j.lease_until > @now
	JOIN bots b ON b.id = j.bot_id AND b.user_id = p.user_id
`

func browserProfileArgs(user int64, token string, job *BotJob, node string) map[string]any {
	args := map[string]any{"user": user, "token": token, "now": time.Now()}
	if job != nil {
		args["job"], args["bot"] = job.ID, job.BotID
		args["node"], args["epoch"] = node, job.Epoch
	}
	return args
}

func (repo *BotRepository) acquireBrowserProfile(ctx context.Context, user int64, token string, job *BotJob, node string, restore func([]byte) error) (time.Time, error) {
	var until time.Time
	err := repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`
			INSERT INTO browser_profiles (user_id) VALUES (?)
			ON DUPLICATE KEY UPDATE user_id = user_id`, user).Error; err != nil {
			return err
		}

		args := browserProfileArgs(user, token, job, node)
		jobJoin := liveBrowserJob
		args["until"] = nil
		if job == nil {
			jobJoin = ""
			until = time.Now().Add(manualLeaseDuration)
			args["job"], args["epoch"], args["until"] = nil, nil, until
		}

		// 仅在原任务已失效且手动租约已过期时允许获取。
		result := tx.Exec(`UPDATE browser_profiles p
			`+jobJoin+`
			LEFT JOIN bot_jobs prev ON prev.id = p.owner_job AND prev.epoch = p.owner_epoch
				AND prev.status = 'running' AND prev.lease_until > @now
			SET p.owner_job = @job, p.owner_epoch = @epoch,
				p.token = @token, p.manual_until = @until
			WHERE p.user_id = @user AND prev.id IS NULL
				AND (p.manual_until IS NULL OR p.manual_until <= @now)`, args)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return browser.ErrBusy
		}

		var sealed []byte
		if err := tx.Table("browser_profiles").Select("ciphertext").Where("user_id = ?", user).Row().Scan(&sealed); err != nil {
			return err
		}
		// 恢复失败时一起回滚租约。
		return restore(sealed)
	})
	return until, err
}

func checkBrowserLeaseUpdate(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrJobLeaseLost
	}
	return nil
}

func (repo *BotRepository) takeOverBrowserProfile(ctx context.Context, user int64, token string, job *BotJob, node string, until time.Time) error {
	args := browserProfileArgs(user, token, job, node)
	args["until"] = until
	return checkBrowserLeaseUpdate(repo.db.WithContext(ctx).Exec(`UPDATE browser_profiles p`+liveBrowserJob+`
		SET p.owner_job = NULL, p.owner_epoch = NULL, p.manual_until = @until
		WHERE p.user_id = @user AND p.token = @token
			AND p.owner_job = j.id AND p.owner_epoch = j.epoch`, args))
}

func (repo *BotRepository) renewBrowserProfile(ctx context.Context, user int64, token string, until time.Time) error {
	return checkBrowserLeaseUpdate(repo.db.WithContext(ctx).Table("browser_profiles").
		Where("user_id = ? AND token = ? AND manual_until > ?", user, token, time.Now()).
		Update("manual_until", until))
}

func (repo *BotRepository) saveBrowserProfile(ctx context.Context, user int64, token string, job *BotJob, node string, sealed []byte) error {
	db := repo.db.WithContext(ctx)
	if job == nil {
		return checkBrowserLeaseUpdate(db.Table("browser_profiles").
			Where("user_id = ? AND token = ? AND manual_until > ?", user, token, time.Now()).
			Update("ciphertext", sealed))
	}
	args := browserProfileArgs(user, token, job, node)
	args["sealed"] = sealed
	return checkBrowserLeaseUpdate(db.Exec(`UPDATE browser_profiles p`+liveBrowserJob+`
		SET p.ciphertext = @sealed
		WHERE p.user_id = @user AND p.token = @token
			AND p.owner_job = j.id AND p.owner_epoch = j.epoch`, args))
}

func (repo *BotRepository) releaseBrowserProfile(ctx context.Context, user int64, token string) error {
	return repo.db.WithContext(ctx).Table("browser_profiles").
		Where("user_id = ? AND token = ?", user, token).
		Updates(map[string]any{"owner_job": nil, "owner_epoch": nil, "token": nil, "manual_until": nil}).Error
}
