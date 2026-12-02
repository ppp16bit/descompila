package language

import "fmt"

func dimensionFunction(name string) (rank, axis int) {
	switch name {
	case "tamanho":
		return 1, 0
	case "linhas":
		return 2, 0
	case "colunas":
		return 2, 1
	default:
		return 0, 0
	}
}

func (a *semanticAnalyzer) collectFunctions(statements []Statement) {
	a.functions = make(map[string]*FunctionStatement)
	a.calls = make(map[*FunctionStatement][]*CallExpression)
	for _, statement := range statements {
		f, ok := statement.(*FunctionStatement)
		if !ok || f.Name == "" {
			continue
		}
		if rank, _ := dimensionFunction(f.CanonicalName); rank != 0 {
			a.addDiagnostic(fmt.Sprintf("O nome %q já é usado para consultar dimensões.", f.Name), f.Position)
			continue
		}
		if first := a.functions[f.CanonicalName]; first != nil {
			a.addDiagnostic(fmt.Sprintf("A função %q já foi declarada na linha %d.", f.Name, first.Position.Line), f.Position)
			continue
		}
		a.functions[f.CanonicalName] = f
	}
}

func (a *semanticAnalyzer) analyzeFunction(f *FunctionStatement) {
	outer, depth := a.symbols, a.loopDepth
	a.function, a.symbols, a.loopDepth = f, newSymbolTable(), 0
	defer func() { a.function, a.symbols, a.loopDepth = nil, outer, depth }()
	state := newInitializationState()
	for _, p := range f.Parameters {
		s := &Symbol{Name: p.Name, CanonicalName: p.CanonicalName, Type: p.Type, Initialized: true}
		if !a.symbols.declare(s) {
			a.addDiagnostic(fmt.Sprintf("O parâmetro %q aparece mais de uma vez.", p.Name), p.Position)
			continue
		}
		state[s] = true
	}
	flow := a.analyzeBlockStatements(f.Body, state, true)
	if f.Result != nil && flow.continues {
		a.addDiagnostic(fmt.Sprintf("A função %q pode terminar sem devolver um valor. Use 'retorne' em cada caminho que chega ao fim.", f.Name), f.Position)
	}
}

func (a *semanticAnalyzer) analyzeReturn(s *ReturnStatement, state initializationState, reachable bool) flowResult {
	f := a.function
	switch {
	case f == nil:
		a.addDiagnostic("Use 'retorne' apenas dentro de uma função.", s.Position)
	case f.Result != nil && s.Value == nil:
		a.addDiagnostic(fmt.Sprintf("Use 'retorne' com um valor do tipo %s.", f.Result.Name), s.Position)
	case f.Result == nil && s.Value != nil:
		a.addDiagnostic("Para devolver um valor, declare o tipo da função com 'como'.", s.Position)
		a.analyzeExpression(s.Value, state, reachable)
	case f.Result != nil:
		a.analyzeExpectedType(s.Value, f.Result.Name, "O retorno de "+f.Name, state, reachable)
	}
	return flowResult{state: state}
}

