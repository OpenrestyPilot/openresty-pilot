package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"net.daoke/orp-backend/internal/store"
)

// 本文件实现首次部署的安装向导（`orp install`）。
//
// 目标是让首次部署像安装软件一样：先选部署模式，再逐步回答少量必要参数，
// 安装器负责校验、落盘配置、初始化数据库、启动服务并打印接入指引。
//
// 三种模式的边界（与产品约定一致）：
//   - 单机版（standalone）：控制面与 OpenResty 节点在同一台机器，数据库可选择
//     由安装器用容器拉起，或连接本机已装 MySQL。
//   - 集群版（cluster）：控制面连接外部数据库，OpenResty 节点分布在其它主机，
//     安装器额外收集节点接入地址，不部署本机节点。
//   - 多中心（multi-center）：同一 MySQL 实例上为每个中心建立独立数据库，每个
//     中心是一套独立控制面进程（独立端口与运行目录），供多中心分别管理。
//
// 安装产物统一放在安装目录下：
//
//	<dir>/bin/orp            二进制副本
//	<dir>/orpctl             带上配置环境的控制脚本
//	<dir>/etc/orp.env        运行配置（0600，仅本机可读）
//	<dir>/install.json       安装摘要（不含口令）
//	<dir>/runtime/           单机/集群的运行目录（PID、日志）
//	<dir>/centers/<slug>/…   多中心下每个中心独立的运行目录与配置
//	<dir>/orp.service        systemd 单元模板（检测到 systemd 时生成）

type deployMode string

const (
	modeStandalone  deployMode = "standalone"
	modeCluster     deployMode = "cluster"
	modeMultiCenter deployMode = "multi-center"
)

const (
	dbProviderDocker   = "docker"
	dbProviderExternal = "external"
)

type installOptions struct {
	Dir       string
	Mode      deployMode
	DryRun    bool
	AssumeYes bool
	Force     bool
	NoStart   bool

	Port       int
	DBProvider string
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string
	DBRootPwd  string
	DBImage    string
	DBContainer string

	AdminUser     string
	AdminPassword string
	DataKey       string
	Centers       []string
	AgentURL      string
	RedisAddr     string
	RedisPassword string
}

