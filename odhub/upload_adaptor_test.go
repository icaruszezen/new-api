package odhub

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestThreeStepUploadNoAuthOnPutAndSameKeyBinding(t *testing.T) {
	const selectedKey = "sk-amr-pool-key-2"
	pngBytes := tinyValidPNG()

	var step1Auth, step2Auth, step2ContentType, step2CustomHeader, step3Auth string
	var putBody []byte
	var submitAuth, submitIdempotency, pollAuth string
	var submitPayload map[string]any

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/uploads":
			step1Auth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"asset_id":"ast_123","upload_url":"` + srv.URL + `/s3-signed-put?sig=xyz","upload_headers":{"Content-Type":"image/png","X-Amz-Meta-Test":"ok","Authorization":"should-be-stripped"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/s3-signed-put":
			step2Auth = r.Header.Get("Authorization")
			step2ContentType = r.Header.Get("Content-Type")
			step2CustomHeader = r.Header.Get("X-Amz-Meta-Test")
			putBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/uploads/ast_123/commit":
			step3Auth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"asset_id":"ast_123","status":"committed"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/videos/tasks":
			submitAuth = r.Header.Get("Authorization")
			submitIdempotency = r.Header.Get("Idempotency-Key")
			raw, _ := io.ReadAll(r.Body)
			_ = common.Unmarshal(raw, &submitPayload)
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"task_id":"vwt_abc","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/media/videos/tasks/vwt_abc":
			pollAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"task_id":"vwt_abc","status":"succeeded","content":{}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Build request context through TaskAdaptor -> BuildRequestBody -> submit -> FetchTask -> ParseTaskResult.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	bodyJSON := `{"model":"kling-4.5-preview","prompt":"cinematic lake","duration":4,"resolution":"480p","images":["` + tinyValidPNGDataURI() + `"]}`
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(bodyJSON))
	c.Request.Header.Set("Content-Type", "application/json")

	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeOpenDesign,
			ChannelBaseUrl: srv.URL,
			ApiKey:         selectedKey,
		},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{
			PublicTaskID: "task_public_001",
		},
	}

	adaptor := &TaskAdaptor{}
	adaptor.Init(info)

	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

	bodyReader, err := adaptor.BuildRequestBody(c, info)
	require.NoError(t, err)

	reqURL, err := adaptor.BuildRequestURL(info)
	require.NoError(t, err)
	httpReq, err := http.NewRequest(http.MethodPost, reqURL, bodyReader)
	require.NoError(t, err)
	require.NoError(t, adaptor.BuildRequestHeader(c, httpReq, info))

	resp, err := srv.Client().Do(httpReq)
	require.NoError(t, err)
	upstreamID, _, taskErr := adaptor.DoResponse(c, resp, info)
	require.Nil(t, taskErr)
	assert.Equal(t, "vwt_abc", upstreamID)

	// Verify Step 1, Step 3, Submit all used the exact same key; Step 2 MUST NOT send Authorization.
	assert.Equal(t, "Bearer "+selectedKey, step1Auth)
	assert.Empty(t, step2Auth, "presigned S3 PUT must never carry an Authorization header")
	assert.Equal(t, "image/png", step2ContentType)
	assert.Equal(t, "ok", step2CustomHeader)
	assert.Equal(t, pngBytes, putBody)
	assert.Equal(t, "Bearer "+selectedKey, step3Auth)
	assert.Equal(t, "Bearer "+selectedKey, submitAuth)
	assert.Equal(t, "task_public_001", submitIdempotency)
	assert.Equal(t, "adaptive", submitPayload["ratio"])

	// Verify InitTask persists the exact selected key onto PrivateData.Key.
	task := model.InitTask(constant.TaskPlatform("61"), info)
	assert.Equal(t, selectedKey, task.PrivateData.Key)

	// Verify FetchTask polls using task.PrivateData.Key and ParseTaskResult leaves Url empty for proxy.
	pollResp, err := adaptor.FetchTask(srv.URL, task.PrivateData.Key, map[string]any{"task_id": upstreamID}, "")
	require.NoError(t, err)
	defer pollResp.Body.Close()
	pollBody, err := io.ReadAll(pollResp.Body)
	require.NoError(t, err)
	assert.Equal(t, "Bearer "+selectedKey, pollAuth)

	taskInfo, err := adaptor.ParseTaskResult(pollBody)
	require.NoError(t, err)
	assert.Equal(t, string(model.TaskStatusSuccess), taskInfo.Status)
	assert.Empty(t, taskInfo.Url, "Url must be empty so task_polling constructs authenticated proxy URL")
}