func (a *semanticAnalyzer) analyzeCall(c *CallExpression, state initializationState, reachable, needsValue bool) (TypeName, bool) {
	if rank, _ := dimensionFunction(c.CanonicalName); rank > 0 {
		if len(c.Arguments) == 1 {
			if id, ok := c.Arguments[0].(*IdentifierExpression); ok {
				s, found := a.symbols.resolve(id.Name, id.CanonicalName)
				if !found {
					a.addUndeclaredVariable(id.Name, id.Position)
					return TypeNumber, false
				}
				if len(s.Dimensions) == rank && !s.Invalid && (!reachable || state.isInitialized(s)) {
					return TypeNumber, true
				}
			}
		}
		kind := "um vetor"
		if rank == 2 {
			kind = "uma matriz"
		}
		a.addDiagnostic(fmt.Sprintf("Use %s com o nome de %s entre parênteses.", c.Name, kind), c.Position)
		return TypeNumber, false
	}
	f := a.functions[c.CanonicalName]
	valid := true
	for k, e := range c.Arguments {
		got, ok := a.analyzeExpression(e, state, reachable)
		valid = valid && ok
		if f != nil && k < len(f.Parameters) && got != unknownType && got != f.Parameters[k].Type {
			p := f.Parameters[k]
			a.addDiagnostic(fmt.Sprintf("O parâmetro %q de %q precisa de %s, mas recebeu %s.", p.Name, c.Name, p.Type, got), e.NodePosition())
			valid = false
		}
	}
	if f == nil {
		a.addDiagnostic(fmt.Sprintf("A função %q não foi declarada.", c.Name), c.Position)
		return unknownType, false
	}
	if a.function != nil {
		a.calls[a.function] = append(a.calls[a.function], c)
	}
	if len(c.Arguments) != len(f.Parameters) {
		a.addDiagnostic(fmt.Sprintf("A função %q espera %d argumento(s), mas recebeu %d.", c.Name, len(f.Parameters), len(c.Arguments)), c.Position)
		valid = false
	}
	if f.Result == nil {
		if needsValue {
			a.addDiagnostic(fmt.Sprintf("A função %q realiza uma tarefa e não devolve um valor.", c.Name), c.Position)
			valid = false
		}
		return unknownType, valid
	}
	return f.Result.Name, valid
}

// A back edge in the call graph identifies both direct and indirect recursion.
func (a *semanticAnalyzer) checkCallCycles(statements []Statement) {
	active, done := map[*FunctionStatement]bool{}, map[*FunctionStatement]bool{}
	var visit func(*FunctionStatement)
	visit = func(f *FunctionStatement) {
		if done[f] {
			return
		}
		active[f] = true
		for _, call := range a.calls[f] {
			next := a.functions[call.CanonicalName]
			if active[next] {
				a.addDiagnostic(fmt.Sprintf("A chamada de %q voltaria a uma função que ainda está em execução. Organize as chamadas sem recursão.", call.Name), call.Position)
				continue
			}
			visit(next)
		}
		active[f], done[f] = false, true
	}
	for _, s := range statements {
		if f, ok := s.(*FunctionStatement); ok {
			visit(f)
		}
	}
}

func (a *semanticAnalyzer) analyzeChoice(s *ChoiceStatement, state initializationState, reachable bool) flowResult {
	kind, _ := a.analyzeExpression(s.Selector, state, reachable)
	selector, constant := literalValue(s.Selector)
	seen := map[Value]SourcePosition{}
	var exits, breaks []initializationState
	branch := func(body *Block, possible bool) {
		r := a.analyzeBlock(body, state, reachable && possible)
		if r.continues {
			exits = append(exits, r.state)
		}
		breaks = append(breaks, r.breakStates...)
	}
	for _, c := range s.Cases {
		possible := true
		if c.Literal != nil {
			v, ok := literalValue(c.Literal)
			if !ok {
				a.addDiagnostic("Use um valor literal no caso, sem cálculos ou variáveis no texto.", c.Literal.NodePosition())
			} else {
				possible = !constant || v == selector
				if kind != unknownType && kind != v.Type {
					a.addDiagnostic(fmt.Sprintf("O caso deve ter o tipo %s do valor escolhido.", kind), c.Literal.NodePosition())
				}
				if first, duplicate := seen[v]; duplicate {
					a.addDiagnostic(fmt.Sprintf("O caso %s já foi declarado na linha %d, coluna %d.", displayLiteral(v), first.Line, first.Column), c.Position)
				} else {
					seen[v] = c.Position
				}
			}
		}
		branch(c.Body, possible)
	}
	_, matched := seen[selector]
	_, yes := seen[logicalValue(true)]
	_, no := seen[logicalValue(false)]
	canMiss := !(constant && matched) && !(kind == TypeLogical && yes && no)
	if s.Otherwise != nil {
		branch(s.Otherwise, canMiss)
	} else if reachable && canMiss {
		exits = append(exits, state)
	}
	if len(exits) == 0 {
		return flowResult{state: state, breakStates: breaks}
	}
	return flowResult{state: mergeInitializationStates(exits), continues: true, breakStates: breaks}
}
