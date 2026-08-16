package compile

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// evalGate runs a restricted expression against a first-level JSON object.
//
// Grammar (intentionally tiny; the YAML may come from an untrusted repo):
//
//	expr    := term ( ('&&' | '||') term )*
//	term    := unary
//	unary   := '!' primary | primary
//	primary := funcall | field ( op literal )? | literal | '(' expr ')'
//	funcall := 'len' '(' field ')' ( op literal )?
//	field   := IDENT              (top-level property only)
//	literal := STRING | NUMBER | 'true' | 'false' | LIST
//	op      := '==' | '!=' | '<' | '<=' | '>' | '>=' | 'in'
//
// Any reference to nested keys, method calls, arithmetic, or anything not in
// this grammar is a compile error. There is no eval() escape hatch.
func evalGate(expr string, data map[string]any) (bool, error) {
	p := &gateParser{src: expr, data: data}
	v, err := p.parseExpr()
	if err != nil {
		return false, err
	}
	p.skipWS()
	if p.pos != len(p.src) {
		return false, fmt.Errorf("gate: unexpected trailing input %q", p.src[p.pos:])
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("gate: expression is not boolean: %v", v)
	}
	return b, nil
}

type gateParser struct {
	src  string
	pos  int
	data map[string]any
}

func (p *gateParser) skipWS() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
}

func (p *gateParser) parseExpr() (any, error) {
	left, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	for {
		p.skipWS()
		if p.consume("&&") {
			right, err := p.parseTerm()
			if err != nil {
				return nil, err
			}
			lb, lok := left.(bool)
			rb, rok := right.(bool)
			if !lok || !rok {
				return nil, errors.New("gate: && expects boolean operands")
			}
			left = lb && rb
			continue
		}
		if p.consume("||") {
			right, err := p.parseTerm()
			if err != nil {
				return nil, err
			}
			lb, lok := left.(bool)
			rb, rok := right.(bool)
			if !lok || !rok {
				return nil, errors.New("gate: || expects boolean operands")
			}
			left = lb || rb
			continue
		}
		return left, nil
	}
}

func (p *gateParser) parseTerm() (any, error) {
	p.skipWS()
	if p.consume("!") {
		v, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("gate: ! expects boolean")
		}
		return !b, nil
	}
	return p.parsePrimary()
}

func (p *gateParser) parsePrimary() (any, error) {
	p.skipWS()
	if p.consume("(") {
		v, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if !p.consume(")") {
			return nil, errors.New("gate: expected ')'")
		}
		return p.maybeCompare(v)
	}

	// funcall: len(field)
	if p.consumeIdent("len") {
		p.skipWS()
		if !p.consume("(") {
			return nil, errors.New("gate: len expects '('")
		}
		name, err := p.parseIdent()
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if !p.consume(")") {
			return nil, errors.New("gate: len expects ')'")
		}
		val, ok := p.data[name]
		if !ok {
			return p.maybeCompare(float64(0))
		}
		n := lengthOf(val)
		return p.maybeCompare(float64(n))
	}

	// literal
	if v, ok, err := p.tryLiteral(); ok {
		if err != nil {
			return nil, err
		}
		return p.maybeCompare(v)
	}

	// field
	name, err := p.parseIdent()
	if err != nil {
		return nil, err
	}
	val, ok := p.data[name]
	if !ok {
		val = nil
	}
	return p.maybeCompare(val)
}

// maybeCompare applies a comparison operator if one follows the primary; if
// no operator follows, the raw value is returned (so booleans stay boolean).
func (p *gateParser) maybeCompare(left any) (any, error) {
	p.skipWS()
	// Two-char operators first so `<=`/`>=`/`==`/`!=` don't get shadowed.
	for _, op := range []string{"==", "!=", "<=", ">=", "<", ">"} {
		if p.consume(op) {
			right, _, err := p.tryLiteral()
			if err != nil {
				return nil, err
			}
			return compare(op, left, right)
		}
	}
	if p.consumeIdent("in") {
		right, _, err := p.tryLiteral()
		if err != nil {
			return nil, err
		}
		return inOp(left, right)
	}
	return left, nil
}

func (p *gateParser) tryLiteral() (any, bool, error) {
	p.skipWS()
	if p.pos >= len(p.src) {
		return nil, false, nil
	}
	c := p.src[p.pos]
	switch {
	case c == '\'' || c == '"':
		return p.parseString()
	case c == '[':
		return p.parseList()
	case c == '-' || (c >= '0' && c <= '9'):
		v, err := p.parseNumber()
		return v, true, err
	}
	if p.consumeIdent("true") {
		return true, true, nil
	}
	if p.consumeIdent("false") {
		return false, true, nil
	}
	return nil, false, nil
}

