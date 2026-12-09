package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"net.daoke/orp-backend/internal/nginximport"
)

// 本文件提供「本机 nginx 实例扫描与接管」接口：
//   - GET  /api/orp/nginx-instances          列出本机全部 nginx master 进程
//   - POST /api/orp/nginx-instances/takeover 把勾选实例的配置导入为平台资源并登记节点
//
// 接管只写资源，不改目标实例的运行配置：运行配置的切换仍走候选校验与发布。

type nginxInstanceView struct {
	nginximport.Instance
	TakenOver bool  `json:"takenOver"`
	NodeID    int64 `json:"nodeId,omitempty"`
}

type nginxTakeoverRequest struct {
	PIDs     []int  `json:"pids"`
	CenterID int64  `json:"centerId"`
	Prefix   string `json:"namePrefix"`
}

type nginxTakeoverResult struct {
	PID       int      `json:"pid"`
	Name      string   `json:"name"`
	Listeners int      `json:"listeners"`
	Upstreams int      `json:"upstreams"`
	NodeID    int64    `json:"nodeId,omitempty"`
	Skipped   []string `json:"skipped,omitempty"`
}

func (s *Server) nginxInstancesList(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePermission(w, r, "orp:config:write"); !ok {
		return
	}
	instances, err := nginximport.Discover()
	if err != nil {
		orpFailure(w, 500, "扫描本机 nginx 进程失败："+err.Error())
		return
	}
	nodes, err := s.orpLoad(r.Context(), "nodes")
	if err != nil {
		orpFailure(w, 500, "读取节点失败")
		return
	}
	byKey := map[string]int64{}
	for _, node := range nodes {
		key := strings.TrimSpace(toString(node["sourceKey"]))
		if key == "" {
			continue
		}
		byKey[key] = int64Number(node["id"])
	}
	items := make([]nginxInstanceView, 0, len(instances))
	for _, instance := range instances {
		view := nginxInstanceView{Instance: instance}
		if nodeID, ok := byKey[instance.Key]; ok {
			view.TakenOver = true
			view.NodeID = nodeID
		}
		items = append(items, view)
	}
	orpReply(w, 200, map[string]any{"items": items, "scannedAt": time.Now().Format("2006-01-02 15:04:05")})
}

