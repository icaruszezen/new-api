package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
)

func TestShouldDisableChannelSkipsLocalErrors(t *testing.T) {
	prevAutoDisable := common.AutomaticDisableChannelEnabled
	prevStatusCodes := operation_setting.AutomaticDisableStatusCodeRanges
	prevKeywords := operation_setting.AutomaticDisableKeywords
	t.Cleanup(func() {
		common.AutomaticDisableChannelEnabled = prevAutoDisable
		operation_setting.AutomaticDisableStatusCodeRanges = prevStatusCodes
		operation_setting.AutomaticDisableKeywords = prevKeywords
	})
	common.AutomaticDisableChannelEnabled = true
	operation_setting.AutomaticDisableStatusCodeRanges = []operation_setting.StatusCodeRange{
		{Start: http.StatusUnauthorized, End: http.StatusUnauthorized},
	}
	operation_setting.AutomaticDisableKeywords = []string{"permission denied"}

	upstreamKeyErr := types.WithOpenAIError(types.OpenAIError{Message: "invalid api key"}, http.StatusUnauthorized)

	for _, tc := range []struct {
		name        string
		err         *types.NewAPIError
		wantSource  string
		wantDisable bool
	}{
		{name: "channel config error disables", err: types.NewError(errors.New("bad override"), types.ErrorCodeChannelParamOverrideInvalid), wantSource: "channel", wantDisable: true},
		{name: "upstream unauthorized error disables", err: upstreamKeyErr, wantSource: "upstream", wantDisable: true},
		{name: "adaptor upstream bad response status disables", err: types.NewErrorWithStatusCode(errors.New("bad status"), types.ErrorCodeBadResponseStatusCode, http.StatusUnauthorized), wantSource: "upstream", wantDisable: true},
		{name: "local error with disable status code does not disable", err: types.NewErrorWithStatusCode(errors.New("bad image"), types.ErrorCodeConvertRequestFailed, http.StatusUnauthorized), wantSource: "local", wantDisable: false},
		{name: "local error carrying disable keyword from client input does not disable", err: types.NewError(errors.New("fetch https://x.invalid/Permission denied failed"), types.ErrorCodeConvertRequestFailed), wantSource: "local", wantDisable: false},
		{name: "override condition type mismatch does not disable", err: types.NewErrorWithStatusCode(errors.New("comparison failed for path temperature"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry()), wantSource: "local", wantDisable: false},
		{name: "local wrapper around upstream key error disables", err: types.NewErrorWithStatusCode(upstreamKeyErr, types.ErrorCodeInvalidRequest, http.StatusUnauthorized), wantSource: "upstream", wantDisable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantSource, RelayErrorSource(tc.err))
			assert.Equal(t, tc.wantDisable, ShouldDisableChannel(tc.err))
		})
	}
}
