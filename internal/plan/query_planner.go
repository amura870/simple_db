package plan

import (
	"errors"
	"fmt"

	"example.com/simpledb/internal/metadata"
	"example.com/simpledb/internal/parse"
	"example.com/simpledb/internal/tx"
)

// BasicQueryPlanner builds products in FROM order.
type BasicQueryPlanner struct{ md *metadata.MetadataMgr }

func NewBasicQueryPlanner(md *metadata.MetadataMgr) *BasicQueryPlanner {
	return &BasicQueryPlanner{md}
}

func (p *BasicQueryPlanner) CreatePlan(data *parse.QueryData, t *tx.Transaction) (Plan, error) {
	b := queryBuilder{p.md, t, NewProductPlan, make(map[string]bool)}
	return b.build(data)
}

// BetterQueryPlanner compares both product orders at each step (Fig. 10.14).
type BetterQueryPlanner struct{ md *metadata.MetadataMgr }

func NewBetterQueryPlanner(md *metadata.MetadataMgr) *BetterQueryPlanner {
	return &BetterQueryPlanner{md}
}

// SQLの解析結果をもとに、実行手順を決める
func (p *BetterQueryPlanner) CreatePlan(data *parse.QueryData, t *tx.Transaction) (Plan, error) {
	b := queryBuilder{p.md, t, cheaperProduct, make(map[string]bool)}
	return b.build(data)
}

func cheaperProduct(left, right Plan) (*ProductPlan, error) {
	forward, err := NewProductPlan(left, right)
	if err != nil {
		return nil, err
	}
	reverse, err := NewProductPlan(right, left)
	if err != nil {
		return nil, err
	}
	if reverse.EstimatedBlockAccesses() < forward.EstimatedBlockAccesses() {
		return reverse, nil
	}
	return forward, nil
}

// Only the product strategy differs. Nested views use the same strategy and
// share the current recursion path, scoped to this query.
type queryBuilder struct {
	md       *metadata.MetadataMgr
	tx       *tx.Transaction
	product  func(Plan, Plan) (*ProductPlan, error)
	visiting map[string]bool
}

func (b *queryBuilder) build(data *parse.QueryData) (Plan, error) {
	var input Plan
	for _, name := range data.Tables() {
		next, err := b.source(name)
		if err != nil {
			return nil, err
		}
		if input == nil {
			input = next
			continue
		}
		input, err = b.product(input, next)
		if err != nil {
			return nil, err
		}
	}
	if input == nil {
		return nil, errors.New("query has no tables")
	}
	project, err := NewProjectPlan(NewSelectPlan(input, data.Pred()), data.Fields())
	if err != nil {
		return nil, err
	}
	return project, nil
}

func (b *queryBuilder) source(name string) (Plan, error) {
	if b.visiting[name] {
		return nil, fmt.Errorf("cyclic view reference: %s", name)
	}
	def, err := b.md.GetViewDef(name, b.tx)
	if errors.Is(err, metadata.ErrViewNotFound) {
		return NewTablePlan(b.tx, name, b.md)
	}
	if err != nil {
		return nil, err
	}
	data, err := parse.NewParser(def).Query()
	if err != nil {
		return nil, fmt.Errorf("view %s: %w", name, err)
	}
	b.visiting[name] = true
	defer delete(b.visiting, name)
	return b.build(data)
}
