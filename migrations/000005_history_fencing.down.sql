alter table chat_history
  drop key idx_chat_history_job,
  drop column job_epoch,
  drop column job_id;
