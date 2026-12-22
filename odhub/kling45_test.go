package odhub

import (
	"bytes"
	"context"
	"encoding/base64"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func tinyValidPNG() []byte {
	// 1x1 transparent PNG
	b, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")
	return b
}

func tinyValidPNGDataURI() string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyValidPNG())
}

func TestKling45NormalizeRequestValidationTable(t *testing.T) {
	profile := kling45Profile{}
	wmFalse := false
	wmTrue := true

	tests := []struct {
		name           string
		input          *UnifiedInput
		wantErrCode    string
		wantDuration   int
		wantResolution string
		wantRatio      string
		wantAction     string
		wantWatermark  *bool
		wantRoles      []string
	}{
		{
			name:        "empty prompt rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "   "},
			wantErrCode: "invalid_request",
		},
		{
			name:           "defaults applied (1080p, 10s, 16:9)",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "sunset wave"},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:        "duration 0 rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 0},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "negative duration rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: -1},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "duration 2 below min rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 2},
			wantErrCode: "invalid_duration",
		},
		{
			name:           "duration 3 min boundary accepted",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 3, Resolution: "480p"},
			wantDuration:   3,
			wantResolution: "480p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:           "duration 45 max boundary accepted",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: "45", Resolution: "1080p"},
			wantDuration:   45,
			wantResolution: "1080p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:        "duration 46 above max rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 46},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "huge duration 999999 rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 999999},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "metadata duration bypass injection rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasMetaDur: true, MetaDuration: 999999},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "metadata duration uint64 overflow string rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasMetaDur: true, MetaDuration: "18446744073686646784"},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "fractional duration rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 5.5},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "conflicting top-level and metadata duration rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", HasDuration: true, DurationRaw: 5, HasMetaDur: true, MetaDuration: 10},
			wantErrCode: "invalid_duration",
		},
		{
			name:        "720p resolution rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Resolution: "720p"},
			wantErrCode: "invalid_resolution",
		},
		{
			name:        "unsupported tier size 1440p rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "1440p"},
			wantErrCode: "invalid_resolution",
		},
		{
			name:        "unsupported tier size 8k rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "8k"},
			wantErrCode: "invalid_resolution",
		},
		{
			name:           "kling std mode maps to 480p",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Mode: "std", HasMetaDur: true, MetaDuration: "6"},
			wantDuration:   6,
			wantResolution: "480p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:           "openai size 848x480 maps to 480p and 16:9",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "848x480"},
			wantDuration:   10,
			wantResolution: "480p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:           "openai size 1480x1080 maps to 1080p not 480p",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "1480x1080"},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "4:3",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:           "openai portrait size 1080x1920 maps to 1080p and 9:16",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "1080x1920"},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "9:16",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:           "openai portrait size 480x848 maps to 480p and 9:16",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "480x848"},
			wantDuration:   10,
			wantResolution: "480p",
			wantRatio:      "9:16",
			wantAction:     constant.TaskActionTextGenerate,
		},
		{
			name:        "unsupported pixel size 1280x720 rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "1280x720"},
			wantErrCode: "invalid_resolution",
		},
		{
			name:        "unsupported pixel size 2560x1440 rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "2560x1440"},
			wantErrCode: "invalid_resolution",
		},
		{
			name:        "unrecognized size string rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Size: "invalid"},
			wantErrCode: "invalid_resolution",
		},
		{
			name:        "T2V with adaptive ratio rejected",
			input:       &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Ratio: "adaptive"},
			wantErrCode: "invalid_ratio",
		},
		{
			name: "I2V with 16:9 ratio auto-normalized to adaptive",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "animate",
				Ratio:  "16:9",
				Images: []InputImage{{Source: tinyValidPNGDataURI(), Role: "first_frame"}},
			},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "adaptive",
			wantAction:     constant.TaskActionGenerate,
		},
		{
			name: "standalone last_frame rejected locally",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "end on this frame",
				Images: []InputImage{{Source: tinyValidPNGDataURI(), Role: "last_frame"}},
			},
			wantErrCode: "invalid_image_role",
		},
		{
			name: "last_frame followed by untagged image assigns first_frame and orders canonically",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "transition",
				Images: []InputImage{
					{Source: tinyValidPNGDataURI(), Role: "last_frame"},
					{Source: tinyValidPNGDataURI()},
				},
			},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "adaptive",
			wantAction:     constant.TaskActionFirstTailGenerate,
			wantRoles:      []string{"first_frame", "last_frame"},
		},
		{
			name: "first and last frames produce FIRST_TAIL_GENERATE action",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "transition",
				Images: []InputImage{
					{Source: tinyValidPNGDataURI(), Role: "first_frame"},
					{Source: tinyValidPNGDataURI(), Role: "last_frame"},
				},
			},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "adaptive",
			wantAction:     constant.TaskActionFirstTailGenerate,
		},
		{
			name: "more than 2 images rejected",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "too many",
				Images: []InputImage{
					{Source: tinyValidPNGDataURI()},
					{Source: tinyValidPNGDataURI()},
					{Source: tinyValidPNGDataURI()},
				},
			},
			wantErrCode: "invalid_images",
		},
		{
			name: "unsupported reference image role rejected",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "bad role",
				Images: []InputImage{{Source: tinyValidPNGDataURI(), Role: "reference"}},
			},
			wantErrCode: "invalid_image_role",
		},
		{
			name: "duplicate first_frame role rejected",
			input: &UnifiedInput{
				Model:  Kling45ModelID,
				Prompt: "dup role",
				Images: []InputImage{
					{Source: tinyValidPNGDataURI(), Role: "first_frame"},
					{Source: tinyValidPNGDataURI(), Role: "first_frame"},
				},
			},
			wantErrCode: "invalid_image_role",
		},
		{
			name:           "explicit watermark false preserved",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Watermark: &wmFalse},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
			wantWatermark:  &wmFalse,
		},
		{
			name:           "explicit watermark true preserved",
			input:          &UnifiedInput{Model: Kling45ModelID, Prompt: "wave", Watermark: &wmTrue},
			wantDuration:   10,
			wantResolution: "1080p",
			wantRatio:      "16:9",
			wantAction:     constant.TaskActionTextGenerate,
			wantWatermark:  &wmTrue,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			norm, taskErr := profile.NormalizeRequest(context.Background(), tc.input)
			if tc.wantErrCode != "" {
				require.NotNil(t, taskErr)
				assert.Equal(t, tc.wantErrCode, taskErr.Code)
				assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
				assert.True(t, taskErr.LocalError)
				return
			}
			require.Nil(t, taskErr)
			require.NotNil(t, norm)
			assert.Equal(t, tc.wantDuration, norm.Duration)
			assert.Equal(t, tc.wantResolution, norm.Resolution)
			assert.Equal(t, tc.wantRatio, norm.Ratio)
			assert.Equal(t, tc.wantAction, norm.Action)
			if tc.wantWatermark != nil {
				require.NotNil(t, norm.Watermark)
				assert.Equal(t, *tc.wantWatermark, *norm.Watermark)
			} else {
				assert.Nil(t, norm.Watermark)
			}
			if len(tc.wantRoles) > 0 {
				require.Len(t, norm.Images, len(tc.wantRoles))
				for i, role := range tc.wantRoles {
					assert.Equal(t, role, norm.Images[i].Role)
				}
			}
		})
	}
}

