package httproutedump

import "go/ast"

// Output 是路由分析结果的顶层 JSON 结构。
type Output struct {
	Project string  `json:"project"`
	Routes  []Route `json:"routes"`
}

// Route 表示一个解析到的 HTTP 路由，以及推断出的请求和响应结构。
type Route struct {
	Method   string       `json:"method"`
	Path     string       `json:"path"`
	Handler  string       `json:"handler"`
	Title    string       `json:"title,omitempty"`
	Protocol string       `json:"protocol,omitempty"`
	Request  TypeOutput   `json:"request"`
	Response []TypeOutput `json:"response"`
}

// TypeOutput 表示 Go 类型；如果能解析到结构体，会展开为 JSON schema 风格结构。
type TypeOutput struct {
	Type   string         `json:"type,omitempty"`
	Schema map[string]any `json:"schema,omitempty"`
	Note   string         `json:"note,omitempty"`
}

// Options 用于配置项目路由分析。
type Options struct {
	// ProjectRoot 是 Go 服务项目的根目录，可以是绝对路径或相对路径。
	ProjectRoot string
}

type routeDecl struct {
	Method  string
	Path    string
	Handler string
	Title   string
	Request string
	Proto   string
}

type routerCall struct {
	Prefix string
	Func   string
}

type registerKey struct {
	Receiver string
	Method   string
}

type handlerInfo struct {
	RequestType string
	Responses   []responseInfo
	Title       string
}

type responseInfo struct {
	Type   string
	Fields interface{}
	Expr   ast.Expr
	Wrap   string
	Note   string
}

type structDef struct {
	Name   string
	Fields []fieldDef
}

type fieldDef struct {
	Name    string
	Type    string
	Comment string
	Tag     string
}

type parserState struct {
	projectRoot string
	goSrcRoot   string
	modulePath  string
	structs     map[string]structDef
}
