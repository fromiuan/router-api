package httproutedump

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestExtractTCPMuxRoutes(t *testing.T) {
	src := `package demo

func Register(mux *Mux, c *Context) {
	// 获取用户信息
	mux.Add(int32(messages.ProGetUserRequest_ID), &messages.ProGetUserRequest{},
		c.OnGetUserRequest)
}

// OnGetUserRequest 查询用户
func (c *Context) OnGetUserRequest() {}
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
			routes := extractTCPMuxRoutesFromBody(fd.Body, fset, comments, nil)
			if len(routes) != 1 {
				t.Fatalf("routes len = %d, want 1", len(routes))
			}
			route = routes[0]
		}
		if fd.Name.Name == "OnGetUserRequest" {
			handler.Title = cleanDocTitle(fd.Doc, fd.Name.Name)
		}
	}

	st := &parserState{structs: map[string]structDef{}}
	got := st.buildRoute(route, route.Path, handler)
	if got.Protocol != "TCP" || got.Method != "MESSAGE_ID" {
		t.Fatalf("route protocol/method = %s/%s", got.Protocol, got.Method)
	}
	if got.Path != "messages.ProGetUserRequest_ID" {
		t.Fatalf("path = %q, want messages.ProGetUserRequest_ID", got.Path)
	}
	if got.Request.Type != "messages.ProGetUserRequest" {
		t.Fatalf("request type = %q, want messages.ProGetUserRequest", got.Request.Type)
	}
	if got.Title != "获取用户信息" {
		t.Fatalf("title = %q, want 获取用户信息", got.Title)
	}
}
