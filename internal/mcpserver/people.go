package mcpserver

import (
	"context"
	"fmt"
	"strings"

	pb "github.com/liliang-cn/noted/gen/noted/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/status"
)

type upsertPersonIn struct {
	Name    string            `json:"name" jsonschema:"who; matched to someone already saved ignoring case, else a new person"`
	Fields  map[string]string `json:"fields,omitempty" jsonschema:"what to remember, merged into what is there: e.g. relation (colleague/friend/家人), phone, birthday (YYYY-MM-DD or MM-DD), email, notes (preferences, recent news). Any key works; an empty value removes that field; keys not given keep their value"`
	NewName string            `json:"new_name,omitempty" jsonschema:"rename them; must not be someone else's name"`
}
type personRefIn struct {
	ID   string `json:"id,omitempty" jsonschema:"the person's id"`
	Name string `json:"name,omitempty" jsonschema:"or their name, ignoring case"`
}
type deletePersonIn struct {
	personRefIn
	IDs   []string `json:"ids,omitempty" jsonschema:"delete many by id in one call (at most 200)"`
	Names []string `json:"names,omitempty" jsonschema:"delete many by name in one call (at most 200)"`
}
type listPeopleIn struct {
	Query string `json:"query,omitempty" jsonschema:"words to look for in names, field names and values (e.g. colleague, a city); omit for everyone"`
	Limit int32  `json:"limit,omitempty" jsonschema:"max people (default 100)"`
}

type personOut struct {
	Kind       string            `json:"kind" jsonschema:"always person"`
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Fields     map[string]string `json:"fields" jsonschema:"relation, phone, birthday, notes, ..."`
	CreateTime string            `json:"createTime,omitempty"`
	UpdateTime string            `json:"updateTime,omitempty"`
}

func (t *tools) person(p *pb.Person) *personOut {
	if p == nil {
		return nil
	}
	f := p.Fields
	if f == nil {
		f = map[string]string{}
	}
	return &personOut{Kind: "person", ID: p.Id, Name: p.Name, Fields: f,
		CreateTime: t.ts(p.CreateTime), UpdateTime: t.ts(p.UpdateTime)}
}

func (in personRefIn) check() error {
	if strings.TrimSpace(in.ID) == "" && strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("give id or name")
	}
	return nil
}

// registerPeople adds the people in the person's life (人物/联系人).
func (t *tools) registerPeople(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "upsert_person", Description: "Remember someone in the person's life (人物/联系人): creates them, or merges into the one of that name. Save unprompted when the person mentions someone with a detail worth keeping (who they are to them, a birthday, a phone number, a preference, recent news). Fields merge; to add to notes, read get_person first and send the whole new text.", Annotations: editing},
		func(ctx context.Context, _ *mcp.CallToolRequest, in upsertPersonIn) (*mcp.CallToolResult, *personOut, error) {
			r, err := t.people.UpsertPerson(ctx, &pb.UpsertPersonRequest{Name: in.Name, Fields: in.Fields, NewName: in.NewName})
			if err != nil {
				return nil, nil, err
			}
			return reply(r, t.person(r))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "get_person", Description: "Read one person by id or name (ignoring case), with everything saved about them.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in personRefIn) (*mcp.CallToolResult, *personOut, error) {
			if err := in.check(); err != nil {
				return nil, nil, err
			}
			r, err := t.people.GetPerson(ctx, &pb.GetPersonRequest{Id: in.ID, Name: in.Name})
			if err != nil {
				return nil, nil, err
			}
			return reply(r, t.person(r))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "list_people", Description: "List the people saved, by name; with query, only those whose name or fields contain every word (who is a colleague, whose birthday is in March).", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listPeopleIn) (*mcp.CallToolResult, *listOut[*personOut], error) {
			r, err := t.people.ListPeople(ctx, &pb.ListPeopleRequest{Query: in.Query, PageSize: in.Limit})
			if err != nil {
				return nil, nil, err
			}
			return reply(r, &listOut[*personOut]{Items: items(r.People, t.person)})
		})
	mcp.AddTool(s, &mcp.Tool{Name: "delete_person", Description: "Permanently delete a person and everything saved about them, by id or name." +
		" Pass ids or names (an array, at most 200, not both and not with id or name) to delete many in one call; A batch is atomic: all or nothing in one transaction. If any is unknown (or listed twice) the call fails with an error naming it and nothing is deleted; on success the result lists every one.", Annotations: deleting},
		func(ctx context.Context, _ *mcp.CallToolRequest, in deletePersonIn) (*mcp.CallToolResult, *deletedOut, error) {
			del := func(ctx context.Context, id, name string) (*pb.Person, error) {
				p, err := t.people.GetPerson(ctx, &pb.GetPersonRequest{Id: id, Name: name})
				if err != nil {
					return nil, err
				}
				_, err = t.people.DeletePerson(ctx, &pb.DeletePersonRequest{Id: p.Id})
				return p, err
			}
			if in.IDs == nil && in.Names == nil {
				if err := in.personRefIn.check(); err != nil {
					return nil, nil, err
				}
				p, err := del(ctx, in.ID, in.Name)
				if err != nil {
					return nil, nil, err
				}
				return deleted("person", "person "+p.Name, p.Id)
			}
			if in.ID != "" || in.Name != "" || (in.IDs != nil && in.Names != nil) {
				return nil, nil, fmt.Errorf("give one of id, name, ids or names")
			}
			ids, field := in.IDs, "ids"
			if in.Names != nil {
				// Names are looked up first, so a name nobody has fails the batch before anything is deleted.
				field = "names"
				if err := checkBatchSize(field, len(in.Names)); err != nil {
					return nil, nil, err
				}
				ids = make([]string, len(in.Names))
				for i, n := range in.Names {
					p, err := t.people.GetPerson(ctx, &pb.GetPersonRequest{Name: n})
					if err != nil {
						return nil, nil, atomicErr(fmt.Errorf("names[%d] %q: %s", i, n, status.Convert(err).Message()))
					}
					ids[i] = p.Id
				}
			}
			if err := checkBatchSize(field, len(ids)); err != nil {
				return nil, nil, err
			}
			if _, err := t.people.BatchDeletePeople(ctx, &pb.BatchDeletePeopleRequest{Ids: ids}); err != nil {
				return nil, nil, atomicErr(err)
			}
			b := batchDone("", ids)
			return sayWith(&deletedOut{Kind: "person", Results: b.Results, Succeeded: b.Succeeded}, "%s", b.text("deleted people:"))
		})
}