func (p *gateParser) parseString() (any, bool, error) {
	quote := p.src[p.pos]
	p.pos++
	start := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != quote {
		p.pos++
	}
	if p.pos >= len(p.src) {
		return nil, true, errors.New("gate: unterminated string")
	}
	s := p.src[start:p.pos]
	p.pos++
	return s, true, nil
}

func (p *gateParser) parseNumber() (any, error) {
	start := p.pos
	if p.src[p.pos] == '-' {
		p.pos++
	}
	for p.pos < len(p.src) && (p.src[p.pos] == '.' || (p.src[p.pos] >= '0' && p.src[p.pos] <= '9')) {
		p.pos++
	}
	f, err := strconv.ParseFloat(p.src[start:p.pos], 64)
	if err != nil {
		return nil, fmt.Errorf("gate: bad number %q", p.src[start:p.pos])
	}
	return f, nil
}

func (p *gateParser) parseList() (any, bool, error) {
	p.pos++ // consume '['
	var out []any
	for {
		p.skipWS()
		if p.consume("]") {
			return out, true, nil
		}
		v, ok, err := p.tryLiteral()
		if err != nil {
			return nil, true, err
		}
		if !ok {
			return nil, true, errors.New("gate: expected literal inside list")
		}
		out = append(out, v)
		p.skipWS()
		if p.consume(",") {
			continue
		}
		if p.consume("]") {
			return out, true, nil
		}
		return nil, true, errors.New("gate: expected ',' or ']' in list")
	}
}

func (p *gateParser) parseIdent() (string, error) {
	p.skipWS()
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9' && p.pos > start) || c == '_' {
			p.pos++
			continue
		}
		break
	}
	if start == p.pos {
		return "", errors.New("gate: expected identifier")
	}
	return p.src[start:p.pos], nil
}

func (p *gateParser) consume(tok string) bool {
	p.skipWS()
	if strings.HasPrefix(p.src[p.pos:], tok) {
		p.pos += len(tok)
		return true
	}
	return false
}

func (p *gateParser) consumeIdent(name string) bool {
	p.skipWS()
	if !strings.HasPrefix(p.src[p.pos:], name) {
		return false
	}
	// must not be followed by another ident char
	next := p.pos + len(name)
	if next < len(p.src) {
		c := p.src[next]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			return false
		}
	}
	p.pos = next
	return true
}

func lengthOf(v any) int {
	switch x := v.(type) {
	case string:
		return len(x)
	case []any:
		return len(x)
	case map[string]any:
		return len(x)
	case nil:
		return 0
	}
	return 0
}

func compare(op string, left, right any) (bool, error) {
	// numeric path
	if lf, lok := toFloat(left); lok {
		if rf, rok := toFloat(right); rok {
			switch op {
			case "==":
				return lf == rf, nil
			case "!=":
				return lf != rf, nil
			case "<":
				return lf < rf, nil
			case "<=":
				return lf <= rf, nil
			case ">":
				return lf > rf, nil
			case ">=":
				return lf >= rf, nil
			}
		}
	}
	// string path
	ls, lok := left.(string)
	rs, rok := right.(string)
	if lok && rok {
		switch op {
		case "==":
			return ls == rs, nil
		case "!=":
			return ls != rs, nil
		case "<":
			return ls < rs, nil
		case "<=":
			return ls <= rs, nil
		case ">":
			return ls > rs, nil
		case ">=":
			return ls >= rs, nil
		}
	}
	// bool equality
	if lb, lok := left.(bool); lok {
		if rb, rok := right.(bool); rok {
			switch op {
			case "==":
				return lb == rb, nil
			case "!=":
				return lb != rb, nil
			}
		}
	}
	// nil equality
	if op == "==" {
		return left == nil && right == nil, nil
	}
	if op == "!=" {
		return !(left == nil && right == nil), nil
	}
	return false, fmt.Errorf("gate: incomparable types for %s: %T vs %T", op, left, right)
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func inOp(left, right any) (bool, error) {
	list, ok := right.([]any)
	if !ok {
		return false, errors.New("gate: 'in' expects list on the right")
	}
	for _, item := range list {
		eq, err := compare("==", left, item)
		if err == nil && eq {
			return true, nil
		}
	}
	return false, nil
}
