package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api_errors "github.com/muxi-Infra/auditor-Backend/api/errors"
	"github.com/muxi-Infra/auditor-Backend/pkg/errorx"
	"github.com/muxi-Infra/auditor-Backend/pkg/logger"
)

type capturedLog struct {
	level  string
	msg    string
	fields map[string]any
}

type stubLogger struct {
	entries []capturedLog
}

func (s *stubLogger) record(level, msg string, args ...logger.Field) {
	fields := make(map[string]any, len(args))
	for _, f := range args {
		fields[f.Key] = f.Val
	}
	s.entries = append(s.entries, capturedLog{level: level, msg: msg, fields: fields})
}

func (s *stubLogger) Debug(msg string, args ...logger.Field) { s.record("debug", msg, args...) }
func (s *stubLogger) Info(msg string, args ...logger.Field)  { s.record("info", msg, args...) }
func (s *stubLogger) Warn(msg string, args ...logger.Field)  { s.record("warn", msg, args...) }
func (s *stubLogger) Error(msg string, args ...logger.Field) { s.record("error", msg, args...) }

func TestSanitizeHeaders(t *testing.T) {
	orig := http.Header{}
	orig.Set("Authorization", "Bearer super-secret-jwt")
	orig.Set("api_key", "super-secret-apikey")
	orig.Set("X-Api-Key", "another-secret-key")
	orig.Set("Cookie", "session=secret-cookie")
	orig.Set("X-Auth-Token", "secret-token")
	orig.Set("Proxy-Authorization", "Basic dXNlcjpwYXNz")
	orig.Set("Content-Type", "application/json")
	orig.Set("User-Agent", "auditor-test/1.0")

	sanitized := sanitizeHeaders(orig)

	// 敏感头已脱敏
	assert.Equal(t, []string{redactedValue}, sanitized.Values("Authorization"))
	assert.Equal(t, []string{redactedValue}, sanitized.Values("api_key"))
	assert.Equal(t, []string{redactedValue}, sanitized.Values("X-Api-Key"))
	assert.Equal(t, []string{redactedValue}, sanitized.Values("Cookie"))
	assert.Equal(t, []string{redactedValue}, sanitized.Values("X-Auth-Token"))
	assert.Equal(t, []string{redactedValue}, sanitized.Values("Proxy-Authorization"))

	// 非敏感头保留
	assert.Equal(t, []string{"application/json"}, sanitized.Values("Content-Type"))
	assert.Equal(t, []string{"auditor-test/1.0"}, sanitized.Values("User-Agent"))

	// 原始请求头未被修改
	assert.Equal(t, "Bearer super-secret-jwt", orig.Get("Authorization"))
	assert.Equal(t, "super-secret-apikey", orig.Get("api_key"))
	assert.Nil(t, sanitizeHeaders(nil))
}

func TestLoggerMiddlewareDoesNotLogSensitiveHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newCtx := func() *gin.Context {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/remove/upload", nil)
		req.Header.Set("Authorization", "Bearer jwt-plain-value")
		req.Header.Set("api_key", "apikey-plain-value")
		req.Header.Set("Cookie", "sid=cookie-plain-value")
		req.Header.Set("Content-Type", "application/json")
		ctx.Request = req
		return ctx
	}

	t.Run("commonInfo", func(t *testing.T) {
		sl := &stubLogger{}
		lm := &LoggerMiddleware{log: sl}
		lm.commonInfo(newCtx())

		require.Len(t, sl.entries, 1)
		headersStr, ok := sl.entries[0].fields["headers"].(string)
		require.True(t, ok)
		assert.NotContains(t, headersStr, "jwt-plain-value")
		assert.NotContains(t, headersStr, "apikey-plain-value")
		assert.NotContains(t, headersStr, "cookie-plain-value")
		assert.Contains(t, headersStr, redactedValue)
		assert.Contains(t, headersStr, "application/json")
	})

	t.Run("logCustomError", func(t *testing.T) {
		sl := &stubLogger{}
		lm := &LoggerMiddleware{log: sl}
		customErr := errorx.ToCustomError(api_errors.UNAUTHORIED_ERROR(errors.New("token expired")))
		lm.logCustomError(customErr, newCtx())

		require.Len(t, sl.entries, 1)
		headersStr, ok := sl.entries[0].fields["headers"].(string)
		require.True(t, ok)
		assert.NotContains(t, headersStr, "jwt-plain-value")
		assert.NotContains(t, headersStr, "apikey-plain-value")
		assert.NotContains(t, headersStr, "cookie-plain-value")
		assert.Contains(t, headersStr, redactedValue)
	})

	t.Run("logUnexpectedError", func(t *testing.T) {
		sl := &stubLogger{}
		lm := &LoggerMiddleware{log: sl}
		lm.logUnexpectedError(errors.New("boom"), newCtx())

		require.Len(t, sl.entries, 1)
		headersStr, ok := sl.entries[0].fields["headers"].(string)
		require.True(t, ok)
		assert.NotContains(t, headersStr, "jwt-plain-value")
		assert.NotContains(t, headersStr, "apikey-plain-value")
		assert.NotContains(t, headersStr, "cookie-plain-value")
		assert.Contains(t, headersStr, redactedValue)
	})
}
