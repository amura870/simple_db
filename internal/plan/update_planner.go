package plan

import (
	"errors"
	"fmt"

	"example.com/simpledb/internal/metadata"
	"example.com/simpledb/internal/parse"
	"example.com/simpledb/internal/query"
	"example.com/simpledb/internal/tx"
)

type BasicUpdatePlanner struct{ md *metadata.MetadataMgr }

func NewBasicUpdatePlanner(md *metadata.MetadataMgr) *BasicUpdatePlanner {
	return &BasicUpdatePlanner{md}
}

func (p *BasicUpdatePlanner) ExecuteDelete(d *parse.DeleteData, t *tx.Transaction) (int, error) {
	return p.updateRows(t, d.TableName(), d.Pred(), query.UpdateScan.Delete)
}

func (p *BasicUpdatePlanner) ExecuteModify(d *parse.ModifyData, t *tx.Transaction) (int, error) {
	return p.updateRows(t, d.TableName(), d.Pred(), func(s query.UpdateScan) error {
		v, err := d.NewValue().Evaluate(s)
		if err != nil {
			return err
		}
		return s.SetVal(d.TargetField(), v)
	})
}

// DELETE and UPDATE share the same selection plan and differ only in what
// they do with each matching record.
func (p *BasicUpdatePlanner) updateRows(t *tx.Transaction, name string, pred *query.Predicate,
	apply func(query.UpdateScan) error) (count int, err error) {
	table, err := NewTablePlan(t, name, p.md)
	if err != nil {
		return 0, err
	}
	s, err := openUpdate(NewSelectPlan(table, pred))
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	for {
		ok, err := s.Next()
		if err != nil || !ok {
			return count, err
		}
		if err := apply(s); err != nil {
			return count, err
		}
		count++
	}
}

func (p *BasicUpdatePlanner) ExecuteInsert(d *parse.InsertData, t *tx.Transaction) (count int, err error) {
	fields, vals := d.Fields(), d.Vals()
	if len(fields) != len(vals) {
		return 0, fmt.Errorf("insert has %d fields and %d values", len(fields), len(vals))
	}
	table, err := NewTablePlan(t, d.TableName(), p.md)
	if err != nil {
		return 0, err
	}
	s, err := openUpdate(table)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	if err := s.Insert(); err != nil {
		return 0, err
	}
	for i, field := range fields {
		if err := s.SetVal(field, vals[i]); err != nil {
			return 0, err
		}
	}
	return 1, nil
}

func openUpdate(p Plan) (query.UpdateScan, error) {
	s, err := p.OpenScan()
	if err != nil {
		return nil, err
	}
	u, ok := s.(query.UpdateScan)
	if !ok {
		return nil, errors.Join(fmt.Errorf("plan %T is not updatable", p), s.Close())
	}
	return u, nil
}

func (p *BasicUpdatePlanner) ExecuteCreateTable(d *parse.CreateTableData, t *tx.Transaction) (int, error) {
	return 0, p.md.CreateTable(d.TableName(), d.NewSchema(), t)
}

func (p *BasicUpdatePlanner) ExecuteCreateView(d *parse.CreateViewData, t *tx.Transaction) (int, error) {
	return 0, p.md.CreateView(d.ViewName(), d.ViewDef(), t)
}

func (p *BasicUpdatePlanner) ExecuteCreateIndex(d *parse.CreateIndexData, t *tx.Transaction) (int, error) {
	return 0, p.md.CreateIndex(d.IndexName(), d.TableName(), d.FieldName(), t)
}
