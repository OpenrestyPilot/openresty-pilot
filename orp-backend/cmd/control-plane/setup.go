package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"net.daoke/orp-backend/internal/nginximport"
)

// 本文件实现浏览器安装向导（`orp setup`）。
//
// 与 `orp install` 共用同一套安装计划与执行逻辑：
//   - 终端安装器：回答命令行问题 → installPlan → executeInstallPlan
//   - 浏览器向导：提交表单 JSON → installPlan → executeInstallPlan
//
// 向导默认只监听 127.0.0.1，避免未安装状态下被外部直接访问；需要远程访问时
// 用 `--addr` 显式放开，或通过 SSH 隧道转发。

//go:embed setup.html
var setupPage []byte

type setupRequest struct {
	Mode          string   `json:"mode"`
	InstallDir    string   `json:"install_dir"`
	Port          int      `json:"port"`
	DBProvider    string   `json:"db_provider"`
	DBHost        string   `json:"db_host"`
	DBPort        int      `json:"db_port"`
	DBUser        string   `json:"db_user"`
	DBPassword    string   `json:"db_password"`
	DBName        string   `json:"db_name"`
	DBRootPwd     string   `json:"db_root_password"`
	DBImage       string   `json:"db_image"`
	AdminUser     string   `json:"admin_user"`
	AdminPassword string   `json:"admin_password"`
	DataKey       string   `json:"data_key"`
	Centers       []string `json:"centers"`
	AgentURL      string   `json:"agent_url"`
	RedisAddr     string   `json:"redis_addr"`
	RedisPassword string   `json:"redis_password"`
	NoStart       bool     `json:"no_start"`
	NginxPIDs     []int    `json:"nginx_pids"`
}

type setupStatusPayload struct {
	Installed   bool   `json:"installed"`
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	DefaultDir  string `json:"default_dir"`
	DefaultPort int    `json:"default_port"`
	Systemd     bool   `json:"systemd"`
	InstallDir  string `json:"install_dir,omitempty"`
	Mode        string `json:"mode,omitempty"`
}

type setupResultPayload struct {
	OK         bool     `json:"ok"`
	Message    string   `json:"message,omitempty"`
	AdminUser  string   `json:"admin_user,omitempty"`
	EnvFile    string   `json:"env_file,omitempty"`
	InstallDir string   `json:"install_dir,omitempty"`
	Addresses  []string `json:"addresses,omitempty"`
	Centers    []string `json:"centers,omitempty"`
	Takeover   []string `json:"takeover,omitempty"`
}

func runSetupCommand(args []string) error {
	address := "127.0.0.1:8081"
	force := false
	for _, arg := range args {
		switch {
		case arg == "--force":
			force = true
		case arg == "help" || arg == "--help" || arg == "-h":
			fmt.Print(`用法：orp setup [参数]

启动浏览器安装向导（仅在尚未安装时可用）。

参数：
  --addr=地址     向导监听地址，默认 127.0.0.1:8081
                  需要远程访问时改为 0.0.0.0:8081，并确保网络可达

说明：
  向导完成安装后会直接启动服务；装完后可关闭向导（Ctrl+C），
  已启动的服务由 <安装目录>/orpctl 管理。
`)
			return nil
		case strings.HasPrefix(arg, "--addr="):
			address = strings.TrimPrefix(arg, "--addr=")
		default:
			return fmt.Errorf("未知参数 %q。用法：orp setup [--addr=地址]", arg)
		}
	}

	handler := newSetupHandler()
	// 已安装的机器不再打开安装向导，避免安装端口长期可达。
	if record := installedRecord(); record != nil && !force {
		return fmt.Errorf("检测到该机器已完成安装（%s）；如需重新安装，请先卸载旧实例或使用 orp setup --force", record.InstallDir)
	}
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Printf("ORP 安装向导 %s\n\n", version)
	fmt.Printf("请用浏览器打开：http://%s/\n", displayAddress(address))
	fmt.Printf("（默认只监听本机；远程访问请用 SSH 隧道或 --addr=0.0.0.0:端口）\n\n")
	fmt.Printf("安装完成后可回车关闭向导，已启动的服务不受影响。\n\n")
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("启动安装向导: %w", err)
	}
	return nil
}

func newSetupHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/setup/status", handleSetupStatus)
	mux.HandleFunc("GET /api/setup/nginx-instances", handleSetupNginxInstances)
	mux.HandleFunc("POST /api/setup/install", handleSetupInstall)
	mux.HandleFunc("GET /", handleSetupPage)
	return mux
}

