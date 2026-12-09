package nginximport

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	maxIncludeDepth = 16
	maxIncludeFiles = 512
	maxConfigBytes  = 8 << 20
)

// Discover 枚举本机所有 nginx/openresty master 进程（含容器内运行的实例）。
// 只读取 /proc 与配置文件，不执行目标二进制。
func Discover() ([]Instance, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("读取 /proc: %w", err)
	}
	instances := []Instance{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		if instance, ok := inspect(pid); ok {
			instances = append(instances, instance)
		}
	}
	sort.Slice(instances, func(i, j int) bool { return instances[i].PID < instances[j].PID })
	return instances, nil
}

// Load 重新读取单个进程的实例信息（接管时使用，避免信任客户端传来的配置）。
func Load(pid int) (Instance, error) {
	instance, ok := inspect(pid)
	if !ok {
		return Instance{}, errors.New("进程不存在或不是 nginx master 进程")
	}
	if instance.LoadError != "" {
		return instance, errors.New(instance.LoadError)
	}
	return instance, nil
}

func inspect(pid int) (Instance, bool) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil || len(raw) == 0 {
		return Instance{}, false
	}
	parts := strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
	if len(parts) == 0 {
		return Instance{}, false
	}
	title := parts[0]
	if !strings.Contains(title, "master process") {
		return Instance{}, false
	}
	// 容器内的 master 进程通常不允许读取 /proc/<pid>/exe（ptrace 限制）。
	// 以 cmdline 里的进程标题判定二进制，读不到 exe 也不影响发现。
	fields := strings.Fields(strings.TrimPrefix(title, "nginx: master process"))
	binary := ""
	if len(fields) > 0 {
		binary = fields[0]
	}
	exePath, exeErr := filepath.EvalSymlinks(fmt.Sprintf("/proc/%d/exe", pid))
	if binary == "" && exeErr == nil {
		binary = exePath
	}
	exeName := filepath.Base(binary)
	if exeName != "nginx" && exeName != "openresty" {
		return Instance{}, false
	}
	root := fmt.Sprintf("/proc/%d/root", pid)

	args := []string{}
	if len(fields) > 1 {
		args = append(args, fields[1:]...)
	}
	args = append(args, parts[1:]...)

	instance := Instance{
		PID:         pid,
		Binary:      binary,
		ListenPorts: []int{},
	}
	instance.PPID = parentPID(pid)

	confArg, prefixArg := "", ""
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "-c":
			if index+1 < len(args) {
				confArg = args[index+1]
				index++
			}
		case "-p":
			if index+1 < len(args) {
				prefixArg = args[index+1]
				index++
			}
		}
	}
	prefix := strings.TrimSpace(prefixArg)
	if prefix == "" {
		prefix = guessPrefix(instance.Binary)
	}
	instance.Prefix = prefix

	conf := strings.TrimSpace(confArg)
	if conf == "" {
		conf = detectDefaultConf(root, prefix)
	} else if !filepath.IsAbs(conf) {
		conf = filepath.Join(prefix, conf)
	}
	instance.Conf = conf
	instance.Name = displayName(pid, instance, root)
	instance.Container = containerID(pid, root)
	instance.Ours = strings.Contains(conf, "/etc/openresty/generated")
	instance.Key = instanceKey(instance.Binary, conf)
	instance.Version = nginxVersion(pid, root, instance.Binary)

	if conf == "" {
		instance.LoadError = "未能定位 nginx 配置文件"
		return instance, true
	}
	hostConf := filepath.Join(root, strings.TrimPrefix(conf, "/"))
	if _, err := os.Stat(hostConf); err != nil {
		instance.LoadError = "配置文件不可读：" + conf
		return instance, true
	}
	text, files, err := readConfigTree(root, hostConf)
	if err != nil {
		instance.LoadError = "读取配置失败：" + err.Error()
		return instance, true
	}
	instance.ConfigBytes = len(text)
	instance.Files = len(files)
	plan := Parse(text)
	plan.Files = files
	instance.Plan = plan
	instance.ServerCount = len(plan.Servers)
	instance.UpstreamCount = len(plan.Upstreams)
	instance.Unsupported = len(plan.Unsupported)
	for _, server := range plan.Servers {
		for _, port := range server.ListenPorts {
			if !containsInt(instance.ListenPorts, port) {
				instance.ListenPorts = append(instance.ListenPorts, port)
			}
		}
	}
	sort.Ints(instance.ListenPorts)
	if instance.Container == "" && len(instance.ListenPorts) > 0 {
		instance.Name = "本机 nginx · " + portsText(instance.ListenPorts)
	}
	return instance, true
}

func guessPrefix(binary string) string {
	cleaned := filepath.Clean(binary)
	switch {
	case strings.HasSuffix(cleaned, "/sbin/nginx"):
		return strings.TrimSuffix(cleaned, "/sbin/nginx")
	case strings.HasSuffix(cleaned, "/bin/openresty"):
		return strings.TrimSuffix(cleaned, "/bin/openresty")
	case strings.HasSuffix(cleaned, "/nginx/sbin/nginx"):
		return strings.TrimSuffix(cleaned, "/sbin/nginx")
	}
	return ""
}

