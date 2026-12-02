package lomod

const sql21 = `
CREATE INDEX IF NOT EXISTS idx_asset_user_date ON asset(user_id, year, month, day);
ANALYZE asset;
`
