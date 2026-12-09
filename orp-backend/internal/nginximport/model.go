package nginximport

// 本包负责发现本机运行的 nginx/openresty 实例，并把它现有的配置文件读成
// 平台可以映射的资源模型。整个流程只读：不执行目标 nginx 二进制、不写
// 目标配置、不 reload，接管后的运行配置切换仍走平台的发布链路。

// Instance 描述一个发现到的 nginx master 进程。
type Instance struct {
	PID           int    `json:"pid"`
	PPID          int    `json:"ppid"`
	Name          string `json:"name"`
	Binary        string `json:"binary"`
	Conf          string `json:"conf"`
	Prefix        string `json:"prefix"`
	Container     string `json:"container,omitempty"`
	Version       string `json:"version,omitempty"`
	Ours          bool   `json:"ours"`
	Key           string `json:"key"`
	ListenPorts   []int  `json:"listenPorts"`
	ServerCount   int    `json:"serverCount"`
	UpstreamCount int    `json:"upstreamCount"`
	Unsupported   int    `json:"unsupportedCount"`
	ConfigBytes   int    `json:"configBytes"`
	Files         int    `json:"files"`
	LoadError     string `json:"loadError,omitempty"`

	// Plan 只在接管时填充，列表接口不返回完整计划。
	Plan *Plan `json:"-"`
}

// Plan 是从配置文本解析出的可映射资源。
type Plan struct {
	Upstreams   []Upstream    `json:"upstreams"`
	Servers     []Server      `json:"servers"`
	Unsupported []Unsupported `json:"unsupported"`
	Files       []string      `json:"files"`
}

type Upstream struct {
	Name    string   `json:"name"`
	Targets []Target `json:"targets"`
}

type Target struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Weight int    `json:"weight"`
	Backup bool   `json:"backup"`
}

type Server struct {
	ListenPorts []int      `json:"listenPorts"`
	Names       []string   `json:"names"`
	TLS         bool       `json:"tls"`
	Locations   []Location `json:"locations"`
}

type Location struct {
	Path      string `json:"path"`
	Modifier  string `json:"modifier,omitempty"`
	ProxyPass string `json:"proxyPass,omitempty"`
	Root      string `json:"root,omitempty"`
	Alias     string `json:"alias,omitempty"`
	Return    string `json:"return,omitempty"`
}

type Unsupported struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Directive string `json:"directive"`
	Reason    string `json:"reason"`
}
