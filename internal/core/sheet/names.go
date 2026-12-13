package sheet

import (
	"sort"
	"strconv"
	"strings"
)

func visitCalls(n node, visit func(callNode)) {
	switch n := n.(type) {
	case unaryNode:
		visitCalls(n.operand, visit)
	case percentNode:
		visitCalls(n.operand, visit)
	case binaryNode:
		visitCalls(n.left, visit)
		visitCalls(n.right, visit)
	case callNode:
		visit(n)
		for _, arg := range n.args {
			visitCalls(arg, visit)
		}
	}
}

func (s *Sheet) UnknownFunction(ref Ref) (string, []string, bool) {
	if !s.Contains(ref) {
		return "", nil, false
	}
	formula := s.formulas[s.index(ref)]
	if formula == nil || formula.root == nil {
		return "", nil, false
	}
	unknown := ""
	visitCalls(formula.root, func(call callNode) {
		if _, ok := s.registry.lookup(call.name); !ok && unknown == "" {
			unknown = strings.ToUpper(call.name)
		}
	})
	if unknown == "" {
		return "", nil, false
	}
	return unknown, closeNames(unknown, s.registry.Names()), true
}

func (s *Sheet) ExplainCell(ref Ref) string {
	if !s.Contains(ref) {
		return ""
	}
	val := s.values[s.index(ref)]
	if !val.IsError() {
		return ""
	}
	if failure, ok := s.FormulaError(ref); ok {
		return failure.Error()
	}
	if val.ErrorCode() == ErrorName {
		if msg := s.unknownFunctionMessage(ref); msg != "" {
			return msg
		}
	}
	if val.ErrorCode() == ErrorValue {
		if msg := s.arityError(ref); msg != "" {
			return msg
		}
	}
	return ExplainError(val.ErrorCode())
}

func (s *Sheet) unknownFunctionMessage(ref Ref) string {
	name, suggestions, ok := s.UnknownFunction(ref)
	if !ok {
		return ""
	}
	if len(suggestions) > 0 {
		return "Unknown function " + name + " — did you mean " + strings.Join(suggestions, ", ") + "?"
	}
	return "Unknown function " + name
}

func (s *Sheet) arityError(ref Ref) string {
	formula := s.formulas[s.index(ref)]
	if formula == nil || formula.root == nil {
		return ""
	}
	message := ""
	visitCalls(formula.root, func(call callNode) {
		if message != "" {
			return
		}
		entry, ok := s.registry.lookup(call.name)
		if !ok {
			return
		}
		got := len(call.args)
		if got < entry.minArgs || (entry.maxArgs >= 0 && got > entry.maxArgs) {
			message = formatArityError(strings.ToUpper(call.name), entry.minArgs, entry.maxArgs, got)
		}
	})
	return message
}

func formatArityError(name string, minArgs, maxArgs, got int) string {
	gotText := strconv.Itoa(got)
	switch {
	case minArgs == 0 && maxArgs == 0:
		return name + " takes no arguments, got " + gotText
	case minArgs == maxArgs:
		return name + " needs " + strconv.Itoa(minArgs) + " " + argWord(minArgs) + ", got " + gotText
	case maxArgs < 0:
		return name + " needs at least " + strconv.Itoa(minArgs) + " " + argWord(minArgs) + ", got " + gotText
	}
	return name + " needs " + strconv.Itoa(minArgs) + " to " + strconv.Itoa(maxArgs) + " arguments, got " + gotText
}

func argWord(n int) string {
	if n == 1 {
		return "argument"
	}
	return "arguments"
}

func closeNames(name string, names []string) []string {
	type candidate struct {
		name     string
		distance int
	}
	squeezed := func(text string) string { return strings.ReplaceAll(text, ".", "") }
	limit := max(1, len(name)/3)
	var found []candidate
	for _, other := range names {
		distance := editDistance(squeezed(name), squeezed(other))
		if distance <= limit {
			found = append(found, candidate{other, distance})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].distance != found[j].distance {
			return found[i].distance < found[j].distance
		}
		return found[i].name < found[j].name
	})
	var out []string
	for _, c := range found[:min(3, len(found))] {
		out = append(out, c.name)
	}
	return out
}

func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current := make([]int, len(b)+1)
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}
		previous = current
	}
	return previous[len(b)]
}
