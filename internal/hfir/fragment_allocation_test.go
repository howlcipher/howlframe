package hfir

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/howlcipher/howlframe/internal/bytecode"
)

// A long arithmetic chain repeatedly reading a variable cannot be outlined as
// a closed pure expression. The graph has linear size and final instructions.
func fragmentVariableChain(depth int) candidateTransport {
	tr := blockerDAG(depth, false)
	tr.Nodes[0] = testNode("n0", "symbol", "x", "", nil)
	tr.Nodes = append(tr.Nodes,
		testNode("one", "const", "1", "INT", nil),
		testNode("bind", "let", "x", "", []transportEdge{{Role: "value", NodeID: "one"}, {Role: "body", NodeID: "print"}}))
	for i := range tr.Nodes {
		if tr.Nodes[i].ID == "program" {
			tr.Nodes[i].Inputs[0].NodeID = "bind"
		}
	}
	return tr
}

func BenchmarkAdapterVariableChainLowering(b *testing.B) {
	for _, depth := range []int{128, 256, 512} {
		b.Run(fmt.Sprint(depth), func(b *testing.B) {
			data, err := json.Marshal(fragmentVariableChain(depth))
			if err != nil {
				b.Fatal(err)
			}
			candidate, diags := DecodeCandidate(data)
			if len(diags) != 0 {
				b.Fatal(diags)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				p, diags := CompileCandidate(candidate)
				if p == nil || len(diags) != 0 {
					b.Fatalf("compile: %v", diags)
				}
			}
		})
	}
}

func TestFragmentCacheStoresLinearLocalInstructions(t *testing.T) {
	for _, depth := range []int{128, 256, 512} {
		candidate := mustCandidate(t, fragmentVariableChain(depth))
		prog, cache, _, diags := lowerToBytecode(candidate.Graph, nil, nil)
		if len(diags) != 0 {
			t.Fatal(diags)
		}
		seen := make(map[*instructionFragment]bool)
		localCount := 0
		var visit func(*instructionFragment)
		visit = func(f *instructionFragment) {
			if f == nil || seen[f] {
				return
			}
			seen[f] = true
			localCount += len(f.local)
			visit(f.left)
			visit(f.right)
		}
		for _, f := range cache {
			visit(f)
		}
		if localCount > len(candidate.Graph.Nodes) || len(seen) > 3*len(candidate.Graph.Nodes) {
			t.Fatalf("depth %d: %d local instructions, %d fragments for %d nodes", depth, localCount, len(seen), len(candidate.Graph.Nodes))
		}
		if cache[NodeID(fmt.Sprintf("n%d", depth))].length() != 2*depth+1 {
			t.Fatal("incorrect fragment length")
		}
		// Reuse a child fragment while forcing the entry to be lowered.
		delete(cache, candidate.Graph.EntryNode)
		want := prog.Main[0]
		prog.Main[0].OpString = "mutated"
		warm, _, count, diags := lowerToBytecode(candidate.Graph, cache, nil)
		if len(diags) != 0 || count != 1 || warm.Main[0] != want {
			t.Fatalf("depth %d: cache isolation or reuse failed: count=%d, diagnostics=%v", depth, count, diags)
		}
	}
}

func TestAdapterAggregateExpansionBoundary(t *testing.T) {
	// For this chain the aggregate cost is (depth+3)^2-3.
	if d := validateAdapterExpansion(blockerDAG(1770, false)); d != nil {
		t.Fatalf("below aggregate limit: %v", d)
	}
	if d := validateAdapterExpansion(blockerDAG(1771, false)); d == nil || d.Code != "HFIR_TRANSPORT_TOO_LARGE" {
		t.Fatalf("above aggregate limit: %v", d)
	}
}

func TestFragmentIncrementalNestedControl(t *testing.T) {
	graph := lowerCheckedWhile(t, `(cli_app (let (n 0)
		(while (< n 2) (do (set n (+ n 1))
			(if (< n 2) (print n) (print "last"))))))`)
	cold, cache, _, ds := lowerToBytecode(graph, nil, nil)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	delete(cache, graph.EntryNode)
	warm, _, count, ds := lowerToBytecode(graph, cache, nil)
	if len(ds) != 0 || count != 1 || !reflect.DeepEqual(cold.Main, warm.Main) {
		t.Fatalf("nested control reuse: %d, %v", count, ds)
	}
	for i := range cold.Main {
		want, ok := cold.TrustedMainOriginAt(i)
		got, warmOK := warm.TrustedMainOriginAt(i)
		if !ok || !warmOK || got != want {
			t.Fatalf("origin at %d: %q vs %q", i, got, want)
		}
	}
}

