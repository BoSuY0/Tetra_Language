# Повна архітектура Tetra: впорядкований путівник для реалізації

Статус документа: `IMPLEMENTATION_NAVIGATION`.

Знімок джерел: Git `cf0eae94`, Product Orchestration `V24`, 2026-08-09.

Цей файл об'єднує навігацію по 70 початкових Markdown-файлах каталогу
`docs/architecture`. Він є 71-м файлом у каталозі й не створює нової
семантичної, ABI, release або publication authority.

## 1. Для чого цей файл

Документ потрібен агенту-імплементатору, щоб:

1. не читати архітектурні контракти у випадковому порядку;
2. відрізняти активні контракти від історичних попередників;
3. не реалізовувати стару версію поверх новішого successor-контракту;
4. прив'язувати роботу до конкретних задач Product Orchestration V24;
5. не плутати наявність документа з наявністю реалізації або release evidence;
6. завершувати кожну частину лише після негативних, інтеграційних та evidence
   перевірок, визначених машинним task graph.

Цей файл не замінює повний текст жодного контракту. Перед зміною коду агент
зобов'язаний прочитати відповідний оригінал повністю.

## 2. Джерела істини та правила конфлікту

Різні джерела керують різними аспектами роботи:

1. `docs/contracts/release/v1-authority-manifest.v24.json` визначає активне
   покоління authority.
2. `docs/contracts/release/v1-roadmap-task-graph.v24.json` визначає готовність,
   hard predecessors і порядок задач.
3. `docs/contracts/release/v1-roadmap-task-io.v24.json` визначає, які файли
   конкретна задача може читати, створювати або змінювати.
4. `ARCHITECTURE_FREEZE.md` визначає заморожені продуктові межі.
5. Активний successor-контракт визначає точну семантику, ABI, ліміти,
   lifecycle, failure behavior і негативні тести.
6. Старі контракти є нормативними лише для успадкованих частин, які активний
   successor явно не замінив. Їх не можна реалізовувати як окремі паралельні
   архітектури.

Якщо активний manifest перестав бути V24, task graph змінився або набір 70
джерел змінився, цей путівник вважається застарілим. Агент має зупинити вибір
нової задачі та оновити документ із поточних authority bytes.

Якщо `GOAL.md`, локальна workflow projection або інший prose-план посилається
на інше покоління чи іншу кількість задач, агент не обирає зручнішу версію.
Він спочатку відновлює узгодженість із активним manifest і лише потім змінює
product code.

## 3. Непорушні системні інваріанти

1. `Int` завжди є signed `i32`. `i64` і `u32` є окремими явними типами.
2. Execution Kernel є єдиним process-wide власником CPU workers, reactor,
   blocking workers, physical worker identity, parking, cancellation і
   shutdown. Другий загальний executor заборонений.
3. Повний Memory provider містить рівно 18 впорядкованих символів. Частковий,
   змішаний або stale provider має fail closed.
4. Kernel dispatch identity, `%fs:32` і `r15` мають збігатися. Reactor,
   blocking workers і host threads не виконують Tetra або memrt work.
5. Один Actor виконується не більш ніж на одному worker одночасно. Generation,
   mailbox, waiter, scope і teardown переходи мають бути bounded та ABA-safe.
6. Surface використовує заморожені Block, DisplayList і PreparedRasterPlan,
   bounded scratch/cache/queues і явні native/Web host boundaries.
7. Security authority є fail closed: typed authority, authenticated IPC,
   TLS 1.3 mTLS, privacy lattice, declassification і trust roots не можна
   замінити іменем, mutable report або ambient credential.
8. Toolchain, object, ABI, schema й evidence identities є versioned та
   content-addressed. Зміна байтів створює successor і інвалідовує descendants.
9. Package production є unprivileged і відділена від publication. Зовнішня
   публікація відбувається лише через A7-RC або A7-FINAL.
10. Task readiness та integration order беруться тільки з машинного графа, а
    не з порядку розділів цього Markdown-файлу.

## 4. Системний потік

```mermaid
flowchart TD
    S[".t4 / legacy .tetra"] --> M["Module loader"]
    M --> F["Lexer, parser, AST"]
    F --> SEM["Types, effects, ownership, privacy"]
    SEM --> P["PLIR"]
    P --> G["MemoryFactGraph"]
    G --> A["Allocation plan"]
    A --> L["Lowering, optimization, proofs"]
    L --> B["Target backend"]
    B --> O["TOBJ v8 and interface artifacts"]
    O --> LINK["Linker and target image"]
    LINK --> R["Runtime"]
    R --> K["Execution Kernel and memrt"]
    R --> ACT["Actors and distribution"]
    R --> SURF["Surface 2 and host adapters"]
    LINK --> PKG["Packages, evidence, publication"]
```

Основні implementation roots:

- frontend і semantics: `compiler/internal/frontend`,
  `compiler/internal/semantics`;
- IR, Memory і lowering: `compiler/internal/plir`,
  `compiler/internal/memorypipeline`, `compiler/internal/lower`,
  `compiler/internal/buildruntime/memrt`;
- ABI, object і linker: `compiler/internal/callabi`,
  `compiler/internal/format/tobj`, `compiler/internal/linker`,
  `compiler/internal/backend`;
- Actors: `compiler/internal/actorsrt`, Actor lowering, native runtime objects
  та майбутній broker substrate;
- Surface: `lib/core`, `compiler/internal/buildnative`,
  `compiler/internal/backend/wasm32_web`, `internal/surface2*`, Surface tools;
- CLI і tooling: `cli/cmd/tetra`, `cli/internal`, `tools/cmd`;
- roadmap, evidence і release: `scripts/release/v1_0`,
  `tools/internal/v1roadmapexec`, `docs/contracts/release`.

## 5. Обов'язковий цикл роботи агента

Перед кожною implementation-задачею:

1. Перевірити чистоту worktree та не перезаписувати чужі зміни.
2. Запустити
   `python3 scripts/release/v1_0/validate-v1-roadmap-v24.py --check`.
3. Взяти наступну ready-задачу за tuple
   `(execution_epoch, unified_barrier, lane_rank, id)`.
4. Перевірити hard predecessors, external capabilities і всі digest inputs.
5. Прочитати `authored_task_detail`, task-I/O row і всі архітектурні контракти,
   прив'язані до задачі.
6. Додати RED/negative test для кожного failure boundary, який підтримує
   поточний test framework.
7. Реалізувати найменший повний end-to-end slice без compatibility fallback,
   не дозволеного контрактом.
8. Виконати task-specific focused та integration commands у вказаному порядку.
9. На чистому integration commit повторити перевірки й лише тоді формувати
   evidence envelope та seal.
10. Після зміни коду виконати `graphify update .`; Go cache тримати на диску,
    а не в `/tmp`, і очистити після evidence run.

Редагування документа, проходження одного unit test або поява одного report не
означає завершення архітектурної секції. Завершення визначається тільки
прийнятим результатом відповідних V24 tasks та їх descendants.

## 6. Фазовий порядок реалізації

