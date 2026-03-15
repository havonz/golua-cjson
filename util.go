package goluacjson

import (
	"fmt"
	"os"
	"strings"

	rt "github.com/arnodel/golua/runtime"
)

type utilModuleState struct {
	oneOfMetatable *rt.Table
	cjsonNull      rt.Value
	testPass       int
	testTotal      int
}

func loadCJSONUtil(r *rt.Runtime) (rt.Value, func()) {
	state := &utilModuleState{
		oneOfMetatable: rt.NewTable(),
	}
	if mod, ok := rt.RawGet(r.GlobalEnv(), rt.StringValue(moduleName)).TryTable(); ok {
		state.cjsonNull = mod.Get(rt.StringValue("null"))
	}

	util := rt.NewTable()
	r.SetEnv(util, "one_of", rt.FunctionValue(rt.NewGoFunction(state.oneOf, "cjson.util.one_of", 1, false)))
	r.SetEnv(util, "serialise_value", rt.FunctionValue(rt.NewGoFunction(state.serialiseValueFunc, "cjson.util.serialise_value", 1, false)))
	r.SetEnv(util, "file_load", rt.FunctionValue(rt.NewGoFunction(state.fileLoad, "cjson.util.file_load", 1, false)))
	r.SetEnv(util, "file_save", rt.FunctionValue(rt.NewGoFunction(state.fileSave, "cjson.util.file_save", 2, false)))
	r.SetEnv(util, "compare_values", rt.FunctionValue(rt.NewGoFunction(state.compareValuesFunc, "cjson.util.compare_values", 2, false)))
	r.SetEnv(util, "run_test_summary", rt.FunctionValue(rt.NewGoFunction(state.runTestSummary, "cjson.util.run_test_summary", 0, false)))
	r.SetEnv(util, "run_test", rt.FunctionValue(rt.NewGoFunction(state.runTest, "cjson.util.run_test", 5, false)))
	r.SetEnv(util, "run_test_group", rt.FunctionValue(rt.NewGoFunction(state.runTestGroup, "cjson.util.run_test_group", 1, false)))
	r.SetEnv(util, "run_script", rt.FunctionValue(rt.NewGoFunction(state.runScript, "cjson.util.run_script", 1, false)))
	return rt.TableValue(util), nil
}

func (s *utilModuleState) oneOf(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	tbl, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	tbl.SetMetatable(s.oneOfMetatable)
	return c.PushingNext1(t.Runtime, rt.TableValue(tbl)), nil
}

func (s *utilModuleState) serialiseValueFunc(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return c.PushingNext1(t.Runtime, rt.StringValue(s.serialiseValue(c.Arg(0), 0))), nil
}

func (s *utilModuleState) fileLoad(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}
	filename := c.Arg(0)
	if filename.IsNil() {
		data, err := os.ReadFile("/dev/stdin")
		if err != nil {
			return nil, err
		}
		return c.PushingNext1(t.Runtime, rt.StringValue(string(data))), nil
	}
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("Unable to read '%s': %s", name, err)
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(string(data))), nil
}

func (s *utilModuleState) fileSave(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}
	filename := c.Arg(0)
	data, err := c.StringArg(1)
	if err != nil {
		return nil, err
	}
	if filename.IsNil() {
		_, err = os.Stdout.WriteString(data)
		return c.Next(), err
	}
	name, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	return c.Next(), os.WriteFile(name, []byte(data), 0o644)
}

func (s *utilModuleState) compareValuesFunc(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.compareValues(c.Arg(0), c.Arg(1)))), nil
}

func (s *utilModuleState) runTestSummary(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	return c.PushingNext(t.Runtime, rt.IntValue(int64(s.testPass)), rt.IntValue(int64(s.testTotal))), nil
}

