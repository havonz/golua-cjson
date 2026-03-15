package goluacjson

import (
	"errors"
	"fmt"

	"github.com/arnodel/golua/lib"
	"github.com/arnodel/golua/lib/packagelib"
	rt "github.com/arnodel/golua/runtime"
)

const (
	moduleName    = "cjson"
	moduleVersion = "2.1.0.11"
)

type moduleState struct {
	safe            bool
	nullValue       rt.Value
	emptyArrayValue rt.Value
	arrayMT         *rt.Table
	emptyArrayMT    *rt.Table
	config          moduleConfig
}

type invalidNumberMode uint8

const (
	invalidNumbersReject invalidNumberMode = iota
	invalidNumbersAllow
	invalidNumbersNull
)

type moduleConfig struct {
	decodeInvalidNumbers       bool
	encodeInvalidNumbers       invalidNumberMode
	encodeKeepBuffer           bool
	encodeMaxDepth             int64
	decodeMaxDepth             int64
	encodeSparseConvert        bool
	encodeSparseRatio          int64
	encodeSparseSafe           int64
	encodeEmptyTableAsObject   bool
	encodeNumberPrecision      int64
	encodeEscapeForwardSlash   bool
	encodeSkipUnsupportedTypes bool
	encodeIndent               string
	decodeArrayWithArrayMT     bool
	decodeAllowComment         bool
}

var (
	Loader     = packagelib.Loader{Name: moduleName, Load: loadCJSON}
	SafeLoader = packagelib.Loader{Name: "cjson.safe", Load: loadCJSONSafe}
	UtilLoader = packagelib.Loader{Name: "cjson.util", Load: loadCJSONUtil}
)

func LoadAll(r *rt.Runtime) func() {
	cleanup := lib.LoadLibs(r, Loader, SafeLoader, UtilLoader)
	registerPreload(r, moduleName, loadCJSON)
	registerPreload(r, "cjson.safe", loadCJSONSafe)
	registerPreload(r, "cjson.util", loadCJSONUtil)
	return cleanup
}

func loadCJSON(r *rt.Runtime) (rt.Value, func()) {
	return rt.TableValue(newModuleTable(r, newModuleState(false))), nil
}

func loadCJSONSafe(r *rt.Runtime) (rt.Value, func()) {
	return rt.TableValue(newModuleTable(r, newModuleState(true))), nil
}

func newModuleState(safe bool) *moduleState {
	return &moduleState{
		safe:            safe,
		nullValue:       rt.LightUserDataValue(rt.LightUserData{Data: &struct{ Name string }{Name: "cjson.null"}}),
		emptyArrayValue: rt.LightUserDataValue(rt.LightUserData{Data: &struct{ Name string }{Name: "cjson.empty_array"}}),
		arrayMT:         rt.NewTable(),
		emptyArrayMT:    rt.NewTable(),
		config: moduleConfig{
			decodeInvalidNumbers:       true,
			encodeInvalidNumbers:       invalidNumbersReject,
			encodeKeepBuffer:           true,
			encodeMaxDepth:             1000,
			decodeMaxDepth:             1000,
			encodeSparseConvert:        false,
			encodeSparseRatio:          2,
			encodeSparseSafe:           10,
			encodeEmptyTableAsObject:   true,
			encodeNumberPrecision:      14,
			encodeEscapeForwardSlash:   true,
			encodeSkipUnsupportedTypes: false,
			encodeIndent:               "",
			decodeArrayWithArrayMT:     false,
			decodeAllowComment:         false,
		},
	}
}

