package helper

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"

	"github.com/gin-gonic/gin"
)

const (
	InitialScannerBufferSize    = 64 << 10  // 64KB (64*1024)
	DefaultMaxScannerBufferSize = 128 << 20 // 64MB (64*1024*1024) default SSE buffer size
	DefaultPingInterval         = 10 * time.Second
	// streamWriteTimeout bounds a write blocked on a client that stopped
	// reading so the unconditional wg.Wait() in cleanup can always finish.
	// Without it, a connected client with a full TCP buffer (no server
	// WriteTimeout) could hang the handler forever. streamWriteBudget adds the
	// time a client reading at streamMinClientRate needs for the data.
	streamWriteTimeout  = 30 * time.Second
	streamMinClientRate = 8 << 10 // bytes per second
	// streamMaxWriteCarry caps the budget lead that earlier writes carry into
	// the next one; streamWriteBudget lowers it further for a short
	// STREAMING_TIMEOUT.
	streamMaxWriteCarry = 60 * time.Second
	// defaultMaxNonEventText bounds what is kept of upstream text sent outside
	// SSE events in a stream that carries none.
	defaultMaxNonEventText = 2 << 10
)

func getScannerBufferSize() int {
	if constant.StreamScannerMaxBufferMB > 0 {
		return constant.StreamScannerMaxBufferMB << 20
	}
	return DefaultMaxScannerBufferSize
}

func NewStreamScanner(reader io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, InitialScannerBufferSize), getScannerBufferSize())
	return scanner
}

func copyCodexSSEHeaders(c *gin.Context, resp *http.Response) {
	if c == nil || c.Writer == nil || resp == nil {
		return
	}
	// codex
	for _, name := range []string{"X-Reasoning-Included", "X-Codex-Turn-State"} {
		values := resp.Header.Values(name)
		if !service.ShouldCopyUpstreamHeader(c, name, values) {
			continue
		}
		for _, value := range values {
			if value != "" {
				c.Writer.Header().Add(name, value)
			}
		}
	}
}

// streamWriteBudget gives the writes of one stream a deadline of
// streamWriteTimeout past the time a client reading at streamMinClientRate
// needs for the data. A fixed deadline per write cut slow clients off in the
// middle of a multi-megabyte image event, and the timeout looked like a client
// disconnect. Every write gets n/streamMinClientRate for its own n bytes, so a
// single large write keeps its size-proportional allowance. Part of the lead
// left by earlier writes carries over, because the kernel can still hold
// megabytes of them and wakes a blocked writer only after a large part of them
// drains.
//
// The carried lead is capped at
// min(streamMaxWriteCarry, max(0, STREAMING_TIMEOUT - 2*streamWriteTimeout)).
// A client that stops reading with its connection still open must fail its
// write before the STREAMING_TIMEOUT idle watchdog of the stream handlers
// (StreamScannerHandler and the AWS Bedrock event stream, both writing through
// this budget) ends the stream as a timeout: the failed write is what makes
// net/http cancel the request context, which starts the client-disconnect
// drain that reads the upstream to its final usage. Without the cap the lead
// of a fast stream grew without bound, the watchdog fired first, and billing
// fell back to an estimate. With it a blocked small write fails at most
// carry + streamWriteTimeout after it started: a full streamWriteTimeout
// before the watchdog once STREAMING_TIMEOUT reaches 2*streamWriteTimeout,
// and below that nothing carries over, which leaves small writes the fixed
// streamWriteTimeout they had before the budget. Callers serialize writes.
type streamWriteBudget struct {
	drainBy time.Time
}

// Deadline returns the write deadline for n more bytes written at now.
func (b *streamWriteBudget) Deadline(now time.Time, n int) time.Time {
	streamingTimeout := time.Duration(constant.StreamingTimeout) * time.Second
	maxCarry := max(0, min(streamMaxWriteCarry, streamingTimeout-2*streamWriteTimeout))
	if b.drainBy.Before(now) {
		b.drainBy = now
	}
	if limit := now.Add(maxCarry); b.drainBy.After(limit) {
		b.drainBy = limit
	}
	b.drainBy = b.drainBy.Add(time.Duration(n) * time.Second / streamMinClientRate)
	return b.drainBy.Add(streamWriteTimeout)
}

