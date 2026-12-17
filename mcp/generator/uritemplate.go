package generator

import "strings"

// uriTemplateVars returns the variable names in an RFC 6570 URI template, in order of first
// use. It returns nil for a URI with no variables, and for a malformed template: an unclosed
// or nested brace, or an empty or invalid variable name.
func uriTemplateVars(uri string) []string {
	var names []string
	seen := map[string]bool{}
	for rest := uri; ; {
		open := strings.IndexAny(rest, "{}")
		if open < 0 {
			break
		}
		if rest[open] == '}' {
			return nil
		}
		end := strings.IndexAny(rest[open+1:], "{}")
		if end < 0 || rest[open+1+end] == '{' {
			return nil
		}
		expr := rest[open+1 : open+1+end]
		rest = rest[open+1+end+1:]
		if expr != "" && strings.ContainsRune("+#./;?&=,!@|", rune(expr[0])) {
			expr = expr[1:]
		}
		for _, spec := range strings.Split(expr, ",") {
			name := spec
			if i := strings.IndexByte(name, ':'); i >= 0 {
				name = name[:i]
			}
			name = strings.TrimSuffix(name, "*")
			if !validVarName(name) {
				return nil
			}
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// validVarName reports whether name is an RFC 6570 varname: ALPHA, DIGIT, "_", "." or a
// percent-encoded triplet, with single dots between the parts.
func validVarName(name string) bool {
	if name == "" || name[0] == '.' || name[len(name)-1] == '.' {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c == '.':
			if name[i-1] == '.' {
				return false
			}
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_':
		case c == '%' && i+2 < len(name) && isHex(name[i+1]) && isHex(name[i+2]):
			i += 2
		default:
			return false
		}
	}
	return true
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
