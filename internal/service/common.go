// Package service implements the noted.v1 gRPC services on top of the store
// and the optional AI engine.
package service

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	pb "github.com/liliang-cn/noted/gen/noted/v1"
	"github.com/liliang-cn/noted/internal/auth"
	"github.com/liliang-cn/noted/internal/store"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

// uid returns the caller's user id. The auth interceptor guarantees one.
func uid(ctx context.Context) (string, error) {
	u, ok := auth.User(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "not authenticated")
	}
	return u.ID, nil
}

// toStatus maps domain errors onto gRPC codes; anything unexpected is logged
// and returned as an opaque Internal so no SQL text leaks to clients.
func toStatus(err error) error {
	var item *store.ItemError
	if errors.As(err, &item) {
		// A batch item failed: its error's code, with the item named.
		st := status.Convert(toStatus(item.Err))
		return status.Error(st.Code(), item.Label()+": "+st.Message())
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, store.ErrConflict):
		return status.Error(codes.Aborted, "the value changed since you read it; read it again and retry")
	case errors.Is(err, store.ErrInvalid):
		msg := strings.TrimPrefix(err.Error(), store.ErrInvalid.Error()+": ")
		return status.Error(codes.InvalidArgument, msg)
	case errors.Is(err, store.ErrPrecondition):
		msg := strings.TrimPrefix(err.Error(), store.ErrPrecondition.Error()+": ")
		return status.Error(codes.FailedPrecondition, msg)
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	slog.Error("internal error", "err", err)
	return status.Error(codes.Internal, "internal error")
}

// page resolves a page size and opaque token into LIMIT/OFFSET.
func page(size int32, token string) (limit, offset int, err error) {
	limit = int(size)
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if token == "" {
		return limit, 0, nil
	}
	raw, derr := base64.RawURLEncoding.DecodeString(token)
	if derr == nil {
		offset, derr = strconv.Atoi(string(raw))
	}
	if derr != nil || offset < 0 {
		return 0, 0, status.Error(codes.InvalidArgument, "invalid page_token")
	}
	return limit, offset, nil
}

func nextToken(offset, returned, limit int) string {
	if returned <= limit {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset + limit)))
}

// maskPaths validates an update mask against the allowed field names.
func maskPaths(m *fieldmaskpb.FieldMask, allowed ...string) (map[string]bool, error) {
	if len(m.GetPaths()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "update_mask is required")
	}
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	out := map[string]bool{}
	for _, p := range m.GetPaths() {
		if !ok[p] {
			return nil, status.Errorf(codes.InvalidArgument, "update_mask: cannot update %q (allowed: %s)", p, strings.Join(allowed, ", "))
		}
		out[p] = true
	}
	return out, nil
}

// batchDelete answers a Batch Delete* RPC: del deletes every id for the user
// in one transaction; the answer echoes the ids in request order.
func batchDelete(ctx context.Context, ids []string, del func(u string) error) (*pb.BatchDeleteResponse, error) {
	u, err := uid(ctx)
	if err != nil {
		return nil, err
	}
	if err := store.CheckBatchSize("ids", len(ids)); err != nil {
		return nil, toStatus(err)
	}
	if err := del(u); err != nil {
		return nil, toStatus(err)
	}
	return &pb.BatchDeleteResponse{DeletedIds: ids}, nil
}

// batchItems checks a batch of messages is non-empty, within the cap and has
// no missing item, so the store only sees real ones.
func batchItems[T any](items []*T) error {
	if err := store.CheckBatchSize("items", len(items)); err != nil {
		return toStatus(err)
	}
	for i, it := range items {
		if it == nil {
			return status.Errorf(codes.InvalidArgument, "items[%d]: item is empty", i)
		}
	}
	return nil
}