func TestFragmentCacheRebuildsEnclosedFunction(t *testing.T) {
	graph := NewGraph()
	value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "1"})
	ret := graph.AddNode(&Node{Kind: "return", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
	fn := graph.AddNode(&Node{Kind: "defun", Value: "f", DataInputs: []DataEdge{{Name: "body", SourceNode: ret}}})
	call := graph.AddNode(&Node{Kind: "call", Value: "f"})
	sequence := graph.AddNode(&Node{Kind: "sequence", DataInputs: []DataEdge{{Name: "body", SourceNode: fn}, {Name: "body", SourceNode: call}}})
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{{Name: "body", SourceNode: sequence}}})
	cold, cache, _, ds := lowerToBytecode(graph, nil, nil)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	warm, _, _, ds := lowerToBytecode(graph, cache, nil)
	if len(ds) != 0 || !reflect.DeepEqual(cold.Functions, warm.Functions) || !reflect.DeepEqual(cold.Main, warm.Main) {
		t.Fatalf("function registration lost: %v", ds)
	}
}

func TestLegacyFragmentCacheOriginsAndIsolation(t *testing.T) {
	graph := NewGraph()
	value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "1"})
	graph.EntryNode = graph.AddNode(&Node{Kind: "print", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
	input := []bytecode.BCInstruction{{Op: bytecode.OpLoadConst, OpString: "LOAD_CONST", ValueOperand: int64(1)}}
	prog, cache, count, ds := LowerToBytecodeIncremental(graph, map[NodeID][]bytecode.BCInstruction{value: input})
	if len(ds) != 0 || count != 1 {
		t.Fatalf("legacy reuse: %d %v", count, ds)
	}
	origin, ok := prog.TrustedMainOriginAt(0)
	if !ok || origin != string(graph.EntryNode) || bytecode.HasSemanticOrigin(input[0]) {
		t.Fatalf("legacy origin: %q", origin)
	}
	cache[graph.EntryNode][0].OpString = "changed"
	if prog.Main[0].OpString != "LOAD_CONST" || input[0].OpString != "LOAD_CONST" {
		t.Fatal("legacy cache aliases program or input")
	}
}

func TestShortCircuitFragmentMatchesBytecode(t *testing.T) {
	for _, op := range []string{"and", "or"} {
		for _, rightSize := range []int{0, 1, 10} {
			left := []bytecode.BCInstruction{{Op: bytecode.OpLoadConst, OpString: "LOAD_CONST", ValueOperand: true}}
			right := make([]bytecode.BCInstruction, rightSize)
			for i := range right {
				right[i] = bytecode.BCInstruction{Op: bytecode.OpLoadConst, OpString: "LOAD_CONST", ValueOperand: false}
			}
			want := bytecode.ShortCircuit(op, left, right)
			for i := range want {
				bytecode.SetSemanticOrigin(&want[i], "node")
			}
			got := shortCircuitFragment(op, originFragment(left, "node"), originFragment(right, "node"), "node").flatten()
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s with %d right instructions: got %v, want %v", op, rightSize, got, want)
			}
		}
	}
}

func TestFragmentLoweringRejectsInvalidDependencies(t *testing.T) {
	for _, dependency := range []NodeID{"missing", "program"} {
		graph := NewGraph()
		graph.EntryNode = graph.AddNode(&Node{ID: "program", Kind: "program", DataInputs: []DataEdge{{Name: "body", SourceNode: dependency}}})
		prog, cache, _, ds := lowerToBytecode(graph, nil, nil)
		if prog != nil || cache != nil || len(ds) != 1 || ds[0].Code != BytecodeUnsupportedCode || ds[0].RelatedNode != graph.EntryNode {
			t.Fatalf("dependency %q: %v", dependency, ds)
		}
	}
}

