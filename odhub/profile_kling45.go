package odhub

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
)

const (
	Kling45ModelID           = "kling-4.5-preview"
	Kling45MinDuration       = 3
	Kling45MaxDuration       = 45
	Kling45DefaultDuration   = 10
	Kling45DefaultResolution = "1080p"
	Kling45DefaultRatio      = "16:9"
	Kling45Default480pUSD    = 0.0588
	Kling45Default1080pUSD   = 0.2198
)

var kling45AllowedT2VRatios = map[string]struct{}{
	"16:9": {},
	"9:16": {},
	"1:1":  {},
	"21:9": {},
	"4:3":  {},
	"3:4":  {},
}

type kling45Profile struct{}

func init() {
	RegisterProfile(kling45Profile{})
}

func (kling45Profile) UpstreamModelID() string { return Kling45ModelID }
func (kling45Profile) DisplayName() string     { return "Kling 4.5 Preview" }
func (kling45Profile) MediaKind() MediaKind    { return MediaKindVideo }
func (kling45Profile) BasePriceSpecKey() string {
	return "1080p"
}

func (kling45Profile) DefaultSitePricing() map[string]float64 {
	return map[string]float64{
		"480p":  Kling45Default480pUSD,
		"1080p": Kling45Default1080pUSD,
	}
}

func (kling45Profile) DefaultCapabilities() map[string]any {
	return map[string]any{
		"resolutions":                 []string{"480p", "1080p"},
		"default_resolution":          Kling45DefaultResolution,
		"min_duration":                Kling45MinDuration,
		"max_duration":                Kling45MaxDuration,
		"default_duration":            Kling45DefaultDuration,
		"ratios":                      []string{"16:9", "9:16", "1:1", "21:9", "4:3", "3:4", "adaptive"},
		"default_ratio":               Kling45DefaultRatio,
		"max_input_images":            2,
		"image_roles":                 []string{"first_frame", "last_frame"},
		"allow_standalone_last_frame": true,
		"supported_input_image_mimes": []string{"image/jpeg", "image/png"},
		"supports_watermark":          true,
		"native_audio":                true,
	}
}

func (kling45Profile) EstimateProbeSpecs() []EstimateProbeSpec {
	return []EstimateProbeSpec{
		{
			SpecKey: "480p",
			Label:   "480p",
			Unit:    "second",
			Payload: map[string]any{
				"model":      Kling45ModelID,
				"resolution": "480p",
				"duration":   1,
			},
		},
		{
			SpecKey: "1080p",
			Label:   "1080p",
			Unit:    "second",
			Payload: map[string]any{
				"model":      Kling45ModelID,
				"resolution": "1080p",
				"duration":   1,
			},
		},
	}
}

func (kling45Profile) NormalizeRequest(ctx context.Context, raw *UnifiedInput) (*NormalizedRequest, *dto.TaskError) {
	if raw == nil {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("request is required"), "invalid_request", http.StatusBadRequest)
	}

	prompt := strings.TrimSpace(raw.Prompt)
	if prompt == "" {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("prompt is required"), "invalid_request", http.StatusBadRequest)
	}

	resolution, taskErr := resolveKling45Resolution(raw.Resolution, raw.Mode, raw.Size)
	if taskErr != nil {
		return nil, taskErr
	}

	duration, taskErr := resolveKling45Duration(raw)
	if taskErr != nil {
		return nil, taskErr
	}

	images, action, taskErr := normalizeKling45Images(raw.Images)
	if taskErr != nil {
		return nil, taskErr
	}

	ratio, taskErr := resolveKling45Ratio(ctx, raw.Ratio, raw.Size, len(images) > 0)
	if taskErr != nil {
		return nil, taskErr
	}

	publicModel := strings.TrimSpace(raw.Model)
	if publicModel == "" {
		publicModel = Kling45ModelID
	}

	return &NormalizedRequest{
		UpstreamModel:  Kling45ModelID,
		PublicModel:    publicModel,
		Prompt:         prompt,
		Resolution:     resolution,
		Duration:       duration,
		Ratio:          ratio,
		Images:         images,
		Watermark:      raw.Watermark,
		Action:         action,
		IdempotencyKey: strings.TrimSpace(raw.IdempotencyKey),
	}, nil
}

