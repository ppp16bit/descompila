package language

// Symbol records the semantic information known about one declaration. Type is
// empty while the variable has no declared or inferred type. Initialized is
// the declaration's initial state; path-specific changes live separately in
// initializationState and are keyed by this symbol's identity.
type Symbol struct {
	Name          string
	CanonicalName string
	Type          TypeName
	Initialized   bool
	Dimensions    []int64 // Zero denotes a dimension that is only known during execution.
	// ForIterator marks a local counter whose value is controlled by para.
	// Student code may read it, but assignment and leia cannot write to it.
	ForIterator bool
	// Invalid keeps a declaration compromised by a missing or invalid initializer
	// distinct from a valid but not-yet-initialized symbol. Type may still be
	// known from an annotation or from the initializer's fixed result type. Later
	// assignments and reads cannot repair the declaration.
	Invalid bool
}

type symbolScope struct {
	parent  *symbolScope
	symbols map[string]*Symbol
}

type symbolTable struct {
	current *symbolScope
}

func newSymbolTable() *symbolTable {
	return &symbolTable{current: newSymbolScope(nil)}
}

func newSymbolScope(parent *symbolScope) *symbolScope {
	return &symbolScope{
		parent:  parent,
		symbols: make(map[string]*Symbol),
	}
}

func (t *symbolTable) beginScope() {
	t.current = newSymbolScope(t.current)
}

func (t *symbolTable) endScope() []*Symbol {
	if t.current == nil || t.current.parent == nil {
		return nil
	}

	symbols := make([]*Symbol, 0, len(t.current.symbols))
	for _, symbol := range t.current.symbols {
		symbols = append(symbols, symbol)
	}
	t.current = t.current.parent
	return symbols
}

// declare adds a symbol only when its canonical identity is not visible in the
// current scope or any ancestor scope.
func (t *symbolTable) declare(symbol *Symbol) bool {
	key := symbolKey(symbol.Name, symbol.CanonicalName)
	for scope := t.current; scope != nil; scope = scope.parent {
		if _, exists := scope.symbols[key]; exists {
			return false
		}
	}
	t.current.symbols[key] = symbol
	return true
}

// declareForRecovery installs a temporary symbol in the current scope even
// when an outer symbol has the same name. It is used only after a diagnostic,
// so analysis can continue without reading from or mutating that outer symbol.
func (t *symbolTable) declareForRecovery(symbol *Symbol) {
	t.current.symbols[symbolKey(symbol.Name, symbol.CanonicalName)] = symbol
}

func (t *symbolTable) resolve(name, canonicalName string) (*Symbol, bool) {
	key := symbolKey(name, canonicalName)
	for scope := t.current; scope != nil; scope = scope.parent {
		if symbol, exists := scope.symbols[key]; exists {
			return symbol, true
		}
	}
	return nil, false
}

// Valid lexer-produced identifiers always have CanonicalName. Falling back to
// Name keeps analysis of hand-built or partial ASTs deterministic without
// normalizing a name again in the semantic stage.
func symbolKey(name, canonicalName string) string {
	if canonicalName != "" {
		return canonicalName
	}
	return name
}
