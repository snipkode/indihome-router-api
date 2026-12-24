package huawei

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// JSCall is a `new Constructor(arg1, arg2, ...)` call found in a router page.
type JSCall struct {
	Name string
	Args []string
}

// ExtractConstructors scans a page for all `new Name(...)` calls and returns
// their decoded string arguments. Nested calls such as
// `new Array(new stOpticInfo(...), null)` are found as well.
func ExtractConstructors(body string) []JSCall {
	var calls []JSCall
	for i := 0; i < len(body); i++ {
		if !matchKeywordAt(body, i, "new") {
			continue
		}
		j := i + 3
		// `new` must be followed by whitespace and a constructor name.
		if j >= len(body) || !isSpaceByte(body[j]) {
			continue
		}
		for j < len(body) && isSpaceByte(body[j]) {
			j++
		}
		start := j
		for j < len(body) && isJSIdentChar(body[j]) {
			j++
		}
		if j == start {
			continue
		}
		name := body[start:j]
		for j < len(body) && isSpaceByte(body[j]) {
			j++
		}
		if j >= len(body) || body[j] != '(' {
			continue
		}
		args, ok := parseCallArgs(body, j+1)
		if !ok {
			continue
		}
		calls = append(calls, JSCall{Name: name, Args: args})
		// Continue scanning right after the opening paren so nested `new`
		// expressions inside the arguments are discovered too.
		i = j
	}
	return calls
}

// FindCalls returns the decoded arguments of every call whose constructor
// name matches one of names (case-insensitive).
func FindCalls(body string, names ...string) [][]string {
	want := make(map[string]struct{}, len(names))
	for _, n := range names {
		want[strings.ToLower(n)] = struct{}{}
	}
	var out [][]string
	for _, c := range ExtractConstructors(body) {
		if _, ok := want[strings.ToLower(c.Name)]; ok {
			out = append(out, c.Args)
		}
	}
	return out
}

func parseCallArgs(body string, pos int) ([]string, bool) {
	var args []string
	var cur strings.Builder
	depth := 1
	var quote byte
	escaped := false

	for i := pos; i < len(body); i++ {
		ch := body[i]
		if quote != 0 {
			if escaped {
				cur.WriteByte(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				cur.WriteByte(ch)
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			cur.WriteByte(ch)
			continue
		}

		switch ch {
		case '"', '\'':
			quote = ch
			cur.WriteByte(ch)
		case '(', '[', '{':
			depth++
			cur.WriteByte(ch)
		case ')':
			if depth == 1 {
				args = append(args, decodeArg(cur.String()))
				return trimTrailingEmpty(args), true
			}
			depth--
			cur.WriteByte(ch)
		case ']', '}':
			if depth > 1 {
				depth--
			}
			cur.WriteByte(ch)
		case ',':
			if depth == 1 {
				args = append(args, decodeArg(cur.String()))
				cur.Reset()
			} else {
				cur.WriteByte(ch)
			}
		default:
			cur.WriteByte(ch)
		}
	}
	return nil, false
}

func trimTrailingEmpty(args []string) []string {
	for len(args) > 0 && args[len(args)-1] == "" {
		args = args[:len(args)-1]
	}
	return args
}

func decodeArg(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return html.UnescapeString(DecodeJSString(s[1 : len(s)-1]))
		}
	}
	return s
}

// DecodeJSString decodes router-style JS string escapes, especially \xHH
// byte escapes (Huawei ONT pages hex-escape dots, dashes, colons, ...).
func DecodeJSString(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			out = append(out, s[i])
			continue
		}
		next := s[i+1]
		if next == 'x' || next == 'X' {
			if i+3 < len(s) {
				if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
					out = append(out, byte(v))
					i += 3
					continue
				}
			}
			out = append(out, s[i])
			continue
		}
		if next == 'u' && i+5 < len(s) {
			if v, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
				out = utf8.AppendRune(out, rune(v))
				i += 5
				continue
			}
		}
		i++
		switch next {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		default:
			out = append(out, next)
		}
	}
	return string(out)
}

var varAssignRe = regexp.MustCompile(`(?m)\bvar\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(?:'([^'\\]*(?:\\.[^'\\]*)*)'|"([^"\\]*(?:\\.[^"\\]*)*)"|(-?(?:0x[0-9a-fA-F]+|\d+(?:\.\d+)?))\s*;)`)

// ExtractVars returns simple scalar `var name = 'value';` assignments from a
// page. Complex values (arrays, objects, function calls) are ignored.
func ExtractVars(body string) map[string]string {
	out := map[string]string{}
	for _, m := range varAssignRe.FindAllStringSubmatch(body, -1) {
		name := m[1]
		switch {
		case m[4] != "":
			out[name] = m[4]
		case m[3] != "":
			out[name] = html.UnescapeString(DecodeJSString(m[3]))
		default:
			out[name] = html.UnescapeString(DecodeJSString(m[2]))
		}
	}
	return out
}

// FindVar returns the decoded value of `var name = '...'` (or "" when absent).
func FindVar(body, name string) string {
	return ExtractVars(body)[name]
}

func matchKeywordAt(body string, i int, kw string) bool {
	if !strings.HasPrefix(body[i:], kw) {
		return false
	}
	if i > 0 && isJSIdentChar(body[i-1]) {
		return false
	}
	return true
}

func isJSIdentChar(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}
