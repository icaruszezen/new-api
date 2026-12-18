package odhub

import (
	"bytes"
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
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
)

const (
	contextKeyNormalizedReq = "odhub_normalized_req"
	contextKeyODModel       = "odhub_model"
)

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
	ChannelType int
	apiKey      string
	baseURL     string
	proxy       string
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

	// Store immutable validated request & model snapshot so EstimateBilling and
	// BuildRequestBody use identical parameters.
	c.Set(contextKeyNormalizedReq, normReq)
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

	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idempotencyKey == "" {
		if normReq, ok := getNormalizedRequest(c); ok && normReq.IdempotencyKey != "" {
			idempotencyKey = normReq.IdempotencyKey
		}
	}
	if idempotencyKey == "" && info != nil {
		idempotencyKey = strings.TrimSpace(info.PublicTaskID)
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
		client, err := NewClient(a.baseURL, a.proxy)
		if err != nil {
			return nil, err
		}
		var taskErr *taskdto.TaskError
		uploaded, taskErr = ResolveAndUploadImages(c.Request.Context(), client, a.apiKey, normReq.Images)
		if taskErr != nil {
			return nil, fmt.Errorf("%s: %s", taskErr.Code, taskErr.Message)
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
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		taskErr = service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
		return
	}
	_ = resp.Body.Close()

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

	req, err := http.NewRequest(http.MethodGet, uri, nil)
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
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	// Treat upstream rate limits and 5xx errors as transient polling errors so
	// task_polling retries later instead of falsely failing and refunding a running job.
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		return nil, fmt.Errorf("transient upstream status HTTP %d: %s", resp.StatusCode, truncateErrorBody(body))
	}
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
		info.Status = ""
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
	ov.Status = originTask.Status.ToVideoStatus()
	ov.SetProgressStr(originTask.Progress)
	ov.CreatedAt = originTask.CreatedAt
	if originTask.FinishTime > 0 {
		ov.CompletedAt = originTask.FinishTime
	} else {
		ov.CompletedAt = originTask.UpdatedAt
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
			var parsed upstreamTaskStatusResponse
			if len(originTask.Data) > 0 && common.Unmarshal(originTask.Data, &parsed) == nil {
				msg = extractUpstreamErrorMessage(parsed.Error, parsed.Message, "task failed")
			}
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
	idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))

	if strings.Contains(contentType, "multipart/form-data") {
		return extractMultipartInput(c, idempotencyKey)
	}
	return extractJSONInput(c, idempotencyKey)
}

func extractMultipartInput(c *gin.Context, idempotencyKey string) (*UnifiedInput, *taskdto.TaskError) {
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
		Model:          getField("model"),
		Prompt:         getField("prompt"),
		Resolution:     getField("resolution"),
		Mode:           getField("mode"),
		Size:           getField("size"),
		Ratio:          getField("ratio"),
		IdempotencyKey: idempotencyKey,
	}
	if input.Ratio == "" {
		input.Ratio = getField("aspect_ratio")
	}

	if d := strings.TrimSpace(getField("duration")); d != "" {
		input.HasDuration = true
		input.DurationRaw = d
	} else if s := strings.TrimSpace(getField("seconds")); s != "" {
		input.HasDuration = true
		input.DurationRaw = s
	}

	if wm := strings.TrimSpace(getField("watermark")); wm != "" {
		if b, err := strconv.ParseBool(wm); err == nil {
			input.Watermark = &b
		}
	}

	// Optional JSON metadata form field.
	if metaRaw := strings.TrimSpace(getField("metadata")); metaRaw != "" {
		var meta map[string]any
		if err := common.UnmarshalJsonStr(metaRaw, &meta); err != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid metadata JSON: %w", err), "invalid_request", http.StatusBadRequest)
		}
		applyMetadataFields(input, meta)
	}

	// Extract uploaded files (input_reference, image, first_frame, last_frame, image_tail, images).
	type fileFieldSpec struct {
		name string
		role string
	}
	fileSpecs := []fileFieldSpec{
		{"input_reference", "first_frame"},
		{"first_frame", "first_frame"},
		{"image", "first_frame"},
		{"last_frame", "last_frame"},
		{"image_tail", "last_frame"},
		{"images", ""},
	}
	for _, spec := range fileSpecs {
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
	}

	// Also allow URL/data URI strings in form fields if no file was uploaded under that key.
	for _, spec := range []fileFieldSpec{
		{"input_reference", "first_frame"},
		{"first_frame", "first_frame"},
		{"image", "first_frame"},
		{"last_frame", "last_frame"},
		{"image_tail", "last_frame"},
	} {
		if imgURL := strings.TrimSpace(getField(spec.name)); imgURL != "" && len(form.File[spec.name]) == 0 {
			input.Images = append(input.Images, InputImage{Source: imgURL, Role: spec.role})
		}
	}
	for _, imgStr := range form.Value["images"] {
		if trimmed := strings.TrimSpace(imgStr); trimmed != "" {
			input.Images = append(input.Images, InputImage{Source: trimmed})
		}
	}

	return input, nil
}

