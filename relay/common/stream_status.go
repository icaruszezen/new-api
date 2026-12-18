package common

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

type StreamEndReason string

const (
	StreamEndReasonNone       StreamEndReason = ""
	StreamEndReasonDone       StreamEndReason = "done"
	StreamEndReasonTimeout    StreamEndReason = "timeout"
	StreamEndReasonClientGone StreamEndReason = "client_gone"
	// StreamEndReasonDrained：客户端已断开，但 DrainUpstreamOnClientDisconnect
	// 仍把上游读到了正常终态（[DONE]/EOF）。上游到底是 [DONE] 还是 EOF 记在
	// DrainedFrom，需要区分的地方（首字后错误准则 4）用 UpstreamEndReason()。
	StreamEndReasonDrained         StreamEndReason = "drained"
	StreamEndReasonScannerErr      StreamEndReason = "scanner_error"
	StreamEndReasonHandlerStop     StreamEndReason = "handler_stop"
	StreamEndReasonEOF             StreamEndReason = "eof"
	StreamEndReasonPanic           StreamEndReason = "panic"
	StreamEndReasonPingFail        StreamEndReason = "ping_fail"
	StreamEndReasonFirstTokenError StreamEndReason = "first_token_error"
)

const maxStreamErrorEntries = 20

type StreamErrorEntry struct {
	Message   string
	Timestamp time.Time
}

type StreamStatus struct {
	EndReason StreamEndReason
	EndError  error
	endOnce   sync.Once

	// ClientGone records that the client disconnected while the upstream was
	// still streaming, whether or not the upstream was then drained.
	ClientGone bool
	// DrainedFrom is the upstream terminal (done or eof) that a successful
	// client-disconnect drain was relabelled from.
	DrainedFrom StreamEndReason
	// DrainDuration is how long the upstream was read after the client left.
	DrainDuration time.Duration

	mu                  sync.Mutex
	Errors              []StreamErrorEntry
	ErrorCount          int
	noEvent             bool
	nonEventText        string
	noEventWritten      int
	emptyFailure        bool
	errorEventForwarded bool
}

func NewStreamStatus() *StreamStatus {
	return &StreamStatus{}
}

func (s *StreamStatus) SetEndReason(reason StreamEndReason, err error) {
	if s == nil {
		return
	}
	s.endOnce.Do(func() {
		s.EndReason = reason
		s.EndError = err
	})
}

// OverrideEndReason replaces the first-wins end reason after every stream
// goroutine has exited. Used for Responses first-token-error billing and for
// remapping a successful client-disconnect drain to StreamEndReasonDrained.
func (s *StreamStatus) OverrideEndReason(reason StreamEndReason, err error) {
	if s == nil {
		return
	}
	s.EndReason = reason
	s.EndError = err
}

// MarkDrained relabels a stream whose upstream reached its own end (done or
// eof) after the client disconnected. Any other end reason, such as a handler
// stop or a scanner error, is kept because the drain did not complete.
// Call it only after every stream goroutine has exited.
func (s *StreamStatus) MarkDrained(drainDuration time.Duration) bool {
	if s == nil {
		return false
	}
	s.ClientGone = true
	s.DrainDuration = drainDuration
	if s.EndReason != StreamEndReasonDone && s.EndReason != StreamEndReasonEOF {
		return false
	}
	s.DrainedFrom = s.EndReason
	s.OverrideEndReason(StreamEndReasonDrained, nil)
	return true
}

// UpstreamEndReason is how the upstream side of the stream ended: the done or
// eof a drained stream reached, otherwise EndReason.
func (s *StreamStatus) UpstreamEndReason() StreamEndReason {
	if s == nil {
		return StreamEndReasonNone
	}
	if s.EndReason == StreamEndReasonDrained && s.DrainedFrom != StreamEndReasonNone {
		return s.DrainedFrom
	}
	return s.EndReason
}

func (s *StreamStatus) RecordError(msg string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ErrorCount++
	if len(s.Errors) < maxStreamErrorEntries {
		s.Errors = append(s.Errors, StreamErrorEntry{
			Message:   msg,
			Timestamp: time.Now(),
		})
	}
}

func (s *StreamStatus) HasErrors() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount > 0
}

func (s *StreamStatus) TotalErrorCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount
}

// MarkNoEvent records that the stream carried no data event, with the start
// of any non-SSE text the upstream sent (such as a bare JSON/HTML error body),
// and the size of the client response when the stream ended.
func (s *StreamStatus) MarkNoEvent(nonEventText string, written int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noEvent = true
	s.nonEventText = nonEventText
	s.noEventWritten = written
}

// WroteAfterNoEvent reports whether the client response grew after a stream
// without events ended, as when a converting handler closes the client's
// stream with its own final chunk.
func (s *StreamStatus) WroteAfterNoEvent(written int) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.noEvent && written > s.noEventWritten
}

// EndedWithoutEvent reports whether the upstream ended the stream before
// sending a single data event. A client disconnect or ping write failure does
// not count, because the upstream may still have been working on the request.
func (s *StreamStatus) EndedWithoutEvent() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.noEvent && s.EndReason != StreamEndReasonClientGone && s.EndReason != StreamEndReasonPingFail
}

// NonEventText returns what the upstream sent outside SSE events in a stream
// that carried none.
func (s *StreamStatus) NonEventText() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nonEventText
}

// MarkEmptyFailure explicitly marks a stream as a zero-substantive-output
// failure (for example, a Responses pre-output failure after prelude events).
func (s *StreamStatus) MarkEmptyFailure() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emptyFailure = true
}

// IsEmptyFailure reports whether the stream ended with zero substantive output,
// either via zero SSE events or an explicit pre-output failure marker.
func (s *StreamStatus) IsEmptyFailure() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emptyFailure {
		return true
	}
	return s.noEvent && s.EndReason != StreamEndReasonClientGone && s.EndReason != StreamEndReasonPingFail
}

// MarkErrorEventForwarded records that an in-stream SSE error event has already
// been written to the client response, so controller error handling does not
// append a duplicate SSE error frame.
func (s *StreamStatus) MarkErrorEventForwarded() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errorEventForwarded = true
}

// ErrorEventForwarded reports whether an in-stream SSE error event was already
// forwarded to the client on this stream.
func (s *StreamStatus) ErrorEventForwarded() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errorEventForwarded
}

func (s *StreamStatus) IsNormalEnd() bool {
	if s == nil {
		return true
	}
	return s.EndReason == StreamEndReasonDone ||
		s.EndReason == StreamEndReasonEOF ||
		s.EndReason == StreamEndReasonHandlerStop ||
		s.EndReason == StreamEndReasonDrained
}

func (s *StreamStatus) Summary() string {
	if s == nil {
		return "StreamStatus<nil>"
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "reason=%s", s.EndReason)
	if s.DrainedFrom != StreamEndReasonNone {
		fmt.Fprintf(b, " upstream_end=%s", s.DrainedFrom)
	}
	if s.DrainDuration > 0 {
		fmt.Fprintf(b, " drain=%s", s.DrainDuration.Round(time.Millisecond))
	}
	if s.EndError != nil {
		fmt.Fprintf(b, " end_error=%q", s.EndError.Error())
	}
	s.mu.Lock()
	if s.ErrorCount > 0 {
		fmt.Fprintf(b, " soft_errors=%d", s.ErrorCount)
	}
	s.mu.Unlock()
	return b.String()
}
