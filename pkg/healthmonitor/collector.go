package healthmonitor

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	collectorBatchSize      = 5000
	collectorMaxRunDuration = 45 * time.Second
	collectorLagSeconds     = 5
	clickHouseSliceSeconds  = 300
	clickHouseMaxSlicesRun  = 288 // up to 24h per run
	unassignedGroupLabel    = "unknown"
	maxSampleMessageRunes   = 1000
	maxModelNameRunes       = 128
	maxGroupNameRunes       = 64
	maxErrorMetaFieldRunes  = 64
)

var syncRunning atomic.Bool

// IsSyncing reports whether a background backfill or incremental sync is actively running in this process.
func IsSyncing() bool {
	return syncRunning.Load()
}

// SyncOnce executes one incremental collection pass (or initial 24h backfill if uninitialized),
// persists aggregated buckets/errors transactionally with the cursor, and prunes expired rows.
func SyncOnce(ctx context.Context, report func(processed, total int)) (SyncSummary, error) {
	return syncOnceAt(ctx, time.Now().Unix(), report)
}

func syncOnceAt(ctx context.Context, nowTs int64, report func(processed, total int)) (SyncSummary, error) {
	summary := SyncSummary{}
	if model.DB == nil || model.LOG_DB == nil {
		return summary, nil
	}
	if !syncRunning.CompareAndSwap(false, true) {
		return summary, nil
	}
	defer syncRunning.Store(false)

	state, err := model.GetHealthMonitorState()
	if err != nil {
		return summary, err
	}

	isBackfill := state.BackfillCompletedAt == 0
	if isBackfill {
		summary.Mode = "backfill"
	} else {
		summary.Mode = "incremental"
	}

	deadline := time.Now().Add(collectorMaxRunDuration)
	var syncErr error
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		syncErr = syncClickHouse(ctx, state, nowTs, deadline, isBackfill, &summary, report)
	} else {
		syncErr = syncRelational(ctx, state, nowTs, deadline, isBackfill, &summary, report)
	}
	if syncErr != nil {
		_ = model.SaveHealthMonitorSyncError(nowTs, syncErr.Error())
		return summary, syncErr
	}

	if err := pruneExpiredData(nowTs); err != nil {
		common.SysError("health monitor retention prune failed: " + err.Error())
	} else {
		summary.Pruned = true
	}

	return summary, nil
}

