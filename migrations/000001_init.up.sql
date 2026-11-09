-- 000001_init.up.sql —— users / apps / chat_history
-- 一个文件一个逻辑变更：全部是 CREATE TABLE，中途失败直接重来即可。
-- 字段类型与 internal/model 的 Go 类型对齐：int64 -> bigint（勿用 bigint unsigned，外键要类型完全一致）。

create table users (
  id         bigint       not null auto_increment,
  account    varchar(64)  not null,
  password   varchar(100) not null,
  age        int          not null default 0,
  created_at datetime(6)  not null default current_timestamp(6),
  primary key (id),
  unique key uk_users_account (account)
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;

create table apps (
  id            bigint       not null auto_increment,
  user_id       bigint       not null,
  name          varchar(64)  not null,
  system_prompt mediumtext   not null,
  model         varchar(64)  not null,
  created_at    datetime(6)  not null default current_timestamp(6),
  updated_at    datetime(6)  not null default current_timestamp(6) on update current_timestamp(6),
  primary key (id),
  key idx_apps_user (user_id, id),
  constraint fk_apps_user foreign key (user_id) references users (id) on delete cascade
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;

-- 一条消息一行，append-only。role/content/token 提列（要查要统计），
-- 只有 provider 特有的 tool_calls / tool 结果进 payload。
create table chat_history (
  id                bigint      not null auto_increment,
  app_id            bigint      not null,
  client_msg_id     varchar(64) null,
  role              varchar(16) not null,
  content           mediumtext  null,
  payload           json        null,
  model             varchar(64) null,
  prompt_tokens     int         null,
  completion_tokens int         null,
  created_at        datetime(6) not null default current_timestamp(6),
  primary key (id),
  key idx_chat_history_app (app_id, id),
  -- 多行 NULL 互不冲突，等价于「只对前端传了幂等键的消息唯一」
  unique key uk_chat_history_client (app_id, client_msg_id),
  constraint fk_chat_history_app foreign key (app_id) references apps (id) on delete cascade,
  constraint ck_chat_history_role check (role in ('system', 'user', 'assistant', 'tool'))
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;
