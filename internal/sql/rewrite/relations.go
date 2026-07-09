package rewrite

import (
	"strings"

	"github.com/sqlc-dev/sqlc/internal/source"
	"github.com/sqlc-dev/sqlc/internal/sql/ast"
	"github.com/sqlc-dev/sqlc/internal/sql/astutils"
)

// Relation is an instance of `sqlc.relation(query, local_key, foreign_key)`
type Relation struct {
	Name       string
	LocalKey   string
	ForeignKey string
	Node       *ast.A_Const
}

// RelationSet is a set of Relation instances
type RelationSet []*Relation

// Find a matching relation by node
func (rs RelationSet) Find(node *ast.A_Const) (*Relation, bool) {
	for _, r := range rs {
		if r.Node == node {
			return r, true
		}
	}
	return nil, false
}

func relationFromFuncCall(call *ast.FuncCall) (string, string, string, bool) {
	if call.Args == nil || len(call.Args.Items) < 3 {
		return "", "", "", false
	}
	queryName, _ := flatten(call.Args.Items[0])
	localKey, _ := flatten(call.Args.Items[1])
	foreignKey, _ := flatten(call.Args.Items[2])
	return queryName, localKey, foreignKey, true
}

func matchFuncCallLength(s string) int {
	count := 0
	foundStart := false
	for i, char := range s {
		if char == '(' {
			count++
			foundStart = true
		} else if char == ')' {
			count--
			if foundStart && count == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

// Relations rewrites `sqlc.relation(query, local_key, foreign_key)` to a `ast.A_Const` of value `NULL`.
// The compiler can make use of the returned `RelationSet` and edits.
func Relations(raw *ast.RawStmt) (*ast.RawStmt, RelationSet, []source.Edit) {
	var relations []*Relation
	var edits []source.Edit

	node := astutils.Apply(raw, func(cr *astutils.Cursor) bool {
		node := cr.Node()

		switch {
		case isRelation(node):
			fun := node.(*ast.FuncCall)

			queryName, localKey, foreignKey, ok := relationFromFuncCall(fun)
			if !ok {
				return false
			}

			node := &ast.A_Const{
				Val: &ast.Null{},
			}

			relations = append(relations, &Relation{
				Name:       queryName,
				LocalKey:   localKey,
				ForeignKey: foreignKey,
				Node:       node,
			})

			edits = append(edits, source.Edit{
				Location: fun.Location - raw.StmtLocation,
				OldFunc:  matchFuncCallLength,
				New:      "NULL",
			})

			cr.Replace(node)
			return false
		default:
			return true
		}
	}, nil)

	return node.(*ast.RawStmt), relations, edits
}

func isRelation(node ast.Node) bool {
	call, ok := node.(*ast.FuncCall)
	if !ok {
		return false
	}

	if call.Func == nil {
		return false
	}

	isValid := call.Func.Schema == "sqlc" && call.Func.Name == "relation"
	return isValid
}