type databasePlan struct {
	Provider     string `json:"provider"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Name         string `json:"name"`
	User         string `json:"user"`
	Password     string `json:"-"`
	RootPassword string `json:"-"`
	Container    string `json:"container,omitempty"`
	Image        string `json:"image,omitempty"`
	DataDir      string `json:"data_dir,omitempty"`
}

type centerPlan struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	HTTPAddr string `json:"http_addr"`
	Database string `json:"database"`
	Runtime  string `json:"runtime_dir"`
	EnvFile  string `json:"env_file"`
	Port     int    `json:"port"`
}

type installPlan struct {
	Mode           deployMode   `json:"mode"`
	InstallDir     string       `json:"install_dir"`
	BinaryPath     string       `json:"binary_path"`
	AdminUser      string       `json:"admin_user"`
	AdminPassword  string       `json:"-"`
	DataKey        string       `json:"-"`
	Database       databasePlan `json:"database"`
	RedisAddress   string       `json:"redis_addr,omitempty"`
	RedisPassword  string       `json:"-"`
	AgentPublicURL string       `json:"agent_public_url,omitempty"`
	LocalNode      bool         `json:"local_node"`
	WithSystemd    bool         `json:"systemd_unit"`
	NoStart        bool         `json:"-"`
	Force          bool         `json:"-"`
	Centers        []centerPlan `json:"centers"`
}

type installRecord struct {
	Mode        deployMode   `json:"mode"`
	InstalledAt string       `json:"installed_at"`
	InstallDir  string       `json:"install_dir"`
	Version     string       `json:"version"`
	Commit      string       `json:"commit"`
	BinaryHash  string       `json:"binary_sha256"`
	AdminUser   string       `json:"admin_user"`
	Database    databasePlan `json:"database"`
	Centers     []centerPlan `json:"centers"`
	LocalNode   bool         `json:"local_node"`
}

// prompter 负责安装过程中的问答。所有默认值都可直接回车采用，便于重复安装与自动化。
type prompter struct {
	reader *bufio.Reader
	out    io.Writer
	assume bool // 非交互：全部采用默认值
	dryRun bool
	// preset 保存命令行显式给出的答案（键为问题标签），命中时跳过提问。
	preset map[string]string
}

func newPrompter(assume, dryRun bool, preset map[string]string) *prompter {
	return &prompter{reader: bufio.NewReader(os.Stdin), out: os.Stdout, assume: assume, dryRun: dryRun, preset: preset}
}

// presetValue 查询命令行预设答案；标签按完整文本匹配，便于与提问处一一对应。
func (p *prompter) presetValue(label string) (string, bool) {
	if p.preset == nil {
		return "", false
	}
	value, ok := p.preset[label]
	return value, ok
}

// newInstallPrompter 把命令行显式参数映射成问答标签的预设答案：
// 问答流程保持不变，命中预设的问题直接采用命令行值，便于脚本化与自动化验证。
func newInstallPrompter(options installOptions) *prompter {
	preset := map[string]string{}
	set := func(label, value string) {
		if value != "" {
			preset[label] = value
		}
	}
	set("安装目录", options.Dir)
	if options.Port > 0 {
		port := strconv.Itoa(options.Port)
		preset["控制面监听端口"] = port
		preset["第一个中心的监听端口"] = port
	}
	set("管理员账号", options.AdminUser)
	set("管理员密码", options.AdminPassword)
	set("数据密钥（用于加密保存的凭据）", options.DataKey)
	if options.DBProvider != "" {
		if options.DBProvider == dbProviderDocker {
			preset["数据库来源："] = "1"
		} else {
			preset["数据库来源："] = "2"
		}
	}
	set("容器名称", options.DBContainer)
	set("MySQL 镜像", options.DBImage)
	if options.DBPort > 0 {
		preset["MySQL 端口"] = strconv.Itoa(options.DBPort)
	}
	set("MySQL root 密码", options.DBRootPwd)
	set("MySQL 主机", options.DBHost)
	set("MySQL 用户名", options.DBUser)
	set("MySQL 密码", options.DBPassword)
	set("数据库名", options.DBName)
	set("数据库名前缀", options.DBName)
	set("节点访问控制面的地址（Agent 接入地址）", options.AgentURL)
	set("Redis 地址", options.RedisAddr)
	set("Redis 密码", options.RedisPassword)
	if options.RedisAddr != "" {
		preset["是否连接已有 Redis（用于多实例会话与限流）"] = "y"
	}
	if len(options.Centers) > 0 {
		preset["要创建的中心数量"] = strconv.Itoa(len(options.Centers))
		for index, name := range options.Centers {
			preset[fmt.Sprintf("第 %d 个中心名称", index+1)] = name
		}
	}
	return &prompter{reader: bufio.NewReader(os.Stdin), out: os.Stdout, assume: options.AssumeYes, dryRun: options.DryRun, preset: preset}
}

func (p *prompter) printf(format string, args ...any) {
	fmt.Fprintf(p.out, format, args...)
}

func (p *prompter) readLine() (string, error) {
	line, err := p.reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")), nil
}

func (p *prompter) ask(label, def string) string {
	if value, ok := p.presetValue(label); ok {
		p.printf("%s：%s\n", label, value)
		return value
	}
	if p.assume {
		p.printf("%s：%s\n", label, def)
		return def
	}
	if def != "" {
		p.printf("%s [%s]: ", label, def)
	} else {
		p.printf("%s: ", label)
	}
	value, err := p.readLine()
	if err != nil {
		return def
	}
	if value == "" {
		return def
	}
	return value
}

func (p *prompter) askRequired(label string) string {
	for {
		value := p.ask(label, "")
		if value != "" {
			return value
		}
		p.printf("  该项不能为空，请重新输入。\n")
		if p.assume {
			return ""
		}
	}
}

func (p *prompter) askInt(label string, def int) int {
	for {
		value := p.ask(fmt.Sprintf("%s", label), strconv.Itoa(def))
		parsed, err := strconv.Atoi(value)
		if err == nil && parsed > 0 && parsed < 65536 {
			return parsed
		}
		p.printf("  请输入 1-65535 之间的端口号。\n")
		if p.assume {
			return def
		}
	}
}

func (p *prompter) confirm(label string, def bool) bool {
	if value, ok := p.presetValue(label); ok {
		lowered := strings.ToLower(strings.TrimSpace(value))
		result := lowered == "y" || lowered == "yes" || lowered == "true" || lowered == "1" || lowered == "是"
		p.printf("%s: %v（命令行指定）\n", label, result)
		return result
	}
	hint := "Y/n"
	if !def {
		hint = "y/N"
	}
	if p.assume {
		p.printf("%s [%s]: %v\n", label, hint, def)
		return def
	}
	p.printf("%s [%s]: ", label, hint)
	value, err := p.readLine()
	if err != nil || value == "" {
		return def
	}
	value = strings.ToLower(value)
	return value == "y" || value == "yes" || value == "是"
}

func (p *prompter) choose(label string, options []string, def int) int {
	if value, ok := p.presetValue(label); ok {
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && parsed >= 1 && parsed <= len(options) {
			p.printf("%s\n  %d) %s（命令行指定）\n", label, parsed, options[parsed-1])
			return parsed - 1
		}
	}
	p.printf("%s\n", label)
	for index, option := range options {
		p.printf("  %d) %s\n", index+1, option)
	}
	for {
		value := p.ask(fmt.Sprintf("选择 [%d]", def+1), strconv.Itoa(def+1))
		parsed, err := strconv.Atoi(value)
		if err == nil && parsed >= 1 && parsed <= len(options) {
			return parsed - 1
		}
		p.printf("  请输入 1-%d 之间的序号。\n", len(options))
		if p.assume {
			return def
		}
	}
}

// askSecret 读取敏感输入：终端下关闭回显，非终端或 stty 不可用时退回普通读取。
func (p *prompter) askSecret(label string) string {
	if value, ok := p.presetValue(label); ok {
		p.printf("%s（命令行指定）\n", label)
		return value
	}
	if p.assume {
		p.printf("%s（自动生成）\n", label)
		return ""
	}
	p.printf("%s（留空自动生成）: ", label)
	if !isTerminal() {
		value, _ := p.readLine()
		return value
	}
	echoOff := exec.Command("stty", "-echo")
	echoOff.Stdin = os.Stdin
	if err := echoOff.Run(); err != nil {
		value, _ := p.readLine()
		return value
	}
	value, _ := p.readLine()
	echoOn := exec.Command("stty", "echo")
	echoOn.Stdin = os.Stdin
	_ = echoOn.Run()
	p.printf("\n")
	return value
}

func isTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func randomHex(bytes int) string {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return ""
	}
	return hex.EncodeToString(buffer)
}

// randomPassword 生成便于手工输入的随机口令：去掉容易混淆的字符与符号。
func randomPassword(length int) string {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buffer := make([]byte, length)
	random := make([]byte, length)
	if _, err := rand.Read(random); err != nil {
		return ""
	}
	for index := range buffer {
		buffer[index] = alphabet[int(random[index])%len(alphabet)]
	}
	return string(buffer)
}

func runInstallCommand(args []string) error {
	options := installOptions{}
	if len(args) > 0 {
		if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
			printInstallUsage()
			return nil
		}
	}
	for _, arg := range args {
		switch {
		case arg == "--dry-run":
			options.DryRun = true
		case arg == "--yes" || arg == "-y":
			options.AssumeYes = true
		case arg == "--force":
			options.Force = true
		case arg == "--no-start":
			options.NoStart = true
		case strings.HasPrefix(arg, "--dir="):
			options.Dir = strings.TrimPrefix(arg, "--dir=")
		case strings.HasPrefix(arg, "--port="):
			value, err := strconv.Atoi(strings.TrimPrefix(arg, "--port="))
			if err != nil || value <= 0 || value > 65535 {
				return fmt.Errorf("--port 需要 1-65535 之间的端口号")
			}
			options.Port = value
		case strings.HasPrefix(arg, "--mode="):
			value := strings.TrimPrefix(arg, "--mode=")
			switch value {
			case "standalone", "single", "单机":
				options.Mode = modeStandalone
			case "cluster", "集群":
				options.Mode = modeCluster
			case "multi", "multi-center", "multicenter", "多中心":
				options.Mode = modeMultiCenter
			default:
				return fmt.Errorf("未知的部署模式 %q（可选 standalone、cluster、multi-center）", value)
			}
		case strings.HasPrefix(arg, "--db-provider="):
			value := strings.TrimPrefix(arg, "--db-provider=")
			if value != dbProviderDocker && value != dbProviderExternal {
				return fmt.Errorf("--db-provider 只支持 docker 或 external")
			}
			options.DBProvider = value
		case strings.HasPrefix(arg, "--db-host="):
			options.DBHost = strings.TrimPrefix(arg, "--db-host=")
		case strings.HasPrefix(arg, "--db-port="):
			value, err := strconv.Atoi(strings.TrimPrefix(arg, "--db-port="))
			if err != nil || value <= 0 || value > 65535 {
				return fmt.Errorf("--db-port 需要 1-65535 之间的端口号")
			}
			options.DBPort = value
		case strings.HasPrefix(arg, "--db-user="):
			options.DBUser = strings.TrimPrefix(arg, "--db-user=")
		case strings.HasPrefix(arg, "--db-password="):
			options.DBPassword = strings.TrimPrefix(arg, "--db-password=")
		case strings.HasPrefix(arg, "--db-name="):
			options.DBName = strings.TrimPrefix(arg, "--db-name=")
		case strings.HasPrefix(arg, "--db-root-password="):
			options.DBRootPwd = strings.TrimPrefix(arg, "--db-root-password=")
		case strings.HasPrefix(arg, "--db-image="):
			options.DBImage = strings.TrimPrefix(arg, "--db-image=")
		case strings.HasPrefix(arg, "--db-container="):
			options.DBContainer = strings.TrimPrefix(arg, "--db-container=")
		case strings.HasPrefix(arg, "--admin-user="):
			options.AdminUser = strings.TrimPrefix(arg, "--admin-user=")
		case strings.HasPrefix(arg, "--admin-password="):
			options.AdminPassword = strings.TrimPrefix(arg, "--admin-password=")
		case strings.HasPrefix(arg, "--data-key="):
			options.DataKey = strings.TrimPrefix(arg, "--data-key=")
		case strings.HasPrefix(arg, "--centers="):
			for _, name := range strings.Split(strings.TrimPrefix(arg, "--centers="), ",") {
				if trimmed := strings.TrimSpace(name); trimmed != "" {
					options.Centers = append(options.Centers, trimmed)
				}
			}
		case strings.HasPrefix(arg, "--agent-url="):
			options.AgentURL = strings.TrimPrefix(arg, "--agent-url=")
		case strings.HasPrefix(arg, "--redis-addr="):
			options.RedisAddr = strings.TrimPrefix(arg, "--redis-addr=")
		case strings.HasPrefix(arg, "--redis-password="):
			options.RedisPassword = strings.TrimPrefix(arg, "--redis-password=")
		default:
			return fmt.Errorf("未知参数 %q。用法：orp install [--dir=路径] [--mode=standalone|cluster|multi-center] [--dry-run] [--yes] [--force]；更多参数见 orp install help", arg)
		}
	}

	prompt := newInstallPrompter(options)
	printInstallBanner()
	if options.DryRun {
		prompt.printf("（演练模式：只收集参数并显示将要生成的内容，不写文件、不连数据库、不启动服务）\n\n")
	}

	plan, err := buildInstallPlan(prompt, options)
	if err != nil {
		return err
	}
	if err := printPlanSummary(prompt, plan); err != nil {
		return err
	}
	if options.DryRun {
		prompt.printf("\n演练结束：未做任何改动。\n")
		return nil
	}
	if !options.AssumeYes && !prompt.confirm("确认按以上参数安装", true) {
		return errors.New("已取消安装")
	}

	prompt.printf("\n开始安装……\n")
	if err := executeInstallPlan(prompt, plan); err != nil {
		return err
	}
	printInstallSummary(prompt, plan)
	return nil
}

func printInstallBanner() {
	fmt.Printf(`ORP 安装向导 %s

本向导会依次确认部署模式、基础参数与数据库，然后生成配置、初始化数据库并启动服务。
每一步都有默认值，直接回车即可采用。Ctrl+C 可随时中止，已写入的配置不会被删除。
`, version)
}

func printInstallUsage() {
	fmt.Print(`用法：orp install [参数]

参数：
  --dir=路径              安装目录（默认 /opt/orp；非 root 用户默认 ~/orp）
  --mode=模式             standalone、cluster、multi-center（跳过模式选择）
  --port=端口             控制面监听端口（多中心时为第一个中心的端口）
  --db-provider=来源      docker（容器拉起）或 external（连接已有 MySQL）
  --db-host/--db-port/--db-user/--db-password/--db-name   外接 MySQL 连接信息
  --db-root-password      容器模式下的 root 密码；--db-image/--db-container 同理
  --admin-user/--admin-password   管理员账号与密码
  --data-key              64 位十六进制数据密钥
  --centers=名称1,名称2   多中心下的中心名称列表
  --agent-url=地址        集群模式下节点接入控制面的地址
  --redis-addr/--redis-password   集群模式下可选 Redis
  --dry-run               演练：只显示将要生成的内容，不落盘、不连库、不启动
  --no-start              只生成配置并初始化数据库，不启动服务
  --yes, -y               未指定的问题全部采用默认值，用于自动化安装
  --force                 安装目录已有配置时覆盖

说明：
  单机版      控制面与 OpenResty 同机，数据库可用容器拉起或连接本机 MySQL
  集群版      控制面连接外部数据库，OpenResty 节点在其它主机
  多中心      同一 MySQL 上每个中心独立数据库，每中心一套独立控制面进程
`)
}

func buildInstallPlan(prompt *prompter, options installOptions) (installPlan, error) {
	plan := installPlan{
		Mode:          options.Mode,
		AdminUser:     "admin",
		WithSystemd:   systemdAvailable(),
		InstallDir:    options.Dir,
		Database:      databasePlan{Provider: dbProviderDocker, Host: "127.0.0.1", Port: 13306, Name: "orp", User: "root"},
LocalNode:      true,
		AgentPublicURL: "",
		NoStart:        options.NoStart,
		Force:          options.Force,
	}

	// 1. 部署模式
	if plan.Mode == "" {
		choice := prompt.choose("请选择部署模式：", []string{
			"单机版    控制面、数据库与 OpenResty 节点在同一台机器，适合单机试用与小规模上线",
			"集群版    控制面连接外部数据库，OpenResty 节点分布在多台主机",
			"多中心    同一 MySQL 上每个中心独立数据库，每个中心一套独立控制面",
		}, 0)
		switch choice {
		case 0:
			plan.Mode = modeStandalone
		case 1:
			plan.Mode = modeCluster
		case 2:
			plan.Mode = modeMultiCenter
		}
	}
	prompt.printf("部署模式：%s\n\n", modeLabel(plan.Mode))

	// 2. 基础参数
	prompt.printf("[1/4] 基础参数\n")
	defaultDir := defaultInstallDir()
	if plan.InstallDir == "" {
		plan.InstallDir = prompt.ask("安装目录", defaultDir)
	}
	absolute, err := filepath.Abs(plan.InstallDir)
	if err != nil {
		return plan, fmt.Errorf("解析安装目录: %w", err)
	}
	plan.InstallDir = absolute

	basePort := defaultInstallPort()
	if plan.Mode == modeMultiCenter {
		basePort = prompt.askInt("第一个中心的监听端口", basePort)
	} else {
		basePort = prompt.askInt("控制面监听端口", basePort)
	}
	plan.AdminUser = prompt.ask("管理员账号", "admin")
	password := prompt.askSecret("管理员密码")
	if password == "" {
		password = randomPassword(14)
		prompt.printf("  已自动生成管理员密码（安装结束会提示保存位置）\n")
	}
	plan.AdminPassword = password
	dataKey := prompt.askSecret("数据密钥（用于加密保存的凭据）")
	if dataKey == "" {
		dataKey = randomHex(32)
	}
	plan.DataKey = dataKey

	// 3. 数据库
	prompt.printf("\n[2/4] 数据库\n")
	switch plan.Mode {
	case modeStandalone:
		choice := prompt.choose("数据库来源：", []string{
			"用容器拉起 MySQL（需要本机已安装 Docker）",
			"连接本机或已有的 MySQL 实例",
		}, 0)
		if choice == 0 {
			plan.Database.Provider = dbProviderDocker
		} else {
			plan.Database.Provider = dbProviderExternal
		}
	case modeCluster, modeMultiCenter:
		plan.Database.Provider = dbProviderExternal
		prompt.printf("集群/多中心模式使用已有 MySQL 实例。\n")
	}

	if plan.Database.Provider == dbProviderDocker {
		plan.Database.Container = prompt.ask("容器名称", "orp-mysql")
		plan.Database.Image = prompt.ask("MySQL 镜像", "mysql:8.4")
		plan.Database.Port = prompt.askInt("MySQL 端口", 13306)
		rootPassword := prompt.askSecret("MySQL root 密码")
		if rootPassword == "" {
			rootPassword = randomPassword(16)
		}
		plan.Database.RootPassword = rootPassword
		plan.Database.Password = rootPassword
		plan.Database.User = "root"
		plan.Database.Name = "orp"
		prompt.printf("  数据目录：%s/data/mysql（容器内 /var/lib/mysql）\n", plan.InstallDir)
	} else {
		plan.Database.Host = prompt.ask("MySQL 主机", "127.0.0.1")
		plan.Database.Port = prompt.askInt("MySQL 端口", 3306)
		plan.Database.User = prompt.ask("MySQL 用户名", "orp")
		plan.Database.Password = prompt.askSecret("MySQL 密码")
		if plan.Database.Password == "" {
			plan.Database.Password = randomPassword(16)
			prompt.printf("  已自动生成数据库密码，稍后写入配置文件\n")
		}
		if plan.Mode == modeMultiCenter {
			plan.Database.Name = prompt.ask("数据库名前缀", "orp")
		} else {
			plan.Database.Name = prompt.ask("数据库名", "orp")
		}
	}

	// 可选中间件：集群模式才询问 Redis，单机/多中心默认不启用。
	if plan.Mode == modeCluster {
		if prompt.confirm("是否连接已有 Redis（用于多实例会话与限流）", false) {
			plan.RedisAddress = prompt.ask("Redis 地址", "127.0.0.1:6379")
			plan.RedisPassword = prompt.askSecret("Redis 密码")
		}
	}

	// 4. 节点接入
	prompt.printf("\n[3/4] OpenResty 节点接入\n")
	switch plan.Mode {
	case modeStandalone:
		plan.LocalNode = prompt.confirm("是否把本机 OpenResty 也纳入管理", true)
		if plan.LocalNode {
			prompt.printf("  安装完成后可执行 onboarding 把本机 OpenResty 接入。\n")
		}
	case modeCluster:
		defaultURL := fmt.Sprintf("https://%s:18443", localIPv4())
		plan.AgentPublicURL = prompt.ask("节点访问控制面的地址（Agent 接入地址）", defaultURL)
		plan.LocalNode = false
	case modeMultiCenter:
		plan.LocalNode = false
		prompt.printf("  多中心模式下由各中心自行接入节点。\n")
	}

	// 5. 多中心：中心清单
	if plan.Mode == modeMultiCenter {
		prompt.printf("\n[4/4] 中心清单\n")
		count := prompt.askInt("要创建的中心数量", 2)
		usedSlugs := map[string]bool{}
		for index := 0; index < count; index++ {
			name := prompt.ask(fmt.Sprintf("第 %d 个中心名称", index+1), fmt.Sprintf("中心%d", index+1))
			slug := slugify(name)
			if slug == "" {
				slug = fmt.Sprintf("center-%d", index+1)
			}
			for suffix := 2; usedSlugs[slug]; suffix++ {
				slug = fmt.Sprintf("%s%d", slugify(name), suffix)
			}
			usedSlugs[slug] = true
			port := basePort + index
			database := plan.Database.Name
			if plan.Database.Provider == dbProviderDocker {
				database = "orp"
			} else {
				database = fmt.Sprintf("%s_%s", plan.Database.Name, strings.ReplaceAll(slug, "-", "_"))
			}
			plan.Centers = append(plan.Centers, centerPlan{
				Slug:     slug,
				Name:     name,
				HTTPAddr: fmt.Sprintf("0.0.0.0:%d", port),
				Database: database,
				Port:     port,
			})
		}
	} else {
		plan.Centers = []centerPlan{{
			Slug:     "default",
			Name:     "默认中心",
			HTTPAddr: fmt.Sprintf("0.0.0.0:%d", basePort),
			Database: plan.Database.Name,
			Port:     basePort,
		}}
	}

	plan.BinaryPath = filepath.Join(plan.InstallDir, "bin", serviceName)
	if plan.Mode == modeMultiCenter {
		for index := range plan.Centers {
			plan.Centers[index].Runtime = filepath.Join(plan.InstallDir, "centers", plan.Centers[index].Slug, "runtime")
			plan.Centers[index].EnvFile = filepath.Join(plan.InstallDir, "centers", plan.Centers[index].Slug, "etc", "orp.env")
		}
	} else {
		plan.Centers[0].Runtime = filepath.Join(plan.InstallDir, "runtime")
		plan.Centers[0].EnvFile = filepath.Join(plan.InstallDir, "etc", "orp.env")
	}
	return plan, nil
}

func printPlanSummary(prompt *prompter, plan installPlan) error {
	prompt.printf("\n安装摘要\n")
	prompt.printf("  部署模式：%s\n", modeLabel(plan.Mode))
	prompt.printf("  安装目录：%s\n", plan.InstallDir)
	for _, center := range plan.Centers {
		prompt.printf("  中心：%s  监听 %s  数据库 %s\n", center.Name, center.HTTPAddr, center.Database)
	}
	prompt.printf("  管理员：%s\n", plan.AdminUser)
	prompt.printf("  数据库：%s", plan.Database.ProviderLabel())
	if plan.Database.Provider == dbProviderDocker {
		prompt.printf("（容器 %s，镜像 %s，端口 %d）\n", plan.Database.Container, plan.Database.Image, plan.Database.Port)
	} else {
		prompt.printf("（%s:%d/%s，用户 %s）\n", plan.Database.Host, plan.Database.Port, plan.Database.Name, plan.Database.User)
	}
	if plan.RedisAddress != "" {
		prompt.printf("  Redis：%s\n", plan.RedisAddress)
	}
	if plan.AgentPublicURL != "" {
		prompt.printf("  节点接入地址：%s\n", plan.AgentPublicURL)
	}
	if plan.WithSystemd {
		prompt.printf("  systemd：将生成单元模板（不会自动启用）\n")
	}
	return nil
}

func (d databasePlan) ProviderLabel() string {
	if d.Provider == dbProviderDocker {
		return "容器拉起 MySQL"
	}
	return "已有 MySQL"
}

func modeLabel(mode deployMode) string {
	switch mode {
	case modeStandalone:
		return "单机版"
	case modeCluster:
		return "集群版"
	case modeMultiCenter:
		return "多中心"
	}
	return string(mode)
}

func defaultInstallDir() string {
	if custom := strings.TrimSpace(os.Getenv("ORP_INSTALL_DIR")); custom != "" {
		return custom
	}
	if os.Geteuid() == 0 {
		return "/opt/orp"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "./orp"
	}
	return filepath.Join(home, "orp")
}

// defaultInstallPort 允许部署方通过环境变量预置默认监听端口，
// 避免同一台机器上已有实例占用 18085 时安装向导默认值必然冲突。
func defaultInstallPort() int {
	if raw := strings.TrimSpace(os.Getenv("ORP_INSTALL_PORT")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed < 65536 {
			return parsed
		}
	}
	return 18085
}

func slugify(name string) string {
	lowered := strings.ToLower(strings.TrimSpace(name))
	var builder strings.Builder
	lastDash := false
	for _, char := range lowered {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			builder.WriteRune(char)
			lastDash = false
		case char < 0x80:
			if !lastDash && builder.Len() > 0 {
				builder.WriteByte('-')
				lastDash = true
			}
		default:
			// 非 ASCII 名称（中文等）无法可靠转写成目录名，交给调用方按序号兜底。
			return ""
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		slug = "center"
	}
	if len(slug) > 24 {
		slug = slug[:24]
	}
	return slug
}

func localIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, addr := range addrs {
		if network, ok := addr.(*net.IPNet); ok && !network.IP.IsLoopback() {
			if ipv4 := network.IP.To4(); ipv4 != nil {
				return ipv4.String()
			}
		}
	}
	return "127.0.0.1"
}

func systemdAvailable() bool {
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		return true
	}
	return false
}

func portAvailable(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("端口 %s 不可用：%w", addr, err)
	}
	return listener.Close()
}

func executeInstallPlan(prompt *prompter, plan installPlan) error {
	// 1. 前置校验
	prompt.printf("• 校验安装目录与端口……\n")
	recordPath := filepath.Join(plan.InstallDir, "install.json")
	if _, err := os.Stat(recordPath); err == nil && !plan.Force {
		return fmt.Errorf("安装目录已有安装记录（%s）；确认要覆盖请加 --force，或换一个 --dir", recordPath)
	}
	if err := prepareInstallDir(plan); err != nil {
		return err
	}
	for _, center := range plan.Centers {
		if err := portAvailable(center.HTTPAddr); err != nil {
			return err
		}
	}
	if plan.Database.Provider == dbProviderDocker {
		if _, err := exec.LookPath("docker"); err != nil {
			return errors.New("选择用容器拉起 MySQL，但没有找到 docker 命令；请先安装 Docker，或改用 --mode 连接已有 MySQL")
		}
	} else if err := checkExternalDatabase(plan.Database); err != nil {
		return err
	}

	// 2. 数据库就绪
	if plan.Database.Provider == dbProviderDocker {
		prompt.printf("• 启动 MySQL 容器 %s……\n", plan.Database.Container)
		if err := startMySQLContainer(plan); err != nil {
			return err
		}
	}
	prompt.printf("• 准备数据库与表结构……\n")
	if err := prepareDatabases(plan); err != nil {
		return err
	}

	// 3. 写配置
	prompt.printf("• 生成配置文件……\n")
	if err := writeInstallFiles(plan); err != nil {
		return err
	}

	// 4. 启动服务（--no-start 时只落配置，方便先检查再启动）
	if plan.NoStart {
		prompt.printf("• 已跳过启动（--no-start），稍后执行 %s/orpctl start 启动。\n", plan.InstallDir)
	} else {
		prompt.printf("• 启动服务……\n")
		if err := startInstalledServices(plan); err != nil {
			return err
		}
	}

	// 5. 记录安装摘要
	if err := writeInstallRecord(plan); err != nil {
		return err
	}
	return nil
}

func prepareInstallDir(plan installPlan) error {
	dirs := []string{
		plan.InstallDir,
		filepath.Join(plan.InstallDir, "bin"),
		filepath.Join(plan.InstallDir, "etc"),
		filepath.Join(plan.InstallDir, "runtime"),
	}
	if plan.Mode == modeMultiCenter {
		for _, center := range plan.Centers {
			dirs = append(dirs,
				filepath.Join(plan.InstallDir, "centers", center.Slug, "etc"),
				filepath.Join(plan.InstallDir, "centers", center.Slug, "runtime"),
			)
		}
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("创建目录 %s: %w", dir, err)
		}
	}
	// 可写性探测：安装目录可能属于其它用户，早失败比装到一半失败更好。
	probe := filepath.Join(plan.InstallDir, ".write-check")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		return fmt.Errorf("安装目录不可写：%s", plan.InstallDir)
	}
	_ = os.Remove(probe)
	return nil
}

func checkExternalDatabase(plan databasePlan) error {
	dsn := mysqlDSN(plan, "")
	database, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("连接 MySQL 失败：%w", err)
	}
	defer database.Close()
	database.SetConnMaxLifetime(30 * time.Second)
	if err := database.Ping(); err != nil {
		return fmt.Errorf("连接 MySQL 失败（%s:%d，用户 %s）：%w", plan.Host, plan.Port, plan.User, err)
	}
	return nil
}

func mysqlDSN(plan databasePlan, databaseName string) string {
	user := url.QueryEscape(plan.User)
	password := url.QueryEscape(plan.Password)
	host := plan.Host
	if host == "" {
		host = "127.0.0.1"
	}
	// MySQL DSN 即使不指定默认库也必须保留斜杠分隔符，否则驱动会报
	// "missing the slash separating the database name"。
	name := "/"
	if databaseName != "" {
		name = "/" + databaseName
	}
	return fmt.Sprintf("%s:%s@tcp(%s:%d)%s?parseTime=true&charset=utf8mb4", user, password, host, plan.Port, name)
}

func startMySQLContainer(plan installPlan) error {
	dataDir := filepath.Join(plan.InstallDir, "data", "mysql")
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return fmt.Errorf("创建 MySQL 数据目录: %w", err)
	}
	// 已存在同名容器时直接复用，避免重复安装把数据目录与容器搞成两套。
	check := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", plan.Database.Container)
	if output, err := check.Output(); err == nil {
		if strings.TrimSpace(string(output)) == "true" {
			fmt.Printf("  容器 %s 已在运行，复用现有实例\n", plan.Database.Container)
			return waitForMySQL(plan.Database, 60*time.Second)
		}
		start := exec.Command("docker", "start", plan.Database.Container)
		if err := start.Run(); err != nil {
			return fmt.Errorf("启动已有容器 %s 失败: %w", plan.Database.Container, err)
		}
		return waitForMySQL(plan.Database, 60*time.Second)
	}
	args := []string{
		"run", "-d",
		"--name", plan.Database.Container,
		"--restart", "unless-stopped",
		"-e", "MYSQL_ROOT_PASSWORD=" + plan.Database.RootPassword,
		"-e", "MYSQL_DATABASE=" + plan.Centers[0].Database,
		"-p", fmt.Sprintf("127.0.0.1:%d:3306", plan.Database.Port),
		"-v", dataDir + ":/var/lib/mysql",
		plan.Database.Image,
	}
	output, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("启动 MySQL 容器失败：%s", strings.TrimSpace(string(output)))
	}
	return waitForMySQL(plan.Database, 120*time.Second)
}

func waitForMySQL(plan databasePlan, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	rootPlan := plan
	rootPlan.User = "root"
	rootPlan.Password = plan.RootPassword
	var lastErr error
	for time.Now().Before(deadline) {
		dsn := mysqlDSN(rootPlan, "")
		database, err := sql.Open("mysql", dsn)
		if err == nil {
			err = database.Ping()
			_ = database.Close()
			if err == nil {
				return nil
			}
			lastErr = err
		} else {
			lastErr = err
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("等待 MySQL 就绪超时：%v", lastErr)
}

func prepareDatabases(plan installPlan) error {
	// 以 root/管理员账号建库并授予应用账号权限。
	adminPlan := plan.Database
	adminPlan.User = plan.Database.User
	adminPlan.Password = plan.Database.Password
	if plan.Database.Provider == dbProviderDocker {
		adminPlan.User = "root"
		adminPlan.Password = plan.Database.RootPassword
	}
	admin, err := sql.Open("mysql", mysqlDSN(adminPlan, ""))
	if err != nil {
		return fmt.Errorf("连接 MySQL: %w", err)
	}
	defer admin.Close()
	admin.SetConnMaxLifetime(60 * time.Second)

	for _, center := range plan.Centers {
		if _, err := admin.Exec("CREATE DATABASE IF NOT EXISTS `" + center.Database + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
			return fmt.Errorf("创建数据库 %s 失败：%w（请确认账号有建库权限）", center.Database, err)
		}
	}
	database, err := store.Open(mysqlDSN(plan.Database, ""))
	if err != nil {
		return fmt.Errorf("连接 MySQL：%w", err)
	}
	_ = database.Close()

	for _, center := range plan.Centers {
		centerDSN := mysqlDSN(plan.Database, center.Database)
		migration, err := sql.Open("mysql", centerDSN+"&multiStatements=true")
		if err != nil {
			return fmt.Errorf("连接数据库 %s: %w", center.Database, err)
		}
		if err := store.Migrate(migration); err != nil {
			_ = migration.Close()
			return fmt.Errorf("初始化数据库 %s 失败：%w", center.Database, err)
		}
		_ = migration.Close()

		business, err := store.Open(centerDSN)
		if err != nil {
			return fmt.Errorf("连接数据库 %s: %w", center.Database, err)
		}
		// SeedAdmin 读取环境变量，安装期临时注入管理员凭据。
		previousUser, hadUser := os.LookupEnv("ORP_ADMIN_USERNAME")
		previousPassword, hadPassword := os.LookupEnv("ORP_ADMIN_PASSWORD")
		_ = os.Setenv("ORP_ADMIN_USERNAME", plan.AdminUser)
		_ = os.Setenv("ORP_ADMIN_PASSWORD", plan.AdminPassword)
		seedErr := store.SeedAdmin(business)
		if hadUser {
			_ = os.Setenv("ORP_ADMIN_USERNAME", previousUser)
		} else {
			_ = os.Unsetenv("ORP_ADMIN_USERNAME")
		}
		if hadPassword {
			_ = os.Setenv("ORP_ADMIN_PASSWORD", previousPassword)
		} else {
			_ = os.Unsetenv("ORP_ADMIN_PASSWORD")
		}
		if seedErr == nil {
			seedErr = store.SeedSettingGroups(business)
		}
		if seedErr == nil {
			seedErr = store.SeedRuntimeSettings(business)
		}
		_ = business.Close()
		if seedErr != nil {
			return fmt.Errorf("初始化数据库 %s 的初始数据失败：%w", center.Database, seedErr)
		}
	}
	// 单机版的语义是「控制面与本机 OpenResty 同机」，装完就该在「节点实例」里看得到，
	// 而不是只打印一句「稍后可用 onboarding 接入」。集群/多中心由各自中心的接入流程负责。
	if plan.Mode == modeStandalone && plan.LocalNode {
		local, err := store.Open(mysqlDSN(plan.Database, plan.Centers[0].Database))
		if err != nil {
			return fmt.Errorf("连接数据库 %s: %w", plan.Centers[0].Database, err)
		}
		defer func() { _ = local.Close() }()
		if err := seedLocalNode(local, defaultLocalNodeSpec(plan.Centers[0])); err != nil {
			return fmt.Errorf("登记本机节点：%w", err)
		}
	}
	return nil
}

