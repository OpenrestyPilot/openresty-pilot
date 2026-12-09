package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"net.daoke/orp-backend/internal/config"
	"net.daoke/orp-backend/internal/store"
)

// 本文件实现「ORP 与 OpenResty 分离」后的接入引导：
//
//   - ORP 控制面自身不依赖同机 OpenResty，可以单独启动；
//   - OpenResty 通过节点 Agent 主动心跳接入，不需要和控制面同机；
//   - 首次启动（库中还没有节点）时打印接入向导，`orp onboard` 可随时重新运行，
//     并逐项做连通性自检，输出「通过/未通过 + 受阻环节」而不是只有文字说明。

const (
	agentDefaultProbePort = 18080
	checkTimeout          = 3 * time.Second
)

type onboardingCheck struct {
	name string
	run  func(ctx context.Context) (bool, string)
}

func printFirstRunGuide(database *sql.DB, cfg config.Config) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var nodes int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM nginx_node").Scan(&nodes); err != nil {
		// 读不到节点数不影响启动，只是不打印向导。
		return
	}
	if nodes > 0 {
		return
	}
	printGuideHeader()
	printGuideSteps(cfg, defaultAgentURL(cfg))
	fmt.Printf("\n提示：随时执行 `orp onboard` 重新查看本向导，或 `orp onboard --node-host <OpenResty 主机>` 做连通性自检。\n\n")
}

// runOnboard 处理 `orp onboard`：打印接入向导并执行连通性自检。
// 支持参数：--node-host（目标 OpenResty 主机）、--probe-port（探针端口，默认 18080）、
// --agent-url（对外暴露的 Agent 接入地址）、--guide-only（只打印向导，不做自检）。
func runOnboard(database *sql.DB, cfg config.Config, args []string) error {
	nodeHost := ""
	probePort := agentDefaultProbePort
	agentURL := ""
	guideOnly := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--guide-only":
			guideOnly = true
		case args[i] == "--node-host" && i+1 < len(args):
			i++
			nodeHost = strings.TrimSpace(args[i])
		case strings.HasPrefix(args[i], "--node-host="):
			nodeHost = strings.TrimSpace(strings.TrimPrefix(args[i], "--node-host="))
		case args[i] == "--probe-port" && i+1 < len(args):
			i++
			port, err := strconv.Atoi(args[i])
			if err != nil || port < 1 || port > 65535 {
				return fmt.Errorf("--probe-port 必须是 1-65535 之间的端口")
			}
			probePort = port
		case strings.HasPrefix(args[i], "--agent-url="):
			agentURL = strings.TrimSpace(strings.TrimPrefix(args[i], "--agent-url="))
		case args[i] == "--agent-url" && i+1 < len(args):
			i++
			agentURL = strings.TrimSpace(args[i])
		case args[i] == "-h" || args[i] == "--help":
			fmt.Print(onboardUsage)
			return nil
		default:
			return fmt.Errorf("未知参数 %q，可用 `orp onboard --help` 查看用法", args[i])
		}
	}
	if agentURL == "" {
		agentURL = defaultAgentURL(cfg)
	}

	printGuideHeader()
	printGuideSteps(cfg, agentURL)
	if guideOnly {
		return nil
	}

	checks := buildOnboardingChecks(database, cfg, agentURL, nodeHost, probePort)
	fmt.Printf("\n== 连通性自检 ==\n")
	failed := 0
	for _, check := range checks {
		ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
		ok, detail := check.run(ctx)
		cancel()
		mark := "✓"
		if !ok {
			mark = "✗"
			failed++
		}
		fmt.Printf("  [%s] %-28s %s\n", mark, check.name, detail)
	}
	if failed == 0 {
		fmt.Printf("\n结论：全部通过。打开控制台「节点实例」页面，应能看到该节点的在线上报。\n")
		return nil
	}
	fmt.Printf("\n结论：%d 项未通过，按上面「未通过」项给出的下一步处理即可；向导与自检不影响控制面继续运行。\n", failed)
	return nil
}

