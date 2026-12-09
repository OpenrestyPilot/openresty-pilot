package httpapi

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// AccessLog 在设置了 ORP_HTTP_ACCESS_LOG 时逐请求输出方法、路径、状态码与耗时。
// 默认关闭，避免在生产上产生额外日志量；排查前端请求链时按需打开。
func AccessLog(next http.Handler) http.Handler {
	if strings.TrimSpace(os.Getenv("ORP_HTTP_ACCESS_LOG")) == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		log.Printf("access method=%s path=%s status=%d cost=%s", r.Method, r.URL.RequestURI(), recorder.status, time.Since(started).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Flush 透传以免影响 SSE 的流式输出。
func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