// installedRecord 返回当前机器的安装记录；未安装时返回 nil。
func installedRecord() *installRecord {
	for _, dir := range []string{"/opt/orp", filepath.Join(os.Getenv("HOME"), "orp")} {
		path := filepath.Join(dir, "install.json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var record installRecord
		if err := json.Unmarshal(data, &record); err != nil {
			continue
		}
		return &record
	}
	return nil
}

func handleSetupPage(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/" {
		http.NotFound(writer, request)
		return
	}
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = writer.Write(setupPage)
}

func handleSetupStatus(writer http.ResponseWriter, _ *http.Request) {
	payload := setupStatusPayload{
		Installed:   false,
		Version:     version,
		Commit:      commit,
		DefaultDir:  defaultInstallDir(),
		DefaultPort: defaultInstallPort(),
		Systemd:     systemdAvailable(),
	}
	if record := installedRecord(); record != nil {
		payload.Installed = true
		payload.InstallDir = record.InstallDir
		payload.Mode = string(record.Mode)
	}
	writeJSON(writer, http.StatusOK, payload)
}

func handleSetupInstall(writer http.ResponseWriter, request *http.Request) {
	if record := installedRecord(); record != nil {
		writeJSON(writer, http.StatusConflict, setupResultPayload{
			OK:      false,
			Message: fmt.Sprintf("该机器已安装（%s），请用 %s/orpctl 管理；如需重装请使用 orp install --force", record.InstallDir, record.InstallDir),
		})
		return
	}
	limited := http.MaxBytesReader(writer, request.Body, 1<<20)
	defer limited.Close()
	var payload setupRequest
	if err := json.NewDecoder(limited).Decode(&payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, setupResultPayload{OK: false, Message: "请求内容无法解析：" + err.Error()})
		return
	}
	options, err := payload.toOptions()
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, setupResultPayload{OK: false, Message: err.Error()})
		return
	}

	prompt := newInstallPrompter(options)
	plan, err := buildInstallPlan(prompt, options)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, setupResultPayload{OK: false, Message: err.Error()})
		return
	}
	if err := executeInstallPlan(prompt, plan); err != nil {
		writeJSON(writer, http.StatusInternalServerError, setupResultPayload{OK: false, Message: err.Error()})
		return
	}

	result := setupResultPayload{
		OK:         true,
		Message:    "安装完成，服务已启动",
		AdminUser:  plan.AdminUser,
		InstallDir: plan.InstallDir,
	}
	if len(payload.NginxPIDs) > 0 {
		notes, takeoverErr := takeoverAfterInstall(plan, payload.NginxPIDs)
		result.Takeover = notes
		if takeoverErr != nil {
			result.Message = "安装完成，服务已启动；接管本机 Nginx 未完成：" + takeoverErr.Error()
		} else {
			result.Message = "安装完成，服务已启动，已接管所选 Nginx 实例"
		}
	}
	if len(plan.Centers) > 0 {
		result.EnvFile = plan.Centers[0].EnvFile
	}
	for _, center := range plan.Centers {
		result.Centers = append(result.Centers, center.Name)
		result.Addresses = append(result.Addresses, "http://"+displayAddress(center.HTTPAddr)+"/")
	}
	writeJSON(writer, http.StatusOK, result)
	// 安装完成后向导使命结束：等响应刷出后退出进程，安装端口随之释放。
	go func() {
		time.Sleep(800 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "安装已完成，安装向导退出。")
		os.Exit(0)
	}()
}

func (p setupRequest) toOptions() (installOptions, error) {
	mode := strings.TrimSpace(p.Mode)
	switch mode {
	case "standalone", "cluster", "multi-center":
	case "":
		return installOptions{}, errors.New("请选择部署模式")
	default:
		return installOptions{}, fmt.Errorf("未知的部署模式：%s", mode)
	}
	if strings.TrimSpace(p.AdminPassword) == "" {
		return installOptions{}, errors.New("请填写管理员密码")
	}
	if p.DataKey != "" && len(strings.TrimSpace(p.DataKey)) != 64 {
		return installOptions{}, errors.New("数据密钥必须是 64 位十六进制字符串；留空可自动生成")
	}
	provider := strings.TrimSpace(p.DBProvider)
	if provider == "" {
		if mode == "standalone" {
			provider = dbProviderDocker
		} else {
			provider = dbProviderExternal
		}
	}
	if provider != dbProviderDocker && provider != dbProviderExternal {
		return installOptions{}, errors.New("数据库来源只能是 docker 或 external")
	}
	if provider == dbProviderExternal && strings.TrimSpace(p.DBHost) == "" {
		return installOptions{}, errors.New("请填写 MySQL 主机")
	}
	options := installOptions{
		Dir:           strings.TrimSpace(p.InstallDir),
		Mode:          deployMode(mode),
		AssumeYes:     true,
		Port:          p.Port,
		DBProvider:    provider,
		DBHost:        strings.TrimSpace(p.DBHost),
		DBPort:        p.DBPort,
		DBUser:        strings.TrimSpace(p.DBUser),
		DBPassword:    p.DBPassword,
		DBName:        strings.TrimSpace(p.DBName),
		DBRootPwd:     p.DBRootPwd,
		DBImage:       strings.TrimSpace(p.DBImage),
		AdminUser:     strings.TrimSpace(p.AdminUser),
		AdminPassword: p.AdminPassword,
		DataKey:       strings.TrimSpace(p.DataKey),
		AgentURL:      strings.TrimSpace(p.AgentURL),
		RedisAddr:     strings.TrimSpace(p.RedisAddr),
		RedisPassword: p.RedisPassword,
	}
	for _, name := range p.Centers {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			options.Centers = append(options.Centers, trimmed)
		}
	}
	if mode == "multi-center" && len(options.Centers) == 0 {
		return installOptions{}, errors.New("多中心模式至少需要一个中心名称")
	}
	return options, nil
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

