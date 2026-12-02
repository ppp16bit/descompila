package language

// SourcePosition identifies a one-based location in the source code.
type SourcePosition struct {
	Line   int
	Column int
}

// Node is implemented by every element that has a source position in the AST.
type Node interface {
	NodePosition() SourcePosition
}

// Statement represents a command in a Caminho program.
type Statement interface {
	Node
	statementNode()
}

// Expression represents a value-producing syntax node. Expressions remain
// syntax only; their types and values are resolved by later stages.
type Expression interface {
	Node
	expressionNode()
}

// Program is the root of the abstract syntax tree. Valid means only that the
// parser produced no syntax diagnostics. It does not account for lexical or
// semantic errors; execution must consider diagnostics from every stage.
// When Valid is false, Statements may contain a partial tree retained only for
// recovery and editor feedback, and Analyze refuses the program. Setting Valid
// on a manually built Program asserts that its fields satisfy the same
// structural invariants as an AST produced successfully by the parser.
type Program struct {
	Statements []Statement
	Position   SourcePosition
	Valid      bool
}

func (p *Program) NodePosition() SourcePosition { return p.Position }

// Block holds the command list delimited by INDENT and DEDENT. It is non-empty
// in syntactically valid programs, but may be empty in a partial recovery AST.
type Block struct {
	Statements []Statement
	Position   SourcePosition
}

func (b *Block) NodePosition() SourcePosition { return b.Position }

// TypeName identifies one of the optional type names accepted in a variable
// declaration. It does not perform type inference or semantic validation.
type TypeName string

const (
	TypeNumber  TypeName = "numero"
	TypeText    TypeName = "texto"
	TypeLogical TypeName = "logico"
)

// TypeAnnotation stores an explicitly written type and its position.
type TypeAnnotation struct {
	Name     TypeName
	Position SourcePosition
}

func (a *TypeAnnotation) NodePosition() SourcePosition { return a.Position }

// VariableDeclaration represents a var command. Type and Initializer are nil
// when the corresponding optional parts were omitted. Name keeps the spelling
// from the source; CanonicalName is the lexer-provided identity used later for
// name resolution.
type VariableDeclaration struct {
	Name          string
	CanonicalName string
	Type          *TypeAnnotation
	Dimensions    []Expression
	Elements      *CollectionInitializer
	Initializer   Expression
	Position      SourcePosition
}

func (*VariableDeclaration) statementNode() {}

func (d *VariableDeclaration) NodePosition() SourcePosition { return d.Position }

// Assignment stores the target name and the expression assigned to it.
type Assignment struct {
	Indices       []Expression
	Name          string
	CanonicalName string
	Value         Expression
	Position      SourcePosition
}

func (*Assignment) statementNode() {}

func (a *Assignment) NodePosition() SourcePosition { return a.Position }

// ReadStatement reads into a variable or an indexed position. Input and type
// conversion belong to the interpreter.
type ReadStatement struct {
	Indices       []Expression
	Name          string
	CanonicalName string
	NamePosition  SourcePosition
	Position      SourcePosition
}

func (*ReadStatement) statementNode() {}

func (s *ReadStatement) NodePosition() SourcePosition { return s.Position }

// ShowStatement represents the escreva command. String interpolation, when
// present, is represented by the parts of its StringLiteral expression.
type ShowStatement struct {
	Additional []Expression
	Expression Expression
	Position   SourcePosition
}

func (*ShowStatement) statementNode() {}

func (s *ShowStatement) NodePosition() SourcePosition { return s.Position }

// IfStatement represents se, zero or more senao se clauses, and an optional
// final senao block. ElsePosition is the position of the final senao keyword;
// it remains zero when Else is absent.
type IfStatement struct {
	Condition    Expression
	Then         *Block
	ElseIfs      []*ElseIfClause
	Else         *Block
	ElsePosition SourcePosition
	Position     SourcePosition
}

func (*IfStatement) statementNode() {}

func (s *IfStatement) NodePosition() SourcePosition { return s.Position }

// ElseIfClause preserves one senao se condition and block without pretending
// that the clause is an independent command.
type ElseIfClause struct {
	Condition Expression
	Body      *Block
	Position  SourcePosition
}

func (c *ElseIfClause) NodePosition() SourcePosition { return c.Position }

// ForStatement represents an inclusive interval syntactically. Whether it is
// increasing or decreasing is determined only during execution.
type ForStatement struct {
	Iterator          string
	IteratorCanonical string
	Start             Expression
	End               Expression
	Body              *Block
	Position          SourcePosition
}

func (*ForStatement) statementNode() {}

func (s *ForStatement) NodePosition() SourcePosition { return s.Position }