const onboardUsage = `ORP 接入向导

用法：orp onboard [选项]

选项：
  --guide-only            只打印接入步骤，不做连通性自检
  --node-host <主机>      目标 OpenResty 主机地址，用于检查探针端口是否可达
  --probe-port <端口>     OpenResty 探针端口，默认 18080
  --agent-url <URL>       Agent 对外接入地址，默认取 ORP_AGENT_PUBLIC_URL
  -h, --help              查看本帮助
`

func printGuideHeader() {
	fmt.Printf("\n== ORP 接入向导 ==\n")
	fmt.Printf("ORP 控制面不依赖同机 OpenResty：控制面只监听自己的 HTTP 与 Agent 端口，\n")
	fmt.Printf("OpenResty 通过节点 Agent 主动心跳接入，可以部署在任意主机。\n")
}

func printGuideSteps(cfg config.Config, agentURL string) {
	fmt.Printf("\n第 1 步  确认控制面已可用\n")
	fmt.Printf("  浏览器打开控制台（默认 %s），用管理员账号登录。\n", consoleURL(cfg))
	fmt.Printf("\n第 2 步  打开 Agent 接入通道\n")
	if strings.TrimSpace(cfg.AgentHTTPSAddress) == "" {
		fmt.Printf("  当前未配置 Agent HTTPS listener，节点无法接入。在控制面「系统配置」或环境变量中补齐：\n")
		fmt.Printf("    ORP_AGENT_HTTPS_ADDR=:18443\n")
		fmt.Printf("    ORP_AGENT_TLS_CERT_FILE=/etc/orp/tls/server.crt\n")
		fmt.Printf("    ORP_AGENT_TLS_KEY_FILE=/etc/orp/tls/server.key\n")
		fmt.Printf("    ORP_AGENT_CLIENT_CA_FILE=/etc/orp/tls/client-ca.crt\n")
		fmt.Printf("    ORP_AGENT_PUBLIC_URL=%s\n", agentURL)
	} else {
		fmt.Printf("  已监听 %s，对外接入地址：%s\n", cfg.AgentHTTPSAddress, agentURL)
	}
	fmt.Printf("\n第 3 步  在控制台登记节点并签发 Token\n")
	fmt.Printf("  「节点实例」→ 新建节点 → 点「快速接入」→ 选择二进制或 Docker，复制生成的安装命令。\n")
	fmt.Printf("  Token 只在签发时显示一次；重新签发会立即吊销旧 Token。\n")
	fmt.Printf("\n第 4 步  在 OpenResty 主机上执行安装命令\n")
	fmt.Printf("  需要 root/sudo、systemd、tar 与 curl 或 wget；默认 OpenResty 路径：\n")
	fmt.Printf("    /usr/local/openresty/nginx/sbin/nginx\n")
	fmt.Printf("    /usr/local/openresty/nginx/conf/nginx.conf\n")
	fmt.Printf("  发布目录与探针端口由 Agent 配置决定（默认发布到 /etc/openresty/generated，探针 %d）。\n", agentDefaultProbePort)
	fmt.Printf("\n第 5 步  回到控制台确认节点在线，再创建或导入配置并发布。\n")
}

