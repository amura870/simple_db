// Package server wires the storage, transaction, metadata and planning layers.
package server

import (
	"errors"

	"example.com/simpledb/internal/buffer"
	"example.com/simpledb/internal/concurrency"
	"example.com/simpledb/internal/file"
	"example.com/simpledb/internal/log"
	"example.com/simpledb/internal/metadata"
	"example.com/simpledb/internal/plan"
	"example.com/simpledb/internal/tx"
)

type SimpleDB struct {
	fm      *file.FileMgr
	lm      *log.LogMgr
	bm      *buffer.BufferMgr
	locks   *concurrency.LockTable
	md      *metadata.MetadataMgr
	planner *plan.Planner
}

// NewSimpleDB opens a dedicated database directory or initializes an empty one.
func NewSimpleDB(dir string) (*SimpleDB, error) {
	// A block must fit the view catalog's 100-character UTF-8 definition.
	fm := file.NewFileMgr(dir, 4096)
	isNew := fm.Length("tblcat.tbl") == 0
	lm := log.NewLogMgr(fm, "simpledb.log")
	db := &SimpleDB{
		fm: fm, lm: lm, bm: buffer.NewBufferMgr(fm, lm, 8),
		locks: concurrency.NewLockTable(),
	}
	t, err := db.NewTx()
	if err != nil {
		return nil, errors.Join(err, fm.Close())
	}
	if !isNew {
		if err := t.Recover(); err != nil {
			return nil, errors.Join(err, fm.Close())
		}
	}
	db.md, err = metadata.NewMetadataMgr(isNew, t)
	if err != nil {
		return nil, errors.Join(err, t.Rollback(), fm.Close())
	}
	db.planner = plan.NewPlanner(plan.NewBasicQueryPlanner(db.md), plan.NewBasicUpdatePlanner(db.md))
	if err := t.Commit(); err != nil {
		return nil, errors.Join(err, fm.Close())
	}
	return db, nil
}

func (db *SimpleDB) NewTx() (*tx.Transaction, error) {
	return tx.New(db.fm, db.lm, db.bm, db.locks)
}

func (db *SimpleDB) MetadataMgr() *metadata.MetadataMgr { return db.md }
func (db *SimpleDB) Planner() *plan.Planner             { return db.planner }
func (db *SimpleDB) Close() error                       { return db.fm.Close() }
