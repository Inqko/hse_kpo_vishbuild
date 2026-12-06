package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
)

func analyzeFile(filename string, content []byte) (bool, []string) {
	success := true
	details := make([]string, 0, 5)
	if len(content) == 0 {
		success = false
		details = append(details, "File is empty")
	} else {
		details = append(details, "File is not empty")
	}
	if filepath.Ext(filename) != ".go" {
		success = false
		details = append(details, "File extension must be .go")
	} else {
		details = append(details, "File extension is .go")
	}
	file, err := parser.ParseFile(token.NewFileSet(), filename, content, parser.AllErrors)
	if err != nil {
		details = append(details, fmt.Sprintf("Invalid Go syntax: %v", err), "Package check skipped because of syntax errors", "Main function check skipped because of syntax errors")
		return false, details
	}
	details = append(details, "Go syntax is valid")
	if file.Name.Name != "main" {
		success = false
		details = append(details, "Package name must be main")
	} else {
		details = append(details, "Package name is main")
	}
	hasMain := false
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == "main" && function.Recv == nil && function.Type.Params.NumFields() == 0 && function.Type.Results.NumFields() == 0 && function.Type.TypeParams.NumFields() == 0 {
			hasMain = true
			break
		}
	}
	if hasMain {
		details = append(details, "Found main function without receiver, parameters or return values")
	} else {
		success = false
		details = append(details, "Missing main function without receiver, parameters or return values")
	}
	return success, details
}
