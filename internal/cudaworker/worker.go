// Package cudaworker checks the CUDA worker and session shared by mask and pick.
package cudaworker

import (
	"context"
	"errors"
	"reflect"

	"github.com/eitamlabs/go-cudakit"
)

var ErrNoCUDA = errors.New("mask: a CUDA worker with an active device is required")

type worker interface {
	Do(context.Context, func(*cudakit.Session) error) error
}

// Check rejects missing workers before any frame processing.
func Check(ctx context.Context, w worker) error {
	if ctx == nil {
		return errors.New("mask: context required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil {
		return ErrNoCUDA
	}
	// A failed NewWorker returns a typed nil, as can a caller's adapter.
	v := reflect.ValueOf(w)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		if v.IsNil() {
			return ErrNoCUDA
		}
	}
	return nil
}

// CheckSession runs after the job leaves the worker queue.
func CheckSession(ctx context.Context, s *cudakit.Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s == nil || s.Context() == nil {
		return ErrNoCUDA
	}
	return nil
}