func syncRelational(
	ctx context.Context,
	state model.HealthMonitorState,
	nowTs int64,
	deadline time.Time,
	isBackfill bool,
	summary *SyncSummary,
	report func(processed, total int),
) error {
	upperTs := nowTs - collectorLagSeconds
	if upperTs <= 0 {
		return nil
	}
	cutoff5m := nowTs - int64(Retention5mHours)*3600
	cutoff1h := nowTs - int64(Retention1hDays)*86400

	maxSafeId, err := model.GetMaxLogIdUpTo(ctx, upperTs)
	if err != nil {
		return err
	}

	afterId := state.LastLogId
	lastCreatedAt := state.LastLogCreatedAt

	if isBackfill && afterId == 0 {
		backfillSince := upperTs - int64(InitialBackfillHours)*3600
		minId, err := model.GetMinLogIdSince(ctx, backfillSince, upperTs)
		if err != nil {
			return err
		}
		if minId == 0 || minId > maxSafeId {
			nextState := model.HealthMonitorState{
				StateKey:            model.HealthMonitorStateKeyDefault,
				LastLogCreatedAt:    upperTs,
				LastLogId:           maxSafeId,
				BackfillCompletedAt: nowTs,
				LastSyncAt:          nowTs,
				LastSyncError:       "",
				LastProcessedRows:   0,
			}
			return model.ApplyHealthMonitorBatch(nil, nil, nextState)
		}
		afterId = minId - 1
	}

	if afterId >= maxSafeId {
		backfillCompletedAt := state.BackfillCompletedAt
		if isBackfill {
			backfillCompletedAt = nowTs
		}
		nextState := model.HealthMonitorState{
			StateKey:            model.HealthMonitorStateKeyDefault,
			LastLogCreatedAt:    max(lastCreatedAt, state.LastLogCreatedAt),
			LastLogId:           afterId,
			BackfillCompletedAt: backfillCompletedAt,
			LastSyncAt:          nowTs,
			LastSyncError:       "",
			LastProcessedRows:   0,
		}
		return model.ApplyHealthMonitorBatch(nil, nil, nextState)
	}

	var totalProcessed int64
	reachedEnd := false

	for afterId < maxSafeId {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if totalProcessed > 0 && time.Now().After(deadline) {
			break
		}
		rows, err := model.FetchHealthMonitorLogsRelational(ctx, afterId, maxSafeId, collectorBatchSize)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			afterId = maxSafeId
			reachedEnd = true
			break
		}

		acc := newBatchAccumulator(cutoff5m, cutoff1h)
		for _, row := range rows {
			acc.ingest(row)
			if row.Id > afterId {
				afterId = row.Id
			}
			if row.CreatedAt > lastCreatedAt {
				lastCreatedAt = row.CreatedAt
			}
		}

		buckets, errRows := acc.finalize()
		totalProcessed += int64(len(rows))
		summary.ProcessedRows += int64(len(rows))
		summary.BucketUpserts += len(buckets)
		summary.ErrorUpserts += len(errRows)

		if len(rows) < collectorBatchSize || afterId >= maxSafeId {
			afterId = maxSafeId
			reachedEnd = true
		}

		backfillCompletedAt := state.BackfillCompletedAt
		if isBackfill && reachedEnd {
			backfillCompletedAt = nowTs
		}

		nextState := model.HealthMonitorState{
			StateKey:            model.HealthMonitorStateKeyDefault,
			LastLogCreatedAt:    lastCreatedAt,
			LastLogId:           afterId,
			BackfillCompletedAt: backfillCompletedAt,
			LastSyncAt:          nowTs,
			LastSyncError:       "",
			LastProcessedRows:   int64(len(rows)),
		}
		if err := model.ApplyHealthMonitorBatch(buckets, errRows, nextState); err != nil {
			return err
		}
		state = nextState

		if report != nil {
			report(int(totalProcessed), int(totalProcessed))
		}
		if reachedEnd {
			break
		}
	}

	if totalProcessed == 0 {
		backfillCompletedAt := state.BackfillCompletedAt
		if isBackfill && reachedEnd {
			backfillCompletedAt = nowTs
		}
		nextState := model.HealthMonitorState{
			StateKey:            model.HealthMonitorStateKeyDefault,
			LastLogCreatedAt:    max(lastCreatedAt, state.LastLogCreatedAt),
			LastLogId:           afterId,
			BackfillCompletedAt: backfillCompletedAt,
			LastSyncAt:          nowTs,
			LastSyncError:       "",
			LastProcessedRows:   0,
		}
		return model.ApplyHealthMonitorBatch(nil, nil, nextState)
	}
	return nil
}

