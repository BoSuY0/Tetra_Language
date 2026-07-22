# Native Toolchain V7 DecisionId scalar implementation

1. Add a RED successor test that freezes V6 and enumerates all 21 affected
   schemas.
2. Publish the bounded V7 architecture record, freeze pointer, and decision
   ledger row.
3. Replace only `decision_id`'s erroneous Sha256 constraint with
   `^[A-Za-z0-9_-]{1,96}$`; add valid/invalid boundary vectors.
4. Generate Product Orchestration V7 from immutable V6 and migrate the active
   Native registry and implemented command producers to decision V7.
5. Replay schema, registry, orchestration, race/vet, diff, and Graphify gates.

No acceptance, source capture, host-pair, G0, product, publication, or release
evidence is authored by this migration.
