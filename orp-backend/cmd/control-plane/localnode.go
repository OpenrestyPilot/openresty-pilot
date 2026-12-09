package main

import (
	"fmt"
	"strconv"
	"strings"

	"net.daoke/orp-backend/internal/config"
	"net.daoke/orp-backend/internal/store"
)

// 本文件实现 `orp local-node`：把本机登记到「节点实例」。
// 单机版安装会自动登记一次，已装机器或从旧版本升级上来的实例用它补齐。

const localNodeUsage = `用法：orp local-node [register] [选项]

把本机登记为本机节点（默认中心 + 一条节点记录），重复执行不会重复登记。

选项：
  --center-code=code     所属中心标识，默认 default
  --center-name=name     所属中心名称，默认 默认中心
  --node-name=name       节点名称，默认 本机节点
  --host=host            节点主机地址，默认本机 IPv4
  --service-port=port    OpenResty 服务端口，默认 80
  --agent-url=url        Agent 接入地址，默认 http://<host>:18080
`

func runLocalNodeCommand(args []string) error {
	spec := defaultLocalNodeSpec(centerPlan{Slug: "default", Name: "默认中心"})

	next := func(index *int) (string, bool) {
		if *index+1 >= len(args) {
			return "", false
		}
		*index++
		return args[*index], true
	}
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-h" || args[i] == "--help":
			fmt.Print(localNodeUsage)
			return nil
		case args[i] == "register":
			// 默认动作，兼容显式子命令写法
		case args[i] == "--center-code" || args[i] == "--center-name" || args[i] == "--node-name" ||
			args[i] == "--host" || args[i] == "--service-port" || args[i] == "--agent-url":
			value, ok := next(&i)
			if !ok {
				return fmt.Errorf("%s 缺少取值", args[i-1])
			}
			if err := applyLocalNodeOption(&spec, args[i-1], value); err != nil {
				return err
			}
		case strings.HasPrefix(args[i], "--"):
			key, value, found := strings.Cut(strings.TrimPrefix(args[i], "--"), "=")
			if !found {
				return fmt.Errorf("未知参数 %q，可用 `orp local-node --help` 查看用法", args[i])
			}
			if err := applyLocalNodeOption(&spec, "--"+key, value); err != nil {
				return err
			}
		default:
			return fmt.Errorf("未知参数 %q，可用 `orp local-node --help` 查看用法", args[i])
		}
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	database, err := store.Open(cfg.MySQLDSN)
	if err != nil {
		return fmt.Errorf("连接 MySQL：%w", err)
	}
	defer func() { _ = database.Close() }()

	if err := seedLocalNode(database, spec); err != nil {
		return err
	}
	fmt.Printf("已登记本机节点：%s（%s:%d，中心 %s）\n", spec.NodeName, spec.Host, spec.ServicePort, spec.CenterName)
	return nil
}

func applyLocalNodeOption(spec *localNodeSpec, key, value string) error {
	value = strings.TrimSpace(value)
	switch key {
	case "--center-code":
		spec.CenterCode = value
	case "--center-name":
		spec.CenterName = value
	case "--node-name":
		spec.NodeName = value
	case "--host":
		spec.Host = value
	case "--agent-url":
		spec.ControlAPIURL = value
	case "--service-port":
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("--service-port 必须是 1-65535 之间的端口")
		}
		spec.ServicePort = port
	default:
		return fmt.Errorf("未知参数 %q，可用 `orp local-node --help` 查看用法", key)
	}
	return nil
}