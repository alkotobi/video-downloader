// Package selector parses and evaluates -f format expressions.
package selector

import (
	"fmt"
	"strings"
)

// Expr is a comma-separated list of independent selections.
type Expr struct {
	Alternatives []Alt
}

// Alt is a list of '/'-separated fallback alternatives.
type Alt struct {
	Fallbacks []Merge
}

// Merge is a plus-separated list of streams to download together.
type Merge struct {
	Terms []Term
}

// Term is a selector with filters, or a parenthesized expression.
type Term struct {
	Selector string
	Filters  []Filter
	Nested   *Expr
}

// Filter is one bracketed field comparison.
type Filter struct {
	Field    string
	Op       string
	Value    string
	Optional bool
	Negate   bool
}

type parser struct {
	source string
	pos    int
}

// Parse converts a format expression into an AST.
func Parse(source string) (Expr, error) {
	p := &parser{source: source}
	expr, err := p.parseExpr()
	if err != nil {
		return Expr{}, err
	}
	if p.pos != len(p.source) {
		return Expr{}, fmt.Errorf("unexpected character %q at offset %d", p.source[p.pos], p.pos)
	}
	return expr, nil
}

func (p *parser) parseExpr() (Expr, error) {
	expr := Expr{}
	for {
		alt, err := p.parseAlt()
		if err != nil {
			return Expr{}, err
		}
		expr.Alternatives = append(expr.Alternatives, alt)
		if p.peek() != ',' {
			return expr, nil
		}
		p.pos++
	}
}

func (p *parser) parseAlt() (Alt, error) {
	alt := Alt{}
	for {
		merge, err := p.parseMerge()
		if err != nil {
			return Alt{}, err
		}
		alt.Fallbacks = append(alt.Fallbacks, merge)
		if p.peek() != '/' {
			return alt, nil
		}
		p.pos++
	}
}

func (p *parser) parseMerge() (Merge, error) {
	merge := Merge{}
	for {
		term, err := p.parseTerm()
		if err != nil {
			return Merge{}, err
		}
		merge.Terms = append(merge.Terms, term)
		if p.peek() != '+' {
			return merge, nil
		}
		p.pos++
	}
}

func (p *parser) parseTerm() (Term, error) {
	if p.peek() == '(' {
		p.pos++
		nested, err := p.parseExpr()
		if err != nil {
			return Term{}, err
		}
		if p.peek() != ')' {
			return Term{}, fmt.Errorf("missing ')' at offset %d", p.pos)
		}
		p.pos++
		return Term{Nested: &nested}, nil
	}
	start := p.pos
	for p.pos < len(p.source) && !strings.ContainsRune("[/,+)", rune(p.source[p.pos])) {
		p.pos++
	}
	if p.pos == start {
		return Term{}, fmt.Errorf("empty selector at offset %d", p.pos)
	}
	term := Term{Selector: p.source[start:p.pos]}
	for p.peek() == '[' {
		filter, err := p.parseFilter()
		if err != nil {
			return Term{}, err
		}
		term.Filters = append(term.Filters, filter)
	}
	return term, nil
}

func (p *parser) parseFilter() (Filter, error) {
	p.pos++
	end := strings.IndexByte(p.source[p.pos:], ']')
	if end < 0 {
		return Filter{}, fmt.Errorf("unclosed filter at offset %d", p.pos)
	}
	body := p.source[p.pos : p.pos+end]
	p.pos += end + 1
	if body == "" {
		return Filter{}, fmt.Errorf("empty filter at offset %d", p.pos)
	}
	filter := Filter{}
	operators := []string{"<=", ">=", "!=", "*=", "^=", "$=", "~=", "<", ">", "="}
	index := -1
	for _, op := range operators {
		if at := strings.Index(body, op); at >= 0 && (index < 0 || at < index) {
			index, filter.Op = at, op
		}
	}
	if index < 0 {
		return Filter{}, fmt.Errorf("filter %q has no operator", body)
	}
	field := strings.TrimSpace(body[:index])
	if strings.HasSuffix(field, "?") {
		filter.Optional = true
		field = strings.TrimSuffix(field, "?")
	}
	if strings.HasSuffix(field, "!") {
		filter.Negate = true
		field = strings.TrimSuffix(field, "!")
	}
	filter.Field = field
	filter.Value = strings.TrimSpace(body[index+len(filter.Op):])
	if filter.Value == "" {
		return Filter{}, fmt.Errorf("filter %q has no value", body)
	}
	return filter, nil
}

func (p *parser) peek() byte {
	if p.pos >= len(p.source) {
		return 0
	}
	return p.source[p.pos]
}
