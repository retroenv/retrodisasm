# NES Mapper Support

retrodisasm analyzes ROMs by PRG layout model. It rejects a ROM whose mapper
has no model.

| Model | PRG layout | Analysis |
|-------|------------|----------|
| Fixed | One fixed mapping of 16 or 32 KiB | Single trace; CHR switching does not change PRG addresses |
| Fixed last bank | Switchable 16 KiB at `$8000`, last bank fixed at `$C000` | Each bank is traced with the fixed bank |
| Switchable 32 KiB | Switchable 32 KiB at `$8000-$FFFF` | Each bank is traced with its own vectors |
| Independent 8 KiB windows | Two selected 8 KiB windows and two fixed banks, with a swap mode for `$8000` and `$C000` | Follows the bank-select and bank-data writes; seeds cover each selectable bank without enumerating every pair; 32-512 KiB PRG |
| Serial-register banking | 16 KiB switching with either end fixed, or paired 32 KiB | Follows the serial control and PRG register writes; standard boards with 32-256 KiB PRG |
| MMC2 (mapper 9) | Switchable 8 KiB at `$8000`, last 24 KiB fixed at `$A000` | Follows writes to `$A000-$AFFF`; 32-128 KiB PRG |
| MMC4 (mapper 10) | Switchable 16 KiB at `$8000`, last 16 KiB fixed at `$C000` | Follows writes to `$A000-$AFFF`; 32-256 KiB PRG |
| Color Dreams (mapper 11) | Switchable 32 KiB at `$8000-$FFFF` | Bits 0-1 of writes to `$8000-$FFFF` select PRG; standard boards with 32-128 KiB PRG |
| UNROM-512 (mapper 30) | Switchable 16 KiB at `$8000`, last 16 KiB fixed at `$C000` | Bits 0-4 select PRG; 32-512 KiB PRG; board-specific register ranges and bus conflicts |
| BNROM (mapper 34) | Switchable 32 KiB at `$8000-$FFFF` | Writes to `$8000-$FFFF` select PRG with AND bus conflicts; 32 KiB-8 MiB PRG |
| NINA-001/002 (mapper 34) | Switchable 32 KiB at `$8000-$FFFF` | Writes to `$7FFD` select PRG without bus conflicts; register addresses also hold RAM |
| GxROM (mapper 66) | Switchable 32 KiB at `$8000-$FFFF` | Bits 4-5 of writes to `$8000-$FFFF` select PRG; standard boards with 32-128 KiB PRG |
| Camerica (mapper 71) | Switchable 16 KiB at `$8000`, last 16 KiB fixed at `$C000` | Bits 0-3 of writes to `$C000-$FFFF` select PRG without bus conflicts; 32-256 KiB PRG |
| NINA-003/006 (mapper 79) | Switchable 32 KiB at `$8000-$FFFF` | Bit 3 of writes to `$41xx`, `$43xx`, through `$5Fxx` selects PRG without bus conflicts; 32 or 64 KiB PRG |
| GTROM (mapper 111) | Switchable 32 KiB at `$8000-$FFFF` | Bits 0-3 of writes to `$5000-$5FFF` or `$7000-$7FFF` select PRG without bus conflicts; 32-512 KiB PRG |
| Inverted UNROM (mapper 180) | First 16 KiB fixed at `$8000`, switchable 16 KiB at `$C000` | Bits 0-2 select PRG with AND bus conflicts; 32-128 KiB PRG |
| Quattro (mapper 232) | Switchable 16 KiB at `$8000`, page 3 of the selected 64 KiB block fixed at `$C000` | Bits 3-4 of writes to `$8000-$BFFF` select the block; bits 0-1 of writes to `$C000-$FFFF` select the page; no bus conflicts; 64-256 KiB PRG |

