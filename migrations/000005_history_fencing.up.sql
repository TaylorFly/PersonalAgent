-- chat_history 关联所属任务与执行纪元，支持 Fencing Token 防脑裂写穿与故障接管时清理旧纪元半成品记录。
-- job_id = 0 表示历史存量数据；job_epoch = 0 表示跨重试持久存在的消息（如用户原始提问），不随旧纪元清理。
alter table chat_history
  add column job_id    bigint not null default 0 after source,
  add column job_epoch bigint not null default 0 after job_id,
  add key idx_chat_history_job (job_id, job_epoch, id);
