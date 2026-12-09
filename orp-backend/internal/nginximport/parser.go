package nginximport

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"
)

// 解析器只处理结构化配置文本，不执行任何 nginx 命令。语法树与 ORP 资源模型
// 的映射范围与 orp-nginx-importer 保持一致：HTTP upstream、server、简单
// location（prefix/= /~/~*）、proxy_pass/root/alias/return。

type token struct {
	text string
	line int
}

type node struct {
	name     string
	args     []token
	children []*node
	line     int
	file     string
}

// Parse 把完整配置文本解析成可映射的计划。
func Parse(src string) *Plan {
	root, unsupported := parseDump(src)
	plan := &Plan{Unsupported: unsupported}

	for _, block := range root.children {
		if block.name != "http" {
			if block.name == "stream" || block.name == "mail" {
				plan.Unsupported = append(plan.Unsupported, Unsupported{File: block.file, Line: block.line, Directive: block.name, Reason: "Stream/Mail 配置暂不支持接管"})
			}
			continue
		}
		for _, child := range block.children {
			switch child.name {
			case "upstream":
				plan.Upstreams = append(plan.Upstreams, convertUpstream(child, plan))
			case "server":
				plan.Servers = append(plan.Servers, convertServer(child, plan))
			}
		}
	}
	return plan
}

func convertUpstream(block *node, plan *Plan) Upstream {
	name := arg(block, 0)
	upstream := Upstream{Name: name, Targets: []Target{}}
	for _, child := range block.children {
		if child.name != "server" {
			plan.Unsupported = append(plan.Unsupported, unsupportedNode(child, "upstream "+name, "该指令暂不映射到上游组"))
			continue
		}
		host, port := splitAddress(arg(child, 0))
		if host == "" || port == 0 {
			plan.Unsupported = append(plan.Unsupported, Unsupported{File: child.file, Line: child.line, Directive: "server " + arg(child, 0), Reason: "无法解析上游地址"})
			continue
		}
		target := Target{Host: host, Port: port, Weight: 1}
		for i := 1; i < len(child.args); i++ {
			value := child.args[i].text
			if strings.HasPrefix(value, "weight=") {
				target.Weight = atoiDefault(strings.TrimPrefix(value, "weight="), 1)
			}
			if value == "backup" {
				target.Backup = true
			}
		}
		upstream.Targets = append(upstream.Targets, target)
	}
	return upstream
}

func convertServer(block *node, plan *Plan) Server {
	server := Server{ListenPorts: []int{}, Names: []string{}, Locations: []Location{}}
	for _, child := range block.children {
		switch child.name {
		case "listen":
			port := listenPort(arg(child, 0))
			if port == 0 {
				plan.Unsupported = append(plan.Unsupported, unsupportedNode(child, "http > server", "无法解析监听端口"))
				continue
			}
			if !containsInt(server.ListenPorts, port) {
				server.ListenPorts = append(server.ListenPorts, port)
			}
			for _, item := range child.args {
				switch item.text {
				case "ssl":
					server.TLS = true
				case "default_server", "default":
					// 默认站点标记不影响资源模型。
				}
			}
		case "server_name":
			for _, item := range child.args {
				if item.text != "_" && item.text != "" {
					server.Names = append(server.Names, item.text)
				}
			}
		case "location":
			server.Locations = append(server.Locations, convertLocation(child, plan))
		default:
			// listen/server_name/location 之外的 server 级指令不映射。
			plan.Unsupported = append(plan.Unsupported, unsupportedNode(child, "http > server", "该指令暂不映射到监听资源"))
		}
	}
	if len(server.ListenPorts) == 0 {
		server.ListenPorts = []int{80}
	}
	return server
}

func convertLocation(block *node, plan *Plan) Location {
	location := Location{Path: arg(block, 0)}
	switch {
	case strings.HasPrefix(location.Path, "="):
		location.Modifier = "="
		location.Path = strings.TrimSpace(strings.TrimPrefix(location.Path, "="))
	case strings.HasPrefix(location.Path, "^~"):
		location.Modifier = "^~"
		location.Path = strings.TrimSpace(strings.TrimPrefix(location.Path, "^~"))
	case strings.HasPrefix(location.Path, "~*"):
		location.Modifier = "~*"
		location.Path = strings.TrimSpace(strings.TrimPrefix(location.Path, "~*"))
	case strings.HasPrefix(location.Path, "~"):
		location.Modifier = "~"
		location.Path = strings.TrimSpace(strings.TrimPrefix(location.Path, "~"))
	}
	if location.Modifier != "" {
		plan.Unsupported = append(plan.Unsupported, Unsupported{File: block.file, Line: block.line, Directive: "location " + arg(block, 0), Reason: "平台只支持前缀匹配，非前缀匹配需要人工调整"})
	}
	for _, child := range block.children {
		switch child.name {
		case "proxy_pass":
			location.ProxyPass = arg(child, 0)
			if strings.Contains(location.ProxyPass, "$") || strings.HasPrefix(location.ProxyPass, "https://") {
				plan.Unsupported = append(plan.Unsupported, unsupportedNode(child, "location "+location.Path, "变量或 HTTPS 反向代理需要人工映射"))
			}
		case "root":
			location.Root = arg(child, 0)
		case "alias":
			location.Alias = arg(child, 0)
		case "return":
			location.Return = strings.Join(nodeArgs(child), " ")
		default:
			plan.Unsupported = append(plan.Unsupported, unsupportedNode(child, "location "+location.Path, "该指令暂不映射"))
		}
	}
	return location
}

