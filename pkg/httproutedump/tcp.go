package httproutedump

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func (st *parserState) dumpTCPMuxRoutes() ([]Route, error) {
	handlers, routes, importDirs, err := st.parseTCPMuxRoutes()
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

func (st *parserState) parseTCPMuxRoutes() (map[string]handlerInfo, []routeDecl, []string, error) {
	handlers := map[string]handlerInfo{}
	importDirs := map[string]bool{}
	var routes []routeDecl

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
					routes = append(routes, extractTCPMuxRoutesFromBody(fd.Body, fset, comments, imports)...)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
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

func extractTCPMuxRoutesFromBody(body *ast.BlockStmt, fset *token.FileSet, comments map[int]string, imports map[string]string) []routeDecl {
	var out []routeDecl
	ast.Inspect(body, func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok || len(ce.Args) < 3 {
			return true
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Add" {
			return true
		}
		messageID := messageIDExpr(ce.Args[0])
		requestType := requestTypeFromArg(ce.Args[1], imports)
		handler := handlerName(ce.Args[2])
		if messageID == "" || requestType == "" || handler == "" {
			return true
		}
		out = append(out, routeDecl{
			Method:  "MESSAGE_ID",
			Path:    messageID,
			Handler: handler,
			Title:   routeLineTitle(ce, fset, comments),
			Request: requestType,
			Proto:   "TCP",
		})
		return true
	})
	return out
}

func messageIDExpr(e ast.Expr) string {
	for {
		ce, ok := e.(*ast.CallExpr)
		if !ok || len(ce.Args) != 1 {
			break
		}
		if fun, ok := ce.Fun.(*ast.Ident); ok && strings.HasPrefix(fun.Name, "int") {
			e = ce.Args[0]
			continue
		}
		break
	}
	return exprSummary(e)
}

func requestTypeFromArg(e ast.Expr, imports map[string]string) string {
	return strings.TrimPrefix(typeFromValue(e, imports), "*")
}
