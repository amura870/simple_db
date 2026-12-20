package parse

import (
	"strings"

	"example.com/simpledb/internal/query"
	"example.com/simpledb/internal/record"
)

// Select文の解析結果
type QueryData struct {
	fields, tables []string
	pred           *query.Predicate
}

func NewQueryData(fields, tables []string, pred *query.Predicate) *QueryData {
	return &QueryData{append([]string(nil), fields...), append([]string(nil), tables...), pred}
}

func (d *QueryData) Fields() []string       { return append([]string(nil), d.fields...) }
func (d *QueryData) Tables() []string       { return append([]string(nil), d.tables...) }
func (d *QueryData) Pred() *query.Predicate { return d.pred }
func (d *QueryData) String() string {
	s := "select " + strings.Join(d.fields, ", ") + " from " + strings.Join(d.tables, ", ")
	if pred := d.pred.String(); pred != "" {
		s += " where " + pred
	}
	return s
}

// UpdateData is the result of UpdateCmd. A planner can use a type switch to
// dispatch to the six supported update/DDL operations.
type UpdateData interface{ updateData() }

type InsertData struct {
	table  string
	fields []string
	values []query.Constant
}

func NewInsertData(table string, fields []string, values []query.Constant) *InsertData {
	return &InsertData{table, append([]string(nil), fields...), append([]query.Constant(nil), values...)}
}
func (d *InsertData) TableName() string      { return d.table }
func (d *InsertData) Fields() []string       { return append([]string(nil), d.fields...) }
func (d *InsertData) Vals() []query.Constant { return append([]query.Constant(nil), d.values...) }
func (*InsertData) updateData()              {}

type DeleteData struct {
	table string
	pred  *query.Predicate
}

func NewDeleteData(table string, pred *query.Predicate) *DeleteData {
	return &DeleteData{table, pred}
}
func (d *DeleteData) TableName() string      { return d.table }
func (d *DeleteData) Pred() *query.Predicate { return d.pred }
func (*DeleteData) updateData()              {}

type ModifyData struct {
	table, field string
	value        query.Expression
	pred         *query.Predicate
}

func NewModifyData(table, field string, value query.Expression, pred *query.Predicate) *ModifyData {
	return &ModifyData{table, field, value, pred}
}
func (d *ModifyData) TableName() string          { return d.table }
func (d *ModifyData) TargetField() string        { return d.field }
func (d *ModifyData) NewValue() query.Expression { return d.value }
func (d *ModifyData) Pred() *query.Predicate     { return d.pred }
func (*ModifyData) updateData()                  {}

type CreateTableData struct {
	table  string
	schema *record.Schema
}

func NewCreateTableData(table string, schema *record.Schema) *CreateTableData {
	return &CreateTableData{table, schema}
}
func (d *CreateTableData) TableName() string         { return d.table }
func (d *CreateTableData) NewSchema() *record.Schema { return d.schema }
func (*CreateTableData) updateData()                 {}

type CreateViewData struct {
	view string
	data *QueryData
}

func NewCreateViewData(view string, data *QueryData) *CreateViewData {
	return &CreateViewData{view, data}
}
func (d *CreateViewData) ViewName() string { return d.view }
func (d *CreateViewData) ViewDef() string  { return d.data.String() }
func (*CreateViewData) updateData()        {}

type CreateIndexData struct{ index, table, field string }

func NewCreateIndexData(index, table, field string) *CreateIndexData {
	return &CreateIndexData{index, table, field}
}
func (d *CreateIndexData) IndexName() string { return d.index }
func (d *CreateIndexData) TableName() string { return d.table }
func (d *CreateIndexData) FieldName() string { return d.field }
func (*CreateIndexData) updateData()         {}
