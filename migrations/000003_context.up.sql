-- 每个 bot 的上下文状态：一份压缩摘要 + 水位线。
-- 历史行本身一条都不删，只是 id <= first_kept_id 的部分不再发给模型。
create table bot_context (
  bot_id        bigint      not null,
  summary       mediumtext  not null,
  first_kept_id bigint      not null default 0,  -- 从这条 chat_history 开始原样发送
  tokens_before int         not null default 0,  -- 上次压缩前的估算值（排查用）
  updated_at    datetime(6) not null default current_timestamp(6) on update current_timestamp(6),
  primary key (bot_id),
  constraint fk_bot_context_bot foreign key (bot_id) references bots (id) on delete cascade
) engine = InnoDB default charset = utf8mb4 collate = utf8mb4_0900_as_cs;
