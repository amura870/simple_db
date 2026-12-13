package parse_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"example.com/simpledb/internal/parse"
	"example.com/simpledb/internal/query"
	"example.com/simpledb/internal/record"
)

func TestQuery(t *testing.T) {
	d, err := parse.NewParser("SELECT SName, DName FROM Student, Dept WHERE MajorId=DId AND DName='Math';").Query()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Fields(), []string{"sname", "dname"}) ||
		!reflect.DeepEqual(d.Tables(), []string{"student", "dept"}) {
		t.Fatalf("unexpected fields or tables: %v, %v", d.Fields(), d.Tables())
	}
	if field, ok := d.Pred().EquatesWithField("majorid"); !ok || field != "did" {
		t.Fatalf("join predicate = %q, %v", field, ok)
	}
	value, ok := d.Pred().EquatesWithConstant("dname")
	if !ok || !value.Equals(query.NewStringConstant("Math")) {
		t.Fatal("lost string predicate")
	}
	want := "select sname, dname from student, dept where majorid=did and dname='Math'"
	if d.String() != want {
		t.Fatalf("SQL = %q; want %q", d.String(), want)
	}
	// Returned list slices must not let callers rewrite a saved view definition.
	d.Fields()[0] = "changed"
	d.Tables()[0] = "changed"
	if d.String() != want {
		t.Fatal("accessor exposed internal slice")
	}
}

