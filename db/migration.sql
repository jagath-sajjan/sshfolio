-- Database migration for CTF security enhancements
-- Run this on your Turso database to add new columns

-- Add new columns to solves table
ALTER TABLE solves ADD COLUMN IF NOT EXISTS ip TEXT;
ALTER TABLE solves ADD COLUMN IF NOT EXISTS status TEXT DEFAULT 'pending';
ALTER TABLE solves ADD COLUMN IF NOT EXISTS flagged INTEGER DEFAULT 0;
ALTER TABLE solves ADD COLUMN IF NOT EXISTS flagged_reason TEXT;
ALTER TABLE solves ADD COLUMN IF NOT EXISTS flagged_at TEXT;
ALTER TABLE solves ADD COLUMN IF NOT EXISTS redeemed_ip TEXT;
ALTER TABLE solves ADD COLUMN IF NOT EXISTS attempts INTEGER DEFAULT 0;
ALTER TABLE solves ADD COLUMN IF NOT EXISTS created_at_ts INTEGER DEFAULT (strftime('%s', 'now'));

-- Create indexes for performance
CREATE INDEX IF NOT EXISTS idx_solves_hash ON solves(hash);
CREATE INDEX IF NOT EXISTS idx_solves_status ON solves(status);
CREATE INDEX IF NOT EXISTS idx_solves_flagged ON solves(flagged);
CREATE INDEX IF NOT EXISTS idx_solves_ip ON solves(ip);
CREATE INDEX IF NOT EXISTS idx_solves_created_at ON solves(created_at_ts);
CREATE INDEX IF NOT EXISTS idx_solves_redeemed_at ON solves(redeemed_at);

-- Create rate_limit table for persistent rate limiting
CREATE TABLE IF NOT EXISTS rate_limits (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ip TEXT NOT NULL,
    action TEXT NOT NULL, -- 'unlock', 'redeem', etc.
    window_start INTEGER NOT NULL,
    count INTEGER DEFAULT 1,
    UNIQUE(ip, action, window_start)
);

CREATE INDEX IF NOT EXISTS idx_rate_limits_ip_action ON rate_limits(ip, action);
CREATE INDEX IF NOT EXISTS idx_rate_limits_window ON rate_limits(window_start);

-- Create admin_audit table for tracking admin actions
CREATE TABLE IF NOT EXISTS admin_audit (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    admin_ip TEXT NOT NULL,
    action TEXT NOT NULL,
    target_id INTEGER,
    target_hash TEXT,
    details TEXT,
    created_at TEXT DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_admin_audit_created ON admin_audit(created_at);