func TestUploadRejectsInvalidMIMEAndOversizedImageLocally(t *testing.T) {
	upstreamHit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHit = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}

	t.Run("plain text disguised as png data URI rejected before hitting upstream", func(t *testing.T) {
		fake := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("<html>not an image</html>"))
		_, taskErr := ResolveAndUploadImages(context.Background(), client, "sk-test", []InputImage{
			{Source: fake, Role: "first_frame"},
		})
		require.NotNil(t, taskErr)
		assert.Equal(t, "unsupported_image_mime", taskErr.Code)
		assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		assert.False(t, upstreamHit)
	})

	t.Run("oversized >30MiB image rejected locally", func(t *testing.T) {
		huge := make([]byte, MaxUploadImageBytes+1)
		copy(huge, tinyValidPNG())
		_, taskErr := ResolveAndUploadImages(context.Background(), client, "sk-test", []InputImage{
			{RawBytes: huge, Role: "first_frame"},
		})
		require.NotNil(t, taskErr)
		assert.Equal(t, "image_too_large", taskErr.Code)
		assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		assert.False(t, upstreamHit)
	})

	t.Run("oversized base64 data URI rejected before decode", func(t *testing.T) {
		hugePayload := "data:image/png;base64," + strings.Repeat("A", (MaxUploadImageBytes+1024)*4/3)
		_, taskErr := ResolveAndUploadImages(context.Background(), client, "sk-test", []InputImage{
			{Source: hugePayload, Role: "first_frame"},
		})
		require.NotNil(t, taskErr)
		assert.Equal(t, "image_too_large", taskErr.Code)
		assert.False(t, upstreamHit)
	})

	t.Run("raw base64 PNG and JPEG accepted while non-image/oversized/ftp rejected", func(t *testing.T) {
		rawPNG := base64.StdEncoding.EncodeToString(tinyValidPNG())
		// Minimal valid JPEG SOI + APP0 header for http.DetectContentType("image/jpeg").
		jpegHeader := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0x01, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0xFF, 0xD9}
		rawJPEG := base64.StdEncoding.EncodeToString(jpegHeader)

		prepared, taskErr := PrepareAndValidateImages([]InputImage{
			{Source: rawPNG, Role: "first_frame"},
			{Source: rawJPEG, Role: "last_frame"},
		})
		require.Nil(t, taskErr)
		require.Len(t, prepared, 2)
		assert.Equal(t, "image/png", prepared[0].ContentType)
		assert.Equal(t, tinyValidPNG(), prepared[0].RawBytes)
		assert.Equal(t, "image/jpeg", prepared[1].ContentType)
		assert.Equal(t, jpegHeader, prepared[1].RawBytes)

		// Raw base64 of plain text must be rejected by magic-byte MIME check.
		rawText := base64.StdEncoding.EncodeToString([]byte("hello plain text not an image"))
		_, taskErr = PrepareAndValidateImages([]InputImage{{Source: rawText, Role: "first_frame"}})
		require.NotNil(t, taskErr)
		assert.Equal(t, "unsupported_image_mime", taskErr.Code)

		// Oversized raw base64 rejected before decode.
		hugeRaw := strings.Repeat("A", (MaxUploadImageBytes+1024)*4/3)
		_, taskErr = PrepareAndValidateImages([]InputImage{{Source: hugeRaw, Role: "first_frame"}})
		require.NotNil(t, taskErr)
		assert.Equal(t, "image_too_large", taskErr.Code)

		// Non-http(s) URL schemes like ftp:// remain rejected locally.
		_, taskErr = PrepareAndValidateImages([]InputImage{{Source: "ftp://example.com/a.png", Role: "first_frame"}})
		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_image", taskErr.Code)
	})
}

