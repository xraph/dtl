package compiler

import (
	"testing"

	"github.com/xraph/dtl/ast"
)

func TestCompiler_DeepASTNestingCap(t *testing.T) {
	var expr ast.ExprNode = &ast.LiteralExpr{Value: int64(1), Type: "int"}
	for range 400 {
		expr = &ast.UnaryExpr{Op: "-", Operand: expr}
	}
	fn := &ast.FnAST{
		Name: "f",
		Body: []ast.StmtNode{&ast.ReturnStmt{Value: expr}},
	}
	res := New(nil).Compile(fn)
	if !res.HasErrors() {
		t.Fatal("expected compile error for excessive AST nesting depth, got none")
	}
}
