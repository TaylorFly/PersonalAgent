-- 定时任务：到点往 bot 的队列里塞一个 job
create table bot_tasks (
  id          bigint      not null auto_increment,
  bot_id      bigint      not null,
  user_id     bigint      not null,
  cron        varchar(64) not null,
  prompt      text        not null,
  enabled     tinyint(1)  not null default 1,
  next_run_at datetime(6) not null,
  created_at  datetime(6) not null default current_timestamp(6),
  updated_at  datetime(6) not null default current_timestamp(6) on update current_timestamp(6),
  primary key (id),
  key idx_bot_tasks_due (enabled, next_run_at),
  key idx_bot_tasks_bot (bot_id),
  constraint fk_bot_tasks_bot foreign key (bot_id) references bots (id) on delete cascade
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;

-- 这条历史是用户说的还是定时任务触发的
alter table chat_history
  add column source varchar(16) not null default 'user' after role;