func TestBuildRequestBodyCachesUploadsPerKeyAndScopesCrossKeyIdempotency(t *testing.T) {
	var initCount atomic.Int32
	var putCount atomic.Int32
	var commitCount atomic.Int32

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/media/uploads":
			n := initCount.Add(1)
			assetID := "ast_key1"
			if n > 1 {
				assetID = "ast_key2"
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"asset_id":"` + assetID + `","upload_url":"` + srv.URL + `/s3-put","upload_headers":{"Content-Type":"image/png"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/s3-put":
			putCount.Add(1)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/commit"):
			commitCount.Add(1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"committed"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	bodyJSON := `{"model":"kling-4.5-preview","prompt":"retry test","duration":4,"resolution":"480p","images":["` + tinyValidPNGDataURI() + `"]}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(bodyJSON))
	c.Request.Header.Set("Content-Type", "application/json")

	info1 := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeOpenDesign,
			ChannelBaseUrl: srv.URL,
			ApiKey:         "sk-amr-key-1",
		},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: "task_pub_retry"},
	}
	adaptor := &TaskAdaptor{}
	adaptor.Init(info1)
	require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info1))

	// Attempt 1 with key-1: uploads once and gets unmodified auto Idempotency-Key.
	r1, err := adaptor.BuildRequestBody(c, info1)
	require.NoError(t, err)
	b1, _ := io.ReadAll(r1)
	assert.Contains(t, string(b1), `"ast_key1"`)
	req1, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/media/videos/tasks", nil)
	require.NoError(t, adaptor.BuildRequestHeader(c, req1, info1))
	assert.Equal(t, "task_pub_retry", req1.Header.Get("Idempotency-Key"))
	assert.Equal(t, int32(1), initCount.Load())
	assert.Equal(t, int32(1), putCount.Load())
	assert.Equal(t, int32(1), commitCount.Load())

	// Attempt 2 same-key retry: reuses cached asset without re-uploading, same Idempotency-Key.
	r2, err := adaptor.BuildRequestBody(c, info1)
	require.NoError(t, err)
	b2, _ := io.ReadAll(r2)
	assert.Contains(t, string(b2), `"ast_key1"`)
	req2, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/media/videos/tasks", nil)
	require.NoError(t, adaptor.BuildRequestHeader(c, req2, info1))
	assert.Equal(t, "task_pub_retry", req2.Header.Get("Idempotency-Key"))
	assert.Equal(t, int32(1), initCount.Load(), "same-key retry must reuse cached uploaded asset")

	// Attempt 3 cross-key failover to key-2: uploads fresh asset bound to key-2 and scopes auto Idempotency-Key.
	info2 := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeOpenDesign,
			ChannelBaseUrl: srv.URL,
			ApiKey:         "sk-amr-key-2",
		},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: "task_pub_retry"},
	}
	adaptor.Init(info2)
	r3, err := adaptor.BuildRequestBody(c, info2)
	require.NoError(t, err)
	b3, _ := io.ReadAll(r3)
	assert.Contains(t, string(b3), `"ast_key2"`)
	req3, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/media/videos/tasks", nil)
	require.NoError(t, adaptor.BuildRequestHeader(c, req3, info2))
	assert.Equal(t, "task_pub_retry-k1", req3.Header.Get("Idempotency-Key"))
	assert.Equal(t, int32(2), initCount.Load())

	// Client-supplied Idempotency-Key headers must NEVER be forwarded upstream because
	// reusing them across distinct submissions can return a duplicate upstream task_id
	// and cause double-billing/polling collisions; always use the server-derived key.
	c.Request.Header.Set("Idempotency-Key", "client-custom-idem-42")
	req4, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/media/videos/tasks", nil)
	require.NoError(t, adaptor.BuildRequestHeader(c, req4, info2))
	assert.Equal(t, "task_pub_retry-k1", req4.Header.Get("Idempotency-Key"))
}

func TestParseTaskResultAndConvertToOpenAIVideo(t *testing.T) {
	adaptor := &TaskAdaptor{}

	t.Run("failed with object error", func(t *testing.T) {
		info, err := adaptor.ParseTaskResult([]byte(`{"task_id":"vwt_1","status":"failed","error":{"code":"moderation","message":"prompt blocked"}}`))
		require.NoError(t, err)
		assert.Equal(t, string(model.TaskStatusFailure), info.Status)
		assert.Equal(t, "prompt blocked", info.Reason)
	})

	t.Run("cancelled treated as failure for auto-refund", func(t *testing.T) {
		info, err := adaptor.ParseTaskResult([]byte(`{"task_id":"vwt_2","status":"cancelled"}`))
		require.NoError(t, err)
		assert.Equal(t, string(model.TaskStatusFailure), info.Status)
		assert.Equal(t, "task cancelled", info.Reason)
	})

	t.Run("ConvertToOpenAIVideo exposes public task ID, seconds, size, and proxy URL", func(t *testing.T) {
		task := &model.Task{
			TaskID:     "task_pub_99",
			Status:     model.TaskStatusSuccess,
			Progress:   "100%",
			CreatedAt:  1700000000,
			FinishTime: 1700000100,
			Properties: model.Properties{OriginModelName: "kling-4.5"},
			PrivateData: model.TaskPrivateData{
				ResultURL: "https://example.com/v1/videos/task_pub_99/content",
				BillingContext: &model.TaskBillingContext{
					BillingSpec: "480p",
					OtherRatios: map[string]float64{"seconds": 15, "resolution": 1.0}, // equal-price promo still reports 480p
				},
			},
		}
		raw, err := adaptor.ConvertToOpenAIVideo(task)
		require.NoError(t, err)
		var out map[string]any
		require.NoError(t, common.Unmarshal(raw, &out))
		assert.Equal(t, "task_pub_99", out["id"])
		assert.Equal(t, "completed", out["status"])
		assert.Equal(t, "kling-4.5", out["model"])
		assert.Equal(t, "15", out["seconds"])
		assert.Equal(t, "480p", out["size"])
		assert.Equal(t, float64(1700000100), out["completed_at"])
	})

	t.Run("ConvertToOpenAIVideo maps NOT_START to queued and omits completed_at until terminal", func(t *testing.T) {
		for _, tc := range []struct {
			name            string
			status          model.TaskStatus
			finishTime      int64
			updatedAt       int64
			wantStatus      string
			wantCompletedAt bool
		}{
			{
				name:            "NOT_START maps to queued without completed_at",
				status:          model.TaskStatusNotStart,
				updatedAt:       1700000010,
				wantStatus:      "queued",
				wantCompletedAt: false,
			},
			{
				name:            "IN_PROGRESS omits completed_at even with updated_at",
				status:          model.TaskStatusInProgress,
				updatedAt:       1700000020,
				wantStatus:      "in_progress",
				wantCompletedAt: false,
			},
			{
				name:            "FAILURE includes completed_at",
				status:          model.TaskStatusFailure,
				finishTime:      1700000050,
				wantStatus:      "failed",
				wantCompletedAt: true,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				task := &model.Task{
					TaskID:     "task_pub_state",
					Status:     tc.status,
					CreatedAt:  1700000000,
					UpdatedAt:  tc.updatedAt,
					FinishTime: tc.finishTime,
					Properties: model.Properties{OriginModelName: "kling-4.5"},
				}
				raw, err := adaptor.ConvertToOpenAIVideo(task)
				require.NoError(t, err)
				var out map[string]any
				require.NoError(t, common.Unmarshal(raw, &out))
				assert.Equal(t, tc.wantStatus, out["status"])
				_, hasCompletedAt := out["completed_at"]
				assert.Equal(t, tc.wantCompletedAt, hasCompletedAt)
			})
		}
	})
}

func TestFetchTaskTreatsTransient429And5xxAsError(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":{"code":"rate_limit_exceeded","message":"try again later"}}`))
			}))
			defer srv.Close()

			adaptor := &TaskAdaptor{}
			resp, err := adaptor.FetchTask(srv.URL, "sk-test", map[string]any{"task_id": "vwt_123"}, "")
			assert.Nil(t, resp)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "transient upstream status")
		})
	}
}