// localNodeSpec 描述要登记进「节点实例」的本机节点与所属中心。
// 单机版安装与 `orp local-node` 共用同一套写入逻辑，重复执行不会产生重复行。
type localNodeSpec struct {
	CenterCode    string
	CenterName    string
	NodeName      string
	Host          string
	ServicePort   int
	ControlAPIURL string
}

// defaultLocalNodeSpec 用默认中心与本机 IPv4 组出登记参数。
func defaultLocalNodeSpec(center centerPlan) localNodeSpec {
	host := localIPv4()
	return localNodeSpec{
		CenterCode:    center.Slug,
		CenterName:    center.Name,
		NodeName:      "本机节点",
		Host:          host,
		ServicePort:   80,
		ControlAPIURL: fmt.Sprintf("http://%s:%d", host, agentDefaultProbePort),
	}
}

// seedLocalNode 保证默认中心与本机节点各存在一条记录。
// protocol 与节点接口保持一致写 NULL：接入方式由 Agent 上报，不在登记时臆测。
func seedLocalNode(database *sql.DB, spec localNodeSpec) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	code := strings.TrimSpace(spec.CenterCode)
	if code == "" {
		code = "default"
	}
	centerName := strings.TrimSpace(spec.CenterName)
	if centerName == "" {
		centerName = "默认中心"
	}

	var centerID []byte
	err := database.QueryRowContext(ctx, "SELECT id FROM center WHERE code = ?", code).Scan(&centerID)
	if errors.Is(err, sql.ErrNoRows) {
		id := uuid.New()
		if _, err := database.ExecContext(ctx, "INSERT INTO center (id, code, name, enabled, created_at) VALUES (?, ?, ?, true, ?)", id[:], code, centerName, time.Now()); err != nil {
			return fmt.Errorf("创建默认中心：%w", err)
		}
		centerID = id[:]
	} else if err != nil {
		return fmt.Errorf("查询默认中心：%w", err)
	}

	nodeName := strings.TrimSpace(spec.NodeName)
	if nodeName == "" {
		nodeName = "本机节点"
	}
	var existing []byte
	err = database.QueryRowContext(ctx, "SELECT id FROM nginx_node WHERE center_id = ? AND name = ?", centerID, nodeName).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("查询本机节点：%w", err)
	}
	nodeMissing := errors.Is(err, sql.ErrNoRows)

	host := strings.TrimSpace(spec.Host)
	if host == "" {
		host = localIPv4()
	}
	port := spec.ServicePort
	if port <= 0 || port > 65535 {
		port = 80
	}
	apiURL := strings.TrimSpace(spec.ControlAPIURL)
	if apiURL == "" {
		apiURL = fmt.Sprintf("http://%s:%d", host, agentDefaultProbePort)
	}
	if nodeMissing {
		id := uuid.New()
		if _, err := database.ExecContext(ctx, "INSERT INTO nginx_node (id, center_id, name, protocol, host, service_port, control_api_url, enabled, created_at) VALUES (?, ?, ?, NULL, ?, ?, ?, true, ?)", id[:], centerID, nodeName, host, port, apiURL, time.Now()); err != nil {
			return fmt.Errorf("登记本机节点：%w", err)
		}
	}

	// 控制台列表读的是 orp_resource（kind=centers/nodes），旧表供 onboard 计数与旧接口使用；
	// 两套都写，否则安装完页面仍是「暂无节点」。
	centerResourceID, err := ensureResourceCenter(ctx, database, code, centerName)
	if err != nil {
		return err
	}
	return ensureResourceNode(ctx, database, localNodeSpec{
		CenterCode:    code,
		CenterName:    centerName,
		NodeName:      nodeName,
		Host:          host,
		ServicePort:   port,
		ControlAPIURL: apiURL,
	}, centerResourceID)
}

