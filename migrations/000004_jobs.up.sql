-- 持久化 bot 执行任务：真实任务状态以数据库为准，Redis 节点唤醒频道只负责轻量触发。
-- 即使节点宕机或唤醒信号丢失，兜底扫库仍可重新路由并恢复执行。
create table bot_jobs (
  id          bigint       not null auto_increment,
  bot_id      bigint       not null,
  user_id     bigint       not null,
  source      varchar(16)  not null default 'user',
  content     mediumtext   not null,
  status      varchar(16)  not null default 'pending',
  owner_node  varchar(128) not null default '',
  epoch       bigint       not null default 0,
  lease_until datetime(6)  null,
  created_at  datetime(6)  not null default current_timestamp(6),
  updated_at  datetime(6)  not null default current_timestamp(6) on update current_timestamp(6),
  primary key (id),
  key idx_bot_jobs_bot_status (bot_id, status, id),
  key idx_bot_jobs_status_lease (status, lease_until, id),
  constraint fk_bot_jobs_bot foreign key (bot_id) references bots (id) on delete cascade,
  constraint ck_bot_jobs_status check (status in ('pending', 'running', 'done', 'failed', 'canceled'))
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;