func listenPort(value string) int {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "unix:") {
		return 0
	}
	if index := strings.LastIndex(value, ":"); index >= 0 {
		if strings.HasPrefix(value, "[") && !strings.Contains(value, "]:") {
			return 0
		}
		return atoiDefault(value[index+1:], 0)
	}
	return atoiDefault(value, 0)
}

func splitAddress(value string) (string, int) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", 0
	}
	if strings.HasPrefix(value, "[") {
		index := strings.LastIndex(value, "]:")
		if index < 0 {
			return "", 0
		}
		return value[1:index], atoiDefault(value[index+2:], 0)
	}
	index := strings.LastIndex(value, ":")
	if index < 0 {
		return value, 80
	}
	return value[:index], atoiDefault(value[index+1:], 0)
}

func parseDump(src string) (*node, []Unsupported) {
	root := &node{name: "root", file: "<config>"}
	stack := []*node{root}
	file := "<config>"
	line := 0
	var tokens []token
	var unsupported []Unsupported
	flush := func(open bool) {
		if len(tokens) == 0 {
			return
		}
		parent := stack[len(stack)-1]
		item := &node{name: tokens[0].text, line: tokens[0].line, file: file}
		item.args = append(item.args, tokens[1:]...)
		parent.children = append(parent.children, item)
		if open {
			stack = append(stack, item)
		}
		tokens = nil
	}
	scanner := bufio.NewScanner(strings.NewReader(src))
	scanner.Buffer(make([]byte, 4096), 4*1024*1024)
	for scanner.Scan() {
		line++
		raw := scanner.Text()
		trim := strings.TrimSpace(raw)
		if strings.HasPrefix(trim, "# configuration file ") && strings.HasSuffix(trim, ":") {
			file = strings.TrimSuffix(strings.TrimPrefix(trim, "# configuration file "), ":")
			continue
		}
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		parts, err := lexLine(raw, line)
		if err != nil {
			unsupported = append(unsupported, Unsupported{File: file, Line: line, Directive: trim, Reason: err.Error()})
			continue
		}
		for _, part := range parts {
			switch part.text {
			case "{":
				flush(true)
			case ";":
				flush(false)
			case "}":
				flush(false)
				if len(stack) > 1 {
					stack = stack[:len(stack)-1]
				}
			default:
				tokens = append(tokens, part)
			}
		}
	}
	if len(tokens) > 0 {
		flush(false)
	}
	if err := scanner.Err(); err != nil {
		unsupported = append(unsupported, Unsupported{File: file, Line: line, Reason: err.Error()})
	}
	for _, item := range stack[1:] {
		unsupported = append(unsupported, Unsupported{File: item.file, Line: item.line, Directive: item.name, Reason: "配置块未闭合"})
	}
	return root, unsupported
}

func lexLine(raw string, line int) ([]token, error) {
	var out []token
	var builder strings.Builder
	var quote rune
	escaped := false
	flush := func() {
		if builder.Len() > 0 {
			out = append(out, token{text: builder.String(), line: line})
			builder.Reset()
		}
	}
	for _, char := range raw {
		if escaped {
			builder.WriteRune(char)
			escaped = false
			continue
		}
		if char == '\\' {
			builder.WriteRune(char)
			escaped = true
			continue
		}
		if quote != 0 {
			if char == quote {
				quote = 0
				continue
			}
			builder.WriteRune(char)
			continue
		}
		switch char {
		case '\'', '"':
			quote = char
		case '#':
			flush()
			return out, nil
		case '{', '}', ';':
			flush()
			out = append(out, token{text: string(char), line: line})
		case ' ', '\t', '\r', '\n':
			flush()
		default:
			builder.WriteRune(char)
		}
	}
	if quote != 0 {
		return out, fmt.Errorf("引号未闭合")
	}
	flush()
	return out, nil
}

func arg(item *node, index int) string {
	if item == nil || index < 0 || index >= len(item.args) {
		return ""
	}
	return item.args[index].text
}

func nodeArgs(item *node) []string {
	result := make([]string, len(item.args))
	for index, value := range item.args {
		result[index] = value.text
	}
	return result
}

func unsupportedNode(item *node, context, reason string) Unsupported {
	return Unsupported{File: item.file, Line: item.line, Directive: strings.TrimSpace(item.name + " " + strings.Join(nodeArgs(item), " ")), Reason: reason + "（" + context + "）"}
}

func atoiDefault(value string, fallback int) int {
	number, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return number
}

func containsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
