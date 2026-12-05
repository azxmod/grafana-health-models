-- The state's tables as the store uses them: the old single table hm_documents goes, and so do the columns and
-- indexes no query reads (a model's owner, a window's start and end, when a card closed or a mute ended, the times of
-- intents and deliveries). A document's revision is now the kind's generation at its write, so each kind's
-- generation starts above every revision it holds: a revision is never used twice.
-- MySQL's DDL commits at once, so a stop partway leaves some of it done: each step first looks whether it is needed.
-- A column's own single-column index goes with it.
DROP TABLE IF EXISTS hm_documents;
SET @s = (SELECT IF(COUNT(*) > 0, 'ALTER TABLE hm_models DROP COLUMN owner', 'DO 0') FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'hm_models' AND column_name = 'owner');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
SET @s = (SELECT IF(COUNT(*) > 0, 'ALTER TABLE hm_maintenance DROP COLUMN start_at', 'DO 0') FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'hm_maintenance' AND column_name = 'start_at');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
SET @s = (SELECT IF(COUNT(*) > 0, 'ALTER TABLE hm_maintenance DROP COLUMN end_at', 'DO 0') FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'hm_maintenance' AND column_name = 'end_at');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
SET @s = (SELECT IF(COUNT(*) > 0, 'ALTER TABLE hm_mutes DROP COLUMN ended_at', 'DO 0') FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'hm_mutes' AND column_name = 'ended_at');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
SET @s = (SELECT IF(COUNT(*) > 0, 'ALTER TABLE hm_cards DROP COLUMN closed_at', 'DO 0') FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'hm_cards' AND column_name = 'closed_at');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
SET @s = (SELECT IF(COUNT(*) > 0, 'DROP INDEX hm_intents_changed_at ON hm_intents', 'DO 0') FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'hm_intents' AND index_name = 'hm_intents_changed_at');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
SET @s = (SELECT IF(COUNT(*) > 0, 'DROP INDEX hm_deliveries_changed_at ON hm_deliveries', 'DO 0') FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = 'hm_deliveries' AND index_name = 'hm_deliveries_changed_at');
PREPARE st FROM @s;
EXECUTE st;
DEALLOCATE PREPARE st;
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_models)) WHERE kind = 'model';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_teams)) WHERE kind = 'team';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_resource_types)) WHERE kind = 'catalog';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_tenants)) WHERE kind = 'tenant';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_cards)) WHERE kind = 'card';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_mutes)) WHERE kind = 'mute';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_intents)) WHERE kind = 'intent';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_maintenance)) WHERE kind = 'window';
UPDATE hm_state_gen SET gen = GREATEST(gen, (SELECT COALESCE(MAX(rev), 0) FROM hm_deliveries)) WHERE kind = 'delivery';
