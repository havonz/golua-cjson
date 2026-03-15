package goluacjson

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	rt "github.com/arnodel/golua/runtime"
)

type decoder struct {
	state *moduleState
	input string
	pos   int
	err   error
}

var strictJSONNumber = regexp.MustCompile(`^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?$`)

func (s *moduleState) decodeValue(input string) (rt.Value, error) {
	if hasUnsupportedUTFPrefix(input) {
		return rt.NilValue, fmt.Errorf("JSON parser does not support UTF-16 or UTF-32")
	}
	d := &decoder{state: s, input: input}
	value, err := d.parseValue(1)
	if err != nil {
		return rt.NilValue, err
	}
	d.skipSpace()
	if d.err != nil {
		return rt.NilValue, d.err
	}
	if d.pos != len(d.input) {
		return rt.NilValue, fmt.Errorf("Expected the end but found %s at character %d", tokenName(d.input[d.pos]), d.pos+1)
	}
	return value, nil
}

func hasUnsupportedUTFPrefix(input string) bool {
	if len(input) < 2 {
		return false
	}
	switch {
	case strings.HasPrefix(input, "\x00\""),
		strings.HasPrefix(input, "\"\x00"),
		strings.HasPrefix(input, "\x00\x00\x00\""),
		strings.HasPrefix(input, "\"\x00\x00\x00"):
		return true
	default:
		return false
	}
}

func (d *decoder) parseValue(depth int64) (rt.Value, error) {
	d.skipSpace()
	if d.err != nil {
		return rt.NilValue, d.err
	}
	if d.pos >= len(d.input) {
		return rt.NilValue, fmt.Errorf("Expected value but found T_END at character %d", d.pos+1)
	}
	switch d.input[d.pos] {
	case '"':
		s, err := d.parseString()
		if err != nil {
			return rt.NilValue, err
		}
		return rt.StringValue(s), nil
	case '{':
		return d.parseObject(depth)
	case '[':
		return d.parseArray(depth)
	case 't':
		if strings.HasPrefix(d.input[d.pos:], "true") {
			d.pos += 4
			return rt.BoolValue(true), nil
		}
	case 'f':
		if strings.HasPrefix(d.input[d.pos:], "false") {
			d.pos += 5
			return rt.BoolValue(false), nil
		}
	case 'n':
		if strings.HasPrefix(d.input[d.pos:], "null") {
			d.pos += 4
			return d.state.nullValue, nil
		}
	}
	if d.state.config.decodeInvalidNumbers {
		if value, ok := d.parseNamedInvalidNumber(); ok {
			return value, nil
		}
	}
	return d.parseNumber()
}

func (d *decoder) parseObject(depth int64) (rt.Value, error) {
	if depth > d.state.config.decodeMaxDepth {
		return rt.NilValue, fmt.Errorf("Found too many nested data structures (%d) at character %d", depth, d.pos+1)
	}
	obj := rt.NewTable()
	d.pos++
	d.skipSpace()
	if d.match('}') {
		return rt.TableValue(obj), nil
	}
	for {
		d.skipSpace()
		if d.pos >= len(d.input) || d.input[d.pos] != '"' {
			return rt.NilValue, fmt.Errorf("Expected object key string but found invalid token at character %d", d.pos+1)
		}
		key, err := d.parseString()
		if err != nil {
			return rt.NilValue, rewriteObjectKeyError(err)
		}
		d.skipSpace()
		if !d.match(':') {
			return rt.NilValue, fmt.Errorf("Expected colon but found invalid token at character %d", d.pos+1)
		}
		value, err := d.parseValue(depth + 1)
		if err != nil {
			return rt.NilValue, err
		}
		obj.Set(rt.StringValue(key), value)
		d.skipSpace()
		if d.match('}') {
			return rt.TableValue(obj), nil
		}
		if !d.match(',') {
			return rt.NilValue, fmt.Errorf("Expected comma or object end but found %s at character %d", tokenName(d.input[d.pos]), d.pos+1)
		}
	}
}

func (d *decoder) parseArray(depth int64) (rt.Value, error) {
	if depth > d.state.config.decodeMaxDepth {
		return rt.NilValue, fmt.Errorf("Found too many nested data structures (%d) at character %d", depth, d.pos+1)
	}
	arr := rt.NewTable()
	d.pos++
	d.skipSpace()
	if d.match(']') {
		if d.state.config.decodeArrayWithArrayMT {
			arr.SetMetatable(d.state.arrayMT)
		}
		return rt.TableValue(arr), nil
	}
	index := int64(1)
	for {
		value, err := d.parseValue(depth + 1)
		if err != nil {
			return rt.NilValue, err
		}
		arr.Set(rt.IntValue(index), value)
		index++
		d.skipSpace()
		if d.match(']') {
			if d.state.config.decodeArrayWithArrayMT {
				arr.SetMetatable(d.state.arrayMT)
			}
			return rt.TableValue(arr), nil
		}
		if !d.match(',') {
			return rt.NilValue, fmt.Errorf("Expected comma or array end but found %s at character %d", tokenName(d.input[d.pos]), d.pos+1)
		}
	}
}