// A tiny direct graph can expand past an int's range without the adapter's
// transport limits. Refuse before allocating, rather than wrapping to a
// zero-length fragment and silently dropping effects.
func TestFragmentExpansionRefusesRepeatedEffects(t *testing.T) {
	for _, depth := range []int{20, 63} {
		graph := NewGraph()
		value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "7"})
		repeated := graph.AddNode(&Node{Kind: "print", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
		for i := 0; i < depth; i++ {
			repeated = graph.AddNode(&Node{Kind: "sequence", DataInputs: []DataEdge{
				{Name: "body", SourceNode: repeated}, {Name: "body", SourceNode: repeated},
			}})
		}
		last := graph.AddNode(&Node{Kind: "print", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
		graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{
			{Name: "body", SourceNode: repeated}, {Name: "body", SourceNode: last},
		}})
		p, ds := LowerToBytecode(graph)
		if p != nil || len(ds) != 1 || !strings.Contains(ds[0].Message, "instruction expansion") {
			t.Fatalf("depth %d: program present=%v, diagnostics=%v", depth, p != nil, ds)
		}
		p, cache, _, ds := LowerToBytecodeIncremental(graph, nil)
		if p != nil || cache != nil || len(ds) != 1 || !strings.Contains(ds[0].Message, "instruction expansion") {
			t.Fatalf("legacy depth %d: program present=%v, cache present=%v, diagnostics=%v", depth, p != nil, cache != nil, ds)
		}
		result, err := NewIncrementalCompiler(nil, "bytecode").Compile(graph)
		if err == nil || result != nil || !strings.Contains(err.Error(), "instruction expansion") {
			t.Fatalf("incremental depth %d: result=%v, err=%v", depth, result != nil, err)
		}
	}
}

func TestFragmentExpansionBoundary(t *testing.T) {
	f := &instructionFragment{size: maxLoweredInstructions}
	one := &instructionFragment{size: 1}
	if got := joinFragments(f, nil).length(); got != maxLoweredInstructions {
		t.Fatalf("exact cap: %d", got)
	}
	over := joinFragments(f, one)
	if over.length() != maxLoweredInstructions+1 || joinFragments(over, over).length() != maxLoweredInstructions+1 {
		t.Fatal("fragment size did not saturate")
	}
}

func TestFragmentCumulativeMaterializationLimit(t *testing.T) {
	c := &bytecodeLowerer{materialized: maxLoweredInstructions - 1}
	fragment := localFragment([]bytecode.BCInstruction{{OpString: "RETURN"}})
	got, d := c.materialize(nil, fragment)
	if d != nil || len(got) != 1 {
		t.Fatalf("exact cap: %v", d)
	}
	got, d = c.materialize(nil, fragment)
	if got != nil || d == nil || !strings.Contains(d.Message, "instruction expansion") {
		t.Fatalf("cumulative cap: %v", d)
	}
}

// The historical flattened cache interface has a distinct output-size cost.
// Retain the existing 1,500-binding workload while bounding its cache.
func TestLegacyFragmentCacheRetainsDeepLetChain(t *testing.T) {
	graph := NewGraph()
	value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "1"})
	body := graph.AddNode(&Node{Kind: "print", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
	for i := 0; i < 1500; i++ {
		body = graph.AddNode(&Node{Kind: "let", Value: fmt.Sprintf("v%d", i), DataInputs: []DataEdge{
			{Name: "value", SourceNode: value}, {Name: "body", SourceNode: body},
		}})
	}
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{{Name: "body", SourceNode: body}}})
	p, cache, _, ds := LowerToBytecodeIncremental(graph, nil)
	if p == nil || len(ds) != 0 || len(p.Main) != 3002 || len(cache) != len(graph.Nodes) {
		t.Fatalf("legacy lowering: program present=%v, cache entries=%d, diagnostics=%v", p != nil, len(cache), ds)
	}
	if !reflect.DeepEqual(cache[graph.EntryNode], p.Main) {
		t.Fatal("flattened entry cache does not match the program")
	}
	p.Main[0].OpString = "mutated"
	if cache[graph.EntryNode][0].OpString == "mutated" {
		t.Fatal("legacy cache aliases the program")
	}
}

