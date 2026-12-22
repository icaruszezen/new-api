package odhub

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/service"
)

// MaxUploadImageBytes matches OpenDesign's 30 MiB asset limit.
const MaxUploadImageBytes = 30 * 1024 * 1024

var allowedImageMIMEs = map[string]struct{}{
	"image/jpeg": {},
	"image/png":  {},
}

// PrepareAndValidateImages loads, decodes, or downloads each client-supplied input
// image (via SSRF-protected service.GetImageFromUrl for remote URLs), enforces the
// <=30 MiB bound and magic-byte image/jpeg or image/png allowlist, and populates
// RawBytes + ContentType on the returned copies. Running this during request
// validation ensures bad client inputs return HTTP 400 LocalError before quota
// pre-consume instead of being misclassified as upstream channel failures.
func PrepareAndValidateImages(images []InputImage) ([]InputImage, *dto.TaskError) {
	if len(images) == 0 {
		return nil, nil
	}
	prepared := make([]InputImage, 0, len(images))
	for i, img := range images {
		data, taskErr := loadImageBytes(img)
		if taskErr != nil {
			return nil, taskErr
		}
		if len(data) == 0 {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("image at index %d is empty", i),
				"invalid_image",
				http.StatusBadRequest,
			)
		}
		if len(data) > MaxUploadImageBytes {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("image at index %d exceeds maximum size of %d bytes", i, MaxUploadImageBytes),
				"image_too_large",
				http.StatusBadRequest,
			)
		}

		detectedMIME := normalizeDetectedMIME(http.DetectContentType(data))
		if _, ok := allowedImageMIMEs[detectedMIME]; !ok {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("unsupported image MIME %q at index %d: only image/jpeg and image/png are supported", detectedMIME, i),
				"unsupported_image_mime",
				http.StatusBadRequest,
			)
		}

		img.RawBytes = data
		img.ContentType = detectedMIME
		prepared = append(prepared, img)
	}
	return prepared, nil
}

// ResolveAndUploadImages validates/prepares each client-supplied input image and
// executes OpenDesign's 3-step presigned S3 upload flow using the exact same apiKey.
func ResolveAndUploadImages(ctx context.Context, client *Client, apiKey string, images []InputImage) ([]UploadedAsset, *dto.TaskError) {
	if len(images) == 0 {
		return nil, nil
	}
	if client == nil {
		return nil, service.TaskErrorWrapper(fmt.Errorf("opendesign client is nil"), "upload_client_nil", http.StatusInternalServerError)
	}

	prepared, taskErr := PrepareAndValidateImages(images)
	if taskErr != nil {
		return nil, taskErr
	}

	uploaded := make([]UploadedAsset, 0, len(prepared))
	for _, img := range prepared {
		data := img.RawBytes
		detectedMIME := img.ContentType

		initResp, err := client.InitUpload(ctx, apiKey, detectedMIME, int64(len(data)))
		if err != nil {
			return nil, wrapUploadStepError(err, "upload_init_failed", "upload init")
		}
		if err := client.UploadToSignedURL(ctx, initResp.UploadURL, initResp.UploadHeaders, detectedMIME, data); err != nil {
			return nil, wrapUploadStepError(err, "upload_put_failed", "upload put")
		}
		if err := client.CommitUpload(ctx, apiKey, initResp.AssetID); err != nil {
			return nil, wrapUploadStepError(err, "upload_commit_failed", "upload commit")
		}

		uploaded = append(uploaded, UploadedAsset{
			AssetID: initResp.AssetID,
			Role:    img.Role,
		})
	}
	return uploaded, nil
}

func wrapUploadStepError(err error, code, step string) *dto.TaskError {
	statusCode := http.StatusBadGateway
	upstreamStatus := 0
	var httpErr *upstreamHTTPError
	if errors.As(err, &httpErr) && httpErr != nil && httpErr.StatusCode >= 400 && httpErr.StatusCode < 600 {
		statusCode = httpErr.StatusCode
		upstreamStatus = httpErr.StatusCode
	}
	taskErr := service.TaskErrorWrapper(fmt.Errorf("opendesign %s failed: %w", step, err), code, statusCode)
	taskErr.UpstreamStatusCode = upstreamStatus
	return taskErr
}