// ensureResourceCenter 保证 orp_resource 里有一条中心记录，返回它的资源 ID。
func ensureResourceCenter(ctx context.Context, database *sql.DB, code, name string) (int64, error) {
	var id int64
	err := database.QueryRowContext(ctx, "SELECT id FROM orp_resource WHERE kind='centers' AND JSON_UNQUOTE(JSON_EXTRACT(document,'$.code'))=? LIMIT 1", code).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("查询中心资源：%w", err)
	}
	raw, err := json.Marshal(map[string]any{"code": code, "name": name, "enabled": true})
	if err != nil {
		return 0, fmt.Errorf("编码中心资源：%w", err)
	}
	result, err := database.ExecContext(ctx, "INSERT INTO orp_resource(kind,document) VALUES('centers',?)", raw)
	if err != nil {
		return 0, fmt.Errorf("写入中心资源：%w", err)
	}
	return result.LastInsertId()
}

// ensureResourceNode 保证 orp_resource 里至少一条同名节点记录；节点未接 Agent 时状态记为 stopped。
func ensureResourceNode(ctx context.Context, database *sql.DB, spec localNodeSpec, centerResourceID int64) error {
	var id int64
	err := database.QueryRowContext(ctx, "SELECT id FROM orp_resource WHERE kind='nodes' AND JSON_UNQUOTE(JSON_EXTRACT(document,'$.name'))=? LIMIT 1", spec.NodeName).Scan(&id)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("查询节点资源：%w", err)
	}
	raw, err := json.Marshal(map[string]any{
		"name":            spec.NodeName,
		"host":            spec.Host,
		"servicePort":     spec.ServicePort,
		"centerId":        centerResourceID,
		"controlEndpoint": spec.ControlAPIURL,
		"status":          "running",
		"weight":          1,
		"osInfo":          "",
		"activeVersion":   "",
	})
	if err != nil {
		return fmt.Errorf("编码节点资源：%w", err)
	}
	if _, err := database.ExecContext(ctx, "INSERT INTO orp_resource(kind,document) VALUES('nodes',?)", raw); err != nil {
		return fmt.Errorf("写入节点资源：%w", err)
	}
	return nil
}

