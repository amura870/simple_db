package parse

import (
	"example.com/simpledb/internal/query"
	"example.com/simpledb/internal/record"
)

// Parser uses recursive descent for the chapter 9 SQL grammar. Repeated list
// elements use loops so long lists do not require recursive calls.
type Parser struct{ lex *Lexer }

func NewParser(input string) *Parser { return &Parser{lex: NewLexer(input)} }

func (p *Parser) Field() (string, error) { return p.lex.EatID() }

func (p *Parser) Constant() (query.Constant, error) {
	if p.lex.MatchStringConstant() {
		value, err := p.lex.EatStringConstant()
		return query.NewStringConstant(value), err
	}
	value, err := p.lex.EatIntConstant()
	return query.NewIntConstant(value), err
}

func (p *Parser) Expression() (query.Expression, error) {
	if p.lex.MatchID() {
		field, err := p.Field()
		return query.NewFieldExpression(field), err
	}
	value, err := p.Constant()
	return query.NewConstantExpression(value), err
}

func (p *Parser) Term() (query.Term, error) {
	lhs, err := p.Expression()
	if err != nil {
		return query.Term{}, err
	}
	if err := p.lex.EatDelim('='); err != nil {
		return query.Term{}, err
	}
	rhs, err := p.Expression()
	if err != nil {
		return query.Term{}, err
	}
	return query.NewTerm(lhs, rhs), nil
}

func (p *Parser) Predicate() (*query.Predicate, error) {
	pred := query.NewPredicate()
	for {
		term, err := p.Term()
		if err != nil {
			return nil, err
		}
		pred.ConjoinWith(query.NewPredicate(term))
		if !p.lex.MatchKeyword("and") {
			return pred, nil
		}
		if err := p.lex.EatKeyword("and"); err != nil {
			return nil, err
		}
	}
}

func (p *Parser) optionalPredicate() (*query.Predicate, error) {
	if !p.lex.MatchKeyword("where") {
		return query.NewPredicate(), nil
	}
	if err := p.lex.EatKeyword("where"); err != nil {
		return nil, err
	}
	return p.Predicate()
}

// Query parses one complete SELECT statement, with an optional final semicolon.
func (p *Parser) Query() (*QueryData, error) {
	data, err := p.query()
	if err != nil {
		return nil, err
	}
	if err := p.finish(); err != nil {
		return nil, err
	}
	return data, nil
}

func (p *Parser) query() (*QueryData, error) {
	if err := p.lex.EatKeyword("select"); err != nil {
		return nil, err
	}
	fields, err := p.idList()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("from"); err != nil {
		return nil, err
	}
	tables, err := p.idList()
	if err != nil {
		return nil, err
	}
	pred, err := p.optionalPredicate()
	if err != nil {
		return nil, err
	}
	return NewQueryData(fields, tables, pred), nil
}

// selectList, tableList, and fieldList have the same grammar: nonempty lists
// of identifiers separated by commas.
func (p *Parser) idList() ([]string, error) {
	var names []string
	for {
		name, err := p.lex.EatID()
		if err != nil {
			return nil, err
		}
		names = append(names, name)
		if !p.lex.MatchDelim(',') {
			return names, nil
		}
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
	}
}

// UpdateCmd parses one complete INSERT, DELETE, UPDATE, or CREATE statement.
// It does not execute it or check table/field existence or type compatibility.
func (p *Parser) UpdateCmd() (UpdateData, error) {
	var data UpdateData
	var err error
	switch {
	case p.lex.MatchKeyword("insert"):
		data, err = p.Insert()
	case p.lex.MatchKeyword("delete"):
		data, err = p.Delete()
	case p.lex.MatchKeyword("update"):
		data, err = p.Modify()
	default:
		data, err = p.create()
	}
	if err != nil {
		return nil, err
	}
	if err := p.finish(); err != nil {
		return nil, err
	}
	return data, nil
}

func (p *Parser) finish() error {
	if p.lex.MatchDelim(';') {
		if err := p.lex.EatDelim(';'); err != nil {
			return err
		}
	}
	if !p.lex.MatchEOF() {
		return p.lex.expected("end of input")
	}
	return nil
}

