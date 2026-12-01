-- Prune reads the old rows by time, across models and entities (hm_history has the same index since 0005).
CREATE INDEX hm_signal_history_occurred_at ON hm_signal_history (occurred_at);