// handleSetupNginxInstances 让安装向导在安装前就能看到本机 nginx 实例。
func handleSetupNginxInstances(writer http.ResponseWriter, _ *http.Request) {
	instances, err := nginximport.Discover()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	items := make([]map[string]any, 0, len(instances))
	for _, instance := range instances {
		items = append(items, map[string]any{
			"pid": instance.PID, "name": instance.Name, "conf": instance.Conf,
			"container": instance.Container, "ours": instance.Ours,
			"listenPorts": instance.ListenPorts, "servers": instance.ServerCount,
			"upstreams": instance.UpstreamCount, "unsupported": instance.Unsupported,
			"loadError": instance.LoadError,
		})
	}
	writeJSON(writer, http.StatusOK, map[string]any{"ok": true, "items": items})
}

// takeoverAfterInstall 用管理员凭据调用控制面的接管接口。安装向导与
// 控制面共用同一套接管实现，避免安装期与运行期行为分叉。
func takeoverAfterInstall(plan installPlan, pids []int) ([]string, error) {
	if len(plan.Centers) == 0 {
		return nil, errors.New("安装计划缺少中心")
	}
	base := "http://" + displayAddress(plan.Centers[0].HTTPAddr)
	client := &http.Client{Timeout: 20 * time.Second}
	token, err := setupLogin(client, base, plan.AdminUser, plan.AdminPassword)
	if err != nil {
		return nil, err
	}
	centerID, err := setupDefaultCenter(client, base, token)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{"pids": pids, "centerId": centerID})
	request, err := http.NewRequest(http.MethodPost, base+"/api/orp/nginx-instances/takeover", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("调用接管接口失败：%w", err)
	}
	defer response.Body.Close()
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Items []struct {
				PID       int      `json:"pid"`
				Name      string   `json:"name"`
				Listeners int      `json:"listeners"`
				Upstreams int      `json:"upstreams"`
				Skipped   []string `json:"skipped"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("解析接管响应失败：%w", err)
	}
	if response.StatusCode != http.StatusOK || payload.Code != 0 {
		return nil, fmt.Errorf("%s", payload.Message)
	}
	notes := []string{}
	for _, item := range payload.Data.Items {
		notes = append(notes, fmt.Sprintf("%s（pid %d）：监听 %d、上游 %d", item.Name, item.PID, item.Listeners, item.Upstreams))
	}
	return notes, nil
}

func setupLogin(client *http.Client, base, user, password string) (string, error) {
	body, _ := json.Marshal(map[string]string{"username": user, "password": password})
	response, err := client.Post(base+"/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("登录控制面失败：%w", err)
	}
	defer response.Body.Close()
	var payload struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("解析登录响应失败：%w", err)
	}
	if payload.Data.Token == "" {
		return "", errors.New("登录控制面失败：未取得访问令牌")
	}
	return payload.Data.Token, nil
}

func setupDefaultCenter(client *http.Client, base, token string) (int64, error) {
	request, err := http.NewRequest(http.MethodGet, base+"/api/orp/centers", nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("读取中心失败：%w", err)
	}
	defer response.Body.Close()
	var payload struct {
		Data struct {
			Items []struct {
				ID   int64  `json:"id"`
				Code string `json:"code"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return 0, fmt.Errorf("解析中心响应失败：%w", err)
	}
	for _, center := range payload.Data.Items {
		if center.Code == "default" {
			return center.ID, nil
		}
	}
	if len(payload.Data.Items) > 0 {
		return payload.Data.Items[0].ID, nil
	}
	return 0, errors.New("没有可用中心")
}
