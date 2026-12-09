package httpapi

import (
	"log"
	"net/http"
	"runtime/debug"
)

// RecoverPanics 包住 HTTP handler，避免单个请求里的 panic 终止整个控制面进程。
// 旧实现没有任何 recover，handler 或长连接（SSE）中的一次 panic 会让控制面直接
// 退出，正在进行的发布只能靠恢复流程善后；这里记录堆栈并返回 500 后继续服务。
func RecoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("http handler panic on %s %s: %v\n%s", r.Method, r.URL.Path, recovered, debug.Stack())
				http.Error(w, "服务内部错误", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// recoverGoroutine 供后台 worker 与长连接 goroutine 使用：panic 只终止当前
// goroutine 并打印堆栈，不影响进程和其它后台任务。
func recoverGoroutine(name string) {
	if recovered := recover(); recovered != nil {
		log.Printf("background goroutine %s panic: %v\n%s", name, recovered, debug.Stack())
	}
}