func syncClickHouse(
	ctx context.Context,
	state model.HealthMonitorState,
	nowTs int64,
	deadline time.Time,
	isBackfill bool,
	summary *SyncSummary,
	report func(processed, total int),
) error {
	upperTs := nowTs - collectorLagSeconds
	if upperTs <= 0 {
		return nil
	}
	cutoff5m := nowTs - int64(Retention5mHours)*3600
	cutoff1h := nowTs - int64(Retention1hDays)*86400

	afterTs := state.LastLogCreatedAt
	if isBackfill && afterTs == 0 {
		afterTs = upperTs - int64(InitialBackfillHours)*3600
		if afterTs < 0 {
			afterTs = 0
		}
	}
	if afterTs >= upperTs {
		backfillCompletedAt := state.BackfillCompletedAt
		if isBackfill {
			backfillCompletedAt = nowTs
		}
		nextState := model.HealthMonitorState{
			StateKey:            model.HealthMonitorStateKeyDefault,
			LastLogCreatedAt:    afterTs,
			LastLogId:           0,
			BackfillCompletedAt: backfillCompletedAt,
			LastSyncAt:          nowTs,
			LastSyncError:       "",
			LastProcessedRows:   0,
		}
		return model.ApplyHealthMonitorBatch(nil, nil, nextState)
	}

	slicesDone := 0
	for afterTs < upperTs && slicesDone < clickHouseMaxSlicesRun {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if slicesDone > 0 && time.Now().After(deadline) {
			break
		}
		sliceEnd := afterTs + clickHouseSliceSeconds
		if sliceEnd > upperTs {
			sliceEnd = upperTs
		}

		acc := newBatchAccumulator(cutoff5m, cutoff1h)
		var sliceRows int64
		err := model.ScanHealthMonitorLogsClickHouse(ctx, afterTs, sliceEnd, func(row model.HealthMonitorLogRow) error {
			acc.ingest(row)
			sliceRows++
			return nil
		})
		if err != nil {
			return err
		}

		buckets, errRows := acc.finalize()
		summary.ProcessedRows += sliceRows
		summary.BucketUpserts += len(buckets)
		summary.ErrorUpserts += len(errRows)

		backfillCompletedAt := state.BackfillCompletedAt
		if isBackfill && sliceEnd >= upperTs {
			backfillCompletedAt = nowTs
		}
		nextState := model.HealthMonitorState{
			StateKey:            model.HealthMonitorStateKeyDefault,
			LastLogCreatedAt:    sliceEnd,
			LastLogId:           0,
			BackfillCompletedAt: backfillCompletedAt,
			LastSyncAt:          nowTs,
			LastSyncError:       "",
			LastProcessedRows:   sliceRows,
		}
		if err := model.ApplyHealthMonitorBatch(buckets, errRows, nextState); err != nil {
			return err
		}
		state = nextState
		afterTs = sliceEnd
		slicesDone++

		if report != nil {
			report(int(summary.ProcessedRows), int(summary.ProcessedRows))
		}
	}
	return nil
}

func pruneExpiredData(nowTs int64) error {
	cutoff5m := alignBucket(nowTs-int64(Retention5mHours)*3600, model.HealthMonitorGranularity5m)
	if err := model.DeleteHealthMonitorDataBefore(model.HealthMonitorGranularity5m, cutoff5m); err != nil {
		return err
	}
	cutoff1h := alignBucket(nowTs-int64(Retention1hDays)*86400, model.HealthMonitorGranularity1h)
	return model.DeleteHealthMonitorDataBefore(model.HealthMonitorGranularity1h, cutoff1h)
}

type bucketAggKey struct {
	granularity int
	bucketTs    int64
	groupName   string
	channelId   int
	modelName   string
}

type errorAggKey struct {
	granularity     int
	bucketTs        int64
	groupName       string
	channelId       int
	modelName       string
	fingerprintHash string
}

type batchAccumulator struct {
	cutoff5m int64
	cutoff1h int64
	buckets  map[bucketAggKey]*model.HealthMonitorBucket
	errors   map[errorAggKey]*model.HealthMonitorError
}

func newBatchAccumulator(cutoff5m int64, cutoff1h int64) *batchAccumulator {
	return &batchAccumulator{
		cutoff5m: cutoff5m,
		cutoff1h: cutoff1h,
		buckets:  make(map[bucketAggKey]*model.HealthMonitorBucket),
		errors:   make(map[errorAggKey]*model.HealthMonitorError),
	}
}

