DROP TRIGGER IF EXISTS trg_donations_sync_points ON donations;
DROP TRIGGER IF EXISTS trg_subscribers_updated ON subscribers;
DROP TRIGGER IF EXISTS trg_donations_updated ON donations;
DROP TRIGGER IF EXISTS trg_viewer_points_updated ON viewer_points;
DROP TRIGGER IF EXISTS trg_oauth_tokens_updated ON oauth_tokens;

DROP FUNCTION IF EXISTS sync_viewer_points();
DROP FUNCTION IF EXISTS update_updated_at_column();

DROP TABLE IF EXISTS donations;
DROP TABLE IF EXISTS viewer_points;
DROP TABLE IF EXISTS oauth_tokens;
DROP TABLE IF EXISTS subscribers;

DROP EXTENSION IF EXISTS "pg_trgm";
DROP EXTENSION IF EXISTS "uuid-ossp";


