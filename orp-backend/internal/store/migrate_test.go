package store

import (
	"strings"
	"testing"
	"testing/fstest"
)

// migrationFS 构造一个只包含迁移脚本的内存文件系统，用于校验编号规则，
// 不依赖嵌入式资源或真实数据库。
func migrationFS(names ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, name := range names {
		files["migrations/"+name] = &fstest.MapFile{Data: []byte("SELECT 1;")}
	}
	return files
}

func TestLoadMigrationsFromValidation(t *testing.T) {
	tests := []struct {
		name    string
		files   fstest.MapFS
		wantErr string
	}{
		{
			name:  "按版本号升序排列且忽略非 sql 文件",
			files: migrationFS("V10__tenth.sql", "V2__second.sql", "README.md"),
		},
		{
			name:    "同一版本号出现两次时报错并指出两个文件",
			files:   migrationFS("V34__a.sql", "V34__b.sql"),
			wantErr: "duplicate migration version 34: \"V34__a.sql\" and \"V34__b.sql\"",
		},
		{
			name:    "文件名缺少分隔符时报错",
			files:   migrationFS("V34_broken.sql"),
			wantErr: "invalid migration filename",
		},
		{
			name:    "版本号非数字时报错",
			files:   migrationFS("Vx__bad.sql"),
			wantErr: "invalid migration version",
		},
		{
			name:    "版本号为零时报错",
			files:   migrationFS("V0__zero.sql"),
			wantErr: "invalid migration version",
		},
		{
			name:    "没有迁移脚本时报错",
			files:   migrationFS("README.md"),
			wantErr: "no database migrations were embedded",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			items, err := loadMigrationsFrom(test.files)
			if test.wantErr != "" {
				if err == nil {
					t.Fatalf("期望报错 %q，实际成功返回 %d 个迁移", test.wantErr, len(items))
				}
				if !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("期望错误包含 %q，实际为 %q", test.wantErr, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错，实际为 %v", err)
			}
			if len(items) == 0 {
				t.Fatal("应至少返回一个迁移")
			}
			for i := 1; i < len(items); i++ {
				if items[i-1].version >= items[i].version {
					t.Fatalf("迁移未按版本号升序排列：%s 在 %s 之前", items[i-1].versionText, items[i].versionText)
				}
			}
			if items[0].versionText != "2" || items[1].versionText != "10" {
				t.Fatalf("版本号解析结果异常：%s, %s", items[0].versionText, items[1].versionText)
			}
		})
	}
}
