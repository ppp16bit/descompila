package language

// Rows contains one list for a vector and one list per row for a matrix.
type CollectionInitializer struct {
	Matrix   bool
	Rows     [][]Expression
	Position SourcePosition
}

type IndexedExpression struct {
	IdentifierExpression
	Indices []Expression
}

type CallExpression struct {
	IdentifierExpression
	Arguments []Expression
}

type CallStatement struct{ Call *CallExpression }

func (*CallStatement) statementNode()                 {}
func (s *CallStatement) NodePosition() SourcePosition { return s.Call.Position }

type Parameter struct {
	IdentifierExpression
	Type TypeName
}

type FunctionStatement struct {
	Name          string
	CanonicalName string
	Parameters    []Parameter
	Result        *TypeAnnotation
	Body          *Block
	Position      SourcePosition
}

func (*FunctionStatement) statementNode()                 {}
func (s *FunctionStatement) NodePosition() SourcePosition { return s.Position }

type ReturnStatement struct {
	Value    Expression
	Position SourcePosition
}

func (*ReturnStatement) statementNode()                 {}
func (s *ReturnStatement) NodePosition() SourcePosition { return s.Position }

type ChoiceCase struct {
	Literal  Expression
	Body     *Block
	Position SourcePosition
}

type ChoiceStatement struct {
	Selector          Expression
	Cases             []ChoiceCase
	Otherwise         *Block
	OtherwisePosition SourcePosition
	Position          SourcePosition
}

func (*ChoiceStatement) statementNode()                 {}
func (s *ChoiceStatement) NodePosition() SourcePosition { return s.Position }
