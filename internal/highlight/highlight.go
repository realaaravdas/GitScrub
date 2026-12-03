package highlight

import (
	"html"
	"path/filepath"
	"strings"
	"unicode"
)

// Language represents a supported syntax highlighting family.
type Language string

const (
	LangPlain    Language = "plain"
	LangGo       Language = "go"
	LangJS       Language = "js"
	LangPython   Language = "py"
	LangRust     Language = "rust"
	LangSwift    Language = "swift"
	LangCSS      Language = "css"
	LangHTML     Language = "html"
	LangJSON     Language = "json"
	LangYAML     Language = "yaml"
	LangMarkdown Language = "md"
	LangShell    Language = "sh"
)

// DetectLanguage infers a highlighting language from a file path or extension.
func DetectLanguage(path string) Language {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "makefile", "dockerfile":
		return LangShell
	}
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".go":
		return LangGo
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		return LangJS
	case ".py", ".pyw":
		return LangPython
	case ".rs":
		return LangRust
	case ".swift":
		return LangSwift
	case ".css", ".scss", ".less":
		return LangCSS
	case ".html", ".htm", ".xml", ".svg":
		return LangHTML
	case ".json", ".jsonc":
		return LangJSON
	case ".yml", ".yaml":
		return LangYAML
	case ".md", ".markdown":
		return LangMarkdown
	case ".sh", ".bash", ".zsh":
		return LangShell
	default:
		return LangPlain
	}
}

// HighlightLines returns safely HTML-escaped syntax-highlighted markup for each line.
func HighlightLines(pathOrExt string, lines []string) []string {
	lang := DetectLanguage(pathOrExt)
	if lang == LangPlain && strings.HasPrefix(pathOrExt, ".") {
		lang = DetectLanguage("file" + pathOrExt)
	}
	out := make([]string, len(lines))
	inBlockComment := false
	for i, line := range lines {
		out[i], inBlockComment = highlightLine(lang, line, inBlockComment)
	}
	return out
}

// HighlightLine highlights a single line for the given file path or extension.
func HighlightLine(pathOrExt, line string) string {
	res := HighlightLines(pathOrExt, []string{line})
	if len(res) == 0 {
		return ""
	}
	return res[0]
}

