package httproutedump

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func Dump(projectRoot string) (Output, error) {
	return DumpWithOptions(Options{ProjectRoot: projectRoot})
}

// DumpWithOptions 使用指定配置分析一个 Go 服务项目。
func DumpWithOptions(opts Options) (Output, error) {
	projectRoot := filepath.Clean(opts.ProjectRoot)
	st := &parserState{
		projectRoot: projectRoot,
		goSrcRoot:   inferGoSrcRoot(projectRoot),
		modulePath:  readModulePath(projectRoot),
		structs:     map[string]structDef{},
	}

	var routes []Route
	controllerDir := filepath.Join(projectRoot, "internal/server/controller/http")
	appFile := filepath.Join(projectRoot, "internal/server/application/gin_server.go")
	// 部分服务通过 application/gin_server.go 注册 controller 方法。
	// 其他服务会在代码里直接声明 gin 路由，或委托给模块化 router 函数。
	if fileExists(appFile) && dirExists(controllerDir) {
		var err error
		routes, err = st.dumpRegisteredControllerRoutes(appFile, controllerDir)
		if err != nil {
			return Output{}, err
		}
	} else {
		var err error
		routes, err = st.dumpInlineGinRoutes()
		if err != nil {
			return Output{}, err
		}
		if len(routes) == 0 {
			routes, err = st.dumpTCPMuxRoutes()
			if err != nil {
				return Output{}, err
			}
		}
	}

	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path == routes[j].Path {
			return routes[i].Method < routes[j].Method
		}
		return routes[i].Path < routes[j].Path
	})

	return Output{Project: filepath.Base(projectRoot), Routes: routes}, nil
}

// DumpToFile 分析项目并将 JSON 结果写入 outputPath。
func DumpToFile(projectRoot, outputPath string) (Output, error) {
	out, err := Dump(projectRoot)
	if err != nil {
		return Output{}, err
	}
	buf, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return Output{}, err
	}
	if err := os.WriteFile(outputPath, buf, 0o644); err != nil {
		return Output{}, err
	}
	return out, nil
}

func (st *parserState) buildRoute(d routeDecl, path string, h handlerInfo) Route {
	title := strings.TrimSpace(d.Title)
	if title == "" {
		title = strings.TrimSpace(h.Title)
	}
	routePath := cleanPath(path)
	if d.Proto == "TCP" {
		routePath = strings.TrimSpace(path)
	}
	r := Route{
		Method:   d.Method,
		Path:     routePath,
		Handler:  d.Handler,
		Title:    title,
		Protocol: d.Proto,
		Request:  st.typeOutput(firstNonEmpty(d.Request, h.RequestType), ""),
	}
	for _, resp := range h.Responses {
		r.Response = append(r.Response, st.responseOutput(resp))
	}
	return r
}