func newModuleTable(r *rt.Runtime, state *moduleState) *rt.Table {
	mod := rt.NewTable()
	r.SetEnv(mod, "_NAME", rt.StringValue(moduleName))
	r.SetEnv(mod, "_VERSION", rt.StringValue(moduleVersion))
	r.SetEnv(mod, "null", state.nullValue)
	r.SetEnv(mod, "empty_array", state.emptyArrayValue)
	r.SetEnv(mod, "array_mt", rt.TableValue(state.arrayMT))
	r.SetEnv(mod, "empty_array_mt", rt.TableValue(state.emptyArrayMT))

	r.SetEnv(mod, "new", rt.FunctionValue(rt.NewGoFunction(func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		return c.PushingNext1(t.Runtime, rt.TableValue(newModuleTable(t.Runtime, newModuleState(state.safe)))), nil
	}, moduleFuncName(state, "new"), 0, false)))
	r.SetEnv(mod, "encode", rt.FunctionValue(rt.NewGoFunction(state.encode, moduleFuncName(state, "encode"), 1, true)))
	r.SetEnv(mod, "decode", rt.FunctionValue(rt.NewGoFunction(state.decode, moduleFuncName(state, "decode"), 1, true)))
	r.SetEnv(mod, "decode_invalid_numbers", rt.FunctionValue(rt.NewGoFunction(state.decodeInvalidNumbers, moduleFuncName(state, "decode_invalid_numbers"), 1, true)))
	r.SetEnv(mod, "encode_invalid_numbers", rt.FunctionValue(rt.NewGoFunction(state.encodeInvalidNumbers, moduleFuncName(state, "encode_invalid_numbers"), 1, true)))
	r.SetEnv(mod, "encode_keep_buffer", rt.FunctionValue(rt.NewGoFunction(state.encodeKeepBuffer, moduleFuncName(state, "encode_keep_buffer"), 1, true)))
	r.SetEnv(mod, "encode_max_depth", rt.FunctionValue(rt.NewGoFunction(state.encodeMaxDepth, moduleFuncName(state, "encode_max_depth"), 1, true)))
	r.SetEnv(mod, "decode_max_depth", rt.FunctionValue(rt.NewGoFunction(state.decodeMaxDepth, moduleFuncName(state, "decode_max_depth"), 1, true)))
	r.SetEnv(mod, "encode_sparse_array", rt.FunctionValue(rt.NewGoFunction(state.encodeSparseArray, moduleFuncName(state, "encode_sparse_array"), 3, true)))
	r.SetEnv(mod, "encode_empty_table_as_object", rt.FunctionValue(rt.NewGoFunction(state.encodeEmptyTableAsObject, moduleFuncName(state, "encode_empty_table_as_object"), 1, true)))
	r.SetEnv(mod, "encode_number_precision", rt.FunctionValue(rt.NewGoFunction(state.encodeNumberPrecision, moduleFuncName(state, "encode_number_precision"), 1, true)))
	r.SetEnv(mod, "encode_escape_forward_slash", rt.FunctionValue(rt.NewGoFunction(state.encodeEscapeForwardSlash, moduleFuncName(state, "encode_escape_forward_slash"), 1, true)))
	r.SetEnv(mod, "encode_skip_unsupported_value_types", rt.FunctionValue(rt.NewGoFunction(state.encodeSkipUnsupportedValueTypes, moduleFuncName(state, "encode_skip_unsupported_value_types"), 1, true)))
	r.SetEnv(mod, "encode_indent", rt.FunctionValue(rt.NewGoFunction(state.encodeIndent, moduleFuncName(state, "encode_indent"), 1, true)))
	r.SetEnv(mod, "decode_array_with_array_mt", rt.FunctionValue(rt.NewGoFunction(state.decodeArrayWithArrayMT, moduleFuncName(state, "decode_array_with_array_mt"), 1, true)))
	r.SetEnv(mod, "decode_allow_comment", rt.FunctionValue(rt.NewGoFunction(state.decodeAllowComment, moduleFuncName(state, "decode_allow_comment"), 1, true)))

	return mod
}

func moduleFuncName(state *moduleState, suffix string) string {
	if state.safe {
		return "cjson.safe." + suffix
	}
	return "cjson." + suffix
}

func (s *moduleState) wrapError(err error) error {
	if !s.safe {
		return err
	}
	return nil
}

func (s *moduleState) encode(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := exactOneArg(c, moduleFuncName(s, "encode")); err != nil {
		return nil, err
	}
	encoded, err := s.encodeValue(t, c.Arg(0))
	if err != nil {
		if errors.Is(err, errSkipUnsupported) {
			return c.PushingNext1(t.Runtime, rt.StringValue("")), nil
		}
		if s.safe {
			return c.PushingNext(t.Runtime, rt.NilValue, rt.StringValue(err.Error())), nil
		}
		return nil, luaError(c, err.Error())
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(encoded)), nil
}

func (s *moduleState) decode(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := exactOneArg(c, moduleFuncName(s, "decode")); err != nil {
		return nil, err
	}
	input, err := c.StringArg(0)
	if err != nil {
		return nil, luaError(c, err.Error())
	}
	decoded, err := s.decodeValue(input)
	if err != nil {
		if s.safe {
			return c.PushingNext(t.Runtime, rt.NilValue, rt.StringValue(err.Error())), nil
		}
		return nil, luaError(c, err.Error())
	}
	return c.PushingNext1(t.Runtime, decoded), nil
}

func (s *moduleState) decodeInvalidNumbers(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "decode_invalid_numbers"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, invalidOptionError(c, moduleFuncName(s, "decode_invalid_numbers"), 1, c.Arg(0))
		}
		s.config.decodeInvalidNumbers = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.decodeInvalidNumbers)), nil
}