func extractJSONInput(c *gin.Context, idempotencyKey string) (*UnifiedInput, *taskdto.TaskError) {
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

	input := &UnifiedInput{
		Model:          stringField(rawMap, "model"),
		Prompt:         stringField(rawMap, "prompt"),
		Resolution:     stringField(rawMap, "resolution"),
		Mode:           stringField(rawMap, "mode"),
		Size:           stringField(rawMap, "size"),
		Ratio:          stringField(rawMap, "ratio"),
		IdempotencyKey: idempotencyKey,
	}
	if input.Model == "" {
		input.Model = stringField(rawMap, "model_name")
	}
	if input.Ratio == "" {
		input.Ratio = stringField(rawMap, "aspect_ratio")
	}

	if v, ok := rawMap["duration"]; ok && v != nil {
		input.HasDuration = true
		input.DurationRaw = v
	} else if v, ok := rawMap["seconds"]; ok && v != nil {
		if str, isStr := v.(string); !isStr || strings.TrimSpace(str) != "" {
			input.HasDuration = true
			input.DurationRaw = v
		}
	}

	if v, ok := rawMap["watermark"]; ok {
		if b, okBool := v.(bool); okBool {
			input.Watermark = &b
		}
	}

	// Top-level images extraction.
	appendImagesFromMap(input, rawMap)

	// Metadata extraction (handles both /v1/videos metadata and KlingRequestConvert wrapped metadata).
	if metaRaw, ok := rawMap["metadata"]; ok {
		if metaMap, okMap := metaRaw.(map[string]any); okMap {
			applyMetadataFields(input, metaMap)
		}
	}

	return input, nil
}

func applyMetadataFields(input *UnifiedInput, meta map[string]any) {
	if meta == nil {
		return
	}
	if input.Resolution == "" {
		input.Resolution = stringField(meta, "resolution")
	}
	if input.Mode == "" {
		input.Mode = stringField(meta, "mode")
	}
	if input.Size == "" {
		input.Size = stringField(meta, "size")
	}
	if input.Ratio == "" {
		input.Ratio = stringField(meta, "ratio")
	}
	if input.Ratio == "" {
		input.Ratio = stringField(meta, "aspect_ratio")
	}
	if v, ok := meta["duration"]; ok && v != nil {
		if str, isStr := v.(string); !isStr || strings.TrimSpace(str) != "" {
			input.HasMetaDur = true
			input.MetaDuration = v
		}
	}
	if !input.HasMetaDur {
		if v, ok := meta["seconds"]; ok && v != nil {
			if str, isStr := v.(string); !isStr || strings.TrimSpace(str) != "" {
				input.HasMetaDur = true
				input.MetaDuration = v
			}
		}
	}
	if input.Watermark == nil {
		if v, ok := meta["watermark"]; ok {
			if b, okBool := v.(bool); okBool {
				input.Watermark = &b
			}
		}
	}
	if len(input.Images) == 0 {
		appendImagesFromMap(input, meta)
	}
}

func appendImagesFromMap(input *UnifiedInput, m map[string]any) {
	if ref := stringField(m, "input_reference"); ref != "" {
		input.Images = append(input.Images, InputImage{Source: ref, Role: "first_frame"})
	}
	if img := stringField(m, "image"); img != "" {
		input.Images = append(input.Images, InputImage{Source: img, Role: "first_frame"})
	}
	if tail := stringField(m, "image_tail"); tail != "" {
		input.Images = append(input.Images, InputImage{Source: tail, Role: "last_frame"})
	}
	if rawList, ok := m["images"]; ok && rawList != nil {
		if arr, okArr := rawList.([]any); okArr {
			for _, item := range arr {
				switch v := item.(type) {
				case string:
					if trimmed := strings.TrimSpace(v); trimmed != "" {
						input.Images = append(input.Images, InputImage{Source: trimmed})
					}
				case map[string]any:
					src := stringField(v, "url")
					if src == "" {
						src = stringField(v, "image")
					}
					if src == "" {
						src = stringField(v, "image_url")
					}
					if src == "" {
						src = stringField(v, "source")
					}
					role := stringField(v, "role")
					if src != "" {
						input.Images = append(input.Images, InputImage{Source: src, Role: role})
					}
				}
			}
		}
	}
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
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