func TestKling45CustomSitePricingBillingAndStrippedFields(t *testing.T) {
	profile := kling45Profile{}
	customModel := &ODHubModel{
		UpstreamModel:    Kling45ModelID,
		PublicModel:      "kling-4.5",
		AdapterSupported: true,
		Enabled:          true,
	}
	// Custom independent manual pricing where 480p/1080p = 0.07 / 0.25 = 0.28 (not upstream 42/157).
	customModel.SetSitePricing(map[string]float64{
		"480p":  0.07,
		"1080p": 0.25,
	})

	req480 := &NormalizedRequest{UpstreamModel: Kling45ModelID, Resolution: "480p", Duration: 12}
	ratios, err := profile.ComputeBillingRatios(req480, customModel)
	require.NoError(t, err)
	assert.InDelta(t, 12.0, ratios["seconds"], 1e-9)
	assert.InDelta(t, 0.28, ratios["resolution"], 1e-9)

	// Verify exact new-api quota math with GroupRatio = 1.5 and QuotaPerUnit = 500,000.
	qpu := 500000.0
	groupRatio := 1.5
	baseQuota, err := common.QuotaFromFloatStrict(0.25 * qpu * groupRatio)
	require.NoError(t, err)
	finalQuota, clamp := common.QuotaFromFloatChecked(float64(baseQuota) * ratios["seconds"] * ratios["resolution"])
	assert.Nil(t, clamp)
	// Expected: 0.07 * 12 * 1.5 * 500000 = 630000 exact quota.
	assert.Equal(t, 630000, finalQuota)

	// Verify BuildUpstreamPayload preserves explicit false watermark and strips unsupported fields.
	wmFalse := false
	reqPayload := &NormalizedRequest{
		UpstreamModel: Kling45ModelID,
		Prompt:        "test prompt",
		Resolution:    "480p",
		Duration:      3,
		Ratio:         "16:9",
		Watermark:     &wmFalse,
	}
	payload, err := profile.BuildUpstreamPayload(reqPayload, nil)
	require.NoError(t, err)
	assert.Equal(t, false, payload["watermark"])
	_, hasAudio := payload["generate_audio"]
	_, hasReturnLast := payload["return_last_frame"]
	_, hasVideos := payload["videos"]
	_, hasAudios := payload["audios"]
	assert.False(t, hasAudio)
	assert.False(t, hasReturnLast)
	assert.False(t, hasVideos)
	assert.False(t, hasAudios)
}

