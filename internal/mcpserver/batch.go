package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/status"
)

// maxBatch caps how many items one batch call may carry; the server enforces
// the same cap (store.MaxBatch).
//
// A batch is atomic: the tools call the Batch* RPCs, which check and write all
// the items in one transaction. Any bad item or unknown id fails the call with
// an error that names it, and nothing is written.
const maxBatch = 200

// batchResult is the outcome of one item of a batch.
type batchResult struct {
	Index int    `json:"index" jsonschema:"position of the item in the request, from 0"`
	ID    string `json:"id,omitempty" jsonschema:"the created item's id, or for a delete the id deleted"`
	Link  string `json:"link,omitempty"`
	OK    bool   `json:"ok" jsonschema:"always true: a batch is atomic, so it either succeeds whole or fails as a tool error"`
}

// batchOut answers a batch call that went through. A batch that did not is a
// tool error and changed nothing.
type batchOut struct {
	Results   []*batchResult `json:"results" jsonschema:"one per item, in request order"`
	Succeeded int            `json:"succeeded" jsonschema:"how many items, all of them"`
	Failed    int            `json:"failed" jsonschema:"always 0: a batch with a bad item is a tool error and changes nothing"`
}

func (b *batchOut) text(verb string) string {
	raw, _ := json.MarshalIndent(b, "", " ")
	return fmt.Sprintf("%s %d of %d\n%s", verb, b.Succeeded, len(b.Results), raw)
}

// Descriptions appended to the tools that take a batch.
const batchDeleteDesc = " Pass ids (an array, at most 200, no repeats) instead of id to delete many in one call; exactly one of id and ids is required. " +
	"A batch is atomic: all or nothing in one transaction. If any id is unknown (or listed twice) the call fails with an error naming it and nothing is deleted; on success the result lists every id."

func batchCreateDesc(what string) string {
	return " Pass items (an array of up to 200 objects with the fields above) to create many " + what + " in one call; fields given at the top level are shared and apply to every item unless the item sets its own (a top-level title is not shared: each item needs its own). " +
		"A batch is atomic: all or nothing in one transaction. If any item is invalid the call fails with an error naming it (items[2]: ...) and nothing is created; on success the result has one entry per item, in order, with the new id."
}

func checkBatchSize(field string, n int) error {
	if n == 0 {
		return fmt.Errorf("%s is empty", field)
	}
	if n > maxBatch {
		return fmt.Errorf("a batch holds at most %d items, got %d in %s; split it into several calls", maxBatch, n, field)
	}
	return nil
}

// atomicErr is the error of a batch call that failed: it names the item, and
// nothing was changed.
func atomicErr(err error) error {
	msg := err.Error()
	if s, ok := status.FromError(err); ok {
		msg = s.Message()
	}
	return fmt.Errorf("%s (the batch is atomic: nothing was changed)", msg)
}

func batchDone(kind string, ids []string) *batchOut {
	out := &batchOut{Results: make([]*batchResult, len(ids)), Succeeded: len(ids)}
	for i, id := range ids {
		out.Results[i] = &batchResult{Index: i, ID: id, OK: true}
		if kind != "" {
			out.Results[i].Link = link(kind, id)
		}
	}
	return out
}

// ---- delete ----

// deleteIn is the input of a delete_* tool: one id, or many in ids.
type deleteIn struct {
	ID  string   `json:"id,omitempty" jsonschema:"the one to delete; give id or ids, not both"`
	IDs []string `json:"ids,omitempty" jsonschema:"delete many in one call, atomically (at most 200, no repeats)"`
}

// targets returns the ids to delete and whether it is a batch.
func (in deleteIn) targets() ([]string, bool, error) {
	single := strings.TrimSpace(in.ID) != ""
	if single && in.IDs != nil {
		return nil, false, fmt.Errorf("give either id or ids, not both")
	}
	if in.IDs == nil {
		if !single {
			return nil, false, fmt.Errorf("give id or ids")
		}
		return []string{in.ID}, false, nil
	}
	if err := checkBatchSize("ids", len(in.IDs)); err != nil {
		return nil, false, err
	}
	return in.IDs, true, nil
}

// deleteMany answers a delete_* tool for either form. del deletes one id and
// many deletes all of ids atomically (a Batch Delete* RPC); kind and what are
// as for deleted.
func deleteMany(ctx context.Context, in deleteIn, kind, what string, del func(ctx context.Context, id string) error, many func(ctx context.Context, ids []string) error) (*mcp.CallToolResult, *deletedOut, error) {
	ids, batch, err := in.targets()
	if err != nil {
		return nil, nil, err
	}
	if !batch {
		if err := del(ctx, ids[0]); err != nil {
			return nil, nil, err
		}
		return deleted(kind, what, ids[0])
	}
	if err := many(ctx, ids); err != nil {
		return nil, nil, atomicErr(err)
	}
	b := batchDone("", ids)
	return sayWith(&deletedOut{Kind: kind, Results: b.Results, Succeeded: b.Succeeded}, "%s", b.text("deleted "+what+"s:"))
}

// ---- create ----

// inherit fills each zero field of item from shared. Both are the same struct
// type; fields the item sets are kept. (A bool the item leaves false takes the
// shared value, so it cannot be switched off per item.)
func inherit[T any](item, shared *T) {
	iv, sv := reflect.ValueOf(item).Elem(), reflect.ValueOf(shared).Elem()
	for i := 0; i < iv.NumField(); i++ {
		if f := iv.Field(i); f.CanSet() && f.IsZero() {
			f.Set(sv.Field(i))
		}
	}
}

// batchOutSchema is the output schema of a create tool that returns either the
// created item (T) or, for a batch, a batchOut.
func batchOutSchema[T any]() *jsonschema.Schema {
	single, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err)
	}
	many, err := jsonschema.For[batchOut](nil)
	if err != nil {
		panic(err)
	}
	return &jsonschema.Schema{Type: "object", OneOf: []*jsonschema.Schema{single, many}}
}

// createMany builds every item (merged with the shared fields) and sends them
// in one atomic call. build turns an item into its message, or says what is
// wrong with it; send is a Batch Create* RPC and returns the new ids in order.
func createMany[In, P any](ctx context.Context, kind string, shared *In, items []In, build func(*In) (*P, error), send func(ctx context.Context, ps []*P) ([]string, error)) (*batchOut, error) {
	if err := checkBatchSize("items", len(items)); err != nil {
		return nil, err
	}
	ps := make([]*P, len(items))
	for i := range items {
		it := items[i]
		inherit(&it, shared)
		p, err := build(&it)
		if err != nil {
			return nil, fmt.Errorf("items[%d]: %w (the batch is atomic: nothing was changed)", i, err)
		}
		ps[i] = p
	}
	ids, err := send(ctx, ps)
	if err != nil {
		return nil, atomicErr(err)
	}
	return batchDone(kind, ids), nil
}

var errNoTitle = fmt.Errorf("title is required")
var errSharedTitle = fmt.Errorf("with items, give each its own title: a top-level title is not shared")
