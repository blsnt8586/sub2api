package service

import "errors"

var ErrTokenParkProgressConflict = errors.New("game progress changed in another session")

// Farm and Guga clients must echo the version they loaded. An empty token can create a
// new farm, while an existing farm requires an exact match. Both checks happen
// in this statement so concurrent tabs cannot silently overwrite each other.
const tokenParkFarmSaveSQL = `
 INSERT INTO token_park_progress (user_id, game_id, campaign_version, state)
 SELECT $1::bigint, $2::text, $3::text, $4::jsonb
 WHERE $5::text = '' OR EXISTS (
   SELECT 1 FROM token_park_progress
   WHERE user_id = $1::bigint AND game_id = $2::text AND campaign_version = $3::text AND updated_at::text = $5::text
 )
 ON CONFLICT (user_id, game_id, campaign_version)
 DO UPDATE SET state = EXCLUDED.state, updated_at = clock_timestamp()
 WHERE $5::text <> '' AND token_park_progress.updated_at::text = $5::text
 RETURNING updated_at::text
`
