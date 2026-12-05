-- The records retention forgets events by time, across alerts.
CREATE INDEX hm_alert_events_occurred_at ON hm_alert_events (occurred_at);