func TestFetchTaskSanitizesMultiLineKeyFallback(t *testing.T) {
	var receivedAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task_id":"vwt_multi","status":"running"}`))
	}))
	defer srv.Close()

	adaptor := &TaskAdaptor{}
	resp, err := adaptor.FetchTask(srv.URL, "sk-key-first\nsk-key-second", map[string]any{"task_id": "vwt_multi"}, "")
	require.NoError(t, err)
	require.NotNil(t, resp)
	_ = resp.Body.Close()
	assert.Equal(t, "Bearer sk-key-first", receivedAuth)
}

func TestExtractMultipartInputSupportsURLFormFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	require.NoError(t, writer.WriteField("model", Kling45ModelID))
	require.NoError(t, writer.WriteField("prompt", "animate frames"))
	require.NoError(t, writer.WriteField("input_reference", "https://example.com/first.png"))
	require.NoError(t, writer.WriteField("last_frame", "https://example.com/last.png"))
	require.NoError(t, writer.Close())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &buf)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())

	input, taskErr := extractUnifiedInput(c)
	require.Nil(t, taskErr)
	require.Len(t, input.Images, 2)
	assert.Equal(t, "https://example.com/first.png", input.Images[0].Source)
	assert.Equal(t, "first_frame", input.Images[0].Role)
	assert.Equal(t, "https://example.com/last.png", input.Images[1].Source)
	assert.Equal(t, "last_frame", input.Images[1].Role)
}

func TestCorruptedSecondsRatioIgnoredSafely(t *testing.T) {
	adaptor := &TaskAdaptor{}
	for _, badSec := range []float64{math.Inf(1), math.NaN(), float64(relaycommon.MaxTaskDurationSeconds + 1)} {
		task := &model.Task{
			TaskID: "task_corrupt",
			Status: model.TaskStatusSuccess,
			PrivateData: model.TaskPrivateData{
				BillingContext: &model.TaskBillingContext{
					BillingSpec: "1080p",
					OtherRatios: map[string]float64{"seconds": badSec},
				},
			},
		}
		_, seconds := inferTaskSpec(task)
		assert.Equal(t, Kling45DefaultDuration, seconds)

		raw, err := adaptor.ConvertToOpenAIVideo(task)
		require.NoError(t, err)
		var out map[string]any
		require.NoError(t, common.Unmarshal(raw, &out))
		assert.Empty(t, out["seconds"])
	}
}

func TestFetchTaskNon2xxAndUnknownStatusDoNotTriggerFalseFailure(t *testing.T) {
	adaptor := &TaskAdaptor{}

	for _, status := range []int{
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusRequestTimeout,
	} {
		t.Run("FetchTask non-2xx "+http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":{"code":"auth_or_timeout","message":"temporary error"}}`))
			}))
			defer srv.Close()

			resp, err := adaptor.FetchTask(srv.URL, "sk-test", map[string]any{"task_id": "vwt_poll_1"}, "")
			assert.Nil(t, resp)
			require.Error(t, err)
		})
	}

	t.Run("ParseTaskResult returns error on unknown or empty status", func(t *testing.T) {
		for _, payload := range []string{
			`{"task_id":"vwt_1","status":"initializing"}`,
			`{"task_id":"vwt_1","status":""}`,
			`{"error":{"message":"unexpected gateway payload"}}`,
		} {
			info, err := adaptor.ParseTaskResult([]byte(payload))
			assert.Nil(t, info)
			require.Error(t, err)
		}
	})
}