| Черга | V24 | Результат |
| --- | --- | --- |
| 0 | `WK-EXE-01..06` | Довірений execution bootstrap |
| 1 | `R0` | Source/toolchain authority, architecture binding, security inputs |
| 2 | `R1` | Чиста інтеграція й захоплення Surface inputs |
| 3 | `R2` | Frontend, scalar ABI, TOBJ v8, Memory і compiler foundation |
| 4 | `R3` | Safety, effects, privacy, async і optimizer closure |
| 5 | `R4` | Linux substrate, Execution Kernel, memrt binding, Surface workers |
| 6 | `R5` | Surface base product closure |
| 7 | `R6` | Actors, distribution, text, native Host і cross-subsystem integration |
| 8 | `R7` | CLI/LSP/Eco/stdlib/targets та повторна повна evidence closure |
| 9 | `R8-R10` | Security/performance, prove/publish split і packages |
| 10 | `R11-R12` | RC, final A7 gates, publication verification і handoff |

Нижче 70 джерел подані у порядку читання й залежностей. Для паралельних або
перехресних контрактів точний порядок виконання завжди уточнює V24 graph.

## 01. `README.md`

- **Джерело:** [README.md](./README.md).
- **Статус:** `NAVIGATION_ONLY`.
- **Роль:** визначає призначення каталогу та розрізняє compatibility-wrapper і
  no-wrapper структури.
- **Реалізація:** не породжує код або evidence. Використати як покажчик.
- **V24:** прямої task binding немає.
- **Готовність:** прочитано перед іншими файлами; жоден product gate цим не
  закривається.

## 02. `ARCHITECTURE_FREEZE.md`

- **Джерело:** [ARCHITECTURE_FREEZE.md](./ARCHITECTURE_FREEZE.md).
- **Статус:** `FROZEN_FOR_IMPLEMENTATION`; umbrella authority.
- **Роль:** фіксує повний v1 scope, десять системних доменів, інваріанти,
  milestone order та change-control boundary.
- **Реалізація:** не створювати альтернативну архітектуру для спрощення задачі.
  Кожну відсутню можливість трактувати як implementation gap.
- **V24:** task order приходить із graph V24; freeze не є scheduler.
- **Готовність:** усі product gaps реалізовані й усі release gates пройдені;
  сам факт статусу `FROZEN` не означає готовність продукту.

## 03. `project_structure.md`

- **Джерело:** [project_structure.md](./project_structure.md).
- **Статус:** `MIGRATION_GUIDE`.
- **Роль:** поетапний перехід від великих flat packages до domain-owned
  директорій зі збереженням тимчасових compatibility wrappers.
- **Реалізація:** спочатку створити domain package, перенести тести й callers,
  залишити вузький wrapper тільки на час міграції.
- **Заборонено:** масове переміщення без тестового slice або дублювання business
  logic у wrapper і новому package.
- **V24:** окремої task binding немає; застосовувати лише в межах дозволених
  task-I/O paths.

## 04. `no_wrapper_project_structure.md`

- **Джерело:** [no_wrapper_project_structure.md](./no_wrapper_project_structure.md).
- **Статус:** `FINAL_STRUCTURE_GUIDE`.
- **Роль:** описує кінцеву структуру після завершення caller migration.
- **Реалізація:** видаляти legacy entrypoint лише коли всі imports, tests,
  scripts і release tools переведені на domain-owned path.
- **Заборонено:** застосовувати цей режим до завершення compatibility migration
  з попередньої секції.
- **V24:** прямої task binding немає; structural cleanup не може випереджати
  функціональні hard predecessors.

## 05. `roadmap_authoring_toolchain_capsule_v1.md`

- **Джерело:**
  [roadmap_authoring_toolchain_capsule_v1.md](./roadmap_authoring_toolchain_capsule_v1.md).
- **Статус:** `ARCHITECTURE_ONLY`, controlled activation.
- **Роль:** герметичний capsule для створення roadmap authority, окремий від
  product-native toolchain.
- **Реалізація:** не використовувати host `PATH`, mutable dependency або
  product compiler як неявну authoring authority.
- **Заборонено:** подавати authoring capsule як доказ побудови Tetra product.
- **V24:** прямої product-task binding немає; bootstrap керується
  `WK-EXE-01..06` і current schema store.

## 06. `roadmap_typed_proof_v1.md`

- **Джерело:** [roadmap_typed_proof_v1.md](./roadmap_typed_proof_v1.md).
- **Статус:** `ARCHITECTURE_ONLY` (`TD-015-PROOF`).
- **Роль:** typed proof modules, cases, independent engines, comparison і seal
  для roadmap tasks.
- **Реалізація:** producer, domain validator і seal verifier мають бути
  розділеними; PASS-текст producer не є доказом.
- **Заборонено:** один implementation-owned verifier або stale proof cases.
- **V24:** materialized через proof modules/cases V24 та execution kernel;
  окремої product task для Markdown-файлу немає.

## 07. `roadmap_output_content_authority_v1.md`

- **Джерело:** [roadmap_output_content_authority_v1.md](./roadmap_output_content_authority_v1.md).
- **Статус:** `DECIDED`, `ARCHITECTURE_ONLY` (`TD-015-OC`).
- **Роль:** визначає, які output bytes є authority та як вони
  content-addressed, generated і published.
- **Реалізація:** source provenance фіксується до architecture binding; pointer
  на активний manifest оновлюється останнім.
- **V24:** `V1-000`, `V1-001`.
- **Готовність:** generation closure, output registry, digests і independent
  validation узгоджені; mutable або частково опублікований набір відхилено.

## 08. `authority_block_registry_v1.md`

- **Джерело:** [authority_block_registry_v1.md](./authority_block_registry_v1.md).
- **Статус:** `DECIDED`, `ARCHITECTURE_ONLY` (`TD-015-ABR`).
- **Роль:** єдина generation-3 membership authority для Markdown authority
  blocks, точних line bindings і незалежних consumers.
- **Реалізація:** registry, schema, tags, line authority і consumers мають
  публікуватися однією crash-safe transaction.
- **Заборонено:** fallback до старого literal, self-certification або часткова
  публікація.
- **V24:** прямої path binding немає; це governance input для V1-000/V1-001.

## 09. `authority_materialization_v3.md`

- **Джерело:** [authority_materialization_v3.md](./authority_materialization_v3.md).
- **Статус:** `PENDING_TWO_EXACT_NONAUTHOR_REVIEWS`.
- **Роль:** V3/V5 typed object graph, isolated execution lanes, mutation
  campaign, review assignment і publication handoff.
- **Реалізація:** до двох exact-byte non-author receipts не оголошувати цей
  контракт активним implementation evidence.
- **Заборонено:** restamp V1/V2 objects, alias predecessor або прийняти один
  reviewer двічі.
- **V24:** прямої product-task binding немає; виконувати лише через окремо
  активований governance workflow.

## 10. `materialization_kernel_cell_producer_v3.md`

- **Джерело:**
  [materialization_kernel_cell_producer_v3.md](./materialization_kernel_cell_producer_v3.md).
- **Статус:** `PENDING_EXACT_CANONICAL_NONAUTHOR_REVIEW`.
- **Роль:** descriptor-rooted producer для Landlock, kernel config, initramfs,
  ext4, fs-verity і QEMU materialization cells.
- **Реалізація:** зберегти одного launcher owner, FD-only executable selection,
  bounded six-result matrix і durable crash recovery.
- **Заборонено:** pathname selection, ambient firmware, network after capture,
  V1/V2 restamp або claim про реальний build із design record.
- **V24:** прямої product-task binding немає до завершення activation gate.

## 11. `native_toolchain_capsule_v2.md`

