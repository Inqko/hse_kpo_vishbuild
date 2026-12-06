package main

import "testing"

func TestAnalyzeFile(t *testing.T) {
	for _, test := range []struct {
		name     string
		filename string
		content  string
		success  bool
	}{
		{"valid", "main.go", "package main\nfunc main() {}", true},
		{"empty", "main.go", "", false},
		{"whitespace", "main.go", " \n", false},
		{"extension", "main.txt", "package main\nfunc main() {}", false},
		{"syntax", "main.go", "package main\nfunc main( {", false},
		{"package", "main.go", "package other\nfunc main() {}", false},
		{"no main", "main.go", "package main\nfunc run() {}", false},
		{"method", "main.go", "package main\ntype T int\nfunc (t T) main() {}", false},
		{"parameters", "main.go", "package main\nfunc main(x int) {}", false},
		{"results", "main.go", "package main\nfunc main() int { return 1 }", false},
		{"generic", "main.go", "package main\nfunc main[T any]() {}", false},
		{"no compilation", "main.go", "package main\nfunc main() { unknown() }", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			success, details := analyzeFile(test.filename, []byte(test.content))
			if success != test.success || len(details) != 5 {
				t.Fatalf("got success=%v, details=%v", success, details)
			}
		})
	}
}