// streamResponseWriter sets the connection write deadline from its budget
// before every write. Writers that don't support deadlines (e.g. httptest
// recorders) are silently ignored.
type streamResponseWriter struct {
	gin.ResponseWriter
	budget streamWriteBudget
}

func (w *streamResponseWriter) Write(p []byte) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(p)))
	return w.ResponseWriter.Write(p)
}

func (w *streamResponseWriter) WriteString(s string) (int, error) {
	_ = http.NewResponseController(w.ResponseWriter).SetWriteDeadline(w.budget.Deadline(time.Now(), len(s)))
	return w.ResponseWriter.WriteString(s)
}

// Unwrap lets http.ResponseController reach the connection.
func (w *streamResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// StreamScannerOption customizes StreamScannerHandler behavior.
type StreamScannerOption func(*streamScannerConfig)

type streamScannerConfig struct {
	isFirstResponse         func(data string) bool
	deferEventStreamHeaders bool
	onDeferredPing          func(commitHeaders func()) bool
	maxNonEventText         int
}

// WithFirstResponsePredicate delays info.SetFirstResponseTime until a
// non-[DONE] SSE data frame satisfies pred. A nil predicate preserves the
// default behavior of recording the first non-[DONE] data frame.
func WithFirstResponsePredicate(pred func(data string) bool) StreamScannerOption {
	return func(cfg *streamScannerConfig) {
		cfg.isFirstResponse = pred
	}
}

// WithDeferEventStreamHeaders delays copyCodexSSEHeaders, SetEventStreamHeaders,
// and SSE ping writes until the dataHandler explicitly calls sr.CommitHeaders().
// Stopping before CommitHeaders leaves c.Writer completely unmodified so retry
// paths can switch channels or return JSON errors cleanly.
func WithDeferEventStreamHeaders() StreamScannerOption {
	return func(cfg *streamScannerConfig) {
		cfg.deferEventStreamHeaders = true
	}
}

// WithDeferredPingCommit runs fn under the stream write lock when a ping tick
// fires while SSE headers are still deferred. Returning true after invoking
// commitHeaders flushes buffered prelude events and allows the ping to write;
// returning false skips the ping.
func WithDeferredPingCommit(fn func(commitHeaders func()) bool) StreamScannerOption {
	return func(cfg *streamScannerConfig) {
		cfg.onDeferredPing = fn
	}
}

// WithMaxNonEventTextBytes raises or overrides the byte cap of non-SSE text
// captured before the first data event (default 2 KiB). Non-positive values
// keep the default.
func WithMaxNonEventTextBytes(limit int) StreamScannerOption {
	return func(cfg *streamScannerConfig) {
		if limit > 0 {
			cfg.maxNonEventText = limit
		}
	}
}

// StreamScannerHandler reads an SSE upstream and hands every `data:` payload
// to dataHandler; a `data: [DONE]` or bare `[DONE]` line ends the stream (only
// an exact marker after trimming whitespace). When the client disconnects
// it closes the upstream at once, unless info.DrainUpstreamOnClientDisconnect
// is set: then it keeps reading until the upstream ends on its own, so the
// handler still sees the final usage event, bounded by the STREAMING_TIMEOUT
// idle watchdog and STREAM_DRAIN_MAX_SECONDS.
func StreamScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(data string, sr *StreamResult), opts ...StreamScannerOption) {
	scanUpstreamStream(c, resp, info, false, dataHandler, opts...)
}

// StreamLineScannerHandler is StreamScannerHandler for upstreams that do not
// frame events as SSE `data:` lines (NDJSON, `event:`/`meta:` lines). Every
// non-blank line reaches dataHandler untouched, and no line ends the stream
// by itself: dataHandler calls sr.Done() on the protocol's final event, or
// the stream ends at EOF.
func StreamLineScannerHandler(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, dataHandler func(line string, sr *StreamResult), opts ...StreamScannerOption) {
	scanUpstreamStream(c, resp, info, true, dataHandler, opts...)
}

