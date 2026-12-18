package odhub

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/dto"
)

// MediaKind classifies OpenDesign upstream model modalities so Phase 1 (video)
// and Phase 2 (image / audio) share the same hub registry and admin UI.
type MediaKind string

const (
	MediaKindVideo MediaKind = "video"
	MediaKindImage MediaKind = "image"
	MediaKindAudio MediaKind = "audio"
	MediaKind3D    MediaKind = "3d"
	MediaKindWorld MediaKind = "world"
)

// NormalizeMediaKind maps upstream OpenDesign catalog `kind` strings into
// canonical hub media categories.
func NormalizeMediaKind(raw string) MediaKind {
	k := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case k == "video" || strings.HasPrefix(k, "video_"):
		return MediaKindVideo
	case k == "image" || strings.HasPrefix(k, "image_"):
		return MediaKindImage
	case k == "audio" || strings.HasPrefix(k, "audio_"):
		return MediaKindAudio
	case k == "3d" || strings.HasPrefix(k, "3d_"):
		return MediaKind3D
	case k == "world" || strings.HasPrefix(k, "world_"):
		return MediaKindWorld
	default:
		return MediaKind(k)
	}
}

// EstimateProbeSpec describes one pricing dimension probed against
// POST /api/v1/media/pricing/estimate.
type EstimateProbeSpec struct {
	SpecKey string         `json:"spec_key"`
	Label   string         `json:"label"`
	Unit    string         `json:"unit"` // "second" or "image"
	Payload map[string]any `json:"payload"`
}

// InputImage captures a client-supplied frame/reference image before S3 upload.
type InputImage struct {
	Source      string // remote URL, data URI, or empty when RawBytes is populated
	Role        string // e.g. "first_frame", "last_frame"
	RawBytes    []byte // populated for multipart uploads
	Filename    string
	ContentType string
}

// UploadedAsset represents a committed OpenDesign uploaded asset ID paired with its role.
type UploadedAsset struct {
	AssetID string `json:"asset_id"`
	Role    string `json:"role,omitempty"`
}

// UnifiedInput is the protocol-agnostic request payload extracted from
// /v1/videos (JSON or multipart), /v1/video/generations, or /kling/v1/videos/*.
type UnifiedInput struct {
	Model          string
	Prompt         string
	Resolution     string
	Mode           string
	Size           string
	Ratio          string
	HasDuration    bool
	DurationRaw    any
	MetaDuration   any
	HasMetaDur     bool
	Images         []InputImage
	Watermark      *bool
	IdempotencyKey string
}

// NormalizedRequest is the immutable, validated request shared by EstimateBilling
// and BuildRequestBody so billed parameters and upstream payload can never diverge.
type NormalizedRequest struct {
	UpstreamModel  string
	PublicModel    string
	Prompt         string
	Resolution     string
	Duration       int
	Ratio          string
	Images         []InputImage
	Watermark      *bool
	Action         string
	IdempotencyKey string
}

// ModelProfile encapsulates per-model validation, billing ratios, upstream
// payload construction, and pricing probe specs.
type ModelProfile interface {
	UpstreamModelID() string
	DisplayName() string
	MediaKind() MediaKind
	NormalizeRequest(ctx context.Context, raw *UnifiedInput) (*NormalizedRequest, *dto.TaskError)
	ComputeBillingRatios(req *NormalizedRequest, cfg *ODHubModel) (map[string]float64, error)
	BuildUpstreamPayload(req *NormalizedRequest, uploadedAssets []UploadedAsset) (map[string]any, error)
	EstimateProbeSpecs() []EstimateProbeSpec
	BasePriceSpecKey() string
	DefaultSitePricing() map[string]float64
	DefaultCapabilities() map[string]any
}

var (
	profileRegistryMu sync.RWMutex
	profileRegistry   = make(map[string]ModelProfile)
)

// RegisterProfile registers a ModelProfile by its upstream OpenDesign model ID.
func RegisterProfile(p ModelProfile) {
	if p == nil || strings.TrimSpace(p.UpstreamModelID()) == "" {
		return
	}
	profileRegistryMu.Lock()
	profileRegistry[p.UpstreamModelID()] = p
	profileRegistryMu.Unlock()
}

// GetProfile retrieves a registered ModelProfile by upstream model ID.
func GetProfile(upstreamModel string) ModelProfile {
	profileRegistryMu.RLock()
	p := profileRegistry[strings.TrimSpace(upstreamModel)]
	profileRegistryMu.RUnlock()
	return p
}

// IsProfileSupported returns true if a ModelProfile is registered for upstreamModel.
func IsProfileSupported(upstreamModel string) bool {
	return GetProfile(upstreamModel) != nil
}

// ListProfiles returns all registered ModelProfiles sorted by upstream model ID.
func ListProfiles() []ModelProfile {
	profileRegistryMu.RLock()
	list := make([]ModelProfile, 0, len(profileRegistry))
	for _, p := range profileRegistry {
		list = append(list, p)
	}
	profileRegistryMu.RUnlock()
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpstreamModelID() < list[j].UpstreamModelID()
	})
	return list
}