func (p *Parser) create() (UpdateData, error) {
	if err := p.lex.EatKeyword("create"); err != nil {
		return nil, err
	}
	switch {
	case p.lex.MatchKeyword("table"):
		return p.CreateTable()
	case p.lex.MatchKeyword("view"):
		return p.CreateView()
	default:
		return p.CreateIndex()
	}
}

// The methods below parse individual grammar productions. Use Query or
// UpdateCmd to also check that no unexpected tokens follow the statement.
func (p *Parser) Delete() (*DeleteData, error) {
	if err := p.lex.EatKeyword("delete"); err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("from"); err != nil {
		return nil, err
	}
	table, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	pred, err := p.optionalPredicate()
	if err != nil {
		return nil, err
	}
	return NewDeleteData(table, pred), nil
}

func (p *Parser) Insert() (*InsertData, error) {
	if err := p.lex.EatKeyword("insert"); err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("into"); err != nil {
		return nil, err
	}
	table, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	fields, err := p.idList()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("values"); err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	values, err := p.constList()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	return NewInsertData(table, fields, values), nil
}

func (p *Parser) constList() ([]query.Constant, error) {
	var values []query.Constant
	for {
		value, err := p.Constant()
		if err != nil {
			return nil, err
		}
		values = append(values, value)
		if !p.lex.MatchDelim(',') {
			return values, nil
		}
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
	}
}

func (p *Parser) Modify() (*ModifyData, error) {
	if err := p.lex.EatKeyword("update"); err != nil {
		return nil, err
	}
	table, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("set"); err != nil {
		return nil, err
	}
	field, err := p.Field()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('='); err != nil {
		return nil, err
	}
	value, err := p.Expression()
	if err != nil {
		return nil, err
	}
	pred, err := p.optionalPredicate()
	if err != nil {
		return nil, err
	}
	return NewModifyData(table, field, value, pred), nil
}

// CreateTable, CreateView, and CreateIndex start after the CREATE keyword,
// just as in the book. UpdateCmd consumes CREATE and dispatches to them.
func (p *Parser) CreateTable() (*CreateTableData, error) {
	if err := p.lex.EatKeyword("table"); err != nil {
		return nil, err
	}
	table, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	schema, err := p.fieldDefs()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	return NewCreateTableData(table, schema), nil
}

func (p *Parser) fieldDefs() (*record.Schema, error) {
	schema := &record.Schema{}
	for {
		if err := p.fieldDef(schema); err != nil {
			return nil, err
		}
		if !p.lex.MatchDelim(',') {
			return schema, nil
		}
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
	}
}

func (p *Parser) fieldDef(schema *record.Schema) error {
	start := p.lex.start
	field, err := p.Field()
	if err != nil {
		return err
	}
	if p.lex.MatchKeyword("int") {
		if err := p.lex.EatKeyword("int"); err != nil {
			return err
		}
		err = schema.AddIntField(field)
	} else {
		if err := p.lex.EatKeyword("varchar"); err != nil {
			return err
		}
		if err := p.lex.EatDelim('('); err != nil {
			return err
		}
		length, err := p.lex.EatIntConstant()
		if err != nil {
			return err
		}
		if err := p.lex.EatDelim(')'); err != nil {
			return err
		}
		if err := schema.AddStringField(field, int(length)); err != nil {
			return &BadSyntaxError{start, err.Error()}
		}
	}
	if err != nil {
		return &BadSyntaxError{start, err.Error()}
	}
	return nil
}

func (p *Parser) CreateView() (*CreateViewData, error) {
	if err := p.lex.EatKeyword("view"); err != nil {
		return nil, err
	}
	view, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("as"); err != nil {
		return nil, err
	}
	data, err := p.query()
	if err != nil {
		return nil, err
	}
	return NewCreateViewData(view, data), nil
}

func (p *Parser) CreateIndex() (*CreateIndexData, error) {
	if err := p.lex.EatKeyword("index"); err != nil {
		return nil, err
	}
	index, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("on"); err != nil {
		return nil, err
	}
	table, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	field, err := p.Field()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	return NewCreateIndexData(index, table, field), nil
}
