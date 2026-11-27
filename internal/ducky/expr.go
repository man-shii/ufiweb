package ducky

import (
	"fmt"
	"strings"
)

type Expr interface {
	eval(*Exec) (int64, error)
}

type numExpr int64
type varExpr string
type unaryExpr struct {
	op string
	x  Expr
}
type binExpr struct {
	op   string
	l, r Expr
}
type callExpr struct {
	name string
	args []Expr
}

func (n numExpr) eval(*Exec) (int64, error) { return int64(n), nil }

func (v varExpr) eval(e *Exec) (int64, error) { return e.getVar(string(v)), nil }

func (u unaryExpr) eval(e *Exec) (int64, error) {
	v, err := u.x.eval(e)
	if err != nil {
		return 0, err
	}
	switch u.op {
	case "!":
		if v == 0 {
			return 1, nil
		}
		return 0, nil
	case "-":
		return -v, nil
	}
	return 0, fmt.Errorf("bad unary %s", u.op)
}

func (b binExpr) eval(e *Exec) (int64, error) {
	l, err := b.l.eval(e)
	if err != nil {
		return 0, err
	}
	r, err := b.r.eval(e)
	if err != nil {
		return 0, err
	}
	switch b.op {
	case "+":
		return l + r, nil
	case "-":
		return l - r, nil
	case "*":
		return l * r, nil
	case "/":
		if r == 0 {
			return 0, fmt.Errorf("divide by zero")
		}
		return l / r, nil
	case "%":
		if r == 0 {
			return 0, fmt.Errorf("modulo by zero")
		}
		return l % r, nil
	case "^":
		return ipow(l, r), nil
	case "&":
		return (l & 0xFFFF) & (r & 0xFFFF), nil
	case "|":
		return (l & 0xFFFF) | (r & 0xFFFF), nil
	case "<<":
		return (l << uint(r&15)) & 0xFFFF, nil
	case ">>":
		return (l & 0xFFFF) >> uint(r&15), nil
	case "==":
		return b2i(l == r), nil
	case "!=":
		return b2i(l != r), nil
	case ">":
		return b2i(u16(l) > u16(r)), nil
	case "<":
		return b2i(u16(l) < u16(r)), nil
	case ">=":
		return b2i(u16(l) >= u16(r)), nil
	case "<=":
		return b2i(u16(l) <= u16(r)), nil
	case "&&":
		return b2i(l != 0 && r != 0), nil
	case "||":
		return b2i(l != 0 || r != 0), nil
	}
	return 0, fmt.Errorf("bad op %s", b.op)
}

func (c callExpr) eval(e *Exec) (int64, error) {
	args := make([]int64, 0, len(c.args))
	for _, a := range c.args {
		v, err := a.eval(e)
		if err != nil {
			return 0, err
		}
		args = append(args, v)
	}
	return e.callFunction(c.name, args)
}

func u16(v int64) int64 { return v & 0xFFFF }
func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
func ipow(base, exp int64) int64 {
	if exp < 0 {
		return 0
	}
	out := int64(1)
	for i := int64(0); i < exp && i < 32; i++ {
		out *= base
	}
	return out & 0xFFFF
}

// ---- 词法 ----

type tokKind int

const (
	tokEOF tokKind = iota
	tokNum
	tokVar
	tokIdent
	tokOp
	tokLParen
	tokRParen
	tokComma
)

type token struct {
	kind tokKind
	s    string
	num  int64
}

func lexExpr(s string) ([]token, error) {
	var out []token
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c >= '0' && c <= '9':
			start := i
			if c == '0' && i+1 < len(s) && (s[i+1] == 'x' || s[i+1] == 'X') {
				i += 2
				for i < len(s) && isHex(s[i]) {
					i++
				}
				var v int64
				_, err := fmt.Sscanf(s[start:i], "%x", &v)
				if err != nil {
					return nil, fmt.Errorf("bad hex %q", s[start:i])
				}
				out = append(out, token{kind: tokNum, num: v})
			} else {
				for i < len(s) && s[i] >= '0' && s[i] <= '9' {
					i++
				}
				var v int64
				_, err := fmt.Sscanf(s[start:i], "%d", &v)
				if err != nil {
					return nil, fmt.Errorf("bad number %q", s[start:i])
				}
				out = append(out, token{kind: tokNum, num: v})
			}
		case c == '$':
			start := i
			i++
			for i < len(s) && (isAlnum(s[i]) || s[i] == '_') {
				i++
			}
			out = append(out, token{kind: tokVar, s: s[start:i]})
		case isAlpha(c) || c == '_':
			start := i
			for i < len(s) && (isAlnum(s[i]) || s[i] == '_') {
				i++
			}
			out = append(out, token{kind: tokIdent, s: s[start:i]})
		case c == '(':
			out = append(out, token{kind: tokLParen, s: "("})
			i++
		case c == ')':
			out = append(out, token{kind: tokRParen, s: ")"})
			i++
		case c == ',':
			out = append(out, token{kind: tokComma, s: ","})
			i++
		default:
			op := ""
			for _, cand := range []string{"&&", "||", "==", "!=", ">=", "<=", "<<", ">>", "+", "-", "*", "/", "%", "^", "&", "|", "!", ">", "<"} {
				if strings.HasPrefix(s[i:], cand) {
					op = cand
					break
				}
			}
			if op == "" {
				return nil, fmt.Errorf("bad char %q", string(c))
			}
			out = append(out, token{kind: tokOp, s: op})
			i += len(op)
		}
	}
	out = append(out, token{kind: tokEOF})
	return out, nil
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isAlnum(c byte) bool { return isAlpha(c) || c >= '0' && c <= '9' }
func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// ---- 语法 ----

