# Unimatrix convergence consumer pilot

This isolated pilot tests existing gohtmxelm source at
1876ff9d80df6a5615cd2c5ee2fde7fae1984ac5 using released Unimatrix 0.1.0 at
6c8b6b4d8396540cc8df52c48174df00035501dc. It changes no library behavior and
deploys no application. Work executes on GitHub; the workstation is a coordinator.

## Contract and scope

Owning behavior remains docs/09-testing-the-contract.md and the existing Go tests.
The bounded claims exercised are convergence after successful reconnect/rehydration,
non-regressing versions in the modeled schedules, deterministic replay and the real
Broadcaster/Stream/Serve lifecycle. The simulation tests 200 seeds per event semantics
plus 100 tiny-buffer cases. Its negative control must find divergence with resync off.

Convergence is conditional on writes stopping and eventual delivery of current state.
Snapshot idempotence alone cannot guarantee convergence if the last snapshot is lost
and no further snapshot or rehydration occurs. The simulator explicitly schedules
recovery after modeled gaps; it does not prove browser implementations detect every loss.
Existing prose using "proves" for seeded tests must be read as empirical finite coverage,
not a machine-checked theorem.

## Execution and evidence

The branch workflow checks out the subject and verifier at immutable revisions,
prepares pinned Go 1.27.4 and the subject's locked dependencies, generates templ
code, vets and executes uncached race tests. Test execution has external networking
disabled, with loopback enabled for httptest. Preparation downloads require networking.
The runner is ephemeral, has read-only repository permissions and no signing secrets.

The source-pinned Node verifier and source-pinned public key authenticate the public
Unimatrix release before its CLI is executed. No key from the download selects trust.
The CLI computes typed subject/evidence identities. The evidence includes source/tree,
archive and dependency-file digests, test-log digest, tool version, environment digest,
harness revision and run/attempt. Explicit required test names prevent an empty suite
from satisfying admission. Changed-subject and altered-evidence controls must reject
the original binding.

The resulting JSON is project-owned empirical evidence, not a new Unimatrix protocol
schema. No attestation signature, formal implementation guarantee or independent
operator is claimed. Same owner controls both projects. Current Unimatrix proof
packages require nonempty specifications, statements and proofs; this pilot does not
fabricate a proof merely to fit that schema. Evidence remains a standalone addressed
artifact until a genuine applicable proof package is constructed.

Full logs, receipts and input/tool digests remain in run artifacts for 30 days.
Artifact hashes and run links do not preserve expired bytes. No local artifact archive
download is required. Failure artifacts are retained; absent receipts are not success.
This workflow is a baseline empirical probe, not a replacement for Vinculum's protected
Allium/Bend qualification when formal behavior is introduced.

## Next increment

Define the conditional state-transition contract in actual Allium, establish the
selected abstract invariants through Bend/Lean, include removed-assumption controls,
and construct a portable proof package. Keep the model proof separate from these Go
tests; no Allium-to-Go refinement follows automatically. Add real browser adversarial
checks before making DOM, Elm, HTMX or Datastar convergence claims. The generic ledger
proof cannot be reused as a convergence proof.
