package html

import (
	"bytes"
)

// cssAttrSelectorRefs scans the raw document for <style> elements and collects the
// attribute name/value pairs referenced by CSS attribute selectors such as
// [type=text]. Both names and values are stored lowercased. The scan is
// conservative: unparsable constructs are skipped, never aborting the scan, so a
// selector may be missed only when the stylesheet itself is invalid.
func cssAttrSelectorRefs(doc []byte) map[string]map[string]struct{} {
	var refs map[string]map[string]struct{}
	i := 0
	for {
		start := indexStyleTag(doc, i)
		if start < 0 {
			return refs
		}
		gt := bytes.IndexByte(doc[start+6:], '>')
		if gt < 0 {
			return refs
		}
		contentStart := start + 6 + gt + 1
		end := indexCloseStyleTag(doc, contentStart)
		if end < 0 {
			return refs
		}
		refs = scanCSSAttrSelectors(doc[contentStart:end], refs)
		i = end + 2
	}
}

// indexStyleTag returns the offset of the next "<style" tag open (case-insensitive)
// at or after from, or -1. The byte after "style" must be '>', '/', or whitespace.
func indexStyleTag(doc []byte, from int) int {
	for i := from; i+6 < len(doc); i++ {
		if doc[i] == '<' && equalFoldAt(doc, i+1, "style") {
			if c := doc[i+6]; c == '>' || c == '/' || c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
				return i
			}
		}
	}
	return -1
}

// indexCloseStyleTag returns the offset of the next "</style" (case-insensitive) at
// or after from, or -1.
func indexCloseStyleTag(doc []byte, from int) int {
	for i := from; i+7 < len(doc); i++ {
		if doc[i] == '<' && doc[i+1] == '/' && equalFoldAt(doc, i+2, "style") {
			return i
		}
	}
	return -1
}

func equalFoldAt(b []byte, i int, s string) bool {
	for j := 0; j < len(s); j++ {
		c := b[i+j]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != s[j] {
			return false
		}
	}
	return true
}

// scanCSSAttrSelectors collects attribute name/value pairs from attribute selectors
// ([name=value]) in a CSS source, skipping comments and strings. Selector names and
// values are lowercased before being stored.
func scanCSSAttrSelectors(css []byte, refs map[string]map[string]struct{}) map[string]map[string]struct{} {
	i := 0
	for i < len(css) {
		switch c := css[i]; {
		case c == '/' && i+1 < len(css) && css[i+1] == '*':
			end := bytes.Index(css[i+2:], []byte("*/"))
			if end < 0 {
				return refs
			}
			i += 2 + end + 2
		case c == '"' || c == '\'':
			i = skipCSSString(css, i)
		case c == '[':
			name, value, ok, next := parseCSSAttrSelector(css, i)
			if ok {
				if refs == nil {
					refs = map[string]map[string]struct{}{}
				}
				key := string(toLowerASCII(name))
				inner := refs[key]
				if inner == nil {
					inner = map[string]struct{}{}
					refs[key] = inner
				}
				inner[string(toLowerASCII(value))] = struct{}{}
			}
			i = next
		default:
			i++
		}
	}
	return refs
}

// parseCSSAttrSelector parses an attribute selector starting at css[i] == '['. It
// returns the lowercased name and value when the selector has the form
// [name=value], and the offset at which scanning should continue (always > i).
func parseCSSAttrSelector(css []byte, i int) ([]byte, []byte, bool, int) {
	j := skipCSSWhitespace(css, i+1)
	name, j := readCSSIdent(css, j)
	j = skipCSSWhitespace(css, j)
	if j >= len(css) || css[j] != '=' {
		return nil, nil, false, i + 1
	}
	j = skipCSSWhitespace(css, j+1)
	var value []byte
	if j < len(css) && (css[j] == '"' || css[j] == '\'') {
		end := skipCSSString(css, j)
		if end <= j+1 {
			return nil, nil, false, i + 1
		}
		value = css[j+1 : end-1]
		j = end
	} else {
		value, j = readCSSIdent(css, j)
	}
	if len(name) == 0 || len(value) == 0 {
		return nil, nil, false, i + 1
	}
	// an optional case-sensitivity flag and the closing bracket must follow,
	// otherwise the selector is malformed and does not count
	j = skipCSSWhitespace(css, j)
	if j < len(css) && css[j] != ']' {
		if _, k := readCSSIdent(css, j); k > j {
			j = skipCSSWhitespace(css, k)
		}
	}
	if j >= len(css) || css[j] != ']' {
		return nil, nil, false, i + 1
	}
	return name, value, true, j + 1
}

// readCSSIdent reads a CSS identifier at css[i] and returns it with the offset of
// the first byte after it.
func readCSSIdent(css []byte, i int) ([]byte, int) {
	j := i
	for j < len(css) {
		if c := css[j]; c == '-' || c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || 0x80 <= c {
			j++
		} else {
			break
		}
	}
	return css[i:j], j
}

// skipCSSWhitespace returns the first offset at or after i that is not CSS
// whitespace or a comment.
func skipCSSWhitespace(css []byte, i int) int {
	for i < len(css) {
		if c := css[i]; c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			i++
		} else if c == '/' && i+1 < len(css) && css[i+1] == '*' {
			end := bytes.Index(css[i+2:], []byte("*/"))
			if end < 0 {
				return len(css)
			}
			i += 2 + end + 2
		} else {
			break
		}
	}
	return i
}

// skipCSSString returns the offset just after the string starting at css[i] (a
// quote character), handling backslash escapes.
func skipCSSString(css []byte, i int) int {
	quote := css[i]
	i++
	for i < len(css) {
		if css[i] == '\\' {
			i += 2
		} else if css[i] == quote {
			return i + 1
		} else {
			i++
		}
	}
	return i
}

func toLowerASCII(b []byte) []byte {
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			lower := make([]byte, len(b))
			copy(lower, b)
			for ; i < len(lower); i++ {
				if 'A' <= lower[i] && lower[i] <= 'Z' {
					lower[i] += 'a' - 'A'
				}
			}
			return lower
		}
	}
	return b
}

// hasCSSAttrRef reports whether refs contains an attribute selector for the given
// attribute name and value. name must be lowercase already (as hash names are);
// the value is matched case-insensitively.
func hasCSSAttrRef(refs map[string]map[string]struct{}, name, val []byte) bool {
	inner := refs[string(name)]
	if inner == nil {
		return false
	}
	if _, ok := inner[string(val)]; ok {
		return true
	}
	if lower := toLowerASCII(val); !bytes.Equal(lower, val) {
		_, ok := inner[string(lower)]
		return ok
	}
	return false
}
