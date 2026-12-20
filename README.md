# simple_db

## Overview

This repository contains a Go implementation of Simple DB.
All code is written by Codex.

## Chapter 9: Parsing

`internal/parse` implements the SimpleDB SQL lexer and recursive-descent parser.
It produces query and update data using the existing query expressions and record
schemas. The example prints parsed statements; it does not execute SQL.

```sh
go run ./cmd/ch09
go run ./cmd/ch09 "create table student (sid int, sname varchar(20))"
go test ./...
```

## Chapter 10: Planning

`internal/plan` turns parsed SQL into table, selection, projection, and product
plans. `server.NewSimpleDB` in `internal/server` wires the basic query and update
planners to the same metadata manager. Use a dedicated database directory.

- `Planner.CreateQueryPlan` expands views and returns a plan. Call `OpenScan` to
  read rows and close the scan before committing or rolling back.
- `Planner.ExecuteUpdate` runs INSERT, UPDATE, DELETE, CREATE TABLE, CREATE VIEW,
  or CREATE INDEX and returns the affected row count. Roll back the transaction
  on error. CREATE INDEX stores the definition only, as in chapter 10.
- `BasicQueryPlanner` follows FROM order. `BetterQueryPlanner` compares the
  estimated block accesses of both product orders at each step. The chapter 7
  statistics are cached and refreshed periodically or when the database reopens,
  so estimates can lag behind writes.

The example runs Figure 10.17 in a temporary database. The tests also build
Figure 10.5 by hand and compare the two query planners.

```sh
go run ./cmd/ch10
go test ./...
```
