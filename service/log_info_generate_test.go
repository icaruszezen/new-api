package service

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppendStreamStatusEmptyFailure(t *testing.T) {
	t.Run("zero-event EOF marks empty_failure and error stream status", func(t *testing.T) {
		ss := relaycommon.NewStreamStatus()
		ss.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
		ss.MarkNoEvent("", -1)

		other := map[string]interface{}{}
		appendStreamStatus(&relaycommon.RelayInfo{IsStream: true, StreamStatus: ss}, other)

		assert.Equal(t, true, other["empty_failure"])
		streamInfo, ok := other["stream_status"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, "error", streamInfo["status"])
	})

	t.Run("normal EOF with events stays ok without empty_failure", func(t *testing.T) {
		ss := relaycommon.NewStreamStatus()
		ss.SetEndReason(relaycommon.StreamEndReasonEOF, nil)

		other := map[string]interface{}{}
		appendStreamStatus(&relaycommon.RelayInfo{IsStream: true, StreamStatus: ss}, other)

		_, hasEmpty := other["empty_failure"]
		assert.False(t, hasEmpty)
		streamInfo, ok := other["stream_status"].(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, "ok", streamInfo["status"])
	})

	t.Run("client disconnect with zero events is not empty_failure", func(t *testing.T) {
		ss := relaycommon.NewStreamStatus()
		ss.SetEndReason(relaycommon.StreamEndReasonClientGone, nil)
		ss.MarkNoEvent("", -1)

		other := map[string]interface{}{}
		appendStreamStatus(&relaycommon.RelayInfo{IsStream: true, StreamStatus: ss}, other)

		_, hasEmpty := other["empty_failure"]
		assert.False(t, hasEmpty)
	})
}