func TestTaskAdaptorJSONImageMergeAndStrictInputValidation(t *testing.T) {
	db := openODHubTestDB(t)
	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.06, "1080p": 0.24})
	require.NoError(t, SaveModel(db, m))
	require.NoError(t, ReloadCacheWithDB(db))

	pngURI := tinyValidPNGDataURI()

	t.Run("top-level image plus metadata image_tail keeps both frames", func(t *testing.T) {
		body := `{"model":"kling-4.5-preview","prompt":"morph frames","duration":5,"image":"` + pngURI + `","metadata":{"image_tail":"` + pngURI + `"}}`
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
		assert.Equal(t, constant.TaskActionFirstTailGenerate, norm.Action)
		require.Len(t, norm.Images, 2)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, "last_frame", norm.Images[1].Role)
	})

	t.Run("JSON first_frame and last_frame fields are recognized", func(t *testing.T) {
		body := `{"model":"kling-4.5-preview","prompt":"frames","first_frame":"` + pngURI + `","last_frame":"` + pngURI + `"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		assert.Equal(t, constant.TaskActionFirstTailGenerate, norm.Action)
		require.Len(t, norm.Images, 2)
	})

	t.Run("malformed images, conflicting duration/seconds, and non-bool watermark return 400", func(t *testing.T) {
		badBodies := []struct {
			name     string
			body     string
			wantCode string
		}{
			{
				name:     "non-array images",
				body:     `{"model":"kling-4.5-preview","prompt":"p","images":"https://example.com/a.png"}`,
				wantCode: "invalid_images",
			},
			{
				name:     "malformed images element",
				body:     `{"model":"kling-4.5-preview","prompt":"p","images":[123]}`,
				wantCode: "invalid_images",
			},
			{
				name:     "conflicting top-level duration and seconds",
				body:     `{"model":"kling-4.5-preview","prompt":"p","duration":5,"seconds":10}`,
				wantCode: "invalid_duration",
			},
			{
				name:     "non-boolean watermark",
				body:     `{"model":"kling-4.5-preview","prompt":"p","watermark":"false"}`,
				wantCode: "invalid_request",
			},
		}
		for _, tc := range badBodies {
			t.Run(tc.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(tc.body))
				c.Request.Header.Set("Content-Type", "application/json")

				info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
				adaptor := &TaskAdaptor{}
				adaptor.Init(info)

				taskErr := adaptor.ValidateRequestAndSetAction(c, info)
				require.NotNil(t, taskErr)
				assert.Equal(t, tc.wantCode, taskErr.Code)
				assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
				assert.True(t, taskErr.LocalError)
			})
		}
	})

	t.Run("broken site pricing fails closed during ValidateRequestAndSetAction", func(t *testing.T) {
		corruptModel, err := GetModelByUpstream(db, Kling45ModelID)
		require.NoError(t, err)
		corruptModel.SetSitePricing(map[string]float64{"480p": 0, "1080p": 0.25})
		require.NoError(t, SaveModel(db, corruptModel))
		require.NoError(t, ReloadCacheWithDB(db))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5-preview","prompt":"p","duration":10,"resolution":"480p"}`))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		taskErr := adaptor.ValidateRequestAndSetAction(c, info)
		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_pricing", taskErr.Code)
	})

	t.Run("metadata.images preserves identical first and last loop frames", func(t *testing.T) {
		goodModel, err := GetModelByUpstream(db, Kling45ModelID)
		require.NoError(t, err)
		goodModel.SetSitePricing(map[string]float64{"480p": 0.06, "1080p": 0.24})
		require.NoError(t, SaveModel(db, goodModel))
		require.NoError(t, ReloadCacheWithDB(db))

		body := `{"model":"kling-4.5-preview","prompt":"seamless loop","duration":5,"metadata":{"images":["` + pngURI + `","` + pngURI + `"]}}`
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
		require.Len(t, norm.Images, 2, "identical first and last loop frames in metadata.images must both be kept")
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, "last_frame", norm.Images[1].Role)
		assert.Equal(t, constant.TaskActionFirstTailGenerate, norm.Action)
	})

	t.Run("non-string resolution or image JSON fields return 400 and empty duration string falls back to seconds", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			body     string
			wantCode string
		}{
			{
				name:     "numeric resolution",
				body:     `{"model":"kling-4.5-preview","prompt":"p","resolution":480}`,
				wantCode: "invalid_resolution",
			},
			{
				name:     "object image field",
				body:     `{"model":"kling-4.5-preview","prompt":"p","image":{"url":"https://example.com/a.png"}}`,
				wantCode: "invalid_images",
			},
			{
				name:     "numeric ratio",
				body:     `{"model":"kling-4.5-preview","prompt":"p","ratio":16}`,
				wantCode: "invalid_ratio",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(tc.body))
				c.Request.Header.Set("Content-Type", "application/json")
				info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
				adaptor := &TaskAdaptor{}
				adaptor.Init(info)
				taskErr := adaptor.ValidateRequestAndSetAction(c, info)
				require.NotNil(t, taskErr)
				assert.Equal(t, tc.wantCode, taskErr.Code)
				assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
			})
		}

		// Empty string duration with valid seconds is handled consistently with metadata duration.
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{"model":"kling-4.5-preview","prompt":"p","duration":"","seconds":6}`))
		c.Request.Header.Set("Content-Type", "application/json")
		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)
		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		assert.Equal(t, 6, norm.Duration)
	})

	t.Run("upload upstream HTTP status propagates through BuildRequestBody as NewAPIError", func(t *testing.T) {
		for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":"upstream upload error"}`))
			}))

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			body := `{"model":"kling-4.5-preview","prompt":"p","duration":5,"images":["` + pngURI + `"]}`
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
			c.Request.Header.Set("Content-Type", "application/json")

			info := &relaycommon.RelayInfo{
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelType:    constant.ChannelTypeOpenDesign,
					ChannelBaseUrl: srv.URL,
					ApiKey:         "sk-bad",
				},
				TaskRelayInfo: &relaycommon.TaskRelayInfo{},
			}
			adaptor := &TaskAdaptor{}
			adaptor.Init(info)
			require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))

			_, buildErr := adaptor.BuildRequestBody(c, info)
			srv.Close()
			require.Error(t, buildErr)
			var apiErr *types.NewAPIError
			require.ErrorAs(t, buildErr, &apiErr)
			assert.Equal(t, status, apiErr.StatusCode)
			assert.Equal(t, status, apiErr.UpstreamStatusCode())
		}
	})

	t.Run("ConvertToOpenAIVideo sanitizes fallback raw error text in task.Data", func(t *testing.T) {
		adaptor := &TaskAdaptor{}
		failedTask := &model.Task{
			TaskID: "task_fail_sanitize",
			Status: model.TaskStatusFailure,
			Data:   []byte(`{"task_id":"vwt_x","status":"failed","error":{"message":"dial tcp 10.0.0.5:443: connect: connection refused"}}`),
		}
		raw, err := adaptor.ConvertToOpenAIVideo(failedTask)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "10.0.0.5", "internal IP/network details in task.Data must be redacted before returning to clients")
	})
}

