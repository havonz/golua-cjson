package goluacjson

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	rt "github.com/arnodel/golua/runtime"
)

var errSkipUnsupported = errors.New("skip unsupported value")

func (s *moduleState) encodeValue(t *rt.Thread, v rt.Value) (string, error) {
	return s.encodeValueDepth(t, v, 1, &encodeCtx{seen: map[*rt.Table]struct{}{}})
}

func (s *moduleState) encodeValueDepth(t *rt.Thread, v rt.Value, depth int64, ctx *encodeCtx) (string, error) {
	eqNull, _ := rt.RawEqual(v, s.nullValue)
	if eqNull || v.IsNil() {
		return "null", nil
	}
	eqEmptyArray, _ := rt.RawEqual(v, s.emptyArrayValue)
	if eqEmptyArray {
		return "[]", nil
	}

	switch v.TypeName() {
	case "boolean":
		if b, _ := v.TryBool(); b {
			return "true", nil
		}
		return "false", nil
	case "number":
		return s.encodeNumber(v)
	case "string":
		str, _ := v.TryString()
		return s.encodeString(str), nil
	case "table":
		return s.encodeTable(t, rt.TableValue(v.AsTable()), depth, ctx)
	case "function", "thread", "userdata":
		if s.config.encodeSkipUnsupportedTypes {
			return "", errSkipUnsupported
		}
		return "", fmt.Errorf("Cannot serialise %s: type not supported", v.TypeName())
	default:
		if s.config.encodeSkipUnsupportedTypes {
			return "", errSkipUnsupported
		}
		return "", fmt.Errorf("Cannot serialise %s: type not supported", v.TypeName())
	}
}

func (s *moduleState) encodeNumber(v rt.Value) (string, error) {
	if i, ok := v.TryInt(); ok {
		return strconv.FormatInt(i, 10), nil
	}
	f, _ := v.TryFloat()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		switch s.config.encodeInvalidNumbers {
		case invalidNumbersAllow:
			switch {
			case math.IsNaN(f):
				return "NaN", nil
			case math.IsInf(f, 1):
				return "Infinity", nil
			default:
				return "-Infinity", nil
			}
		case invalidNumbersNull:
			return "null", nil
		default:
			return "", fmt.Errorf("Cannot serialise number: must not be NaN or Infinity")
		}
	}
	return strconv.FormatFloat(f, 'g', int(s.config.encodeNumberPrecision), 64), nil
}

