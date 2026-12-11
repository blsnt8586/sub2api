-- Adopt the new deadline where the old standard value was persisted explicitly.
-- Missing fields inherit Go defaults; leave other per-account overrides, pending
-- rotations, probation generations and active quarantines intact.
UPDATE provider_account_hybrid_health
SET policy = jsonb_set(policy, '{first_output_timeout_ms}', '45000'), updated_at = NOW()
WHERE policy->'first_output_timeout_ms' = '60000'::jsonb;
