package plan

import (
	"fmt"

	"example.com/simpledb/internal/parse"
	"example.com/simpledb/internal/tx"
)

type QueryPlanner interface {
	CreatePlan(*parse.QueryData, *tx.Transaction) (Plan, error)
}

type UpdatePlanner interface {
	ExecuteInsert(*parse.InsertData, *tx.Transaction) (int, error)
	ExecuteDelete(*parse.DeleteData, *tx.Transaction) (int, error)
	ExecuteModify(*parse.ModifyData, *tx.Transaction) (int, error)
	ExecuteCreateTable(*parse.CreateTableData, *tx.Transaction) (int, error)
	ExecuteCreateView(*parse.CreateViewData, *tx.Transaction) (int, error)
	ExecuteCreateIndex(*parse.CreateIndexData, *tx.Transaction) (int, error)
}

type Planner struct {
	queries QueryPlanner
	updates UpdatePlanner
}

func NewPlanner(queries QueryPlanner, updates UpdatePlanner) *Planner {
	return &Planner{queries, updates}
}

func (p *Planner) CreateQueryPlan(sql string, t *tx.Transaction) (Plan, error) {
	data, err := parse.NewParser(sql).Query()
	if err != nil {
		return nil, err
	}
	return p.queries.CreatePlan(data, t)
}

// ExecuteUpdate returns the number of affected records. The caller owns the
// transaction and should roll it back if execution fails.
func (p *Planner) ExecuteUpdate(sql string, t *tx.Transaction) (int, error) {
	data, err := parse.NewParser(sql).UpdateCmd()
	if err != nil {
		return 0, err
	}
	switch d := data.(type) {
	case *parse.InsertData:
		return p.updates.ExecuteInsert(d, t)
	case *parse.DeleteData:
		return p.updates.ExecuteDelete(d, t)
	case *parse.ModifyData:
		return p.updates.ExecuteModify(d, t)
	case *parse.CreateTableData:
		return p.updates.ExecuteCreateTable(d, t)
	case *parse.CreateViewData:
		return p.updates.ExecuteCreateView(d, t)
	case *parse.CreateIndexData:
		return p.updates.ExecuteCreateIndex(d, t)
	default:
		return 0, fmt.Errorf("unsupported update: %T", data)
	}
}
