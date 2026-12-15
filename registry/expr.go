package registry

import (
	"context"
	"fmt"

	"github.com/xraph/dtl/ast"
	"github.com/xraph/dtl/compiler"
	"github.com/xraph/dtl/parser"
)

// CompiledExpr is a pre-parsed, pre-validated standalone DTL expression ready
// for fast repeated row evaluation without per-row parsing or synthetic
// function wrapper construction.
type CompiledExpr struct {
	source string
	expr   ast.ExprNode
	free   []string
	deps   []string
	reg    *Registry
}

// FreeIdentifiers returns the sorted unbound identifier names referenced by
// this expression (excluding local let/lambda/for variables, `global`, and
// called function names).
func (c *CompiledExpr) FreeIdentifiers() []string {
	out := make([]string, len(c.free))
	copy(out, c.free)
	return out
}

// Dependencies returns the sorted function dependencies referenced by this expression.
func (c *CompiledExpr) Dependencies() []string {
	out := make([]string, len(c.deps))
	copy(out, c.deps)
	return out
}

// Eval evaluates the compiled expression against vars without mutating vars.
func (c *CompiledExpr) Eval(ctx context.Context, vars map[string]any) (any, error) {
	evalVars := c.reg.injectGlobalVars(ctx, vars)
	return c.reg.executor.ExecuteExpr(ctx, c.expr, evalVars)
}

// CompileExpr parses and validates a standalone DTL expression once so callers
// (such as DQL pipe stages, computed columns, and sheets) can evaluate it over
// many rows without re-lexing or re-parsing on each row.
func (r *Registry) CompileExpr(source string) (*CompiledExpr, error) {
	expr, parseErrs := parser.ParseExpression(source)
	if len(parseErrs) > 0 {
		return nil, fmt.Errorf("parse error: %s", parseErrs[0].Error())
	}

	var resolver compiler.FunctionResolver = r
	if r.loader != nil {
		resolver = &registerResolver{registry: r, ctx: context.Background()}
	}
	comp := compiler.New(resolver)
	free, deps, errs := comp.CompileStandaloneExpr(expr)
	if len(errs) > 0 {
		return nil, fmt.Errorf("compile error: %s", errs[0].Error())
	}

	return &CompiledExpr{
		source: source,
		expr:   expr,
		free:   free,
		deps:   deps,
		reg:    r,
	}, nil
}

// FreeIdentifiers parses an expression and returns the sorted list of unbound
// variable/column names it references, excluding local bindings and called
// function names.
func (r *Registry) FreeIdentifiers(source string) ([]string, error) {
	expr, parseErrs := parser.ParseExpression(source)
	if len(parseErrs) > 0 {
		return nil, fmt.Errorf("parse error: %s", parseErrs[0].Error())
	}
	comp := compiler.New(nil)
	free, _, _ := comp.CompileStandaloneExpr(expr)
	return free, nil
}