// A shared graph with no main instructions still has function registration
// effects. Rebuild them once per compilation even when cached from earlier.
func TestFragmentMemoizesEmptyRegistrationDAG(t *testing.T) {
	graph := NewGraph()
	value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "7"})
	ret := graph.AddNode(&Node{Kind: "return", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
	fn := graph.AddNode(&Node{Kind: "defun", Value: "f", DataInputs: []DataEdge{{Name: "body", SourceNode: ret}}})
	body := fn
	for i := 0; i < 60; i++ {
		body = graph.AddNode(&Node{Kind: "sequence", DataInputs: []DataEdge{
			{Name: "body", SourceNode: body}, {Name: "body", SourceNode: body},
		}})
	}
	// Unrelated duplicate names must not disable memoization of this DAG.
	graph.AddNode(&Node{Kind: "defun", Value: "unrelated"})
	graph.AddNode(&Node{Kind: "defun", Value: "unrelated"})
	call := graph.AddNode(&Node{Kind: "call", Value: "f"})
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{
		{Name: "body", SourceNode: body}, {Name: "body", SourceNode: call},
	}})
	p, cache, count, ds := lowerToBytecode(graph, nil, nil)
	if p == nil || len(ds) != 0 || p.Functions["f"] == nil || len(p.Main) != 1 || count > len(graph.Nodes) {
		t.Fatalf("cold registration DAG: program present=%v, lowered=%d, diagnostics=%v", p != nil, count, ds)
	}
	warm, _, count, ds := lowerToBytecode(graph, cache, nil)
	if warm == nil || len(ds) != 0 || warm.Functions["f"] == nil || !reflect.DeepEqual(warm.Main, p.Main) ||
		!reflect.DeepEqual(warm.Functions["f"].Instructions, p.Functions["f"].Instructions) || count > len(graph.Nodes) {
		t.Fatalf("warm registration DAG: program present=%v, lowered=%d, diagnostics=%v", warm != nil, count, ds)
	}
}

func TestFragmentPreservesDuplicateDefinitionRegistrationOrder(t *testing.T) {
	graph := NewGraph()
	define := func(value string) NodeID {
		literal := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: value})
		ret := graph.AddNode(&Node{Kind: "return", DataInputs: []DataEdge{{Name: "value", SourceNode: literal}}})
		return graph.AddNode(&Node{Kind: "defun", Value: "f", DataInputs: []DataEdge{{Name: "body", SourceNode: ret}}})
	}
	first, second := define("1"), define("2")
	hint := graph.AddNode(&Node{Kind: "type_hint"})
	wrapped := graph.AddNode(&Node{Kind: "sequence", DataInputs: []DataEdge{
		{Name: "body", SourceNode: first}, {Name: "body", SourceNode: hint},
	}})
	call := graph.AddNode(&Node{Kind: "call", Value: "f"})
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{
		{Name: "body", SourceNode: wrapped}, {Name: "body", SourceNode: second},
		{Name: "body", SourceNode: wrapped}, {Name: "body", SourceNode: call},
	}})
	p, _, _, ds := LowerToBytecodeIncremental(graph, map[NodeID][]bytecode.BCInstruction{hint: {}})
	if p == nil || len(ds) != 0 || p.Functions["f"] == nil {
		t.Fatalf("definitions: %v", ds)
	}
	if got := p.Functions["f"].Instructions[0].ValueOperand; got != int64(1) {
		t.Fatalf("last registration: %v (%T)", got, got)
	}
}

func TestFragmentRebuildsDefinitionBehindConditional(t *testing.T) {
	graph := NewGraph()
	condition := graph.AddNode(&Node{Kind: "const", LiteralKind: "BOOL", Value: "true"})
	value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "7"})
	ret := graph.AddNode(&Node{Kind: "return", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
	fn := graph.AddNode(&Node{Kind: "defun", Value: "f", DataInputs: []DataEdge{{Name: "body", SourceNode: ret}}})
	branch := graph.AddNode(&Node{Kind: "if", DataInputs: []DataEdge{
		{Name: "condition", SourceNode: condition}, {Name: "then", SourceNode: fn},
	}, ControlEdges: []NodeID{condition, fn}})
	call := graph.AddNode(&Node{Kind: "call", Value: "f"})
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{
		{Name: "body", SourceNode: branch}, {Name: "body", SourceNode: call},
	}})
	cold, cache, _, ds := lowerToBytecode(graph, nil, nil)
	if cold == nil || len(ds) != 0 || cold.Functions["f"] == nil {
		t.Fatalf("cold: %v", ds)
	}
	warm, _, _, ds := lowerToBytecode(graph, cache, nil)
	if warm == nil || len(ds) != 0 || warm.Functions["f"] == nil ||
		!reflect.DeepEqual(cold.Main, warm.Main) ||
		!reflect.DeepEqual(cold.Functions["f"].Instructions, warm.Functions["f"].Instructions) {
		t.Fatalf("warm conditional: %v", ds)
	}
}