Quattro accepts power-of-two PRG sizes from 64 to 256 KiB. NES 2.0
submapper 1 exchanges the two block-select bits. Higher submappers are
rejected. The page is unknown at power-on. The block is also unknown when the
PRG is larger than 64 KiB. The pinned emulator dependency has no mapper 232,
so emulation hints are not available.
Register behavior follows the [NESdev board description](https://www.nesdev.org/wiki/INES_Mapper_232).

NINA-003/006 uses the control ports whose addresses match `$4100` under mask
`$E100`. Other writes do not select PRG. CHR bits and unused latch bits do
not change PRG. These boards have no cartridge RAM. The model accepts 32 or
64 KiB PRG and NES 2.0 submapper 0. The emulator dependency supports
mapper 79 emulation hints. Register behavior follows the
[NESdev board description](https://www.nesdev.org/wiki/NINA-003-006).

GTROM accepts power-of-two PRG sizes from 32 to 512 KiB and submapper 0.
These boards use CHR RAM and have no cartridge RAM. CHR, nametable, and LED
bits do not change PRG. Control reads also write the latch with open bus.
The analysis makes the bank unknown after a possible control read, including
indexed dummy reads. A final store to the latch supplies its own bank value.
Writes to PRG ROM do not select a bank. Static analysis uses the input ROM
bytes and does not execute flash erase or program commands. The emulator
supports bank writes, but does not apply the latch effect of control reads.
Register behavior follows the [NESdev board description](https://www.nesdev.org/wiki/GTROM).

Camerica accepts power-of-two PRG sizes from 32 to 256 KiB. The lower bank
is unknown at power-on. Writes below `$C000`, including mirroring writes,
do not change PRG. These boards have no cartridge RAM. NES 2.0 submapper 1
selects the Fire Hawk board, which uses only bits 0-2 and permits up to
128 KiB PRG. Other submappers are rejected. Boards with outer banks use the
separate mapper 232 model. Emulation hints are available for 64-256 KiB PRG with
8 KiB CHR RAM and no battery or trainer. Register behavior follows the
[NESdev board description](https://www.nesdev.org/wiki/INES_Mapper_071).

Mapper 180 keeps the first bank fixed. Its upper bank is unknown at power-on.
Writes to `$8000-$FFFF` select that upper bank. The ROM byte at the write
address participates in the bus conflict. These boards have no cartridge RAM.
The model accepts power-of-two PRG sizes from 32 to 128 KiB and submapper 0.
Other sizes and submappers are rejected. The emulator dependency supports
mapper 180 emulation hints. Register behavior follows the
[NESdev board description](https://www.nesdev.org/wiki/INES_Mapper_180).

Color Dreams keeps all four 8 KiB CPU windows in the same 32 KiB bank.
CHR and lockout bits do not change PRG. Legacy headers and NES 2.0 submapper 0
permit both bus-conflict and conflict-free writes. Submapper 1 has no bus
conflicts. Submapper 2 uses the written value AND the ROM byte at the write
address. Unknown ROM bits make the affected bank bits unknown. Other
submappers are rejected. These boards have no cartridge RAM. The current
emulator dependency does not provide Color Dreams emulation hints.

UNROM-512 submapper 0 without the battery bit and submapper 2 use
`$8000-$FFFF` for bank writes with AND bus conflicts. Submapper 0 with the
battery bit and submappers 1, 3, and 4 use `$C000-$FFFF` without bus conflicts.
The analysis rejects submapper 2 with the battery bit and submappers above 4.
CHR, nametable, and LED controls do not change PRG. Flash and LED writes at
`$8000-$BFFF` do not change the bank register on those boards. Static analysis
uses the input ROM bytes and does not execute flash erase or program commands.
The emulator dependency supports UNROM-512 emulation hints.

Mapper 34 submapper 1 selects NINA-001/002, and submapper 2 selects BNROM.
Submapper 0 and legacy headers select NINA when CHR ROM is larger than 8 KiB.
Other submappers are rejected. Both models require a power-of-two PRG size.
Unconnected bank bits are ignored. The bank register is unknown at power-on.
NINA has unbanked RAM at `$6000-$7FFF`. A write to `$7FFD` keeps the full byte
in RAM and selects a PRG bank. Writes to `$7FFE` and `$7FFF` also update RAM;
their CHR bank selection does not change PRG. Legacy NINA headers imply 8 KiB
of RAM. NES 2.0 headers specify its size. BNROM has no cartridge RAM.
The emulator dependency supports BNROM emulation hints.
Register behavior follows the [NESdev board description](https://www.nesdev.org/wiki/INES_Mapper_034).
The oversized BNROM range also follows the [NESFab mapper documentation](https://pubby.games/nesfab/doc.html#bnrom).

GxROM keeps all four 8 KiB CPU windows in the same 32 KiB bank. The low CHR
bits do not change PRG. The analysis checks both the written value and the
bus-conflict value. It does not support oversized GxROM boards above 128 KiB.
The emulator dependency supports GxROM emulation hints.

UxROM, AxROM, GxROM, and Color Dreams with legacy headers or submapper 0 can
have bus conflicts or not. For these boards, the analysis checks both the
written value and the bus-conflict value. When the two values are different,
the code after the bus-conflict value is a guess. A program for a board with
bus conflicts writes a value that the ROM byte at the write address also
holds. Then the two values are equal and the analysis checks only one state.

MMC2 and MMC4 use the low four bits of the PRG register. CHR latch reads and
CHR register writes do not change PRG mappings. The selected PRG bank is unknown
at power-on. The fixed banks remain available for vector and code analysis.
These models require a power-of-two PRG size. Emulation hints for these mappers
require emulator support; the current emulator dependency does not provide it.

For banked mappers, retrodisasm follows direct control flow and known register
values at `STA`, `STX`, and `STY` writes to find the bank mappings to trace.
The results are grouped by physical bank and CPU origin, so identical vector
addresses in different banks do not hide code. A view maps another CPU window
only when its explored states agree on that window. Calls that return into a
different bank stop the continuation in the old bank.
Functions keep the caller's bank registers until a mapper write changes them.
If a state merge removes a bank value, the analysis requests that value from
the callers again. Guessed banks use a bounded code check before they add
new entry points. This check stops at a call to a short linear dispatcher
that removes the return address and ends with an indirect jump. The bytes
after that call can contain an inline table. The check has one budget of 64
instructions for all its paths. It checks the instructions after a branch
before the branch target. Thus a long branch path cannot use the complete
budget before the check reaches the bytes after the branch.

A new static entry has no caller context. If its ROM location is known, it
keeps a caller-supplied bank value only when that value selects the entry's
ROM window. Other caller-supplied values become unknown. Thus a new entry in
a fixed bank does not make a later call use an unrelated bank from the view
that found the entry. Unmapped entries keep the view's other windows for the
code probe; their bank selection remains a guess.

Forward loop exits that copy an indexed pointer run before the loop
continuation. This order keeps an index value before a loop merge removes
it. The loop continuation and the exit keep separate register values through
calls and returns. Paths also keep the helper analysis, ROM location, and
known index separate. Each loop origin keeps at most 16 precise index values.
Other indices use shared paths and the normal register merge. Each origin
has at most 34 paths. Obsolete analyses release their index sets. Both paths
stay in the analysis. If path IDs are exhausted, new origins use shared paths.

A path that depends on a guessed bank stays speculative across calls,
returns, and bank changes. Later exploration rounds keep this distinction.
Such a path uses a code probe when it returns into another bank. Explicit
code annotations keep their normal priority.
These paths do not split instructions reached from known entries. A known
path to the same address can establish it as a known entry.
Earlier speculative entries fill gaps after the current speculative paths.
They do not make current known entries speculative or split instructions
that current guesses reached. They do not seed more exploration rounds.
Known instruction evidence remains available across rounds, including when
a later round reaches the state limit. A full state budget keeps interrupt
handler entries for the parser. The parser follows mapped entries
before additional call targets. It finishes each mapped entry and additional
call before the next entry can claim its instruction operands.
Known instruction boundaries also protect operands before the parser reaches
the instruction. A guessed call cannot add a label inside those operands.
A literal mapper write can show that a call selects another bank at a
possible operand target. That call waits for the current paths. Known
starts, execution, and explicit code hints keep their normal priority.

A guessed table pointer does not establish code in a uniform `$FF` tail of
at least 256 bytes. The scan ends at the next 8 KiB CPU window or the interrupt
vectors. Configured code, explored instructions, and executed instruction
starts take priority. Other unofficial opcodes keep their normal entry rules.

An indexed ROM read can mark a byte as data before the output parser reaches
it as code. An explored instruction takes priority over this inferred data.
The evidence must match both the physical ROM offset and the CPU address.
Code reached through a bank guess supplies evidence only during speculative
analysis. That phase protects instructions from stronger paths. Explicit
data annotations and jump-table records keep their type.

The analysis tracks all 2 KiB of CPU RAM, including zero page and its mirrors.
It also tracks one unbanked cartridge RAM chip up to 8 KiB for supported
NROM, CNROM, MMC1, MMC3, MMC2, MMC4, and NINA-001/002 boards. NES 2.0 RAM sizes are used
when present. MMC1B and MMC3 RAM enable and protection registers control
access. For SNROM in 4 KiB CHR mode, both CHR registers must agree on RAM
access because the analysis does not track PPU A12.

The analysis treats caller bank registers used to read instructions or ROM
data as function inputs. Calls to different banks keep separate analyses.
Instruction addresses stay in their code banks. Return values use the ROM
data from the banks of each caller.

The analysis uses known pointers and indexes for `(zero-page,X)` and
`(zero-page),Y` memory accesses, including address wrap. A function requests
caller RAM values for indirect addresses, short bank helpers, and RAM word
arithmetic. Its return
supplies the values that it wrote and keeps caller values that it did not
change. Equal memory blocks share storage between analysis states. An
unrelated store does not discard a tracked value. An indexed write with an
unknown index clears only the RAM addresses that it can reach. A write with
an unknown pointer clears all tracked RAM. Stack pushes and calls clear
tracked stack-page values because the analysis does not track the hardware
stack pointer.

A loop with a known exit can copy or fill RAM through a complete 8-bit index
cycle. The body must have no branch, call, or mapper register write. Each
store must use a known RAM address with read and write access. The analysis
records RAM interrupt targets during these copies.

A short interrupt handler can select a bank and jump through a RAM pointer.
The handler can be the target of a RAM trampoline.
The analysis records complete pointer values written on known paths. It
starts the handler with each pointer on a separate path. Other RAM values
and CPU registers start unknown. Branches, calls, and unknown mapper writes
stop the pointer check.

A called function can wait in a jump to itself. Only an interrupt can end
this loop. When the function saved the stack pointer in RAM, directly or in
a function that it called, the analysis continues at the callers of the
function. A `TSX` followed by a store of X to RAM saves the stack pointer.
Up to three `INX` or `DEX` instructions can come between them. The interrupt
handler can then restore the stack pointer and continue in the function,
which returns to its caller. The CPU registers are unknown at the caller.
RAM and the stack keep their values, as at other interrupts. A jump to
another window from a function that saved the stack pointer has a separate
analysis. Other wait loops do not continue at the callers. In many programs,
the interrupt handler then runs the program and the callers do not continue.

After the exploration confirms an absolute RAM JMP, parsed assignments can
supply other handler targets. These targets stay inferred and cannot split
ordinary code. Later mapping rounds keep the confirmed trampoline entries.
Each inferred handler target keeps its interrupt vector in the exploration
hints. The analysis can then connect later pointer writes to that handler.

Unknown RAM reads keep their source address through copies, stores, and
returns. A later indirect address, local RTS target, or mapper write can
request that byte from the caller. An indexed load can keep its address and
index source when all possible bytes are unchanged RAM inputs. Its index
becomes an input when the loaded value is needed. A supplied or written
unknown value does not cause another request. An unused read of unchanged
entry RAM does not become a function input.

For the same bank, register, and stack inputs, a function keeps up to two
sets of RAM values. Further sets use unknown RAM values. An all-unknown
input does not use a known-value slot.

An indexed ROM load can request a caller's index when its result supplies
an indirect address, mapper write, or function return. Discarded loads do
not add inputs. These dependencies do not establish equal register values.

Short helpers that increment or decrement a two-byte RAM word request its
caller values. This includes the carry or borrow between the two bytes.

Memory `INC`, `DEC`, `ASL`, `LSR`, `ROL`, and `ROR` update tracked RAM and the
N, Z, and C flags. Increments and decrements wrap at eight bits and keep
carry. Shifts insert a known zero. Rotations use the old carry and keep each
bit that the inputs determine. CPU RAM mirrors use the same tracked byte.

A function keeps separate analyses for up to eight combinations of requested
CPU inputs. Further combinations use unknown values for those registers.
The RAM input addresses and unrequested CPU register references are kept.
This limit prevents many CPU and RAM input combinations from exhausting the
exploration state budget. A short bank helper keeps each combination,
because its CPU inputs can select the bank. This includes a far-call helper
that stores the bank and then calls the target, with no branch before the
call. It also includes a helper that calculates the bank from its CPU inputs
and then calls a short bank helper. This helper must not branch or load a
register before the call, because a loaded value does not depend on the CPU
inputs. A short helper that saves the stack pointer and stores X or Y in RAM
also keeps each combination. An interrupt handler can continue at the stored
address, and the analysis records an interrupt pointer only for a known
stored value.

A function keeps separate analyses for two combinations of requested RAM
values. Further combinations keep only the bits that all combinations share.
Short RAM word helpers and short helpers that jump through a RAM pointer keep
each combination, because each value gives a different result or target.

The analysis also tracks up to eight stack bytes. A `PHA` and `PLA`
pair can keep a bank number while a helper selects the mapper register.
Each call has a separate stack. A balanced return keeps the caller's saves.
Two local pushes can supply an RTS target. The analysis requests their
entry register values from the callers before it resolves that target.
A stack-pointer change, stack overflow or underflow, or possible stack write
discards this information. Processor-status bytes have unknown values.

A helper that pulls its JSR frame requests the return address from its
callers. The analysis keeps these call sites separate. When the helper
consumes that frame and uses an indirect jump or RTS, the caller continues
at the computed address. This also follows code after variable inline data.
Reader loops keep known ROM read positions separate under the normal
exploration budget. Repeated positions merge. An unknown stack pointer does
not supply a return address. The read position is the next ROM load of the
loop. The scan for this load checks up to eight instructions. It applies the
register and RAM operations and continues after a branch. It also continues
in the function of a direct call, because a reader can load its bytes in a
helper. Another jump, a return, or a stack operation ends the scan.

Indexed RAM store loops can keep known X or Y counters through nested calls.
Each loop origin admits up to 16 index values. Other values use a shared path.
These local loop paths do not replace the caller's path after a return.
The counter step is usually directly before the branch back to the loop
start. It can also be at another position in the loop body. Then the body
must step the register once, must not load it, and must write RAM with an
index from it. A zero test after the step must leave the loop, and a compare
with an immediate value can come before this test. An edge from outside the
loop to its start begins a new run of the loop. This run does not continue on
the counter path of the last iteration of an earlier run, because that path
would join the new counter value with the old value.

When a known path leads directly from one conditional branch to another,
the analysis keeps the result of the first flag test. Complementary
conditions cannot both fall through on that path. A separate entry into
the second branch can still reach its fallthrough code. Other instructions
clear this result. Bank guesses do not establish these flag results.

An indirect jump alone does not identify an inline jump table. A short
dispatcher must remove the return address before bytes after its calls can
be treated as table entries. External tables keep the normal call return.
A helper can also pull the return address, add one, and jump through the
result, for example after it saves the return address of its caller. Such a
helper continues after its call. The analysis applies the linear helper code
with two return addresses, one of them with a carry into the high byte. If
the jump goes to the address after the call for both values, the helper is
not a dispatcher, and the bytes after its calls are code.

An external jump table is a table of words that a dispatcher reads with an
index. A program can keep a zero word as the first word of such a table and
dispatch only the indexes from one. The table scan does not stop at this
first zero word. It continues with the next word. A word that is code, has
a code hint, or has code evidence ends the scan before this check. A zero
word after the first word ends the scan.
The analysis also recognizes call helpers that pull the return address,
add two or three bytes, and push the adjusted address through X or Y.
These calls have one inline target word and an optional extra byte. Code
continues after these operands in both mapping exploration and output decoding.

A switch helper reads a value table after its call and jumps to the target
of the matching record, or to a default target. The static analysis checks
a call to a helper that pulls the return address into a zero-page pointer
at its start. Zero-page stores can come before the pulls. The analysis
follows all paths of the helper with the known return address and the
inline bytes. Other RAM values are unknown, so a branch on them continues on
both paths. A path that reaches an earlier state ends. Each path must end at
an indirect `JMP` with a known target after the helper removes the complete
return address. The helper cannot call, return, or push, and it can write
only known RAM bytes. The evaluation has limits of 4,096
instructions, 256 paths, and 256 inline bytes. If all paths end correctly,
the inline bytes are data, the call has no continuation, and the targets
are code.

Indirect jumps can use separate low-byte and high-byte target arrays. The
analysis checks that two indexed loads write the two bytes of the jump
pointer. Both loads must use the same index register. The distance between
the arrays limits the scan to at most 256 entries. Explicit code hints,
pointer records, and invalid targets end the scan. A dispatcher can read
instruction bytes as table data. The read keeps their existing classification.

If a split dispatcher has an unknown table bank, the analysis checks the
possible banks. Each bank must keep the same physical dispatcher instructions.
These target paths stay speculative. If the path makes no mapper write,
a return keeps the caller's bank value.
Adjacent table bytes can form interleaved words when the index is word-aligned.
A known low index bit must select even offsets. A program can also keep the
index in RAM, so that the low bit is unknown. Then the word at the first odd
offset must be invalid, and only the even offsets can hold the table. An
index step of one between the two loads also selects one word. An increment
needs an even index, and a decrement needs an odd index.
This scan stops at an invalid word or target code, and has at most 128 entries.
These new table inferences require a dispatcher reached without code-bank guesses.

A caller can put these pointer bytes in RAM or CPU registers for a short
helper. The helper must end with an indirect jump and keep the return
address. The analysis follows loads, transfers, and direct RAM stores across
the call. It checks that the index has the same value for both table loads.
A branch or an unknown operation discards earlier caller sources. Helpers
cannot branch or write the stack or mapper registers.
CPU RAM mirrors and the indirect-jump page wrap are included.
The caller can also load the two pointer bytes from one table of words. The
two loads must be in the caller and use the same index value. They can read
adjacent bytes in either order. An index step of one between the two loads
can also select the second byte from the same base address. The index scan
before the first load must give complete words, as for interleaved tables.
A push in the caller does not discard the sources, because the pointer is
not in the stack page.

An RTS dispatcher can load a high byte, push it, load a low byte, push it,
and execute `RTS`. Both loads must use the same X or Y index. The analysis
follows separate byte arrays and interleaved words, then adds one to each
stored address. The array distance bounds separate tables. Interleaved
tables have at most 128 entries. An invalid entry or code byte stops the
scan. A target after an interleaved table also bounds its size. Known local
stack values supply RTS targets during mapping exploration.
Two immediate loads and pushes directly before the table loads can supply
a return address. The analysis adds one to that address and follows the
continuation. The ordinary caller continuation also remains code.

A software call can push an immediate high byte and an immediate low byte,
then execute an indirect `JMP`. If the pushed address plus one is the address
after `JMP`, the static analysis also follows that continuation. All four
load and push instructions must be complete and in the current code context.
Other pushed addresses do not establish a continuation.
Register and flag preparation can follow either complete load/push pair
within the jump-engine context window. Such instructions must not write
memory, change the stack, call a function, or transfer control. Each immediate
load must remain directly before its push.
The analysis also follows a split target table before these pushes. The
table loads must use one index, and the pushes must not change either
pointer byte. A pointer in the CPU stack or its mirrors does not pass this
check because the stack pointer is unknown.

An interrupt can jump through a callback pointer that main code stores in
RAM. The analysis matches indirect `JMP` pointer bytes with two adjacent
immediate-load/direct-store pairs in the same bank view. The loads can use
A, X, or Y. Both store orders, CPU RAM mirrors, and the indirect-jump page
wrap are included. Cartridge RAM must be readable and writable. I/O and
mapper registers are excluded. Both pairs must contain complete instructions
in one code context. A literal RAM value without an indirect use is not an entry.
For banked code, mapping exploration must reach the indirect `JMP` in that view.
Pairs also used by `(pointer),Y` data accesses are shared scratch pointers;
their literal assignments do not establish callbacks across code contexts.
The ordinary flow analysis can still follow a locally known target through
such a pointer.
These callback entries are inferred. They are parsed after ordinary code and
cannot divide its instructions. Their mapping exploration is speculative.
Main RAM values are not copied into interrupt entry states.

RAM is the same in all bank views. Thus a literal pair in one view can
supply the target of an indirect `JMP` in another view. The analysis of each
view returns its literal pairs in explored code and the pointers of its
indirect jumps. A jump does not use the pairs of other views if the linear
code before the jump stores a byte of its pointer. Then the jump reads a
local value, for example a table entry. Pointers that `(pointer),Y` data
accesses also use are excluded. The target must map to the same ROM bytes in
both views, so that it does not depend on a bank guess. The next exploration
round starts at the target as at other code that the view with the jump
found and the exploration did not reach. Known code is not started again. A
target that a view connects with its own pair and jump is already code in
that view, and the other views do not start at it.

A direct `JMP` or `JSR` can also supply a callback word in two registers.
Two immediate loads of different registers must come directly before it.
The first two instructions of the target must store these two registers in
RAM, in either order. A branch destination or a code context entry after the
first load rejects the loads. The loads can be in code that a jump from
another code context reaches.

Two adjacent indexed load/store pairs can supply a callback from a ROM
table. Both loads must use the same index. The analysis checks decoded
index preparation before the first load. A conditional branch in this
preparation does not end the scan, because the code after the branch keeps
the register values. A branch destination ends the scan. Separate byte arrays use the
distance between the arrays as a bound. Interleaved words require a known
index or a known low index bit. An invalid target ends a table scan. A
known index reads its entry directly. An indirect use must refer to the
stored RAM bytes. The data-pointer exclusions and inferred-entry priority
also apply to these targets.
Stack-page pointers are excluded because calls and interrupts can overwrite
these bytes.

A ROM table of words can also supply a data pointer. Two indexed loads store
a word in RAM, and a `(pointer),Y` read through these bytes follows within
eight instructions. The exploration then continues once for each word of the
table. The index must stay in the table. A script interpreter can also read
code addresses through the pointer and jump through them. When an indirect
`JMP` follows the read, the read can follow a forward branch, for example
after a check for the end of a script. For such an interpreter, an offset
table needs no index bound: its words do not decrease, and the first word
points to the byte after the table. Thus the words point into data that
directly follows the table.

An interrupt vector can point to an absolute `JMP` instruction in RAM.
The analysis records its target when a RAM write supplies three known
instruction bytes on one path. Known copy loops also record these targets.
CPU RAM mirrors and readable, writable
cartridge RAM are included. A helper can request the bytes and register
values that it needs from its callers. Writes from guessed code do not
establish a trampoline. Each target starts with fresh registers in the
common interrupt mapper state. These entries stay speculative and cannot
divide an ordinary instruction. Other instructions in RAM are not executed.
A program can also store the `JMP` opcode and the target in different code
paths, for example the opcode at reset and the target before it enables the
interrupt. An immediate load and a store of the `JMP` opcode to the RAM
entry of an interrupt vector then mark the next two RAM bytes as a callback
pointer. The static analysis follows the literal values that the program
stores in this pointer. With more than one mapper state, the opcode store
must be explored code.

Each exploration round has a limit of 1,048,576 active control-flow locations.
Replaced function analyses release their states and keep their code addresses.
If the active states reach the limit, the tool logs a warning and uses the
results found so far.
Jump-table discovery can add entries for the next round, up to eight rounds.

Output contains each physical bank once, also with `-split-banks`. Labels in
banked ROMs get a `_bankN_atXXXX` suffix. If mappings disagree about a
byte range, the output keeps the original bytes and adds a comment.
Names from other views that point inside a decoded instruction become
address constants. They do not divide that instruction into byte records.

CDL data and configured code ranges also provide entry points. Annotation
addresses apply to every mapping; bank-specific annotations are not supported.

At a join, static analysis keeps only bits that agree on both
paths. Known carry values permit binary `ADC` and `SBC` calculations and
`BCC`/`BCS` branch selection. Accumulator `ROL` and `ROR` operations keep known
bits and transfer the shifted bit to carry. An indirect `JMP` is followed
when both pointer bytes are known, including the
6502 page-wrap behavior.

Banked cartridge RAM, board-specific RAM layouts, and read-modify-write
mapper operations are not modeled. Unknown indirect jumps stop static
exploration. The `-emulate` option can add executed code starts for mappers
that the emulator supports. Untraced bytes remain data. MMC1 boards that
reuse CHR register bits to select more than 256 KiB of PRG need additional
board models.