type parsedLogOther struct {
	Frt                   float64 `json:"frt"`
	CacheTokens           int64   `json:"cache_tokens"`
	CacheWriteTokens      int64   `json:"cache_write_tokens"`
	CacheCreationTokens   int64   `json:"cache_creation_tokens"`
	CacheCreationTokens5m int64   `json:"cache_creation_tokens_5m"`
	CacheCreationTokens1h int64   `json:"cache_creation_tokens_1h"`
	InputTokensTotal      int64   `json:"input_tokens_total"`
	Claude                bool    `json:"claude"`
	UsageSemantic         string  `json:"usage_semantic"`
	ViolationFee          bool    `json:"violation_fee"`
	StatusCode            int     `json:"status_code"`
	ErrorType             string  `json:"error_type"`
	ErrorCode             string  `json:"error_code"`
	AdminInfo             *struct {
		LocalCountTokens     bool              `json:"local_count_tokens"`
		UsageBillingPath     string            `json:"usage_billing_path"`
		UseChannel           []json.RawMessage `json:"use_channel"`
		RealStatusCode       int               `json:"real_status_code"`
		RealError            string            `json:"real_error"`
		RetryExhaustedReason string            `json:"retry_exhausted_reason"`
		LastChannelId        int               `json:"last_channel_id"`
	} `json:"admin_info"`
}

func (a *batchAccumulator) getBucket(granularity int, bucketTs int64, groupName string, channelId int, modelName string) *model.HealthMonitorBucket {
	key := bucketAggKey{
		granularity: granularity,
		bucketTs:    bucketTs,
		groupName:   groupName,
		channelId:   channelId,
		modelName:   modelName,
	}
	b, ok := a.buckets[key]
	if !ok {
		b = &model.HealthMonitorBucket{
			Granularity: granularity,
			BucketTs:    bucketTs,
			GroupName:   groupName,
			ChannelId:   channelId,
			ModelName:   modelName,
		}
		a.buckets[key] = b
	}
	return b
}

func (a *batchAccumulator) forEachGranularity(createdAt int64, fn func(granularity int, bucketTs int64)) {
	if createdAt >= a.cutoff5m {
		fn(model.HealthMonitorGranularity5m, alignBucket(createdAt, model.HealthMonitorGranularity5m))
	}
	if createdAt >= a.cutoff1h {
		fn(model.HealthMonitorGranularity1h, alignBucket(createdAt, model.HealthMonitorGranularity1h))
	}
}

func (a *batchAccumulator) ingest(row model.HealthMonitorLogRow) {
	if row.CreatedAt <= 0 {
		return
	}
	if row.CreatedAt < a.cutoff1h && row.CreatedAt < a.cutoff5m {
		return
	}
	if row.Type == model.LogTypeConsume && isChannelTestLog(row) {
		return
	}

	var other parsedLogOther
	if strings.TrimSpace(row.Other) != "" {
		_ = common.UnmarshalJsonStr(row.Other, &other)
	}
	if row.Type == model.LogTypeConsume && other.ViolationFee {
		return
	}

	groupName := normalizeGroupName(row.Group)
	modelName := normalizeModelName(row.ModelName)
	channelId := max(row.ChannelId, 0)

	switch row.Type {
	case model.LogTypeConsume:
		a.ingestConsume(row, other, groupName, channelId, modelName)
	case model.LogTypeError:
		a.ingestError(row, other, groupName, channelId, modelName, false)
	case model.LogTypeRetry:
		a.ingestError(row, other, groupName, channelId, modelName, true)
	}
}