func resolveKling45Resolution(explicitRes, mode, size string) (string, *dto.TaskError) {
	res := strings.ToLower(strings.TrimSpace(explicitRes))
	if res != "" {
		if res != "480p" && res != "1080p" {
			return "", service.TaskErrorWrapperLocal(
				fmt.Errorf("unsupported resolution %q for %s: allowed values are 480p, 1080p", explicitRes, Kling45ModelID),
				"invalid_resolution",
				http.StatusBadRequest,
			)
		}
		return res, nil
	}

	m := strings.ToLower(strings.TrimSpace(mode))
	if m != "" {
		switch m {
		case "std", "480p":
			return "480p", nil
		case "pro", "1080p":
			return "1080p", nil
		default:
			if strings.HasSuffix(m, "p") || strings.HasSuffix(m, "k") {
				return "", service.TaskErrorWrapperLocal(
					fmt.Errorf("unsupported mode/resolution %q for %s: allowed values are 480p, 1080p", mode, Kling45ModelID),
					"invalid_resolution",
					http.StatusBadRequest,
				)
			}
		}
	}

	s := strings.ToLower(strings.TrimSpace(size))
	if s != "" {
		switch s {
		case "480p":
			return "480p", nil
		case "1080p":
			return "1080p", nil
		}
		if isResolutionTierString(s) {
			return "", service.TaskErrorWrapperLocal(
				fmt.Errorf("unsupported resolution %q for %s: allowed values are 480p, 1080p", size, Kling45ModelID),
				"invalid_resolution",
				http.StatusBadRequest,
			)
		}
		if strings.Contains(s, "480") || strings.Contains(s, "848") {
			return "480p", nil
		}
		if strings.Contains(s, "1080") || strings.Contains(s, "1920") {
			return "1080p", nil
		}
	}

	return Kling45DefaultResolution, nil
}

func isResolutionTierString(s string) bool {
	if len(s) < 2 {
		return false
	}
	last := s[len(s)-1]
	if last != 'p' && last != 'k' {
		return false
	}
	num, err := strconv.Atoi(s[:len(s)-1])
	return err == nil && num > 0
}

func resolveKling45Duration(raw *UnifiedInput) (int, *dto.TaskError) {
	// Validate metadata duration first if present so metadata cannot bypass bounds.
	var metaDur int
	if raw.HasMetaDur {
		d, err := parseStrictInt(raw.MetaDuration)
		if err != nil {
			return 0, service.TaskErrorWrapperLocal(
				fmt.Errorf("invalid metadata duration: %w", err),
				"invalid_duration",
				http.StatusBadRequest,
			)
		}
		if err := validateKling45DurationBounds(d); err != nil {
			return 0, service.TaskErrorWrapperLocal(err, "invalid_duration", http.StatusBadRequest)
		}
		metaDur = d
	}

	if raw.HasDuration {
		d, err := parseStrictInt(raw.DurationRaw)
		if err != nil {
			return 0, service.TaskErrorWrapperLocal(
				fmt.Errorf("invalid duration: %w", err),
				"invalid_duration",
				http.StatusBadRequest,
			)
		}
		if err := validateKling45DurationBounds(d); err != nil {
			return 0, service.TaskErrorWrapperLocal(err, "invalid_duration", http.StatusBadRequest)
		}
		if raw.HasMetaDur && metaDur != d {
			return 0, service.TaskErrorWrapperLocal(
				fmt.Errorf("conflicting duration values: %d vs metadata %d", d, metaDur),
				"invalid_duration",
				http.StatusBadRequest,
			)
		}
		return d, nil
	}

	if raw.HasMetaDur {
		return metaDur, nil
	}
	return Kling45DefaultDuration, nil
}

func validateKling45DurationBounds(d int) error {
	maxAllowed := Kling45MaxDuration
	if relaycommon.MaxTaskDurationSeconds < maxAllowed {
		maxAllowed = relaycommon.MaxTaskDurationSeconds
	}
	if d < Kling45MinDuration || d > maxAllowed {
		return fmt.Errorf("duration must be an integer between %d and %d seconds", Kling45MinDuration, maxAllowed)
	}
	return nil
}

