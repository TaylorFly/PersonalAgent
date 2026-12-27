-- One encrypted storageState per user. Ownership follows the existing bot job lease.
CREATE TABLE browser_profiles (
  user_id BIGINT NOT NULL PRIMARY KEY,
  ciphertext MEDIUMBLOB NULL,
  owner_job BIGINT NULL,
  owner_epoch BIGINT NULL,
  token VARBINARY(64) NULL,
  CONSTRAINT fk_browser_profiles_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB;
