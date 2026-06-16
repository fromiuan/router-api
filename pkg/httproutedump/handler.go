package httproutedump

import (
	"go/ast"
	"go/token"
	"strings"
)

func extractHandlerInfo(body *ast.BlockStmt, imports map[string]string) handlerInfo {
	vars := collectVarTypes(body, imports)
	reqType := ""
	var responses []responseInfo
	ast.Inspect(body, func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := ce.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if strings.Contains(sel.Sel.Name, "Bind") && len(ce.Args) > 0 && reqType == "" {
			reqType = typeFromBindArg(ce.Args[0], vars, imports)
		}
		if sel.Sel.Name == "JSON" && len(ce.Args) >= 2 {
			responses = append(responses, responseFromExpr(ce.Args[1], vars, imports))
		}
		return true
	})
	return handlerInfo{RequestType: reqType, Responses: uniqueResponses(responses)}
}

func collectVarTypes(body *ast.BlockStmt, imports map[string]string) map[string]string {
	vars := map[string]string{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.DeclStmt:
			gd, ok := x.Decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return true
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if vs.Type != nil {
						vars[name.Name] = exprType(vs.Type, imports)
					} else if len(vs.Values) > i {
						vars[name.Name] = typeFromValue(vs.Values[i], imports)
					}
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range x.Lhs {
				if len(x.Rhs) <= i {
					continue
				}
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				if t := typeFromValue(x.Rhs[i], imports); t != "" {
					vars[id.Name] = t
				}
			}
		}
		return true
	})
	return vars
}

func responseFromExpr(e ast.Expr, vars map[string]string, imports map[string]string) responseInfo {
	switch x := e.(type) {
	case *ast.Ident:
		return responseInfo{Type: vars[x.Name], Expr: e}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return responseFromExpr(x.X, vars, imports)
		}
	case *ast.CompositeLit:
		if shape, ok := ginHShape(x, vars, imports); ok {
			return responseInfo{Type: "gin.H", Fields: shape, Expr: e}
		}
		return responseInfo{Type: exprType(x.Type, imports), Expr: e}
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok && exprType(sel.X, imports) == "resputil" && len(x.Args) > 0 {
			inner := responseFromExpr(x.Args[0], vars, imports)
			inner.Wrap = "resputil." + sel.Sel.Name
			return inner
		}
	}
	return responseInfo{Expr: e, Note: exprSummary(e)}
}

func typeFromBindArg(e ast.Expr, vars map[string]string, imports map[string]string) string {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return vars[id.Name]
	}
	return typeFromValue(e, imports)
}

func typeFromValue(e ast.Expr, imports map[string]string) string {
	switch x := e.(type) {
	case *ast.CompositeLit:
		return exprType(x.Type, imports)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			t := typeFromValue(x.X, imports)
			if t != "" {
				return "*" + strings.TrimPrefix(t, "*")
			}
		}
	}
	return ""
}

func (st *parserState) responseOutput(resp responseInfo) TypeOutput {
	if resp.Fields != nil {
		return TypeOutput{Type: resp.Type, Schema: resp.Fields.(map[string]any), Note: resp.Note}
	}
	out := st.typeOutput(resp.Type, resp.Note)
	if resp.Wrap != "" {
		out.Type = resp.Wrap + "(" + out.Type + ")"
		// resputil.On* 会把业务数据包进标准响应壳。
		if strings.HasPrefix(resp.Wrap, "resputil.On") {
			out.Schema = wrapStandardResponseSchema(out.Schema)
		}
	}
	if out.Type == "" && resp.Expr != nil {
		out = TypeOutput{Note: exprSummary(resp.Expr)}
	}
	return out
}

func (st *parserState) typeOutput(t string, note string) TypeOutput {
	t = strings.TrimPrefix(t, "*")
	if t == "" {
		return TypeOutput{Note: note}
	}
	return TypeOutput{Type: t, Schema: st.schema(t, 0), Note: note}
}

func wrapStandardResponseSchema(data map[string]any) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"errno": map[string]any{
				"type":   "integer",
				"format": "int32",
				"title":  "错误码",
			},
			"errmsg": map[string]any{
				"type":  "string",
				"title": "错误信息",
			},
			"data": data,
		},
	}
}

func ginHShape(cl *ast.CompositeLit, vars map[string]string, imports map[string]string) (map[string]any, bool) {
	t := exprType(cl.Type, imports)
	if t != "gin.H" && t != "map[string]interface{}" {
		return nil, false
	}
	// gin.H 没有命名结构体类型，因此直接根据字面量值推断一个轻量字段结构。
	properties := map[string]any{}
	for _, elt := range cl.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := stringLiteral(kv.Key)
		if !ok {
			key = exprSummary(kv.Key)
		}
		properties[key] = valueSchema(kv.Value, vars, imports)
	}
	return map[string]any{
		"type":       "object",
		"properties": properties,
	}, true
}

func valueSchema(e ast.Expr, vars map[string]string, imports map[string]string) map[string]any {
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.STRING:
			return map[string]any{"type": "string"}
		case token.INT:
			return map[string]any{"type": "integer", "format": "int32"}
		case token.FLOAT:
			return map[string]any{"type": "number", "format": "float"}
		default:
			return map[string]any{"type": "object", "title": x.Value}
		}
	case *ast.Ident:
		switch x.Name {
		case "nil":
			return map[string]any{}
		case "true", "false":
			return map[string]any{"type": "boolean"}
		default:
			if t := vars[x.Name]; t != "" {
				return typeSchema(t)
			}
			return map[string]any{"type": "object", "title": x.Name}
		}
	case *ast.CompositeLit:
		if shape, ok := ginHShape(x, vars, imports); ok {
			return shape
		}
		return typeSchema(exprType(x.Type, imports))
	case *ast.UnaryExpr:
		if lit, ok := x.X.(*ast.BasicLit); ok && (x.Op == token.SUB || x.Op == token.ADD) {
			return valueSchema(lit, vars, imports)
		}
		if x.Op == token.AND {
			return valueSchema(x.X, vars, imports)
		}
	case *ast.CallExpr:
		return map[string]any{"type": "object", "title": exprSummary(x)}
	}
	return map[string]any{"type": "object", "title": exprSummary(e)}
}

func typeSchema(t string) map[string]any {
	if typ, format, ok := scalarSchemaType(strings.TrimPrefix(t, "*")); ok {
		out := map[string]any{"type": typ}
		if format != "" {
			out["format"] = format
		}
		return out
	}
	if strings.HasPrefix(t, "[]") {
		return map[string]any{"type": "array", "items": typeSchema(strings.TrimPrefix(t, "[]"))}
	}
	return map[string]any{"type": "object"}
}
