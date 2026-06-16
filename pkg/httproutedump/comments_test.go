package httproutedump

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestRouteTitleUsesLineCommentBeforeHandlerDoc(t *testing.T) {
	src := `package demo

type Controller struct{}
type Group struct{}

func (g *Group) POST(string, func()) {}

func (c *Controller) Register(g *Group) {
	g.POST("/orders", c.QueryOrder) // 查询订单
}

// QueryOrder handler 注释
func (c *Controller) QueryOrder() {}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "demo.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	comments := lineCommentMap(fset, f)

	var route routeDecl
	var handler handlerInfo
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		if fd.Name.Name == "Register" {
			routes := extractRoutesAndNested(fd.Body, "Controller", fset, comments)
			if len(routes) != 1 {
				t.Fatalf("routes len = %d, want 1", len(routes))
			}
			route = routes[0]
		}
		if fd.Name.Name == "QueryOrder" {
			handler.Title = cleanDocTitle(fd.Doc, fd.Name.Name)
		}
	}

	st := &parserState{structs: map[string]structDef{}}
	got := st.buildRoute(route, route.Path, handler)
	if got.Title != "查询订单" {
		t.Fatalf("title = %q, want 查询订单", got.Title)
	}
}

func TestRouteTitleFallsBackToHandlerDoc(t *testing.T) {
	src := `package demo

func Register(r *Router) {
	r.POST("/user", UserInfo)
}

// UserInfo 查询用户信息
func UserInfo() {}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "demo.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	comments := lineCommentMap(fset, f)

	var route routeDecl
	var handler handlerInfo
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		if fd.Name.Name == "Register" {
			routes, _ := extractInlineRoutesAndCallsFromBody(fd.Body, routerParamNames(fd), fset, comments)
			if len(routes) != 1 {
				t.Fatalf("routes len = %d, want 1", len(routes))
			}
			route = routes[0]
		}
		if fd.Name.Name == "UserInfo" {
			handler.Title = cleanDocTitle(fd.Doc, fd.Name.Name)
		}
	}

	st := &parserState{structs: map[string]structDef{}}
	got := st.buildRoute(route, route.Path, handler)
	if got.Title != "查询用户信息" {
		t.Fatalf("title = %q, want 查询用户信息", got.Title)
	}
}