func loadImageBytes(img InputImage) ([]byte, *dto.TaskError) {
	if len(img.RawBytes) > 0 {
		if len(img.RawBytes) > MaxUploadImageBytes {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("uploaded image exceeds maximum size of %d bytes", MaxUploadImageBytes),
				"image_too_large",
				http.StatusBadRequest,
			)
		}
		return img.RawBytes, nil
	}

	src := strings.TrimSpace(img.Source)
	if src == "" {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("image source is empty"), "invalid_image", http.StatusBadRequest)
	}

	if strings.HasPrefix(strings.ToLower(src), "data:") {
		return decodeDataURIImage(src)
	}

	if strings.HasPrefix(strings.ToLower(src), "http://") || strings.HasPrefix(strings.ToLower(src), "https://") {
		// Reuse new-api's SSRF-protected downloader.
		_, b64Data, err := service.GetImageFromUrl(src)
		if err != nil {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("failed to fetch image URL: %w", err),
				"invalid_image_url",
				http.StatusBadRequest,
			)
		}
		if base64.StdEncoding.DecodedLen(len(b64Data)) > MaxUploadImageBytes+3 {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("remote image exceeds maximum size of %d bytes", MaxUploadImageBytes),
				"image_too_large",
				http.StatusBadRequest,
			)
		}
		decoded, err := base64.StdEncoding.DecodeString(b64Data)
		if err != nil {
			return nil, service.TaskErrorWrapperLocal(
				fmt.Errorf("failed to decode fetched image: %w", err),
				"invalid_image",
				http.StatusBadRequest,
			)
		}
		return decoded, nil
	}

	if !strings.Contains(src, "://") && !strings.ContainsRune(src, ':') {
		if decoded, taskErr := decodeRawBase64Image(src); taskErr == nil {
			return decoded, nil
		} else if taskErr.Code == "image_too_large" {
			return nil, taskErr
		}
	}

	return nil, service.TaskErrorWrapperLocal(
		fmt.Errorf("unsupported image source format: expected multipart file, data URI, raw base64 JPEG/PNG, or http(s) URL"),
		"invalid_image",
		http.StatusBadRequest,
	)
}

func decodeRawBase64Image(raw string) ([]byte, *dto.TaskError) {
	// Reject absurdly long inputs before stripping whitespace to avoid memory amplification.
	const maxRawBase64Chars = ((MaxUploadImageBytes + 3) * 4 / 3) + 1024*1024
	if len(raw) > maxRawBase64Chars {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("base64 image exceeds maximum size of %d bytes", MaxUploadImageBytes),
			"image_too_large",
			http.StatusBadRequest,
		)
	}
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		default:
			return r
		}
	}, raw)
	if len(cleaned) < 16 {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid base64 image"), "invalid_image", http.StatusBadRequest)
	}
	if base64.StdEncoding.DecodedLen(len(cleaned)) > MaxUploadImageBytes+3 {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("base64 image exceeds maximum size of %d bytes", MaxUploadImageBytes),
			"image_too_large",
			http.StatusBadRequest,
		)
	}
	decoded, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid base64 image data: %w", err), "invalid_image", http.StatusBadRequest)
		}
	}
	if len(decoded) > MaxUploadImageBytes {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("image exceeds maximum size of %d bytes", MaxUploadImageBytes),
			"image_too_large",
			http.StatusBadRequest,
		)
	}
	return decoded, nil
}

func decodeDataURIImage(dataURI string) ([]byte, *dto.TaskError) {
	commaIdx := strings.IndexByte(dataURI, ',')
	if commaIdx <= 0 {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("malformed image data URI"), "invalid_image", http.StatusBadRequest)
	}
	header := strings.ToLower(dataURI[:commaIdx])
	payload := strings.TrimSpace(dataURI[commaIdx+1:])
	if !strings.Contains(header, ";base64") {
		return nil, service.TaskErrorWrapperLocal(fmt.Errorf("image data URI must be base64-encoded"), "invalid_image", http.StatusBadRequest)
	}
	// Guard against memory amplification before decoding.
	if base64.StdEncoding.DecodedLen(len(payload)) > MaxUploadImageBytes+3 {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("image data URI exceeds maximum size of %d bytes", MaxUploadImageBytes),
			"image_too_large",
			http.StatusBadRequest,
		)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return nil, service.TaskErrorWrapperLocal(fmt.Errorf("invalid base64 image data: %w", err), "invalid_image", http.StatusBadRequest)
		}
	}
	if len(decoded) > MaxUploadImageBytes {
		return nil, service.TaskErrorWrapperLocal(
			fmt.Errorf("image exceeds maximum size of %d bytes", MaxUploadImageBytes),
			"image_too_large",
			http.StatusBadRequest,
		)
	}
	return decoded, nil
}

func normalizeDetectedMIME(ct string) string {
	base := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	if base == "image/jpg" {
		return "image/jpeg"
	}
	return base
}