func TestTaskAdaptorThreeProtocolEntryPoints(t *testing.T) {
	db := openODHubTestDB(t)
	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.PublicModel = "kling-4.5"
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.06, "1080p": 0.24})
	require.NoError(t, SaveModel(db, m))
	require.NoError(t, ReloadCacheWithDB(db))

	t.Run("OpenAI /v1/videos JSON with alias and metadata watermark false", func(t *testing.T) {
		body := `{"model":"kling-4.5","prompt":"ocean sunset","seconds":"5","size":"848x480","metadata":{"watermark":false,"generate_audio":false}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		ratios := adaptor.EstimateBilling(c, info)
		assert.InDelta(t, 5.0, ratios["seconds"], 1e-9)
		assert.InDelta(t, 0.25, ratios["resolution"], 1e-9) // 0.06 / 0.24
	})

	t.Run("OpenAI /v1/videos multipart upload with input_reference", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", "kling-4.5"))
		require.NoError(t, writer.WriteField("prompt", "animate portrait"))
		require.NoError(t, writer.WriteField("seconds", "4"))
		part, err := writer.CreateFormFile("input_reference", "frame.png")
		require.NoError(t, err)
		_, err = part.Write(tinyValidPNG())
		require.NoError(t, err)
		require.NoError(t, writer.Close())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &buf)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		assert.Equal(t, 4, norm.Duration)
		assert.Equal(t, "adaptive", norm.Ratio)
		require.Len(t, norm.Images, 1)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.NotEmpty(t, norm.Images[0].RawBytes)
	})

	t.Run("Kling wrapped /kling/v1/videos/image2video with image + image_tail and mode std", func(t *testing.T) {
		// Mirrors middleware.KlingRequestConvert() output format.
		body := `{"model":"kling-4.5","prompt":"reverse pan","metadata":{"model_name":"kling-4.5","prompt":"reverse pan","mode":"std","duration":"6","aspect_ratio":"16:9","image":"` + tinyValidPNGDataURI() + `","image_tail":"` + tinyValidPNGDataURI() + `"}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/video/generations", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		assert.Equal(t, "480p", norm.Resolution)
		assert.Equal(t, 6, norm.Duration)
		assert.Equal(t, "adaptive", norm.Ratio)
		assert.Equal(t, constant.TaskActionFirstTailGenerate, norm.Action)
		require.Len(t, norm.Images, 2)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, "last_frame", norm.Images[1].Role)
	})

	t.Run("Kling wrapped standalone image_tail without image rejected locally", func(t *testing.T) {
		body := `{"model":"kling-4.5","prompt":"tail only","metadata":{"model_name":"kling-4.5","prompt":"tail only","mode":"std","duration":"6","image_tail":"` + tinyValidPNGDataURI() + `"}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/video/generations", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		taskErr := adaptor.ValidateRequestAndSetAction(c, info)
		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_image_role", taskErr.Code)
		assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
	})
}
