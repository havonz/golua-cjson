package goluacjson_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arnodel/golua/lib"
	rt "github.com/arnodel/golua/runtime"

	goluacjson "github.com/havonz/golua-cjson"
)

func runLua(t *testing.T, source string, nRet int) []rt.Value {
	t.Helper()

	r := rt.New(io.Discard)
	stdCleanup := lib.LoadAll(r)
	defer stdCleanup()

	modCleanup := goluacjson.LoadAll(r)
	defer modCleanup()

	clos, err := r.LoadFromSourceOrCode("test", []byte(source), "bt", rt.TableValue(r.GlobalEnv()), true)
	if err != nil {
		t.Fatalf("load lua chunk: %v", err)
	}

	term := rt.NewTerminationWith(nil, nRet, false)
	if err := rt.Call(r.MainThread(), rt.FunctionValue(clos), nil, term); err != nil {
		t.Fatalf("run lua chunk: %v", err)
	}

	values := make([]rt.Value, nRet)
	for i := range values {
		values[i] = term.Get(i)
	}
	return values
}

func TestLoadAllRegistersCJSONModule(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		return cjson._NAME, cjson._VERSION
	`, 2)

	if got, _ := values[0].TryString(); got != "cjson" {
		t.Fatalf("unexpected module name: %q", got)
	}
	if got, _ := values[1].TryString(); got != "2.1.0.11" {
		t.Fatalf("unexpected module version: %q", got)
	}
}

func TestConfigFunctionsExposeDefaults(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		local convert, ratio, safe = cjson.encode_sparse_array()
		return
			cjson.decode_invalid_numbers(),
			cjson.encode_invalid_numbers(),
			cjson.encode_max_depth(),
			cjson.decode_max_depth(),
			convert, ratio, safe
	`, 7)

	if got, _ := values[0].TryBool(); !got {
		t.Fatalf("decode_invalid_numbers default = %v, want true", values[0])
	}
	if got, _ := values[1].TryBool(); got {
		t.Fatalf("encode_invalid_numbers default = %v, want false", values[1])
	}
	if got, _ := values[2].TryInt(); got != 1000 {
		t.Fatalf("encode_max_depth default = %v, want 1000", values[2])
	}
	if got, _ := values[3].TryInt(); got != 1000 {
		t.Fatalf("decode_max_depth default = %v, want 1000", values[3])
	}
	if got, _ := values[4].TryBool(); got {
		t.Fatalf("encode_sparse_array convert default = %v, want false", values[4])
	}
	if got, _ := values[5].TryInt(); got != 2 {
		t.Fatalf("encode_sparse_array ratio default = %v, want 2", values[5])
	}
	if got, _ := values[6].TryInt(); got != 10 {
		t.Fatalf("encode_sparse_array safe default = %v, want 10", values[6])
	}
}

func TestNewReturnsIndependentConfigState(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		local other = cjson.new()
		cjson.encode_max_depth(5)
		return cjson.encode_max_depth(), other.encode_max_depth()
	`, 2)

	if got, _ := values[0].TryInt(); got != 5 {
		t.Fatalf("updated encode_max_depth = %v, want 5", values[0])
	}
	if got, _ := values[1].TryInt(); got != 1000 {
		t.Fatalf("new() isolated encode_max_depth = %v, want 1000", values[1])
	}
}

func TestEncodeBasicValues(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		return
			cjson.encode(cjson.null),
			cjson.encode(true),
			cjson.encode(false),
			cjson.encode(10),
			cjson.encode("hello"),
			cjson.encode({ a = "a", b = "b" }),
			cjson.encode({ "one", cjson.null, "three" })
	`, 7)

	if got, _ := values[0].TryString(); got != "null" {
		t.Fatalf("encode(null) = %q", got)
	}
	if got, _ := values[1].TryString(); got != "true" {
		t.Fatalf("encode(true) = %q", got)
	}
	if got, _ := values[2].TryString(); got != "false" {
		t.Fatalf("encode(false) = %q", got)
	}
	if got, _ := values[3].TryString(); got != "10" {
		t.Fatalf("encode(10) = %q", got)
	}
	if got, _ := values[4].TryString(); got != "\"hello\"" {
		t.Fatalf("encode(\"hello\") = %q", got)
	}
	if got, _ := values[5].TryString(); got != "{\"a\":\"a\",\"b\":\"b\"}" && got != "{\"b\":\"b\",\"a\":\"a\"}" {
		t.Fatalf("encode(object) = %q", got)
	}
	if got, _ := values[6].TryString(); got != "[\"one\",null,\"three\"]" {
		t.Fatalf("encode(array) = %q", got)
	}
}