func highlightLine(lang Language, line string, inBlockComment bool) (string, bool) {
	if line == "" {
		return "", inBlockComment
	}

	switch lang {
	case LangPlain:
		return html.EscapeString(line), false
	case LangMarkdown:
		return highlightMarkdown(line), false
	case LangHTML:
		return highlightHTML(line), false
	}

	var b strings.Builder
	b.Grow(len(line) + 32)
	runes := []rune(line)
	n := len(runes)
	i := 0

	supportsSlashComments := lang == LangGo || lang == LangJS || lang == LangRust || lang == LangSwift || lang == LangCSS
	supportsHashComments := lang == LangPython || lang == LangYAML || lang == LangShell

	if inBlockComment && supportsSlashComments {
		end := strings.Index(line, "*/")
		if end < 0 {
			writeSpan(&b, "tok-comment", line)
			return b.String(), true
		}
		prefix := line[:end+2]
		writeSpan(&b, "tok-comment", prefix)
		rest, nextBlock := highlightLine(lang, line[end+2:], false)
		b.WriteString(rest)
		return b.String(), nextBlock
	}

	for i < n {
		ch := runes[i]

		// Line comments //
		if supportsSlashComments && ch == '/' && i+1 < n && runes[i+1] == '/' {
			writeSpan(&b, "tok-comment", string(runes[i:]))
			break
		}

		// Block comments /* ... */
		if supportsSlashComments && ch == '/' && i+1 < n && runes[i+1] == '*' {
			rest := string(runes[i+2:])
			if closeIdx := strings.Index(rest, "*/"); closeIdx >= 0 {
				byteLen := len("/*") + closeIdx + len("*/")
				rawSlice := string(runes[i:])[:byteLen]
				writeSpan(&b, "tok-comment", rawSlice)
				i += utf8Count(rawSlice)
				continue
			}
			writeSpan(&b, "tok-comment", string(runes[i:]))
			return b.String(), true
		}

		// Hash comments #
		if supportsHashComments && ch == '#' {
			writeSpan(&b, "tok-comment", string(runes[i:]))
			break
		}

		// Strings: ", ', `
		if ch == '"' || ch == '\'' || (ch == '`' && (lang == LangGo || lang == LangJS)) {
			quote := ch
			j := i + 1
			for j < n {
				if runes[j] == '\\' && quote != '`' && j+1 < n {
					j += 2
					continue
				}
				if runes[j] == quote {
					j++
					break
				}
				j++
			}
			tokClass := "tok-str"
			if lang == LangJSON && quote == '"' {
				// Peek ahead for ':' to color JSON keys distinctly.
				k := j
				for k < n && unicode.IsSpace(runes[k]) {
					k++
				}
				if k < n && runes[k] == ':' {
					tokClass = "tok-attr"
				}
			}
			writeSpan(&b, tokClass, string(runes[i:j]))
			i = j
			continue
		}

		// Numbers
		if unicode.IsDigit(ch) && (i == 0 || !isIdentPart(runes[i-1])) {
			j := i + 1
			for j < n && (unicode.IsDigit(runes[j]) || runes[j] == '.' || runes[j] == 'x' || runes[j] == 'X' ||
				(runes[j] >= 'a' && runes[j] <= 'f') || (runes[j] >= 'A' && runes[j] <= 'F') || runes[j] == '_') {
				j++
			}
			writeSpan(&b, "tok-num", string(runes[i:j]))
			i = j
			continue
		}

		// Identifiers / Keywords / Types / Function calls
		if isIdentStart(ch) {
			j := i + 1
			for j < n && isIdentPart(runes[j]) {
				j++
			}
			word := string(runes[i:j])

			// YAML key check
			if lang == LangYAML && i == leadingSpaces(runes) && j < n && runes[j] == ':' {
				writeSpan(&b, "tok-attr", word)
				i = j
				continue
			}

			if isKeyword(lang, word) {
				writeSpan(&b, "tok-kw", word)
			} else if isBuiltinType(lang, word) {
				writeSpan(&b, "tok-type", word)
			} else if j < n && runes[j] == '(' {
				writeSpan(&b, "tok-fn", word)
			} else if unicode.IsUpper(runes[i]) && len(word) > 1 && lang != LangPython {
				writeSpan(&b, "tok-type", word)
			} else {
				b.WriteString(html.EscapeString(word))
			}
			i = j
			continue
		}

		// Punctuation / Operators
		if strings.ContainsRune("+-*/%=!<>&|^~?:.", ch) {
			writeSpan(&b, "tok-op", string(ch))
			i++
			continue
		}

		b.WriteString(html.EscapeString(string(ch)))
		i++
	}

	return b.String(), false
}

func highlightMarkdown(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "#") {
		return `<span class="tok-kw">` + html.EscapeString(line) + `</span>`
	}
	if strings.HasPrefix(trimmed, "```") {
		return `<span class="tok-comment">` + html.EscapeString(line) + `</span>`
	}
	if strings.HasPrefix(trimmed, ">") {
		return `<span class="tok-comment">` + html.EscapeString(line) + `</span>`
	}
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
		idx := strings.IndexAny(line, "-*")
		return html.EscapeString(line[:idx]) + `<span class="tok-op">` + line[idx:idx+1] + `</span>` + html.EscapeString(line[idx+1:])
	}
	return html.EscapeString(line)
}

func highlightHTML(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "<!--") {
		return `<span class="tok-comment">` + html.EscapeString(line) + `</span>`
	}
	var b strings.Builder
	i := 0
	for i < len(line) {
		if line[i] == '<' {
			closeIdx := strings.IndexByte(line[i:], '>')
			if closeIdx < 0 {
				b.WriteString(html.EscapeString(line[i:]))
				break
			}
			tag := line[i : i+closeIdx+1]
			writeSpan(&b, "tok-tag", tag)
			i += closeIdx + 1
			continue
		}
		nextTag := strings.IndexByte(line[i:], '<')
		if nextTag < 0 {
			b.WriteString(html.EscapeString(line[i:]))
			break
		}
		b.WriteString(html.EscapeString(line[i : i+nextTag]))
		i += nextTag
	}
	return b.String()
}

func writeSpan(b *strings.Builder, class, text string) {
	b.WriteString(`<span class="`)
	b.WriteString(class)
	b.WriteString(`">`)
	b.WriteString(html.EscapeString(text))
	b.WriteString(`</span>`)
}