- **Джерело:** [native_toolchain_capsule_v2.md](./native_toolchain_capsule_v2.md).
- **Статус:** `HISTORICAL_PREDECESSOR` (`TD-010B-NATIVE-CAPSULE-V2`).
- **Роль:** базові dual-lineage source roots, no-network-after-capture,
  convergence, pinned source identities й sealed Surface object loading.
- **Реалізація:** використовувати як provenance та історію відхилених/замінених
  меж. Поточний cumulative contract починається із self-contained V3; V2 не є
  окремою implementation dependency, якщо active successor явно не посилається
  на конкретну незмінену поверхню.
- **Заборонено:** ambient compiler, one-host proof, official Rust binary як
  causal seed, path-search loader або повторна реалізація V2 як current capsule.
- **V24:** прямої task binding немає; active implementation читає V17 і його
  V3-V16 parent chain.

## 12. `native_toolchain_capsule_v3.md`

- **Джерело:** [native_toolchain_capsule_v3.md](./native_toolchain_capsule_v3.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`, accepted exact review.
- **Роль:** self-contained product capsule, 14 typed command rows, FD transport,
  durable recovery, mutation registry та A8 product binding.
- **Реалізація:** успадкувати всі поверхні, які V4-V17 явно не замінили.
- **Заборонено:** реалізовувати V3 instance паралельно з V17 або трактувати
  embedded appendices як runtime evidence.
- **V24:** current implementation task читає V17, який композиційно включає V3.

## 13. `native_toolchain_capsule_v4.md`

- **Джерело:** [native_toolchain_capsule_v4.md](./native_toolchain_capsule_v4.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** додає точний Rust 1.97.1 archive profile і реальні bounds для
  323,914 source entries.
- **Реалізація:** зберегти source-specific bound, exact counts і independent
  full-table replay у складі V17.
- **Заборонено:** глобально розширювати `LARGE_SOURCE_V1` або приймати synthetic
  fixture як real archive evidence.
- **V24:** окремої задачі немає; перевіряється V1-000A/V1-000B через V17.

## 14. `native_toolchain_capsule_v5.md`

- **Джерело:** [native_toolchain_capsule_v5.md](./native_toolchain_capsule_v5.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** exact case-fold collision allowlist, distinct inode checks і `.`
  root-row representation для Rust source tree.
- **Реалізація:** приймати лише зафіксовані десять collision pairs і
  детерміновану root-row семантику.
- **Заборонено:** загальний case-insensitive fallback або довільні collisions.
- **V24:** перевіряється через active V17 source/tree pipeline.

## 15. `native_toolchain_capsule_v6.md`

- **Джерело:** [native_toolchain_capsule_v6.md](./native_toolchain_capsule_v6.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** зберігає raw symlink target і додає contextual in-root resolution.
- **Реалізація:** повністю перевірити таблицю перед materialization; абсолютні,
  escaping, missing або symlink-chain targets мають fail closed.
- **Заборонено:** переписувати target bytes або перевіряти шлях після створення
  accepting output.
- **V24:** успадковано V17.

## 16. `native_toolchain_capsule_v7.md`

- **Джерело:** [native_toolchain_capsule_v7.md](./native_toolchain_capsule_v7.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** виправляє JSON Schema projection `DecisionId` як token
  `[A-Za-z0-9_-]{1,96}`, а не SHA-256.
- **Реалізація:** зберегти token/digest type separation у всіх 21 schemas і
  generated instances.
- **Заборонено:** підміняти DecisionId hash-рядком для проходження schema.
- **V24:** успадковано V17.

## 17. `native_toolchain_capsule_v8.md`

- **Джерело:** [native_toolchain_capsule_v8.md](./native_toolchain_capsule_v8.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** exact Rust vendored closure: 1,975 packages, 118,053 checksum rows,
  312 build scripts і closed forbidden-lookup policy.
- **Реалізація:** перевіряти повну file-level closure, а не sample чи package
  aggregate.
- **Заборонено:** пропускати undeclared vendored bytes або widening lookup.
- **V24:** успадковано V17 та перевіряється в V1-000A/V1-000B.

## 18. `native_toolchain_capsule_v9.md`

- **Джерело:** [native_toolchain_capsule_v9.md](./native_toolchain_capsule_v9.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** робить source capture FD-only, розділяє capture й extraction та
  визначає CAS publication order.
- **Реалізація:** capture receipt не може містити майбутній extraction
  manifest; accepting output публікується тільки після повної authentication.
- **Заборонено:** repository/path authority, digest cycle або backfill receipt.
- **V24:** успадковано V17.

## 19. `native_toolchain_capsule_v10.md`

- **Джерело:** [native_toolchain_capsule_v10.md](./native_toolchain_capsule_v10.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** exact absence unions для source rows та pinned Sigstore trust-root
  object.
- **Реалізація:** coupled optional fields мають бути або всі відсутні, або
  повністю присутні; trust root не вибирається bundle-ом.
- **Заборонено:** mixed absence, inferred signer або WebPKI/Sigstore downgrade.
- **V24:** успадковано V17.

## 20. `native_toolchain_capsule_v11.md`

- **Джерело:** [native_toolchain_capsule_v11.md](./native_toolchain_capsule_v11.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** розділяє static acquisition plan, observed candidate receipts,
  two-site verifier і final source lock.
- **Реалізація:** final lock створювати лише після незалежної рівності двох site
  captures; verifier не може залежати від lock, який сам виробляє.
- **Заборонено:** вигадувати observed rows у static recipe або лишати verifier
  поза command registry.
- **V24:** успадковано V17.

## 21. `native_toolchain_capsule_v12.md`

- **Джерело:** [native_toolchain_capsule_v12.md](./native_toolchain_capsule_v12.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** точний HTTPS content mirror для reachable live-bootstrap closure.
- **Реалізація:** виводити 283 unique digest rows із замороженого manifest
  grammar та mirror policy.
- **Заборонено:** `LEFTMOST_HTTPS` припущення, mutable mirror або неповна
  reachable closure.
- **V24:** успадковано V17.

## 22. `native_toolchain_capsule_v13.md`

- **Джерело:** [native_toolchain_capsule_v13.md](./native_toolchain_capsule_v13.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** розділяє Debian threshold OpenPGP keyring та source-specific
  OpenPGP authorities.
- **Реалізація:** кожен mode використовує лише власний exact key object,
  fingerprint, validity і revocation rules.
- **Заборонено:** перевіряти non-Debian signature Debian keyring-ом або
  приймати extra key material.
- **V24:** успадковано V17.

## 23. `native_toolchain_capsule_v14.md`

- **Джерело:** [native_toolchain_capsule_v14.md](./native_toolchain_capsule_v14.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** transport constructibility: Linux TLS 1.2 exception, detached
  signature над decompressed tar, QEMU key rule і GitHub redirect policy.
- **Реалізація:** застосовувати винятки лише до exact host/object rows і
  перевіряти frozen body digest після дозволеного redirect.
- **Заборонено:** глобальний TLS downgrade або прийняття довільного query/host.
- **V24:** успадковано V17.

## 24. `native_toolchain_capsule_v15.md`

- **Джерело:** [native_toolchain_capsule_v15.md](./native_toolchain_capsule_v15.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** закриває A8 local publication WAL і static-to-executable recipe
  boundary.
- **Реалізація:** byte-equal precommit attempt після reservation продовжується
  під тим самим immutable identity; ранній failure не вигадує candidate.
- **Заборонено:** delete-and-retry generation, mutable pointer або fabricated
  receipt fields.
- **V24:** успадковано V17.

## 25. `native_toolchain_capsule_v16.md`

- **Джерело:** [native_toolchain_capsule_v16.md](./native_toolchain_capsule_v16.md).
- **Статус:** `CUMULATIVE_PREDECESSOR`.
- **Роль:** versioned static build topology з typed executable/input/output
  references і runtime bindings, які з'являються лише під час sealed attempt.
- **Реалізація:** topology не містить вигаданих майбутніх compiler digests;
  concrete descriptors зв'язуються при першій реальній появі bytes.
- **Заборонено:** мутувати recipe V3 або використовувати controller як universal
  compiler executable.
- **V24:** прямим successor є V17.

## 26. `native_toolchain_capsule_v17.md`

- **Джерело:** [native_toolchain_capsule_v17.md](./native_toolchain_capsule_v17.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-010F-A8-PRODUCT-CAPSULE-V17`).
- **Роль:** ефективний cumulative Native Toolchain contract; dynamic physical
  x86-64 host pair і versioned VMM backend registry.
