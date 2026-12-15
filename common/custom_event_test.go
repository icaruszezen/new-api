package common

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingSSEWriter struct {
	header      http.Header
	failOnWrite int
	writes      int
	err         error
}

func (w *failingSSEWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failingSSEWriter) WriteHeader(int) {}

func (w *failingSSEWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes >= w.failOnWrite {
		return 0, w.err
	}
	return len(p), nil
}

func TestCustomEventRenderPropagatesWriteErrors(t *testing.T) {
	writeErr := errors.New("broken pipe")

	t.Run("data payload write error", func(t *testing.T) {
		w := &failingSSEWriter{failOnWrite: 1, err: writeErr}
		err := CustomEvent{Data: "data: {\"ok\":true}"}.Render(w)
		require.ErrorIs(t, err, writeErr)
		assert.Equal(t, "text/event-stream", w.Header().Get("Content-Type"))
	})

	t.Run("trailing blank line write error", func(t *testing.T) {
		w := &failingSSEWriter{failOnWrite: 2, err: writeErr}
		err := CustomEvent{Data: "data: {\"ok\":true}"}.Render(w)
		require.ErrorIs(t, err, writeErr)
	})
}
