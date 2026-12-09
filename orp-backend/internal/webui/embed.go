package webui

import (
	"bytes"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// static contains the source placeholder and the generated frontend under
// static/dist when the release build script runs.
//
//go:embed all:static
var static embed.FS

// Handler serves the embedded frontend and falls back to index.html for
// client-side routes. Unknown API paths remain 404 responses.
//
// 省级地图数据有 3000+ 个 GeoJSON（约 65MB），打进二进制会让每次构建都背上这份体积。
// 设置 ORP_MAPS_DIR 后，`/maps/` 下磁盘存在的文件直接读磁盘，其余仍走内嵌资源。
func Handler() http.Handler {
	return HandlerWithMaps(os.Getenv("ORP_MAPS_DIR"))
}

// HandlerWithMaps 同 Handler，但允许把地图数据放在 mapsDir 指向的目录里。
func HandlerWithMaps(mapsDir string) http.Handler {
	root, err := fs.Sub(static, "static")
	if err != nil {
		return http.NotFoundHandler()
	}
	frontend := root
	if built, err := fs.Sub(root, "dist"); err == nil {
		if _, err := fs.Stat(built, "index.html"); err == nil {
			frontend = built
		}
	}
	files := http.FileServer(http.FS(frontend))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		// index.html 是入口清单，必须每次回源，否则浏览器会缓存旧的构建引用，
		// 指向已被替换掉的 chunk，表现为路由全 404 或页面空白。
		if name == "index.html" {
			w.Header().Set("Cache-Control", "no-store")
		}
		if serveMapFromDisk(w, r, mapsDir, name) {
			return
		}
		if file, err := frontend.Open(name); err == nil {
			_ = file.Close()
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		index, err := frontend.Open("index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer index.Close()
		content, err := io.ReadAll(index)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		info, err := index.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "index.html", info.ModTime(), bytes.NewReader(content))
	})
}

// serveMapFromDisk 只接管 maps/ 前缀且磁盘上确实存在的普通文件；路径做
// 归一化后再拼接，避免 ../ 穿越到数据目录之外。
func serveMapFromDisk(w http.ResponseWriter, r *http.Request, mapsDir, name string) bool {
	if mapsDir == "" || !strings.HasPrefix(name, "maps/") {
		return false
	}
	clean := path.Clean("/" + strings.TrimPrefix(name, "maps/"))
	if clean == "/" {
		return false
	}
	filePath := filepath.Join(mapsDir, filepath.FromSlash(clean))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, filePath)
	return true
}
