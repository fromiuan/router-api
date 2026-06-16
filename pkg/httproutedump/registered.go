package httproutedump

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func (st *parserState) dumpRegisteredControllerRoutes(appFile, controllerDir string) ([]Route, error) {
	// controller.Options 里的 MainHttp/ExtraHttp 等字段指向具体 controller 类型。
	// 这里先建立字段名到接收者类型的映射，便于把 opts.MainHttp.RegisterX
	// 匹配到 controller/http/*.go 中对应的接收者方法。
	receiverMap := st.parseOptionsReceiverMap()
	prefixes, err := parseRegisterPrefixes(appFile, receiverMap)
	if err != nil {
		return nil, err
	}

	routesByRegister, handlers, importDirs, err := st.parseController(controllerDir)
	if err != nil {
		return nil, err
	}
	for _, dir := range importDirs {
		st.loadStructsFromDir(dir)
	}

	routesByRegister = expandNestedRegisters(routesByRegister)

	var routes []Route
	for key, decls := range routesByRegister {
		prefix, ok := prefixes[key]
		if !ok {
			continue
		}
		for _, d := range decls {
			routes = append(routes, st.buildRoute(d, joinPath(prefix, d.Path), handlers[d.Handler]))
		}
	}
	return routes, nil
}

func parseRegisterPrefixes(file string, receiverMap map[string]string) (map[registerKey]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		return nil, err
	}
	vars := map[string]string{}
	out := map[registerKey]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if ok {
			for i, rhs := range as.Rhs {
				if len(as.Lhs) <= i {
					continue
				}
				prefix, ok := groupPrefix(rhs)
				if !ok {
					continue
				}
				if id, ok := as.Lhs[i].(*ast.Ident); ok {
					vars[id.Name] = prefix
				}
			}
		}
		ce, ok := n.(*ast.CallExpr)
		if !ok || len(ce.Args) != 1 {
			return true
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok || !strings.HasPrefix(sel.Sel.Name, "Register") {
			return true
		}
		if p, ok := prefixArg(ce.Args[0], vars); ok {
			if recv := receiverTypeFromCall(sel, receiverMap); recv != "" {
				out[registerKey{Receiver: recv, Method: sel.Sel.Name}] = p
			}
		}
		return true
	})
	return out, nil
}

func (st *parserState) parseController(dir string) (map[registerKey][]routeDecl, map[string]handlerInfo, []string, error) {
	routesByRegister := map[registerKey][]routeDecl{}
	handlers := map[string]handlerInfo{}
	importDirs := map[string]bool{}

	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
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
				st.collectStructs(f, "", imports)
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok || fd.Body == nil {
						continue
					}
					name := fd.Name.Name
					if strings.HasPrefix(name, "Register") {
						key := registerKey{Receiver: qualifiedReceiverTypeFromFunc(fd, pkg.Name), Method: name}
						decls := extractRoutesAndNested(fd.Body, key.Receiver, fset, comments)
						routesByRegister[key] = append(routesByRegister[key], decls...)
						if unqualified := receiverTypeFromFunc(fd); unqualified != "" && unqualified != key.Receiver {
							aliasKey := registerKey{Receiver: unqualified, Method: name}
							routesByRegister[aliasKey] = append(routesByRegister[aliasKey], extractRoutesAndNested(fd.Body, unqualified, fset, comments)...)
						}
					} else {
						info := extractHandlerInfo(fd.Body, imports)
						info.Title = cleanDocTitle(fd.Doc, name)
						handlers[name] = info
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}

	var dirs []string
	for d := range importDirs {
		dirs = append(dirs, d)
	}
	return routesByRegister, handlers, dirs, nil
}

func extractRoutesAndNested(body *ast.BlockStmt, receiver string, fset *token.FileSet, comments map[int]string) []routeDecl {
	var out []routeDecl
	ast.Inspect(body, func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if strings.HasPrefix(sel.Sel.Name, "Register") {
			out = append(out, routeDecl{Method: "REGISTER", Handler: receiver + "." + sel.Sel.Name})
			return true
		}
		if len(ce.Args) < 2 {
			return true
		}
		method := strings.ToUpper(sel.Sel.Name)
		switch method {
		case "GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD", "ANY":
		default:
			return true
		}
		path, ok := stringLiteral(ce.Args[0])
		if !ok {
			return true
		}
		if h, ok := ce.Args[1].(*ast.SelectorExpr); ok {
			out = append(out, routeDecl{Method: method, Path: path, Handler: h.Sel.Name, Title: routeLineTitle(ce, fset, comments)})
		}
		return true
	})
	return out
}

func routeLineTitle(ce *ast.CallExpr, fset *token.FileSet, comments map[int]string) string {
	if ce == nil || fset == nil || comments == nil {
		return ""
	}
	if title := strings.TrimSpace(comments[fset.Position(ce.End()).Line]); title != "" {
		return title
	}
	return strings.TrimSpace(comments[fset.Position(ce.Pos()).Line-1])
}

func expandNestedRegisters(in map[registerKey][]routeDecl) map[registerKey][]routeDecl {
	out := map[registerKey][]routeDecl{}
	var expand func(registerKey, map[registerKey]bool) []routeDecl
	expand = func(key registerKey, seen map[registerKey]bool) []routeDecl {
		if seen[key] {
			return nil
		}
		seen[key] = true
		var res []routeDecl
		for _, d := range in[key] {
			if d.Method == "REGISTER" {
				res = append(res, expand(parseRegisterKey(d.Handler, key.Receiver), seen)...)
				continue
			}
			res = append(res, d)
		}
		return res
	}
	for key := range in {
		out[key] = expand(key, map[registerKey]bool{})
	}
	return out
}
