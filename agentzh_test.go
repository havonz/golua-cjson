package goluacjson_test

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arnodel/golua/lib"
	rt "github.com/arnodel/golua/runtime"

	goluacjson "github.com/havonz/golua-cjson"
)

type agentzhCase struct {
	name   string
	lua    string
	output string
}

func TestVendoredAgentzhSuite(t *testing.T) {
	testFile := filepath.Join("testdata", "lua-cjson", "tests", "agentzh.t")
	cases := parseAgentzhCases(t, testFile)

	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() {
		if chdirErr := os.Chdir(prevWD); chdirErr != nil {
			t.Fatalf("restore cwd: %v", chdirErr)
		}
	}()

	rootDir := filepath.Join("testdata", "lua-cjson")
	if err := os.Chdir(rootDir); err != nil {
		t.Fatalf("chdir root dir: %v", err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := rt.New(&out)
			stdCleanup := lib.LoadAll(r)
			defer stdCleanup()
			modCleanup := goluacjson.LoadAll(r)
			defer modCleanup()

			r.SetEnv(r.GlobalEnv(), "arg", rt.TableValue(rt.NewTable()))
			r.SetEnv(r.GlobalEnv(), "_VERSION", rt.StringValue("Lua 5.5"))
			pkg := rt.RawGet(r.GlobalEnv(), rt.StringValue("package")).AsTable()
			r.SetTable(pkg, rt.StringValue("path"), rt.StringValue("./?.lua;./?/init.lua;./tests/?.lua;./tests/?/init.lua"))
			mathTable := rt.RawGet(r.GlobalEnv(), rt.StringValue("math")).AsTable()
			if mathTable.Get(rt.StringValue("pow")).IsNil() {
				r.SetEnvGoFunc(mathTable, "pow", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
					x, err := c.FloatArg(0)
					if err != nil {
						return nil, err
					}
					y, err := c.FloatArg(1)
					if err != nil {
						return nil, err
					}
					return c.PushingNext1(t.Runtime, rt.FloatValue(math.Pow(x, y))), nil
				}, 2, false)
			}

			clos, err := r.LoadFromSourceOrCode(tc.name, []byte(tc.lua), "bt", rt.TableValue(r.GlobalEnv()), true)
			if err != nil {
				t.Fatalf("load lua: %v", err)
			}
			if err := rt.Call(r.MainThread(), rt.FunctionValue(clos), nil, rt.NewTerminationWith(nil, 0, false)); err != nil {
				t.Fatalf("run lua: %v", err)
			}

			got := strings.TrimRight(out.String(), "\n")
			want := strings.TrimRight(tc.output, "\n")
			if got != want {
				t.Fatalf("unexpected output\nwant:\n%s\n\ngot:\n%s", want, got)
			}
		})
	}
}

func parseAgentzhCases(t *testing.T, path string) []agentzhCase {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read agentzh suite: %v", err)
	}
	lines := strings.Split(string(data), "\n")
	var (
		cases   []agentzhCase
		current *agentzhCase
		mode    string
	)
	appendCurrent := func() {
		if current == nil {
			return
		}
		current.lua = strings.TrimRight(current.lua, "\n")
		current.output = strings.TrimRight(current.output, "\n")
		cases = append(cases, *current)
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "=== TEST "):
			appendCurrent()
			current = &agentzhCase{name: strings.TrimSpace(strings.TrimPrefix(line, "=== TEST "))}
			mode = ""
		case strings.HasPrefix(line, "--- lua"):
			mode = "lua"
		case strings.HasPrefix(line, "--- out"):
			mode = "out"
		case strings.HasPrefix(line, "---"):
			mode = ""
		default:
			if current == nil {
				continue
			}
			switch mode {
			case "lua":
				current.lua += line + "\n"
			case "out":
				current.output += line + "\n"
			}
		}
	}
	appendCurrent()
	return cases
}