func parseStrictInt(v any) (int, error) {
	switch val := v.(type) {
	case int:
		return val, nil
	case int64:
		if val > math.MaxInt32 || val < math.MinInt32 {
			return 0, fmt.Errorf("integer out of range")
		}
		return int(val), nil
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) || math.Trunc(val) != val {
			return 0, fmt.Errorf("must be a whole integer")
		}
		if val > math.MaxInt32 || val < math.MinInt32 {
			return 0, fmt.Errorf("integer out of range")
		}
		return int(val), nil
	case json.Number:
		if i, err := val.Int64(); err == nil {
			if i > math.MaxInt32 || i < math.MinInt32 {
				return 0, fmt.Errorf("integer out of range")
			}
			return int(i), nil
		}
		f, err := val.Float64()
		if err != nil {
			return 0, fmt.Errorf("invalid number")
		}
		return parseStrictInt(f)
	case string:
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return 0, fmt.Errorf("empty duration")
		}
		i, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("must be an integer string")
		}
		if i > math.MaxInt32 || i < math.MinInt32 {
			return 0, fmt.Errorf("integer out of range")
		}
		return int(i), nil
	default:
		return 0, fmt.Errorf("unsupported duration type %T", v)
	}
}

func normalizeKling45Images(inputs []InputImage) ([]InputImage, string, *dto.TaskError) {
	if len(inputs) == 0 {
		return nil, constant.TaskActionTextGenerate, nil
	}
	if len(inputs) > 2 {
		return nil, "", service.TaskErrorWrapperLocal(
			fmt.Errorf("%s supports at most 2 input images (first_frame and last_frame)", Kling45ModelID),
			"invalid_images",
			http.StatusBadRequest,
		)
	}

	out := make([]InputImage, 0, len(inputs))
	seenRoles := make(map[string]bool, 2)
	for i, img := range inputs {
		if len(img.RawBytes) == 0 && strings.TrimSpace(img.Source) == "" {
			return nil, "", service.TaskErrorWrapperLocal(
				fmt.Errorf("input image at index %d is empty", i),
				"invalid_images",
				http.StatusBadRequest,
			)
		}
		role := strings.ToLower(strings.TrimSpace(img.Role))
		if role == "" {
			if i == 0 && !seenRoles["first_frame"] {
				role = "first_frame"
			} else {
				role = "last_frame"
			}
		}
		if role != "first_frame" && role != "last_frame" {
			return nil, "", service.TaskErrorWrapperLocal(
				fmt.Errorf("unsupported image role %q for %s: allowed roles are first_frame, last_frame", img.Role, Kling45ModelID),
				"invalid_image_role",
				http.StatusBadRequest,
			)
		}
		if seenRoles[role] {
			return nil, "", service.TaskErrorWrapperLocal(
				fmt.Errorf("duplicate image role %q: at most one image per role is allowed", role),
				"invalid_image_role",
				http.StatusBadRequest,
			)
		}
		seenRoles[role] = true
		img.Role = role
		out = append(out, img)
	}

	action := constant.TaskActionGenerate
	if seenRoles["first_frame"] && seenRoles["last_frame"] {
		action = constant.TaskActionFirstTailGenerate
	}
	return out, action, nil
}

func resolveKling45Ratio(ctx context.Context, explicitRatio, size string, hasImages bool) (string, *dto.TaskError) {
	ratio := strings.ToLower(strings.TrimSpace(explicitRatio))
	if ratio == "" && strings.TrimSpace(size) != "" {
		ratio = inferRatioFromSize(size)
	}

	if hasImages {
		if ratio == "" || ratio == "adaptive" {
			return "adaptive", nil
		}
		if _, ok := kling45AllowedT2VRatios[ratio]; !ok {
			return "", service.TaskErrorWrapperLocal(
				fmt.Errorf("unsupported ratio %q for %s", explicitRatio, Kling45ModelID),
				"invalid_ratio",
				http.StatusBadRequest,
			)
		}
		// OpenDesign requires ratio="adaptive" (or omitted) when images are supplied.
		// Auto-normalize valid T2V ratios for compatibility with standard clients.
		if ctx != nil {
			logger.LogDebug(ctx, fmt.Sprintf("odhub: auto-normalizing %s I2V ratio %q to \"adaptive\"", Kling45ModelID, ratio))
		}
		return "adaptive", nil
	}

	// Text-to-video forbids "adaptive".
	if ratio == "adaptive" {
		return "", service.TaskErrorWrapperLocal(
			fmt.Errorf("ratio \"adaptive\" is only supported when input images are provided"),
			"invalid_ratio",
			http.StatusBadRequest,
		)
	}
	if ratio == "" {
		return Kling45DefaultRatio, nil
	}
	if _, ok := kling45AllowedT2VRatios[ratio]; !ok {
		return "", service.TaskErrorWrapperLocal(
			fmt.Errorf("unsupported ratio %q for %s: allowed values are 16:9, 9:16, 1:1, 21:9, 4:3, 3:4", explicitRatio, Kling45ModelID),
			"invalid_ratio",
			http.StatusBadRequest,
		)
	}
	return ratio, nil
}

