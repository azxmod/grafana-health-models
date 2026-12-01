-- The state's tables as the store uses them: the old single table hm_documents goes, and so do the columns and
-- indexes no query reads (a model's owner, a window's start and end, when a card closed or a mute ended, the times of
-- intents and deliveries). A document's revision is now the kind's generation at its write, so each kind's
-- generation starts above every revision it holds: a revision is never used twice.
DROP TABLE IF EXISTS hm_documents;
DROP INDEX IF EXISTS hm_models_owner;
ALTER TABLE hm_models DROP COLUMN owner;
DROP INDEX IF EXISTS hm_maintenance_end_at;
ALTER TABLE hm_maintenance DROP COLUMN start_at;
ALTER TABLE hm_maintenance DROP COLUMN end_at;
DROP INDEX IF EXISTS hm_mutes_ended_at;
ALTER TABLE hm_mutes DROP COLUMN ended_at;
DROP INDEX IF EXISTS hm_cards_closed_at;
ALTER TABLE hm_cards DROP COLUMN closed_at;
DROP INDEX IF EXISTS hm_intents_changed_at;
DROP INDEX IF EXISTS hm_deliveries_changed_at;
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_models)) WHERE kind = 'model';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_teams)) WHERE kind = 'team';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_resource_types)) WHERE kind = 'catalog';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_tenants)) WHERE kind = 'tenant';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_cards)) WHERE kind = 'card';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_mutes)) WHERE kind = 'mute';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_intents)) WHERE kind = 'intent';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_maintenance)) WHERE kind = 'window';
UPDATE hm_state_gen SET gen = MAX(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_deliveries)) WHERE kind = 'delivery';