func TestDecodeBasicValues(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		local arr = cjson.decode('[ "one", null, "three" ]')
		local obj = cjson.decode('{ "a": "a", "b": "b" }')
		return
			cjson.decode('"test string"'),
			cjson.decode('true'),
			cjson.decode('false'),
			cjson.decode('null') == cjson.null,
			arr[1], arr[2] == cjson.null, arr[3],
			obj.a, obj.b
	`, 9)

	if got, _ := values[0].TryString(); got != "test string" {
		t.Fatalf("decode(string) = %q", got)
	}
	if got, _ := values[1].TryBool(); !got {
		t.Fatalf("decode(true) = %v", values[1])
	}
	if got, _ := values[2].TryBool(); got {
		t.Fatalf("decode(false) = %v", values[2])
	}
	if got, _ := values[3].TryBool(); !got {
		t.Fatalf("decode(null) did not return cjson.null")
	}
	if got, _ := values[4].TryString(); got != "one" {
		t.Fatalf("decode(array[1]) = %q", got)
	}
	if got, _ := values[5].TryBool(); !got {
		t.Fatalf("decode(array[2]) did not return cjson.null")
	}
	if got, _ := values[6].TryString(); got != "three" {
		t.Fatalf("decode(array[3]) = %q", got)
	}
	if got, _ := values[7].TryString(); got != "a" {
		t.Fatalf("decode(object.a) = %q", got)
	}
	if got, _ := values[8].TryString(); got != "b" {
		t.Fatalf("decode(object.b) = %q", got)
	}
}

func TestEncodeRejectsExcessiveNestingAndCycles(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		cjson.encode_max_depth(2)
		local nested = {{{"x"}}}
		local cyc = {}
		cyc[1] = cyc
		local ok1, err1 = pcall(cjson.encode, nested)
		local ok2, err2 = pcall(cjson.encode, cyc)
		return ok1, err1, ok2, err2
	`, 4)

	if got, _ := values[0].TryBool(); got {
		t.Fatalf("expected nested encode to fail")
	}
	if got, _ := values[2].TryBool(); got {
		t.Fatalf("expected cyclic encode to fail")
	}
}

func TestEncodeNumericStringKeyAsObject(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		return cjson.encode({ ["2"] = "numeric string key test" })
	`, 1)

	if got, _ := values[0].TryString(); got != "{\"2\":\"numeric string key test\"}" {
		t.Fatalf("encode(numeric string key) = %q", got)
	}
}

func TestDecodeRejectsExcessiveNesting(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		cjson.decode_max_depth(2)
		local ok, err = pcall(cjson.decode, '[[["x"]]]')
		return ok, err
	`, 2)

	if got, _ := values[0].TryBool(); got {
		t.Fatalf("expected nested decode to fail")
	}
}

func TestDecodeInvalidNumbersModes(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		local a = cjson.decode('0x6.ffp1')
		local b = cjson.decode('[ +Inf, Inf, -Inf ]')
		cjson.decode_invalid_numbers(false)
		local ok = pcall(cjson.decode, '0x6')
		return a, b[1], b[2], b[3], ok
	`, 5)

	if got, _ := values[0].TryFloat(); got != 13.9921875 {
		t.Fatalf("decode(hex) = %v", values[0])
	}
	if got, _ := values[4].TryBool(); got {
		t.Fatalf("decode_invalid_numbers(false) should reject hex numbers")
	}
}

func TestEncodeInvalidNumbersModes(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		local nan = 0/0
		local inf = math.huge
		local ok1 = pcall(cjson.encode, nan)
		cjson.encode_invalid_numbers("null")
		local as_null = cjson.encode(inf)
		cjson.encode_invalid_numbers(true)
		local as_nan = cjson.encode(nan)
		local as_inf = cjson.encode(inf)
		return ok1, as_null, as_nan, as_inf
	`, 4)

	if got, _ := values[0].TryBool(); got {
		t.Fatalf("encode(NaN) should fail by default")
	}
	if got, _ := values[1].TryString(); got != "null" {
		t.Fatalf("encode_invalid_numbers(null) = %q", got)
	}
	if got, _ := values[2].TryString(); got != "NaN" {
		t.Fatalf("encode_invalid_numbers(true) NaN = %q", got)
	}
	if got, _ := values[3].TryString(); got != "Infinity" {
		t.Fatalf("encode_invalid_numbers(true) Inf = %q", got)
	}
}