func (s *moduleState) encodeString(str string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(str); i++ {
		ch := str[i]
		switch ch {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '/':
			if s.config.encodeEscapeForwardSlash {
				b.WriteString(`\/`)
			} else {
				b.WriteByte('/')
			}
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if ch < 0x20 || ch == 0x7f {
				b.WriteString(fmt.Sprintf(`\u%04x`, ch))
			} else {
				b.WriteByte(ch)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func (s *moduleState) encodeTable(t *rt.Thread, v rt.Value, depth int64, ctx *encodeCtx) (string, error) {
	if depth > s.config.encodeMaxDepth {
		return "", fmt.Errorf("Cannot serialise, excessive nesting (%d)", depth)
	}
	tbl := v.AsTable()

	if tbl.Metatable() == s.arrayMT {
		return s.encodeArrayTable(t, v, tbl, tableLength(tbl), depth+1, true, ctx)
	}
	if tbl.Metatable() == s.emptyArrayMT && maxNumericIndex(tbl) == 0 && tableEntryCount(tbl) == 0 {
		return "[]", nil
	}

	class := classifyTable(tbl)
	switch class.kind {
	case tableKindEmpty:
		if t != nil {
			if length, err := rt.IntLen(t, v); err == nil && length > 0 {
				return s.encodeArrayTable(t, v, tbl, int(length), depth+1, true, ctx)
			}
		}
		if s.config.encodeEmptyTableAsObject {
			return "{}", nil
		}
		return "[]", nil
	case tableKindArray:
		if s.config.encodeSparseRatio > 0 && class.maxIndex > s.config.encodeSparseSafe && class.maxIndex > int64(class.count)*s.config.encodeSparseRatio {
			if s.config.encodeSparseConvert {
				return s.encodeObjectTable(t, tbl, depth+1, ctx)
			}
			return "", fmt.Errorf("Cannot serialise table: excessively sparse array")
		}
		return s.encodeArrayTable(t, v, tbl, int(class.maxIndex), depth+1, false, ctx)
	default:
		return s.encodeObjectTable(t, tbl, depth+1, ctx)
	}
}

func (s *moduleState) encodeArrayTable(t *rt.Thread, tableValue rt.Value, tbl *rt.Table, length int, depth int64, forceArray bool, ctx *encodeCtx) (string, error) {
	parts := make([]string, 0, length)
	for i := 1; i <= length; i++ {
		item := tbl.Get(rt.IntValue(int64(i)))
		if forceArray && item.IsNil() && t != nil {
			if proxied, err := rt.Index(t, tableValue, rt.IntValue(int64(i))); err == nil {
				item = proxied
			}
		}
		if item.IsNil() && !forceArray {
			parts = append(parts, "null")
			continue
		}
		if item.IsNil() && forceArray {
			parts = append(parts, "null")
			continue
		}
		encoded, err := s.encodeValueDepth(t, item, depth, ctx)
		if err != nil {
			if errors.Is(err, errSkipUnsupported) {
				continue
			}
			return "", err
		}
		parts = append(parts, encoded)
	}
	if s.config.encodeIndent != "" && len(parts) > 0 {
		return s.formatArray(parts, depth-2), nil
	}
	return "[" + strings.Join(parts, ",") + "]", nil
}

func (s *moduleState) encodeObjectTable(t *rt.Thread, tbl *rt.Table, depth int64, ctx *encodeCtx) (string, error) {
	parts := []string{}
	forEachTableEntry(tbl, func(key, value rt.Value) bool {
		keyText, ok, err := encodeObjectKey(key)
		if err != nil {
			parts = []string{"__ERROR__" + err.Error()}
			return false
		}
		if !ok {
			return true
		}
		encoded, err := s.encodeValueDepth(t, value, depth, ctx)
		if err != nil {
			if errors.Is(err, errSkipUnsupported) {
				return true
			}
			parts = []string{"__ERROR__" + err.Error()}
			return false
		}
		parts = append(parts, s.encodeString(keyText)+":"+encoded)
		return true
	})
	if len(parts) == 1 && strings.HasPrefix(parts[0], "__ERROR__") {
		return "", errors.New(strings.TrimPrefix(parts[0], "__ERROR__"))
	}
	if s.config.encodeIndent != "" && len(parts) > 0 {
		return s.formatObject(parts, depth-2), nil
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

func encodeObjectKey(key rt.Value) (string, bool, error) {
	if s, ok := key.TryString(); ok {
		return s, true, nil
	}
	if i, ok := key.TryInt(); ok {
		return strconv.FormatInt(i, 10), true, nil
	}
	if f, ok := key.TryFloat(); ok {
		return strconv.FormatFloat(f, 'g', -1, 64), true, nil
	}
	return "", false, fmt.Errorf("Cannot serialise %s: table key must be a number or string", key.TypeName())
}

func (s *moduleState) formatArray(parts []string, depth int64) string {
	indent := strings.Repeat(s.config.encodeIndent, int(depth))
	childIndent := indent + s.config.encodeIndent
	return "[\n" + childIndent + strings.Join(parts, ",\n"+childIndent) + "\n" + indent + "]"
}

func (s *moduleState) formatObject(parts []string, depth int64) string {
	indent := strings.Repeat(s.config.encodeIndent, int(depth))
	childIndent := indent + s.config.encodeIndent
	for i, part := range parts {
		parts[i] = strings.Replace(part, ":", ": ", 1)
	}
	return "{\n" + childIndent + strings.Join(parts, ",\n"+childIndent) + "\n" + indent + "}"
}

type tableKind uint8

const (
	tableKindEmpty tableKind = iota
	tableKindArray
	tableKindObject
)

type tableClassification struct {
	kind     tableKind
	count    int
	maxIndex int64
}

type encodeCtx struct {
	seen map[*rt.Table]struct{}
}

func classifyTable(tbl *rt.Table) tableClassification {
	class := tableClassification{kind: tableKindEmpty}
	forEachTableEntry(tbl, func(key, _ rt.Value) bool {
		if idx, ok := key.TryInt(); ok && idx > 0 {
			class.kind = tableKindArray
			class.count++
			if idx > class.maxIndex {
				class.maxIndex = idx
			}
			return true
		}
		class.kind = tableKindObject
		return false
	})
	if class.kind == tableKindEmpty && tableEntryCount(tbl) > 0 {
		return tableClassification{kind: tableKindObject}
	}
	if class.kind == tableKindArray && class.count == 0 {
		class.kind = tableKindEmpty
	}
	if class.kind == tableKindArray {
		allNumeric := true
		forEachTableEntry(tbl, func(key, _ rt.Value) bool {
			if idx, ok := key.TryInt(); !ok || idx <= 0 {
				allNumeric = false
				return false
			}
			return true
		})
		if !allNumeric {
			return tableClassification{kind: tableKindObject}
		}
	}
	return class
}

func tableEntryCount(tbl *rt.Table) int {
	count := 0
	forEachTableEntry(tbl, func(_, _ rt.Value) bool {
		count++
		return true
	})
	return count
}

func tableLength(tbl *rt.Table) int {
	return int(tbl.Len())
}
