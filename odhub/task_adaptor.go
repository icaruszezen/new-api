package odhub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	taskdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	taskcommon "github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
)

const (
	contextKeyNormalizedReq  = "odhub_normalized_req"
	contextKeyODModel        = "odhub_model"
	contextKeyBillingRatios  = "odhub_billing_ratios"
	contextKeyUploadedAssets = "odhub_uploaded_assets"
)

type cachedUploadedAssets struct {
	assetsByKey map[string][]UploadedAsset
	keyOrder    map[string]int
}

type upstreamTaskSubmitResponse struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
}

type upstreamTaskStatusResponse struct {
	TaskID  string          `json:"task_id"`
	Status  string          `json:"status"`
	Content json.RawMessage `json:"content,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
	Message string          `json:"message,omitempty"`
}

// TaskAdaptor adapts OpenDesign async video tasks to new-api's unified task relay
// (/v1/videos, /v1/video/generations, /kling/v1/videos/*).
type TaskAdaptor struct {
	taskcommon.BaseBilling
	ChannelType      int
	apiKey           string
	baseURL          string
	proxy            string
	fetchTaskTimeout time.Duration
}

func NewTaskAdaptor() channel.TaskAdaptor {
	return &TaskAdaptor{}
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.baseURL = DefaultBaseURL
	if info == nil {
		return
	}
	if info.ChannelMeta != nil {
		a.ChannelType = info.ChannelType
		if trimmed := strings.TrimRight(strings.TrimSpace(info.ChannelBaseUrl), "/"); trimmed != "" {
			a.baseURL = trimmed
		}
		a.apiKey = info.ApiKey
		a.proxy = strings.TrimSpace(info.ChannelSetting.Proxy)
	}
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *taskdto.TaskError {
	if info.Action == constant.TaskActionRemix {
		return service.TaskErrorWrapperLocal(fmt.Errorf("remix is not supported by OpenDesign"), "unsupported_action", http.StatusBadRequest)
	}

	// Reuse validated & image-prepared request across same-request channel/key retries
	// so remote image URLs are not re-downloaded multiple times.
	if cachedReq, ok := getNormalizedRequest(c); ok {
		if info.OriginModelName == "" {
			info.OriginModelName = cachedReq.PublicModel
		}
		info.Action = cachedReq.Action
		if info.TaskRelayInfo != nil {
			info.BillingSpec = cachedReq.Resolution
		}
		return nil
	}

	input, taskErr := extractUnifiedInput(c)
	if taskErr != nil {
		return taskErr
	}

	if strings.TrimSpace(input.Model) == "" {
		input.Model = strings.TrimSpace(info.OriginModelName)
	}
	if strings.TrimSpace(input.Model) == "" {
		return service.TaskErrorWrapperLocal(fmt.Errorf("model field is required"), "missing_model", http.StatusBadRequest)
	}

	odModel := GetCachedModelByPublicOrUpstream(input.Model)
	upstreamModel := input.Model
	if odModel != nil && strings.TrimSpace(odModel.UpstreamModel) != "" {
		upstreamModel = odModel.UpstreamModel
	} else if mappingRaw := common.GetContextKeyString(c, constant.ContextKeyChannelModelMapping); mappingRaw != "" && mappingRaw != "{}" {
		var modelMap map[string]string
		if err := common.UnmarshalJsonStr(mappingRaw, &modelMap); err == nil {
			if mapped := strings.TrimSpace(modelMap[input.Model]); mapped != "" {
				upstreamModel = mapped
				odModel = GetCachedModelByPublicOrUpstream(mapped)
			}
		}
	}

	profile := GetProfile(upstreamModel)
	if profile == nil {
		return service.TaskErrorWrapperLocal(
			fmt.Errorf("model %q is not supported by OpenDesign Hub", input.Model),
			"unsupported_model",
			http.StatusBadRequest,
		)
	}

	normReq, taskErr := profile.NormalizeRequest(c.Request.Context(), input)
	if taskErr != nil {
		return taskErr
	}

	// Validate billing ratios before pre-consume so broken pricing config fails closed
	// rather than silently falling back to a 1-second charge in EstimateBilling.
	billingRatios, err := profile.ComputeBillingRatios(normReq, odModel)
	if err != nil {
		return service.TaskErrorWrapperLocal(
			fmt.Errorf("invalid billing configuration for %s: %w", input.Model, err),
			"invalid_pricing",
			http.StatusInternalServerError,
		)
	}

	// Validate & prepare image bytes (size <= 30 MiB, magic-byte JPEG/PNG, SSRF-safe URL fetch)
	// here before quota pre-consume so bad client inputs return HTTP 400 LocalError.
	if len(normReq.Images) > 0 {
		preparedImages, imgErr := PrepareAndValidateImages(normReq.Images)
		if imgErr != nil {
			return imgErr
		}
		normReq.Images = preparedImages
	}

	if info.OriginModelName == "" {
		info.OriginModelName = input.Model
	}
	info.Action = normReq.Action
	if info.TaskRelayInfo != nil {
		info.BillingSpec = normReq.Resolution
	}

	// Store immutable validated request, model snapshot, and billing ratios so
	// EstimateBilling and BuildRequestBody use identical parameters.
	c.Set(contextKeyNormalizedReq, normReq)
	c.Set(contextKeyBillingRatios, billingRatios)
	if odModel != nil {
		c.Set(contextKeyODModel, odModel)
	}
	c.Set("task_request", relaycommon.TaskSubmitReq{
		Model:    input.Model,
		Prompt:   normReq.Prompt,
		Duration: normReq.Duration,
		Seconds:  strconv.Itoa(normReq.Duration),
		Size:     normReq.Resolution,
	})
	return nil
}

func (a *TaskAdaptor) EstimateBilling(c *gin.Context, info *relaycommon.RelayInfo) map[string]float64 {
	if c != nil {
		if v, exists := c.Get(contextKeyBillingRatios); exists {
			if cached, ok := v.(map[string]float64); ok && len(cached) > 0 {
				copied := make(map[string]float64, len(cached))
				for k, val := range cached {
					copied[k] = val
				}
				return copied
			}
		}
	}
	normReq, ok := getNormalizedRequest(c)
	if !ok {
		return nil
	}
	profile := GetProfile(normReq.UpstreamModel)
	if profile == nil {
		return nil
	}
	var odModel *ODHubModel
	if v, exists := c.Get(contextKeyODModel); exists {
		odModel, _ = v.(*ODHubModel)
	}
	if odModel == nil {
		odModel = GetCachedModelByPublicOrUpstream(normReq.PublicModel)
	}
	if odModel == nil {
		odModel = GetCachedModelByPublicOrUpstream(normReq.UpstreamModel)
	}
	ratios, err := profile.ComputeBillingRatios(normReq, odModel)
	if err != nil {
		return nil
	}
	return ratios
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	base := a.baseURL
	if base == "" {
		base = DefaultBaseURL
	}
	return fmt.Sprintf("%s/api/v1/media/videos/tasks", strings.TrimRight(base, "/")), nil
}

func (a *TaskAdaptor) BuildRequestHeader(c *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// Always derive Idempotency-Key from this submission's server-generated PublicTaskID
	// (never forward client-supplied Idempotency-Key) so cross-request client replays
	// cannot cause duplicate local billing with colliding upstream task IDs while retries
	// within the same request remain idempotent.
	var idempotencyKey string
	if info != nil {
		idempotencyKey = strings.TrimSpace(info.PublicTaskID)
		// When I2V failover retries on a different key with freshly uploaded asset_ids,
		// scope the auto-generated Idempotency-Key per key slot to avoid payload hash mismatch.
		if idempotencyKey != "" {
			if v, exists := c.Get(contextKeyUploadedAssets); exists {
				if cache, ok := v.(*cachedUploadedAssets); ok && cache != nil {
					if slot, okSlot := cache.keyOrder[a.apiKey]; okSlot && slot > 0 {
						idempotencyKey = fmt.Sprintf("%s-k%d", idempotencyKey, slot)
					}
				}
			}
		}
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	normReq, ok := getNormalizedRequest(c)
	if !ok {
		return nil, fmt.Errorf("missing normalized OpenDesign request in context")
	}
	profile := GetProfile(normReq.UpstreamModel)
	if profile == nil {
		return nil, fmt.Errorf("unsupported OpenDesign model %q", normReq.UpstreamModel)
	}

	var uploaded []UploadedAsset
	if len(normReq.Images) > 0 {
		var uploadCache *cachedUploadedAssets
		if v, exists := c.Get(contextKeyUploadedAssets); exists {
			uploadCache, _ = v.(*cachedUploadedAssets)
		}
		if uploadCache == nil {
			uploadCache = &cachedUploadedAssets{
				assetsByKey: make(map[string][]UploadedAsset, 2),
				keyOrder:    make(map[string]int, 2),
			}
			c.Set(contextKeyUploadedAssets, uploadCache)
		}
		if cached, okCached := uploadCache.assetsByKey[a.apiKey]; okCached {
			uploaded = cached
		} else {
			client, err := NewClient(a.baseURL, a.proxy)
			if err != nil {
				return nil, err
			}
			var taskErr *taskdto.TaskError
			uploaded, taskErr = ResolveAndUploadImages(c.Request.Context(), client, a.apiKey, normReq.Images)
			if taskErr != nil {
				statusCode := taskErr.StatusCode
				if statusCode <= 0 {
					statusCode = http.StatusBadGateway
				}
				opts := make([]types.NewAPIErrorOptions, 0, 2)
				if taskErr.UpstreamStatusCode > 0 {
					opts = append(opts, types.ErrOptionWithUpstreamStatusCode(taskErr.UpstreamStatusCode))
				}
				if taskErr.LocalError {
					opts = append(opts, types.ErrOptionWithSkipRetry())
				}
				return nil, types.NewErrorWithStatusCode(
					fmt.Errorf("%s: %s", taskErr.Code, taskErr.Message),
					types.ErrorCode(taskErr.Code),
					statusCode,
					opts...,
				)
			}
			uploadCache.keyOrder[a.apiKey] = len(uploadCache.assetsByKey)
			uploadCache.assetsByKey[a.apiKey] = uploaded
		}
	}

	payload, err := profile.BuildUpstreamPayload(normReq, uploaded)
	if err != nil {
		return nil, err
	}
	bodyBytes, err := common.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(bodyBytes), nil
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (taskID string, taskData []byte, taskErr *taskdto.TaskError) {
	if resp == nil || resp.Body == nil {
		taskErr = service.TaskErrorWrapper(fmt.Errorf("upstream response body is nil"), "read_response_body_failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		taskErr = service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
		return
	}

	var parsed upstreamTaskSubmitResponse
	if err := common.Unmarshal(responseBody, &parsed); err != nil {
		taskErr = service.TaskErrorWrapper(errors.Wrapf(err, "body: %s", truncateErrorBody(responseBody)), "unmarshal_response_body_failed", http.StatusInternalServerError)
		return
	}
	if strings.TrimSpace(parsed.TaskID) == "" {
		taskErr = service.TaskErrorWrapper(fmt.Errorf("upstream response missing task_id"), "invalid_response", http.StatusBadGateway)
		return
	}

	ov := dto.NewOpenAIVideo()
	ov.ID = info.PublicTaskID
	ov.TaskID = info.PublicTaskID
	ov.Model = info.OriginModelName
	ov.Status = mapOpenDesignStatusToVideoStatus(parsed.Status)
	ov.CreatedAt = time.Now().Unix()

	if normReq, ok := getNormalizedRequest(c); ok {
		ov.Seconds = strconv.Itoa(normReq.Duration)
		ov.Size = normReq.Resolution
	}

	c.JSON(http.StatusOK, ov)
	return parsed.TaskID, responseBody, nil
}

func (a *TaskAdaptor) FetchTask(baseUrl, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	base := strings.TrimRight(strings.TrimSpace(baseUrl), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	uri := fmt.Sprintf("%s/api/v1/media/videos/tasks/%s", base, url.PathEscape(strings.TrimSpace(taskID)))

	timeout := a.fetchTaskTimeout
	if timeout <= 0 {
		timeout = defaultClientTimeout
	}
	ctx, cancel := withDefaultTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}
	authKey := strings.TrimSpace(key)
	if lines := NormalizeAPIKeyLines(authKey); len(lines) > 0 {
		authKey = lines[0]
	}
	req.Header.Set("Authorization", "Bearer "+authKey)
	req.Header.Set("Accept", "application/json")

	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	client = cloneClientStripCrossOriginAuth(client, timeout)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	origBody := resp.Body
	defer origBody.Close()

	// Treat any non-2xx polling status as an error so task_polling retries later
	// instead of passing an error payload into ParseTaskResult and falsely failing
	// and refunding an active upstream video job.
	if resp.StatusCode/100 != 2 {
		errBody, _ := io.ReadAll(io.LimitReader(origBody, 4096))
		if resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError {
			return nil, fmt.Errorf("transient upstream status HTTP %d: %s", resp.StatusCode, truncateErrorBody(errBody))
		}
		return nil, fmt.Errorf("unexpected upstream status HTTP %d: %s", resp.StatusCode, truncateErrorBody(errBody))
	}

	// Read and close the upstream response body while the bounded request context
	// is still active, then return an in-memory ReadCloser so service/task_polling.go
	// can read resp.Body safely after FetchTask returns and defer cancel() runs.
	const maxPollResponseBytes = 4 * 1024 * 1024
	respBody, err := io.ReadAll(io.LimitReader(origBody, maxPollResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read upstream task status body failed: %w", err)
	}
	if len(respBody) > maxPollResponseBytes {
		return nil, fmt.Errorf("upstream task status response exceeded %d bytes", maxPollResponseBytes)
	}
	resp.Body = io.NopCloser(bytes.NewReader(respBody))
	resp.ContentLength = int64(len(respBody))
	return resp, nil
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var parsed upstreamTaskStatusResponse
	if err := common.Unmarshal(respBody, &parsed); err != nil {
		return nil, errors.Wrap(err, "unmarshal OpenDesign task result failed")
	}

	info := &relaycommon.TaskInfo{
		TaskID: parsed.TaskID,
		Code:   0,
	}

	switch strings.ToLower(strings.TrimSpace(parsed.Status)) {
	case "queued", "pending":
		info.Status = model.TaskStatusQueued
		info.Progress = taskcommon.ProgressQueued
	case "running", "processing", "in_progress":
		info.Status = model.TaskStatusInProgress
		info.Progress = taskcommon.ProgressInProgress
	case "succeeded", "completed":
		info.Status = model.TaskStatusSuccess
		info.Progress = taskcommon.ProgressComplete
		// Leave Url empty so task_polling.go builds the authenticated proxy URL.
	case "failed":
		info.Status = model.TaskStatusFailure
		info.Reason = extractUpstreamErrorMessage(parsed.Error, parsed.Message, "task failed")
	case "cancelled", "canceled":
		info.Status = model.TaskStatusFailure
		info.Reason = extractUpstreamErrorMessage(parsed.Error, parsed.Message, "task cancelled")
	default:
		return nil, fmt.Errorf("unknown OpenDesign task status %q", parsed.Status)
	}
	return info, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(originTask *model.Task) ([]byte, error) {
	if originTask == nil {
		return nil, fmt.Errorf("origin task is nil")
	}
	ov := dto.NewOpenAIVideo()
	ov.ID = originTask.TaskID
	ov.TaskID = originTask.TaskID
	if originTask.Status == model.TaskStatusNotStart {
		ov.Status = dto.VideoStatusQueued
	} else {
		ov.Status = originTask.Status.ToVideoStatus()
	}
	ov.SetProgressStr(originTask.Progress)
	ov.CreatedAt = originTask.CreatedAt
	if originTask.Status == model.TaskStatusSuccess || originTask.Status == model.TaskStatusFailure {
		if originTask.FinishTime > 0 {
			ov.CompletedAt = originTask.FinishTime
		} else {
			ov.CompletedAt = originTask.UpdatedAt
		}
	}
	ov.Model = originTask.Properties.OriginModelName
	if ov.Model == "" {
		ov.Model = originTask.Properties.UpstreamModelName
	}

	if originTask.PrivateData.BillingContext != nil {
		if sec, ok := originTask.PrivateData.BillingContext.OtherRatios["seconds"]; ok && isPositiveFinite(sec) && sec <= float64(relaycommon.MaxTaskDurationSeconds) {
			ov.Seconds = strconv.Itoa(int(math.Round(sec)))
		}
		if spec := strings.TrimSpace(originTask.PrivateData.BillingContext.BillingSpec); spec != "" {
			ov.Size = spec
		} else if resRatio, ok := originTask.PrivateData.BillingContext.OtherRatios["resolution"]; ok && resRatio > 0 {
			if math.Abs(resRatio-1.0) < 0.0001 {
				ov.Size = "1080p"
			} else {
				ov.Size = "480p"
			}
		}
	}

	if originTask.Status == model.TaskStatusSuccess {
		if resultURL := originTask.GetResultURL(); resultURL != "" {
			ov.SetMetadata("url", resultURL)
		}
	}
	if originTask.Status == model.TaskStatusFailure {
		msg := originTask.PublicFailReason()
		if msg == "" {
			publicData := originTask.PublicData()
			var parsed upstreamTaskStatusResponse
			if len(publicData) > 0 && common.Unmarshal(publicData, &parsed) == nil {
				msg = common.PublicErrorText(extractUpstreamErrorMessage(parsed.Error, parsed.Message, "task failed"))
			}
		}
		if msg == "" {
			msg = "task failed"
		}
		ov.Error = &dto.OpenAIVideoError{
			Message: msg,
			Code:    "task_failed",
		}
	}
	return common.Marshal(ov)
}

func (a *TaskAdaptor) GetModelList() []string {
	profiles := ListProfiles()
	out := make([]string, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, p.UpstreamModelID())
	}
	return out
}

func (a *TaskAdaptor) GetChannelName() string {
	return "opendesign"
}

func getNormalizedRequest(c *gin.Context) (*NormalizedRequest, bool) {
	if c == nil {
		return nil, false
	}
	v, exists := c.Get(contextKeyNormalizedReq)
	if !exists {
		return nil, false
	}
	req, ok := v.(*NormalizedRequest)
	return req, ok && req != nil
}

func extractUnifiedInput(c *gin.Context) (*UnifiedInput, *taskdto.TaskError) {
	contentType := strings.ToLower(c.GetHeader("Content-Type"))

	if strings.Contains(contentType, "multipart/form-data") {
		return extractMultipartInput(c)
	}
	return extractJSONInput(c)
}

func extractMultipartInput(c *gin.Context) (*UnifiedInput, *taskdto.TaskError) {
	form, err := common.ParseMultipartFormReusable(c)
	if err != nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid multipart form: %w", err), "invalid_multipart_form", http.StatusBadRequest)
	}
	defer func() {
		_ = form.RemoveAll()
	}()

	getField := func(name string) string {
		if vals := form.Value[name]; len(vals) > 0 {
			return vals[0]
		}
		return ""
	}

	input := &UnifiedInput{
		Model:      strings.TrimSpace(getField("model")),
		Prompt:     strings.TrimSpace(getField("prompt")),
		Resolution: strings.TrimSpace(getField("resolution")),
		Mode:       strings.TrimSpace(getField("mode")),
		Size:       strings.TrimSpace(getField("size")),
		Ratio:      strings.TrimSpace(getField("ratio")),
	}
	if input.Model == "" {
		input.Model = strings.TrimSpace(getField("model_name"))
	}
	if input.Ratio == "" {
		input.Ratio = strings.TrimSpace(getField("aspect_ratio"))
	}

	durVal := strings.TrimSpace(getField("duration"))
	secVal := strings.TrimSpace(getField("seconds"))
	if durVal != "" && secVal != "" {
		dInt, dErr := parseStrictInt(durVal)
		if dErr != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid duration: %w", dErr), "invalid_duration", http.StatusBadRequest)
		}
		sInt, sErr := parseStrictInt(secVal)
		if sErr != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid seconds: %w", sErr), "invalid_duration", http.StatusBadRequest)
		}
		if dInt != sInt {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("conflicting duration and seconds values: %d vs %d", dInt, sInt), "invalid_duration", http.StatusBadRequest)
		}
		input.HasDuration = true
		input.DurationRaw = durVal
	} else if durVal != "" {
		input.HasDuration = true
		input.DurationRaw = durVal
	} else if secVal != "" {
		input.HasDuration = true
		input.DurationRaw = secVal
	}

	if wm := strings.TrimSpace(getField("watermark")); wm != "" {
		b, err := strconv.ParseBool(wm)
		if err != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid watermark value %q: expected true or false", wm), "invalid_request", http.StatusBadRequest)
		}
		input.Watermark = &b
	}

	// Extract uploaded files and form-field image URLs in canonical field order
	// before merging metadata so ordering and exact (source, role) deduplication
	// match extractJSONInput.
	type fileFieldSpec struct {
		name string
		role string
	}
	imageSpecs := []fileFieldSpec{
		{name: "input_reference", role: "first_frame"},
		{name: "first_frame", role: "first_frame"},
		{name: "image", role: "first_frame"},
		{name: "last_frame", role: "last_frame"},
		{name: "image_tail", role: "last_frame"},
		{name: "images", role: ""},
	}
	for _, spec := range imageSpecs {
		headers := form.File[spec.name]
		for _, fh := range headers {
			f, err := fh.Open()
			if err != nil {
				return nil, service.TaskErrorWrapperLocal(fmt.Errorf("failed to open uploaded file %q: %w", fh.Filename, err), "invalid_image", http.StatusBadRequest)
			}
			data, readErr := io.ReadAll(io.LimitReader(f, MaxUploadImageBytes+1))
			_ = f.Close()
			if readErr != nil {
				return nil, service.TaskErrorWrapperLocal(fmt.Errorf("failed to read uploaded file %q: %w", fh.Filename, readErr), "invalid_image", http.StatusBadRequest)
			}
			if len(data) > MaxUploadImageBytes {
				return nil, service.TaskErrorWrapperLocal(
					fmt.Errorf("uploaded file %q exceeds maximum size of %d bytes", fh.Filename, MaxUploadImageBytes),
					"image_too_large",
					http.StatusBadRequest,
				)
			}
			input.Images = append(input.Images, InputImage{
				Role:        spec.role,
				RawBytes:    data,
				Filename:    fh.Filename,
				ContentType: fh.Header.Get("Content-Type"),
			})
		}
		for _, imgStr := range form.Value[spec.name] {
			if trimmed := strings.TrimSpace(imgStr); trimmed != "" {
				input.Images = append(input.Images, InputImage{Source: trimmed, Role: spec.role})
			}
		}
	}

	// Optional JSON metadata form field.
	if metaRaw := strings.TrimSpace(getField("metadata")); metaRaw != "" {
		var meta map[string]any
		if err := common.UnmarshalJsonStr(metaRaw, &meta); err != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid metadata JSON: %w", err), "invalid_request", http.StatusBadRequest)
		}
		if taskErr := applyMetadataFields(input, meta); taskErr != nil {
			return nil, taskErr
		}
	}

	return input, nil
}

func extractJSONInput(c *gin.Context) (*UnifiedInput, *taskdto.TaskError) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("failed to read request body: %w", err), "invalid_request", http.StatusBadRequest)
	}
	bodyBytes, err := storage.Bytes()
	if err != nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("failed to read request body bytes: %w", err), "invalid_request", http.StatusBadRequest)
	}

	var rawMap map[string]any
	if err := common.Unmarshal(bodyBytes, &rawMap); err != nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid JSON request body: %w", err), "invalid_json", http.StatusBadRequest)
	}
	if rawMap == nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("JSON request body must be an object"), "invalid_json", http.StatusBadRequest)
	}

	modelVal, taskErr := optionalStringField(rawMap, "model", "invalid_request")
	if taskErr != nil {
		return nil, taskErr
	}
	modelNameVal, taskErr := optionalStringField(rawMap, "model_name", "invalid_request")
	if taskErr != nil {
		return nil, taskErr
	}
	if modelVal == "" {
		modelVal = modelNameVal
	}
	promptVal, taskErr := optionalStringField(rawMap, "prompt", "invalid_request")
	if taskErr != nil {
		return nil, taskErr
	}
	resolutionVal, taskErr := optionalStringField(rawMap, "resolution", "invalid_resolution")
	if taskErr != nil {
		return nil, taskErr
	}
	modeVal, taskErr := optionalStringField(rawMap, "mode", "invalid_request")
	if taskErr != nil {
		return nil, taskErr
	}
	sizeVal, taskErr := optionalStringField(rawMap, "size", "invalid_request")
	if taskErr != nil {
		return nil, taskErr
	}
	ratioVal, taskErr := optionalStringField(rawMap, "ratio", "invalid_ratio")
	if taskErr != nil {
		return nil, taskErr
	}
	aspectRatioVal, taskErr := optionalStringField(rawMap, "aspect_ratio", "invalid_ratio")
	if taskErr != nil {
		return nil, taskErr
	}
	if ratioVal == "" {
		ratioVal = aspectRatioVal
	}

	input := &UnifiedInput{
		Model:      modelVal,
		Prompt:     promptVal,
		Resolution: resolutionVal,
		Mode:       modeVal,
		Size:       sizeVal,
		Ratio:      ratioVal,
	}

	durVal, hasDurKey := rawMap["duration"]
	hasDur := hasDurKey && durVal != nil
	if hasDur {
		if str, isStr := durVal.(string); isStr && strings.TrimSpace(str) == "" {
			hasDur = false
		}
	}
	secVal, hasSecKey := rawMap["seconds"]
	hasSec := hasSecKey && secVal != nil
	if hasSec {
		if str, isStr := secVal.(string); isStr && strings.TrimSpace(str) == "" {
			hasSec = false
		}
	}
	if hasDur && hasSec {
		dInt, dErr := parseStrictInt(durVal)
		if dErr != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid duration: %w", dErr), "invalid_duration", http.StatusBadRequest)
		}
		sInt, sErr := parseStrictInt(secVal)
		if sErr != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid seconds: %w", sErr), "invalid_duration", http.StatusBadRequest)
		}
		if dInt != sInt {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("conflicting duration and seconds values: %d vs %d", dInt, sInt), "invalid_duration", http.StatusBadRequest)
		}
		input.HasDuration = true
		input.DurationRaw = durVal
	} else if hasDur {
		input.HasDuration = true
		input.DurationRaw = durVal
	} else if hasSec {
		input.HasDuration = true
		input.DurationRaw = secVal
	}

	if v, ok := rawMap["watermark"]; ok && v != nil {
		b, okBool := v.(bool)
		if !okBool {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("watermark must be a boolean"), "invalid_request", http.StatusBadRequest)
		}
		input.Watermark = &b
	}

	// Top-level images extraction.
	if taskErr := appendImagesFromMap(input, rawMap); taskErr != nil {
		return nil, taskErr
	}

	// Metadata extraction (handles both /v1/videos metadata and KlingRequestConvert wrapped metadata).
	if metaRaw, ok := rawMap["metadata"]; ok && metaRaw != nil {
		metaMap, okMap := metaRaw.(map[string]any)
		if !okMap {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("metadata must be a JSON object"), "invalid_request", http.StatusBadRequest)
		}
		if taskErr := applyMetadataFields(input, metaMap); taskErr != nil {
			return nil, taskErr
		}
	}

	return input, nil
}

func applyMetadataFields(input *UnifiedInput, meta map[string]any) *taskdto.TaskError {
	if meta == nil {
		return nil
	}
	res, taskErr := optionalStringField(meta, "resolution", "invalid_resolution")
	if taskErr != nil {
		return taskErr
	}
	if input.Resolution == "" {
		input.Resolution = res
	}
	mode, taskErr := optionalStringField(meta, "mode", "invalid_request")
	if taskErr != nil {
		return taskErr
	}
	if input.Mode == "" {
		input.Mode = mode
	}
	size, taskErr := optionalStringField(meta, "size", "invalid_request")
	if taskErr != nil {
		return taskErr
	}
	if input.Size == "" {
		input.Size = size
	}
	ratio, taskErr := optionalStringField(meta, "ratio", "invalid_ratio")
	if taskErr != nil {
		return taskErr
	}
	aspectRatio, taskErr := optionalStringField(meta, "aspect_ratio", "invalid_ratio")
	if taskErr != nil {
		return taskErr
	}
	if input.Ratio == "" {
		if ratio != "" {
			input.Ratio = ratio
		} else {
			input.Ratio = aspectRatio
		}
	}
	metaDurVal, hasMetaDurKey := meta["duration"]
	hasMetaDur := hasMetaDurKey && metaDurVal != nil
	if hasMetaDur {
		if str, isStr := metaDurVal.(string); isStr && strings.TrimSpace(str) == "" {
			hasMetaDur = false
		}
	}
	metaSecVal, hasMetaSecKey := meta["seconds"]
	hasMetaSec := hasMetaSecKey && metaSecVal != nil
	if hasMetaSec {
		if str, isStr := metaSecVal.(string); isStr && strings.TrimSpace(str) == "" {
			hasMetaSec = false
		}
	}
	if hasMetaDur && hasMetaSec {
		dInt, dErr := parseStrictInt(metaDurVal)
		if dErr != nil {
			return service.TaskErrorWrapperLocal(fmt.Errorf("invalid metadata duration: %w", dErr), "invalid_duration", http.StatusBadRequest)
		}
		sInt, sErr := parseStrictInt(metaSecVal)
		if sErr != nil {
			return service.TaskErrorWrapperLocal(fmt.Errorf("invalid metadata seconds: %w", sErr), "invalid_duration", http.StatusBadRequest)
		}
		if dInt != sInt {
			return service.TaskErrorWrapperLocal(fmt.Errorf("conflicting metadata duration and seconds values: %d vs %d", dInt, sInt), "invalid_duration", http.StatusBadRequest)
		}
		input.HasMetaDur = true
		input.MetaDuration = metaDurVal
	} else if hasMetaDur {
		input.HasMetaDur = true
		input.MetaDuration = metaDurVal
	} else if hasMetaSec {
		input.HasMetaDur = true
		input.MetaDuration = metaSecVal
	}
	if v, ok := meta["watermark"]; ok && v != nil {
		b, okBool := v.(bool)
		if !okBool {
			return service.TaskErrorWrapperLocal(fmt.Errorf("metadata watermark must be a boolean"), "invalid_request", http.StatusBadRequest)
		}
		if input.Watermark == nil {
			input.Watermark = &b
		}
	}

	// Merge metadata images even when top-level images exist (e.g. top-level image +
	// metadata.image_tail), skipping exact (source, role) duplicates against top-level
	// images one-to-one so duplicate entries inside metadata are not swallowed while
	// intentional identical loop frames are preserved.
	metaImages := &UnifiedInput{}
	if taskErr := appendImagesFromMap(metaImages, meta); taskErr != nil {
		return taskErr
	}
	topLevelCount := len(input.Images)
	matchedTop := make([]bool, topLevelCount)
	for _, mImg := range metaImages.Images {
		duplicate := false
		for i := 0; i < topLevelCount; i++ {
			if matchedTop[i] {
				continue
			}
			existing := input.Images[i]
			if existing.Source != "" && existing.Source == mImg.Source && strings.EqualFold(existing.Role, mImg.Role) {
				matchedTop[i] = true
				duplicate = true
				break
			}
		}
		if !duplicate {
			input.Images = append(input.Images, mImg)
		}
	}
	return nil
}

func appendImagesFromMap(input *UnifiedInput, m map[string]any) *taskdto.TaskError {
	singleFields := []struct {
		key  string
		role string
	}{
		{"input_reference", "first_frame"},
		{"first_frame", "first_frame"},
		{"image", "first_frame"},
		{"last_frame", "last_frame"},
		{"image_tail", "last_frame"},
	}
	for _, f := range singleFields {
		src, taskErr := optionalStringField(m, f.key, "invalid_images")
		if taskErr != nil {
			return taskErr
		}
		if src != "" {
			input.Images = append(input.Images, InputImage{Source: src, Role: f.role})
		}
	}
	if rawList, ok := m["images"]; ok && rawList != nil {
		arr, okArr := rawList.([]any)
		if !okArr {
			return service.TaskErrorWrapperLocal(
				fmt.Errorf("images field must be an array"),
				"invalid_images",
				http.StatusBadRequest,
			)
		}
		for i, item := range arr {
			switch v := item.(type) {
			case string:
				trimmed := strings.TrimSpace(v)
				if trimmed == "" {
					return service.TaskErrorWrapperLocal(
						fmt.Errorf("images[%d] must not be empty", i),
						"invalid_images",
						http.StatusBadRequest,
					)
				}
				input.Images = append(input.Images, InputImage{Source: trimmed})
			case map[string]any:
				var src string
				var srcKey string
				for _, key := range []string{"url", "image", "image_url", "source"} {
					val, taskErr := optionalStringField(v, key, "invalid_images")
					if taskErr != nil {
						return taskErr
					}
					if val == "" {
						continue
					}
					if src == "" {
						src = val
						srcKey = key
					} else if val != src {
						return service.TaskErrorWrapperLocal(
							fmt.Errorf("images[%d] has conflicting image source fields %q and %q", i, srcKey, key),
							"invalid_images",
							http.StatusBadRequest,
						)
					}
				}
				if src == "" {
					return service.TaskErrorWrapperLocal(
						fmt.Errorf("images[%d] is missing a valid image source URL", i),
						"invalid_images",
						http.StatusBadRequest,
					)
				}
				role, taskErr := optionalStringField(v, "role", "invalid_image_role")
				if taskErr != nil {
					return taskErr
				}
				input.Images = append(input.Images, InputImage{Source: src, Role: role})
			default:
				return service.TaskErrorWrapperLocal(
					fmt.Errorf("images[%d] must be an image URL/data URI string or object", i),
					"invalid_images",
					http.StatusBadRequest,
				)
			}
		}
	}
	return nil
}

func optionalStringField(m map[string]any, key, errCode string) (string, *taskdto.TaskError) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", service.TaskErrorWrapperLocal(
			fmt.Errorf("%s must be a string", key),
			errCode,
			http.StatusBadRequest,
		)
	}
	return strings.TrimSpace(s), nil
}

func mapOpenDesignStatusToVideoStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "queued", "pending":
		return dto.VideoStatusQueued
	case "running", "processing", "in_progress":
		return dto.VideoStatusInProgress
	case "succeeded", "completed":
		return dto.VideoStatusCompleted
	case "failed", "cancelled", "canceled":
		return dto.VideoStatusFailed
	default:
		return dto.VideoStatusQueued
	}
}

func extractUpstreamErrorMessage(rawErr json.RawMessage, fallbackMsg, defaultMsg string) string {
	trimmed := strings.TrimSpace(string(rawErr))
	if trimmed != "" && trimmed != "null" {
		var strErr string
		if err := common.Unmarshal(rawErr, &strErr); err == nil && strings.TrimSpace(strErr) != "" {
			return strings.TrimSpace(strErr)
		}
		var objErr struct {
			Message string `json:"message"`
			Code    string `json:"code"`
			Error   string `json:"error"`
		}
		if err := common.Unmarshal(rawErr, &objErr); err == nil {
			if strings.TrimSpace(objErr.Message) != "" {
				return strings.TrimSpace(objErr.Message)
			}
			if strings.TrimSpace(objErr.Error) != "" {
				return strings.TrimSpace(objErr.Error)
			}
			if strings.TrimSpace(objErr.Code) != "" {
				return strings.TrimSpace(objErr.Code)
			}
		}
	}
	if strings.TrimSpace(fallbackMsg) != "" {
		return strings.TrimSpace(fallbackMsg)
	}
	return defaultMsg
}
