package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

var redactPatterns = []string{
	"bt_",
	"hmac_key",
	"token",
	"secret",
}

func redact(v string) string {
	if len(v) > 8 && strings.HasPrefix(v, "bt_") {
		return "bt_**REDACTED**"
	}
	return v
}

type redactHandler struct {
	inner slog.Handler
	mu    sync.Mutex
}

func (h *redactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		if a.Value.Kind() == slog.KindString {
			a.Value = slog.StringValue(redactIfNeeded(a.Value.String()))
		}
		attrs = append(attrs, a)
		return true
	})
	var nsr slog.Record
	nsr = slog.NewRecord(r.Time, r.Level, redactIfNeeded(r.Message), r.PC)
	for _, a := range attrs {
		nsr.AddAttrs(a)
	}
	return h.inner.Handle(ctx, nsr)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.mu.Lock()
	defer h.mu.Unlock()
	return &redactHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{inner: h.inner.WithGroup(name)}
}

func redactIfNeeded(s string) string {
	for _, pat := range redactPatterns {
		if strings.Contains(s, pat) {
			idx := strings.Index(s, pat)
			if idx >= 0 {
				return s[:idx] + pat + "**REDACTED**"
			}
		}
	}
	return s
}

type journaldWriter struct {
	w io.Writer
}

func (jw *journaldWriter) Write(p []byte) (int, error) {
	return jw.w.Write(p)
}

func isJournaldAvailable() bool {
	f, err := os.OpenFile("/run/systemd/journal/stdout", os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func NewLogger(levelStr, format string) (*slog.Logger, error) {
	var level slog.Level
	switch levelStr {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	var writer io.Writer = os.Stderr
	if isJournaldAvailable() {
		writer = &journaldWriter{w: os.Stderr}
	}

	var handler slog.Handler
	opts := &slog.HandlerOptions{Level: level}
	switch format {
	case "logfmt":
		handler = slog.NewTextHandler(writer, opts)
	default:
		handler = slog.NewJSONHandler(writer, opts)
	}

	rh := &redactHandler{inner: handler}
	return slog.New(rh), nil
}

func InitLogging(level, format string) {
	l, err := NewLogger(level, format)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to init logger: %v\n", err)
		return
	}
	slog.SetDefault(l)
}

type LogContext struct {
	ActorID    string
	Method     string
	Duration   time.Duration
	ErrorCode  int
}

func LogRequest(ctx LogContext) {
	attrs := []slog.Attr{}
	if ctx.ActorID != "" {
		attrs = append(attrs, slog.String("actor_id", ctx.ActorID))
	}
	if ctx.Method != "" {
		attrs = append(attrs, slog.String("method", ctx.Method))
	}
	if ctx.Duration > 0 {
		attrs = append(attrs, slog.Duration("duration", ctx.Duration))
	}
	if ctx.ErrorCode != 0 {
		attrs = append(attrs, slog.Int("error_code", ctx.ErrorCode))
	}
	slog.LogAttrs(context.Background(), slog.LevelInfo, "request", attrs...)
}

func LogAuth(actorID string, success bool) {
	if success {
		slog.Info("auth_success", "actor_id", actorID)
	} else {
		slog.Warn("auth_failure", "actor_id", actorID)
	}
}

func LogBackupResult(ok bool, path string, size int64, errStr string) {
	attrs := []slog.Attr{
		slog.Bool("ok", ok),
		slog.String("path", path),
		slog.Int64("size_bytes", size),
	}
	if errStr != "" {
		attrs = append(attrs, slog.String("error", errStr))
	}
	slog.LogAttrs(context.Background(), slog.LevelInfo, "backup", attrs...)
}

func LogChainStatus(status string, brokenCount int) {
	slog.Warn("chain_status", "status", status, "broken_count", brokenCount)
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
