// Copyright (C) 2026 Alkira Inc. All Rights Reserved.

package tenant

import (
	"context"
	"encoding/json"
)

// mgmtCreate, mgmtGet, mgmtUpdate, mgmtDelete and mgmtList run one Core
// call for a management family descriptor.
func mgmtCreate[T any](ctx context.Context, ac *AlkiraClient, d Descriptor, obj *T) (*T, *WriteResult, error) {
	core, err := NewCore[T](ac, d)
	if err != nil {
		return nil, nil, err
	}
	return core.Create(ctx, obj, WriteOptions{})
}

func mgmtGet[T any](ctx context.Context, ac *AlkiraClient, d Descriptor, id string) (*T, []byte, error) {
	core, err := NewCore[T](ac, d)
	if err != nil {
		return nil, nil, err
	}
	return core.Get(ctx, id)
}

func mgmtUpdate[T any](ctx context.Context, ac *AlkiraClient, d Descriptor, id string, patch json.RawMessage) (*T, *WriteResult, error) {
	core, err := NewCore[T](ac, d)
	if err != nil {
		return nil, nil, err
	}
	return core.Update(ctx, id, patch, ListEdits{})
}

func mgmtDelete[T any](ctx context.Context, ac *AlkiraClient, d Descriptor, id string) (*WriteResult, error) {
	core, err := NewCore[T](ac, d)
	if err != nil {
		return nil, err
	}
	return core.Delete(ctx, id)
}

func mgmtList[T any](ctx context.Context, ac *AlkiraClient, d Descriptor) ([]T, error) {
	core, err := NewCore[T](ac, d)
	if err != nil {
		return nil, err
	}
	return core.ListPaged(ctx)
}
