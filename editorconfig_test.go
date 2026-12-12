// Copyright (c) 2019, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package editorconfig

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("EDITORCONFIG_CMD") != "" {
		cmd()
		os.Exit(0)
	}
	// call flag.Parse() here if TestMain uses flags
	os.Exit(m.Run())
}

func run(dir, command string, args ...string) (string, error) {
	cmd := exec.Command(command, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRun(t *testing.T, dir, command string, args ...string) {
	out, err := run(dir, command, args...)
	if err != nil {
		fmt.Println(out)
		t.Fatal(err)
	}
}

func TestViaCmake(t *testing.T) {
	os.Setenv("EDITORCONFIG_CMD", os.Args[0])
	mustRun(t, "core-test", "cmake", "..")

	// Run with a high number of parallel jobs, and with a reduced sleep
	// before exit when using -race, as we have a lot of test cases to run.
	os.Setenv("GORACE", "atexit_sleep_ms=10")
	// Multi-config generators like Visual Studio on Windows
	// require a configuration, or all tests are "Not Run".
	out, err := run("core-test", "ctest", "-j8", "-C", "Debug")
	if err != nil {
		rxFailed := regexp.MustCompile(` - ([a-zA-Z0-9_]+) \((.*)\)`)
		matches := rxFailed.FindAllStringSubmatch(out, -1)
		if len(matches) == 0 {
			// something went very wrong
			fmt.Println(out)
			t.Fatal(err)
		}

		for _, match := range matches {
			name, reason := match[1], match[2]
			t.Errorf("%s failed: %s", name, reason)
		}
	}
}

func TestConcurrentQuery(t *testing.T) {
	q := Query{}
	n := 100
	name := "_sample/subdir/code.go"

	many := func(fn func()) {
		var wg sync.WaitGroup
		wg.Add(n)
		for range n {
			go func() {
				fn()
				wg.Done()
			}()
		}
		wg.Wait()
	}

	many(func() {
		section, err := q.Find(name, nil)
		if err != nil {
			t.Error(err)
		}
		if exp, got := 4, len(section.Properties); exp != got {
			t.Errorf("wanted %d properties, got %d", exp, got)
		}
		_ = section.String()
	})
}

func TestQueryFindRootRelativePattern(t *testing.T) {
	path, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.VolumeName(path) + string(filepath.Separator)
	child := filepath.Join(root, "src")
	file, err := Parse(strings.NewReader("root=true\n[src/*.go]\nindent_size=4\n"))
	if err != nil {
		t.Fatal(err)
	}
	query := Query{FileCache: map[string]*File{root: file, child: nil}}
	for _, test := range []struct {
		name string
		want int
	}{{"main.go", 4}, {"main.txt", 0}} {
		got, err := query.Find(filepath.Join(child, test.name), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.IndentSize() != test.want {
			t.Errorf("indent_size for %s = %d, want %d", test.name, got.IndentSize(), test.want)
		}
	}
}