func (s *utilModuleState) runTest(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.CheckNArgs(5); err != nil {
		return nil, err
	}
	testName, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	callable, err := c.CallableArg(1)
	if err != nil {
		return nil, err
	}
	input, err := c.TableArg(2)
	if err != nil {
		return nil, err
	}
	shouldWork := rt.Truth(c.Arg(3))
	expected, err := c.TableArg(4)
	if err != nil {
		return nil, err
	}

	args := unpackTable(input)
	term := rt.NewTerminationWith(c, 0, true)
	err = rt.Call(t, rt.FunctionValue(callable), args, term)
	success := err == nil
	result := tableFromSlice(term.Etc())
	if !success {
		result = rt.NewTable()
		result.Set(rt.IntValue(1), rt.ErrorValue(err))
	}

	correct := success == shouldWork && s.compareValues(rt.TableValue(result), rt.TableValue(expected))
	s.testTotal++
	if correct {
		s.testPass++
	} else {
		fmt.Printf("lua-cjson test failed: %s\n", testName)
	}

	return c.PushingNext(t.Runtime, rt.BoolValue(correct), rt.TableValue(result)), nil
}

func (s *utilModuleState) runTestGroup(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	tests, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	for _, item := range unpackTable(tests) {
		testCase, ok := item.TryTable()
		if !ok {
			continue
		}
		if testCase.Get(rt.IntValue(4)).IsNil() {
			callable, ok := testCase.Get(rt.IntValue(2)).TryCallable()
			if !ok {
				continue
			}
			input := []rt.Value{}
			if tbl, ok := testCase.Get(rt.IntValue(3)).TryTable(); ok {
				input = unpackTable(tbl)
			}
			if err := rt.Call(t, rt.FunctionValue(callable), input, rt.NewTerminationWith(c, 0, true)); err != nil {
				return nil, err
			}
			continue
		}
		runTerm := rt.NewTerminationWith(c, 0, true)
		if err := rt.Call(t, rt.FunctionValue(rt.NewGoFunction(s.runTest, "cjson.util.run_test", 5, false)), unpackTable(testCase), runTerm); err != nil {
			return nil, err
		}
	}
	return c.Next(), nil
}

func (s *utilModuleState) runScript(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	script, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}
	env := rt.NewTable()
	if c.NArgs() >= 2 && !c.Arg(1).IsNil() {
		env, err = c.TableArg(1)
		if err != nil {
			return nil, err
		}
	}
	clos, err := t.Runtime.LoadFromSourceOrCode("=(cjson.util.run_script)", []byte(script), "bt", rt.TableValue(env), true)
	if err != nil {
		return nil, fmt.Errorf("Invalid syntax.")
	}
	if err := rt.Call(t, rt.FunctionValue(clos), nil, rt.NewTerminationWith(c, 0, false)); err != nil {
		return nil, err
	}
	return c.PushingNext1(t.Runtime, rt.TableValue(env)), nil
}

func unpackTable(tbl *rt.Table) []rt.Value {
	maxIndex := maxNumericIndex(tbl)
	vals := make([]rt.Value, 0, maxIndex)
	for i := 1; i <= maxIndex; i++ {
		vals = append(vals, tbl.Get(rt.IntValue(int64(i))))
	}
	return vals
}

func tableFromSlice(values []rt.Value) *rt.Table {
	tbl := rt.NewTable()
	for i, value := range values {
		tbl.Set(rt.IntValue(int64(i+1)), value)
	}
	return tbl
}

func maxNumericIndex(tbl *rt.Table) int {
	maxIndex := 0
	forEachTableEntry(tbl, func(key, _ rt.Value) bool {
		if idx, ok := rt.ToInt(key); ok && idx > int64(maxIndex) {
			maxIndex = int(idx)
		}
		return true
	})
	return maxIndex
}