func detectDefaultConf(root, prefix string) string {
	candidates := []string{}
	if prefix != "" {
		candidates = append(candidates, filepath.Join(prefix, "conf", "nginx.conf"))
	}
	candidates = append(candidates,
		"/usr/local/openresty/nginx/conf/nginx.conf",
		"/etc/nginx/nginx.conf",
		"/usr/local/nginx/conf/nginx.conf",
		"/opt/nginx/conf/nginx.conf",
	)
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(candidate, "/"))); err == nil {
			return candidate
		}
	}
	return ""
}

func displayName(pid int, instance Instance, root string) string {
	if container := containerID(pid, root); container != "" {
		return "容器 " + container[:min(len(container), 12)] + " · nginx"
	}
	if instance.HowManyPorts() > 0 {
		return fmt.Sprintf("本机 nginx · %s", portsText(instance.ListenPorts))
	}
	return fmt.Sprintf("本机 nginx · pid %d", instance.PID)
}

// HowManyPorts 供展示名在端口已知时复用，避免列表阶段出现空端口。
func (i Instance) HowManyPorts() int { return len(i.ListenPorts) }

func portsText(ports []int) string {
	values := make([]string, 0, len(ports))
	for _, port := range ports {
		values = append(values, strconv.Itoa(port))
	}
	return ":" + strings.Join(values, ",")
}

func containerID(pid int, root string) string {
	if _, err := os.Stat(filepath.Join(root, ".dockerenv")); err != nil {
		if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid)); err == nil {
			if !strings.Contains(string(data), "docker") && !strings.Contains(string(data), "containerd") {
				return ""
			}
		} else {
			return ""
		}
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Split(line, "/")
		for index := len(fields) - 1; index >= 0; index-- {
			value := fields[index]
			if len(value) == 64 && isHex(value) {
				return value
			}
			if strings.HasPrefix(value, "docker-") && strings.HasSuffix(value, ".scope") {
				id := strings.TrimSuffix(strings.TrimPrefix(value, "docker-"), ".scope")
				if len(id) >= 12 {
					return id
				}
			}
		}
	}
	return ""
}

func isHex(value string) bool {
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
			return false
		}
	}
	return true
}

func parentPID(pid int) int {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) < 4 {
		return 0
	}
	value, err := strconv.Atoi(fields[3])
	if err != nil {
		return 0
	}
	return value
}

func nginxVersion(pid int, root, binary string) string {
	// 不执行目标二进制：优先从进程环境里的容器镜像标签无法可靠取得，直接留空。
	// 宿主上运行的实例可以读同目录的版本文件；读不到就不展示。
	for _, candidate := range []string{"nginx.version", "version"} {
		if binary == "" {
			break
		}
		path := filepath.Join(root, strings.TrimPrefix(filepath.Dir(binary), "/"), candidate)
		if data, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

func instanceKey(binary, conf string) string {
	sum := sha256.Sum256([]byte(binary + "|" + conf))
	return hex.EncodeToString(sum[:])[:16]
}

// readConfigTree 读取主配置并递归展开 include，返回带文件标记的完整文本。
func readConfigTree(root, hostConf string) (string, []string, error) {
	var builder strings.Builder
	files := []string{}
	total := 0
	var walk func(hostPath string, depth int) error
	walk = func(hostPath string, depth int) error {
		if depth > maxIncludeDepth {
			return errors.New("include 嵌套过深")
		}
		if len(files) >= maxIncludeFiles {
			return errors.New("include 文件数量超限")
		}
		data, err := os.ReadFile(hostPath)
		if err != nil {
			return err
		}
		if total+len(data) > maxConfigBytes {
			return errors.New("配置总大小超限")
		}
		total += len(data)
		files = append(files, strings.TrimPrefix(hostPath, root))
		builder.WriteString("# configuration file " + strings.TrimPrefix(hostPath, root) + ":\n")
		scanner := strings.Split(string(data), "\n")
		for _, line := range scanner {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "include ") && strings.HasSuffix(trim, ";") {
				pattern := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trim, "include"), ";"))
				resolved := pattern
				if !filepath.IsAbs(resolved) {
					resolved = filepath.Join(filepath.Dir(strings.TrimPrefix(hostPath, root)), resolved)
				}
				hostPattern := filepath.Join(root, strings.TrimPrefix(resolved, "/"))
				matches, globErr := filepath.Glob(hostPattern)
				if globErr != nil {
					builder.WriteString("# include " + pattern + ": " + globErr.Error() + "\n")
					continue
				}
				if len(matches) == 0 {
					builder.WriteString("# include " + pattern + ": not found\n")
					continue
				}
				sort.Strings(matches)
				for _, match := range matches {
					if err := walk(match, depth+1); err != nil {
						builder.WriteString("# include " + pattern + ": " + err.Error() + "\n")
					}
				}
				continue
			}
			builder.WriteString(line + "\n")
		}
		return nil
	}
	if err := walk(hostConf, 0); err != nil {
		return "", nil, err
	}
	return builder.String(), files, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