func TestDecodeAllowComment(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		cjson.decode_allow_comment(true)
		local a = cjson.decode('{//comment\n}')
		local b = cjson.decode('/*first*//*second*/{}')
		cjson.decode_allow_comment(false)
		local ok = pcall(cjson.decode, '{//comment\n}')
		return type(a), type(b), ok
	`, 3)

	if got, _ := values[0].TryString(); got != "table" {
		t.Fatalf("decode commented object = %v", values[0])
	}
	if got, _ := values[1].TryString(); got != "table" {
		t.Fatalf("decode multiple comments = %v", values[1])
	}
	if got, _ := values[2].TryBool(); got {
		t.Fatalf("decode_allow_comment(false) should reject comments")
	}
}

func TestEncodeIndent(t *testing.T) {
	values := runLua(t, `
		local cjson = require("cjson")
		cjson.encode_indent("  ")
		return cjson.encode({ a = { b = 1 } }), cjson.encode({ 1, 2, 3 })
	`, 2)

	if got, _ := values[0].TryString(); got != "{\n  \"a\": {\n    \"b\": 1\n  }\n}" {
		t.Fatalf("indented object = %q", got)
	}
	if got, _ := values[1].TryString(); got != "[\n  1,\n  2,\n  3\n]" {
		t.Fatalf("indented array = %q", got)
	}
}

func TestVendoredLuaCJSONSuite(t *testing.T) {
	testDir := filepath.Join("testdata", "lua-cjson", "tests")
	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	defer func() {
		if chdirErr := os.Chdir(prevWD); chdirErr != nil {
			t.Fatalf("restore cwd: %v", chdirErr)
		}
	}()

	if err := os.Chdir(testDir); err != nil {
		t.Fatalf("chdir to test dir: %v", err)
	}

	r := rt.New(io.Discard)
	stdCleanup := lib.LoadAll(r)
	defer stdCleanup()

	modCleanup := goluacjson.LoadAll(r)
	defer modCleanup()

	r.SetEnv(r.GlobalEnv(), "arg", rt.TableValue(rt.NewTable()))
	osTable := rt.RawGet(r.GlobalEnv(), rt.StringValue("os")).AsTable()
	r.SetEnvGoFunc(osTable, "exit", func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		code := int64(0)
		if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
			var err error
			code, err = c.IntArg(0)
			if err != nil {
				return nil, err
			}
		}
		return nil, fmt.Errorf("__OS_EXIT__%d", code)
	}, 2, false)
	pkg := rt.RawGet(r.GlobalEnv(), rt.StringValue("package")).AsTable()
	r.SetTable(pkg, rt.StringValue("path"), rt.StringValue("../?.lua;../?/init.lua;../tests/?.lua;../tests/?/init.lua"))

	chunk, err := os.ReadFile("test.lua")
	if err != nil {
		t.Fatalf("read test suite: %v", err)
	}

	clos, err := r.LoadFromSourceOrCode("test.lua", chunk, "bt", rt.TableValue(r.GlobalEnv()), true)
	if err != nil {
		t.Fatalf("load test suite: %v", err)
	}

	if err := rt.Call(r.MainThread(), rt.FunctionValue(clos), nil, rt.NewTerminationWith(nil, 0, false)); err != nil {
		if strings.Contains(err.Error(), "__OS_EXIT__") {
			t.Fatalf("vendored suite requested exit: %v", err)
		}
		t.Fatalf("vendored suite failed: %v", err)
	}
}