func (a *batchAccumulator) ingestConsume(
	row model.HealthMonitorLogRow,
	other parsedLogOther,
	groupName string,
	channelId int,
	modelName string,
) {
	useChain := parseUseChannelChain(other)
	retried := len(useChain) > 1
	sameRetries, crossRetries := analyzeRetryChain(useChain)

	var cacheStats *logCacheStats
	if !isEstimatedUsageLog(row.Content, other) {
		cacheStats = extractLogCacheStats(row.PromptTokens, other)
	}

	ttftMs := int64(other.Frt)
	hasTtft := row.IsStream && ttftMs > 0
	useTimeMs := int64(max(row.UseTime, 0)) * 1000
	if ttftMs > useTimeMs {
		useTimeMs = ttftMs
	}

	a.forEachGranularity(row.CreatedAt, func(granularity int, bucketTs int64) {
		b := a.getBucket(granularity, bucketTs, groupName, channelId, modelName)
		b.SuccessCount++
		if retried {
			b.RetriedSuccessCount++
		}
		if crossRetries > 0 {
			b.CrossChannelRetryCount += crossRetries
		}
		if cacheStats != nil && cacheStats.InputTokens > 0 {
			b.CacheSampleCount++
			b.CacheInputTokens += cacheStats.InputTokens
			b.CacheReadTokens += cacheStats.ReadTokens
			b.CacheWriteTokens += cacheStats.WriteTokens
			if cacheStats.ReadTokens > 0 || cacheStats.WriteTokens > 0 {
				b.CachedRequestCount++
				b.CachedOnlyInputTokens += cacheStats.InputTokens
				b.CachedOnlyReadTokens += cacheStats.ReadTokens
				b.CachedOnlyWriteTokens += cacheStats.WriteTokens
			}
		}
		b.UseTimeSumMs += useTimeMs
		b.UseTimeCount++
		if hasTtft {
			b.TtftSumMs += ttftMs
			b.TtftCount++
		}
		for chId, count := range sameRetries {
			chBucket := a.getBucket(granularity, bucketTs, groupName, chId, modelName)
			chBucket.SameChannelRetryCount += count
		}
	})
}

func (a *batchAccumulator) ingestError(
	row model.HealthMonitorLogRow,
	other parsedLogOther,
	groupName string,
	channelId int,
	modelName string,
	isRetry bool,
) {
	statusCode, errType, errCode, rawMsg := extractErrorDetails(row, other)
	isRetryExhausted := !isRetry && channelId == 0 && other.AdminInfo != nil && strings.TrimSpace(other.AdminInfo.RetryExhaustedReason) != ""
	ignored := ShouldIgnoreErrorLog(statusCode, errType, errCode, rawMsg)

	normalizedMsg := NormalizeErrorMessage(rawMsg)
	if normalizedMsg == "" {
		normalizedMsg = fallbackErrorLabel(statusCode, errType, errCode)
	}
	fpHash := BuildErrorFingerprint(statusCode, errType, errCode, normalizedMsg, isRetry, ignored, isRetryExhausted)
	sampleMsg := truncateRunes(strings.TrimSpace(rawMsg), maxSampleMessageRunes)

	var (
		retried      bool
		sameRetries  map[int]int64
		crossRetries int64
	)
	if !isRetry {
		useChain := parseUseChannelChain(other)
		retried = len(useChain) > 1
		sameRetries, crossRetries = analyzeRetryChain(useChain)
	}

	a.forEachGranularity(row.CreatedAt, func(granularity int, bucketTs int64) {
		b := a.getBucket(granularity, bucketTs, groupName, channelId, modelName)
		if isRetry {
			if ignored {
				b.RetryIgnoredFailCount++
			} else {
				b.RetryFailCount++
			}
		} else {
			if ignored {
				b.FinalIgnoredErrorCount++
				if retried {
					b.RetriedIgnoredErrorCount++
				}
			} else {
				b.FinalErrorCount++
				if retried {
					b.RetriedFinalErrorCount++
				}
			}
			if crossRetries > 0 {
				b.CrossChannelRetryCount += crossRetries
			}
			for chId, count := range sameRetries {
				chBucket := a.getBucket(granularity, bucketTs, groupName, chId, modelName)
				chBucket.SameChannelRetryCount += count
			}
		}

		eKey := errorAggKey{
			granularity:     granularity,
			bucketTs:        bucketTs,
			groupName:       groupName,
			channelId:       channelId,
			modelName:       modelName,
			fingerprintHash: fpHash,
		}
		eRow, ok := a.errors[eKey]
		if !ok {
			eRow = &model.HealthMonitorError{
				Granularity:       granularity,
				BucketTs:          bucketTs,
				GroupName:         groupName,
				ChannelId:         channelId,
				ModelName:         modelName,
				FingerprintHash:   fpHash,
				StatusCode:        statusCode,
				ErrorType:         truncateRunes(errType, maxErrorMetaFieldRunes),
				ErrorCode:         truncateRunes(errCode, maxErrorMetaFieldRunes),
				NormalizedMessage: normalizedMsg,
				SampleMessage:     sampleMsg,
				SampleRequestId:   truncateRunes(row.RequestId, 64),
				IsRetryError:      isRetry,
				IsIgnored:         ignored,
				IsRetryExhausted:  isRetryExhausted,
				Count:             0,
				LastSeenAt:        row.CreatedAt,
			}
			a.errors[eKey] = eRow
		}
		eRow.Count++
		if row.CreatedAt >= eRow.LastSeenAt {
			eRow.LastSeenAt = row.CreatedAt
			eRow.SampleMessage = sampleMsg
			eRow.SampleRequestId = truncateRunes(row.RequestId, 64)
		}
	})
}

