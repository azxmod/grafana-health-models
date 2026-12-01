-- The custom evaluator kept its history under the model's file name (online-shop); every table keys a model by its ID
-- (custom/online-shop). Azure IDs start with a slash.
UPDATE hm_history SET model_id = CONCAT('custom/', model_id) WHERE model_id NOT LIKE '/%' AND model_id NOT LIKE 'custom/%';
UPDATE hm_signal_history SET model_id = CONCAT('custom/', model_id) WHERE model_id NOT LIKE '/%' AND model_id NOT LIKE 'custom/%';
UPDATE hm_entities SET model_id = CONCAT('custom/', model_id) WHERE model_id NOT LIKE '/%' AND model_id NOT LIKE 'custom/%';
