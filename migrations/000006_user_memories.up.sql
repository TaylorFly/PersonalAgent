-- 用户级长期记忆：按 user_id 跨会话（bot）共享，脱离沙箱数据卷持久化在 MySQL 中。
-- 单表按 kind 区分：
--   soul   —— 人格设定（每个用户最多一条，未设置时代码回退到默认 SOUL）
--   user   —— 用户画像（按条目存储）
--   memory —— 助手笔记（按条目存储）
create table user_memories (
  id         bigint      not null auto_increment,
  user_id    bigint      not null,
  kind       varchar(16) not null,
  content    mediumtext  not null,
  created_at datetime(6) not null default current_timestamp(6),
  updated_at datetime(6) not null default current_timestamp(6) on update current_timestamp(6),
  primary key (id),
  key idx_user_memories_user_kind (user_id, kind, id),
  constraint fk_user_memories_user foreign key (user_id) references users (id) on delete cascade,
  constraint ck_user_memories_kind check (kind in ('soul', 'user', 'memory'))
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;