func (d *decoder) parseString() (string, error) {
	d.pos++
	var b strings.Builder
	for d.pos < len(d.input) {
		ch := d.input[d.pos]
		d.pos++
		switch ch {
		case '"':
			return b.String(), nil
		case '\\':
			if d.pos >= len(d.input) {
				return "", fmt.Errorf("Expected value but found invalid escape code at character %d", d.pos+1)
			}
			esc := d.input[d.pos]
			d.pos++
			switch esc {
			case '"', '\\', '/':
				b.WriteByte(esc)
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'u':
				r, err := d.parseUnicodeEscape()
				if err != nil {
					return "", err
				}
				b.WriteString(r)
			default:
				return "", fmt.Errorf("Expected value but found invalid escape code at character %d", d.pos-1)
			}
		default:
			b.WriteByte(ch)
		}
	}
	return "", fmt.Errorf("Expected value but found invalid token at character %d", d.pos+1)
}

func (d *decoder) parseUnicodeEscape() (string, error) {
	if d.pos+4 > len(d.input) {
		return "", fmt.Errorf("Expected value but found invalid unicode escape code at character %d", d.pos-1)
	}
	code, err := strconv.ParseUint(d.input[d.pos:d.pos+4], 16, 64)
	if err != nil {
		return "", fmt.Errorf("Expected value but found invalid unicode escape code at character %d", d.pos-1)
	}
	d.pos += 4
	r := rune(code)
	if utf16.IsSurrogate(r) {
		if d.pos+6 > len(d.input) || d.input[d.pos:d.pos+2] != `\u` {
			return "", fmt.Errorf("Expected value but found invalid unicode escape code at character %d", d.pos-5)
		}
		code2, err := strconv.ParseUint(d.input[d.pos+2:d.pos+6], 16, 64)
		if err != nil {
			return "", fmt.Errorf("Expected value but found invalid unicode escape code at character %d", d.pos-5)
		}
		d.pos += 6
		r = utf16.DecodeRune(r, rune(code2))
		if r == utf8.RuneError {
			return "", fmt.Errorf("Expected value but found invalid unicode escape code at character %d", d.pos-11)
		}
	}
	return string(r), nil
}

func (d *decoder) parseNumber() (rt.Value, error) {
	start := d.pos
	if !d.state.config.decodeInvalidNumbers {
		if !startsJSONNumber(d.input[d.pos]) {
			return rt.NilValue, fmt.Errorf("Expected value but found invalid token at character %d", start+1)
		}
		if d.input[d.pos] == '0' && d.pos+1 < len(d.input) {
			next := d.input[d.pos+1]
			if (next >= '0' && next <= '9') || next == 'x' || next == 'X' {
				return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
			}
		}
		end := scanStrictNumber(d.input, d.pos)
		if end == d.pos {
			return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
		}
		token := d.input[d.pos:end]
		d.pos = end
		if strings.ContainsAny(token, ".eE") {
			f, err := strconv.ParseFloat(token, 64)
			if err != nil {
				return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
			}
			return rt.FloatValue(f), nil
		}
		if i, err := strconv.ParseInt(token, 10, 64); err == nil {
			return rt.IntValue(i), nil
		}
		return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
	}
	for d.pos < len(d.input) {
		ch := d.input[d.pos]
		if isNumberTokenChar(ch) {
			d.pos++
			continue
		}
		break
	}
	token := d.input[start:d.pos]
	if token == "" {
		return rt.NilValue, fmt.Errorf("Expected value but found invalid token at character %d", start+1)
	}
	if d.state.config.decodeInvalidNumbers {
		if value, ok := parseInvalidNumericToken(token); ok {
			return value, nil
		}
		if startsJSONNumber(token[0]) {
			end := scanStrictNumber(token, 0)
			if end > 0 {
				prefix := token[:end]
				d.pos = start + end
				if strings.ContainsAny(prefix, ".eE") {
					f, err := strconv.ParseFloat(prefix, 64)
					if err != nil {
						return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
					}
					return rt.FloatValue(f), nil
				}
				if i, err := strconv.ParseInt(prefix, 10, 64); err == nil {
					return rt.IntValue(i), nil
				}
			}
		} else {
			return rt.NilValue, fmt.Errorf("Expected value but found invalid token at character %d", start+1)
		}
	}
	if strings.ContainsAny(token, ".eE") {
		f, err := strconv.ParseFloat(token, 64)
		if err != nil {
			return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
		}
		return rt.FloatValue(f), nil
	}
	if i, err := strconv.ParseInt(token, 10, 64); err == nil {
		return rt.IntValue(i), nil
	}
	f, err := strconv.ParseFloat(token, 64)
	if err != nil {
		return rt.NilValue, fmt.Errorf("Expected value but found invalid number at character %d", start+1)
	}
	return rt.FloatValue(f), nil
}

