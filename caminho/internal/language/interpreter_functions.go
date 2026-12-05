package language

import "fmt"

func (i *interpreter) call(c *CallExpression) (_ Value, failure error) {
	if rank, axis := dimensionFunction(c.CanonicalName); rank != 0 {
		if len(c.Arguments) == 1 {
			if id, ok := c.Arguments[0].(*IdentifierExpression); ok {
				if v, ok := i.environment.resolve(id.Name, id.CanonicalName); ok && v.Collection != nil && len(v.Collection.dimensions) == rank {
					return numberValue(float64(v.Collection.dimensions[axis])), nil
				}
			}
		}
		return Value{}, runtimeError(c.Position, "Confira a coleção usada na consulta de dimensão.")
	}
	f := i.functions[c.CanonicalName]
	if f == nil || len(c.Arguments) != len(f.Parameters) {
		return Value{}, runtimeError(c.Position, fmt.Sprintf("Confira os argumentos da função %q.", c.Name))
	}
	// Evaluate in the caller before entering the callee, including f(f(x)).
	local := i.newEnvironment(nil)
	var args []ArgumentEventData
	if i.host.Emit != nil {
		args = make([]ArgumentEventData, len(c.Arguments))
	}
	for k, e := range c.Arguments {
		v, err := i.evaluate(e)
		if err != nil {
			return Value{}, err
		}
		p := f.Parameters[k]
		if v.Type != p.Type {
			return Value{}, runtimeError(e.NodePosition(), fmt.Sprintf("O parâmetro %q precisa de %s.", p.Name, p.Type))
		}
		if _, err := local.define(p.Name, p.CanonicalName, p.Type, &v); err != nil {
			return Value{}, runtimeError(c.Position, err.Error())
		}
		if args != nil {
			args[k] = ArgumentEventData{
				Name:          p.Name,
				CanonicalName: symbolKey(p.Name, p.CanonicalName),
				Value:         v,
			}
		}
	}
	if i.activeFunctions[f] {
		return Value{}, runtimeError(c.Position, "A função não pode chamar a si mesma, mesmo por outra função.")
	}
	if err := i.emit(Event{
		Category: EventFunctionCall,
		Position: c.Position,
		Function: &FunctionEventData{Name: f.Name, Arguments: args, Scope: local.scope},
	}); err != nil {
		return Value{}, err
	}
	outer, loops := i.environment, i.loops
	i.environment, i.loops = local, nil
	i.activeFunctions[f] = true
	defer func() {
		i.recordFailureScope(failure)
		i.environment, i.loops = outer, loops
		delete(i.activeFunctions, f)
	}()
	out := i.executeStatements(f.Body.Statements)
	if out.err != nil {
		return Value{}, out.err
	}
	if out.flow == statementFlowBreak {
		return Value{}, runtimeError(out.position, "Use 'pare' em um laço da própria função.")
	}
	pos := out.position
	if out.flow != statementFlowReturn {
		pos = f.Position
	}
	if f.Result != nil && (out.value == nil || out.value.Type != f.Result.Name) {
		return Value{}, runtimeError(pos, fmt.Sprintf("A função %q precisa devolver %s.", f.Name, f.Result.Name))
	}
	if err := i.emit(Event{
		Category: EventFunctionReturn,
		Position: pos,
		Function: &FunctionEventData{Name: f.Name, Result: valuePointer(out.value), Scope: local.scope},
	}); err != nil {
		return Value{}, err
	}
	if out.value == nil {
		return Value{}, nil
	}
	return *out.value, nil
}

func (i *interpreter) executeChoice(s *ChoiceStatement) statementOutcome {
	selector, err := i.evaluate(s.Selector)
	if err != nil {
		return outcomeFromError(err)
	}
	body, pos, branch := s.Otherwise, s.Position, "nenhum"
	if body != nil {
		pos, branch = s.OtherwisePosition, "outro"
	}
	for _, c := range s.Cases {
		if err := i.takeStep(c.Position); err != nil {
			return outcomeFromError(err)
		}
		v, valid := literalValue(c.Literal)
		if valid && v == selector {
			body, pos, branch = c.Body, c.Position, "caso"
			break
		}
	}
	if err := i.emit(Event{Category: EventChoice, Position: pos, Choice: &ChoiceEventData{Selector: selector, Branch: branch}}); err != nil {
		return outcomeFromError(err)
	}
	if body == nil {
		return statementOutcome{}
	}
	return i.executeBlock(body)
}