func TestUpdateCommands(t *testing.T) {
	tests := []struct {
		sql   string
		check func(*testing.T, parse.UpdateData)
	}{
		{"insert into Student (SId, SName) values (7, 'Joe');", func(t *testing.T, data parse.UpdateData) {
			d, ok := data.(*parse.InsertData)
			if !ok {
				t.Fatalf("type = %T", data)
			}
			if d.TableName() != "student" || !reflect.DeepEqual(d.Fields(), []string{"sid", "sname"}) ||
				!reflect.DeepEqual(d.Vals(), []query.Constant{query.NewIntConstant(7), query.NewStringConstant("Joe")}) {
				t.Fatalf("unexpected insert: %+v", d)
			}
		}},
		{"delete from Student where SId=7", func(t *testing.T, data parse.UpdateData) {
			d, ok := data.(*parse.DeleteData)
			if !ok {
				t.Fatalf("type = %T", data)
			}
			if d.TableName() != "student" || d.Pred().String() != "sid=7" {
				t.Fatalf("unexpected delete: %+v", d)
			}
		}},
		{"update Student set MajorId=DId where SName='Joe'", func(t *testing.T, data parse.UpdateData) {
			d, ok := data.(*parse.ModifyData)
			if !ok {
				t.Fatalf("type = %T", data)
			}
			field, isField := d.NewValue().AsFieldName()
			if d.TableName() != "student" || d.TargetField() != "majorid" || !isField || field != "did" || d.Pred().String() != "sname='Joe'" {
				t.Fatalf("unexpected modify: %+v", d)
			}
		}},
		{"create table Student (SId int, SName varchar(20))", func(t *testing.T, data parse.UpdateData) {
			d, ok := data.(*parse.CreateTableData)
			if !ok {
				t.Fatalf("type = %T", data)
			}
			want := []record.Field{{Name: "sid", Type: record.Integer}, {Name: "sname", Type: record.Varchar, Length: 20}}
			if d.TableName() != "student" || !reflect.DeepEqual(d.NewSchema().Fields(), want) {
				t.Fatalf("unexpected schema: %v", d.NewSchema().Fields())
			}
		}},
		{"create view Names as select SName from Student", func(t *testing.T, data parse.UpdateData) {
			d, ok := data.(*parse.CreateViewData)
			if !ok {
				t.Fatalf("type = %T", data)
			}
			if d.ViewName() != "names" || d.ViewDef() != "select sname from student" {
				t.Fatalf("unexpected view: %+v", d)
			}
		}},
		{"create index StudentId on Student (SId)", func(t *testing.T, data parse.UpdateData) {
			d, ok := data.(*parse.CreateIndexData)
			if !ok {
				t.Fatalf("type = %T", data)
			}
			if d.IndexName() != "studentid" || d.TableName() != "student" || d.FieldName() != "sid" {
				t.Fatalf("unexpected index: %+v", d)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.sql, func(t *testing.T) {
			d, err := parse.NewParser(tt.sql).UpdateCmd()
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, d)
		})
	}
}

func TestOptionalWhere(t *testing.T) {
	q, err := parse.NewParser("select a from t").Query()
	if err != nil {
		t.Fatal(err)
	}
	d, err := parse.NewParser("delete from t").UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	m, err := parse.NewParser("update t set a=-3").UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	for _, pred := range []*query.Predicate{q.Pred(), d.(*parse.DeleteData).Pred(), m.(*parse.ModifyData).Pred()} {
		ok, err := pred.IsSatisfied(nil)
		if err != nil || !ok || pred.String() != "" {
			t.Fatal("missing WHERE must be true")
		}
	}
	value, ok := m.(*parse.ModifyData).NewValue().AsConstant()
	if !ok || !value.Equals(query.NewIntConstant(-3)) {
		t.Fatal("lost assignment constant")
	}
}

func TestViewRoundTrip(t *testing.T) {
	for _, value := range []string{"Math", "O'Brien", "", "select", "東京", "a\nb", `C:\tmp`} {
		t.Run(value, func(t *testing.T) {
			constant := query.NewStringConstant(value)
			sql := "create view v as select name from student where name=" + constant.String()
			data, err := parse.NewParser(sql).UpdateCmd()
			if err != nil {
				t.Fatal(err)
			}
			definition := data.(*parse.CreateViewData).ViewDef()
			q, err := parse.NewParser(definition).Query()
			if err != nil {
				t.Fatal(err)
			}
			got, ok := q.Pred().EquatesWithConstant("name")
			if !ok || !got.Equals(constant) || q.String() != definition {
				t.Fatal("view changed on reparse")
			}
		})
	}
}

func TestInvalidSyntax(t *testing.T) {
	queries := []string{
		"", "select from t", "select * from t", "select a, from t", "select a from",
		"select a from t,", "select a from t where", "select a from t where a=",
		"select a from t where a=1 and", "select a from t where a>1",
		"select a from t where a=1 or b=2", "select a from t garbage",
		"select a from t; select b from t", "select a from t;;",
		"select a from t where a=1.5", "select a from t where a=2147483648",
		"select a from t where a=-2147483649", "select a from t where a='unterminated",
		"select a from t where a=\"double quoted\"", "select a from t where a=1 'unterminated",
		"select a from t where a=1; 'unterminated", "select select from t",
	}
	updates := []string{
		"", "select a from t", "drop table t", "insert t (a) values (1)",
		"insert into t () values (1)", "insert into t (a) values ()",
		"insert into t (a,) values (1)", "insert into t (a) values (1,)",
		"insert into t (a) values (field)", "insert into t (a) values (1) garbage",
		"delete t", "delete from t where", "update t set a=", "update t set a=1, b=2",
		"create", "create table t ()", "create table t (a float)",
		"create table t (a varchar)", "create table t (a varchar(-1))",
		"create table t (a int, A int)", "create table t (a int,)",
		"create view v select a from t", "create view v as select from t",
		"create index i on t ()", "create index i on t (a,b)",
		"create index i on t (a); delete from t",
	}
	check := func(t *testing.T, err error) {
		t.Helper()
		var syntax *parse.BadSyntaxError
		if !errors.As(err, &syntax) {
			t.Fatalf("expected BadSyntaxError, got %v", err)
		}
	}
	for _, sql := range queries {
		t.Run("query/"+sql, func(t *testing.T) { _, err := parse.NewParser(sql).Query(); check(t, err) })
	}
	for _, sql := range updates {
		t.Run("update/"+sql, func(t *testing.T) { _, err := parse.NewParser(sql).UpdateCmd(); check(t, err) })
	}
}

func TestParserDoesNotCheckSemantics(t *testing.T) {
	// Table existence, comparison types, and INSERT arity belong to the planner.
	if _, err := parse.NewParser("select missing from absent where 65='abc'").Query(); err != nil {
		t.Fatal(err)
	}
	if _, err := parse.NewParser("insert into absent (a,b) values (1)").UpdateCmd(); err != nil {
		t.Fatal(err)
	}
}

func TestLongPredicate(t *testing.T) {
	sql := "select a from t where " + strings.Repeat("a=1 and ", 10000) + "a=1"
	q, err := parse.NewParser(sql).Query()
	if err != nil {
		t.Fatal(err)
	}
	if q.String() != sql {
		t.Fatal("lost terms from long predicate")
	}
}

func TestParsedConstantPredicates(t *testing.T) {
	for _, tt := range []struct {
		sql  string
		want bool
	}{
		{"1=1 and 'a'='a'", true}, {"1=2", false}, {"1='1'", false}, {"'A'='a'", false},
	} {
		p, err := parse.NewParser(tt.sql).Predicate()
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.IsSatisfied(nil)
		if err != nil || got != tt.want {
			t.Fatalf("%s: %v, %v", tt.sql, got, err)
		}
	}
}
