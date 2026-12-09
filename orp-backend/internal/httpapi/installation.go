package httpapi

import (
	"net/http"
	"os"
	"strings"
)

// 安装时选择的部署模式。控制面据此暴露安装信息，前端按模式裁剪菜单与入口：
// 单机版没有多中心概念，不展示「中心管理」等只在集群/多中心有意义的入口。
//
// 未设置 ORP_DEPLOY_MODE 时按集群版处理，保证历史部署（升级前安装）行为不变。
const (
	DeployModeStandalone  = "standalone"
	DeployModeCluster     = "cluster"
	DeployModeMultiCenter = "multi-center"
)

func deployMode() string {
	switch mode := strings.TrimSpace(os.Getenv("ORP_DEPLOY_MODE")); mode {
	case DeployModeStandalone, DeployModeCluster, DeployModeMultiCenter:
		return mode
	default:
		return DeployModeCluster
	}
}

// installationInfo 暴露当前实例的部署模式，供前端生成菜单前读取。
// 必须沿用 {code,data,message} 契约：前端 requestClient 的 defaultResponseInterceptor
// 只认 successCode=0 + data 字段，裸对象会被判为异常并落到前端兜底逻辑。
func installationInfo(writer http.ResponseWriter, _ *http.Request) {
	orpReply(writer, http.StatusOK, map[string]string{"mode": deployMode()})
}