func (s *moduleState) encodeInvalidNumbers(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_invalid_numbers"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		mode, err := optionEncodeInvalidNumbers(c.Arg(0))
		if err != nil {
			return nil, invalidOptionError(c, moduleFuncName(s, "encode_invalid_numbers"), 1, c.Arg(0))
		}
		s.config.encodeInvalidNumbers = mode
	}
	return c.PushingNext1(t.Runtime, encodeInvalidNumbersValue(s.config.encodeInvalidNumbers)), nil
}

func (s *moduleState) encodeKeepBuffer(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_keep_buffer"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, typeArgError(c, moduleFuncName(s, "encode_keep_buffer"), 1, "boolean", c.Arg(0).TypeName())
		}
		s.config.encodeKeepBuffer = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.encodeKeepBuffer)), nil
}

func (s *moduleState) encodeMaxDepth(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_max_depth"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		if _, ok := c.Arg(0).TryString(); ok {
			if _, ok := rt.ToFloat(c.Arg(0)); !ok {
				return nil, typeArgError(c, moduleFuncName(s, "encode_max_depth"), 1, "number", "string")
			}
		}
		value, err := positiveIntArg(c.Arg(0))
		if err != nil {
			return nil, rangeArgError(c, moduleFuncName(s, "encode_max_depth"), 1, 1, 2147483647, c.Arg(0))
		}
		s.config.encodeMaxDepth = value
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(s.config.encodeMaxDepth)), nil
}

func (s *moduleState) decodeMaxDepth(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "decode_max_depth"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := positiveIntArg(c.Arg(0))
		if err != nil {
			return nil, rangeArgError(c, moduleFuncName(s, "decode_max_depth"), 1, 1, 2147483647, c.Arg(0))
		}
		s.config.decodeMaxDepth = value
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(s.config.decodeMaxDepth)), nil
}

func (s *moduleState) encodeSparseArray(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_sparse_array"), 4)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, invalidOptionError(c, moduleFuncName(s, "encode_sparse_array"), 1, c.Arg(0))
		}
		s.config.encodeSparseConvert = value
	}
	if c.NArgs() >= 2 && !c.Arg(1).IsNil() {
		value, err := positiveIntArg(c.Arg(1))
		if err != nil {
			return nil, rangeArgError(c, moduleFuncName(s, "encode_sparse_array"), 2, 1, 2147483647, c.Arg(1))
		}
		s.config.encodeSparseRatio = value
	}
	if c.NArgs() >= 3 && !c.Arg(2).IsNil() {
		value, err := positiveIntArg(c.Arg(2))
		if err != nil {
			return nil, rangeArgError(c, moduleFuncName(s, "encode_sparse_array"), 3, 1, 2147483647, c.Arg(2))
		}
		s.config.encodeSparseSafe = value
	}
	return c.PushingNext(t.Runtime,
		rt.BoolValue(s.config.encodeSparseConvert),
		rt.IntValue(s.config.encodeSparseRatio),
		rt.IntValue(s.config.encodeSparseSafe),
	), nil
}

func (s *moduleState) encodeEmptyTableAsObject(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_empty_table_as_object"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, invalidOptionError(c, moduleFuncName(s, "encode_empty_table_as_object"), 1, c.Arg(0))
		}
		s.config.encodeEmptyTableAsObject = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.encodeEmptyTableAsObject)), nil
}

func (s *moduleState) encodeNumberPrecision(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_number_precision"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		if _, ok := c.Arg(0).TryString(); ok {
			if _, ok := rt.ToFloat(c.Arg(0)); !ok {
				return nil, typeArgError(c, moduleFuncName(s, "encode_number_precision"), 1, "number", "string")
			}
		}
		value, err := positiveIntArg(c.Arg(0))
		if err != nil {
			return nil, rangeArgError(c, moduleFuncName(s, "encode_number_precision"), 1, 1, 16, c.Arg(0))
		}
		if value > 16 {
			return nil, rangeArgError(c, moduleFuncName(s, "encode_number_precision"), 1, 1, 16, c.Arg(0))
		}
		s.config.encodeNumberPrecision = value
	}
	return c.PushingNext1(t.Runtime, rt.IntValue(s.config.encodeNumberPrecision)), nil
}

func (s *moduleState) encodeEscapeForwardSlash(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_escape_forward_slash"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, luaError(c, err.Error())
		}
		s.config.encodeEscapeForwardSlash = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.encodeEscapeForwardSlash)), nil
}

func (s *moduleState) encodeSkipUnsupportedValueTypes(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_skip_unsupported_value_types"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, luaError(c, err.Error())
		}
		s.config.encodeSkipUnsupportedTypes = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.encodeSkipUnsupportedTypes)), nil
}

func (s *moduleState) encodeIndent(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "encode_indent"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := c.StringArg(0)
		if err != nil {
			return nil, luaError(c, err.Error())
		}
		s.config.encodeIndent = value
	}
	return c.PushingNext1(t.Runtime, rt.StringValue(s.config.encodeIndent)), nil
}

