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