func TestFragmentBoundsDuplicateRegistrationReplays(t *testing.T) {
	graph := NewGraph()
	value := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "7"})
	ret := graph.AddNode(&Node{Kind: "return", DataInputs: []DataEdge{{Name: "value", SourceNode: value}}})
	first := graph.AddNode(&Node{Kind: "defun", Value: "f", DataInputs: []DataEdge{{Name: "body", SourceNode: ret}}})
	second := graph.AddNode(&Node{Kind: "defun", Value: "f"})
	body := first
	for i := 0; i < 60; i++ {
		body = graph.AddNode(&Node{Kind: "sequence", DataInputs: []DataEdge{
			{Name: "body", SourceNode: body}, {Name: "body", SourceNode: body},
		}})
	}
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{
		{Name: "body", SourceNode: second}, {Name: "body", SourceNode: body},
	}})
	p, _, count, ds := lowerToBytecode(graph, nil, nil)
	if p != nil || len(ds) != 1 || !strings.Contains(ds[0].Message, "registration replay") ||
		count > maxAdapterExpansion+len(graph.Nodes) {
		t.Fatalf("duplicate replay: program present=%v, lowered=%d, diagnostics=%v", p != nil, count, ds)
	}
}

func TestFragmentOriginRepairSharesCopiesAndBoundsBudget(t *testing.T) {
	leaf := importFragment([]bytecode.BCInstruction{{OpString: "RETURN", Op: bytecode.OpReturn}})
	repeated := joinFragments(leaf, leaf)
	remaining := 1
	repaired, ok := repeated.fillOrigins("parent", &remaining)
	if !ok || remaining != 0 || repaired.left != repaired.right ||
		len(repaired.flatten()) != 2 || bytecode.HasSemanticOrigin(leaf.local[0]) {
		t.Fatal("origin repair did not preserve immutable fragment sharing")
	}
	if got, ok := repeated.fillOrigins("different-parent", &remaining); ok || got != nil {
		t.Fatal("origin repair exceeded cumulative copy budget")
	}

	graph := NewGraph()
	cached := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "1"})
	parent := graph.AddNode(&Node{Kind: "print", DataInputs: []DataEdge{{Name: "value", SourceNode: cached}}})
	compiler := &bytecodeLowerer{
		graph: graph, compiling: make(map[NodeID]bool),
		cachedNodes: map[NodeID]*instructionFragment{cached: leaf},
		nodeInsts:   make(map[NodeID]*instructionFragment),
	}
	fragment, diagnostic := compiler.compile(graph.NodeByID(parent))
	if fragment != nil || diagnostic == nil || !strings.Contains(diagnostic.Message, "origin copy budget") {
		t.Fatalf("compiler copy budget: %v", diagnostic)
	}
}

// Nonempty fragments historically reuse instructions without re-registering
// definitions. Preserve that behavior alongside empty-fragment replay.
func TestFragmentPreservesNonemptyDuplicateRegistrationCache(t *testing.T) {
	graph := NewGraph()
	define := func(value string) NodeID {
		literal := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: value})
		ret := graph.AddNode(&Node{Kind: "return", DataInputs: []DataEdge{{Name: "value", SourceNode: literal}}})
		return graph.AddNode(&Node{Kind: "defun", Value: "f", DataInputs: []DataEdge{{Name: "body", SourceNode: ret}}})
	}
	first, second := define("1"), define("2")
	literal := graph.AddNode(&Node{Kind: "const", LiteralKind: "INT", Value: "3"})
	printed := graph.AddNode(&Node{Kind: "print", DataInputs: []DataEdge{{Name: "value", SourceNode: literal}}})
	wrapper := graph.AddNode(&Node{Kind: "sequence", DataInputs: []DataEdge{
		{Name: "body", SourceNode: first}, {Name: "body", SourceNode: printed},
	}})
	call := graph.AddNode(&Node{Kind: "call", Value: "f"})
	graph.EntryNode = graph.AddNode(&Node{Kind: "program", DataInputs: []DataEdge{
		{Name: "body", SourceNode: wrapper}, {Name: "body", SourceNode: second},
		{Name: "body", SourceNode: wrapper}, {Name: "body", SourceNode: call},
	}})
	p, ds := LowerToBytecode(graph)
	if p == nil || len(ds) != 0 || p.Functions["f"] == nil {
		t.Fatalf("definitions: %v", ds)
	}
	got := p.Functions["f"].Instructions[0].ValueOperand
	if got != int64(2) {
		t.Fatalf("registered function value: %v (%T), expected baseline 2", got, got)
	}
	t.Logf("registered duplicate function value: %v", got)
}
