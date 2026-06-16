package httproutedump

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func (st *parserState) dumpInlineGinRoutes() ([]Route, error) {
	handlers, routes, importDirs, err := st.parseProjectInline()
	if err != nil {
		return nil, err
	}
	for _, dir := range importDirs {
		st.loadStructsFromDir(dir)
	}
	var out []Route
	for _, d := range routes {
		out = append(out, st.buildRoute(d, d.Path, handlers[d.Handler]))
	}
	return out, nil
}

func (st *parserState) parseProjectInline() (map[string]handlerInfo, []routeDecl, []string, error) {
	handlers := map[string]handlerInfo{}
	importDirs := map[string]bool{}
	var routes []routeDecl
	routesByFunc := map[string][]routeDecl{}
	callsByFunc := map[string][]routerCall{}
	var routerCalls []routerCall

	err := filepath.WalkDir(st.projectRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		fset := token.NewFileSet()
		pkgs, err := parser.ParseDir(fset, path, func(info os.FileInfo) bool {
			return strings.HasSuffix(info.Name(), ".go") && !strings.HasSuffix(info.Name(), "_test.go")
		}, parser.ParseComments)
		if err != nil {
			return nil
		}
		for _, pkg := range pkgs {
			for _, f := range pkg.Files {
				imports := st.importAliases(f)
				comments := lineCommentMap(fset, f)
				for _, dir := range imports {
					importDirs[dir] = true
				}
				st.collectStructs(f, pkg.Name, imports)
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok || fd.Body == nil {
						continue
					}
					info := extractHandlerInfo(fd.Body, imports)
					info.Title = cleanDocTitle(fd.Doc, fd.Name.Name)
					handlers[fd.Name.Name] = info
					initialRouters := routerParamNames(fd)
					// router 辅助函数通常接收 group/router 参数，并基于该参数挂载相对路由。
					// 先把这些函数内的路由单独保存，等调用点提供真实前缀后再展开。
					fnRoutes, fnCalls := extractInlineRoutesAndCallsFromBody(fd.Body, initialRouters, fset, comments)
					if len(initialRouters) == 0 {
						routes = append(routes, fnRoutes...)
						routerCalls = append(routerCalls, fnCalls...)
					}
					routesByFunc[fd.Name.Name] = append(routesByFunc[fd.Name.Name], fnRoutes...)
					callsByFunc[fd.Name.Name] = append(callsByFunc[fd.Name.Name], fnCalls...)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}

	for _, call := range routerCalls {
		// 递归展开嵌套模块路由，并保留每个调用点传入的前缀：
		// root.Group("/a") -> InitB(group) -> group.POST("/b")。
		routes = append(routes, expandInlineFuncRoutes(call.Func, call.Prefix, routesByFunc, callsByFunc, map[string]bool{})...)
	}

	for dir := range importDirs {
		st.parsePackageHandlers(dir, handlers, importDirs)
	}

	var dirs []string
	for d := range importDirs {
		dirs = append(dirs, d)
	}
	return handlers, routes, dirs, nil
}

func expandInlineFuncRoutes(name, prefix string, routesByFunc map[string][]routeDecl, callsByFunc map[string][]routerCall, seen map[string]bool) []routeDecl {
	key := prefix + "|" + name
	if seen[key] {
		return nil
	}
	seen[key] = true
	var out []routeDecl
	for _, r := range routesByFunc[name] {
		r.Path = joinPath(prefix, r.Path)
		out = append(out, r)
	}
	for _, call := range callsByFunc[name] {
		nextPrefix := joinPath(prefix, call.Prefix)
		out = append(out, expandInlineFuncRoutes(call.Func, nextPrefix, routesByFunc, callsByFunc, seen)...)
	}
	return out
}

func (st *parserState) parsePackageHandlers(dir string, handlers map[string]handlerInfo, importDirs map[string]bool) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(info os.FileInfo) bool {
		return strings.HasSuffix(info.Name(), ".go") && !strings.HasSuffix(info.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		return
	}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			imports := st.importAliases(f)
			for _, d := range imports {
				importDirs[d] = true
			}
			st.collectStructs(f, pkg.Name, imports)
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				info := extractHandlerInfo(fd.Body, imports)
				info.Title = cleanDocTitle(fd.Doc, fd.Name.Name)
				handlers[fd.Name.Name] = info
			}
		}
	}
}

func (st *parserState) parseOptionsReceiverMap() map[string]string {
	out := map[string]string{}
	file := filepath.Join(st.projectRoot, "internal/server/controller/controller.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		return out
	}
	imports := st.importAliases(f)
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, sp := range gd.Specs {
			ts, ok := sp.(*ast.TypeSpec)
			if !ok || ts.Name.Name != "Options" {
				continue
			}
			sty, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range sty.Fields.List {
				if len(field.Names) == 0 {
					continue
				}
				t := strings.TrimPrefix(exprType(field.Type, imports), "*")
				t = qualifyImportedTypeName(t, imports)
				for _, name := range field.Names {
					out[name.Name] = t
				}
			}
		}
	}
	return out
}

