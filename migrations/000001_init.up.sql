create table users (
  id         bigint       not null auto_increment,
  account    varchar(64)  not null,
  password   varchar(100) not null,
  age        int          not null default 0,
  created_at datetime(6)  not null default current_timestamp(6),
  primary key (id),
  unique key uk_users_account (account)
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;

create table bots (
  id            bigint       not null auto_increment,
  user_id       bigint       not null,
  name          varchar(64)  not null,
  system_prompt mediumtext   not null,
  model         varchar(64)  not null,
  created_at    datetime(6)  not null default current_timestamp(6),
  updated_at    datetime(6)  not null default current_timestamp(6) on update current_timestamp(6),
  primary key (id),
  key idx_bot_user (user_id, id),
  constraint fk_bot_user foreign key (user_id) references users (id) on delete cascade
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;

create table chat_history (
  id                bigint      not null auto_increment,
  bot_id            bigint      not null,
  client_msg_id     varchar(64) null,
  role              varchar(16) not null,
  content           mediumtext  null,
  payload           json        null,
  model             varchar(64) null,
  prompt_tokens     int         null,
  completion_tokens int         null,
  created_at        datetime(6) not null default current_timestamp(6),
  primary key (id),
  key idx_chat_history_bot (bot_id, id),
  unique key uk_chat_history_client (bot_id, client_msg_id),
  constraint fk_chat_history_bot foreign key (bot_id) references bots (id) on delete cascade,
  constraint ck_chat_history_role check (role in ('system', 'user', 'assistant', 'tool'))
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;