func scanUpstreamStream(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, rawLines bool, dataHandler func(data string, sr *StreamResult), opts ...StreamScannerOption) {

	if resp == nil || dataHandler == nil {
		return
	}

	var cfg streamScannerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	// 无条件新建 StreamStatus
	info.StreamStatus = relaycommon.NewStreamStatus()
	// Text the upstream sends outside SSE events before its first event, such
	// as a bare JSON/HTML error body returned with status 200, explains a stream
	// that never produces one. Only the scanner goroutine writes it, and it is
	// read after cleanup() has joined that goroutine.
	receivedBefore := info.ReceivedResponseCount
	nonEventLimit := cfg.maxNonEventText
	if nonEventLimit <= 0 {
		nonEventLimit = defaultMaxNonEventText
	}
	var nonEventText strings.Builder

	ctx, cancel := context.WithCancel(context.Background())

	streamingTimeout := time.Duration(constant.StreamingTimeout) * time.Second
	maxDrain := time.Duration(constant.StreamDrainMaxSeconds) * time.Second

	var (
		stopChan   = make(chan bool, 3) // 增加缓冲区避免阻塞
		scanner    = NewStreamScanner(resp.Body)
		ticker     = time.NewTicker(streamingTimeout)
		pingTicker *time.Ticker
		// 复用 RelayInfo 上的共享锁，使上游转发、Ping、prelude 共用同一把写锁
		writeMutex  = info.StreamWriteMutex()
		wg          sync.WaitGroup // 用于等待所有 goroutine 退出
		cleanupOnce sync.Once
		stopOnce    sync.Once
	)

	stop := func() {
		stopOnce.Do(func() {
			close(stopChan)
		})
	}

	generalSettings := operation_setting.GetGeneralSetting()
	pingEnabled := generalSettings.PingIntervalEnabled && !info.DisablePing
	pingInterval := time.Duration(generalSettings.PingIntervalSeconds) * time.Second
	if pingInterval <= 0 {
		pingInterval = DefaultPingInterval
	}

	if pingEnabled {
		pingTicker = time.NewTicker(pingInterval)
	}

	logger.LogDebug(c, "relay timeout seconds: %d", common.RelayTimeout)
	logger.LogDebug(c, "relay max idle conns: %d", common.RelayMaxIdleConns)
	logger.LogDebug(c, "relay max idle conns per host: %d", common.RelayMaxIdleConnsPerHost)
	logger.LogDebug(c, "streaming timeout seconds: %d", int64(streamingTimeout.Seconds()))
	logger.LogDebug(c, "ping interval seconds: %d", int64(pingInterval.Seconds()))

	cleanup := func() {
		cleanupOnce.Do(func() {
			cancel()
			stop()
			if resp.Body != nil {
				_ = resp.Body.Close()
			}

			ticker.Stop()
			if pingTicker != nil {
				pingTicker.Stop()
			}

			wg.Wait()
		})
	}
	// Ensure gin.Context is not returned to Gin's pool while any stream goroutine can still use it.
	defer cleanup()

	scanner.Split(bufio.ScanLines)
	var (
		headersCommitted atomic.Bool
		commitOnce       sync.Once
	)
	commitStreamHeaders := func() {
		commitOnce.Do(func() {
			copyCodexSSEHeaders(c, resp)
			SetEventStreamHeaders(c)
			headersCommitted.Store(true)
		})
	}
	if !cfg.deferEventStreamHeaders {
		commitStreamHeaders()
	}

	ctx = context.WithValue(ctx, "stop_chan", stopChan)

	// Handle ping data sending with improved error handling
	if pingEnabled && pingTicker != nil {
		wg.Add(1)
		gopool.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					logger.LogError(c, fmt.Sprintf("ping goroutine panic: %v", r))
					info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("ping panic: %v", r))
					stop()
				}
				logger.LogDebug(c, "ping goroutine exited")
				wg.Done()
			}()

			// 添加超时保护，防止 goroutine 无限运行
			maxPingDuration := 30 * time.Minute // 最大 ping 持续时间
			pingTimeout := time.NewTimer(maxPingDuration)
			defer pingTimeout.Stop()

			for {
				select {
				case <-pingTicker.C:
					var err error
					sent := false
					func() {
						writeMutex.Lock()
						defer writeMutex.Unlock()
						if !headersCommitted.Load() {
							if cfg.onDeferredPing == nil || !cfg.onDeferredPing(commitStreamHeaders) || !headersCommitted.Load() {
								return
							}
						}
						sent = true
						err = PingData(c)
					}()
					if !sent {
						continue
					}
					if err != nil {
						// A ping that fails because the client left must not claim
						// the first-wins end reason: the main loop records the
						// disconnect, and a drain still has to reach its own end.
						if requestContextDone(c) {
							return
						}
						logger.LogError(c, "ping data error: "+err.Error())
						info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPingFail, err)
						return
					}
					logger.LogDebug(c, "ping data sent")
				case <-ctx.Done():
					return
				case <-stopChan:
					return
				case <-c.Request.Context().Done():
					// 监听客户端断开连接
					return
				case <-pingTimeout.C:
					logger.LogError(c, "ping goroutine max duration reached")
					return
				}
			}
		})
	}

	dataChan := make(chan string, 10)

	wg.Add(1)
	gopool.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("data handler goroutine panic: %v", r))
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("handler panic: %v", r))
			}
			stop()
			wg.Done()
		}()
		sr := newStreamResult(info.StreamStatus)
		sr.commitHeaders = commitStreamHeaders
		for data := range dataChan {
			sr.reset()
			func() {
				writeMutex.Lock()
				defer writeMutex.Unlock()
				dataHandler(data, sr)
			}()
			if sr.IsStopped() {
				return
			}
		}
	})

	// Scanner goroutine with improved error handling
	wg.Add(1)
	common.RelayCtxGo(ctx, func() {
		defer func() {
			close(dataChan)
			if r := recover(); r != nil {
				logger.LogError(c, fmt.Sprintf("scanner goroutine panic: %v", r))
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonPanic, fmt.Errorf("scanner panic: %v", r))
			}
			stop()
			logger.LogDebug(c, "scanner goroutine exited")
			wg.Done()
		}()

		for scanner.Scan() {
			// 检查是否需要停止
			select {
			case <-stopChan:
				return
			case <-ctx.Done():
				return
			default:
			}

			// Any upstream line, comments and event: lines included, proves the
			// upstream is alive; the same watchdog bounds a drain's idle time.
			ticker.Reset(streamingTimeout)
			line := scanner.Text()
			logger.LogDebug(c, "stream scanner data: %s", line)

			var data string
			switch {
			case rawLines:
				if strings.TrimSpace(line) != "" {
					data = line
				}
			case strings.HasPrefix(line, "data:"):
				data = strings.TrimSpace(line[len("data:"):])
			case strings.TrimSpace(line) == "[DONE]":
				data = "[DONE]"
			default:
				trimmed := strings.TrimSpace(line)
				field, _, _ := strings.Cut(trimmed, ":")
				sseField := field == "" || field == "event" || field == "id" || field == "retry"
				if info.ReceivedResponseCount == receivedBefore && !sseField && nonEventText.Len() < nonEventLimit {
					remaining := nonEventLimit - nonEventText.Len()
					if nonEventText.Len() > 0 {
						if remaining <= 1 {
							continue
						}
						nonEventText.WriteByte('\n')
						remaining--
					}
					if len(trimmed) <= remaining {
						nonEventText.WriteString(trimmed)
					} else {
						nonEventText.WriteString(trimmed[:remaining])
					}
				}
			}
			if data == "" {
				continue
			}
			if !rawLines && data == "[DONE]" {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonDone, nil)
				logger.LogDebug(c, "received [DONE], stopping scanner")
				return
			}

			if info.IsFirstResponsePending() && (cfg.isFirstResponse == nil || cfg.isFirstResponse(data)) {
				info.SetFirstResponseTime()
			}
			info.ReceivedResponseCount++

			select {
			case dataChan <- data:
			case <-ctx.Done():
				return
			case <-stopChan:
				return
			}
		}

		// Closing the upstream body is part of stopping the scanner. Its EOF or
		// read error must not replace the actual stop reason or add a false error.
		if ctx.Err() != nil {
			return
		}
		if err := scanner.Err(); err != nil {
			if err != io.EOF {
				logger.LogError(c, "scanner error: "+err.Error())
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, err)
			}
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
	})

	// 主循环等待完成或超时。客户端断开：默认立即 cleanup 关闭上游 resp.Body，
	// 解除 scanner 阻塞并让上游停止生成。DrainUpstreamOnClientDisconnect 时不关，
	// 继续读到上游自己结束（[DONE]/EOF/错误），期间仍受同一个空闲看门狗约束，
	// 并以 STREAM_DRAIN_MAX_SECONDS 封顶；成功的终态在所有 goroutine 退出后改记为 drained。
	var (
		clientGone   = c.Request.Context().Done()
		draining     bool
		drainStart   time.Time
		drainTimer   *time.Timer
		drainExpired <-chan time.Time
		// Why a drain was cut short. Recorded only after cleanup, and only if the
		// upstream did not reach its own end in the same instant (not drained).
		drainCutReason string
	)