func (d *decoder) skipSpace() {
	for d.pos < len(d.input) {
		switch d.input[d.pos] {
		case ' ', '\n', '\r', '\t':
			d.pos++
		case '/':
			if !d.state.config.decodeAllowComment || d.pos+1 >= len(d.input) {
				return
			}
			switch d.input[d.pos+1] {
			case '/':
				d.pos += 2
				for d.pos < len(d.input) && d.input[d.pos] != '\n' && d.input[d.pos] != '\r' {
					d.pos++
				}
			case '*':
				end := strings.Index(d.input[d.pos+2:], "*/")
				if end < 0 {
					d.err = fmt.Errorf("Expected the end but found unclosed multi-line comment at character %d", len(d.input)+1)
					d.pos = len(d.input)
					return
				}
				d.pos += end + 4
			default:
				return
			}
		default:
			return
		}
	}
}

func (d *decoder) match(ch byte) bool {
	if d.pos < len(d.input) && d.input[d.pos] == ch {
		d.pos++
		return true
	}
	return false
}

func (d *decoder) parseNamedInvalidNumber() (rt.Value, bool) {
	rest := d.input[d.pos:]
	for _, candidate := range []struct {
		text  string
		value rt.Value
	}{
		{"+Infinity", rt.FloatValue(math.Inf(1))},
		{"Infinity", rt.FloatValue(math.Inf(1))},
		{"-Infinity", rt.FloatValue(math.Inf(-1))},
		{"+Inf", rt.FloatValue(math.Inf(1))},
		{"Inf", rt.FloatValue(math.Inf(1))},
		{"-Inf", rt.FloatValue(math.Inf(-1))},
		{"+NaN", rt.FloatValue(math.NaN())},
		{"NaN", rt.FloatValue(math.NaN())},
		{"-NaN", rt.FloatValue(math.NaN())},
	} {
		if strings.HasPrefix(rest, candidate.text) {
			d.pos += len(candidate.text)
			return candidate.value, true
		}
	}
	return rt.NilValue, false
}

func parseInvalidNumericToken(token string) (rt.Value, bool) {
	switch token {
	case "+Infinity", "Infinity", "+Inf", "Inf":
		return rt.FloatValue(math.Inf(1)), true
	case "-Infinity", "-Inf":
		return rt.FloatValue(math.Inf(-1)), true
	case "+NaN", "NaN", "-NaN":
		return rt.FloatValue(math.NaN()), true
	}
	if strings.HasPrefix(token, "0x") || strings.HasPrefix(token, "-0x") || strings.HasPrefix(token, "+0x") {
		if f, err := strconv.ParseFloat(token, 64); err == nil {
			return rt.FloatValue(f), true
		}
	}
	if f, err := strconv.ParseFloat(token, 64); err == nil {
		if strings.HasPrefix(token, "0") && len(token) > 1 && token[1] != '.' && token[1] != 'e' && token[1] != 'E' {
			if math.Trunc(f) == f {
				return rt.IntValue(int64(f)), true
			}
			return rt.FloatValue(f), true
		}
	}
	return rt.NilValue, false
}

func isNumberTokenChar(ch byte) bool {
	switch {
	case ch >= '0' && ch <= '9':
		return true
	case ch >= 'a' && ch <= 'z':
		return true
	case ch >= 'A' && ch <= 'Z':
		return true
	case strings.ContainsRune("+-.xXpP", rune(ch)):
		return true
	default:
		return false
	}
}

func tokenName(ch byte) string {
	switch {
	case ch == ',':
		return "T_COMMA"
	case ch >= '0' && ch <= '9':
		return "T_INTEGER"
	default:
		return "invalid token"
	}
}

func startsJSONNumber(ch byte) bool {
	return ch == '-' || (ch >= '0' && ch <= '9')
}

func scanStrictNumber(input string, pos int) int {
	i := pos
	if i < len(input) && input[i] == '-' {
		i++
	}
	if i >= len(input) {
		return pos
	}
	if input[i] == '0' {
		i++
	} else if input[i] >= '1' && input[i] <= '9' {
		for i < len(input) && input[i] >= '0' && input[i] <= '9' {
			i++
		}
	} else {
		return pos
	}
	if i < len(input) && input[i] == '.' {
		if i+1 >= len(input) || input[i+1] < '0' || input[i+1] > '9' {
			return i
		}
		i++
		for i < len(input) && input[i] >= '0' && input[i] <= '9' {
			i++
		}
	}
	if i < len(input) && (input[i] == 'e' || input[i] == 'E') {
		j := i + 1
		if j < len(input) && (input[j] == '+' || input[j] == '-') {
			j++
		}
		if j >= len(input) || input[j] < '0' || input[j] > '9' {
			return i
		}
		i = j + 1
		for i < len(input) && input[i] >= '0' && input[i] <= '9' {
			i++
		}
	}
	return i
}

func rewriteObjectKeyError(err error) error {
	msg := err.Error()
	msg = strings.Replace(msg, "Expected value but found invalid escape code", "Expected object key string but found invalid escape code", 1)
	msg = strings.Replace(msg, "Expected value but found invalid unicode escape code", "Expected object key string but found invalid unicode escape code", 1)
	return errors.New(msg)
}