func (s *Server) nginxTakeover(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.requirePermission(w, r, "orp:config:write")
	if !ok {
		return
	}
	body, ok := orpBody(w, r)
	if !ok {
		return
	}
	var request nginxTakeoverRequest
	raw, err := json.Marshal(body)
	if err != nil {
		orpFailure(w, 400, "请求内容无效")
		return
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		orpFailure(w, 400, "请求内容无效")
		return
	}
	if len(request.PIDs) == 0 || len(request.PIDs) > 64 {
		orpFailure(w, 400, "请选择 1 到 64 个实例")
		return
	}
	if request.CenterID < 1 {
		orpFailure(w, 400, "请选择接入的中心")
		return
	}
	roles, err := s.accountRoles(r, actor)
	if err != nil {
		orpFailure(w, 500, "读取权限失败")
		return
	}
	if !accountHasCenterPermission(roles, "orp:config:write", strconv.FormatInt(request.CenterID, 10)) {
		orpFailure(w, 403, "无权在该中心接管实例")
		return
	}
	centers, err := s.orpLoad(r.Context(), "centers")
	if err != nil {
		orpFailure(w, 500, "读取中心失败")
		return
	}
	centerName := ""
	for _, center := range centers {
		if int64Number(center["id"]) == request.CenterID {
			centerName = toString(center["name"])
			break
		}
	}
	if centerName == "" {
		orpFailure(w, 400, "所选中心不存在")
		return
	}

	ctx := r.Context()
	host := localIPv4Address()
	results := make([]nginxTakeoverResult, 0, len(request.PIDs))
	createdListeners, createdUpstreams, createdNodes := 0, 0, 0
	for _, pid := range request.PIDs {
		instance, err := nginximport.Load(pid)
		result := nginxTakeoverResult{PID: pid, Name: instance.Name}
		if err != nil {
			result.Skipped = append(result.Skipped, err.Error())
			results = append(results, result)
			continue
		}
		if instance.Plan == nil {
			result.Skipped = append(result.Skipped, "实例配置未能解析")
			results = append(results, result)
			continue
		}
		// 已接管过：直接返回既有节点，不重复建资源。
		existingNode, err := s.findNodeBySourceKey(ctx, instance.Key)
		if err != nil {
			orpFailure(w, 500, "读取节点失败")
			return
		}
		if existingNode > 0 {
			result.NodeID = existingNode
			result.Skipped = append(result.Skipped, "该实例已接管")
			results = append(results, result)
			continue
		}

		upstreamNames := map[string]string{}
		for _, upstream := range instance.Plan.Upstreams {
			if upstream.Name == "" || len(upstream.Targets) == 0 {
				continue
			}
			name := uniqueResourceName(ctx, s, "upstream-groups", upstream.Name, instance.Key)
			document := map[string]any{
				"name":        name,
				"tags":        []any{},
				"centerId":    request.CenterID,
				"lbPolicy":    "round_robin",
				"description": "由本机实例 " + instance.Name + " 接管导入",
				"nodes":       upstreamTargets(upstream),
				"healthCheck": map[string]any{"path": "/", "type": "none", "intervalSec": 10, "expectedStatus": []any{}},
			}
			if err := s.insertResource(ctx, "upstream-groups", document); err != nil {
				result.Skipped = append(result.Skipped, "上游组 "+upstream.Name+": "+err.Error())
				continue
			}
			upstreamNames[upstream.Name] = name
			result.Upstreams++
			createdUpstreams++
		}

		usedPorts := map[int]bool{}
		for index, server := range instance.Plan.Servers {
			if server.TLS {
				result.Skipped = append(result.Skipped, fmt.Sprintf("server #%d 使用 TLS，需人工映射证书后再接管", index+1))
				continue
			}
			if len(server.ListenPorts) == 0 {
				continue
			}
			port := server.ListenPorts[0]
			if usedPorts[port] {
				result.Skipped = append(result.Skipped, fmt.Sprintf("端口 %d 已有同名端口接管，同端口其余 server 需人工合并 server_name 后再导入", port))
				continue
			}
			routes := []any{}
			routeID := 0
			for _, location := range server.Locations {
				routeID++
				route, skip := importRoute(location, routeID, upstreamNames)
				if skip != "" {
					result.Skipped = append(result.Skipped, fmt.Sprintf("location %s: %s", location.Path, skip))
					continue
				}
				if route != nil {
					routes = append(routes, route)
				}
			}
			if len(routes) == 0 {
				result.Skipped = append(result.Skipped, fmt.Sprintf("端口 %d 没有可映射的路由", port))
				continue
			}
			domain := ""
			if len(server.Names) > 0 {
				domain = server.Names[0]
			}
			baseName := fmt.Sprintf("%s-%d", instanceShortName(instance), port)
			name := uniqueResourceName(ctx, s, "http-listeners", baseName, instance.Key)
			document := map[string]any{
				"name":            name,
				"port":            port,
				"domain":          domain,
				"mode":            "protect",
				"mountPrefix":     "/",
				"routes":          routes,
				"centerId":        request.CenterID,
				"tlsEnabled":      false,
				"tlsCertId":       nil,
				"errorPages":      map[string]any{},
				"strictInventory": false,
			}
			if err := s.insertResource(ctx, "http-listeners", document); err != nil {
				result.Skipped = append(result.Skipped, fmt.Sprintf("端口 %d: %s", port, err.Error()))
				continue
			}
			result.Listeners++
			createdListeners++
			usedPorts[port] = true
		}

		nodeID, err := s.insertTakenOverNode(ctx, instance, request.CenterID, host)
		if err != nil {
			result.Skipped = append(result.Skipped, "登记节点: "+err.Error())
		} else {
			result.NodeID = nodeID
			createdNodes++
		}
		results = append(results, result)
	}

	if encoded, err := json.Marshal(map[string]any{"pids": request.PIDs, "centerId": request.CenterID, "listeners": createdListeners, "upstreams": createdUpstreams, "nodes": createdNodes}); err == nil {
		if tx, err := s.db.BeginTx(ctx, nil); err == nil {
			_ = orpAudit(ctx, tx, actor, "takeover", "nginx-instance", 0, nil, encoded, orpClientIP(r))
			_ = tx.Commit()
		}
	}
	orpReply(w, 200, map[string]any{
		"items":  results,
		"totals": map[string]any{"listeners": createdListeners, "upstreams": createdUpstreams, "nodes": createdNodes, "centerId": request.CenterID, "centerName": centerName},
	})
}

func upstreamTargets(upstream nginximport.Upstream) []any {
	nodes := make([]any, 0, len(upstream.Targets))
	for _, target := range upstream.Targets {
		weight := target.Weight
		if weight < 1 {
			weight = 1
		}
		nodes = append(nodes, map[string]any{
			"host": target.Host, "port": target.Port, "weight": weight, "backup": target.Backup,
			"maxFails": 3, "slowStartSec": 0, "failTimeoutSec": 10,
		})
	}
	return nodes
}

