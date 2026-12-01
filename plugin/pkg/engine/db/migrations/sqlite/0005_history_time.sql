-- Diagnostics asks for the transitions of every entity in a window (flapping) and for the oldest one: by time, across models.
CREATE INDEX hm_history_occurred_at ON hm_history (occurred_at);
