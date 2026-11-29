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

// maxBatch caps how many items one batch call may carry.
//
// A batch is not atomic. The MCP server is a plain gRPC client of noted, the
// gRPC API has one RPC per item and each of those is its own transaction, so a
// batch is a loop over them that reports every item on its own: a bad item
// fails alone and the rest still go through. All-or-nothing would need a batch
// RPC (and so a protobuf change) in the service layer.
const maxBatch = 200

// batchResult is the outcome of one item of a batch.
type batchResult struct {
	Index int    `json:"index" jsonschema:"position of the item in the request, from 0"`
	ID    string `json:"id,omitempty" jsonschema:"the created item's id, or for a delete the id asked for"`
	Link  string `json:"link,omitempty"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty" jsonschema:"why this item failed; the others are unaffected"`
}

// batchOut answers a batch call. A batch is not atomic: items that succeeded
// stay done even when others failed.
type batchOut struct {
	Results   []*batchResult `json:"results" jsonschema:"one per item, in request order"`
	Succeeded int            `json:"succeeded"`
	Failed    int            `json:"failed"`
}

func (b *batchOut) text(verb string) string {
	raw, _ := json.MarshalIndent(b, "", " ")
	return fmt.Sprintf("%s %d of %d (%d failed)\n%s", verb, b.Succeeded, len(b.Results), b.Failed, raw)
}

// Descriptions appended to the tools that take a batch.
const batchDeleteDesc = " Pass ids (an array, at most 200) instead of id to delete many in one call; exactly one of id and ids is required. " +
	"A batch is not atomic: the result lists every id with ok true or an error (an unknown id is reported as an error, not skipped), and the ones that succeeded stay deleted."

func batchCreateDesc(what string) string {
	return " Pass items (an array of up to 200 objects with the fields above) to create many " + what + " in one call; fields given at the top level are shared and apply to every item unless the item sets its own (a top-level title is not shared: each item needs its own). " +
		"A batch is not atomic: the result has one entry per item, in order, with the new id or an error, and the items that succeeded stay created."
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

// errText is an error as one short line for a batch result.
func errText(err error) string {
	if s, ok := status.FromError(err); ok {
		return fmt.Sprintf("%s: %s", s.Code(), s.Message())
	}
	return err.Error()
}

// runBatch runs one(i) for i in [0, n), in order, and collects the outcomes.
// one returns the id and link of what it made or deleted. When ctx is done the
// rest are marked failed.
func runBatch(ctx context.Context, n int, one func(i int) (id, link string, err error)) *batchOut {
	out := &batchOut{Results: make([]*batchResult, 0, n)}
	for i := 0; i < n; i++ {
		r := &batchResult{Index: i}
		if err := ctx.Err(); err != nil {
			r.Error = errText(err)
		} else if id, link, err := one(i); err != nil {
			r.ID, r.Error = id, errText(err)
		} else {
			r.ID, r.Link, r.OK = id, link, true
		}
		if r.OK {
			out.Succeeded++
		} else {
			out.Failed++
		}
		out.Results = append(out.Results, r)
	}
	return out
}

// ---- delete ----

// deleteIn is the input of a delete_* tool: one id, or many in ids.
type deleteIn struct {
	ID  string   `json:"id,omitempty" jsonschema:"the one to delete; give id or ids, not both"`
	IDs []string `json:"ids,omitempty" jsonschema:"delete many in one call (at most 200); the result lists each id with ok or an error"`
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

// deleteMany answers a delete_* tool for either form. del deletes one id;
// kind and what are as for deleted.
func deleteMany(ctx context.Context, in deleteIn, kind, what string, del func(ctx context.Context, id string) error) (*mcp.CallToolResult, *deletedOut, error) {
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
	seen := map[string]bool{}
	b := runBatch(ctx, len(ids), func(i int) (string, string, error) {
		id := strings.TrimSpace(ids[i])
		if id == "" {
			return "", "", fmt.Errorf("empty id")
		}
		if seen[id] {
			return id, "", fmt.Errorf("listed twice in this batch")
		}
		seen[id] = true
		return id, "", del(ctx, id)
	})
	return sayWith(&deletedOut{Kind: kind, Results: b.Results, Succeeded: b.Succeeded, Failed: b.Failed}, "%s", b.text("deleted "+what+"s:"))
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

// createMany makes every item, each merged with the shared fields, one after
// the other. one makes an item and returns its id and link.
func createMany[In any](ctx context.Context, shared *In, items []In, one func(ctx context.Context, in *In) (id, link string, err error)) (*batchOut, error) {
	if err := checkBatchSize("items", len(items)); err != nil {
		return nil, err
	}
	return runBatch(ctx, len(items), func(i int) (string, string, error) {
		it := items[i]
		inherit(&it, shared)
		return one(ctx, &it)
	}), nil
}

var errNoTitle = fmt.Errorf("title is required")
var errSharedTitle = fmt.Errorf("with items, give each its own title: a top-level title is not shared")