func qualifyImportedTypeName(t string, imports map[string]string) string {
	parts := strings.SplitN(t, ".", 2)
	if len(parts) != 2 {
		return t
	}
	if dir := imports[parts[0]]; dir != "" {
		return filepath.Base(dir) + "." + parts[1]
	}
	return t
}

func extractInlineRoutes(f *ast.File) []routeDecl {
	routes, _ := extractInlineRoutesAndCalls(f)
	return routes
}

func extractInlineRoutesAndCalls(f *ast.File) ([]routeDecl, []routerCall) {
	var routes []routeDecl
	var calls []routerCall
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		initialRouters := routerParamNames(fd)
		r, c := extractInlineRoutesAndCallsFromBody(fd.Body, initialRouters, nil, nil)
		if len(initialRouters) == 0 {
			routes = append(routes, r...)
		}
		calls = append(calls, c...)
	}
	return routes, calls
}

func extractInlineRoutesAndCallsFromBody(body *ast.BlockStmt, initialRouters map[string]bool, fset *token.FileSet, comments map[int]string) ([]routeDecl, []routerCall) {
	vars := map[string]string{}
	routerVars := map[string]bool{}
	for k, v := range initialRouters {
		routerVars[k] = v
	}
	var out []routeDecl
	var calls []routerCall
	ast.Inspect(body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			for i, rhs := range as.Rhs {
				if len(as.Lhs) <= i {
					continue
				}
				if id, ok := as.Lhs[i].(*ast.Ident); ok && isGinRouterConstructor(rhs) {
					routerVars[id.Name] = true
				}
				prefix, ok := groupPrefixWithVars(rhs, vars)
				if !ok {
					continue
				}
				if id, ok := as.Lhs[i].(*ast.Ident); ok {
					vars[id.Name] = prefix
					routerVars[id.Name] = true
				}
			}
		}

		ce, ok := n.(*ast.CallExpr)
		if !ok || len(ce.Args) < 1 {
			return true
		}
		if fn, ok := ce.Fun.(*ast.Ident); ok && len(ce.Args) == 1 {
			if prefix, ok := routerArgPrefix(ce.Args[0], vars); ok {
				calls = append(calls, routerCall{Prefix: prefix, Func: fn.Name})
			}
			return true
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if len(ce.Args) == 1 && !isHTTPMethod(sel.Sel.Name) {
			if prefix, ok := routerArgPrefix(ce.Args[0], vars); ok {
				calls = append(calls, routerCall{Prefix: prefix, Func: sel.Sel.Name})
			}
			return true
		}
		if !isRouterReceiver(sel.X, routerVars, vars) {
			return true
		}
		method := strings.ToUpper(sel.Sel.Name)
		if !isHTTPMethod(method) {
			return true
		}
		path, ok := stringLiteral(ce.Args[0])
		if !ok {
			return true
		}
		prefix := ""
		if id, ok := sel.X.(*ast.Ident); ok {
			prefix = vars[id.Name]
		}
		// gin 路由声明可能在最终 handler 前带多个中间件。
		// 当前扫描的项目中，最后一个参数才是接口 handler。
		handler := handlerName(ce.Args[len(ce.Args)-1])
		if handler == "" {
			return true
		}
		out = append(out, routeDecl{Method: method, Path: joinPath(prefix, path), Handler: handler, Title: routeLineTitle(ce, fset, comments)})
		return true
	})
	return out, calls
}

func routerParamNames(fd *ast.FuncDecl) map[string]bool {
	out := map[string]bool{}
	if fd.Type.Params == nil {
		return out
	}
	for _, field := range fd.Type.Params.List {
		t := exprType(field.Type, nil)
		for _, name := range field.Names {
			if strings.Contains(t, "gin.") || strings.Contains(t, "IRoutes") || strings.Contains(t, "IRouter") || len(out) == 0 {
				out[name.Name] = true
			}
		}
	}
	return out
}

func isGinRouterConstructor(e ast.Expr) bool {
	ce, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == "gin" && (sel.Sel.Name == "New" || sel.Sel.Name == "Default")
}

func isRouterReceiver(e ast.Expr, routerVars map[string]bool, prefixes map[string]string) bool {
	if id, ok := e.(*ast.Ident); ok {
		return routerVars[id.Name] || prefixes[id.Name] != ""
	}
	return false
}

func isHTTPMethod(method string) bool {
	switch strings.ToUpper(method) {
	case "GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD", "ANY":
		return true
	default:
		return false
	}
}

func routerArgPrefix(e ast.Expr, vars map[string]string) (string, bool) {
	if id, ok := e.(*ast.Ident); ok {
		if p, ok := vars[id.Name]; ok {
			return p, true
		}
		return "", true
	}
	return groupPrefixWithVars(e, vars)
}
