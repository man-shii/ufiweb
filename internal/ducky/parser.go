package ducky

import (
	"fmt"
	"sort"
	"strings"
)

type Node interface{ isNode() }

type TextNode struct {
	Line    int
	Text    string
	Newline bool
}
type DelayNode struct {
	Line int
	Expr Expr
}
type ComboNode struct {
	Line   int
	Mods   byte
	Code   byte
	Tokens []string
}
type CmdNode struct {
	Line int
	Name string
	Args []string
	Raw  string
}
type IfNode struct {
	Line int
	Cond Expr
	Then []Node
	Else []Node
}
type WhileNode struct {
	Line int
	Cond Expr
	Body []Node
}
type FuncNode struct {
	Line   int
	Name   string
	Params []string
	Body   []Node
}
type VarNode struct {
	Line int
	Name string
	Expr Expr
}
type AssignNode struct {
	Line int
	Name string
	Expr Expr
}
type ReturnNode struct {
	Line int
	Expr Expr
}
type CallNode struct {
	Line int
	Call Expr
}
type ButtonDefNode struct {
	Line int
	Body []Node
}

func (*TextNode) isNode()      {}
func (*DelayNode) isNode()     {}
func (*ComboNode) isNode()     {}
func (*CmdNode) isNode()       {}
func (*IfNode) isNode()        {}
func (*WhileNode) isNode()     {}
func (*FuncNode) isNode()      {}
func (*VarNode) isNode()       {}
func (*AssignNode) isNode()    {}
func (*ReturnNode) isNode()    {}
func (*CallNode) isNode()      {}
func (*ButtonDefNode) isNode() {}

type item struct {
	line    int
	text    string
	textSet bool
	newline bool
}

type Parser struct {
	items []item
	pos   int
	funcs map[string]*FuncNode
	defs  map[string]string
}

func Parse(src string) ([]Node, map[string]*FuncNode, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.TrimPrefix(src, "\ufeff")
	raw := strings.Split(src, "\n")

	var items []item
	defs := map[string]string{}

	for i := 0; i < len(raw); i++ {
		lineNo := i + 1
		t := strings.TrimSpace(raw[i])
		if t == "" {
			continue
		}
		up := strings.ToUpper(t)

		switch {
		case strings.HasPrefix(up, "REM_BLOCK"):
			for i < len(raw) && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(raw[i])), "END_REM") {
				i++
			}
		case strings.HasPrefix(up, "REM ") || up == "REM":
			continue
		case up == "STRING":
			var parts []string
			for i++; i < len(raw); i++ {
				if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(raw[i])), "END_STRING") {
					break
				}
				parts = append(parts, strings.TrimSpace(raw[i]))
			}
			items = append(items, item{line: lineNo, text: strings.Join(parts, ""), textSet: true})
		case up == "STRINGLN":
			var parts []string
			for i++; i < len(raw); i++ {
				if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(raw[i])), "END_STRINGLN") {
					break
				}
				parts = append(parts, strings.TrimPrefix(raw[i], "\t"))
			}
			items = append(items, item{line: lineNo, text: strings.Join(parts, "\n") + "\n", textSet: true, newline: true})
		case strings.HasPrefix(up, "DEFINE "):
			rest := strings.TrimSpace(t[len("DEFINE "):])
			f := strings.Fields(rest)
			if len(f) >= 2 && strings.HasPrefix(f[0], "#") {
				defs[f[0]] = strings.TrimSpace(rest[len(f[0]):])
			}
			continue
		default:
			items = append(items, item{line: lineNo, text: t})
		}
	}

	// #DEFINE 文本替换（多轮，处理常量引用常量）
	names := make([]string, 0, len(defs))
	for k := range defs {
		names = append(names, k)
	}
	sort.Slice(names, func(a, b int) bool { return len(names[a]) > len(names[b]) })
	for pass := 0; pass < 5; pass++ {
		changed := false
		for _, it := range items {
			old := it.text
			for _, n := range names {
				if strings.Contains(it.text, n) {
					it.text = strings.ReplaceAll(it.text, n, defs[n])
				}
			}
			if it.text != old {
				changed = true
			}
		}
		// items 是值拷贝，重新写回
		for idx := range items {
			for _, n := range names {
				items[idx].text = strings.ReplaceAll(items[idx].text, n, defs[n])
			}
		}
		if !changed {
			break
		}
	}

	p := &Parser{items: items, funcs: map[string]*FuncNode{}, defs: defs}
	nodes, term, err := p.parseBlock()
	if err != nil {
		return nil, nil, err
	}
	if term != "" {
		return nil, nil, fmt.Errorf("unexpected %s", term)
	}
	return nodes, p.funcs, nil
}

