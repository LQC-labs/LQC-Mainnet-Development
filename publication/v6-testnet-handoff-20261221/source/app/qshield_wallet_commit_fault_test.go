//go:build pqc05cross

package app_test

import (
	"bytes"
	"os"
	"sync/atomic"
	"syscall"

	dbm "github.com/cosmos/cosmos-db"
)

type enrollmentCommitFaultDB struct {
	dbm.DB
	target             string
	captureMetadata    func(func() error) error
	captureEnrollment  func(func() error) error
	enrollmentKeyBytes []byte
	armed              atomic.Bool
	fired              atomic.Bool
	writes             atomic.Int64
	enrollmentWrites   atomic.Int64
}

func (d *enrollmentCommitFaultDB) NewBatch() dbm.Batch {
	return &enrollmentCommitFaultBatch{Batch: d.DB.NewBatch(), db: d}
}

func (d *enrollmentCommitFaultDB) NewBatchWithSize(size int) dbm.Batch {
	return &enrollmentCommitFaultBatch{Batch: d.DB.NewBatchWithSize(size), db: d}
}

type enrollmentCommitFaultBatch struct {
	dbm.Batch
	db                    *enrollmentCommitFaultDB
	enrollment            bool
	containsEnrollmentKey bool
	latest                bool
}

func (b *enrollmentCommitFaultBatch) Set(key, value []byte) error {
	if bytes.HasPrefix(key, []byte("s/k:pqc05_enrollment_test/")) {
		b.enrollment = true
		b.containsEnrollmentKey = b.containsEnrollmentKey ||
			(len(b.db.enrollmentKeyBytes) > 0 && bytes.Contains(value, b.db.enrollmentKeyBytes))
	}
	b.latest = b.latest || bytes.Equal(key, []byte("s/latest"))
	return b.Batch.Set(key, value)
}

func (b *enrollmentCommitFaultBatch) Write() error {
	return b.write(b.Batch.Write)
}

func (b *enrollmentCommitFaultBatch) WriteSync() error {
	return b.write(b.Batch.WriteSync)
}

func (b *enrollmentCommitFaultBatch) write(writeBatch func() error) error {
	if !b.db.armed.Load() {
		return writeBatch()
	}
	if b.containsEnrollmentKey && b.db.captureEnrollment != nil && b.db.fired.CompareAndSwap(false, true) {
		return b.db.captureEnrollment(writeBatch)
	}
	if b.latest && b.db.captureMetadata != nil && b.db.fired.CompareAndSwap(false, true) {
		return b.db.captureMetadata(writeBatch)
	}
	if ((b.enrollment && b.db.target == "enrollment-tree") || (b.latest && b.db.target == "root-metadata")) &&
		b.db.fired.CompareAndSwap(false, true) {
		return &os.PathError{Op: "LevelDB batch write", Path: b.db.target, Err: syscall.EIO}
	}
	if err := writeBatch(); err != nil {
		return err
	}
	b.db.writes.Add(1)
	if b.enrollment {
		b.db.enrollmentWrites.Add(1)
	}
	return nil
}