func inferRatioFromSize(size string) string {
	s := strings.ToLower(strings.TrimSpace(size))
	parts := strings.Split(s, "x")
	if len(parts) != 2 {
		return ""
	}
	w, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return ""
	}
	aspect := float64(w) / float64(h)
	type candidate struct {
		label string
		val   float64
	}
	candidates := []candidate{
		{"16:9", 16.0 / 9.0},
		{"9:16", 9.0 / 16.0},
		{"1:1", 1.0},
		{"21:9", 21.0 / 9.0},
		{"4:3", 4.0 / 3.0},
		{"3:4", 3.0 / 4.0},
	}
	best := ""
	bestDiff := 0.15
	for _, c := range candidates {
		diff := math.Abs(aspect - c.val)
		if diff < bestDiff {
			bestDiff = diff
			best = c.label
		}
	}
	return best
}

func (kling45Profile) ComputeBillingRatios(req *NormalizedRequest, cfg *ODHubModel) (map[string]float64, error) {
	if req == nil {
		return nil, fmt.Errorf("normalized request is nil")
	}
	if err := validateKling45DurationBounds(req.Duration); err != nil {
		return nil, err
	}

	price480 := Kling45Default480pUSD
	price1080 := Kling45Default1080pUSD
	if cfg != nil {
		sitePrices := cfg.GetSitePricing()
		if v, ok := sitePrices["480p"]; ok {
			price480 = v
		}
		if v, ok := sitePrices["1080p"]; ok {
			price1080 = v
		}
	}
	if !isPositiveFinite(price480) || !isPositiveFinite(price1080) {
		return nil, fmt.Errorf("invalid site pricing for %s: 480p=%v, 1080p=%v", Kling45ModelID, price480, price1080)
	}

	resRatio := 1.0
	switch req.Resolution {
	case "1080p":
		resRatio = 1.0
	case "480p":
		resRatio = price480 / price1080
	default:
		return nil, fmt.Errorf("unsupported resolution %q", req.Resolution)
	}
	if !isPositiveFinite(resRatio) {
		return nil, fmt.Errorf("computed invalid resolution ratio: %v", resRatio)
	}

	return map[string]float64{
		"seconds":    float64(req.Duration),
		"resolution": resRatio,
	}, nil
}

func (kling45Profile) BuildUpstreamPayload(req *NormalizedRequest, uploadedAssets []UploadedAsset) (map[string]any, error) {
	if req == nil {
		return nil, fmt.Errorf("normalized request is nil")
	}
	payload := map[string]any{
		"model":      Kling45ModelID,
		"prompt":     req.Prompt,
		"resolution": req.Resolution,
		"duration":   req.Duration,
	}
	if len(uploadedAssets) > 0 {
		images := make([]map[string]string, 0, len(uploadedAssets))
		for _, a := range uploadedAssets {
			images = append(images, map[string]string{
				"asset_id": a.AssetID,
				"role":     a.Role,
			})
		}
		payload["images"] = images
		payload["ratio"] = "adaptive"
	} else if req.Ratio != "" {
		payload["ratio"] = req.Ratio
	}
	// Preserve explicit false as well as true (pointer semantics per AGENTS.md).
	if req.Watermark != nil {
		payload["watermark"] = *req.Watermark
	}
	// Explicitly omit generate_audio, return_last_frame, videos, audios.
	return payload, nil
}

func isPositiveFinite(v float64) bool {
	return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}