func TestExtractMultipartInputMetadataOrderingAndDeduplication(t *testing.T) {
	db := openODHubTestDB(t)
	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.06, "1080p": 0.24})
	require.NoError(t, SaveModel(db, m))
	require.NoError(t, ReloadCacheWithDB(db))

	pngBytes := tinyValidPNG()
	pngURI := tinyValidPNGDataURI()

	t.Run("deduplicates identical form URL and metadata image with same role", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "dedup test"))
		require.NoError(t, writer.WriteField("input_reference", pngURI))
		require.NoError(t, writer.WriteField("metadata", `{"first_frame":"`+pngURI+`"}`))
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
		require.Len(t, norm.Images, 1)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, constant.TaskActionGenerate, norm.Action)
	})

	t.Run("preserves form-first ordering for uploaded file plus metadata unlabeled image", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "morph file to metadata frame"))
		part, err := writer.CreateFormFile("input_reference", "first.png")
		require.NoError(t, err)
		_, err = part.Write(pngBytes)
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("metadata", `{"images":["`+pngURI+`"]}`))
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
		require.Len(t, norm.Images, 2)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, "first.png", norm.Images[0].Filename)
		assert.Equal(t, "last_frame", norm.Images[1].Role)
		assert.Equal(t, pngURI, norm.Images[1].Source)
		assert.Equal(t, constant.TaskActionFirstTailGenerate, norm.Action)
	})

	t.Run("preserves form-first ordering when both form images and metadata images are unlabeled", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "order test"))
		require.NoError(t, writer.WriteField("images", "https://example.com/form-first.png"))
		require.NoError(t, writer.WriteField("metadata", `{"images":["https://example.com/meta-last.png"]}`))
		require.NoError(t, writer.Close())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &buf)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		input, taskErr := extractUnifiedInput(c)
		require.Nil(t, taskErr)
		require.Len(t, input.Images, 2)
		assert.Equal(t, "https://example.com/form-first.png", input.Images[0].Source)
		assert.Equal(t, "https://example.com/meta-last.png", input.Images[1].Source)
	})

	t.Run("extracts named form URL before positional images file and trims blank metadata fallbacks", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model_name", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "named before positional"))
		require.NoError(t, writer.WriteField("resolution", "   "))
		require.NoError(t, writer.WriteField("first_frame", pngURI))
		part, err := writer.CreateFormFile("images", "tail.png")
		require.NoError(t, err)
		_, err = part.Write(pngBytes)
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("metadata", `{"resolution":"480p"}`))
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
		assert.Equal(t, "480p", norm.Resolution)
		require.Len(t, norm.Images, 2)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, pngURI, norm.Images[0].Source)
		assert.Equal(t, "last_frame", norm.Images[1].Role)
		assert.Equal(t, "tail.png", norm.Images[1].Filename)
	})

	t.Run("rejects file plus text field under same single-role key", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "file and text collision"))
		part, err := writer.CreateFormFile("input_reference", "first.png")
		require.NoError(t, err)
		_, err = part.Write(pngBytes)
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("input_reference", pngURI))
		require.NoError(t, writer.Close())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &buf)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		taskErr := adaptor.ValidateRequestAndSetAction(c, info)
		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_image_role", taskErr.Code)
		assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		assert.True(t, taskErr.LocalError)
	})

	t.Run("rejects duplicate text fields under same single-role key", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "duplicate first_frame text"))
		require.NoError(t, writer.WriteField("first_frame", pngURI))
		require.NoError(t, writer.WriteField("first_frame", pngURI))
		require.NoError(t, writer.Close())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &buf)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		taskErr := adaptor.ValidateRequestAndSetAction(c, info)
		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_image_role", taskErr.Code)
		assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		assert.True(t, taskErr.LocalError)
	})

	t.Run("rejects multiple uploaded files under same single-role key with metadata", func(t *testing.T) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		require.NoError(t, writer.WriteField("model", Kling45ModelID))
		require.NoError(t, writer.WriteField("prompt", "duplicate input_reference files"))
		p1, err := writer.CreateFormFile("input_reference", "a.png")
		require.NoError(t, err)
		_, err = p1.Write(pngBytes)
		require.NoError(t, err)
		p2, err := writer.CreateFormFile("input_reference", "b.png")
		require.NoError(t, err)
		_, err = p2.Write(pngBytes)
		require.NoError(t, err)
		require.NoError(t, writer.WriteField("metadata", `{"resolution":"480p"}`))
		require.NoError(t, writer.Close())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", &buf)
		c.Request.Header.Set("Content-Type", writer.FormDataContentType())

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		taskErr := adaptor.ValidateRequestAndSetAction(c, info)
		require.NotNil(t, taskErr)
		assert.Equal(t, "invalid_image_role", taskErr.Code)
		assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		assert.True(t, taskErr.LocalError)
	})
}