func (p *Parser) parseBlock(stops ...string) ([]Node, string, error) {
	var out []Node
	stopSet := map[string]bool{}
	for _, s := range stops {
		stopSet[s] = true
	}
	for p.pos < len(p.items) {
		it := p.items[p.pos]
		if it.textSet {
			p.pos++
			out = append(out, &TextNode{Line: it.line, Text: it.text, Newline: it.newline})
			continue
		}
		t := strings.TrimSpace(it.text)
		if t == "" {
			p.pos++
			continue
		}
		head := keyword(t)
		if stopSet[head] {
			return out, head, nil
		}
		switch head {
		case "END_IF", "END_WHILE", "END_FUNCTION", "ELSE", "ELSE IF", "END_BUTTON", "END_STRING", "END_STRINGLN", "END_REM":
			return out, head, nil
		}
		n, err := p.parseOne(t, it.line)
		if err != nil {
			return nil, "", fmt.Errorf("line %d: %w", it.line, err)
		}
		if n != nil {
			out = append(out, n)
		}
	}
	return out, "", nil
}

func (p *Parser) parseOne(t string, line int) (Node, error) {
	head := strings.ToUpper(firstWord(t))
	rest := strings.TrimSpace(t[len(firstWord(t)):])

	switch head {
	case "IF":
		p.pos++
		return p.parseIf(rest, line)
	case "WHILE":
		p.pos++
		cond, err := parseExpr(rest)
		if err != nil {
			return nil, fmt.Errorf("while: %w", err)
		}
		body, term, err := p.parseBlock("END_WHILE")
		if err != nil {
			return nil, err
		}
		if term != "END_WHILE" {
			return nil, fmt.Errorf("missing END_WHILE")
		}
		p.pos++
		return &WhileNode{Line: line, Cond: cond, Body: body}, nil
	case "FUNCTION":
		p.pos++
		name, params, err := parseFuncSig(rest)
		if err != nil {
			return nil, err
		}
		body, term, err := p.parseBlock("END_FUNCTION")
		if err != nil {
			return nil, err
		}
		if term != "END_FUNCTION" {
			return nil, fmt.Errorf("missing END_FUNCTION")
		}
		p.pos++
		fn := &FuncNode{Line: line, Name: name, Params: params, Body: body}
		p.funcs[name] = fn
		return fn, nil
	case "BUTTON_DEF":
		p.pos++
		body, term, err := p.parseBlock("END_BUTTON")
		if err != nil {
			return nil, err
		}
		if term != "END_BUTTON" {
			return nil, fmt.Errorf("missing END_BUTTON")
		}
		p.pos++
		return &ButtonDefNode{Line: line, Body: body}, nil
	case "DELAY", "WAIT_MS":
		p.pos++
		e, err := parseExpr(rest)
		if err != nil {
			return nil, fmt.Errorf("delay: %w", err)
		}
		return &DelayNode{Line: line, Expr: e}, nil
	case "VAR":
		p.pos++
		return parseVarDecl(rest, line)
	case "RETURN":
		p.pos++
		var e Expr
		if rest != "" {
			var err error
			e, err = parseExpr(rest)
			if err != nil {
				return nil, err
			}
		}
		return &ReturnNode{Line: line, Expr: e}, nil
	case "CALL":
		p.pos++
		e, err := parseExpr(rest)
		if err != nil {
			return nil, err
		}
		return &CallNode{Line: line, Call: e}, nil
	case "STRING":
		p.pos++
		text := strings.TrimPrefix(t[len("STRING"):], " ")
		return &TextNode{Line: line, Text: text}, nil
	case "STRINGLN":
		p.pos++
		text := strings.TrimPrefix(t[len("STRINGLN"):], " ")
		return &TextNode{Line: line, Text: text, Newline: true}, nil
	}

	// $X = expr
	if strings.HasPrefix(t, "$") {
		if idx := strings.Index(t, "="); idx > 0 {
			name := strings.TrimSpace(t[:idx])
			e, err := parseExpr(strings.TrimSpace(t[idx+1:]))
			if err != nil {
				return nil, fmt.Errorf("assign: %w", err)
			}
			p.pos++
			return &AssignNode{Line: line, Name: name, Expr: e}, nil
		}
	}

	// FOO(...)
	if strings.Contains(t, "(") && strings.HasSuffix(t, ")") {
		e, err := parseExpr(t)
		if err == nil {
			if ce, ok := e.(callExpr); ok {
				p.pos++
				return &CallNode{Line: line, Call: ce}, nil
			}
		}
	}

	if isCommand(head) {
		p.pos++
		return &CmdNode{Line: line, Name: head, Args: strings.Fields(rest), Raw: t}, nil
	}

	// 普通按键 / 组合键
	if mods, code, ok := parseCombo(strings.Fields(t)); ok {
		p.pos++
		return &ComboNode{Line: line, Mods: mods, Code: code, Tokens: strings.Fields(t)}, nil
	}

	return nil, fmt.Errorf("unknown statement %q", t)
}