func (a *batchAccumulator) finalize() ([]model.HealthMonitorBucket, []model.HealthMonitorError) {
	buckets := make([]model.HealthMonitorBucket, 0, len(a.buckets))
	for _, b := range a.buckets {
		buckets = append(buckets, *b)
	}
	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].Granularity != buckets[j].Granularity {
			return buckets[i].Granularity < buckets[j].Granularity
		}
		if buckets[i].BucketTs != buckets[j].BucketTs {
			return buckets[i].BucketTs < buckets[j].BucketTs
		}
		if buckets[i].GroupName != buckets[j].GroupName {
			return buckets[i].GroupName < buckets[j].GroupName
		}
		if buckets[i].ChannelId != buckets[j].ChannelId {
			return buckets[i].ChannelId < buckets[j].ChannelId
		}
		return buckets[i].ModelName < buckets[j].ModelName
	})

	errRows := make([]model.HealthMonitorError, 0, len(a.errors))
	for _, e := range a.errors {
		errRows = append(errRows, *e)
	}
	sort.Slice(errRows, func(i, j int) bool {
		if errRows[i].Granularity != errRows[j].Granularity {
			return errRows[i].Granularity < errRows[j].Granularity
		}
		if errRows[i].BucketTs != errRows[j].BucketTs {
			return errRows[i].BucketTs < errRows[j].BucketTs
		}
		if errRows[i].GroupName != errRows[j].GroupName {
			return errRows[i].GroupName < errRows[j].GroupName
		}
		if errRows[i].ChannelId != errRows[j].ChannelId {
			return errRows[i].ChannelId < errRows[j].ChannelId
		}
		if errRows[i].ModelName != errRows[j].ModelName {
			return errRows[i].ModelName < errRows[j].ModelName
		}
		return errRows[i].FingerprintHash < errRows[j].FingerprintHash
	})

	return buckets, errRows
}

type logCacheStats struct {
	InputTokens int64
	ReadTokens  int64
	WriteTokens int64
}

func isChannelTestLog(row model.HealthMonitorLogRow) bool {
	return row.TokenId == 0 && (row.TokenName == "模型测试" || row.Content == "模型测试")
}

// isEstimatedUsageLog aligns with service.billedOnLocalEstimate: when usage_billing_path is
// present it is authoritative (Claude streams interrupted after message_start may carry
// local_count_tokens=true for estimated completion while still having real upstream input/cache
// tokens). Older logs without usage_billing_path fall back to local_count_tokens.
func isEstimatedUsageLog(content string, other parsedLogOther) bool {
	if other.AdminInfo != nil {
		path := strings.ToLower(strings.TrimSpace(other.AdminInfo.UsageBillingPath))
		if path != "" {
			return path == "local" || strings.HasSuffix(path, "-estimated")
		}
		if other.AdminInfo.LocalCountTokens {
			return true
		}
	}
	if strings.Contains(content, "上游无计费信息") || strings.Contains(content, "上游没有返回计费信息") {
		return true
	}
	return false
}

