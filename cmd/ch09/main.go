package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/simpledb/internal/parse"
)

// Pass one SQL statement as an argument. With no arguments, parse the example.
func main() {
	sql := "select sname from student where gradyear=2026 and majorid=10"
	if len(os.Args) > 1 {
		sql = strings.Join(os.Args[1:], " ")
	}
	if err := run(sql); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(sql string) error {
	p := parse.NewParser(sql)
	if parse.NewLexer(sql).MatchKeyword("select") {
		data, err := p.Query()
		if err != nil {
			return err
		}
		fmt.Println("fields:", data.Fields())
		fmt.Println("tables:", data.Tables())
		fmt.Println("predicate:", data.Pred())
		fmt.Println("SQL:", data)
		return nil
	}
	data, err := p.UpdateCmd()
	if err != nil {
		return err
	}
	switch d := data.(type) {
	case *parse.InsertData:
		fmt.Printf("insert: table=%s fields=%v values=%v\n", d.TableName(), d.Fields(), d.Vals())
	case *parse.DeleteData:
		fmt.Printf("delete: table=%s predicate=%s\n", d.TableName(), d.Pred())
	case *parse.ModifyData:
		fmt.Printf("update: table=%s field=%s value=%s predicate=%s\n", d.TableName(), d.TargetField(), d.NewValue(), d.Pred())
	case *parse.CreateTableData:
		fmt.Printf("create table: name=%s fields=%v\n", d.TableName(), d.NewSchema().Fields())
	case *parse.CreateViewData:
		fmt.Printf("create view: name=%s definition=%s\n", d.ViewName(), d.ViewDef())
	case *parse.CreateIndexData:
		fmt.Printf("create index: name=%s table=%s field=%s\n", d.IndexName(), d.TableName(), d.FieldName())
	}
	return nil
}
