// Command scopecheck flags direct Laravel model.Query references in guarded directories.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: scopecheck directory ...")
		os.Exit(2)
	}
	failed := false
	for _, root := range os.Args[1:] {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			set := token.NewFileSet()
			f, err := parser.ParseFile(set, path, nil, 0)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				if strings.Trim(imp.Path.Value, "\"\x60") != "go.laravel.com/model" {
					continue
				}
				name := "model"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				if name == "." {
					return fmt.Errorf("%s: dot import of model", path)
				}
				ast.Inspect(f, func(n ast.Node) bool {
					if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Query" {
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == name {
							fmt.Fprintln(os.Stderr, set.Position(sel.Pos()), "native model.Query bypass")
							failed = true
						}
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if failed {
		os.Exit(1)
	}
}