func buildOnboardingChecks(database *sql.DB, cfg config.Config, agentURL, nodeHost string, probePort int) []onboardingCheck {
	checks := []onboardingCheck{
		{"数据库连接", func(ctx context.Context) (bool, string) {
			if err := database.PingContext(ctx); err != nil {
				return false, fmt.Sprintf("连接失败：%v（检查 ORP_DB_URL 与网络）", err)
			}
			var latest string
			_ = database.QueryRowContext(ctx, "SELECT version FROM openresty_schema_migration ORDER BY installed_at DESC LIMIT 1").Scan(&latest)
			if latest == "" {
				return true, "连接正常（迁移记录为空，首次启动会自动建表）"
			}
			return true, fmt.Sprintf("连接正常，最新迁移 V%s", latest)
		}},
		{"控制面 HTTP", func(ctx context.Context) (bool, string) {
			url := "http://" + loopbackHostPort(cfg.HTTPAddress) + "/healthz"
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return false, fmt.Sprintf("请求构造失败：%v", err)
			}
			client := &http.Client{Timeout: checkTimeout}
			response, err := client.Do(request)
			if err != nil {
				return false, fmt.Sprintf("访问 %s 失败：%v（确认服务已启动、监听地址正确）", url, err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK {
				return false, fmt.Sprintf("%s 返回 HTTP %d", url, response.StatusCode)
			}
			return true, fmt.Sprintf("%s 返回 200", url)
		}},
		{"Agent 接入通道", func(ctx context.Context) (bool, string) {
			if strings.TrimSpace(cfg.AgentHTTPSAddress) == "" {
				return false, "未配置 ORP_AGENT_HTTPS_ADDR（第 2 步），节点无法接入"
			}
			address := loopbackHostPort(cfg.AgentHTTPSAddress)
			dialer := &net.Dialer{Timeout: checkTimeout}
			conn, err := tls.DialWithDialer(dialer, "tcp", address, &tls.Config{
				// 仅确认端口可握手：该 listener 用于 Agent 主动接入，证书校验在 Agent 侧完成。
				InsecureSkipVerify: true, //nolint:gosec // 自检只验证可达性，不做信任判断
				MinVersion:         tls.VersionTLS12,
			})
			if err != nil {
				return false, fmt.Sprintf("连接 %s 失败：%v（确认 listener 与证书文件有效）", address, err)
			}
			_ = conn.Close()
			return true, fmt.Sprintf("%s TLS 握手成功，对外入口 %s", address, agentURL)
		}},
	}
	if strings.TrimSpace(nodeHost) != "" {
		host := strings.TrimSpace(nodeHost)
		address := net.JoinHostPort(host, strconv.Itoa(probePort))
		checks = append(checks, onboardingCheck{"节点探针端口", func(ctx context.Context) (bool, string) {
			dialer := &net.Dialer{Timeout: checkTimeout}
			conn, err := dialer.DialContext(ctx, "tcp", address)
			if err != nil {
				return false, fmt.Sprintf("连接 %s 失败：%v（确认 Agent 已安装、OpenResty 已启动且探针端口放行）", address, err)
			}
			_ = conn.Close()
			return true, fmt.Sprintf("%s 可达", address)
		}})
	}
	return checks
}

// runOnboardCommand 是 `orp onboard` 的入口：加载配置、连数据库后交给 runOnboard。
func runOnboardCommand(args []string) error {
	configuration, err := config.Load()
	if err != nil {
		return err
	}
	database, err := store.Open(configuration.MySQLDSN)
	if err != nil {
		return err
	}
	defer database.Close()
	return runOnboard(database, configuration, args)
}

// defaultAgentURL 返回对外 Agent 接入地址：优先显式参数，其次 ORP_AGENT_PUBLIC_URL，
// 最后回退到本机 HTTP 端口，便于本地自测。
func defaultAgentURL(cfg config.Config) string {
	if value := strings.TrimSpace(os.Getenv("ORP_AGENT_PUBLIC_URL")); value != "" {
		return value
	}
	if address := strings.TrimSpace(cfg.AgentHTTPSAddress); address != "" {
		return "https://" + loopbackHostPort(address)
	}
	return "https://" + loopbackHostPort(cfg.HTTPAddress)
}

func consoleURL(cfg config.Config) string {
	return "http://" + loopbackHostPort(cfg.HTTPAddress)
}

// loopbackHostPort 把 ":8081" 这类监听地址规范成 "127.0.0.1:8081"，
// 便于自检直接回环访问。
func loopbackHostPort(address string) string {
	address = strings.TrimSpace(address)
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