func (s *utilModuleState) compareValues(left, right rt.Value) bool {
	if rightTable, ok := right.TryTable(); ok && rightTable.Metatable() == s.oneOfMetatable {
		for _, option := range unpackTable(rightTable) {
			if s.compareValues(left, option) {
				return true
			}
		}
		return false
	}

	if left.TypeName() != right.TypeName() {
		if left.TypeName() == "number" && right.TypeName() == "number" {
			return compareNumbers(left, right)
		}
		return false
	}

	if left.TypeName() == "number" {
		return compareNumbers(left, right)
	}

	if left.TypeName() != "table" {
		if left == s.cjsonNull || right == s.cjsonNull {
			eq, _ := rt.RawEqual(left, right)
			return eq
		}
		eq, _ := rt.RawEqual(left, right)
		return eq
	}

	leftTable := left.AsTable()
	rightTable := right.AsTable()

	keys := map[string]rt.Value{}
	forEachTableEntry(leftTable, func(key, _ rt.Value) bool {
		keys[valueKey(key)] = key
		return true
	})
	ok := true
	forEachTableEntry(rightTable, func(key, rightValue rt.Value) bool {
		existingKey, found := keys[valueKey(key)]
		if !found {
			ok = false
			return false
		}
		if !s.compareValues(leftTable.Get(existingKey), rightValue) {
			ok = false
			return false
		}
		delete(keys, valueKey(key))
		return true
	})
	return ok && len(keys) == 0
}

func compareNumbers(left, right rt.Value) bool {
	li, lf, lt := rt.ToNumber(left)
	ri, rf, rtType := rt.ToNumber(right)
	if lt == rt.NaN || rtType == rt.NaN {
		return false
	}
	if lt == rt.IsInt {
		lf = float64(li)
	}
	if rtType == rt.IsInt {
		rf = float64(ri)
	}
	if lf != lf && rf != rf {
		return true
	}
	return lf == rf
}

func valueKey(v rt.Value) string {
	switch v.TypeName() {
	case "nil":
		return "nil"
	case "number":
		if i, ok := v.TryInt(); ok {
			return fmt.Sprintf("number:int:%d", i)
		}
		f, _ := v.TryFloat()
		return fmt.Sprintf("number:float:%g", f)
	case "boolean":
		b, _ := v.TryBool()
		return fmt.Sprintf("bool:%t", b)
	case "string":
		s, _ := v.TryString()
		return "string:" + s
	default:
		s, _ := v.ToString()
		return fmt.Sprintf("%s:%s", v.TypeName(), s)
	}
}

func (s *utilModuleState) serialiseValue(v rt.Value, depth int) string {
	if depth > 50 {
		return "Cannot serialise any further: too many nested tables"
	}
	eq, _ := rt.RawEqual(v, s.cjsonNull)
	if eq {
		return "json.null"
	}
	switch v.TypeName() {
	case "nil", "boolean", "number":
		str, _ := v.ToString()
		return str
	case "string":
		str, _ := v.TryString()
		return fmt.Sprintf("%q", str)
	case "table":
		return s.serialiseTable(v.AsTable(), depth+1)
	default:
		return fmt.Sprintf("\"<%s>\"", v.TypeName())
	}
}

func (s *utilModuleState) serialiseTable(tbl *rt.Table, depth int) string {
	maxIndex := maxNumericIndex(tbl)
	isArray := true
	count := 0
	forEachTableEntry(tbl, func(key, _ rt.Value) bool {
		count++
		if _, ok := rt.ToInt(key); !ok {
			isArray = false
			return false
		}
		return true
	})
	if maxIndex > count*2 {
		isArray = false
	}

	parts := []string{}
	prefix := "{"
	if tbl.Metatable() == s.oneOfMetatable {
		prefix = "ONE_OF{"
	}
	if isArray && maxIndex > 0 {
		for i := 1; i <= maxIndex; i++ {
			parts = append(parts, s.serialiseValue(tbl.Get(rt.IntValue(int64(i))), depth))
		}
		return prefix + " " + strings.Join(parts, ", ") + " }"
	}
	forEachTableEntry(tbl, func(key, value rt.Value) bool {
		parts = append(parts, fmt.Sprintf("[%s] = %s", s.serialiseValue(key, depth), s.serialiseValue(value, depth)))
		return true
	})
	return prefix + " " + strings.Join(parts, ", ") + " }"
}

func forEachTableEntry(tbl *rt.Table, fn func(key, value rt.Value) bool) {
	for key, value, ok := tbl.Next(rt.NilValue); ok; key, value, ok = tbl.Next(key) {
		if key.IsNil() {
			return
		}
		if !fn(key, value) {
			return
		}
	}
}