func (p *Parser) parseIf(condText string, line int) (Node, error) {
	condText = strings.TrimSpace(condText)
	if strings.HasSuffix(strings.ToUpper(condText), "THEN") {
		condText = strings.TrimSpace(condText[:len(condText)-4])
	}
	cond, err := parseExpr(condText)
	if err != nil {
		return nil, fmt.Errorf("if: %w", err)
	}
	thenBody, term, err := p.parseBlock("ELSE", "ELSE IF", "END_IF")
	if err != nil {
		return nil, err
	}
	node := &IfNode{Line: line, Cond: cond, Then: thenBody}
	switch term {
	case "END_IF":
		p.pos++
		return node, nil
	case "ELSE":
		p.pos++
		elseBody, term2, err := p.parseBlock("END_IF")
		if err != nil {
			return nil, err
		}
		if term2 != "END_IF" {
			return nil, fmt.Errorf("missing END_IF")
		}
		p.pos++
		node.Else = elseBody
		return node, nil
	case "ELSE IF":
		p.pos++
		if len(p.items) == 0 || p.pos > len(p.items) {
			return nil, fmt.Errorf("dangling ELSE IF")
		}
		// 当前 item 是 ELSE IF (...) 行
		it := p.items[p.pos-1]
		t := strings.TrimSpace(it.text)
		rest := strings.TrimSpace(t[len(firstWord(t)):])
		if strings.HasPrefix(strings.ToUpper(rest), "IF") {
			rest = strings.TrimSpace(rest[2:])
		}
		child, err := p.parseIf(rest, it.line)
		if err != nil {
			return nil, err
		}
		node.Else = []Node{child}
		return node, nil
	}
	return nil, fmt.Errorf("missing END_IF")
}

func parseFuncSig(s string) (string, []string, error) {
	open := strings.Index(s, "(")
	close := strings.LastIndex(s, ")")
	if open <= 0 || close < open {
		return "", nil, fmt.Errorf("bad function signature %q", s)
	}
	name := strings.ToUpper(strings.TrimSpace(s[:open]))
	var params []string
	inner := strings.TrimSpace(s[open+1 : close])
	if inner != "" {
		for _, p := range strings.Split(inner, ",") {
			params = append(params, strings.TrimSpace(p))
		}
	}
	return name, params, nil
}

func parseVarDecl(s string, line int) (Node, error) {
	idx := strings.Index(s, "=")
	if idx <= 0 {
		return nil, fmt.Errorf("bad VAR")
	}
	name := strings.TrimSpace(s[:idx])
	if !strings.HasPrefix(name, "$") {
		return nil, fmt.Errorf("VAR name must start with $")
	}
	e, err := parseExpr(strings.TrimSpace(s[idx+1:]))
	if err != nil {
		return nil, err
	}
	return &VarNode{Line: line, Name: name, Expr: e}, nil
}

func firstWord(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i]
		}
	}
	return s
}

func keyword(s string) string {
	w := strings.ToUpper(firstWord(s))
	if w == "ELSE" {
		rest := strings.TrimSpace(s[len(firstWord(s)):])
		if strings.HasPrefix(strings.ToUpper(rest), "IF") {
			return "ELSE IF"
		}
	}
	return w
}

func isCommand(h string) bool {
	switch h {
	case "ATTACKMODE", "SAVE_ATTACKMODE", "RESTORE_ATTACKMODE",
		"DEFAULT_DELAY", "DEFAULTDELAY", "REPEAT",
		"INJECT_MOD", "HOLD", "RELEASE",
		"CAPSLOCK", "NUMLOCK", "SCROLLOCK",
		"RANDOM_LOWERCASE_LETTER", "RANDOM_UPPERCASE_LETTER", "RANDOM_LETTER",
		"RANDOM_NUMBER", "RANDOM_SPECIAL", "RANDOM_CHAR",
		"LED_R", "LED_G", "LED_OFF",
		"STOP_PAYLOAD", "RESTART_PAYLOAD", "RESET",
		"HIDE_PAYLOAD", "RESTORE_PAYLOAD", "EXFIL",
		"WAIT_FOR_BUTTON_PRESS", "DISABLE_BUTTON", "ENABLE_BUTTON",
		"WAIT_FOR_CAPS_ON", "WAIT_FOR_CAPS_OFF", "WAIT_FOR_CAPS_CHANGE",
		"WAIT_FOR_NUM_ON", "WAIT_FOR_NUM_OFF", "WAIT_FOR_NUM_CHANGE",
		"WAIT_FOR_SCROLL_ON", "WAIT_FOR_SCROLL_OFF", "WAIT_FOR_SCROLL_CHANGE",
		"SAVE_HOST_KEYBOARD_LOCK_STATE", "RESTORE_HOST_KEYBOARD_LOCK_STATE",
		"MOUSE_MOVE", "MOUSE_CLICK", "MOUSE_DOWN", "MOUSE_UP", "MOUSE_SCROLL", "MOUSE_ACCEL",
		"KEYCODE", "LOG":
		return true
	}
	return false
}