func TestFetchTaskBoundedTimeoutWhenRelayTimeoutZero(t *testing.T) {
	oldRelayTimeout := common.RelayTimeout
	common.RelayTimeout = 0
	service.InitHttpClient()
	t.Cleanup(func() {
		common.RelayTimeout = oldRelayTimeout
		service.InitHttpClient()
	})

	t.Run("times out when upstream stalls before headers", func(t *testing.T) {
		unblock := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-unblock:
			case <-r.Context().Done():
			}
		}))
		defer func() {
			close(unblock)
			srv.Close()
		}()

		adaptor := &TaskAdaptor{fetchTaskTimeout: 120 * time.Millisecond}
		resp, err := adaptor.FetchTask(srv.URL, "sk-test", map[string]any{"task_id": "vwt_hang_hdr"}, "")
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("times out when upstream stalls mid-body after 200 headers", func(t *testing.T) {
		unblock := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"task_id":"vwt_hang_body",`))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			select {
			case <-unblock:
			case <-r.Context().Done():
			}
		}))
		defer func() {
			close(unblock)
			srv.Close()
		}()

		adaptor := &TaskAdaptor{fetchTaskTimeout: 120 * time.Millisecond}
		resp, err := adaptor.FetchTask(srv.URL, "sk-test", map[string]any{"task_id": "vwt_hang_body"}, "")
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("response body remains readable by caller after FetchTask returns", func(t *testing.T) {
		expectedBody := `{"task_id":"vwt_ok_stream","status":"succeeded","content":{}}`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(expectedBody[:20]))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			_, _ = w.Write([]byte(expectedBody[20:]))
		}))
		defer srv.Close()

		adaptor := &TaskAdaptor{fetchTaskTimeout: time.Second}
		resp, err := adaptor.FetchTask(srv.URL, "sk-test", map[string]any{"task_id": "vwt_ok_stream"}, "")
		require.NoError(t, err)
		require.NotNil(t, resp)
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, expectedBody, string(body))

		info, err := adaptor.ParseTaskResult(body)
		require.NoError(t, err)
		assert.Equal(t, string(model.TaskStatusSuccess), info.Status)
	})

	t.Run("rejects oversized polling body above 4 MiB", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			chunk := bytes.Repeat([]byte("a"), 64*1024)
			for i := 0; i < 65; i++ {
				if _, err := w.Write(chunk); err != nil {
					return
				}
			}
		}))
		defer srv.Close()

		adaptor := &TaskAdaptor{fetchTaskTimeout: 2 * time.Second}
		resp, err := adaptor.FetchTask(srv.URL, "sk-test", map[string]any{"task_id": "vwt_huge"}, "")
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "exceeded")
	})

	t.Run("times out via configured HTTP proxy when RelayTimeout is zero", func(t *testing.T) {
		unblock := make(chan struct{})
		proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-unblock:
			case <-r.Context().Done():
			}
		}))
		defer func() {
			close(unblock)
			proxySrv.Close()
			service.InvalidateProxyClient(proxySrv.URL)
		}()

		adaptor := &TaskAdaptor{fetchTaskTimeout: 120 * time.Millisecond}
		resp, err := adaptor.FetchTask("http://upstream.invalid", "sk-test", map[string]any{"task_id": "vwt_proxy_hang"}, proxySrv.URL)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("strips Authorization on cross-host redirects in FetchTask and Client", func(t *testing.T) {
		fetchSetting := system_setting.GetFetchSetting()
		oldFetch := *fetchSetting
		fetchSetting.EnableSSRFProtection = false
		fetchSetting.AllowPrivateIp = true
		fetchSetting.AllowedPorts = nil
		t.Cleanup(func() {
			*fetchSetting = oldFetch
		})

		var pollTargetAuth, catalogTargetAuth string
		targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/poll-target":
				pollTargetAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"task_id":"vwt_redir","status":"running"}`))
			case "/models-target":
				catalogTargetAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"models":[]}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer targetSrv.Close()

		var sameOriginAuth string
		var originSrv *httptest.Server
		originSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/media/videos/tasks/vwt_redir":
				http.Redirect(w, r, targetSrv.URL+"/poll-target", http.StatusFound)
			case "/api/v1/media/videos/tasks/vwt_same_origin":
				http.Redirect(w, r, originSrv.URL+"/same-origin-target", http.StatusFound)
			case "/same-origin-target":
				sameOriginAuth = r.Header.Get("Authorization")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"task_id":"vwt_same_origin","status":"running"}`))
			case "/api/v1/media/models":
				http.Redirect(w, r, targetSrv.URL+"/models-target", http.StatusFound)
			default:
				http.NotFound(w, r)
			}
		}))
		defer originSrv.Close()

		adaptor := &TaskAdaptor{fetchTaskTimeout: time.Second}
		resp, err := adaptor.FetchTask(originSrv.URL, "sk-secret-poll", map[string]any{"task_id": "vwt_redir"}, "")
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Empty(t, pollTargetAuth, "cross-host redirect must strip Authorization header")

		sameResp, err := adaptor.FetchTask(originSrv.URL, "sk-secret-poll", map[string]any{"task_id": "vwt_same_origin"}, "")
		require.NoError(t, err)
		require.NoError(t, sameResp.Body.Close())
		assert.Equal(t, "Bearer sk-secret-poll", sameOriginAuth, "same-origin redirect should retain Authorization header")

		client, err := NewClient(originSrv.URL, "")
		require.NoError(t, err)
		_, statusCode, err := client.ListMediaModels(context.Background(), "sk-secret-catalog", false)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, statusCode)
		assert.Empty(t, catalogTargetAuth, "Client cross-host redirect must strip Authorization header")
	})
}

func TestAppendImagesFromMapRejectsNonStringObjectFields(t *testing.T) {
	db := openODHubTestDB(t)
	m, err := GetModelByUpstream(db, Kling45ModelID)
	require.NoError(t, err)
	m.Enabled = true
	m.SetSitePricing(map[string]float64{"480p": 0.06, "1080p": 0.24})
	require.NoError(t, SaveModel(db, m))
	require.NoError(t, ReloadCacheWithDB(db))

	pngURI := tinyValidPNGDataURI()

	badCases := []struct {
		name     string
		body     string
		wantCode string
	}{
		{
			name:     "numeric role inside images object",
			body:     `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":"` + pngURI + `","role":123}]}`,
			wantCode: "invalid_image_role",
		},
		{
			name:     "boolean role inside images object",
			body:     `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":"` + pngURI + `","role":true}]}`,
			wantCode: "invalid_image_role",
		},
		{
			name:     "array role inside metadata.images object",
			body:     `{"model":"kling-4.5-preview","prompt":"p","metadata":{"images":[{"url":"` + pngURI + `","role":["first_frame"]}]}}`,
			wantCode: "invalid_image_role",
		},
		{
			name:     "numeric url inside images object",
			body:     `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":123}]}`,
			wantCode: "invalid_images",
		},
		{
			name:     "nested object image_url inside images object",
			body:     `{"model":"kling-4.5-preview","prompt":"p","images":[{"image_url":{"url":"` + pngURI + `"}}]}`,
			wantCode: "invalid_images",
		},
		{
			name:     "non-string secondary source key alongside valid url",
			body:     `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":"` + pngURI + `","source":42}]}`,
			wantCode: "invalid_images",
		},
		{
			name:     "conflicting image source keys inside images object",
			body:     `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":"` + pngURI + `","image":"https://example.com/other.png"}]}`,
			wantCode: "invalid_images",
		},
		{
			name:     "duplicate first_frame inside metadata is not swallowed by single top-level first_frame",
			body:     `{"model":"kling-4.5-preview","prompt":"p","first_frame":"` + pngURI + `","metadata":{"first_frame":"` + pngURI + `","image":"` + pngURI + `"}}`,
			wantCode: "invalid_image_role",
		},
		{
			name:     "malformed metadata resolution type rejected even when top-level resolution is set",
			body:     `{"model":"kling-4.5-preview","prompt":"p","resolution":"480p","metadata":{"resolution":123}}`,
			wantCode: "invalid_resolution",
		},
		{
			name:     "malformed metadata watermark type rejected even when top-level watermark is set",
			body:     `{"model":"kling-4.5-preview","prompt":"p","watermark":true,"metadata":{"watermark":"bad"}}`,
			wantCode: "invalid_request",
		},
		{
			name:     "malformed aspect_ratio type rejected even when ratio is set",
			body:     `{"model":"kling-4.5-preview","prompt":"p","ratio":"16:9","aspect_ratio":123}`,
			wantCode: "invalid_ratio",
		},
		{
			name:     "null JSON body",
			body:     `null`,
			wantCode: "invalid_json",
		},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")

			info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
			adaptor := &TaskAdaptor{}
			adaptor.Init(info)

			taskErr := adaptor.ValidateRequestAndSetAction(c, info)
			require.NotNil(t, taskErr)
			assert.Equal(t, tc.wantCode, taskErr.Code)
			assert.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
			assert.True(t, taskErr.LocalError)
		})
	}

	t.Run("null role and case-insensitive metadata role deduplication accepted", func(t *testing.T) {
		body := `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":null,"image":"` + pngURI + `","role":"FIRST_FRAME"}],"metadata":{"first_frame":"` + pngURI + `"}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		require.Len(t, norm.Images, 1)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
	})

	t.Run("identical duplicate source keys inside images object are accepted", func(t *testing.T) {
		body := `{"model":"kling-4.5-preview","prompt":"p","images":[{"url":"` + pngURI + `","image":"` + pngURI + `","role":"first_frame"}]}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		require.Len(t, norm.Images, 1)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
	})

	t.Run("one-to-one metadata dedup preserves second identical loop frame in metadata.images", func(t *testing.T) {
		body := `{"model":"kling-4.5-preview","prompt":"p","images":["` + pngURI + `"],"metadata":{"images":["` + pngURI + `","` + pngURI + `"]}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		info := &relaycommon.RelayInfo{TaskRelayInfo: &relaycommon.TaskRelayInfo{}}
		adaptor := &TaskAdaptor{}
		adaptor.Init(info)

		require.Nil(t, adaptor.ValidateRequestAndSetAction(c, info))
		norm, ok := getNormalizedRequest(c)
		require.True(t, ok)
		require.Len(t, norm.Images, 2)
		assert.Equal(t, "first_frame", norm.Images[0].Role)
		assert.Equal(t, "last_frame", norm.Images[1].Role)
		assert.Equal(t, constant.TaskActionFirstTailGenerate, norm.Action)
	})
}
