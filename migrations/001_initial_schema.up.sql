-- Deerngo Bot Phase 1 initial schema.
-- Handles are stored normalized: lowercase, trimmed, without a leading '@'.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";

CREATE TABLE subscribers (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    youtube_handle  VARCHAR(100) NOT NULL,
    display_name    VARCHAR(255) NOT NULL,
    subscribed_at   TIMESTAMP WITH TIME ZONE NOT NULL,
    source          VARCHAR(20) NOT NULL DEFAULT 'youtube_api',
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_subscribers_handle UNIQUE (youtube_handle),
    CONSTRAINT chk_subscribers_source CHECK (source IN ('youtube_api', 'streamer_bot')),
    CONSTRAINT chk_subscribers_handle CHECK (LENGTH(youtube_handle) > 0)
);

CREATE INDEX idx_subscribers_subscribed ON subscribers(subscribed_at DESC);
CREATE INDEX idx_subscribers_source ON subscribers(source);
CREATE INDEX idx_subscribers_handle_trgm ON subscribers USING gin (youtube_handle gin_trgm_ops);

CREATE TABLE donations (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    easydonate_id   VARCHAR(100) NOT NULL,
    donor_name      VARCHAR(255) NOT NULL,
    amount_thb      DECIMAL(12,2) NOT NULL,
    currency        VARCHAR(3) NOT NULL DEFAULT 'THB',
    donation_time   TIMESTAMP WITH TIME ZONE NOT NULL,
    message         TEXT,
    matched_handle  VARCHAR(100),
    match_status    VARCHAR(20) NOT NULL DEFAULT 'pending',
    match_score     DECIMAL(5,4),
    source          VARCHAR(20) NOT NULL DEFAULT 'webhook',
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_donations_easydonate UNIQUE (easydonate_id),
    CONSTRAINT fk_donations_subscriber FOREIGN KEY (matched_handle)
        REFERENCES subscribers(youtube_handle) ON DELETE SET NULL,
    CONSTRAINT chk_donations_match_status CHECK (match_status IN (
        'pending', 'matched', 'unmatched', 'manual_review'
    )),
    CONSTRAINT chk_donations_source CHECK (source IN ('webhook', 'api_poll')),
    CONSTRAINT chk_donations_amount CHECK (amount_thb > 0),
    CONSTRAINT chk_donations_donor CHECK (LENGTH(donor_name) > 0)
);

CREATE INDEX idx_donations_donor ON donations(donor_name);
CREATE INDEX idx_donations_time ON donations(donation_time DESC);
CREATE INDEX idx_donations_match_status ON donations(match_status);
CREATE INDEX idx_donations_matched_handle ON donations(matched_handle);
CREATE INDEX idx_donations_source ON donations(source);
CREATE INDEX idx_donations_donor_trgm ON donations USING gin (donor_name gin_trgm_ops);

CREATE TABLE viewer_points (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    youtube_handle  VARCHAR(100) NOT NULL,
    display_name    VARCHAR(255) NOT NULL,
    total_points    DECIMAL(12,2) NOT NULL DEFAULT 0,
    donation_count  INTEGER NOT NULL DEFAULT 0,
    last_donation   TIMESTAMP WITH TIME ZONE,
    created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_viewer_points_handle UNIQUE (youtube_handle),
    CONSTRAINT fk_viewer_points_subscriber FOREIGN KEY (youtube_handle)
        REFERENCES subscribers(youtube_handle) ON DELETE CASCADE,
    CONSTRAINT chk_viewer_points_total CHECK (total_points >= 0),
    CONSTRAINT chk_viewer_points_count CHECK (donation_count >= 0)
);

CREATE INDEX idx_viewer_points_total ON viewer_points(total_points DESC);
CREATE INDEX idx_viewer_points_name ON viewer_points(display_name);

CREATE TABLE oauth_tokens (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    provider            VARCHAR(50) NOT NULL,
    youtube_channel_id  VARCHAR(100) NOT NULL,
    refresh_token       TEXT NOT NULL,
    created_at          TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_oauth_provider_channel UNIQUE (provider, youtube_channel_id),
    CONSTRAINT chk_oauth_provider CHECK (provider IN ('youtube'))
);

CREATE INDEX idx_oauth_provider ON oauth_tokens(provider);
CREATE INDEX idx_oauth_channel ON oauth_tokens(youtube_channel_id);

CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_subscribers_updated
    BEFORE UPDATE ON subscribers
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_donations_updated
    BEFORE UPDATE ON donations
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_viewer_points_updated
    BEFORE UPDATE ON viewer_points
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER trg_oauth_tokens_updated
    BEFORE UPDATE ON oauth_tokens
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

-- The points synchronization guard is deliberately part of the initial schema.
-- It only reacts when a donation changes into the matched state, preventing
-- unrelated donation updates from adding points again.
CREATE OR REPLACE FUNCTION sync_viewer_points()
RETURNS TRIGGER AS $$
BEGIN
    IF OLD.match_status IS DISTINCT FROM NEW.match_status
       AND NEW.match_status = 'matched'
       AND NEW.matched_handle IS NOT NULL THEN
        INSERT INTO viewer_points (
            youtube_handle, display_name, total_points, donation_count, last_donation
        )
        VALUES (
            NEW.matched_handle,
            COALESCE(
                (SELECT display_name FROM subscribers WHERE youtube_handle = NEW.matched_handle),
                NEW.matched_handle
            ),
            NEW.amount_thb,
            1,
            NEW.donation_time
        )
        ON CONFLICT (youtube_handle) DO UPDATE SET
            total_points = viewer_points.total_points + EXCLUDED.total_points,
            donation_count = viewer_points.donation_count + EXCLUDED.donation_count,
            last_donation = GREATEST(viewer_points.last_donation, EXCLUDED.last_donation),
            display_name = COALESCE(
                (SELECT display_name FROM subscribers WHERE youtube_handle = EXCLUDED.youtube_handle),
                viewer_points.display_name
            );
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_donations_sync_points
    AFTER UPDATE ON donations
    FOR EACH ROW
    WHEN (OLD.match_status IS DISTINCT FROM NEW.match_status)
    EXECUTE FUNCTION sync_viewer_points();