// WhileStatement checks Condition before executing Body.
type WhileStatement struct {
	Condition Expression
	Body      *Block
	Position  SourcePosition
}

func (*WhileStatement) statementNode() {}

func (s *WhileStatement) NodePosition() SourcePosition { return s.Position }

// RepeatStatement executes Body before its final enquanto condition is
// checked. The parser does not evaluate that condition.
type RepeatStatement struct {
	Body      *Block
	Condition Expression
	Position  SourcePosition
}

func (*RepeatStatement) statementNode() {}

func (s *RepeatStatement) NodePosition() SourcePosition { return s.Position }

// BreakStatement represents pare. Loop-context validation is semantic.
type BreakStatement struct {
	Position SourcePosition
}

func (*BreakStatement) statementNode() {}

func (s *BreakStatement) NodePosition() SourcePosition { return s.Position }

// NumberLiteral deliberately retains only the source lexeme. Numeric
// conversion belongs to a later stage so parsing cannot lose precision.
type NumberLiteral struct {
	Raw      string
	Position SourcePosition
}

func (*NumberLiteral) expressionNode() {}

func (l *NumberLiteral) NodePosition() SourcePosition { return l.Position }

// StringLiteral stores both the content and the original quoted spelling.
// Parts separates literal text from interpolated identifiers and expressions,
// while Value and Raw preserve the complete original content for diagnostics
// and future source-oriented tools.
type StringLiteral struct {
	Value    string
	Raw      string
	Parts    []StringPart
	Position SourcePosition
}

func (*StringLiteral) expressionNode() {}

func (l *StringLiteral) NodePosition() SourcePosition { return l.Position }

// StringPart is one structured component of a StringLiteral.
type StringPart interface {
	Node
	stringPartNode()
}

// StringTextPart is text copied literally into the resulting string.
type StringTextPart struct {
	Value    string
	Position SourcePosition
}

func (*StringTextPart) stringPartNode() {}

func (p *StringTextPart) NodePosition() SourcePosition { return p.Position }

// StringIdentifierPart represents the short interpolation form $nome. Raw
// includes the dollar sign, Name preserves source spelling, and CanonicalName
// is the NFC identity used by semantic name resolution.
type StringIdentifierPart struct {
	Raw           string
	Name          string
	CanonicalName string
	Position      SourcePosition
}

func (*StringIdentifierPart) stringPartNode() {}

func (p *StringIdentifierPart) NodePosition() SourcePosition { return p.Position }

// StringExpressionPart represents ${expressao}. Raw preserves the complete
// interpolation, including delimiters. Expression uses the regular expression
// AST and may be nil after a syntax diagnostic or invalid UTF-8 reported by the
// outer lexer. In the latter case, Program.Valid alone does not establish that
// the tree is ready for semantic analysis: the integrated pipeline must also
// check lexical diagnostics before calling Analyze.
type StringExpressionPart struct {
	Raw        string
	Expression Expression
	Position   SourcePosition
}

func (*StringExpressionPart) stringPartNode() {}

func (p *StringExpressionPart) NodePosition() SourcePosition { return p.Position }

// BooleanLiteral represents verdadeiro or falso.
type BooleanLiteral struct {
	Value    bool
	Position SourcePosition
}

func (*BooleanLiteral) expressionNode() {}

func (l *BooleanLiteral) NodePosition() SourcePosition { return l.Position }

// IdentifierExpression refers to a name without resolving it to a declaration.
type IdentifierExpression struct {
	Name          string
	CanonicalName string
	Position      SourcePosition
}

func (*IdentifierExpression) expressionNode() {}

func (e *IdentifierExpression) NodePosition() SourcePosition { return e.Position }

// UnaryExpression stores a prefix operator and its operand.
type UnaryExpression struct {
	Operator Token
	Operand  Expression
	Position SourcePosition
}

func (*UnaryExpression) expressionNode() {}

func (e *UnaryExpression) NodePosition() SourcePosition { return e.Position }

// BinaryExpression stores an operation. Left associativity is represented by
// nesting the previous expression in Left while parsing repeated operators.
type BinaryExpression struct {
	Left     Expression
	Operator Token
	Right    Expression
	Position SourcePosition
}

func (*BinaryExpression) expressionNode() {}

func (e *BinaryExpression) NodePosition() SourcePosition { return e.Position }

// GroupingExpression preserves explicit parentheses in the source AST.
type GroupingExpression struct {
	Expression Expression
	Position   SourcePosition
}

func (*GroupingExpression) expressionNode() {}

func (e *GroupingExpression) NodePosition() SourcePosition { return e.Position }