func importRoute(location nginximport.Location, id int, upstreamNames map[string]string) (map[string]any, string) {
	path := strings.TrimSpace(location.Path)
	if path == "" {
		path = "/"
	}
	switch {
	case location.ProxyPass != "":
		if strings.Contains(location.ProxyPass, "$") {
			return nil, "包含变量的 proxy_pass 需要人工映射"
		}
		target := strings.TrimSpace(location.ProxyPass)
		if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
			return nil, "不支持的 proxy_pass 目标"
		}
		if strings.HasPrefix(target, "https://") {
			return nil, "HTTPS 反向代理需要人工映射"
		}
		if name, ok := upstreamIdentifier(target); ok {
			if mapped, exists := upstreamNames[name]; exists {
				target = "http://" + mapped
			}
		}
		return map[string]any{"id": id, "path": path, "type": "proxy", "upstream": target, "matchType": "prefix"}, ""
	case location.Root != "" || location.Alias != "":
		mode := "root"
		rootPath := location.Root
		if location.Alias != "" {
			mode = "alias"
			rootPath = location.Alias
		}
		return map[string]any{"id": id, "path": path, "type": "static", "rootPath": rootPath, "staticMode": mode, "matchType": "prefix"}, ""
	case location.Return != "":
		fields := strings.Fields(location.Return)
		if len(fields) == 0 {
			return nil, "return 指令为空"
		}
		code, err := strconv.Atoi(fields[0])
		if err != nil || code < 100 || code > 599 {
			return nil, "return 状态码无法映射"
		}
		body := strings.Join(fields[1:], " ")
		return map[string]any{"id": id, "path": path, "type": "direct", "returnCode": code, "returnBody": body, "matchType": "prefix"}, ""
	default:
		return nil, "没有可映射的 proxy_pass/root/alias/return"
	}
}

func upstreamIdentifier(target string) (string, bool) {
	rest := strings.TrimPrefix(strings.TrimPrefix(target, "http://"), "https://")
	if strings.ContainsAny(rest, "/?") {
		rest = strings.SplitN(rest, "/", 2)[0]
	}
	if strings.Contains(rest, ":") {
		return "", false
	}
	if rest == "" {
		return "", false
	}
	return rest, true
}

func (s *Server) findNodeBySourceKey(ctx context.Context, key string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT id FROM orp_resource WHERE kind='nodes' AND JSON_UNQUOTE(JSON_EXTRACT(document,'$.sourceKey'))=?", key).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	return id, nil
}

func (s *Server) insertResource(ctx context.Context, kind string, document map[string]any) error {
	encoded, err := json.Marshal(document)
	if err != nil {
		return errors.New("资源内容无法序列化")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO orp_resource(kind, document) VALUES(?, ?)", kind, encoded)
	if err != nil {
		return errors.New("写入资源失败")
	}
	return nil
}

func (s *Server) insertTakenOverNode(ctx context.Context, instance nginximport.Instance, centerID int64, host string) (int64, error) {
	port := 80
	if len(instance.ListenPorts) > 0 {
		port = instance.ListenPorts[0]
	}
	name := uniqueNodeName(ctx, s, instanceShortName(instance))
	document := map[string]any{
		"name":            name,
		"host":            host,
		"servicePort":     port,
		"status":          "running",
		"weight":          1,
		"centerId":        centerID,
		"controlEndpoint": fmt.Sprintf("http://%s:%d", host, port),
		"osInfo":          "",
		"agentId":         "",
		"activeVersion":   "",
		"managedBy":       "nginx-takeover",
		"sourceKey":       instance.Key,
		"sourceInstance": map[string]any{
			"pid": instance.PID, "binary": instance.Binary, "conf": instance.Conf, "container": instance.Container,
		},
		"directives": []any{},
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return 0, errors.New("节点内容无法序列化")
	}
	result, err := s.db.ExecContext(ctx, "INSERT INTO orp_resource(kind, document) VALUES('nodes', ?)", encoded)
	if err != nil {
		return 0, errors.New("写入节点失败")
	}
	return result.LastInsertId()
}

func uniqueNodeName(ctx context.Context, s *Server, base string) string {
	nodes, err := s.orpLoad(ctx, "nodes")
	if err != nil {
		return base
	}
	used := map[string]bool{}
	for _, node := range nodes {
		used[toString(node["name"])] = true
	}
	if !used[base] {
		return base
	}
	for index := 2; index < 100; index++ {
		candidate := fmt.Sprintf("%s #%d", base, index)
		if !used[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("%s #%d", base, len(used)+1)
}

func uniqueResourceName(ctx context.Context, s *Server, kind, base, key string) string {
	items, err := s.orpLoad(ctx, kind)
	if err != nil {
		return base
	}
	used := map[string]bool{}
	for _, item := range items {
		used[toString(item["name"])] = true
	}
	if !used[base] {
		return base
	}
	suffix := key
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	candidate := base + "-" + suffix
	if !used[candidate] {
		return candidate
	}
	for index := 2; index < 100; index++ {
		candidate = fmt.Sprintf("%s-%s-%d", base, suffix, index)
		if !used[candidate] {
			return candidate
		}
	}
	return candidate
}

func int64Number(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case float64:
		return int64(typed)
	case json.Number:
		number, _ := typed.Int64()
		return number
	case string:
		number, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return number
	}
	return 0
}

// instanceShortName 返回不含端口信息的实例短名，用于资源与节点命名。
func instanceShortName(instance nginximport.Instance) string { return instance.Name }

func localIPv4Address() string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok || network.IP.IsLoopback() {
			continue
		}
		if ipv4 := network.IP.To4(); ipv4 != nil {
			return ipv4.String()
		}
	}
	return "127.0.0.1"
}