func extractLogCacheStats(promptTokens int, other parsedLogOther) *logCacheStats {
	cacheRead := max(other.CacheTokens, int64(0))
	cacheWrite := other.CacheWriteTokens
	if cacheWrite <= 0 {
		split := max(other.CacheCreationTokens5m, int64(0)) + max(other.CacheCreationTokens1h, int64(0))
		cacheWrite = max(other.CacheCreationTokens, split)
	}
	if cacheWrite < 0 {
		cacheWrite = 0
	}
	cacheTotal := cacheRead + cacheWrite

	isLegacyClaudeDerived := !other.Claude && other.UsageSemantic == "" && other.InputTokensTotal == 0 &&
		(other.CacheCreationTokens5m > 0 || other.CacheCreationTokens1h > 0)
	isClaude := other.Claude || strings.EqualFold(other.UsageSemantic, "anthropic") || isLegacyClaudeDerived

	var totalInput int64
	if other.InputTokensTotal > 0 {
		totalInput = max(other.InputTokensTotal, cacheTotal)
	} else if isClaude {
		totalInput = max(int64(promptTokens), int64(0)) + cacheTotal
	} else {
		totalInput = max(int64(promptTokens), cacheTotal)
	}

	if totalInput <= 0 {
		return nil
	}
	if cacheRead > totalInput {
		cacheRead = totalInput
	}
	if cacheRead+cacheWrite > totalInput {
		cacheWrite = totalInput - cacheRead
	}
	return &logCacheStats{
		InputTokens: totalInput,
		ReadTokens:  cacheRead,
		WriteTokens: cacheWrite,
	}
}

func parseUseChannelChain(other parsedLogOther) []int {
	if other.AdminInfo == nil || len(other.AdminInfo.UseChannel) == 0 {
		return nil
	}
	chain := make([]int, 0, len(other.AdminInfo.UseChannel))
	for _, raw := range other.AdminInfo.UseChannel {
		s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
		if s == "" {
			continue
		}
		if id, err := strconv.Atoi(s); err == nil && id > 0 {
			chain = append(chain, id)
		}
	}
	return chain
}

func parseUseChannelStrings(other parsedLogOther) []string {
	if other.AdminInfo == nil || len(other.AdminInfo.UseChannel) == 0 {
		return nil
	}
	out := make([]string, 0, len(other.AdminInfo.UseChannel))
	for _, raw := range other.AdminInfo.UseChannel {
		s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func analyzeRetryChain(chain []int) (sameChannel map[int]int64, crossChannel int64) {
	if len(chain) <= 1 {
		return nil, 0
	}
	for i := 1; i < len(chain); i++ {
		if chain[i] == chain[i-1] {
			if sameChannel == nil {
				sameChannel = make(map[int]int64)
			}
			sameChannel[chain[i]]++
		} else {
			crossChannel++
		}
	}
	return sameChannel, crossChannel
}

func extractErrorDetails(row model.HealthMonitorLogRow, other parsedLogOther) (statusCode int, errorType string, errorCode string, message string) {
	statusCode = other.StatusCode
	errorType = strings.TrimSpace(other.ErrorType)
	errorCode = strings.TrimSpace(other.ErrorCode)
	message = strings.TrimSpace(row.Content)

	if other.AdminInfo != nil {
		if other.AdminInfo.RealStatusCode > 0 {
			statusCode = other.AdminInfo.RealStatusCode
		}
		if realErr := strings.TrimSpace(other.AdminInfo.RealError); realErr != "" {
			message = realErr
		}
	}
	return statusCode, errorType, errorCode, message
}

func fallbackErrorLabel(statusCode int, errorType string, errorCode string) string {
	switch {
	case errorCode != "":
		return errorCode
	case errorType != "":
		return errorType
	case statusCode > 0:
		return "HTTP " + strconv.Itoa(statusCode)
	default:
		return "unknown error"
	}
}

func alignBucket(ts int64, granularity int) int64 {
	g := int64(granularity)
	if g <= 0 {
		return ts
	}
	return ts - (ts % g)
}

func normalizeGroupName(group string) string {
	trimmed := strings.TrimSpace(group)
	if trimmed == "" {
		return unassignedGroupLabel
	}
	return truncateRunes(trimmed, maxGroupNameRunes)
}

func normalizeModelName(modelName string) string {
	return truncateRunes(strings.TrimSpace(modelName), maxModelNameRunes)
}
