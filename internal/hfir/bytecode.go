package hfir

import (
	"fmt"
	"strconv"

	"github.com/howlcipher/howlframe/internal/bytecode"
)

// BytecodeUnsupportedCode is returned when a semantic HFIR graph uses a node
// outside the deliberately small executable Phase-1 contract. Callers must
// treat it as a hard failure; LowerToBytecode never returns partial bytecode.
const BytecodeUnsupportedCode = "HFIR_BYTECODE_UNSUPPORTED"

// LowerToBytecode converts the Phase-1 semantic HFIR subset directly into a
// BCProgram. It accepts only a graph: it neither reconstructs an AST nor calls
// the legacy AST bytecode compiler.
func LowerToBytecode(graph *Graph) (*bytecode.BCProgram, []Diagnostic) {
	prog, _, _, diags := lowerToBytecode(graph, nil, nil)
	return prog, diags
}

// LowerToBytecodeIncremental converts the Phase-1 semantic HFIR subset into a
// BCProgram, reusing cached bytecode fragments for preserved subgraphs.
func LowerToBytecodeIncremental(graph *Graph, preservedCache map[NodeID][]bytecode.BCInstruction) (*bytecode.BCProgram, map[NodeID][]bytecode.BCInstruction, int, []Diagnostic) {
	fragments := make(map[NodeID]*instructionFragment, len(preservedCache))
	remaining := maxLegacyCacheInstructions
	for id, insts := range preservedCache {
		if len(insts) > maxLoweredInstructions || len(insts) > remaining {
			return nil, nil, 0, []Diagnostic{(&bytecodeLowerer{graph: graph}).diagnostic(nil, "HFIR legacy cache exceeds instruction expansion limit")}
		}
		remaining -= len(insts)
		if insts != nil {
			fragments[id] = importFragment(insts)
		}
	}
	prog, cache, count, diags := lowerToBytecode(graph, fragments, nil)
	if cache == nil {
		return prog, nil, count, diags
	}
	remaining = maxLegacyCacheInstructions
	for _, fragment := range cache {
		if fragment.length() > remaining {
			return nil, nil, count, []Diagnostic{(&bytecodeLowerer{graph: graph}).diagnostic(nil, "HFIR legacy cache exceeds instruction expansion limit")}
		}
		remaining -= fragment.length()
	}
	result := make(map[NodeID][]bytecode.BCInstruction, len(cache))
	for id, fragment := range cache {
		result[id] = fragment.flatten()
	}
	return prog, result, count, diags
}

func lowerToBytecode(graph *Graph, preservedCache map[NodeID]*instructionFragment, shared map[NodeID]string) (*bytecode.BCProgram, map[NodeID]*instructionFragment, int, []Diagnostic) {
	compiler := &bytecodeLowerer{
		graph:               graph,
		shared:              shared,
		compiling:           make(map[NodeID]bool),
		cachedNodes:         preservedCache,
		reusedNodes:         make(map[NodeID]bool),
		nodeInsts:           make(map[NodeID]*instructionFragment),
		originCopyRemaining: maxLegacyCacheInstructions,
		prog: &bytecode.BCProgram{
			Version:   1,
			Functions: make(map[string]*bytecode.BCFunction),
		},
	}
	if graph == nil {
		return nil, nil, 0, []Diagnostic{compiler.diagnostic(nil, "HFIR graph is required")}
	}
	// A cache hit must never skip registration of a reachable definition.
	var definitions []NodeID
	definitionNames := make(map[string]int)
	for _, node := range graph.Nodes {
		if node != nil && node.Kind == "defun" {
			definitions = append(definitions, node.ID)
			definitionNames[node.Value]++
		}
	}
	if len(definitions) > 0 {
		index := BuildDependencyIndex(graph)
		compiler.registersFunctions = index.ReverseClosure(definitions)
		var duplicateIDs []NodeID
		for _, node := range graph.Nodes {
			if node != nil && node.Kind == "defun" && definitionNames[node.Value] > 1 {
				duplicateIDs = append(duplicateIDs, node.ID)
			}
		}
		compiler.duplicateRegistrations = index.ReverseClosure(duplicateIDs)
	}
	entry := graph.NodeByID(graph.EntryNode)
	if entry == nil {
		return nil, nil, 0, []Diagnostic{compiler.diagnostic(nil, "HFIR entry node is missing")}
	}
	insts, diagnostic := compiler.compile(entry)
	if diagnostic != nil {
		return nil, nil, compiler.loweredCount, []Diagnostic{*diagnostic}
	}
	compiler.prog.Main, diagnostic = compiler.materialize(entry, insts)
	if diagnostic != nil {
		return nil, nil, compiler.loweredCount, []Diagnostic{*diagnostic}
	}
	if !compiler.prog.AttachTrustedMainOrigins() || !compiler.prog.BindLocalizationIdentity(GraphHash(graph)) {
		return nil, nil, compiler.loweredCount, []Diagnostic{compiler.diagnostic(entry, "direct HFIR lowering produced incomplete instruction provenance")}
	}
	return compiler.prog, compiler.nodeInsts, compiler.loweredCount, nil
}

