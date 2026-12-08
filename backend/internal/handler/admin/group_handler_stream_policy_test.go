package admin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGroupRequestsDecodeRequireStream(t *testing.T) {
	var create CreateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"require_stream":true}`), &create))
	require.True(t, create.RequireStream)

	var update UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{"require_stream":false}`), &update))
	require.NotNil(t, update.RequireStream)
	require.False(t, *update.RequireStream)

	var omitted UpdateGroupRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	require.Nil(t, omitted.RequireStream)
}
