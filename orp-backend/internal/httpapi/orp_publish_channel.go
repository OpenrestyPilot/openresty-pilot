package httpapi

import (
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// orpPublishChannel 汇总每个节点当前的发布通道状态，供前端做接入引导：
// agent＝由 Node Agent 心跳证明在线；demo＝本机演示容器；none＝尚未接入任何通道。
func (s *Server) orpPublishChannel(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requirePermission(w, r, "orp:read")
	if !ok {
		return
	}
	nodes, err := s.orpLoad(r.Context(), "nodes")
	if err != nil {
		orpFailure(w, 500, "读取节点失败")
		return
	}
	roles, err := s.accountRoles(r, actor)
	if err != nil {
		orpFailure(w, 500, "读取权限失败")
		return
	}
	// 快速接入命令依赖节点可访问的 Agent 地址；未配置时引导先补这一步。
	agentURL := strings.TrimSpace(s.runtimeValue("system.agent_public_url"))
	if s.runtimeSettings == nil {
		agentURL = strings.TrimSpace(os.Getenv("ORP_AGENT_PUBLIC_URL"))
	}
	agentURLReady := false
	if parsed, err := url.Parse(agentURL); err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" {
		agentURLReady = true
	}
	items := []map[string]any{}
	readyCount, agentCount, demoCount := 0, 0, 0
	for _, node := range nodes {
		nodeID, _ := resourceNumber(node["id"])
		centerID, _ := resourceNumber(node["centerId"])
		if !accountHasCenterPermission(roles, "orp:publish", strconv.FormatInt(centerID, 10)) {
			continue
		}
		channel := "none"
		var reason any
		ready := false
		if _, err := targetForNode(node); err == nil {
			channel = "demo"
			if err := demoNodeReady(r.Context(), node); err != nil {
				reason = err.Error()
			} else {
				ready = true
			}
		} else if nodeHasAgent(node) {
			channel = "agent"
			if err := s.agentNodeReady(r.Context(), node); err != nil {
				reason = err.Error()
			} else {
				ready = true
			}
		} else {
			reason = "该节点尚未接入 Node Agent，也还没有本机演示容器"
		}
		if ready {
			readyCount++
		}
		switch channel {
		case "agent":
			agentCount++
		case "demo":
			demoCount++
		}
		items = append(items, map[string]any{
			"id":                 nodeID,
			"name":               node["name"],
			"host":               node["host"],
			"status":             node["status"],
			"centerId":           centerID,
			"centerName":         s.publishCenterName(r.Context(), centerID),
			"channel":            channel,
			"ready":              ready,
			"reason":             reason,
			"bootstrapAvailable": nodeID > 0,
		})
	}
	orpReply(w, 200, map[string]any{
		"agentPublicUrl":           agentURL,
		"agentPublicUrlConfigured": agentURLReady,
		"activeBatchId":            nil,
		"nodes":                    items,
		"totals": map[string]any{
			"agentCount":   agentCount,
			"demoCount":    demoCount,
			"nodeTotal":    len(items),
			"readyCount":   readyCount,
			"unreadyCount": len(items) - readyCount,
		},
	})
}
