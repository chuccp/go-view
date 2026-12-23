package view

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func HighlightCode(line, language string) []CodeToken {
	if !utf8.ValidString(line) {
		return []CodeToken{{Text: line, Kind: CodeTokenText}}
	}
	language = strings.ToLower(strings.TrimSpace(language))
	keywords := codeKeywords(language)
	lineComment, blockStart, blockEnd := codeCommentMarkers(language)
	var tokens []CodeToken
	appendToken := func(text string, kind CodeTokenKind) {
		if text == "" {
			return
		}
		if len(tokens) > 0 && tokens[len(tokens)-1].Kind == kind {
			tokens[len(tokens)-1].Text += text
			return
		}
		tokens = append(tokens, CodeToken{Text: text, Kind: kind})
	}
	runes := []rune(line)
	for i := 0; i < len(runes); {
		if lineComment != "" && strings.HasPrefix(string(runes[i:]), lineComment) {
			appendToken(string(runes[i:]), CodeTokenComment)
			break
		}
		if blockStart != "" && strings.HasPrefix(string(runes[i:]), blockStart) {
			end := strings.Index(string(runes[i+len([]rune(blockStart)):]), blockEnd)
			if end < 0 {
				appendToken(string(runes[i:]), CodeTokenComment)
				break
			}
			end += i + len([]rune(blockStart)) + len([]rune(blockEnd))
			if end > len(runes) {
				end = len(runes)
			}
			appendToken(string(runes[i:end]), CodeTokenComment)
			i = end
			continue
		}
		r := runes[i]
		if unicode.IsSpace(r) {
			start := i
			for i < len(runes) && unicode.IsSpace(runes[i]) {
				i++
			}
			appendToken(string(runes[start:i]), CodeTokenText)
			continue
		}
		if r == '"' || r == '\'' || r == '`' {
			start := i
			i = scanCodeString(runes, i)
			appendToken(string(runes[start:i]), CodeTokenString)
			continue
		}
		if unicode.IsDigit(r) || (r == '.' && i+1 < len(runes) && unicode.IsDigit(runes[i+1])) {
			start := i
			i = scanCodeNumber(runes, i)
			appendToken(string(runes[start:i]), CodeTokenNumber)
			continue
		}
		if isCodeIdentifierStart(r) {
			start := i
			i = scanCodeIdentifier(runes, i)
			word := string(runes[start:i])
			kind := CodeTokenText
			if keywords[word] {
				kind = CodeTokenKeyword
			}
			appendToken(word, kind)
			continue
		}
		if strings.ContainsRune("+-*/%=<>!&|^~?:.,;(){}[]", r) {
			appendToken(string(r), CodeTokenOperator)
		} else {
			appendToken(string(r), CodeTokenText)
		}
		i++
	}
	if len(tokens) == 0 {
		return nil
	}
	return tokens
}

func scanCodeString(runes []rune, i int) int {
	quote := runes[i]
	i++
	for i < len(runes) {
		if runes[i] == '\\' && i+1 < len(runes) {
			i += 2
			continue
		}
		if runes[i] == quote {
			i++
			break
		}
		i++
	}
	return i
}

func scanCodeNumber(runes []rune, i int) int {
	for i < len(runes) && (unicode.IsDigit(runes[i]) || strings.ContainsRune(".xXabcdefABCDEF_", runes[i])) {
		i++
	}
	return i
}

func scanCodeIdentifier(runes []rune, i int) int {
	for i < len(runes) && isCodeIdentifierPart(runes[i]) {
		i++
	}
	return i
}

func codeCommentMarkers(language string) (line, blockStart, blockEnd string) {
	switch language {
	case "python", "py", "shell", "sh", "bash", "yaml", "yml", "ruby":
		return "#", "", ""
	case "sql", "lua":
		return "--", "", ""
	case "html", "xml":
		return "", "<!--", "-->"
	case "text", "plaintext", "markdown", "md":
		return "", "", ""
	default:
		return "//", "/*", "*/"
	}
}

func codeKeywords(language string) map[string]bool {
	var words string
	switch language {
	case "go", "golang":
		words = "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false iota"
	case "javascript", "js", "typescript", "ts", "jsx", "tsx":
		words = "async await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new of return super switch this throw try typeof var void while with yield true false null undefined interface type enum implements public private protected readonly"
	case "python", "py":
		words = "and as assert async await break class continue def del elif else except False finally for from global if import in is lambda None nonlocal not or pass raise return True try while with yield match case"
	case "shell", "sh", "bash":
		words = "if then else elif fi for while in do done case esac function select until time"
	case "sql":
		words = "select from where insert into update delete create alter drop table view index join left right inner outer on as and or not null is group by order having limit offset values set distinct union all case when then else end"
	case "json":
		words = "true false null"
	case "c", "cpp", "c++", "java", "csharp", "cs", "rust", "swift", "kotlin":
		words = "abstract as async await bool break byte case catch char class const continue default delegate do double else enum event explicit extern false final finally float for foreach func function if implements import in int interface internal is let long namespace new null operator out override package private protected public readonly ref return sealed short sizeof stackalloc static string struct switch this throw true try typeof uint ulong unchecked unsafe ushort using var virtual void volatile while yield match impl trait pub mut"
	default:
		return nil
	}
	result := make(map[string]bool)
	for _, word := range strings.Fields(words) {
		result[word] = true
	}
	return result
}

func isCodeIdentifierStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isCodeIdentifierPart(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func codeTokenColor(v *View, kind CodeTokenKind) Color {
	theme := v.Theme()
	switch kind {
	case CodeTokenKeyword:
		if theme.Dark {
			return Hex("#7dd3fc")
		}
		return Hex("#7c3aed")
	case CodeTokenString:
		if theme.Dark {
			return Hex("#86efac")
		}
		return Hex("#15803d")
	case CodeTokenNumber:
		if theme.Dark {
			return Hex("#fdba74")
		}
		return Hex("#c2410c")
	case CodeTokenComment:
		return theme.TextMuted
	case CodeTokenOperator:
		if theme.Dark {
			return Hex("#cbd5e1")
		}
		return Hex("#475569")
	default:
		return v.resolvedTextColor()
	}
}
