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
