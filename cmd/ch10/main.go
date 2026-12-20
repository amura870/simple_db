// Run the PlannerTest example from Fig. 10.17 in a temporary database.
package main

import (
	"errors"
	"fmt"
	"os"

	"example.com/simpledb/internal/plan"
	"example.com/simpledb/internal/server"
	"example.com/simpledb/internal/tx"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() (err error) {
	dir, err := os.MkdirTemp("", "studentdb-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	db, err := server.NewSimpleDB(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	// Transactionを作成
	t, err := db.NewTx()
	if err != nil {
		return err
	}
	// 実際のクエリを実行
	if err := example(db.Planner(), t); err != nil {
		return errors.Join(err, t.Rollback())
	}
	return t.Commit()
}

func example(planner *plan.Planner, t *tx.Transaction) error {
	// studentテーブルを作成
	for _, sql := range []string{
		"create table student (sname varchar(20), gradyear int, majorid int)",
		"insert into student (sname, gradyear, majorid) values ('amy', 2020, 10)",
		"insert into student (sname, gradyear, majorid) values ('bob', 2021, 30)",
		"insert into student (sname, gradyear, majorid) values ('cal', 2022, 30)",
	} {
		if _, err := planner.ExecuteUpdate(sql, t); err != nil {
			return err
		}
	}
	// studentテーブルに対してクエリを実行
	p, err := planner.CreateQueryPlan("select sname, gradyear from student", t)
	if err != nil {
		return err
	}
	if err := printStudents(p); err != nil {
		return err
	}
	n, err := planner.ExecuteUpdate("delete from STUDENT where MajorId = 30", t)
	if err != nil {
		return err
	}
	fmt.Println(n, "students were deleted")
	return nil
}

func printStudents(p plan.Plan) (err error) {
	s, err := p.OpenScan()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	for {
		ok, err := s.Next()
		if err != nil || !ok {
			return err
		}
		name, err := s.GetString("sname")
		if err != nil {
			return err
		}
		year, err := s.GetInt("gradyear")
		if err != nil {
			return err
		}
		fmt.Println(name, year)
	}
}