type exprParser struct {
	toks []token
	pos  int
}

func parseExpr(s string) (Expr, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty expression")
	}
	toks, err := lexExpr(s)
	if err != nil {
		return nil, err
	}
	p := &exprParser{toks: toks}
	expr, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokEOF {
		return nil, fmt.Errorf("unexpected %q", p.peek().s)
	}
	return expr, nil
}

func (p *exprParser) peek() token { return p.toks[p.pos] }
func (p *exprParser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}
func (p *exprParser) accept(op string) bool {
	if p.peek().kind == tokOp && p.peek().s == op {
		p.next()
		return true
	}
	return false
}

func (p *exprParser) parseOr() (Expr, error) {
	l, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.accept("||") {
		r, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: "||", l: l, r: r}
	}
	return l, nil
}

func (p *exprParser) parseAnd() (Expr, error) {
	l, err := p.parseBitOr()
	if err != nil {
		return nil, err
	}
	for p.accept("&&") {
		r, err := p.parseBitOr()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: "&&", l: l, r: r}
	}
	return l, nil
}

func (p *exprParser) parseBitOr() (Expr, error) {
	l, err := p.parseBitAnd()
	if err != nil {
		return nil, err
	}
	for p.accept("|") {
		r, err := p.parseBitAnd()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: "|", l: l, r: r}
	}
	return l, nil
}

func (p *exprParser) parseBitAnd() (Expr, error) {
	l, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.accept("&") {
		r, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: "&", l: l, r: r}
	}
	return l, nil
}

func (p *exprParser) parseEquality() (Expr, error) {
	l, err := p.parseRelational()
	if err != nil {
		return nil, err
	}
	for {
		if p.accept("==") {
			r, err := p.parseRelational()
			if err != nil {
				return nil, err
			}
			l = binExpr{op: "==", l: l, r: r}
		} else if p.accept("!=") {
			r, err := p.parseRelational()
			if err != nil {
				return nil, err
			}
			l = binExpr{op: "!=", l: l, r: r}
		} else {
			return l, nil
		}
	}
}

func (p *exprParser) parseRelational() (Expr, error) {
	l, err := p.parseShift()
	if err != nil {
		return nil, err
	}
	for {
		op := ""
		for _, o := range []string{">=", "<=", ">", "<"} {
			if p.accept(o) {
				op = o
				break
			}
		}
		if op == "" {
			return l, nil
		}
		r, err := p.parseShift()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: op, l: l, r: r}
	}
}

func (p *exprParser) parseShift() (Expr, error) {
	l, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	for {
		op := ""
		if p.accept("<<") {
			op = "<<"
		} else if p.accept(">>") {
			op = ">>"
		} else {
			return l, nil
		}
		r, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: op, l: l, r: r}
	}
}

func (p *exprParser) parseAdd() (Expr, error) {
	l, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for {
		op := ""
		if p.accept("+") {
			op = "+"
		} else if p.accept("-") {
			op = "-"
		} else {
			return l, nil
		}
		r, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: op, l: l, r: r}
	}
}

func (p *exprParser) parseMul() (Expr, error) {
	l, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		op := ""
		if p.accept("*") {
			op = "*"
		} else if p.accept("/") {
			op = "/"
		} else if p.accept("%") {
			op = "%"
		} else {
			return l, nil
		}
		r, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		l = binExpr{op: op, l: l, r: r}
	}
}

func (p *exprParser) parseUnary() (Expr, error) {
	if p.accept("!") {
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unaryExpr{op: "!", x: x}, nil
	}
	if p.accept("-") {
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return unaryExpr{op: "-", x: x}, nil
	}
	l, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	if p.accept("^") {
		r, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return binExpr{op: "^", l: l, r: r}, nil
	}
	return l, nil
}

func (p *exprParser) parsePrimary() (Expr, error) {
	t := p.next()
	switch t.kind {
	case tokNum:
		return numExpr(t.num), nil
	case tokVar:
		return varExpr(t.s), nil
	case tokIdent:
		up := strings.ToUpper(t.s)
		if up == "TRUE" {
			return numExpr(1), nil
		}
		if up == "FALSE" || up == "FALE" {
			return numExpr(0), nil
		}
		if p.peek().kind == tokLParen {
			p.next()
			var args []Expr
			if p.peek().kind != tokRParen {
				for {
					a, err := p.parseOr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					if p.peek().kind == tokComma {
						p.next()
						continue
					}
					break
				}
			}
			if p.peek().kind != tokRParen {
				return nil, fmt.Errorf("expected )")
			}
			p.next()
			return callExpr{name: strings.ToUpper(t.s), args: args}, nil
		}
		return nil, fmt.Errorf("unknown identifier %q", t.s)
	case tokLParen:
		e, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tokRParen {
			return nil, fmt.Errorf("expected )")
		}
		p.next()
		return e, nil
	}
	return nil, fmt.Errorf("unexpected token %q", t.s)
}
