-- The browser manager owns active tabs in memory. Keep encrypted website data.
ALTER TABLE browser_profiles
  DROP COLUMN owner_job,
  DROP COLUMN owner_epoch,
  DROP COLUMN token,
  DROP COLUMN manual_until;
