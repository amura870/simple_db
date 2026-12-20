// Package plan builds executable query trees and estimates their cost.
package plan

import (
	"errors"

	"example.com/simpledb/internal/metadata"
	"example.com/simpledb/internal/query"
	"example.com/simpledb/internal/record"
	"example.com/simpledb/internal/tx"
)

// Plan describes a query in the transaction that created it. Each OpenScan returns
// an independent scan that the caller must close before ending the transaction.
type Plan interface {
	OpenScan() (query.Scan, error)
	EstimatedBlockAccesses() int
	EstimatedOutputRows() int
	EstimatedDistinctCount(field string) int
	OutputSchema() *record.Schema
}

type TablePlan struct {
	tx     *tx.Transaction
	name   string
	layout *record.Layout
	stats  metadata.StatInfo
}

func NewTablePlan(t *tx.Transaction, name string, md *metadata.MetadataMgr) (*TablePlan, error) {
	layout, err := md.GetLayout(name, t)
	if err != nil {
		return nil, err
	}
	stats, err := md.GetStatInfo(name, layout, t)
	if err != nil {
		return nil, err
	}
	return &TablePlan{t, name, layout, stats}, nil
}

func (p *TablePlan) OpenScan() (query.Scan, error) {
	s, err := query.NewTableScan(p.tx, p.name, p.layout)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (p *TablePlan) EstimatedBlockAccesses() int             { return p.stats.BlocksAccessed() }
func (p *TablePlan) EstimatedOutputRows() int                { return p.stats.RecordsOutput() }
func (p *TablePlan) EstimatedDistinctCount(field string) int { return p.stats.DistinctValues(field) }
func (p *TablePlan) OutputSchema() *record.Schema            { return p.layout.Schema() }

type SelectPlan struct {
	input Plan
	pred  *query.Predicate
}

func NewSelectPlan(input Plan, pred *query.Predicate) *SelectPlan {
	return &SelectPlan{input, pred}
}

func (p *SelectPlan) OpenScan() (query.Scan, error) {
	s, err := p.input.OpenScan()
	if err != nil {
		return nil, err
	}
	return query.NewSelectScan(s, p.pred), nil
}

func (p *SelectPlan) EstimatedBlockAccesses() int { return p.input.EstimatedBlockAccesses() }
func (p *SelectPlan) EstimatedOutputRows() int {
	return p.input.EstimatedOutputRows() / p.pred.ReductionFactor(p.input)
}
func (p *SelectPlan) EstimatedDistinctCount(field string) int {
	if _, ok := p.pred.EquatesWithConstant(field); ok {
		return 1
	}
	if other, ok := p.pred.EquatesWithField(field); ok {
		return min(p.input.EstimatedDistinctCount(field), p.input.EstimatedDistinctCount(other))
	}
	return p.input.EstimatedDistinctCount(field)
}
func (p *SelectPlan) OutputSchema() *record.Schema { return p.input.OutputSchema() }

type ProjectPlan struct {
	input  Plan
	fields []string
	schema *record.Schema
}

func NewProjectPlan(input Plan, fields []string) (*ProjectPlan, error) {
	from, schema := input.OutputSchema(), &record.Schema{}
	for _, name := range fields {
		if err := schema.Add(name, from); err != nil {
			return nil, err
		}
	}
	return &ProjectPlan{input, append([]string(nil), fields...), schema}, nil
}

func (p *ProjectPlan) OpenScan() (query.Scan, error) {
	s, err := p.input.OpenScan()
	if err != nil {
		return nil, err
	}
	return query.NewProjectScan(s, p.fields), nil
}

func (p *ProjectPlan) EstimatedBlockAccesses() int { return p.input.EstimatedBlockAccesses() }
func (p *ProjectPlan) EstimatedOutputRows() int    { return p.input.EstimatedOutputRows() }
func (p *ProjectPlan) EstimatedDistinctCount(field string) int {
	return p.input.EstimatedDistinctCount(field)
}
func (p *ProjectPlan) OutputSchema() *record.Schema { return p.schema }

type ProductPlan struct {
	left, right Plan
	schema      *record.Schema
}

func NewProductPlan(left, right Plan) (*ProductPlan, error) {
	schema := &record.Schema{}
	if err := schema.AddAll(left.OutputSchema()); err != nil {
		return nil, err
	}
	if err := schema.AddAll(right.OutputSchema()); err != nil {
		return nil, err
	}
	return &ProductPlan{left, right, schema}, nil
}

func (p *ProductPlan) OpenScan() (query.Scan, error) {
	left, err := p.left.OpenScan()
	if err != nil {
		return nil, err
	}
	right, err := p.right.OpenScan()
	if err != nil {
		return nil, errors.Join(err, left.Close())
	}
	s, err := query.NewProductScan(left, right)
	if err != nil {
		return nil, errors.Join(err, left.Close(), right.Close())
	}
	return s, nil
}

// The right scan is restarted for every record of the left scan.
func (p *ProductPlan) EstimatedBlockAccesses() int {
	return p.left.EstimatedBlockAccesses() + p.left.EstimatedOutputRows()*p.right.EstimatedBlockAccesses()
}
func (p *ProductPlan) EstimatedOutputRows() int {
	return p.left.EstimatedOutputRows() * p.right.EstimatedOutputRows()
}
func (p *ProductPlan) EstimatedDistinctCount(field string) int {
	if p.left.OutputSchema().HasField(field) {
		return p.left.EstimatedDistinctCount(field)
	}
	return p.right.EstimatedDistinctCount(field)
}
func (p *ProductPlan) OutputSchema() *record.Schema { return p.schema }