waitLoop:
	for {
		select {
		case <-ticker.C:
			if draining {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
				drainCutReason = "drain idle timeout"
			} else {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonTimeout, nil)
			}
			break waitLoop
		case <-stopChan:
			// EndReason already set by the goroutine that triggered stopChan.
			// If the client left in the same instant, select may still pick
			// this case; record the disconnect so the outcome does not depend
			// on which ready case won.
			if clientGone != nil && c.Request.Context().Err() != nil {
				info.StreamStatus.ClientGone = true
				if info.DrainUpstreamOnClientDisconnect {
					draining = true
					drainStart = time.Now()
				}
			}
			break waitLoop
		case <-clientGone:
			info.StreamStatus.ClientGone = true
			if !info.DrainUpstreamOnClientDisconnect {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
				break waitLoop
			}
			draining = true
			drainStart = time.Now()
			clientGone = nil
			if maxDrain > 0 {
				drainTimer = time.NewTimer(maxDrain)
				drainExpired = drainTimer.C
			}
			logger.LogInfo(c, fmt.Sprintf("stream drain: client disconnected, reading upstream to its end for billing (format=%s, path=%s)", info.RelayFormat, info.RequestURLPath))
		case <-drainExpired:
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, c.Request.Context().Err())
			drainCutReason = "drain max duration reached"
			break waitLoop
		}
	}
	if drainTimer != nil {
		drainTimer.Stop()
	}

	cleanup()
	if info.ReceivedResponseCount == receivedBefore {
		writerSize := 0
		if c != nil && c.Writer != nil {
			writerSize = c.Writer.Size()
		}
		info.StreamStatus.MarkNoEvent(strings.ToValidUTF8(nonEventText.String(), ""), writerSize)
	}
	drained := draining && info.StreamStatus.MarkDrained(time.Since(drainStart))
	if drained {
		logger.LogInfo(c, fmt.Sprintf("stream drain: upstream reached %s after client disconnect", info.StreamStatus.DrainedFrom))
	}
	if drainCutReason != "" && !drained {
		info.StreamStatus.RecordError(drainCutReason)
	}
	if info.StreamStatus.IsNormalEnd() && !info.StreamStatus.HasErrors() {
		logger.LogInfo(c, fmt.Sprintf("stream ended: %s", info.StreamStatus.Summary()))
	} else {
		logger.LogError(c, fmt.Sprintf("stream ended: %s, received=%d", info.StreamStatus.Summary(), info.ReceivedResponseCount))
	}
}
