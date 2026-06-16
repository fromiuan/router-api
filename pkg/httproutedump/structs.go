package httproutedump

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (st *parserState) importAliases(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, im := range f.Imports {
		path, err := strconv.Unquote(im.Path.Value)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		if im.Name != nil && im.Name.Name != "_" && im.Name.Name != "." {
			name = im.Name.Name
		}
		if st.modulePath != "" && (path == st.modulePath || strings.HasPrefix(path, st.modulePath+"/")) {
			rel := strings.TrimPrefix(strings.TrimPrefix(path, st.modulePath), "/")
			out[name] = filepath.Join(st.projectRoot, filepath.FromSlash(rel))
			continue
		}
		if strings.HasPrefix(path, ".com/") {
			out[name] = filepath.Join(st.goSrcRoot, filepath.FromSlash(path))
		}
	}
	return out
}

func (st *parserState) loadStructsFromDir(dir string) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, func(info os.FileInfo) bool {
		return strings.HasSuffix(info.Name(), ".go") && !strings.HasSuffix(info.Name(), "_grpc.pb.go")
	}, parser.ParseComments)
	if err != nil {
		return
	}
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			imports := st.importAliases(f)
			st.collectStructs(f, pkg.Name, imports)
		}
	}
}

func (st *parserState) collectStructs(f *ast.File, pkgPrefix string, imports map[string]string) {
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, sp := range gd.Specs {
			ts, ok := sp.(*ast.TypeSpec)
			if !ok {
				continue
			}
			sty, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			name := ts.Name.Name
			if pkgPrefix != "" {
				name = pkgPrefix + "." + name
			}
			st.structs[name] = structDef{Name: name, Fields: parseStructFields(sty, imports)}
			st.structs[ts.Name.Name] = st.structs[name]
		}
	}
}

func parseStructFields(st *ast.StructType, imports map[string]string) []fieldDef {
	var fields []fieldDef
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			continue
		}
		for _, n := range f.Names {
			if shouldSkipField(n.Name) {
				continue
			}
			name := jsonFieldName(n.Name, f.Tag)
			if name == "" {
				continue
			}
			fields = append(fields, fieldDef{
				Name:    name,
				Type:    exprType(f.Type, imports),
				Comment: fieldComment(f),
				Tag:     fieldTag(f.Tag),
			})
		}
	}
	return fields
}

func fieldComment(f *ast.Field) string {
	var parts []string
	if f.Doc != nil {
		parts = append(parts, strings.TrimSpace(f.Doc.Text()))
	}
	if f.Comment != nil {
		parts = append(parts, strings.TrimSpace(f.Comment.Text()))
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func fieldTag(tag *ast.BasicLit) string {
	if tag == nil {
		return ""
	}
	raw, err := strconv.Unquote(tag.Value)
	if err != nil {
		return strings.Trim(tag.Value, "`")
	}
	return raw
}

func (st *parserState) schema(t string, depth int) map[string]any {
	t = strings.TrimPrefix(t, "*")
	if t == "" {
		return map[string]any{}
	}
	if depth > 8 {
		return map[string]any{"type": "object"}
	}
	if strings.HasPrefix(t, "[]") {
		return map[string]any{
			"type":  "array",
			"items": st.schema(strings.TrimPrefix(t, "[]"), depth+1),
		}
	}
	if strings.HasPrefix(t, "map[") {
		return map[string]any{
			"type": "object",
		}
	}
	if typ, format, ok := scalarSchemaType(t); ok {
		out := map[string]any{"type": typ}
		if format != "" {
			out["format"] = format
		}
		return out
	}
	def, ok := st.structs[t]
	if !ok {
		return map[string]any{"type": "object"}
	}
	properties := map[string]any{}
	for _, f := range def.Fields {
		fieldSchema := st.schema(f.Type, depth+1)
		if title := fieldTitle(f); title != "" {
			fieldSchema["title"] = title
		}
		properties[f.Name] = fieldSchema
	}
	return map[string]any{
		"type":       "object",
		"properties": properties,
	}
}

func fieldTitle(f fieldDef) string {
	return f.Comment
}
