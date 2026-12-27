package hfir

import "github.com/howlcipher/howlframe/internal/bytecode"

// Bound materialization even for a compact DAG that expands exponentially.
// The adapter retains its stricter graph/expansion limits.
const maxLoweredInstructions = 1 << 20

// The legacy slice-cache API materializes overlapping subtrees separately.
// Its own aggregate budget preserves the admitted deep-chain corpus without
// allowing an unbounded amount of flattened cache output.
const maxLegacyCacheInstructions = 4 << 20

// instructionFragment owns local emissions or references two ordered fragments.
// Published fragments are immutable; every occurrence is expanded in order.
type instructionFragment struct {
	size        int
	local       []bytecode.BCInstruction
	left, right *instructionFragment
	needsOrigin bool
}

func localFragment(insts []bytecode.BCInstruction) *instructionFragment {
	if len(insts) == 0 {
		return nil
	}
	return &instructionFragment{size: len(insts), local: insts}
}

func originFragment(insts []bytecode.BCInstruction, id NodeID) *instructionFragment {
	for i := range insts {
		bytecode.SetSemanticOrigin(&insts[i], string(id))
	}
	return localFragment(insts)
}

func (f *instructionFragment) length() int {
	if f == nil {
		return 0
	}
	return f.size
}

func joinFragments(left, right *instructionFragment) *instructionFragment {
	if left.length() == 0 {
		return right
	}
	if right.length() == 0 {
		return left
	}
	if left.size > maxLoweredInstructions || right.size > maxLoweredInstructions-left.size {
		return &instructionFragment{size: maxLoweredInstructions + 1}
	}
	return &instructionFragment{size: left.size + right.size, left: left, right: right, needsOrigin: left.needsOrigin || right.needsOrigin}
}

func (f *instructionFragment) flatten() []bytecode.BCInstruction {
	if f.length() == 0 {
		return nil
	}
	out := make([]bytecode.BCInstruction, 0, f.size)
	var walk func(*instructionFragment)
	walk = func(part *instructionFragment) {
		if part.local != nil {
			out = append(out, part.local...)
			return
		}
		walk(part.left)
		walk(part.right)
	}
	walk(f)
	return out
}

// Legacy callers may supply instructions without semantic origins. Preserve
// the old rule that the first enclosing lowered node marks such emissions.
func importFragment(insts []bytecode.BCInstruction) *instructionFragment {
	if len(insts) > maxLoweredInstructions {
		return &instructionFragment{size: maxLoweredInstructions + 1}
	}
	f := &instructionFragment{size: len(insts), local: append([]bytecode.BCInstruction(nil), insts...)}
	for _, inst := range insts {
		if inst.OpString != "" && !bytecode.HasSemanticOrigin(inst) {
			f.needsOrigin = true
			break
		}
	}
	return f
}

func (f *instructionFragment) fillOrigins(id NodeID, remaining *int) (*instructionFragment, bool) {
	if f == nil || !f.needsOrigin {
		return f, true
	}
	// Repeated references under this node use the same origin. Clone each
	// unique fragment once and bound copies across the entire legacy lowering.
	memo := make(map[*instructionFragment]*instructionFragment)
	var fill func(*instructionFragment) (*instructionFragment, bool)
	fill = func(part *instructionFragment) (*instructionFragment, bool) {
		if part == nil || !part.needsOrigin {
			return part, true
		}
		if filled, ok := memo[part]; ok {
			return filled, true
		}
		var filled *instructionFragment
		if part.local != nil {
			if len(part.local) > *remaining {
				return nil, false
			}
			*remaining -= len(part.local)
			insts := part.flatten()
			for i := range insts {
				if insts[i].OpString != "" && !bytecode.HasSemanticOrigin(insts[i]) {
					bytecode.SetSemanticOrigin(&insts[i], string(id))
				}
			}
			filled = localFragment(insts)
		} else {
			left, ok := fill(part.left)
			if !ok {
				return nil, false
			}
			right, ok := fill(part.right)
			if !ok {
				return nil, false
			}
			filled = joinFragments(left, right)
		}
		memo[part] = filled
		return filled, true
	}
	return fill(f)
}

// Use the bytecode helper's local emissions with a single placeholder for the
// right operand, then adjust the jump that spans that operand.
func shortCircuitFragment(op string, left, right *instructionFragment, id NodeID) *instructionFragment {
	template := bytecode.ShortCircuit(op, nil, []bytecode.BCInstruction{{}})
	index := 1
	if op == "and" {
		template[0].IntOperand = int64(right.length() + 4)
	} else {
		index = 3
		template[2].IntOperand = int64(right.length() + 3)
	}
	prefix := originFragment(template[:index], id)
	suffix := originFragment(template[index+1:], id)
	return joinFragments(joinFragments(joinFragments(left, prefix), right), suffix)
}
