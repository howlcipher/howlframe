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
The direct materialized instruction cap remains 1 Mi.

Independent review reproduced an integer wrap in a compact direct graph that
could silently omit repeated effects. The correction saturates fragment size
and rejects an expansion beyond 1,048,576 instructions before flattening.
The same cumulative limit bounds materialized program sections and legacy
flattened cache input/output. This is a resource boundary for direct HFIR
graphs, including incremental compilation. Adapter graph limits remain
stricter. The regression covers a modest and an int-overflow-sized repeated
effect graph, the direct and incremental entry points, and the exact limit.