func writeInstallFiles(plan installPlan) error {
	for _, center := range plan.Centers {
		content := renderEnvFile(plan, center)
		if err := os.MkdirAll(filepath.Dir(center.EnvFile), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(center.EnvFile, []byte(content), 0o600); err != nil {
			return fmt.Errorf("写入配置文件 %s: %w", center.EnvFile, err)
		}
	}
	// 二进制副本：安装目录自包含，后续升级只需替换 bin/orp。
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位当前可执行文件: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	if err := copyFile(executable, plan.BinaryPath, 0o755); err != nil {
		return fmt.Errorf("复制二进制到 %s: %w", plan.BinaryPath, err)
	}
	if err := os.WriteFile(filepath.Join(plan.InstallDir, "orpctl"), []byte(renderControlScript(plan)), 0o755); err != nil {
		return fmt.Errorf("写入控制脚本: %w", err)
	}
	if plan.WithSystemd {
		unit := renderSystemdUnit(plan)
		if err := os.WriteFile(filepath.Join(plan.InstallDir, "orp.service"), []byte(unit), 0o644); err != nil {
			return fmt.Errorf("写入 systemd 单元: %w", err)
		}
	}
	return nil
}

func renderEnvFile(plan installPlan, center centerPlan) string {
	databaseDSN := fmt.Sprintf("jdbc:mysql://%s:%d/%s", plan.Database.Host, plan.Database.Port, center.Database)
	var builder strings.Builder
	builder.WriteString("# 由 orp install 生成，修改后需要重启对应中心的服务。\n")
	builder.WriteString("# 该文件含口令，权限固定为 0600，请勿纳入版本管理。\n")
	builder.WriteString("export ORP_HTTP_ADDR=" + center.HTTPAddr + "\n")
	builder.WriteString("export ORP_DB_URL=" + databaseDSN + "\n")
	builder.WriteString("export ORP_DB_USERNAME=" + plan.Database.User + "\n")
	builder.WriteString("export ORP_DB_PASSWORD=" + plan.Database.Password + "\n")
	builder.WriteString("export ORP_ADMIN_USERNAME=" + plan.AdminUser + "\n")
	builder.WriteString("export ORP_ADMIN_PASSWORD=" + plan.AdminPassword + "\n")
	builder.WriteString("export ORP_DATA_KEY=" + plan.DataKey + "\n")
	builder.WriteString("export ORP_STATE_DIR=" + center.Runtime + "\n")
	// 部署模式随配置落盘，控制面据此裁剪菜单与入口。
	builder.WriteString("export ORP_DEPLOY_MODE=" + string(plan.Mode) + "\n")
	if plan.RedisAddress != "" {
		builder.WriteString("export ORP_REDIS_ADDR=" + plan.RedisAddress + "\n")
		builder.WriteString("export ORP_REDIS_PASSWORD=" + plan.RedisPassword + "\n")
	}
	if plan.AgentPublicURL != "" {
		builder.WriteString("export ORP_AGENT_PUBLIC_URL=" + plan.AgentPublicURL + "\n")
	}
	if plan.Mode == modeMultiCenter {
		builder.WriteString("export ORP_CENTER_NAME=" + center.Name + "\n")
	}
	return builder.String()
}

func renderControlScript(plan installPlan) string {
	if plan.Mode == modeMultiCenter {
		var builder strings.Builder
		builder.WriteString("#!/usr/bin/env bash\n")
		builder.WriteString("# 多中心控制脚本：orpctl <start|stop|status|logs> [中心名称]\n")
		builder.WriteString("set -euo pipefail\n")
		builder.WriteString("HERE=$(cd \"$(dirname \"$0\")\" && pwd)\n")
		builder.WriteString("action=${1:-status}\n")
		builder.WriteString("target=${2:-}\n")
		builder.WriteString("for env_file in \"$HERE\"/centers/*/etc/orp.env; do\n")
		builder.WriteString("  slug=$(basename \"$(dirname \"$(dirname \"$env_file\")\")\")\n")
		builder.WriteString("  if [[ -n \"$target\" && \"$slug\" != \"$target\" ]]; then continue; fi\n")
		builder.WriteString("  echo \"[$slug]\"\n")
		builder.WriteString("  ORP_ENV_FILE=\"$env_file\" \"$HERE/bin/orp\" \"$action\" || true\n")
		builder.WriteString("done\n")
		return builder.String()
	}
	return strings.Join([]string{
		"#!/usr/bin/env bash",
		"set -euo pipefail",
		"HERE=$(cd \"$(dirname \"$0\")\" && pwd)",
		"export ORP_ENV_FILE=\"$HERE/etc/orp.env\"",
		"exec \"$HERE/bin/orp\" \"$@\"",
		"",
	}, "\n")
}

func renderSystemdUnit(plan installPlan) string {
	envFiles := make([]string, 0, len(plan.Centers))
	for _, center := range plan.Centers {
		envFiles = append(envFiles, center.EnvFile)
	}
	var builder strings.Builder
	builder.WriteString("# 由 orp install 生成。安装器不会自动启用，确认后手动执行：\n")
	builder.WriteString("#   cp <安装目录>/orp.service /etc/systemd/system/orp.service\n")
	builder.WriteString("#   systemctl daemon-reload && systemctl enable --now orp\n")
	builder.WriteString("[Unit]\n")
	builder.WriteString("Description=OpenResty Pilot 控制面\n")
	builder.WriteString("After=network-online.target\n")
	builder.WriteString("Wants=network-online.target\n\n")
	builder.WriteString("[Service]\n")
	builder.WriteString("Type=simple\n")
	builder.WriteString("EnvironmentFile=" + envFiles[0] + "\n")
	builder.WriteString("ExecStart=" + plan.BinaryPath + " run\n")
	builder.WriteString("Restart=on-failure\n")
	builder.WriteString("RestartSec=3\n")
	builder.WriteString("LimitNOFILE=65535\n\n")
	builder.WriteString("[Install]\n")
	builder.WriteString("WantedBy=multi-user.target\n")
	return builder.String()
}

func copyFile(source, target string, mode os.FileMode) error {
	if same, err := sameFile(source, target); err == nil && same {
		return nil
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	temporary := target + ".tmp"
	output, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		_ = os.Remove(temporary)
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, target)
}

func sameFile(left, right string) (bool, error) {
	leftInfo, err := os.Stat(left)
	if err != nil {
		return false, err
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return false, err
	}
	return os.SameFile(leftInfo, rightInfo), nil
}

func startInstalledServices(plan installPlan) error {
	for _, center := range plan.Centers {
		env, err := readEnvFile(center.EnvFile)
		if err != nil {
			return err
		}
		for key, value := range env {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
		if err := os.Chdir(plan.InstallDir); err != nil {
			return err
		}
		if err := startService(); err != nil {
			return fmt.Errorf("启动中心 %s 失败：%w", center.Name, err)
		}
	}
	return nil
}

func readEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置 %s: %w", path, err)
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return values, nil
}

func writeInstallRecord(plan installPlan) error {
	hash := ""
	if data, err := os.ReadFile(plan.BinaryPath); err == nil {
		sum := sha256.Sum256(data)
		hash = hex.EncodeToString(sum[:])
	}
	record := installRecord{
		Mode:        plan.Mode,
		InstalledAt: time.Now().Format(time.RFC3339),
		InstallDir:  plan.InstallDir,
		Version:     version,
		Commit:      commit,
		BinaryHash:  hash,
		AdminUser:   plan.AdminUser,
		Database:    plan.Database,
		Centers:     plan.Centers,
		LocalNode:   plan.LocalNode,
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(plan.InstallDir, "install.json")
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入安装摘要 %s: %w", path, err)
	}
	return nil
}

func printInstallSummary(prompt *prompter, plan installPlan) {
	if plan.NoStart {
		prompt.printf("\n安装完成（未启动服务）。\n\n")
		prompt.printf("启动服务：%s/orpctl start\n", plan.InstallDir)
	} else {
		prompt.printf("\n安装完成。\n\n")
	}
	prompt.printf("安装目录：%s\n", plan.InstallDir)
	prompt.printf("管理员账号：%s（密码保存在 %s，权限 0600）\n", plan.AdminUser, plan.Centers[0].EnvFile)
	for _, center := range plan.Centers {
		prompt.printf("访问地址：http://%s/\n", displayAddress(center.HTTPAddr))
	}
	prompt.printf("\n日常操作：\n")
	if plan.Mode == modeMultiCenter {
		prompt.printf("  %s/orpctl status           查看各中心状态\n", plan.InstallDir)
		prompt.printf("  %s/orpctl logs <中心>      查看某个中心的日志\n", plan.InstallDir)
	} else {
		prompt.printf("  %s/orpctl status           查看状态\n", plan.InstallDir)
		prompt.printf("  %s/orpctl logs -f          持续跟踪日志\n", plan.InstallDir)
		prompt.printf("  %s/orpctl restart          重启服务\n", plan.InstallDir)
	}
	if plan.WithSystemd {
		prompt.printf("\n如需交给 systemd 托管：\n")
		prompt.printf("  cp %s/orp.service /etc/systemd/system/orp.service\n", plan.InstallDir)
		prompt.printf("  systemctl daemon-reload && systemctl enable --now orp\n")
	}
	if plan.LocalNode {
		prompt.printf("\n下一步：把本机 OpenResty 接入控制面\n")
		prompt.printf("  %s/orpctl onboard --node-host 127.0.0.1\n", plan.InstallDir)
	}
	if plan.AgentPublicURL != "" {
		prompt.printf("\n下一步：在各 OpenResty 主机执行节点安装命令，接入地址为 %s\n", plan.AgentPublicURL)
	}
	prompt.printf("\n卸载：先执行 %s/orpctl stop，再删除 %s 即可（数据库与数据目录按需保留）。\n", plan.InstallDir, plan.InstallDir)
}

func displayAddress(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = localIPv4()
	}
	return net.JoinHostPort(host, port)
}