package plan_test

import (
	"fmt"
	"slices"
	"testing"

	"example.com/simpledb/internal/plan"
	"example.com/simpledb/internal/query"
	"example.com/simpledb/internal/record"
	"example.com/simpledb/internal/server"
	"example.com/simpledb/internal/tx"
)

func openDB(t *testing.T, dir string) *server.SimpleDB {
	t.Helper()
	db, err := server.NewSimpleDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func begin(t *testing.T, db *server.SimpleDB) *tx.Transaction {
	t.Helper()
	tr, err := db.NewTx()
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func update(t *testing.T, db *server.SimpleDB, tr *tx.Transaction, sql string, want int) {
	t.Helper()
	before := tr.AvailableBuffs()
	got, err := db.Planner().ExecuteUpdate(sql, tr)
	if err != nil || got != want {
		t.Fatalf("%s: got (%d, %v), want (%d, nil)", sql, got, err, want)
	}
	if tr.AvailableBuffs() != before {
		t.Fatalf("%s left a buffer pinned", sql)
	}
}

func checkNames(t *testing.T, p plan.Plan, want ...string) {
	t.Helper()
	s, err := p.OpenScan()
	if err != nil {
		t.Fatal(err)
	}
	checkScan(t, s, want...)
}

func checkScan(t *testing.T, s query.Scan, want ...string) {
	t.Helper()
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if !s.HasField("sname") || s.HasField("majorid") {
		t.Fatal("wrong projection")
	}
	var got []string
	for {
		ok, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		name, err := s.GetString("sname")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

// Fig. 10.2 builds the same query directly from scans, without a planner.
func checkMathScan(t *testing.T, db *server.SimpleDB, tr *tx.Transaction, mathDept, major *query.Predicate) {
	t.Helper()
	table := func(name string) *query.TableScan {
		t.Helper()
		layout, err := db.MetadataMgr().GetLayout(name, tr)
		if err != nil {
			t.Fatal(err)
		}
		s, err := query.NewTableScan(tr, name, layout)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	student := table("student")
	dept := query.NewSelectScan(table("dept"), mathDept)
	product, err := query.NewProductScan(student, dept)
	if err != nil {
		t.Fatal(err)
	}
	joined := query.NewSelectScan(product, major)
	checkScan(t, query.NewProjectScan(joined, []string{"sname"}), "s0", "s3")
}

func TestUpdatesAndViews(t *testing.T) {
	db := openDB(t, t.TempDir())
	tr := begin(t, db)
	update(t, db, tr, "create table student (sid int, sname varchar(20), majorid int)", 0)
	update(t, db, tr, "create index bymajor on student (majorid)", 0)
	update(t, db, tr, "insert into student (sname, sid, majorid) values ('O''Brien', 1, 10)", 1)
	update(t, db, tr, "insert into student (sid, sname, majorid) values (2, 'Bob', 10)", 1)
	update(t, db, tr, "insert into student (sid, sname, majorid) values (3, 'Cal', 30)", 1)
	update(t, db, tr, "create view active as select sname, majorid from student where sid=majorid", 0)
	update(t, db, tr, "create view names as select sname from active where majorid=1", 0)
	update(t, db, tr, "update student set majorid=sid where majorid=10", 2)
	update(t, db, tr, "delete from student where majorid=30", 1)
	update(t, db, tr, "delete from student where majorid=30", 0)

	info, err := db.MetadataMgr().GetIndexInfo("student", tr)
	if err != nil || info["majorid"].Name != "bymajor" {
		t.Fatalf("index info: %v, %v", info, err)
	}
	p, err := db.Planner().CreateQueryPlan("select sname from names", tr)
	if err != nil {
		t.Fatal(err)
	}
	checkNames(t, p, "O'Brien")
	update(t, db, tr, "update student set sname='Amy' where sid=1", 1)
	checkNames(t, p, "Amy")
	update(t, db, tr, "delete from student", 2)
	checkNames(t, p)
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestPlansAndProductOrder(t *testing.T) {
	dir := t.TempDir()
	db := openDB(t, dir)
	tr := begin(t, db)
	update(t, db, tr, "create table student (sname varchar(20), majorid int)", 0)
	update(t, db, tr, "create table dept (did int, dname varchar(10))", 0)
	for i, dept := range []string{"math", "history", "physics"} {
		update(t, db, tr, fmt.Sprintf("insert into dept (did, dname) values (%d, '%s')", i, dept), 1)
	}
	for i := range 6 {
		update(t, db, tr, fmt.Sprintf("insert into student (sname, majorid) values ('s%d', %d)", i, i%3), 1)
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
	// Reopening the database refreshes the chapter 7 statistics.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openDB(t, dir)
	tr = begin(t, db)
	md := db.MetadataMgr()
	before := tr.AvailableBuffs()

	field := query.NewFieldExpression
	math := query.NewConstantExpression(query.NewStringConstant("math"))
	mathDept := query.NewPredicate(query.NewTerm(field("dname"), math))
	major := query.NewPredicate(query.NewTerm(field("majorid"), field("did")))
	checkMathScan(t, db, tr, mathDept, major)

	// Build the tree in Fig. 10.5 by hand.
	student, err := plan.NewTablePlan(tr, "student", md)
	if err != nil {
		t.Fatal(err)
	}
	dept, err := plan.NewTablePlan(tr, "dept", md)
	if err != nil {
		t.Fatal(err)
	}
	selected := plan.NewSelectPlan(dept, mathDept)
	if selected.EstimatedDistinctCount("dname") != 1 || selected.EstimatedOutputRows() != 1 {
		t.Fatal("wrong constant selection estimates")
	}
	product, err := plan.NewProductPlan(student, selected)
	if err != nil {
		t.Fatal(err)
	}
	joined := plan.NewSelectPlan(product, major)
	if joined.EstimatedDistinctCount("majorid") != 2 || joined.EstimatedDistinctCount("did") != 2 || joined.EstimatedOutputRows() != 2 {
		t.Fatal("wrong field equality estimates")
	}
	projected, err := plan.NewProjectPlan(joined, []string{"sname"})
	if err != nil {
		t.Fatal(err)
	}
	want := []record.Field{{Name: "sname", Type: record.Varchar, Length: 20}}
	if got := projected.OutputSchema().Fields(); !slices.Equal(got, want) {
		t.Fatalf("schema = %v, want %v", got, want)
	}
	checkNames(t, projected, "s0", "s3")

	// Each table occupies one block, so the cheaper outer scan is dept.
	const sql = "select sname from student, dept where majorid=did and dname='math'"
	better := plan.NewPlanner(plan.NewBetterQueryPlanner(md), plan.NewBasicUpdatePlanner(md))
	for planner, cost := range map[*plan.Planner]int{db.Planner(): 7, better: 4} {
		p, err := planner.CreateQueryPlan(sql, tr)
		if err != nil {
			t.Fatal(err)
		}
		if p.EstimatedBlockAccesses() != cost || p.EstimatedOutputRows() != 3 || p.EstimatedDistinctCount("sname") != 3 {
			t.Errorf("got B=%d R=%d V=%d, want %d 3 3", p.EstimatedBlockAccesses(), p.EstimatedOutputRows(), p.EstimatedDistinctCount("sname"), cost)
		}
		checkNames(t, p, "s0", "s3")
	}
	if tr.AvailableBuffs() != before {
		t.Error("query left a buffer pinned")
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestErrorsAndRollback(t *testing.T) {
	db := openDB(t, t.TempDir())
	tr := begin(t, db)
	update(t, db, tr, "create table student (sname varchar(10), majorid int)", 0)
	update(t, db, tr, "create view v1 as select a from v2", 0)
	update(t, db, tr, "create view v2 as select a from v1", 0)
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}

	tr = begin(t, db)
	before := tr.AvailableBuffs()
	for _, sql := range []string{"select from", "select a from v1", "select a from missing",
		"select missing from student", "select sname from student, student"} {
		if _, err := db.Planner().CreateQueryPlan(sql, tr); err == nil {
			t.Errorf("expected error for %q", sql)
		}
	}
	for _, sql := range []string{"delete student", "insert into student (sname) values ('Amy', 1)",
		"insert into student (sname, majorid) values ('Bob', 'wrong')"} {
		if _, err := db.Planner().ExecuteUpdate(sql, tr); err == nil {
			t.Errorf("expected error for %q", sql)
		}
	}
	if tr.AvailableBuffs() != before {
		t.Error("error path left a buffer pinned")
	}
	if err := tr.Rollback(); err != nil {
		t.Fatal(err)
	}
	tr = begin(t, db)
	p, err := db.Planner().CreateQueryPlan("select sname from student", tr)
	if err != nil {
		t.Fatal(err)
	}
	checkNames(t, p)
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}
