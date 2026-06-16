package httproutedump

import (
	"go/ast"
	"go/token"
	"strings"
)

func lineCommentMap(fset *token.FileSet, f *ast.File) map[int]string {
	out := map[int]string{}
	for _, group := range f.Comments {
		text := cleanCommentGroup(group)
		if text == "" {
			continue
		}
		line := fset.Position(group.Pos()).Line
		out[line] = text
	}
	return out
}

func cleanDocTitle(group *ast.CommentGroup, name string) string {
	title := cleanCommentGroup(group)
	if title == "" {
		return ""
	}
	title = strings.TrimSpace(strings.TrimPrefix(title, name))
	return strings.TrimSpace(title)
}

func cleanCommentGroup(group *ast.CommentGroup) string {
	if group == nil {
		return ""
	}
	for _, line := range strings.Split(group.Text(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "@") {
			continue
		}
		return line
	}
	return ""
}
