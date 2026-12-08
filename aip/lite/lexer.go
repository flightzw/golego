package lite

import (
	"encoding/json"
	"strconv"
)

type token struct {
	kind string
	text string
	pos  int
}

type lexer struct {
	input string
	pos   int
}

func (l *lexer) next() (token, error) {
	for l.pos < len(l.input) {
		switch l.input[l.pos] {
		case ' ', '\t', '\r', '\n':
			l.pos++
		default:
			return l.scan()
		}
	}
	return token{kind: "eof", pos: l.pos}, nil
}

func (l *lexer) scan() (token, error) {
	start := l.pos
	c := l.input[l.pos]
	if c == '"' {
		return l.stringToken()
	}
	if letter(c) {
		l.pos++
		for l.pos < len(l.input) && (letter(l.input[l.pos]) || digit(l.input[l.pos]) || l.input[l.pos] == '.') {
			l.pos++
		}
		return token{kind: "word", text: l.input[start:l.pos], pos: start}, nil
	}
	if digit(c) || c == '-' {
		l.pos++
		for l.pos < len(l.input) {
			c = l.input[l.pos]
			if !digit(c) && c != '.' && c != 'e' && c != 'E' && c != '+' && c != '-' {
				break
			}
			l.pos++
		}
		text := l.input[start:l.pos]
		if !json.Valid([]byte(text)) || l.pos < len(l.input) && letter(l.input[l.pos]) {
			return token{}, filterError(KindSyntax, start, "", "invalid number")
		}
		return token{kind: "number", text: text, pos: start}, nil
	}
	l.pos++
	if c == '<' || c == '>' || c == '!' {
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
		}
	}
	text := l.input[start:l.pos]
	switch text {
	case "=", "!=", "<", "<=", ">", ">=", ":", "(", ")", ",":
		return token{kind: text, text: text, pos: start}, nil
	default:
		return token{}, filterError(KindSyntax, start, "", "unexpected character")
	}
}

func (l *lexer) stringToken() (token, error) {
	start := l.pos
	l.pos++
	for l.pos < len(l.input) {
		c := l.input[l.pos]
		l.pos++
		if c == '"' {
			var value string
			if err := json.Unmarshal([]byte(l.input[start:l.pos]), &value); err != nil {
				return token{}, filterError(KindSyntax, start, "", "invalid JSON string")
			}
			return token{kind: "string", text: value, pos: start}, nil
		}
		if c < 0x20 {
			return token{}, filterError(KindSyntax, l.pos-1, "", "unescaped control character")
		}
		if c != '\\' {
			continue
		}
		if l.pos >= len(l.input) {
			break
		}
		escape := l.input[l.pos]
		l.pos++
		switch escape {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		case 'u':
			code, ok := l.hex4()
			if !ok {
				return token{}, filterError(KindSyntax, l.pos, "", "invalid Unicode escape")
			}
			if code >= 0xD800 && code <= 0xDBFF {
				if l.pos+2 > len(l.input) || l.input[l.pos:l.pos+2] != `\u` {
					return token{}, filterError(KindSyntax, l.pos, "", "unpaired Unicode surrogate")
				}
				l.pos += 2
				low, ok := l.hex4()
				if !ok || low < 0xDC00 || low > 0xDFFF {
					return token{}, filterError(KindSyntax, l.pos, "", "unpaired Unicode surrogate")
				}
			} else if code >= 0xDC00 && code <= 0xDFFF {
				return token{}, filterError(KindSyntax, l.pos-4, "", "unpaired Unicode surrogate")
			}
		default:
			return token{}, filterError(KindSyntax, l.pos-1, "", "invalid JSON escape")
		}
	}
	return token{}, filterError(KindSyntax, start, "", "unterminated string")
}

func (l *lexer) hex4() (uint64, bool) {
	if l.pos+4 > len(l.input) {
		return 0, false
	}
	value, err := strconv.ParseUint(l.input[l.pos:l.pos+4], 16, 16)
	if err != nil {
		return 0, false
	}
	l.pos += 4
	return value, true
}
