# HFIR fragment allocation (issue #174)

The variable-read chain benchmark measured 6,966,224, 22,666,184, and
79,802,720 bytes per compile at depth 128, 256, and 512 on the same host and
Go environment. Immutable instruction fragments retain local emissions and
ordered child references. Production incremental compilation reuses these
fragments and materializes final instructions once per program section.
The compatibility API still returns flattened instruction slices.

The corrected candidate measured 1,312,896, 2,628,408, and 6,183,888 bytes
at the same depths (single-iteration measurements). The tests check linear
local fragment storage, warm-cache isolation, nested control flow and origin
identity. The adapter's aggregate expansion ceiling is reduced from 4 Mi to 3 Mi nodes.
The first full regression rejected the retained 1,500-binding corpus under a
1 Mi aggregate limit, so the final lower limit preserves that existing contract.
The direct materialized instruction cap remains 1 Mi. Inputs between the new
and old aggregate ceilings now receive the documented transport-size refusal.

Independent review reproduced an integer wrap in a compact direct graph that
could silently omit repeated effects. The correction saturates fragment size
and rejects an expansion beyond 1,048,576 instructions before flattening.
The same cumulative limit bounds materialized program sections. The legacy
flattened cache API has a separate 4 Mi-instruction aggregate input/output
budget, preserving the 1,500-binding workload. This is a resource boundary for direct HFIR
graphs, including incremental compilation. Adapter graph limits remain
stricter. The regression covers a modest and an int-overflow-sized repeated
effect graph, the direct and incremental entry points, and the exact limit.

An independent AGY-hosted Anthropic review also identified that the legacy
slice-cache output could refuse an admitted deep program and that repeated
zero-length function-registration fragments could expand exponentially.
The legacy aggregate budget now accommodates the retained deep workload.
Current-run memoization includes empty fragments; preserved fragments still
rebuild function registration across compilations. Repeated definitions with
the same name retain their original registration order within a bounded
lowering budget. Tests cover the legacy 1,500-binding chain, a 60-level shared
registration graph in cold and warm compilation, and duplicate registration,
including an imported empty legacy fragment. A warm conditional verifies that
its enclosed definition is rebuilt. Only the affected duplicate-name definition closure requires registration
replay, bounded at 65,536 replay node/edge operations. Unrelated duplicate names no
longer disable memoization. Legacy unmarked-origin repair memoizes identical
fragment copies within a parent and has a cumulative 4 Mi-instruction copy
budget across lowering.
The existing fetch-with-body opcode/capability regression remains applicable.

The Gemini follow-up flagged repeated nonempty enclosing definitions as a
regression. The same overlay test returned the same registered value (2) on
the pinned pre-change main and corrected candidate: the original lowerer
also memoized nonempty wrappers. The retained regression preserves that
historical behavior. Empty wrappers still replay registration order.