func (s *moduleState) decodeArrayWithArrayMT(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "decode_array_with_array_mt"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, luaError(c, err.Error())
		}
		s.config.decodeArrayWithArrayMT = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.decodeArrayWithArrayMT)), nil
}

func (s *moduleState) decodeAllowComment(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if len(c.Etc()) > 0 {
		return nil, tooManyArgsError(c, moduleFuncName(s, "decode_allow_comment"), 2)
	}
	if c.NArgs() >= 1 && !c.Arg(0).IsNil() {
		value, err := optionBool(c.Arg(0))
		if err != nil {
			return nil, luaError(c, err.Error())
		}
		s.config.decodeAllowComment = value
	}
	return c.PushingNext1(t.Runtime, rt.BoolValue(s.config.decodeAllowComment)), nil
}

func optionBool(v rt.Value) (bool, error) {
	if b, ok := v.TryBool(); ok {
		return b, nil
	}
	if s, ok := v.TryString(); ok {
		switch s {
		case "on":
			return true, nil
		case "off":
			return false, nil
		}
	}
	if s, ok := v.TryString(); ok {
		return false, fmt.Errorf("invalid option %q", s)
	}
	return false, fmt.Errorf("invalid option")
}

func optionEncodeInvalidNumbers(v rt.Value) (invalidNumberMode, error) {
	if b, ok := v.TryBool(); ok {
		if b {
			return invalidNumbersAllow, nil
		}
		return invalidNumbersReject, nil
	}
	if s, ok := v.TryString(); ok {
		switch s {
		case "on":
			return invalidNumbersAllow, nil
		case "off":
			return invalidNumbersReject, nil
		case "null":
			return invalidNumbersNull, nil
		}
		return invalidNumbersReject, fmt.Errorf("invalid option %q", s)
	}
	return invalidNumbersReject, fmt.Errorf("invalid option")
}

func encodeInvalidNumbersValue(mode invalidNumberMode) rt.Value {
	switch mode {
	case invalidNumbersAllow:
		return rt.BoolValue(true)
	case invalidNumbersNull:
		return rt.StringValue("null")
	default:
		return rt.BoolValue(false)
	}
}

func positiveIntArg(v rt.Value) (int64, error) {
	value, ok := rt.ToInt(v)
	if !ok || value <= 0 {
		return 0, fmt.Errorf("expected positive integer")
	}
	return value, nil
}

func luaError(c *rt.GoCont, msg string) error {
	return rt.NewError(rt.StringValue(msg)).AddContext(c, 0)
}

func registerPreload(r *rt.Runtime, name string, load func(*rt.Runtime) (rt.Value, func())) {
	pkg := rt.RawGet(r.GlobalEnv(), rt.StringValue("package")).AsTable()
	preload := pkg.Get(rt.StringValue("preload")).AsTable()
	loaderFunc := rt.NewGoFunction(func(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
		mod, _ := load(t.Runtime)
		return c.PushingNext1(t.Runtime, mod), nil
	}, "preload:"+name, 1, false)
	preload.Set(rt.StringValue(name), rt.FunctionValue(loaderFunc))
}

func exactOneArg(c *rt.GoCont, name string) error {
	if c.NArgs() != 1 || len(c.Etc()) > 0 {
		return luaError(c, fmt.Sprintf("bad argument #1 to '%s' (expected 1 argument)", name))
	}
	return nil
}

func tooManyArgsError(c *rt.GoCont, name string, argIndex int) error {
	return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (found too many arguments)", argIndex, name))
}

func typeArgError(c *rt.GoCont, name string, argIndex int, expected string, got string) error {
	return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (%s expected, got %s)", argIndex, name, expected, got))
}

func rangeArgError(c *rt.GoCont, name string, argIndex int, min int64, max int64, arg rt.Value) error {
	if _, ok := arg.TryString(); ok {
		return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (expected integer between %d and %d)", argIndex, name, min, max))
	}
	if _, ok := rt.ToFloat(arg); !ok {
		return typeArgError(c, name, argIndex, "number", arg.TypeName())
	}
	return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (expected integer between %d and %d)", argIndex, name, min, max))
}

func invalidOptionError(c *rt.GoCont, name string, argIndex int, arg rt.Value) error {
	if s, ok := arg.TryString(); ok {
		return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (invalid option '%s')", argIndex, name, s))
	}
	if i, ok := rt.ToInt(arg); ok {
		return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (invalid option '%d')", argIndex, name, i))
	}
	return luaError(c, fmt.Sprintf("bad argument #%d to '%s' (invalid option)", argIndex, name))
}
