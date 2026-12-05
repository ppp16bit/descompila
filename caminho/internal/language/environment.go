package language

import "fmt"

// RuntimeVariable is storage owned by one execution. It is deliberately
// separate from Symbol, which belongs to static semantic analysis.
type RuntimeVariable struct {
	scope         int
	Name          string
	CanonicalName string
	Type          TypeName
	Collection    *runtimeCollection
	Initialized   bool
	Value         Value
	// ForIterator protects counters controlled by para from writes in student
	// code. Only the loop executor advances such a variable internally.
	ForIterator bool
}

// Environment stores variables for one scope and can resolve names through an
// enclosing environment. Each interpreter execution creates its own root.
type Environment struct {
	scope     int
	scopePath []int
	parent    *Environment
	variables map[string]*RuntimeVariable
}

func NewEnvironment(parent *Environment) *Environment {
	return &Environment{
		parent:    parent,
		variables: make(map[string]*RuntimeVariable),
	}
}

func (e *Environment) define(name, canonicalName string, typeName TypeName, value *Value) (*RuntimeVariable, error) {
	key := symbolKey(name, canonicalName)
	if _, exists := e.variables[key]; exists {
		return nil, fmt.Errorf("a variável %q já existe neste ambiente", name)
	}
	variable := &RuntimeVariable{
		scope:         e.scope,
		Name:          name,
		CanonicalName: canonicalName,
		Type:          typeName,
	}
	if value != nil {
		variable.Initialized = true
		variable.Value = *value
	}
	e.variables[key] = variable
	return variable, nil
}

func (e *Environment) resolve(name, canonicalName string) (*RuntimeVariable, bool) {
	key := symbolKey(name, canonicalName)
	for current := e; current != nil; current = current.parent {
		if variable, exists := current.variables[key]; exists {
			return variable, true
		}
	}
	return nil, false
}

func (e *Environment) assign(name, canonicalName string, value Value) (*RuntimeVariable, *Value, error) {
	variable, exists := e.resolve(name, canonicalName)
	if !exists {
		return nil, nil, fmt.Errorf("a variável %q não existe no ambiente", name)
	}
	var previous *Value
	if variable.Initialized {
		copy := variable.Value
		previous = &copy
	}
	variable.Value = value
	variable.Initialized = true
	return variable, previous, nil
}