type bytecodeLowerer struct {
	shared                 map[NodeID]string
	buildingShared         map[NodeID]bool
	graph                  *Graph
	prog                   *bytecode.BCProgram
	compiling              map[NodeID]bool
	cachedNodes            map[NodeID]*instructionFragment
	reusedNodes            map[NodeID]bool
	nodeInsts              map[NodeID]*instructionFragment
	loweredCount           int
	registersFunctions     map[NodeID]bool
	duplicateRegistrations map[NodeID]bool
	registrationReplayWork int
	originCopyRemaining    int
	materialized           int
}

func (c *bytecodeLowerer) materialize(node *Node, fragment *instructionFragment) ([]bytecode.BCInstruction, *Diagnostic) {
	if fragment.length() > maxLoweredInstructions-c.materialized {
		d := c.diagnostic(node, "HFIR instruction expansion exceeds 1048576 instructions")
		return nil, &d
	}
	c.materialized += fragment.length()
	return fragment.flatten(), nil
}

func (c *bytecodeLowerer) compile(node *Node) (instructions *instructionFragment, diagnostic *Diagnostic) {
	if node == nil {
		value := c.diagnostic(nil, "HFIR node is missing")
		return nil, &value
	}
	if name, ok := c.shared[node.ID]; ok && !c.buildingShared[node.ID] {
		if c.prog.Functions[name] == nil {
			if c.buildingShared == nil {
				c.buildingShared = map[NodeID]bool{}
			}
			c.buildingShared[node.ID] = true
			body, d := c.compile(node)
			delete(c.buildingShared, node.ID)
			if d != nil {
				return nil, d
			}
			body = joinFragments(body, localFragment([]bytecode.BCInstruction{instruction(bytecode.OpReturn, "RETURN", nil)}))
			bodyInstructions, d := c.materialize(node, body)
			if d != nil {
				return nil, d
			}
			c.prog.Functions[name] = &bytecode.BCFunction{Name: name, Instructions: bodyInstructions}
		}
		inst := instruction(bytecode.OpCall, "CALL", func(i *bytecode.BCInstruction) { i.StringOperand = name })
		bytecode.SetSemanticOrigin(&inst, string(node.ID))
		return localFragment([]bytecode.BCInstruction{inst}), nil
	}
	// Current-run fragments already registered their definitions. Empty
	// fragments must also be memoized, or a shared empty DAG expands forever.
	// Where duplicate names are present, retain the legacy re-registration
	// behavior of a repeated definition or empty enclosing fragment.
	if fragment, ok := c.nodeInsts[node.ID]; ok {
		if !c.duplicateRegistrations[node.ID] || (node.Kind != "defun" && fragment.length() > 0) {
			return fragment, nil
		}
		// Keep legacy duplicate-name registration order, but bound replay of
		// an effect-only DAG independently of materialized instruction count.
		cost := uint64(len(node.DataInputs)) + uint64(len(node.ControlEdges)) + 1
		if cost > uint64(maxAdapterExpansion-c.registrationReplayWork) {
			d := c.diagnostic(node, "HFIR duplicate function registration replay exceeds limit")
			return nil, &d
		}
		c.registrationReplayWork += int(cost)
	}
	// Preserved fragments belong to an earlier program's function table.
	if !c.registersFunctions[node.ID] {
		if c.cachedNodes != nil && c.cachedNodes[node.ID] != nil {
			if c.reusedNodes != nil {
				c.reusedNodes[node.ID] = true
			}
			if c.cachedNodes[node.ID].length() > maxLoweredInstructions {
				d := c.diagnostic(node, "HFIR instruction expansion exceeds 1048576 instructions")
				return nil, &d
			}
			return c.cachedNodes[node.ID], nil
		}
	}
	if c.loweredCount >= maxLoweredInstructions {
		d := c.diagnostic(node, "HFIR lowering exceeds instruction expansion work limit")
		return nil, &d
	}
	c.loweredCount++
	defer func() {
		if diagnostic != nil {
			return
		}
		if instructions.length() > maxLoweredInstructions {
			d := c.diagnostic(node, "HFIR instruction expansion exceeds 1048576 instructions")
			instructions, diagnostic = nil, &d
			return
		}
		var ok bool
		instructions, ok = instructions.fillOrigins(node.ID, &c.originCopyRemaining)
		if !ok {
			d := c.diagnostic(node, "HFIR legacy cache origin copy budget exceeded")
			instructions, diagnostic = nil, &d
			return
		}
		if c.nodeInsts != nil {
			c.nodeInsts[node.ID] = instructions
		}
	}()
	if c.compiling[node.ID] {
		value := c.diagnostic(node, "cyclic data dependency cannot be lowered to bytecode")
		return nil, &value
	}
	c.compiling[node.ID] = true
	defer delete(c.compiling, node.ID)
	children, diagnostic := c.children(node)
	if diagnostic != nil {
		return nil, diagnostic
	}
	emit := func(op bytecode.Opcode, name string, apply func(*bytecode.BCInstruction)) *instructionFragment {
		inst := instruction(op, name, apply)
		bytecode.SetSemanticOrigin(&inst, string(node.ID))
		return localFragment([]bytecode.BCInstruction{inst})
	}
	compileChild := func(index int) (*instructionFragment, *Diagnostic) {
		return c.compile(children[index])
	}
	compileAll := func() (*instructionFragment, *Diagnostic) {
		var insts *instructionFragment
		for _, child := range children {
			childInsts, childDiagnostic := c.compile(child)
			if childDiagnostic != nil {
				return nil, childDiagnostic
			}
			insts = joinFragments(insts, childInsts)
		}
		return insts, nil
	}

	switch node.Kind {
	case "program", "sequence":
		if !allEdgesNamed(node, "body") {
			diagnostic := c.diagnostic(node, node.Kind+" requires body edges")
			return nil, &diagnostic
		}
		return compileAll()
	case "const":
		value, err := literalValue(node)
		if err != nil {
			diagnostic := c.diagnostic(node, err.Error())
			return nil, &diagnostic
		}
		return emit(bytecode.OpLoadConst, "LOAD_CONST", func(inst *bytecode.BCInstruction) { inst.ValueOperand = value }), nil
	case "symbol":
		if node.Value == "" {
			diagnostic := c.diagnostic(node, "symbol node has no name")
			return nil, &diagnostic
		}
		return emit(bytecode.OpLoadVar, "LOAD_VAR", func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value }), nil
	case "let":
		if node.Value == "" || len(children) != 2 || node.DataInputs[0].Name != "value" || node.DataInputs[1].Name != "body" {
			diagnostic := c.diagnostic(node, "let requires a name, value, and body")
			return nil, &diagnostic
		}
		value, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		body, childDiagnostic := compileChild(1)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		value = joinFragments(value, emit(bytecode.OpStoreVar, "STORE_VAR", func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value }))
		return joinFragments(value, body), nil
	case "set":
		if node.Value == "" || len(children) != 1 || node.DataInputs[0].Name != "value" {
			diagnostic := c.diagnostic(node, "set requires a name and value")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpSetVar, "SET_VAR", func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value })), nil
	case "if":
		successors, shapeDiagnostic := c.ifSuccessors(node)
		if shapeDiagnostic != nil {
			return nil, shapeDiagnostic
		}
		condition, childDiagnostic := c.compile(successors[0])
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		thenInsts, childDiagnostic := c.compile(successors[1])
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same relative jumps as bytecode.CompileToBytecode's if case.
		// JUMP_IF_FALSE skips the then-branch. A present else is skipped
		// by JUMP. No new opcode.
		if len(successors) == 2 {
			condition = joinFragments(condition, emit(bytecode.OpJumpIfFalse, "JUMP_IF_FALSE", func(inst *bytecode.BCInstruction) { inst.IntOperand = int64(thenInsts.length() + 1) }))
			return joinFragments(condition, thenInsts), nil
		}
		elseInsts, childDiagnostic := c.compile(successors[2])
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		condition = joinFragments(condition, emit(bytecode.OpJumpIfFalse, "JUMP_IF_FALSE", func(inst *bytecode.BCInstruction) { inst.IntOperand = int64(thenInsts.length() + 2) }))
		condition = joinFragments(condition, thenInsts)
		condition = joinFragments(condition, emit(bytecode.OpJump, "JUMP", func(inst *bytecode.BCInstruction) { inst.IntOperand = int64(elseInsts.length() + 1) }))
		return joinFragments(condition, elseInsts), nil
	case "binary":
		if len(children) != 2 || node.DataInputs[0].Name != "left" || node.DataInputs[1].Name != "right" || node.Value == "" {
			diagnostic := c.diagnostic(node, "binary operation requires operator, left, and right")
			return nil, &diagnostic
		}
		if node.Value == "and" || node.Value == "or" {
			left, d := c.compile(children[0])
			if d != nil {
				return nil, d
			}
			right, d := c.compile(children[1])
			if d != nil {
				return nil, d
			}
			return shortCircuitFragment(node.Value, left, right, node.ID), nil
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpBinop, "BINOP", func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value })), nil
	case "list":
		if !allEdgesNamed(node, "item") {
			diagnostic := c.diagnostic(node, "list requires item edges")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpMakeList, "MAKE_LIST", func(inst *bytecode.BCInstruction) { inst.IntOperand = int64(len(children)) })), nil
	case "dict":
		if !allEdgesNamed(node, "entry") {
			diagnostic := c.diagnostic(node, "dict requires entry edges")
			return nil, &diagnostic
		}
		var insts *instructionFragment
		for _, entry := range children {
			if entry.Kind != "dict_entry" || len(entry.DataInputs) != 2 || entry.DataInputs[0].Name != "key" || entry.DataInputs[1].Name != "value" {
				diagnostic := c.diagnostic(entry, "dict entry requires key and value")
				return nil, &diagnostic
			}
			entryChildren, entryDiagnostic := c.children(entry)
			if entryDiagnostic != nil {
				return nil, entryDiagnostic
			}
			for _, child := range entryChildren {
				childInsts, childDiagnostic := c.compile(child)
				if childDiagnostic != nil {
					return nil, childDiagnostic
				}
				insts = joinFragments(insts, childInsts)
			}
		}
		return joinFragments(insts, emit(bytecode.OpMakeDict, "MAKE_DICT", func(inst *bytecode.BCInstruction) { inst.IntOperand = int64(len(children)) })), nil
	case "print":
		if !allEdgesNamed(node, "value") {
			diagnostic := c.diagnostic(node, "print requires value edges")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpPrint, "PRINT", func(inst *bytecode.BCInstruction) { inst.IntOperand = int64(len(children)) })), nil
	case "stderr", "exit", "convert", "list_len", "env", "map_keys":
		if len(children) != 1 || node.DataInputs[0].Name != "value" {
			diagnostic := c.diagnostic(node, node.Kind+" requires one value")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		var op bytecode.Opcode
		var name string
		switch node.Kind {
		case "stderr":
			op, name = bytecode.OpStderr, "STDERR"
		case "exit":
			op, name = bytecode.OpExit, "EXIT"
		case "convert":
			if node.Value == "encode_json" {
				op, name = bytecode.OpEncodeJson, "ENCODE_JSON"
			} else {
				op, name = bytecode.OpConvert, "CONVERT"
			}
		case "list_len":
			op, name = bytecode.OpListLen, "LIST_LEN"
		case "map_keys":
			op, name = bytecode.OpMapKeys, "MAP_KEYS"
		case "env":
			op, name = bytecode.OpEnv, "ENV"
		}
		return joinFragments(insts, emit(op, name, func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value })), nil
	case "read_file":
		if len(children) != 1 || node.DataInputs[0].Name != "path" {
			diagnostic := c.diagnostic(node, "read_file requires path")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpReadFile, "READ_FILE", nil)), nil
	case "write_file":
		if len(children) != 2 || node.DataInputs[0].Name != "path" || node.DataInputs[1].Name != "data" {
			diagnostic := c.diagnostic(node, "write_file requires path and data")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same operand order as bytecode.CompileToBytecode: path, then data.
		// WRITE_FILE pops data, then path. No new opcode.
		return joinFragments(insts, emit(bytecode.OpWriteFile, "WRITE_FILE", nil)), nil
	case "mkdir":
		if len(children) != 1 || node.DataInputs[0].Name != "path" {
			diagnostic := c.diagnostic(node, "mkdir requires path")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpMkdir, "MKDIR", nil)), nil
	case "exec":
		if len(children) < 1 || node.DataInputs[0].Name != "cmd" {
			diagnostic := c.diagnostic(node, "exec requires a command")
			return nil, &diagnostic
		}
		for _, edge := range node.DataInputs[1:] {
			if edge.Name != "arg" {
				diagnostic := c.diagnostic(node, "exec requires a command and then arguments")
				return nil, &diagnostic
			}
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same operand order as bytecode.CompileToBytecode: command, then
		// each argument. EXEC's IntOperand is the argument count. The VM
		// pops the arguments and then the command. No new opcode.
		return joinFragments(insts, emit(bytecode.OpExec, "EXEC", func(inst *bytecode.BCInstruction) {
			inst.IntOperand = int64(len(children) - 1)
		})), nil
	case "fetch":
		if len(children) < 2 || len(children) > 3 || node.DataInputs[0].Name != "url" || node.DataInputs[1].Name != "method" {
			diagnostic := c.diagnostic(node, "fetch requires a url and a method")
			return nil, &diagnostic
		}
		if len(children) == 3 && node.DataInputs[2].Name != "body" {
			diagnostic := c.diagnostic(node, "fetch requires a url, a method, and an optional body")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		methodInsts, childDiagnostic := compileChild(1)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		insts = joinFragments(insts, methodInsts)
		// Same operand order as bytecode.CompileToBytecode: URL, then method.
		// FETCH pops the method and then the URL. A body lowers exactly as
		// the AST compiler lowers it (#143): HTTP_REQUEST with the
		// stringified body, then its "body" bytes. No new opcode.
		if len(children) == 3 {
			bodyInsts, childDiagnostic := compileChild(2)
			if childDiagnostic != nil {
				return nil, childDiagnostic
			}
			return joinFragments(joinFragments(insts, bodyInsts), originFragment(bytecode.FetchWithBody(nil), node.ID)), nil
		}
		return joinFragments(insts, emit(bytecode.OpFetch, "FETCH", nil)), nil
	case "parse_json":
		if len(children) != 1 || node.DataInputs[0].Name != "content" {
			diagnostic := c.diagnostic(node, "parse_json requires content")
			return nil, &diagnostic
		}
		// PARSE_JSON reads its body from the variable named by its operand
		// and pushes nothing else, exactly as bytecode.CompileToBytecode
		// emits it. Desugar always binds the body to a symbol first, so the
		// content edge is that symbol and must not also be evaluated: doing
		// so left the raw string on the operand stack, where a later
		// WRITE_FILE popped it as its path (a false CAPABILITY_DENIED inside
		// the grant) and PRINT/MAP_GET consumed it instead of the parsed
		// value (#159, #155). Anything else fails closed.
		if children[0].Kind != "symbol" || children[0].Value == "" || children[0].Value != node.Value {
			diagnostic := c.diagnostic(node, "parse_json content must be a bound symbol")
			return nil, &diagnostic
		}
		return emit(bytecode.OpParseJson, "PARSE_JSON", func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value }), nil
	case "is_nil":
		if len(children) != 1 || node.DataInputs[0].Name != "value" {
			diagnostic := c.diagnostic(node, "is_nil requires value")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpIsNil, "IS_NIL", nil)), nil
	case "html_escape":
		if len(children) != 1 || node.DataInputs[0].Name != "value" {
			diagnostic := c.diagnostic(node, "html_escape requires value")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same operand as bytecode.CompileToBytecode: the text, then
		// HTML_ESCAPE. No string operand. No new opcode and no capability.
		return joinFragments(insts, emit(bytecode.OpHTMLEscape, "HTML_ESCAPE", nil)), nil
	case "attr_escape":
		if len(children) != 1 || node.DataInputs[0].Name != "value" {
			diagnostic := c.diagnostic(node, "attr_escape requires value")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same operand as bytecode.CompileToBytecode: the text, then
		// ATTR_ESCAPE. No string operand. No new opcode and no capability.
		return joinFragments(insts, emit(bytecode.OpAttrEscape, "ATTR_ESCAPE", nil)), nil
	case "regex_match":
		if len(children) != 2 || node.DataInputs[0].Name != "pattern" || node.DataInputs[1].Name != "string" {
			diagnostic := c.diagnostic(node, "regex_match requires pattern and string")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same operand order as bytecode.CompileToBytecode: the pattern,
		// then the string, then REGEX_MATCH. The opcode pops the string
		// and then the pattern. No string operand. No new opcode and no
		// capability.
		return joinFragments(insts, emit(bytecode.OpRegexMatch, "REGEX_MATCH", nil)), nil
	case "time_now":
		if len(children) != 0 {
			diagnostic := c.diagnostic(node, "time_now takes no arguments")
			return nil, &diagnostic
		}
		// Same instruction as bytecode.CompileToBytecode: a bare TIME_NOW.
		// Pops 0, pushes 1, no operand. No new opcode and no capability.
		return emit(bytecode.OpTimeNow, "TIME_NOW", nil), nil
	case "sleep":
		if len(children) != 1 || node.DataInputs[0].Name != "" {
			diagnostic := c.diagnostic(node, "sleep requires one duration")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same shape as bytecode.CompileToBytecode: the duration child,
		// then SLEEP. The edge name stays empty because SLEEP's operand
		// list is empty. Pops 1, pushes 0. No new opcode and no capability.
		return joinFragments(insts, emit(bytecode.OpSleep, "SLEEP", nil)), nil
	case "cli_args":
		if len(children) == 1 && node.DataInputs[0].Name == "index" {
			insts, childDiagnostic := compileChild(0)
			if childDiagnostic != nil {
				return nil, childDiagnostic
			}
			return joinFragments(insts, emit(bytecode.OpCliArgsGet, "CLI_ARGS_GET", nil)), nil
		} else if len(children) == 0 {
			return emit(bytecode.OpCliArgs, "CLI_ARGS", nil), nil
		}
		diagnostic := c.diagnostic(node, "cli_args requires either zero arguments or one index")
		return nil, &diagnostic
	case "req_query", "req_header", "req_path":
		if len(children) != 2 || node.DataInputs[0].Name != "request" || node.DataInputs[1].Name != "name" {
			diagnostic := c.diagnostic(node, node.Kind+" requires request and name")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		op, name := bytecode.OpHttpReqQuery, "HTTP_REQ_QUERY"
		switch node.Kind {
		case "req_header":
			op, name = bytecode.OpHttpReqHeader, "HTTP_REQ_HEADER"
		case "req_path":
			op, name = bytecode.OpHttpReqPath, "HTTP_REQ_PATH"
		}
		return joinFragments(insts, emit(op, name, nil)), nil
	case "str_split", "str_join":
		if len(children) != 2 || node.DataInputs[0].Name != "value" || node.DataInputs[1].Name != "separator" {
			diagnostic := c.diagnostic(node, node.Kind+" requires value and separator")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		op, name := bytecode.OpStrSplit, "STR_SPLIT"
		if node.Kind == "str_join" {
			op, name = bytecode.OpStrJoin, "STR_JOIN"
		}
		return joinFragments(insts, emit(op, name, nil)), nil
	case "map_get", "list_get", "map_delete", "append":
		if node.Kind == "map_get" && len(node.DataInputs) == 2 && node.DataInputs[0].Name == "target" && node.DataInputs[1].Name == "key" {
			// Expression target: evaluate the dict, then the key, then
			// MAP_GET with an empty variable operand pops both - the same
			// sequence bytecode.CompileToBytecode emits (#159).
			insts, childDiagnostic := compileAll()
			if childDiagnostic != nil {
				return nil, childDiagnostic
			}
			return joinFragments(insts, emit(bytecode.OpMapGet, "MAP_GET", nil)), nil
		}
		edgeName := "key"
		if node.Kind == "list_get" {
			edgeName = "index"
		} else if node.Kind == "append" {
			edgeName = "item"
		}
		if node.Value == "" || len(children) != 1 || node.DataInputs[0].Name != edgeName {
			diagnostic := c.diagnostic(node, node.Kind+" requires a target name and "+edgeName)
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		op, name := bytecode.OpMapGet, "MAP_GET"
		switch node.Kind {
		case "list_get":
			op, name = bytecode.OpListGet, "LIST_GET"
		case "map_delete":
			op, name = bytecode.OpMapDelete, "MAP_DELETE"
		case "append":
			op, name = bytecode.OpAppend, "APPEND"
		}
		return joinFragments(insts, emit(op, name, func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value })), nil
	case "map_set":
		if node.Value == "" || len(children) != 2 || node.DataInputs[0].Name != "key" || node.DataInputs[1].Name != "value" {
			diagnostic := c.diagnostic(node, "map_set requires a target name, key, and value")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpMapSet, "MAP_SET", func(inst *bytecode.BCInstruction) { inst.StringOperand = node.Value })), nil
	case "try":
		if node.Value == "" || len(children) != 3 || node.DataInputs[0].Name != "expression" || node.DataInputs[1].Name != "success_body" || node.DataInputs[2].Name != "catch" {
			diagnostic := c.diagnostic(node, "try requires expression, success_body, and catch edges")
			return nil, &diagnostic
		}
		exprInsts, childDiagnostic := compileChild(0)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		successInsts, childDiagnostic := compileChild(1)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		catchNode := children[2]
		if catchNode.Kind != "catch" || catchNode.Value == "" || len(catchNode.DataInputs) != 1 || catchNode.DataInputs[0].Name != "body" {
			diagnostic := c.diagnostic(catchNode, "catch requires a body edge and error binding")
			return nil, &diagnostic
		}
		catchChildren, catchDiagnostic := c.children(catchNode)
		if catchDiagnostic != nil {
			return nil, catchDiagnostic
		}
		catchBodyInsts, catchChildDiag := c.compile(catchChildren[0])
		if catchChildDiag != nil {
			return nil, catchChildDiag
		}

		insts := emit(bytecode.OpTryLet, "TRY_LET", func(inst *bytecode.BCInstruction) {
			inst.StringOperand = node.Value
			inst.StringOperand2 = catchNode.Value
			inst.IntOperand = int64(exprInsts.length())
			inst.IntOperand2 = int64(catchBodyInsts.length())
			inst.IntOperand3 = int64(successInsts.length())
		})
		insts = joinFragments(insts, exprInsts)
		insts = joinFragments(insts, catchBodyInsts)
		insts = joinFragments(insts, successInsts)
		return insts, nil
	case "for":
		iterNode, bodyNode, shapeDiagnostic := c.forSuccessors(node)
		if shapeDiagnostic != nil {
			return nil, shapeDiagnostic
		}
		listInsts, childDiagnostic := c.compile(iterNode)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		bodyInsts, childDiagnostic := c.compile(bodyNode)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same relative jumps as bytecode.CompileToBytecode's for case.
		// FOR_NEXT skips the body and the back edge when the iterator is
		// done. JUMP returns to FOR_NEXT. No new opcode.
		var insts *instructionFragment
		insts = joinFragments(insts, listInsts)
		insts = joinFragments(insts, emit(bytecode.OpForInit, "FOR_INIT", nil))
		loopStart := insts.length()
		insts = joinFragments(insts, emit(bytecode.OpForNext, "FOR_NEXT", func(inst *bytecode.BCInstruction) {
			inst.StringOperand = node.Value
			inst.IntOperand = int64(bodyInsts.length() + 2)
		}))
		insts = joinFragments(insts, bodyInsts)
		insts = joinFragments(insts, emit(bytecode.OpJump, "JUMP", func(inst *bytecode.BCInstruction) {
			inst.IntOperand = int64(-(insts.length() - loopStart))
		}))
		return insts, nil
	case "while":
		condNode, bodyNode, shapeDiagnostic := c.whileSuccessors(node)
		if shapeDiagnostic != nil {
			return nil, shapeDiagnostic
		}
		condInsts, childDiagnostic := c.compile(condNode)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		bodyInsts, childDiagnostic := c.compile(bodyNode)
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		// Same relative jumps as bytecode.CompileToBytecode's while case.
		// JUMP_IF_FALSE skips the body and the back edge. JUMP returns to
		// the condition. No new opcode.
		insts := condInsts
		insts = joinFragments(insts, emit(bytecode.OpJumpIfFalse, "JUMP_IF_FALSE", func(inst *bytecode.BCInstruction) {
			inst.IntOperand = int64(bodyInsts.length() + 2)
		}))
		insts = joinFragments(insts, bodyInsts)
		insts = joinFragments(insts, emit(bytecode.OpJump, "JUMP", func(inst *bytecode.BCInstruction) {
			inst.IntOperand = int64(-(condInsts.length() + 1 + bodyInsts.length()))
		}))
		return insts, nil
	case "defun":
		if node.Value == "" {
			diagnostic := c.diagnostic(node, "defun requires a name")
			return nil, &diagnostic
		}
		params := make([]string, 0)
		var bodies []*Node
		for index, edge := range node.DataInputs {
			child := children[index]
			switch edge.Name {
			case "param":
				if child.Kind != "param" || child.Value == "" {
					diagnostic := c.diagnostic(child, "defun param requires a name")
					return nil, &diagnostic
				}
				params = append(params, child.Value)
			case "body":
				bodies = append(bodies, child)
			default:
				diagnostic := c.diagnostic(node, "defun requires param and body edges")
				return nil, &diagnostic
			}
		}
		var bodyInsts *instructionFragment
		for _, body := range bodies {
			insts, childDiagnostic := c.compile(body)
			if childDiagnostic != nil {
				return nil, childDiagnostic
			}
			bodyInsts = joinFragments(bodyInsts, insts)
		}
		if c.prog.Functions == nil {
			c.prog.Functions = make(map[string]*bytecode.BCFunction)
		}
		bodyInstructions, d := c.materialize(node, bodyInsts)
		if d != nil {
			return nil, d
		}
		c.prog.Functions[node.Value] = &bytecode.BCFunction{
			Name:         node.Value,
			Params:       params,
			Instructions: bodyInstructions,
		}
		// A definition emits no value into the caller. The call opcode does.
		return nil, nil
	case "param":
		diagnostic := c.diagnostic(node, "param is a defun binding and has no instructions")
		return nil, &diagnostic
	case "call":
		if node.Value == "" || !allEdgesNamed(node, "arg") {
			diagnostic := c.diagnostic(node, "call requires a function name and arg edges")
			return nil, &diagnostic
		}
		insts, childDiagnostic := compileAll()
		if childDiagnostic != nil {
			return nil, childDiagnostic
		}
		return joinFragments(insts, emit(bytecode.OpCall, "CALL", func(inst *bytecode.BCInstruction) {
			inst.StringOperand = node.Value
			inst.IntOperand = int64(len(children))
		})), nil
	case "return":
		if len(children) > 1 || (len(children) == 1 && node.DataInputs[0].Name != "value") {
			diagnostic := c.diagnostic(node, "return requires an optional value")
			return nil, &diagnostic
		}
		var insts *instructionFragment
		if len(children) == 1 {
			var childDiagnostic *Diagnostic
			insts, childDiagnostic = compileChild(0)
			if childDiagnostic != nil {
				return nil, childDiagnostic
			}
		} else {
			insts = emit(bytecode.OpLoadConst, "LOAD_CONST", func(inst *bytecode.BCInstruction) {
				inst.ValueOperand = nil
			})
		}
		return joinFragments(insts, emit(bytecode.OpReturn, "RETURN", nil)), nil
	case "type_hint", "type_hints", "type_param":
		// Annotations have no runtime meaning. The AST bytecode compiler
		// emits nothing for them, including inside a defun body.
		return nil, nil
	default:
		diagnostic := c.diagnostic(node, fmt.Sprintf("node kind %q is not in the Phase-1 executable subset", node.Kind))
		return nil, &diagnostic
	}
}

// forSuccessors is the executable control-edge contract for an iterator
// header. ControlEdges[0] is the iterable and ControlEdges[1] is the body.
// They must be the same nodes as the named data edges, and Value is the
// iterator binding. A for without those edges is not executable. The back
// edge is the JUMP the caller emits.
func (c *bytecodeLowerer) forSuccessors(node *Node) (*Node, *Node, *Diagnostic) {
	if node.Value == "" || len(node.ControlEdges) != 2 || len(node.DataInputs) != 2 || node.DataInputs[0].Name != "iterable" || node.DataInputs[1].Name != "body" || node.ControlEdges[0] != node.DataInputs[0].SourceNode || node.ControlEdges[1] != node.DataInputs[1].SourceNode {
		diagnostic := c.diagnostic(node, "for requires an iterable control edge and a body control edge")
		return nil, nil, &diagnostic
	}
	iter := c.graph.NodeByID(node.ControlEdges[0])
	body := c.graph.NodeByID(node.ControlEdges[1])
	if iter == nil || body == nil {
		diagnostic := c.diagnostic(node, "for control edge references a missing node")
		return nil, nil, &diagnostic
	}
	return iter, body, nil
}

// whileSuccessors is the executable control-edge contract for a loop header.
// ControlEdges[0] is the condition and ControlEdges[1] is the body. They must
// be the same nodes as the named data edges. A while without those edges is
// not executable.
func (c *bytecodeLowerer) whileSuccessors(node *Node) (*Node, *Node, *Diagnostic) {
	if len(node.ControlEdges) != 2 || len(node.DataInputs) != 2 || node.DataInputs[0].Name != "condition" || node.DataInputs[1].Name != "body" || node.ControlEdges[0] != node.DataInputs[0].SourceNode || node.ControlEdges[1] != node.DataInputs[1].SourceNode {
		diagnostic := c.diagnostic(node, "while requires a condition control edge and a body control edge")
		return nil, nil, &diagnostic
	}
	cond := c.graph.NodeByID(node.ControlEdges[0])
	body := c.graph.NodeByID(node.ControlEdges[1])
	if cond == nil || body == nil {
		diagnostic := c.diagnostic(node, "while control edge references a missing node")
		return nil, nil, &diagnostic
	}
	return cond, body, nil
}

// ifSuccessors is the executable control-edge contract for a branch.
// ControlEdges are the condition, then the then-branch, and an optional
// else. They must be the same nodes as the named data edges, in that order.
// An if whose control edges are missing or swapped is not executable.
func (c *bytecodeLowerer) ifSuccessors(node *Node) ([]*Node, *Diagnostic) {
	n := len(node.DataInputs)
	shapeOK := (n == 2 || n == 3) && len(node.ControlEdges) == n && node.DataInputs[0].Name == "condition" && node.DataInputs[1].Name == "then" && (n != 3 || node.DataInputs[2].Name == "else")
	if shapeOK {
		for index := range node.ControlEdges {
			if node.ControlEdges[index] != node.DataInputs[index].SourceNode {
				shapeOK = false
				break
			}
		}
	}
	if !shapeOK {
		diagnostic := c.diagnostic(node, "if requires a condition control edge, a then control edge, and an optional else control edge")
		return nil, &diagnostic
	}
	successors := make([]*Node, n)
	for index, id := range node.ControlEdges {
		successors[index] = c.graph.NodeByID(id)
		if successors[index] == nil {
			diagnostic := c.diagnostic(node, "if control edge references a missing node")
			return nil, &diagnostic
		}
	}
	return successors, nil
}

func (c *bytecodeLowerer) children(node *Node) ([]*Node, *Diagnostic) {
	children := make([]*Node, 0, len(node.DataInputs))
	for _, edge := range node.DataInputs {
		child := c.graph.NodeByID(edge.SourceNode)
		if child == nil {
			diagnostic := c.diagnostic(node, fmt.Sprintf("data input %q references missing node %q", edge.Name, edge.SourceNode))
			return nil, &diagnostic
		}
		children = append(children, child)
	}
	return children, nil
}

func (c *bytecodeLowerer) diagnostic(node *Node, message string) Diagnostic {
	diagnostic := Diagnostic{
		Code:            BytecodeUnsupportedCode,
		Severity:        SeverityError,
		Message:         message,
		ContractVersion: DiagnosticContractVersion,
		Target:          TargetBytecode,
	}
	if node != nil {
		diagnostic.Location = node.Provenance
		diagnostic.RelatedNode = node.ID
	}
	return diagnostic
}

func allEdgesNamed(node *Node, name string) bool {
	for _, edge := range node.DataInputs {
		if edge.Name != name {
			return false
		}
	}
	return true
}

func instruction(op bytecode.Opcode, name string, apply func(*bytecode.BCInstruction)) bytecode.BCInstruction {
	inst := bytecode.BCInstruction{Op: op, OpString: name}
	if apply != nil {
		apply(&inst)
	}
	return inst
}

func literalValue(node *Node) (any, error) {
	switch node.LiteralKind {
	case "BOOL":
		if node.Value != "true" && node.Value != "false" {
			return nil, fmt.Errorf("invalid boolean literal %q", node.Value)
		}
		return node.Value == "true", nil
	case "INT":
		value, err := strconv.ParseInt(node.Value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid integer literal %q", node.Value)
		}
		return value, nil
	case "FLOAT":
		value, err := strconv.ParseFloat(node.Value, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid float literal %q", node.Value)
		}
		return value, nil
	case "STRING":
		return node.Value, nil
	default:
		return nil, fmt.Errorf("unsupported literal kind %q", node.LiteralKind)
	}
}
