package httpapi

import "testing"

func TestNormalizeMountPrefix(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "空值退化为根", input: "", want: "/"},
		{name: "根路径", input: "/", want: "/"},
		{name: "单段", input: "/api", want: "/api"},
		{name: "多段且带尾斜杠", input: "/API/V2/", want: "/api/v2"},
		{name: "缺前导斜杠", input: "api", wantErr: true},
		{name: "含空格", input: "/api v1", wantErr: true},
		{name: "含花括号", input: "/api/{id}", wantErr: true},
		{name: "含美元符", input: "/api/$id", wantErr: true},
		{name: "含分号", input: "/api;x", wantErr: true},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			got, err := normalizeMountPrefix(item.input)
			if item.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("未预期报错: %v", err)
			}
			if got != item.want {
				t.Fatalf("规范化结果不符：期望 %q，实际 %q", item.want, got)
			}
		})
	}
}

func TestOrpNormalizeListenerAddressDefaults(t *testing.T) {
	body := orpDocument{"centerId": float64(1), "port": float64(8080)}
	if err := orpNormalizeListenerAddress(body); err != nil {
		t.Fatalf("未预期报错: %v", err)
	}
	if body["mountPrefix"] != "/" {
		t.Fatalf("挂载前缀应为根路径，实际 %v", body["mountPrefix"])
	}
	if body["mode"] != "protect" {
		t.Fatalf("缺省模式应保持现有拦截行为，实际 %v", body["mode"])
	}
	if body["strictInventory"] != false {
		t.Fatalf("严格名单开关应默认关闭，实际 %v", body["strictInventory"])
	}
	if body["tlsEnabled"] != false {
		t.Fatalf("未引用证书时 TLS 应为关闭，实际 %v", body["tlsEnabled"])
	}
	if body["name"] != "port-8080" {
		t.Fatalf("无域名时应按端口生成名称，实际 %v", body["name"])
	}
}

func TestOrpNormalizeListenerAddressDomainAndTLS(t *testing.T) {
	body := orpDocument{"centerId": float64(1), "port": float64(8443), "domain": " API.Example.com ", "tlsCertId": float64(7), "mode": "Observe", "mountPrefix": "/PAY/"}
	if err := orpNormalizeListenerAddress(body); err != nil {
		t.Fatalf("未预期报错: %v", err)
	}
	if body["domain"] != "api.example.com" {
		t.Fatalf("域名应统一小写并去空格，实际 %v", body["domain"])
	}
	if body["name"] != "api.example.com" {
		t.Fatalf("有域名时应以域名作名称，实际 %v", body["name"])
	}
	if body["tlsEnabled"] != true {
		t.Fatalf("引用证书时 TLS 应默认开启，实际 %v", body["tlsEnabled"])
	}
	if body["mode"] != "observe" {
		t.Fatalf("模式应统一小写，实际 %v", body["mode"])
	}
	if body["mountPrefix"] != "/pay" {
		t.Fatalf("挂载前缀应统一小写并去尾斜杠，实际 %v", body["mountPrefix"])
	}
}

func TestOrpNormalizeListenerAddressRejectsUnknownMode(t *testing.T) {
	body := orpDocument{"centerId": float64(1), "port": float64(8080), "mode": "dry-run"}
	if err := orpNormalizeListenerAddress(body); err == nil {
		t.Fatal("未知模式应当被拒绝")
	}
}

func TestOrpNormalizeListenerAddressExplicitTLSDisabled(t *testing.T) {
	body := orpDocument{"centerId": float64(1), "port": float64(8443), "domain": "api.example.com", "tlsCertId": float64(7), "tlsEnabled": false}
	if err := orpNormalizeListenerAddress(body); err != nil {
		t.Fatalf("未预期报错: %v", err)
	}
	if body["tlsEnabled"] != false {
		t.Fatalf("显式关闭 TLS 时应保留关闭状态，实际 %v", body["tlsEnabled"])
	}
}

func TestOrpNormalizeListenerAddressRejectsBadPrefix(t *testing.T) {
	body := orpDocument{"centerId": float64(1), "port": float64(8080), "mountPrefix": "api"}
	if err := orpNormalizeListenerAddress(body); err == nil {
		t.Fatal("非法挂载前缀应当被拒绝")
	}
}
