package httproutedump

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func exprType(e ast.Expr, imports map[string]string) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprType(x.X, imports) + "." + x.Sel.Name
	case *ast.StarExpr:
		return "*" + exprType(x.X, imports)
	case *ast.ArrayType:
		return "[]" + exprType(x.Elt, imports)
	case *ast.MapType:
		return "map[" + exprType(x.Key, imports) + "]" + exprType(x.Value, imports)
	case *ast.StructType:
		return "anonymous_struct"
	default:
		return exprSummary(e)
	}
}

func groupPrefix(e ast.Expr) (string, bool) {
	ce, ok := e.(*ast.CallExpr)
	if !ok || len(ce.Args) == 0 {
		return "", false
	}
	sel, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Group" {
		return "", false
	}
	return stringLiteral(ce.Args[0])
}

func groupPrefixWithVars(e ast.Expr, vars map[string]string) (string, bool) {
	ce, ok := e.(*ast.CallExpr)
	if !ok || len(ce.Args) == 0 {
		return "", false
	}
	sel, ok := ce.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Group" {
		return "", false
	}
	p, ok := stringLiteral(ce.Args[0])
	if !ok {
		return "", false
	}
	prefix := ""
	if id, ok := sel.X.(*ast.Ident); ok {
		prefix = vars[id.Name]
	}
	return joinPath(prefix, p), true
}

func handlerName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	default:
		return ""
	}
}

func prefixArg(e ast.Expr, vars map[string]string) (string, bool) {
	if id, ok := e.(*ast.Ident); ok {
		if v, ok := vars[id.Name]; ok {
			return v, true
		}
		return "", true
	}
	return groupPrefix(e)
}

func receiverTypeFromCall(sel *ast.SelectorExpr, receiverMap map[string]string) string {
	switch x := sel.X.(type) {
	case *ast.SelectorExpr:
		if base, ok := x.X.(*ast.Ident); ok && base.Name == "opts" {
			if recv := receiverMap[x.Sel.Name]; recv != "" {
				return recv
			}
			switch x.Sel.Name {
			case "MainHttp":
				return "Handler"
			case "ExtraHttp":
				return "VipExtraController"
			case "NobleHttp":
				return "NobleHandler"
			}
		}
	case *ast.Ident:
		return ""
	}
	return ""
}

func qualifiedReceiverTypeFromFunc(fd *ast.FuncDecl, pkgName string) string {
	recv := receiverTypeFromFunc(fd)
	if recv == "" {
		return ""
	}
	if pkgName != "" {
		return pkgName + "." + recv
	}
	return recv
}

func receiverTypeFromFunc(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ""
	}
	return strings.TrimPrefix(exprType(fd.Recv.List[0].Type, nil), "*")
}

func parseRegisterKey(raw, fallbackReceiver string) registerKey {
	if idx := strings.LastIndex(raw, "."); idx >= 0 {
		return registerKey{Receiver: raw[:idx], Method: raw[idx+1:]}
	}
	return registerKey{Receiver: fallbackReceiver, Method: raw}
}

func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func jsonFieldName(goName string, tag *ast.BasicLit) string {
	if tag != nil {
		raw, err := strconv.Unquote(tag.Value)
		if err == nil {
			for _, part := range strings.Split(raw, " ") {
				if strings.HasPrefix(part, "json:") {
					v := strings.Trim(strings.TrimPrefix(part, "json:"), `"`)
					name := strings.Split(v, ",")[0]
					if name == "-" {
						return ""
					}
					if name != "" {
						return name
					}
				}
			}
		}
	}
	return lowerFirst(goName)
}

func shouldSkipField(name string) bool {
	if name == "XXX_NoUnkeyedLiteral" || name == "XXX_unrecognized" || name == "XXX_sizecache" {
		return true
	}
	return name == "state" || name == "sizeCache" || name == "unknownFields"
}

func uniqueResponses(in []responseInfo) []responseInfo {
	seen := map[string]bool{}
	var out []responseInfo
	for _, r := range in {
		key := r.Wrap + "|" + r.Type + "|" + r.Note
		if r.Fields != nil {
			if b, err := json.Marshal(r.Fields); err == nil {
				key += "|" + string(b)
			}
		}
		if key == "||" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}

func isScalar(t string) bool {
	switch t {
	case "string", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "double", "bytes", "error":
		return true
	}
	return false
}

func scalarSchemaType(t string) (string, string, bool) {
	switch t {
	case "string", "bytes", "error":
		return "string", "", true
	case "bool":
		return "boolean", "", true
	case "int64", "uint64":
		return "string", "int64", true
	case "int", "int8", "int16", "int32", "uint", "uint8", "uint16", "uint32":
		return "integer", "int32", true
	case "float32":
		return "number", "float", true
	case "float64", "double":
		return "number", "double", true
	}
	return "", "", false
}

func joinPath(prefix, path string) string {
	p := strings.TrimRight(prefix, "/") + "/" + strings.TrimLeft(path, "/")
	return cleanPath(p)
}

func cleanPath(p string) string {
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	return filepath.Clean(p)
}

func inferGoSrcRoot(projectRoot string) string {
	marker := string(filepath.Separator) + "src" + string(filepath.Separator)
	idx := strings.Index(projectRoot, marker)
	if idx >= 0 {
		return projectRoot[:idx+len(marker)-1]
	}
	return filepath.Join(os.Getenv("HOME"), "program/go/src")
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func exprSummary(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		return x.Value
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprSummary(x.X) + "." + x.Sel.Name
	case *ast.CallExpr:
		return exprSummary(x.Fun) + "(...)"
	case *ast.CompositeLit:
		return exprType(x.Type, nil) + "{...}"
	default:
		return fmt.Sprintf("%T", e)
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func readModulePath(projectRoot string) string {
	b, err := os.ReadFile(filepath.Join(projectRoot, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "module" {
			return fields[1]
		}
	}
	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