func utf8Count(s string) int {
	return len([]rune(s))
}

func leadingSpaces(runes []rune) int {
	i := 0
	for i < len(runes) && (runes[i] == ' ' || runes[i] == '\t') {
		i++
	}
	return i
}

func isIdentStart(r rune) bool {
	return unicode.IsLetter(r) || r == '_' || r == '$'
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || unicode.IsDigit(r)
}

func isKeyword(lang Language, w string) bool {
	switch lang {
	case LangGo:
		switch w {
		case "break", "case", "chan", "const", "continue", "default", "defer", "else",
			"fallthrough", "for", "func", "go", "goto", "if", "import", "interface",
			"map", "package", "range", "return", "select", "struct", "switch", "type", "var",
			"true", "false", "nil", "iota":
			return true
		}
	case LangJS:
		switch w {
		case "async", "await", "break", "case", "catch", "class", "const", "continue",
			"default", "delete", "do", "else", "export", "extends", "finally", "for",
			"from", "function", "if", "import", "in", "instanceof", "let", "new",
			"of", "return", "static", "super", "switch", "this", "throw", "try",
			"typeof", "var", "void", "while", "with", "yield", "interface", "type",
			"true", "false", "null", "undefined":
			return true
		}
	case LangPython:
		switch w {
		case "and", "as", "assert", "async", "await", "break", "class", "continue",
			"def", "del", "elif", "else", "except", "finally", "for", "from", "global",
			"if", "import", "in", "is", "lambda", "nonlocal", "not", "or", "pass",
			"raise", "return", "try", "while", "with", "yield", "True", "False", "None":
			return true
		}
	case LangRust:
		switch w {
		case "as", "async", "await", "break", "const", "continue", "crate", "dyn",
			"else", "enum", "extern", "false", "fn", "for", "if", "impl", "in",
			"let", "loop", "match", "mod", "move", "mut", "pub", "ref", "return",
			"self", "Self", "static", "struct", "super", "trait", "true", "type",
			"unsafe", "use", "where", "while":
			return true
		}
	case LangSwift:
		switch w {
		case "actor", "associatedtype", "async", "await", "break", "case", "catch", "class",
			"continue", "default", "defer", "do", "else", "enum", "extension", "fallthrough",
			"false", "fileprivate", "for", "func", "guard", "if", "import", "in", "init",
			"internal", "is", "let", "nil", "open", "operator", "override", "private",
			"protocol", "public", "repeat", "return", "self", "Self", "static", "struct",
			"subscript", "super", "switch", "throw", "throws", "true", "try", "typealias",
			"var", "where", "while":
			return true
		}
	case LangJSON:
		return w == "true" || w == "false" || w == "null"
	case LangYAML:
		return w == "true" || w == "false" || w == "null"
	case LangShell:
		switch w {
		case "if", "then", "else", "elif", "fi", "for", "do", "done", "while", "case",
			"esac", "in", "function", "return", "exit", "export", "local", "echo", "set":
			return true
		}
	case LangCSS:
		return w == "important" || w == "from" || w == "to"
	}
	return false
}

func isBuiltinType(lang Language, w string) bool {
	switch lang {
	case LangGo:
		switch w {
		case "bool", "byte", "complex64", "complex128", "error", "float32", "float64",
			"int", "int8", "int16", "int32", "int64", "rune", "string",
			"uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "any", "comparable",
			"append", "cap", "clear", "close", "copy", "delete", "len", "make", "max", "min", "new", "panic", "recover":
			return true
		}
	case LangJS:
		switch w {
		case "string", "number", "boolean", "object", "symbol", "bigint", "unknown", "never",
			"Promise", "Array", "Map", "Set", "Record", "Date", "Error", "console":
			return true
		}
	case LangSwift:
		switch w {
		case "String", "Int", "Double", "Float", "Bool", "Array", "Dictionary", "Set", "View", "some", "any":
			return true
		}
	case LangRust:
		switch w {
		case "bool", "char", "str", "i8", "i16", "i32", "i64", "i128", "isize",
			"u8", "u16", "u32", "u64", "u128", "usize", "f32", "f64", "String", "Vec", "Option", "Result":
			return true
		}
	case LangPython:
		switch w {
		case "int", "float", "str", "bool", "list", "dict", "set", "tuple", "print", "len", "range":
			return true
		}
	}
	return false
}