- **Реалізація:** exact source capture, host qualification і convergent capsule
  будувати у порядку `V1-000A -> V1-000H -> V1-000B`.
- **Заборонено:** CPU-model whitelist, два observations одного host, virtual
  host, weaker attestation або будь-який ambient toolchain input.
- **V24:** `V1-000A`, `V1-000H`, `V1-000B`.
- **Готовність:** authenticated two-site source roots, valid dynamic host pair,
  повна two-seed/two-host convergence та accepted evidence; architecture record
  сам по собі нічого з цього не доводить.

## 27. `security_supply_chain_v1.md`

- **Джерело:** [security_supply_chain_v1.md](./security_supply_chain_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`tetra.security-supply-chain.v1`).
- **Роль:** source provenance, immutable pins, build isolation, SBOM,
  provenance, signatures, package identity та transitive invalidation.
- **Реалізація:** починається разом із V1-000A, проходить native/security image
  closure і завершується package/release evidence.
- **Заборонено:** mutable Action/tool pin, ambient credential, report як source
  evidence або local-only promotion.
- **V24:** `V1-000A`, `V1-001`, `V1-041S`, `V1-069C`, `V1-100`, `V1-104`,
  `V1-120`.

## 28. `surface_host_capability_bootstrap_v1.md`

- **Джерело:** [surface_host_capability_bootstrap_v1.md](./surface_host_capability_bootstrap_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`, implementation state
  `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** protected dynamic Host image, trace-before-capability adoption,
  exact auxiliary threads, late Wayland/AT-SPI connections і READY boundary.
- **Реалізація:** source/toolchain inputs фіксуються у V1-000A; Host capability
  path реалізується у V1-050 без generic session bus або ambient loader.
- **Заборонено:** історичні P94/P97 reports, path search, unsealed object,
  capability before trace receipt або competing executor.
- **V24:** `V1-000A`, `V1-050`.

## 29. `tooling_and_targets_v1.md`

- **Джерело:** [tooling_and_targets_v1.md](./tooling_and_targets_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-006`).
- **Роль:** окремі build/run/support axes, CLI structured output, LSP baseline,
  Eco boundary, stdlib classification і self-host nonclaim.
- **Реалізація:** спочатку зв'язати контракт у V1-001, потім реалізовувати
  tooling/targets лише у відповідних R7 tasks.
- **Заборонено:** один нечіткий `Supported` status, run claim із build-only
  target або self-host claim без evidence.
- **V24:** пряма architecture binding — `V1-001`; downstream R7 task details
  визначають конкретні output paths.

## 30. `scalar_abi_v1.md`

- **Джерело:** [scalar_abi_v1.md](./scalar_abi_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-003-S`).
- **Роль:** portable scalar semantics, widths, signedness, conversions,
  call/object lowering і target ABI.
- **Реалізація:** frontend, type checker, PLIR, lowering, CallABI, backend і
  TOBJ повинні однаково трактувати `Int=i32`; implicit width/sign conversion
  заборонений.
- **Заборонено:** host-sized `Int`, silent truncation, target-specific source
  semantics або stale object ABI.
- **V24:** `V1-001`, `V1-022`, `V1-031`, `V1-032`, `V1-032R`, `V1-042`,
  `V1-063A`, `V1-066A`.

## 31. `memory_language_api_v1.md`

- **Джерело:** [memory_language_api_v1.md](./memory_language_api_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-003`).
- **Роль:** source ownership API, region/domain semantics, transfer, drop,
  failure algebra й Memory provider boundary.
- **Реалізація:** замкнути semantics -> PLIR -> MemoryFactGraph -> allocplan ->
  lowering -> memrt; повний provider має рівно 18 ordered symbols.
- **Заборонено:** mixed v1/v2 provider, hidden heap fallback, implicit retry або
  compiler/runtime digest mismatch.
- **V24:** `V1-001`, `V1-022`, `V1-023A`, `V1-023I`, `V1-024`, `V1-042`.

## 32. `object_contract_digest_table_v1.md`

- **Джерело:** [object_contract_digest_table_v1.md](./object_contract_digest_table_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-003-O`).
- **Роль:** TOBJ v8 object-contract kinds, canonical digests, requirements і
  linker closure.
- **Реалізація:** parsers, compiler emission, linker joins, cache/LTO keys і
  TargetNote мають використовувати ті самі exact preimages.
- **Заборонено:** kind substitution, digest cycle, stale cache, TOBJ v7 adapter
  у promotable path або serialized trust bit.
- **V24:** `V1-001`, `V1-023A`, `V1-024`, `V1-032`, `V1-032R`, `V1-041`,
  `V1-042`, `V1-042S`, `V1-043`, `V1-062R`, `V1-063A`, `V1-063B`,
  `V1-065`, `V1-066A`, `V1-066B`, `V1-068P`, `V1-068F`, `V1-076B`,
  `V1-076D`.

## 33. `runtime_object_trust_manifest_v1.md`

- **Джерело:** [runtime_object_trust_manifest_v1.md](./runtime_object_trust_manifest_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-003-RTM`).
- **Роль:** trusted runtime-object roles, single-use permits, sealed RData,
  post-LTO validation і independent capture.
- **Реалізація:** спочатку TOBJ v8, потім strict RTM parsers, permits,
  deterministic producers, cache/LTO binding, template decoding, sealing та
  evidence.
- **Заборонено:** authorization за module/name, serialized trusted flag,
  mutable alias або lifecycle enablement до атомарного завершення path.
- **V24:** `V1-023A`, `V1-024`, `V1-032R`, `V1-042`, `V1-042S`.

## 34. `island_runtime_v1.md`

- **Джерело:** [island_runtime_v1.md](./island_runtime_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-004-I`).
- **Роль:** Linux-x64 physical runtime для Memory islands, sanitizer metadata,
  capability invariants і bounded fault behavior.
- **Реалізація:** compiler metadata, runtime sanitizer та target-specific
  mapping мають бути узгоджені до Memory/Kernel integration.
- **Заборонено:** переносити Linux mapping/fault claim на інші targets без
  окремого physical contract та evidence.
- **V24:** architecture binding `V1-001`; concrete Memory tasks споживають його
  через combined contracts.

## 35. `security_privacy_v1.md`

- **Джерело:** [security_privacy_v1.md](./security_privacy_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-008-SP1`).
- **Роль:** effects, capabilities, privacy labels, purposes, provenance,
  declassification, IPC/transport policy і audit boundaries.
- **Реалізація:** закрити static semantics у V1-033, runtime enforcement у
  Kernel/Actors/Surface і trust custody у V1-101/V1-101T.
- **Заборонено:** ambient authority, stringly typed capability, silent
  declassification, mutable report або producer-owned security verdict.
- **V24:** `V1-001`, `V1-033`, `V1-041`, `V1-041S`, `V1-042S`, `V1-060`,
  `V1-069A`, `V1-075`, `V1-076D`, `V1-101`, `V1-101T`.

## 36. `trust_bootstrap_v1.md`

- **Джерело:** [trust_bootstrap_v1.md](./trust_bootstrap_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-008-TB`).
- **Роль:** trust anchors, rollback state, root separation, TLS credential
  handoff, private-key custody й Node Agent readiness.
- **Реалізація:** public projection і private custody мають різних owners;
  successor installation є durable, authenticated і rollback-safe.
- **Заборонено:** private key у public artifact, root-role collapse, stale
  bootstrap, signer substitution або plaintext credential handoff.
- **V24:** `V1-001`, `V1-041`, `V1-041S`, `V1-070`, `V1-071`, `V1-072`,
  `V1-073`, `V1-074`, `V1-101T`.

## 37. `execution_kernel_v1.md`

- **Джерело:** [execution_kernel_v1.md](./execution_kernel_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-002`), digest cascade pending.
- **Роль:** єдиний executor topology, CPU workers, reactor, blocking domains,
  timers, parking, cancellation, worker identity і shutdown.
- **Реалізація:** спочатку Linux startup/substrate, потім Kernel ABI/core,
  memrt binding, Actor/scope/Surface domains і повне post-integration evidence.
- **Заборонено:** другий general pool, reactor executing Tetra, worker identity
  disagreement, unbounded queue або shutdown без deterministic failure.
- **V24:** `V1-001`, `V1-041S`, `V1-041`, `V1-042`, `V1-064S`, `V1-066A`,
  `V1-066D`, `V1-075`, `V1-077`, `V1-088`, `V1-101`.

## 38. `execution_kernel_memrt_binding_v1.md`

- **Джерело:** [execution_kernel_memrt_binding_v1.md](./execution_kernel_memrt_binding_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`, digest cascade pending.
- **Роль:** точний join між compiler Memory contract, memrt, Kernel worker TLS,
  lifecycle fences, runtime objects і downstream Actor/Surface domains.
- **Реалізація:** виконувати `V1-023A -> V1-023B -> V1-023I -> V1-024`, а після
  Kernel core — `V1-042` і terminal seal `V1-042S`.
- **Заборонено:** eager Kernel dependency у ранньому Memory path, mixed provider,
  hidden lifecycle symbol або stale combined digest.
- **V24:** `V1-001`, `V1-023A`, `V1-023B`, `V1-023I`, `V1-024`, `V1-032R`,
  `V1-042`, `V1-042S`, `V1-043`, `V1-063A`, `V1-063B`, `V1-065`,
  `V1-066A`, `V1-068F`, `V1-076B`, `V1-076D`, `V1-088`.

## 39. `seccomp_policy_compiler_v1.md`

- **Джерело:** [seccomp_policy_compiler_v1.md](./seccomp_policy_compiler_v1.md).
- **Статус:** `SUPERSEDED_PREDECESSOR` (`ADR-SECCOMP-COMPILER-V1`).
- **Роль:** початкова deterministic policy compiler model.
- **Реалізація:** читати тільки як основу поверхонь, не замінених V2; active
  output має відповідати V2.
- **Заборонено:** запускати V1 policy як паралельний production profile.
- **V24:** `V1-041P` читає V1 і V2 для successor verification.

## 40. `seccomp_policy_compiler_v2.md`

- **Джерело:** [seccomp_policy_compiler_v2.md](./seccomp_policy_compiler_v2.md).
- **Статус:** `ACTIVE_NORMATIVE` (`ADR-SECCOMP-COMPILER-V2`).
- **Роль:** deterministic source-to-policy compiler, exact syscall/argument
  grammar, negative oracle й image-specific filters.
- **Реалізація:** compiler та source-disjoint oracle мають видавати однаковий
  policy; filters інтегруються у startup, memrt seal і broker image.
- **Заборонено:** handwritten drift, unknown syscall fallback, wider policy,
  mutable runtime patch або shared producer/verifier parser.
- **V24:** `V1-041P`, `V1-041S`, `V1-042S`, `V1-069C`.

## 41. `linux_trace_isolation_v1.md`

- **Джерело:** [linux_trace_isolation_v1.md](./linux_trace_isolation_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** deterministic Linux trace-isolation closure, kernel configuration,
  boot verification й adversarial campaign.
- **Реалізація:** `V1-041T` будує closure, `V1-041V` boot/adversarial proof,
  `V1-041S` включає результат у startup substrate.
- **Заборонено:** QEMU-only claim замість required physical evidence, stale
  kernel/config або trace evidence після invalidation.
- **V24:** `V1-041T`, `V1-041V`, `V1-041S`.

## 42. `native_thread_stack_geometry_v1.md`

- **Джерело:** [native_thread_stack_geometry_v1.md](./native_thread_stack_geometry_v1.md).
- **Статус:** `ACTIVE_CHILD`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** спільна exact stack geometry leaf для broker workers і Surface Host
  auxiliary threads.
- **Реалізація:** consumers задають counts/roles, але geometry, guards,
  ownership, mappings і teardown залишаються єдиними.
- **Заборонено:** role-specific копії geometry, malloc stack, missing guard або
  reuse до scrub/generation transition.
- **V24:** прямої path binding немає; споживається startup, broker і Host tasks.

## 43. `broker_worker_stack_geometry_v1.md`

- **Джерело:** [broker_worker_stack_geometry_v1.md](./broker_worker_stack_geometry_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`P92-BROKER-WORKER-STACK-GEOMETRY-V1`).
- **Роль:** broker-specific worker stack, CET/shadow-stack geometry, lifecycle
  та image-evidence join.
- **Реалізація:** зв'язати з Linux startup, native Rust broker і hardware CET
  campaign.
- **Заборонено:** pthread default stack, geometry drift або evidence від іншого
  image/host.
- **V24:** `V1-041S`, `V1-069C`, `V1-084H`.

## 44. `broker_allocator_v2.md`

- **Джерело:** [broker_allocator_v2.md](./broker_allocator_v2.md).
- **Статус:** `ACTIVE_CHILD`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** successor лише для broker arena allocator subsection; інші CET,
  stack, seccomp та image rules не змінює.
- **Реалізація:** bounded arenas, exact ownership, deterministic exhaustion і
  no general heap fallback.
- **Заборонено:** трактувати allocator successor як заміну всього Linux security
  profile або створювати другий runtime allocator authority.
- **V24:** прямої path binding немає; застосовується в `V1-069C` descendants.

## 45. `broker_launch_manager_adoption_v1.md`

- **Джерело:** [broker_launch_manager_adoption_v1.md](./broker_launch_manager_adoption_v1.md).
- **Статус:** `ACTIVE_CHILD`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** authenticated launch/readiness і manager adoption із trace,
  seccomp, credential та lifecycle bindings.
- **Реалізація:** readiness публікувати лише після exact image, trace/filter,
  parentage, manager і credential checks.
- **Заборонено:** PID/name-only adoption, inherited ambient socket, early READY
  або retry через слабший launch path.
- **V24:** прямої path binding немає; реалізація входить у broker/aggregate
  tasks `V1-069C` і `V1-074`.

## 46. `linux_x64_control_flow_security_profile_v1.md`

- **Джерело:**
  [linux_x64_control_flow_security_profile_v1.md](./linux_x64_control_flow_security_profile_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`P75-LINUX-X64-CET-PROFILE-V1`).
- **Роль:** startup, CET/SHSTK, thread/Actor/Task context, Host, broker,
  resource, sandbox та evidence contract для `linux-x64`.
- **Реалізація:** зібрати exact three-image substrate, перевірити на hardware і
  зв'язати всі child contracts без послаблення профілю.
- **Заборонено:** Go/native binary claim без proof, partial CET, broker/Host
  exception поза child contract або QEMU substitution.
- **V24:** `V1-041T`, `V1-041S`, `V1-064S`, `V1-069C`, `V1-070`, `V1-071`,
  `V1-072`, `V1-073`, `V1-074`, `V1-084H`, `V1-100`.

## 47. `security_authority_graph_v1.md`

- **Джерело:** [security_authority_graph_v1.md](./security_authority_graph_v1.md).
- **Статус:** `ACTIVE_ARCHITECTURE_GRAPH`
  (`ADR-SECURITY-AUTHORITY-GRAPH-V2`).
- **Роль:** exact 18-node/37-edge security authority DAG з окремими
  architecture, raw-runtime і verified-runtime artifacts.
- **Реалізація:** кожна projection містить digests усіх direct parents;
  collector і verifier мають різні schemas та source closures.
- **Заборонено:** reverse-owner edge, task counters у semantic graph, document
  як runtime proof або Supply Chain consuming its own verdict.
- **V24:** немає одного прямого task; граф закривається сукупністю security,
  Kernel, Memory, Broker, Host і supply-chain tasks.

## 48. `surface_execution_and_evidence_v1.md`

- **Джерело:** [surface_execution_and_evidence_v1.md](./surface_execution_and_evidence_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-007`).
- **Роль:** Surface execution ownership, bounded scratch/plan, worker model,
  Host/GPU failure і A11 evidence environment.
- **Реалізація:** capture inputs, PreparedRasterPlan, SurfaceRenderDomain,
  persistent workers, base revalidation, native Host і final replay.
- **Заборонено:** competing executor, synthetic performance як promotion,
  unbounded scratch, cross-lane mutable state або dirty input claim.
- **V24:** `V1-001`, `V1-004`, `V1-011`, `V1-040`, `V1-043`, `V1-050`,
  `V1-075`, `V1-076B`, `V1-076C`, `V1-078`, `V1-087S`.

## 49. `surface_display_list_v1.md`

- **Джерело:** [surface_display_list_v1.md](./surface_display_list_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-007-DL`).
- **Роль:** versioned DisplayList trust-boundary ABI, resources, hashes,
  validation і CPU/Web/native decoding.
- **Реалізація:** один canonical writer і strict decoders; opcodes, extents,
  resource prefixes і digests мають збігатися на всіх hosts.
- **Заборонено:** legacy mutable `i32[]`, unsupported opcode, aliased/holed
  prefix, weak checksum або host fallback decoder.
- **V24:** `V1-001`, `V1-011`, `V1-040`, `V1-043`, `V1-044`, `V1-050`,
  `V1-076C`, `V1-078`, `V1-087S`.

## 50. `surface_web_host_v1.md`

- **Джерело:** [surface_web_host_v1.md](./surface_web_host_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-007-W`).
- **Роль:** `wasm32-web` adapter для Surface; browser boundary, canvas/WebGPU,
  input, lifecycle й evidence без Linux Kernel ABI claim.
- **Реалізація:** compiler-generated host bridge, bounded queues, explicit
  browser capabilities і deterministic fallback/failure policy.
- **Заборонено:** application DOM renderer, hidden editor, browser global як
  authority або Linux worker ABI у Web target.
- **V24:** `V1-001`, `V1-004`, `V1-011`, `V1-050`, `V1-076D`, `V1-076E`,
  `V1-087S`.

## 51. `surface_web_semantic_mirror_v1.md`

- **Джерело:** [surface_web_semantic_mirror_v1.md](./surface_web_semantic_mirror_v1.md).
- **Статус:** `ACTIVE_CHILD` (`TD-007-WM`).
- **Роль:** compiler-owned text semantic projection, focused EditContext і
  Chrome accessibility actions.
- **Реалізація:** Tetra лишається єдиним owner тексту, selection, focus і
  layout; mirror є bounded projection із privacy/generation binding.
- **Заборонено:** hidden DOM editor, visual DOM renderer, ignored apply result
  або mutation observer як source authority.
- **V24:** `V1-001`, `V1-076A`, `V1-076D`, `V1-076E`.

## 52. `surface_text_editing_v1.md`

- **Джерело:** [surface_text_editing_v1.md](./surface_text_editing_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-007-T`).
- **Роль:** canonical editor, Unicode segmentation/bidi/linebreak, shaping,
  raster, IME, clipboard, history, semantic tree й bounded storage.
- **Реалізація:** `V1-076A` inputs -> `V1-076B` document/transactions ->
  `V1-076C` shaping/raster -> `V1-076D` adapters -> `V1-076E` end-to-end.
- **Заборонено:** system font discovery, HarfBuzz/FreeType/ICU/Pango/GTK/Qt,
  native editor, hidden DOM editor або unbounded text state.
- **V24:** `V1-001`, `V1-004`, `V1-011`, `V1-060`, `V1-076A`, `V1-076B`,
  `V1-076C`, `V1-076D`, `V1-076E`, `V1-078`, `V1-087`, `V1-087S`, `V1-100`.

## 53. `surface_accessibility_v1.md`

- **Джерело:** [surface_accessibility_v1.md](./surface_accessibility_v1.md).
- **Статус:** `ACTIVE_CHILD`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** dedicated AT-SPI transport, generated 64-method policy, peer ACL,
  bounded parser, object paths і real Orca evidence.
- **Реалізація:** codec/policy у V1-050, real Orca journey у Surface closure,
  text/accessibility end-to-end у V1-076E.
- **Заборонено:** generic session bus at runtime, ancillary FD negotiation,
  mock-only evidence, reconnect/rebind або handwritten method signatures.
- **V24:** пряма path binding відсутня, але owners у контракті — `V1-050`,
  `V1-051`, `V1-076E`.

## 54. `surface_app_menu_v1.md`

- **Джерело:** [surface_app_menu_v1.md](./surface_app_menu_v1.md).
- **Статус:** `ACTIVE_CHILD`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** immutable in-window menu snapshot, спільний для DisplayList, input
  та AT-SPI, з leased readers і exactly-once actions.
- **Реалізація:** Host/native integration у V1-075, accessibility projection і
  real action evidence у V1-076E.
- **Заборонено:** global registrar, portal/native toolkit substitution,
  hard-coded marker, writable alias або semantic retry після timeout.
- **V24:** пряма path binding відсутня; owner tasks зазначені вище.

## 55. `actor_language_api_v1.md`

- **Джерело:** [actor_language_api_v1.md](./actor_language_api_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005-L`).
- **Роль:** typed Actors, structured Tasks, affine ownership, cancellation,
  Task-result transfer, source API і lowering.
- **Реалізація:** спочатку compiler types/effects/static ABI, потім scopes,
  send/spawn/join/timeout ownership і distribution-safe payloads.
- **Заборонено:** untyped actor/task.i32 API, one-slot group, raw integer status,
  use-after-transfer або implicit result loss.
- **V24:** `V1-001`, `V1-032`, `V1-034`, `V1-060`, `V1-062A`, `V1-065`,
  `V1-066A`, `V1-066B`, `V1-067`, `V1-068F`, `V1-069A`, `V1-087`.

## 56. `actor_runtime_v1.md`

- **Джерело:** [actor_runtime_v1.md](./actor_runtime_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005`) із terminal successor binding.
- **Роль:** ActorRef/routes, slots, M:N scheduler, mailboxes, supervision,
  delivery, TLS, resources, shutdown і evidence profile.
- **Реалізація:** handles/layout -> worker identity/exclusivity -> mailbox ->
  scopes/relations -> wire -> node/distribution -> blocking domains -> evidence.
- **Заборонено:** one-slot ActorRef, single-thread production runtime, FNV IDs,
  plaintext transport, dual execution або silent stale-object adapter.
- **V24:** `V1-001`, `V1-060`, `V1-062A`, `V1-063A`, `V1-063B`, `V1-064Q`,
  `V1-064S`, `V1-065`, `V1-066A`, `V1-066C`, `V1-066D`, `V1-066E`,
  `V1-087`, `V1-088`.

## 57. `actor_task_composite_layout_v1.md`

- **Джерело:** [actor_task_composite_layout_v1.md](./actor_task_composite_layout_v1.md).
- **Статус:** `ACTIVE_CHILD` (`TD-005-C`).
- **Роль:** linker-sealed physical layout shared Actor/Task owner arena та
  shadow-context sidecar.
- **Реалізація:** exact offsets, owned-region union, generation, cleanup,
  stack/shadow context і TOBJ digest мають бути одним атомарним ABI slice.
- **Заборонено:** divergent Actor/Task layouts, reuse before teardown, hidden
  heap sidecar або stale layout digest.
- **V24:** `V1-060`, `V1-063A`, `V1-064S`.

## 58. `actor_task_entry_abi_v1.md`

- **Джерело:** [actor_task_entry_abi_v1.md](./actor_task_entry_abi_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`
  (`ADR-ACTOR-ENTRY-ABI-LINUX-X64-V1`).
- **Роль:** closed Actor/Task runtime symbols, operation codes, fixed call
  frames, RawCallStatus і linker/object binding.
- **Реалізація:** compiler lowering, runtime leaves, CallABI shape table,
  TOBJ/linker closure й target note мають бути byte-identical.
- **Заборонено:** universal kind dispatcher, inferred absent fields, pointer
  span escape, legacy symbol fallback або mixed CallABI version.
- **V24:** `V1-062A`, `V1-062R`, `V1-068P`.

## 59. `actor_structured_scope_v1.md`

- **Джерело:** [actor_structured_scope_v1.md](./actor_structured_scope_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005-SS`).
- **Роль:** lexical scopes, fixed owner-major registries, membership, result
  transfer, waiter authority, cancellation, deadlines й teardown.
- **Реалізація:** ABI/layout -> compiler ownership/lowering -> runtime rows ->
  Kernel timer/I/O integration -> deterministic adversarial campaign.
- **Заборонено:** cross-owner pool, generation reuse, two waiters, lost result,
  unbounded cancellation або cleanup after ownership release.
- **V24:** `V1-001`, `V1-032R`, `V1-066A`, `V1-066B`, `V1-066C`, `V1-066D`,
  `V1-066E`, `V1-077`.

## 60. `actor_wire_v1.md`

- **Джерело:** [actor_wire_v1.md](./actor_wire_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005-W`).
- **Роль:** generated wire schema, identity, payload, delivery status,
  validation, bounded frames і compatibility boundary.
- **Реалізація:** генерувати serializers/decoders з canonical schema до native
  broker integration; local та remote semantic models мають збігатися.
- **Заборонено:** handwritten divergent codecs, 16-bit legacy identity,
  unknown-field acceptance, plaintext downgrade або FNV entry key.
- **V24:** `V1-001`, `V1-060`, `V1-068`, `V1-069A`, `V1-087`.

## 61. `supervisor_factory_registry_v1.md`

- **Джерело:** [supervisor_factory_registry_v1.md](./supervisor_factory_registry_v1.md).
- **Статус:** `ACTIVE_CHILD` (`TD-005-SF`).
- **Роль:** source factory form, immutable registry, direct dispatch,
  construction ownership і TOBJ v8 readonly application image.
- **Реалізація:** compiler emits immutable config/registry; linker seals RData;
  runtime constructs state з exact ownership і rollback.
- **Заборонено:** `() -> S` factory, mutable registry, reflective dispatch,
  config ignored by constructor або shared mutable image.
- **V24:** `V1-001`, `V1-032R`, `V1-068F`.

## 62. `actor_relations_supervision_v1.md`

- **Джерело:** [actor_relations_supervision_v1.md](./actor_relations_supervision_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005-RS`).
- **Роль:** links, monitors, node watches, local names, supervisor specs,
  restart/escalation, ownership і exact physical ABI.
- **Реалізація:** relations/monitor linearization, generated supervision grammar,
  registry/factory binding і deterministic restart policy.
- **Заборонено:** generation-unsafe handle, double terminal event, monitor race,
  mutable factory or name registry без revocation semantics.
- **V24:** `V1-001`, `V1-060`, `V1-067`, `V1-068F`, `V1-078`, `V1-087`.

## 63. `actor_task_program_registry_v1.md`

- **Джерело:** [actor_task_program_registry_v1.md](./actor_task_program_registry_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`
  (`P61-ACTOR-TASK-PROGRAM-REGISTRY-V1`).
- **Роль:** immutable Actor/Task program registry у TOBJ v8 RData, final IDs,
  exact row/header digests, linker assignment і target-note join.
- **Реалізація:** TOBJ v8 -> candidate serialization -> linker assignment ->
  RData relocation -> independent writer/reader -> P68 inputs -> cross-checks.
- **Заборонено:** compiler-assigned final ID, FNV/truncated hash, sparse table,
  TOBJ v7, stale cache або registry/dispatch digest collapse.
- **V24:** `V1-062R`, `V1-068P`, `V1-073A`, `V1-073E`.

## 64. `actor_task_program_dispatch_v1.md`

- **Джерело:** [actor_task_program_dispatch_v1.md](./actor_task_program_dispatch_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`
  (`P68-ACTOR-TASK-PROGRAM-DISPATCH-V1`).
- **Роль:** byte-exact direct Code leaves, checked dense lookup, trampolines,
  provider/leaf directories, startup locator, plan v2 і proof.
- **Реалізація:** P61 registry спочатку; далі kind 31/shape rows, exact leaves,
  directories/proof, TargetNoteV2, seal/reparse й removal legacy dispatch.
- **Заборонено:** FNV, linear/source-order dispatch, universal kind parameter,
  mutable locator, incomplete SymbolV8 metadata або post-link unverified bytes.
- **V24:** `V1-068P`, `V1-068`, `V1-073E`.

## 65. `actor_runtime_integrated_v1.md`

- **Джерело:** [actor_runtime_integrated_v1.md](./actor_runtime_integrated_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005-I`) із terminal successor.
- **Роль:** kind-32 aggregate для повного локального Actor/Task runtime, six
  terminal groups, Runtime handle receipt і TargetNoteV2 join.
- **Реалізація:** Base/Kernel/Memory -> Wire -> factory/relations -> static
  leaves -> schema digest -> kind 32 -> union -> handles -> scanners/evidence.
- **Критична межа:** D24 remote closure є sibling, не входить у kind-32 preimage;
  Runtime handle 3 належить kind 32, handle 4 — тільки D24.
- **Заборонено:** digest cycle, D24 у kind 32, collapsed handles, stale kind 13,
  per-program digest substitution або release до adversarial tests.
- **V24:** `V1-060`, `V1-063A`, `V1-068`.

## 66. `remote_entry_executable_closure_v1.md`

- **Джерело:** [remote_entry_executable_closure_v1.md](./remote_entry_executable_closure_v1.md).
- **Статус:** `ACTIVE_NORMATIVE`
  (`P74-REMOTE-ENTRY-EXECUTABLE-CLOSURE-V1`).
- **Роль:** compiler/cache/LTO/linker/registry/receiver closure для D24
  `executable_digest`.
- **Реалізація:** materialize typed semantic inputs, close Code/RData/import/
  effect/ownership dependencies, bind P61/P68 і produce receiver-verifiable D24.
- **Заборонено:** source-name digest, incomplete LTO closure, kind-32 backedge,
  runtime-selected entry або cache identity без executable closure.
- **V24:** `V1-073A`, `V1-073E`, `V1-073R`.

## 67. `remote_entry_executable_evidence_v1.md`

- **Джерело:** [remote_entry_executable_evidence_v1.md](./remote_entry_executable_evidence_v1.md).
- **Статус:** `ACTIVE_CHILD`, `PLANNED_NOT_IMPLEMENTED`.
- **Роль:** dual-interpreter evidence architecture для remote semantic IR і
  D24 executable closure.
- **Реалізація:** authority contracts -> Go producer/interpreter -> independent
  Python interpreter -> vector comparison -> integrated seal.
- **Заборонено:** один parser, producer verdict як proof, shared defect,
  missing negative opcode/cycle/bounds cases або stale vectors.
- **V24:** `V1-073A`, `V1-073B`, `V1-073C`, `V1-073D`, `V1-073E`.

## 68. `actor_distribution_v1.md`

- **Джерело:** [actor_distribution_v1.md](./actor_distribution_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-005-D`).
- **Роль:** broker substrate, secure Node Agent, membership, immutable routes,
  ordered delivery, dedup, mTLS, remote spawn/monitor, drain і rollback.
- **Реалізація:** точний порядок:
  `V1-069C -> V1-070 -> V1-071 -> V1-072 -> V1-073 -> V1-073E ->`
  `V1-073R -> V1-074`; graph може паралельно виконувати незалежні siblings.
- **Заборонено:** plaintext Go broker у production, legacy 16-bit frame,
  `spawn_remote(node_id, name)`, downgrade decoder, exactly-once execution claim
  або aggregate task, що приховує відсутній substrate.
- **V24:** `V1-001`, `V1-060`, `V1-069C`, `V1-070`, `V1-071`, `V1-072`,
  `V1-073`, `V1-073R`, `V1-074`, `V1-078`, `V1-087`, `V1-101T`.

## 69. `release_evidence_v1.md`

- **Джерело:** [release_evidence_v1.md](./release_evidence_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`tetra.release-evidence.v1`).
- **Роль:** evidence sets, raw capture, independent validation, invalidation,
  same-commit aggregation і claim levels.
- **Реалізація:** кожен subsystem producer зберігає raw outputs; independent
  verifier reopens bytes; aggregate приймає лише current clean commit.
- **Заборонено:** producer-authored PASS як sole verdict, dirty/stale evidence,
  synthetic report promotion або локальний успіх як final release.
- **V24:** architecture binding `V1-001`, terminal control-seal integration
  `V1-042S`; інші R7-R12 tasks використовують machine evidence contracts.

## 70. `release_publication_transaction_v1.md`

- **Джерело:** [release_publication_transaction_v1.md](./release_publication_transaction_v1.md).
- **Статус:** `ACTIVE_NORMATIVE` (`TD-013-P`).
- **Роль:** immutable RC/final transaction, tri-state A7, credential profiles,
  archives, OCI, signing, public projection, remote verification і handoff.
- **Реалізація:** schemas/validators -> pins -> Go producers -> prove/publish
  split -> rehearsal -> sealed RC -> A7-RC -> RC publish -> distinct final ->
  A7-FINAL -> final publish -> independent verification.
- **Заборонено:** tag-triggered authorization, long-lived shared signing key,
  delete-and-retry rollback, Docker daemon як canonical OCI producer або
  publication без exact A7 `GO` attempt.
- **V24:** `V1-001`, `V1-104`, `V1-115`, `V1-120`, `V1-121`, `V1-134`,
  `V1-135A`, `V1-135B`, `V1-143`, `V1-144A`, `V1-144B`, `V1-145`, `V1-146`.
- **Готовність:** зовнішні credentials/platform/legal inputs потрібні лише на
  реальній publish boundary; без них implementation може бути готовою, але
  release/publication не є завершеною.

## 7. Cross-contract gates, які не можна пропускати

### Compiler і Memory

1. Scalar ABI та source semantics.
2. TOBJ v8 RData й object-contract closure.
3. Memory language API та PLIR facts.
4. Повний memrt v2 provider.
5. Runtime-object trust і post-LTO boundary.
6. Kernel-to-memrt binding і terminal control seal.

### Surface

1. Content-addressed input capture.
2. DisplayList validation.
3. PreparedRasterPlan і SurfaceRenderDomain.
4. Persistent Kernel-owned workers.
5. Native/Web Host boundaries.
6. Text, accessibility та app-menu.
7. Actor integration.
8. Visual/performance/soak/evidence replay на clean commit.

### Actors

1. Typed source API й exact entry ABI.
2. TOBJ v8 program registry.
3. Slot/layout і executable stack lifecycle.
4. Bounded queues/mailboxes.
5. Structured scopes, relations і factories.
6. P68 direct dispatch і local kind-32 integration.
7. Wire serializers і broker substrate.
8. Trust bootstrap, Node Agent, membership, delivery й mTLS.
9. D24 dual-interpreter proof, remote lifecycle і aggregate evidence.

### Release

1. Same-source current-byte evidence.
2. Security/performance/supply-chain gates.
3. Unprivileged package construction.
4. Prove/publish separation.
5. RC A7 gate й independent verification.
6. Distinct final A7 gate, publication verification і maintenance handoff.

## 8. Умови завершення всієї архітектури

Архітектура Tetra v1 може вважатися реалізованою лише коли одночасно виконано:

1. усі 140 product tasks і 6 bootstrap tasks активного машинного графа мають
   правильні accepted outcomes;
2. немає missing, stale або substituted authority/input/output digest;
3. compiler, Memory, Kernel, Actors і Surface працюють разом у реальному
   end-to-end flow;
4. supported-target matrix відповідає contract truth;
5. усі negative, fuzz, integration, hardware, performance, soak, security і
   reproducibility gates пройдені;
6. packages побудовані герметично, а evidence independently verified;
7. RC/final publication виконана лише після відповідного зовнішнього A7 `GO`;
8. documentation, CLI, checked-in binary і release manifests відповідають
   тому самому clean commit.

До виконання всіх восьми пунктів дозволені лише локальні або інтеграційні
claims. Слова `complete`, `final`, `100%` або `released` заборонені.
