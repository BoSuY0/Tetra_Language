# Завершення акторів: журнал реалізації

Goal активний. Повна готовність акторів ще не підтверджена.

## Джерела вимог

- Активна authority generation: `product-orchestration-v27`.
- Маніфест: `docs/contracts/release/v1-authority-manifest.v27.json`.
- Задачі: `docs/contracts/release/v1-roadmap-task-graph.v27.json`.
- Профіль: `docs/contracts/actors/actor-runtime-profile.v1.json`.
- Межі заяв: `docs/contracts/actors/actor-capability-manifest.v1.json`.
- Інтегрований контракт: `docs/architecture/actor_runtime_integrated_v1.md`.

Цей журнал фіксує локальний прогрес. Він не замінює нормативний roadmap,
не переписує його evidence receipts і не надає задачу статусу DONE.
Документи, Go-моделі та згенеровані звіти самі по собі не доводять роботу runtime.

У поточному task graph є 45 задач у `actor-*` lanes. Обсяг Goal також включає
їхні необхідні залежності та actor-related integration поза цими lanes.
Implementation і release evidence мають окремі умови завершення.

## Послідовність

| Область | Roadmap tasks | Доказ завершення |
|---|---|---|
| Контракти та межі заяв | V1-060, V1-061 | Поточні нормативні джерела узгоджені. |
| Мова й ABI | V1-062A, V1-062R | Frontend, lowering і registry перевірені разом. |
| ActorSlot і ownership | V1-063A, V1-063B | Lifetime та cleanup усіх terminal paths. |
| Scheduler | V1-064Q, V1-064S | Виконуваний M:N runtime на узгодженому Kernel. |
| Mailbox | V1-065 | Bounded concurrent admission і resource accounting. |
| Structured concurrency | V1-066A–V1-066E | Scope, cancellation, timers та I/O campaign. |
| Supervision і завершення | V1-067, V1-068P, V1-068F, V1-068, V1-068T | Native докази. |
| Wire та broker substrate | V1-069A–V1-069C | Codec, decoder, mailbox та native broker. |
| Cluster і transport | V1-070–V1-073 | Membership, dedup/retry, backpressure та mTLS. |
| Remote entry | V1-073A–V1-073E, V1-073R | Conformance та executable semantic closure. |
| Deployment evidence | V1-074 | Перевірений package/deployment контракт. |
| Actor application integration | V1-075, V1-077–V1-080 | Реальні I/O та app/crash paths. |
| Benchmarks і adversarial | V1-081–V1-084, V1-084H | Campaign і hardware evidence. |
| Фінальне закриття | V1-085, V1-086 | Strict aggregate та clean release proof. |

Перед повним M:N і mailbox rewrite потрібні Kernel/substrate/memory залежності
з task graph, зокрема V1-041S, V1-041, V1-042 та V1-045. Ця таблиця стискає
навігацію; точні predecessor edges завжди беруться з чинного task graph.

Commit, publication, deployment, справжні credentials та hardware operations
потребують окремого дозволу. Відсутність такого дозволу не скасовує release gates
і не перетворює неперевірений результат на PASS.

## Фаза 1: зміцнення чинного native transport

Це виправлення поточної реалізації, а не завершення V1-069B або V1-072.
Перед зміною коду regression tests відтворили:

- ACT-02: втрачене перше повідомлення при частковому TCP frame;
- ACT-03: exit 0 замість очікування віддаленого повідомлення;
- ACT-04: 257-ме повідомлення за локальної місткості mailbox 256.

Реалізовано:

- Connection-owned буфер рівно одного frame та лічильник часткового читання.
- Неблокувальне читання з обробкою EINTR/EAGAIN і збереженням префікса.
- Закриття fd та очищення префікса після EOF/fatal read error.
- Idle poll для blocked actors, якщо main ще живий і немає logical deadlines.
- Збереження чинної межі завершення: idle child не утримує завершений main.
- Перевірки destination slot, live state, task cancellation, count і byte budget
  до allocation та mailbox mutation для вхідного повідомлення.
- Перевірки node/slot-count полів frame до mailbox access.
- Accounting backpressure і чинний node-down status при відмові admission.
- Layout report і перевірку розміщення bounded stream buffer.

Прямі native regression tests охоплюють усі 59 меж поділу 60-byte frame,
coalesced frames, delayed receive, EOF з префіксом і без нього, mailbox 255/256,
неіснуючі/завершені адресати, некоректні headers та завершення main.

Основні файли:

- `compiler/internal/actorsrt/actorsrt_core.go`
- `compiler/internal/actorsrt/network_stream.go`
- `compiler/internal/actorsrt/layout_report.go`
- `compiler/internal/actorsrt/actorsrt_suite_test.go`
- `cli/internal/actornet/runtime_transport_test.go`

Перевірено після змін:

- PASS: повні пакети `compiler/internal/actorsrt` та `cli/internal/actornet`.
- PASS: compiler slice `Actor|Mailbox|Distributed|SystemMessage|Supervision`.
- PASS: actorsafety, parallelrt, actorwire, ownership/actor_task,
  buildruntime/actors, actorcorev1, actorprod та actordist.
- PASS: `go test -race ./cli/internal/actornet`; це не race-proof native assembly.
- PASS: CLI bootstrap та всі 18 кроків `scripts/ci/test-all.sh --quick`.
- НЕ ПРОЙШОВ: `scripts/ci/test.sh` зупинився до широких Go-тестів на наявних
  порушеннях довжини рядків у v25–v27 roadmap artifacts та mutation tooling.
  Жоден файл цієї фази не зазначено серед порушень. Сторонні файли не змінено.

Логи цієї фази: `.cache/actors-goal-vozbu8x5/canonical-go.log` та
`.cache/actors-goal-vozbu8x5/quick/summary.json`. `--full` не запускався;
заява про repository-wide або production completion відсутня.

### Незакриті межі цієї фази

- Чинний wire не має admission NACK і повної destination generation/epoch.
- Handshake та outbound frame I/O перевірено у фазі 2 нижче. Це ще не delivery ACK.
- Typed mismatch ACT-01 потребує явного compiler/runtime error contract.
- Logical deadlines залишаються чинною моделлю, а не готовим Kernel TIMER.
- Новий idle wait не є M:N scheduler і не закриває structured cancellation.
- mTLS, повний serializer, delivery ACK/dedup та release campaigns ще не готові.

## Фаза 2: bounded handshake та outbound frame I/O

Перед змінами native regression tests відтворили відмову на часткових HELLO_ACK
і SPAWN_ACK, прийняття некоректних HELLO_ACK headers та необмежене очікування ACK.

Реалізовано:

- Один helper повного frame I/O з partial-progress cursor та абсолютним
  CLOCK_MONOTONIC deadline. Межа поточного legacy I/O — 5 секунд на операцію.
- EINTR та EAGAIN не обнуляють deadline. Socket I/O використовує MSG_DONTWAIT.
- Send використовує MSG_NOSIGNAL. Помилка або timeout зареєстрованого stream
  закриває connection, щоб наступний frame не продовжив обрізаний запис.
- HELLO, SPAWN та всі три send paths використовують цей helper.
- Nonblocking connect має окремий bounded poll та перевірку SO_ERROR.
- Некоректні порти відхиляються до створення connection.
- HELLO_ACK перевіряє version, source, destination, slot count та повний epoch.
  Epoch більше 16 біт відхиляється; він більше не обрізається маскою.
- Новий fd публікується після повної перевірки ACK. Успішна заміна закриває
  попередній fd і скидає старий stream prefix. Невдала заміна зберігає попередні
  connection, status і prefix.
- Socket створюється з CLOEXEC, щоб не передавати transport fd через exec.

Прямі native перевірки охоплюють fragmented ACK, malformed headers/epoch,
silent peer, partial progress без поновлення deadline, заповнену accept queue,
slow reader, RST для i32/tagged/typed send та обидві гілки заміни connection.
Повні actorsrt/actornet пакети та compiler actor slice пройшли. Також пройшли
`go test -race ./cli/internal/actornet` та всі 18 кроків quick gate, включно з
перебудовою CLI. Receipt: `.cache/actors-goal-vozbu8x5/quick-phase2/summary.json`.

Додаткові файли:

- `compiler/internal/actorsrt/network_frame_io.go`
- `cli/internal/actornet/runtime_handshake_test.go`
- `cli/internal/actornet/runtime_connect_linux_test.go`

Це реалізація в чинному runtime. Вона не закриває mTLS, повний wire-v2 codec,
correlation/demultiplexing control replies, delivery ACK/dedup, Kernel TIMER
чи scheduler-integrated asynchronous I/O. Partial outbound writes обробляються
кодом; детермінований syscall fault-injection для кожного short-write/EINTR
поєднання ще належить ширшій adversarial campaign.

## Фаза 3: фізична частина static ABI

Реалізовано частину V1-062A без підміни чинного runtime новим профілем:

- Окремі 16-byte ActorRef і Task із повною 64-bit generation. Некоректні slot,
  route, generation та довжина запису відхиляються. Task не приймає remote route.
- Generation не обрізається до 32 біт і не переходить через максимальне значення.
- Повна node/cluster/actor identity без process-local route index. Cluster parser
  приймає лише канонічний lowercase UUIDv4. Цей код не автентифікує peer.
- Усі 21 runtime symbol мають фіксований operation code та правильну сигнатуру:
  call-frame pointer і, лише для визначених операцій, два hidden Memory slots.
  `instant_after_ms` не отримує додаткового runtime entry.
- Таблиця 17 фізичних layouts: opaque handles, усі source-result headers,
  48-byte context frame без r15, 128-byte invocation frame та 256-byte call shape.
- Manifest `docs/contracts/actors/actor-static-abi.v1.json` звіряється з таблицею
  компілятора. П'ять SHA-256 перевіряють точні нормативні preimages, включно
  з final LF. Історичні literal digests усередині frozen blocks не переписано.
- TaskResultHeader має точний signed i32 value, перевірку legal terminal/flags,
  cancellation cause, reserved bytes, dynamic offset, descriptor alignment,
  overflow, повної довжини span та 8 MiB error-value bound.

RED-тести спочатку підтвердили відсутність цих API. Прямі byte-vector тести
охоплюють повні generation/epoch, signed i32 boundaries, zero-sized error,
переповнення, malformed headers і незмінність compiler-owned tables.
Два окремі decoder fuzz runs по 5 секунд пройшли; це bounded smoke evidence,
а не завершена adversarial campaign.

PASS: actor/task/ABI slice — 479 тестів у 112 пакетах.
PASS: повні runtimeabi packages з `-race` — 255 тестів у 4 пакетах.
PASS: усі 18 кроків quick gate, включно з новою перебудовою CLI.
Receipt: `.cache/actors-goal-vozbu8x5/quick-phase3/summary.json`.
Canonical Go gate повторно зупинився на сторонніх line-length порушеннях.
Після виправлення власного довгого рядка жоден файл цієї фази не є порушником.
Остаточний лог: `.cache/actors-goal-vozbu8x5/canonical-go-phase3-final.log`.

Ця фаза не завершує V1-062A. Source prelude, invariant phantom types, hidden
scope lifetime, affine result matching, entry-context diagnostics і весь
T4/TOBJ/LTO/link binding ще потребують реалізації. Static codec не доводить
runtime ownership, route authentication, context switching або Task execution.
Нові runtime entries не мають готової executable реалізації чи registry publication.

## Фаза 4: opaque prelude та invariant phantom types

Додано до семантичного компілятора `ActorRef<M>`, `ActorEntry<S,M>`,
`TaskEntry<P,E>` та `Instant`. Це окремий opaque type kind, а не alias legacy actor.
Кількість слотів — відповідно 2, 1, 1 та 1; кожен фізичний слот full-v1 має 8 байтів.

Реалізовано:

- Перевірку arity та існування phantom type, збереження module-qualified identity.
- Invariant type matching без взаємозаміни різних message types.
- Monomorphization для вкладених generic structs і generic functions.
- Виведення M з параметра `ActorRef<M>` без втрати message identity.
- Заборону повторного оголошення opaque names, включно з unused generic templates
  та generic parameters. `Task` і `TaskScope` зарезервовано; scope lifetime ще немає.
- Заборону конструювання, проєкції полів та integer assignment для opaque handles.
- Перевірку non-Sendable для opaque значення всередині enum, struct та optional.
- Phantom reference до enclosing struct не створює фізичного storage cycle.
- Fail-closed межу перед legacy lowering та incremental IR reuse.

Окремий allocation regression виявив одну allocation на кожен виклик actor symbol
lookup. Внутрішній lookup тепер використовує незмінну таблицю без allocation;
публічний accessor і далі повертає незалежну копію. Прямий allocation тест пройшов.

Після фінального уточнення compiler build guard пройшло 29 focused перевірок.
Після bootstrap реальний CLI `check` прийняв generic ActorRef-програму.
CLI `build` спочатку виявив ранню помилку `unknown type kind` у cache planning.
Guard перед цією стадією та окремий BuildFile regression тепер перевірені:
build повертає ACTV1099 і не створює executable. Це межа static-only підтримки.

Широкий запуск завершив 2303 перевірки, але external semantics package перевищив
стандартний Go timeout 10 хвилин. Це не зелений gate. Повторний запуск цього пакета
використовує нормативні 45 хвилин і повний JSON log, щоб не втратити діагностику
через обмеження розміру RTK log. Повторний запуск пройшов за 1300,223 секунди.
Його snapshot передує останньому guard перед cache planning; цей guard перевірено
окремими актуальними тестами. Лог:
`.cache/actors-goal-vozbu8x5/phase4-semantics-full.jsonl`.

Поточні повні internal semantics/lower/cache та runtimeabi tests також пройшли:
819 перевірок у 4 пакетах. Пройшли всі 18 quick checks після фінальних змін:
`.cache/actors-goal-vozbu8x5/quick-phase4/summary.json`.
Власні файли проходять line-length та diff whitespace checks. Наявна перешкода
canonical Go gate зі сторонніми line-length порушеннями залишається відкритою.

Нові типи поки доступні лише для static checking. Native виконання цих типів,
створення named entries, public result enums, scoped affinity та повне
T4/TOBJ/cache/link binding залишаються відкритими. Весь actor roadmap збережено.

## Фаза 5: типізовані результати та generic enum owners

Додано 13 compiler-owned result enums із розділу 4 language API. Збережено
повні type arguments у конструкторах, значеннях без payload та match patterns.
`ReceiveResult<Int>.received(42)` більше не трактується як relational expression.
Аргументи owner type та generic function call мають різні поля AST.

Реалізовано:

- Точні case sets, payload order та module-qualified type identity.
- Канонічні cancellation cause tags 1..7; нуль не є source cause.
- Вкладені generic types, inferred generic calls і незалежні specialization AST.
- Перевірку exhaustive matching для actor result statements та expressions.
  Guarded case не покриває весь варіант. Повний match коректно доводить return.
- Заборону стирання owner arguments при доступі до звичайного enum або variable.
- Заборону зайвих function type arguments у конструкторах enum cases.
- Збереження generic owners при форматуванні, включно з повторним форматуванням.
- Виправлення parser для bare Bool guards: case body більше не стає struct literal.
- Fail-closed build guard для result enums, навіть коли payload не містить ActorRef.

П'ять scope-dependent result enums зарезервовано. Їх використання поки повертає
ACTV1003, оскільки hidden lifetime ще не реалізовано. Це відкрита вимога,
а не допустима кінцева поведінка для повністю готового actor stack.

Прямі negative tests відтворили втрату generic owner, прийняття incomplete match
та ігнорування зайвих case function arguments. Окремо перевірено всі 13 enum
case sets проти очікувань із нормативного документа, без читання producer table.

Остаточний повний internal run пройшов 1148 перевірок у 5 пакетах.
Compiler/external semantics slice пройшов 550 перевірок. Логи:
`.cache/actors-goal-vozbu8x5/phase5-internal-final.jsonl` та
`.cache/actors-goal-vozbu8x5/phase5-regressions-final.jsonl`.
Усі 18 quick checks пройшли, включно з перебудовою CLI:
`.cache/actors-goal-vozbu8x5/quick-phase5/summary.json`.
Реальний CLI прийняв ReceiveResult-програму для `check` і відхилив `build`
з ACTV1099 без створення executable. Усі власні файли проходять whitespace
та line-length checks. Canonical Go gate знову зупинився на line-length
порушеннях у 13 файлах, кожен із яких byte-identical до початкового snapshot.
Лог: `.cache/actors-goal-vozbu8x5/canonical-go-phase5.log`.

Executable lowering, physical envelope marshaling, scope affinity, entries та
весь native full-v1 runtime залишаються відкритими. Roadmap status не змінено.

## Фаза 6: static clock API

Для створення ActorEntry/TaskEntry нормативні документи задають eligibility,
але не показують source spelling. Запитано вибір між typed named-function binding
та explicit constructor. Залежний синтаксис не обрано замість користувача.

Незалежно додано static checking для `monotonic_now() -> Instant` та
`instant_after_ms(delay: Int) -> Instant?` з effect `runtime`. Intrinsics додаються
до checked signatures лише при використанні. Звичайні програми та однойменний
локальний callback не отримують зайвих full-v1 types або ABI dependencies.

Перевірено argument count/type, заборону function type arguments, reserved
function names, generic inference, повний діапазон source i32 delay та fail-closed
межу перед legacy lowering. Приймання від'ємного delay доводить лише коректність
source type; повернення none без clock call ще має підтвердити native lowering.

PASS: 868 повних internal перевірок і 210 compiler/external semantics regressions.
PASS: усі 18 quick checks, fresh CLI check та build rejection ACTV1099 без output.
Логи: `.cache/actors-goal-vozbu8x5/phase6-clock-internal.jsonl`,
`.cache/actors-goal-vozbu8x5/phase6-clock-regressions.jsonl` та
`.cache/actors-goal-vozbu8x5/quick-phase6-clock/summary.json`.
Незмінну перешкоду canonical Go gate повторно звірено за SHA-256: усі 13
файлів-порушників відповідають початковому snapshot. Власні рядки та whitespace
перевірено. Native clock ABI, checked arithmetic і виконання ще не реалізовано.

Окремий CLI probe підтвердив наступну прогалину: `send_typed` відхиляє
`ActorRef<Int>` як legacy actor mismatch. Типізована передача з поверненням
`SendResult<M>` не залежить від вибору синтаксису створення entry.

## Фаза 7: типізоване надсилання та межа ownership

`send_typed` тепер розрізняє `ActorRef<M>` і legacy `actor`. Для повного типу
створюється окрема логічна сигнатура: адресат має два slots, повідомлення
передається через `consume`, результат має точний тип `SendResult<M>`.
В AST збережено operation code 5. Ідентичність повідомлення включає module
та generic specialization; compiler-owned symbol не можна оголосити у source.

Перевірено inferred та explicit message type, незмінність M, вкладені generic
типи, qualified calls і локальний callback з однойменним параметром.
Ліміт legacy enum у вісім slots не застосовується до нового API.
Перевірка SendableV1 відхиляє opaque handles, pointers та borrowed payloads,
включно зі структурою, яка містить borrowed slice. Runtime bounds, finite floats
та перевірка замкненості reachable island graph залишаються окремими вимогами.

Для `not_sent` та `delivery_indeterminate` збережено походження ownership.
Тести підтвердили передачу island у результат, заборону повторного drop,
повторного send і повторного використання owner у циклі. Owned slice consume
отримує release descriptor через звичайне локальне виведення контракту.
Borrow inspection більше не виконує consuming call повторно; спостереження
обмежено поточним statement та перевіреним owning SendResult.

Окремий negative test виявив обхід privacy boundary через новий internal symbol.
Виправлено: secret-tainted payload відхиляється і для нового send API.
Чинну перевірку legacy mailbox збережено.

PASS: 1171 internal test events у п'яти пакетах та 634 compiler/external
regressions. Після privacy fix повторно пройшли 432 internal semantics і safety
effects перевірки. Логи: `phase7-send-internal.jsonl`,
`phase7-send-regressions.jsonl`, `phase7-send-privacy-final.jsonl` у
`.cache/actors-goal-vozbu8x5/`. Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase7-send/summary.json`.
Fresh CLI приймає source check і відхиляє build через ACTV1099 без executable.
Whitespace та власні line lengths перевірено. 13 відомих файлів, які блокують
canonical Go gate, повторно звірено за SHA-256: вони незмінні від початку Goal.

Це статична частина API. Виконуваний send, cleanup усіх aggregate result leaves,
mailbox admission, remote ACK та delivery_indeterminate ще не доведено.
ACTV1099 залишається до повної реалізації ABI. Roadmap не позначено завершеним.

## Фаза 8: локальна передача права на звільнення allocation

Виправлено підтверджену помилку: slice, повернений через `not_sent` або
`delivery_indeterminate`, втрачав право на `drop`. Право власності тепер
переноситься для окремих доведених allocation leaves, включно зі вкладеними
struct, enum та optional. Сам тип `SendResult` не надає такого права.
Конструктор із borrowed view не стає власником allocation.

Явне присвоєння наявного aggregate новій локальній змінній переносить його
allocation leaves та забороняє повторне використання старого власника.
Проміжні змінні match лише спостерігають за наявними ownership paths.
Усунено обхід через ланцюжок aliases: повторне звільнення через інше ім'я
тепер відхиляється. Переприсвоєння змінної-джерела після move не змінює
власника вже перенесеного значення.

13 цільових тестів перевіряють чотири primitive slice types, обидва failure
варіанти, direct-call match, вкладені payloads, aliases, move, reassignment,
старий input, повторний drop, borrowed constructors та ownership join після if.

Повна перевірка пройшла: 993 internal semantics/lower/PLIR та 1239 external
semantics test events. Один наявний Unicode bidi exhaustive test пропущено;
так само було у попередньому повному запуску. External semantics завершився
за 1296 секунд. Лог: `.cache/actors-goal-vozbu8x5/phase8-allocation-final.jsonl`.
Додаткові 237 compiler/safety regressions пройшли:
`.cache/actors-goal-vozbu8x5/phase8-allocation-compiler.jsonl`.
Усі 18 quick checks пройшли, включно з fresh bootstrap:
`.cache/actors-goal-vozbu8x5/quick-phase8-allocation/summary.json`.
Fresh CLI приймає returned-slice probe; build відхиляється через ACTV1099
без executable. Власні line lengths та whitespace перевірено. 13 сторонніх
файлів, які блокують canonical Go gate, залишаються byte-identical до baseline.

Це локальний ownership slice. Aggregate release descriptors, повна підтримка
масивів, cleanup рядків, стабільність усіх constructor aliases при reassignment
та дублікати owning allocation усередині повідомлення ще потребують доказів.
Наявну native cleanup quarantine та ACTV1099 збережено.

Наступну прогалину підтверджено fresh CLI: якщо `send_typed` викликається
через звичайну named function, caller знову втрачає право на `drop` поверненого
slice. Probe: `.cache/actors-goal-vozbu8x5/phase9-returned-wrapper.tetra`.
Потрібен доведений міжфункційний ownership/release contract; надавати право
власності лише за назвою типу не можна. Roadmap та Goal залишаються активними.

## Фаза 9: release contract поверненого actor result

Виправлено втрату права на звільнення slice через named wrapper. Для actor
results із доведеними primitive allocation leaves тепер виводиться канонічний
release descriptor. Enum cleanup має guard активного варіанта; вкладені
struct, optional та array nodes зберігають структуру плану звільнення.
Цей descriptor поки є статичним контрактом, а не доказом native виконання.

Ідентичність descriptor залежить від перевіреного layout: типів, полів,
offsets, slots, variants та вкладених shapes. Source positions не входять
до ідентичності. Неправильний descriptor іншого типу відхиляється з ACTV1013.

Локальні named functions перевіряють ownership кожного return. Recursive
та generic wrappers зберігають контракт. Неактивний enum variant не вимагає
неіснуючого payload. Borrowed або недоведений owning return відхиляється.
Новий send також відхиляє aggregate input без доведеного allocation ownership.

Negative test виявив окремий обхід: однойменний callback отримував release
contract іншої named function. Виправлено прив'язку до реально перевіреного
статичного callee. Запис дійсний лише в поточному statement; dynamic callback
не може запозичити цей контракт. Наявну заборону owned consume через function
value без authenticated function-type release ABI збережено.

PASS: 11 цільових тестів, 1078 повних internal перевірок та 669
compiler/external semantics/safety regressions. Логи:
`.cache/actors-goal-vozbu8x5/phase9-release-internal-final.jsonl` та
`.cache/actors-goal-vozbu8x5/phase9-release-regressions.jsonl`.
Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase9-release/summary.json`.
Fresh CLI приймає named-wrapper probe; build повертає ACTV1099 без executable.
Gofmt, whitespace та власні line lengths перевірено. 13 сторонніх перешкод
canonical Go gate залишаються незмінними за SHA-256.

Новий derivation поки не охоплює String, island та unlisted runtime owners.
Їх точні cleanup contracts, native lowering, token bindings і повний цикл
життя залишаються відкритими. Static descriptor не скасовує cleanup quarantine.

Наступний fresh CLI probe підтвердив втрату ownership на вході допоміжної
функції: `consume SendResult<[]u8>` не надає її pattern bindings права на drop.
Probe: `.cache/actors-goal-vozbu8x5/phase10-consume-result.tetra`.
Потрібно завершити aggregate consume contracts із перевіркою caller authority.
Goal та всі actor roadmap вимоги залишаються активними.

## Фаза 10: consume actor results із allocation payload

Виправлено підтверджений дефект на вході допоміжної функції.
`consume SendResult<[]u8>` тепер передає право на звільнення payload;
pattern bindings у callee можуть виконати `drop`. Для підтриманих actor results
виводиться точний `ParamReleaseDescriptor`, який входить до спільного pool.
Imported signature мусить уже містити канонічний контракт. Відсутній або
підмінений контракт відхиляється з ACTV1014.

Caller перевіряє ownership живих allocation leaves до consume. Borrowed payload,
повторний consume, повторне використання через branch/loop та borrowed overwrite
не отримують authority. Named generic helper підтримується. Dynamic callback
не може використати контракт однойменної named function: для нього зберігається
вимога authenticated function-type release ABI.

Відомий неактивний enum variant не має живого payload. Ця guarded obligation
зберігається через local binding, тому `.sent` і обидва failure constructors
можна передати до consume helper без вимоги неіснуючих owners.

Окремий негативний probe виявив дублювання owner: два поля одного payload
посилалися на той самий slice, а callee отримував два незалежні cleanup leaves.
Додано перевірку канонічних source aliases перед owning return/send/consume.
Одночасно живі leaves не можуть звільняти одну allocation. Різні variants
того самого enum є взаємовиключними; variants різних полів не прирівнюються.
Probe `phase11-duplicate-owner.tetra` тепер відхиляється. Назва probe історична;
це виправлення входить до фази 10.

PASS: 1096 повних internal перевірок та 937 compiler/external semantics/safety
regressions. Остаточні логи:
`.cache/actors-goal-vozbu8x5/phase10-consume-internal-final.jsonl` та
`.cache/actors-goal-vozbu8x5/phase10-consume-regressions-final.jsonl`.
Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase10-consume-final/summary.json`.
Fresh CLI приймає consume helper, відхиляє duplicate-owner probe;
build залишається під ACTV1099 без executable. Gofmt, whitespace і власні
line lengths перевірено. Усі 13 сторонніх canonical Go blockers незмінні
за SHA-256; попередній доказ цієї перешкоди збережено.

Це статична перевірка cleanup contracts. Стабільна allocation identity при
переприсвоєнні source aliases, повні aggregate/state inputs, String/island
та інші runtime owners, function-value ABI й native cleanup залишаються
відкритими. Kernel, entry registry, scopes/tasks і захищений wire v2 також
не завершені. Roadmap не позначено виконаним. Goal активний.

## Фаза 11: старі aliases після переприсвоєння owner

Підтверджено й виправлено ще один дефект allocation authority. Якщо result
constructor зберігав slice з mutable owner, переприсвоєння owner дозволяло
старому result отримати authority нової allocation. Fresh CLI приймав такий
probe до виправлення. Після нього старий result відхиляється.

Перед overwrite compiler від'єднує aliases старої allocation від змінного
імені source. Вони отримують незмінний consumed identity, недоступний source
коду. Очищення стану нового значення не відновлює старі aliases. Вкладені
проєкції зберігають незалежність: overwrite одного поля не споживає сусіднє.
Facts проходять через snapshots, branch joins і loop analysis.
Self-assignment та використання replacement перевірено окремо.

PASS: 4 цільові тести, 1100 internal перевірок та 1286 розширених
compiler/external semantics/safety regressions, включно з Assign, Alias,
Overwrite, Slice, Optional, Memory та Resource. Логи:
`.cache/actors-goal-vozbu8x5/phase11-rebind-internal.jsonl` та
`.cache/actors-goal-vozbu8x5/phase11-rebind-regressions.jsonl`.
Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase11-rebind/summary.json`.
Fresh CLI відхиляє `phase11-reassigned-owner.tetra`, приймає попередній
consume-result probe і зберігає ACTV1099 для native build. Сторонні 13
canonical Go blockers незмінні. Gofmt, whitespace і власні line lengths пройшли.

Це статичне відстеження недійсних aliases, а не повна runtime token identity.
Наявне обмеження переприсвоєння вже consumed binding не змінено.
Native token sidecars, cleanup guards та aggregate lowering ще потребують
реалізації й виконуваних доказів.

Наступний підтверджений дефект: helper з `value: consume Box`, де Box містить
owned slice, не може передати value через `send_typed`. Fresh CLI повертає
ACTV1012 у `phase12-consume-message.tetra`. Потрібні точні consume contracts
для payload/state aggregates, перевірка caller ownership і відповідний
захист native lowering до завершення його реалізації. Goal активний.

## Фаза 12: consume складених actor payload

Виправлено ACTV1012 для helper із `value: consume Box`, коли Box містить
owned allocation slice. Канонічні consume descriptors тепер охоплюють
підтримані checked aggregate shapes, а не лише compiler actor results.
Caller мусить довести ownership і відсутність дубльованих живих owners.
Unqualified та borrowed input не отримують права на heap cleanup.

Перевірено named generic helper, struct field drop, enum variants і optional
present/none. Неактивні variants та none не вимагають неіснуючого owner.
Generated `.t4i` зберігає descriptor closure й aggregate cleanup quarantine;
imported consume приймає owning argument і відхиляє borrowed aggregate.

Розширені перевірки виявили й усунули дві регресії до завершення фази.
Surface Frame buffers мають окремий presenter/turn lifetime, тому їхні slice
fields не можна класифікувати як незалежні heap owners. Додано відсікання
за наявним Surface actor/task boundary contract. Для function-typed calls
збережено пріоритет точних borrowed-value diagnostics; після них і далі
діє вимога authenticated aggregate function-type release ABI.

PASS: 1108 internal перевірок і 1288 розширених compiler/external semantics/
safety regressions. Остаточні логи:
`.cache/actors-goal-vozbu8x5/phase12-payload-internal-final.jsonl` та
`.cache/actors-goal-vozbu8x5/phase12-payload-regressions-final.jsonl`.
Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase12-payload/summary.json`.
Fresh CLI приймає `phase12-consume-message.tetra`; native actor build
залишається під ACTV1099 без executable. 13 сторонніх canonical Go blockers
незмінні. Gofmt, whitespace та власні line lengths пройшли.

Native aggregate cleanup ще не завершено. `phase13-aggregate-cleanup.tetra`
проходить check, але build відхиляє consume Box без live release binding
для source constructor. Це підтверджена наступна ділянка роботи: PLIR має
перенести реальні leaf tokens у aggregate binding та довести їхній повний
cleanup lifecycle. Наявні quarantine markers не видалено. String/island
та інші окремі runtime owners також не отримали вигаданих контрактів.
Повна actor roadmap і Goal залишаються активними.

## Фаза 13: перенесення allocation tokens у PLIR aggregate

PLIR builder тепер зберігає точні source binding IDs під час named struct
construction. Перед consume він створює aggregate binding з тими самими
allocation references. Передавання ownership відкладено до consume: читання
початкових slices між construction і consume залишається допустимим.
Повторне використання імені для нового allocation не підміняє старий owner.

Додано перевірку відповідності кожного leaf token, descriptor, source input,
constructor origin і release operation. Named nested structs зберігають
походження полів через попередні constructors. Release paths мають канонічний
роздільник `/`; порядок tokens відповідає descriptor cleanup order.
Підроблені, дубльовані та неповні mappings відхиляються.

Це ще не дозвіл на native aggregate cleanup. Наявний authenticated quarantine
видаляє незавершений lifecycle і нові transfer metadata з вихідного PLIR.
Наступний native probe виявив окремий обхід: legacy backend без actor types
міг ігнорувати aggregate ownership lanes, якщо тіло не містило explicit drop.
Додано ACTV1098 перед executable lowering для aggregate consume contracts.
Explicit та implicit cleanup перевірені окремо; executable не створюється.
Actor ABI залишається під ACTV1099. Ці diagnostics є тимчасовою межею
незавершеної реалізації, а не виконанням вимоги native cleanup.

PASS: 1454 internal перевірки, включно з memory pipeline, physical ABI та
call ABI, і 1288 compiler/external semantics/safety regressions. Логи:
`.cache/actors-goal-vozbu8x5/phase13-aggregate-internal-final.jsonl` та
`.cache/actors-goal-vozbu8x5/phase13-aggregate-regressions-final.jsonl`.
Усі 18 quick checks пройшли; bootstrap оновив CLI:
`.cache/actors-goal-vozbu8x5/quick-phase13-aggregate/summary.json`.
Fresh CLI приймає обидва probes через check і відхиляє native builds через
ACTV1098 та ACTV1099 відповідно, без executable. Gofmt, diff whitespace та
власні line lengths пройшли. 13 сторонніх canonical Go blockers незмінні;
повний canonical gate ще не зелений. Порівняння з початковими hashes
показує лише 18 дозволених змінених initial files; сторонню роботу збережено.

Відкрито: conditional enum/optional/array claims, прямі constructors із calls,
aggregate projections і переміщення, partial field drop, native token lanes,
повний cleanup усіх control-flow paths. Поточний struct claim підтримує лише
точно доведені unconditional allocation leaves. Повна roadmap залишається
активною; жодне runtime acceptance не закрито цими статичними доказами.

## Фаза 14: native передавання aggregate metadata між функціями

Додано передавання всіх leaf authority tokens і живих drop-state words для
одного canonical aggregate consume argument. Lowering прив'язує аргумент до
точного release binding, checked callee signature та спільного descriptor.
Він перевіряє повне покриття фізичних lanes до емісії інструкцій. Неповні,
дубльовані або невідповідні metadata відхиляються без часткової емісії.

Canonical release plan тепер допускає цей composite call consume. Остаточний
IR verifier перевіряє callee, кількість фізичних slots і точну послідовність
завантажень source token/state locals перед викликом. Передавання не створює
нового allocation owner та не замінює живий drop state константою «все живе».

Тести проходять через звичайний `lowerExpr`, а не підставлений IRCall.
Native Linux x64 probe компілює, лінкує і запускає цю forwarding-функцію.
Сім окремих перевірок підтверджують збереження всіх 64 біт кожного з чотирьох
value slots, двох authority slots та state word. Використані numeric sentinels
не звільняються і не розіменовуються; цей probe доводить transport, не cleanup.
Негативні перевірки відхиляють підміну token/state loads, callee, slot count,
descriptor, argument та повторну емісію одного consume plan.

PASS: 1227 internal перевірок у відповідних lower/PLIR/plan/ABI/memory pipeline
та native backend пакетах:
`.cache/actors-goal-vozbu8x5/phase14-call-internal-final.jsonl`.
Також пройшли 1288 compiler/external semantics/safety regressions:
`.cache/actors-goal-vozbu8x5/phase14-call-regressions-final.jsonl`.
Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase14-call/summary.json`.
Fresh CLI зберігає успішний check та ACTV1098/ACTV1099 на відповідних native
probes без executable. Gofmt, whitespace і власні line lengths пройшли.
20 initial files змінено в межах Goal; 13 сторонніх canonical blockers незмінні.
Перший ширший запуск `backend/...` окремо виявив збій незміненого browser test:
`TestBrowserSurfaceHostV2ConsumesCanonicalDisplayListAfterControlledWebGPUPromotion`
не дочекався Chromium CDP за 5 секунд. Причину не встановлено; весь browser
gate не вважається пройденим. Цей результат збережено в
`.cache/actors-goal-vozbu8x5/phase14-call-internal.jsonl`.

Залишаються відкритими source constructor claims у native lowering, створення
packed state для constant flags, кілька consume arguments, partial field drop,
cleanup інших control-flow paths і повна інтеграція pipeline. ACTV1098,
ACTV1099 та authenticated aggregate quarantine не знято. Повна actor roadmap
і Goal залишаються активними.

## Фаза 15: канонічні біти cleanup state та повні u64 constants

Виявлено й виправлено дефект попереднього forwarding: однаковий descriptor
не гарантував однакового значення бітів source word. Переставлені BitIndex
проходили перевірку й могли змінити те, які fields потрібно звільнити.
Новий regression спочатку відтворив прийняття такої підміни. Тепер dynamic
word можна передати лише за канонічного порядку `(ValuePath, FlagID)` та
точних WordIndex/BitIndex. Несумісні words потребують явного перепакування.

Додано пакування доведених AlwaysSet/AlwaysClear flags у слова по 64 біти.
Неактивні leaves залишаються нульовими; padding bits не стають живими.
Перевірено межі 31/32/33, 63/64/65 та 127/128/129 flags. Різні source words,
дублікати та змішані dynamic/constant bits одного word не приймаються без
окремого доведеного перепакування. Порядок вхідних flags не змінюється.

Наявний IRConstI32 не міг сформувати bits 32..63. Додано внутрішній IRConstU64
з окремим ImmU64 та прямою native x64 емісією повних 64 біт. Наявні opcode IDs
не змінено. Stack verifier і явна класифікація budget охоплюють новий constant.
Optimizer dump, evidence hash та symbolic translation proof зберігають усі
біти; підміна лише старших бітів відхиляється. Зареєстровані optimization
passes не скорочують слово до i32.

Native тести перевіряють кожний із 64 біт незалежним i32 oracle для семи
значень, включно з bit 63, all-ones і змішаною маскою. Кожен probe запускається
зі звичайним та release-optimized codegen. Попередній forwarding probe також
переведено на справжні u64 constants: він більше не читає numeric sentinels
через raw memory API. У production packing немає додаткового memory read,
heap allocation чи обходу budget instrumentation.

PASS: 1869 internal перевірок у 15 test packages:
`.cache/actors-goal-vozbu8x5/phase15-state-internal-current.jsonl`.
Також пройшли 1363 compiler/external semantics/safety regressions, включно
з доданою вибіркою IR/ABI/Translation/Optimizer:
`.cache/actors-goal-vozbu8x5/phase15-state-regressions-final.jsonl`.
Усі 18 quick checks пройшли:
`.cache/actors-goal-vozbu8x5/quick-phase15-state/summary.json`.
Fresh CLI приймає обидва source probes через check і зберігає ACTV1098/ACTV1099
на native builds без executable. 26 initial files змінено в межах Goal;
13 сторонніх canonical Go blockers незмінні. Gofmt і diff whitespace пройшли.
Це не завершення constructor cleanup: native aggregate produce/transfer,
partial field drops і всі control-flow paths залишаються відкритими.
ACTV1098/ACTV1099 та authenticated aggregate quarantine збережено.

## Фаза 16: native перенесення tokens із constructor до consume

Native lowering тепер переносить доведені source allocation tokens до named
struct binding перед consume. Він повторно використовує PLIR перевірку
constructor provenance, зіставляє release actions за ActionID та відхиляє
підміну source/target locals. Передавання не створює нової allocation authority.
Hidden parameter slots враховано під час визначення local для struct data.

IR verifier перевіряє повну послідовність перенесення tokens безпосередньо
перед metadata та call. Підміна, дублювання, пропуск produce або перенесення
групи після consume відхиляються. Argument і call можуть мати різні source
positions: окремий regression підтверджує коректне зіставлення за ActionID.

Прямий тест використовує вручну побудований canonical PLIR/release plan та
справжній lowerExpr для constructor і call. 14 native виконань у звичайному
та release-optimized backend режимах підтверджують чотири data slots, два
успадковані 64-bit tokens і state word. Sentinels не розіменовуються та не
звільняються: це доказ передавання, ще не доказ heap cleanup.

PASS: 20 focused перевірок, 1663 internal перевірки та 1363 compiler/external
semantics/safety regressions. Логи: `phase16-claim-source-positions.jsonl`,
`phase16-claim-internal.jsonl`, `phase16-claim-regressions.jsonl` у task cache
`.cache/actors-goal-vozbu8x5/`. Усі 18 quick checks пройшли; bootstrap оновив
CLI. Fresh CLI приймає обидва попередні source probes через check та зберігає
ACTV1098/ACTV1099 на build без executable. Gofmt і diff whitespace пройшли.
26 initial files змінено в межах Goal; 13 сторонніх canonical blockers незмінні.

Залишаються відкритими actual allocator-backed cleanup, partial field drops,
local/return/CFG lifecycle, conditional aggregates та повна source pipeline
інтеграція. Потрібен прямий regression для IR optimization із claim metadata;
backend ReleaseOptimize не доводить збереження metadata всіма IR passes.
Authenticated quarantine і обидва guards залишено. Browser CDP failure з
фази 14 досі не пояснено. Повна actor roadmap та Goal залишаються активними.

## Фаза 17: ownership metadata під час IR optimization

Прямий regression відтворив втрату ownership: basic-scalar видаляв claim
loads/stores, inline-small-pure видаляв consume call, а mem2reg прибирав
produce store для одного leaf. Окремі probes показали видалення authority
на return та store, який використовувався лише через hidden token metadata.

Додано спільну ознаку lifecycle instructions незалежно від machine opcode.
Copy propagation і dead-store elimination зберігають ці instructions та
враховують implicit token reads. Mem2reg зберігає authority locals. Inlining
не переносить consume call або callee з entry/return authority без окремого
release-plan rewrite. Звичайна scalar optimization навколо claim працює;
тест підтверджує constant folding у тій самій функції.

Translation validation раніше приймала підміну transfer/produce/consume
metadata і token local без зміни scalar результату. Тепер вона порівнює
впорядковані lifecycle events та entry authority. Evidence hash включає ці
дані. Тести охоплюють кожне поле чотирьох release-plan references.
Optimizer snapshot тепер копіює OwnedParams та instruction byte slices;
відтворений обхід через shared OwnedParams більше не проходить.

PASS: 68 focused перевірок, 1030 internal lower/opt/validation перевірок,
1363 compiler/external semantics/safety regressions та ще 335 internal
semantics перевірок. Усі 18 quick checks пройшли. Логи у task cache:
`phase17-opt-focused-final.jsonl`, `phase17-opt-internal-current.jsonl`,
`phase17-opt-regressions.jsonl`, `phase17-opt-external.jsonl` та
`quick-phase17-opt/summary.json`. Перший regression command також містив
помилковий шлях `compiler/internal/safety`; цей package не існує. Правильний
`compiler/tests/safety` перевірено окремо, успішно. Частковий log не подано
як успішний повний command.

Fresh CLI зберігає check PASS та ACTV1098/ACTV1099 на попередніх probes,
без executable. Gofmt, diff whitespace та власні line lengths пройшли.
26 initial files змінено в межах Goal; 13 сторонніх canonical blockers незмінні.

Це ще не повний proof для всіх ownership-sensitive optimizations. Порівняння
events не доводить CFG equivalence або незмінність кожного неанотованого
metadata input. Native source integration має зберігати перевірку повного
claim/call group після optimization. Actual allocator-backed cleanup,
partial field drops та всі local/return/CFG paths залишаються відкритими.
ACTV1098/ACTV1099 і authenticated quarantine не знято. Goal та roadmap активні.

## Фаза 18: native aggregate cleanup зі справжніми allocations

Native probe тепер виконує повний ланцюг: Memory Runtime v2 allocation,
constructor claim, consume call, guarded cleanup у callee та shutdown.
Tokens створює справжній allocator; numeric sentinels більше не замінюють
allocation authority у цьому probe. Canonical entry binding і release plan
побудовані вручну та finalized; це ще не доказ повної source compilation.

Виявлено й виправлено backend розрив: lower зберігав parent `children` plan
на кожному allocation leaf, але x64 backend приймав лише root allocation
plans. Тепер backend приймає drop projection з окремим leaf path/descriptor
та зберігає початковий parent plan. Неповні й суперечливі projections
відхиляються. Належність leaf до parent доводить canonical lower verifier.

Другий regression показав, що заміна guard bit проходила lower verifier.
Тепер він перевіряє всю emitted guard/load/drop/finish послідовність.
Підміна state local, bit, branch target, пропуск guard та дублювання
cleanup відхиляються. Перевірка кількості drop instructions не замінює
цей структурний доказ.

14 native виконань у звичайному та release-optimized backend режимах:
6 успішних випадків для sizes `(0,0)`, `(1,4097)`, `(65536,17)`;
4 negative виконання з навмисно пропущеним leaf cleanup; 4 виконання
з poisoned pointer/token у неактивному leaf. Успішний shutdown перевіряє
нуль live allocations. Пропуск будь-якого leaf робить цей результат
негативним, тому oracle дійсно виявляє leak. Inactive guards не звертаються
до poisoned leaf, а активна allocation повністю звільняється.

PASS: 1460 internal перевірок lower/opt/validation/x64 backend/Memory Runtime,
1363 compiler/external semantics/safety regressions та всі 18 quick checks.
Логи: `phase18-cleanup-internal.jsonl`, `phase18-cleanup-regressions.jsonl`
і `quick-phase18-cleanup/summary.json` у `.cache/actors-goal-vozbu8x5/`.
Fresh CLI зберігає check PASS та ACTV1098/ACTV1099 на source probes без
executable. Gofmt, diff whitespace і власні line lengths пройшли.
27 initial files змінено в межах Goal; новий файл серед них — backend
`memory_v2.go`, перевірений за initial hash перед зміною. 13 сторонніх
canonical blockers незмінні.

Залишаються відкритими explicit partial field drop зі зміною live state,
local/return/CFG lifecycle, conditional aggregate construction та повна
source pipeline інтеграція, включно з остаточною перевіркою після optimization.
Native probe не знімає authenticated quarantine або ACTV1098/ACTV1099.
Повна actor roadmap і Goal залишаються активними; full gate ще не зелений.

## Фаза 19: зміна live state під час native cleanup

Новий native probe показав, що після звільнення обох allocations callee
залишав їхні live bits установленими. Тепер cleanup очищує leaf-specific
bit перед звільненням відповідного leaf. Shared guards зберігаються до кінця
групи, щоб не пропустити sibling cleanup. Shared і nested state додатково
очищується після групи навіть тоді, коли останній leaf був неактивний.

Додано внутрішній `IRClearBitI64`: один u64 входить, той самий u64 з одним
очищеним бітом виходить. x64 використовує `btr rax, imm8`; indices поза
0–63 та несумісні register slots відхиляються. Старі opcode IDs збережено.
Stack verifier, optimizer dump і translation evidence враховують операцію.
Translation validation відхиляє підміну номера біта.

24 native виконання перевіряють кожен output bit для трьох різних слів та
indices 0, 31, 32, 63 у двох backend режимах. Окремі 2 native виконання
перевіряють нульовий live state після справжнього allocation cleanup.
Попередні allocator/leak/inactive-leaf probes також пройшли. Static source
перевірки підтверджують, що після drop одного поля sibling зберігає authority,
а повторний drop, typed send та consume wrapper відхиляють consumed leaf.

PASS: 45 focused перевірок, 2122 internal перевірки та 1363 compiler/external
semantics/safety regressions. Усі 18 quick checks пройшли. Логи у task cache:
`phase19-state-focused.jsonl`, `phase19-state-internal.jsonl`,
`phase19-state-regressions.jsonl`, `quick-phase19-state/summary.json`.
Останнє уточнення diagnostic assertions перевірено окремим успішним запуском
5 source tests. Fresh CLI зберігає check PASS та ACTV1098/ACTV1099 без binary.

Під час цієї фази в checkout з'явилася зміна, яку ця задача не робила:
`compiler/internal/buildruntime/memrt/linux_x64_v2_span.go` та новий
`linux_x64_v2_zero_reuse_linux_amd64_test.go` поруч із ним. Обидва збережено.
Span source змінився до запуску internal gate; його hash залишався стабільним
після перевірок. Initial hash audit тепер показує 28 змінених initial files:
27 попередніх Goal files та цей окремий span file. 13 сторонніх canonical
blockers незмінні. Gofmt, diff whitespace та власні line lengths пройшли.

Explicit partial field drop ще не підключено наскрізно. PLIR ReleaseUseV1 і
Allocation ReleasePlanV1 поки описують цілий binding; потрібен перевірний
leaf scope від source operation через memory facts і plan до lowering.
Поточна зміна завершує state mutation у whole-value cleanup, а не цю
наскрізну вимогу. Повна roadmap і Goal активні; guards/quarantine залишено.

## Фаза 20: точний scope часткового drop поля

Додано leaf scope до PLIR release use, memory facts, allocation release plan
та native IR reference. План зберігає authority цілого aggregate, але конкретна
операція звільняє лише перевірений allocation leaf. Перевіряються source path,
descriptor, token і окремий initialized flag. Scope входить до plan digest;
навіть повторно підписаний план не може розширити leaf drop до whole-value drop.

Source derivation тепер створює initialized flags для allocation fields у
named structs, включно з nested structs. Раніше справжній source binding
не мав цих flags, тому частковий drop не міг зберігати стан sibling cleanup.
PLIR залишає parent binding активним до cleanup. Duplicate leaf drop, consume
частково звільненого aggregate, явний whole-value drop після partial drop та
відсутній terminal cleanup відхиляються.

Native lowering обробляє справжній DropStmt з field projection для entry
aggregate binding. Воно очищує лише відповідний leaf bit перед звільненням.
Шість native виконань перевіряють first, second та обидва explicit drops у
двох backend режимах. Незалежна перевірка стану перед root cleanup підтверджує,
що sibling bit збережено. Після cleanup стан нульовий, а Memory Runtime
shutdown підтверджує відсутність live allocations. Ці native fixtures ще
використовують вручну побудовані plans; це не доказ повної source compilation.

Internal gate: 2669 PASS у 19 packages; чотири AVX512 hardware tests пропущено.
Лог: `.cache/actors-goal-vozbu8x5/phase20-partial-internal.jsonl`.
Розширений запуск compiler/semantics/safety без попереднього name filter
не пройшов: 2814 test events PASS, два пов'язані сценарії island-view aggregate
transfer через inout дали ownership diagnostic. Native parent test теж FAIL.
Semantics package додатково досяг default timeout 10 хвилин у surface tests.
Лог: `.cache/actors-goal-vozbu8x5/phase20-partial-regressions.jsonl`.
Ці результати не є green regression gate. Наступний повний запуск потребує
відповідного timeout; попередні 1363 regressions були відфільтрованим набором.
Окремий Go overlay повернув лише source descriptor derivation до стану без
нових leaf guards. Обидва island/inout сценарії дали ту саму помилку. Отже,
нові initialized flags не усувають і не спричиняють цей ownership defect.
Лог: `.cache/actors-goal-vozbu8x5/phase20-inout-counterfactual.jsonl`.

Усі 18 quick checks пройшли; CLI перебудовано. Fresh source probe проходить
check, а build зберігає ACTV1098. Actor probe зберігає ACTV1099. Обидва build
відхилено без executable. Quick summary:
`.cache/actors-goal-vozbu8x5/quick-phase20-partial/summary.json`.

Сторонні зміни у Memory Runtime та memory specification збережено. Поточний
initial-file audit: 32 Goal files та 7 окремих змінених files. Усі 13 попередніх
сторонніх canonical line-length blockers залишилися незмінними.

Пріоритет продовження: узгодити aggregate consume cleanup з existing island
view/inout transfer contract без перетворення borrowed views на owned allocations.
Потім підключити перевірені aggregate plans до source compiler і остаточної
перевірки після optimization. Local, return, CFG, reinitialization та variant
lifecycle ще відкриті. ACTV1098/ACTV1099 і authenticated quarantine збережено.
Повна actor roadmap та Goal залишаються активними.

## Фаза 21: source cleanup та остаточна перевірка після optimizer

Новий ізольований source probe проходить parser, semantics, PLIR, memory facts,
allocation planning і lowering без вручну заданих plans або bindings. Лише
в тесті знято aggregate quarantine, щоб перевірити незавершену інтеграцію.
Production guards та quarantine залишено. Runtime harness лише виконує
init/attach/detach/shutdown; allocations і cleanup походять із source program.

Probe виявив дві помилки. Cleanup planner залишав старі leaf bindings після
передачі ownership у struct, що створювало повторний terminal cleanup. Тепер
planner враховує точні binding births у перевіреному aggregate claim перед
consume call. Він зберігає frame indexes і не зачіпає новий binding під тим
самим source name. Claims індексуються один раз, а branch state копіюється
незалежно. Друга помилка: однаковий guard ID у різних fields дублювався у
descriptor fact. Тепер fact містить множину guard IDs, а окремі scoped flags
залишаються в binding. Allocator verifier використовує таку саму проєкцію.

Вісім native виконань перевіряють cleanup без explicit drop, drop першого,
другого та обох fields у двох backend режимах. Справжній Memory Runtime
завершується без live allocations. Це source-to-native probe за production
guard, а не дозвіл на production aggregate compilation або готовність акторів.

Додано `ProgramResult.VerifyCanonicalReleaseV1`. Memory Runtime v2 build
обов'язково викликає його після optimization, у тому числі для вже optimized
IR. Перевірка прив'язує physical ABI, наявність functions, порядок і вміст
authority events та точні claim/call/cleanup groups до lowering proof.
Вона відхиляє новий ownership call без plan і не ділить mutable byte slices
зі змінюваним IR. Ця перевірка не є повним доказом CFG equivalence.

Новий gate виявив зайвий length temporary у canonical slice drop після scalar
optimization. Named drop тепер завантажує лише доведений pointer. Copy propagation
і mem2reg зберігають його source-bound local разом із token locals. Native
Memory Runtime v2 tests для u8/u16/i32 проходять у двох режимах. Реалізація
zeroing у Memory Runtime належить окремій роботі та збережена без змін.

Broad check: 1474 internal test events PASS у 9 packages; compiler package має
1289 PASS і той самий FAIL у island-view aggregate/inout scenario та його
parent test. Нових compiler failures немає. Після уточнення snapshot ownership
пройшли 109 focused tests. Логи у task cache: `phase21-source-final.jsonl` та
`phase21-source-focused-final.jsonl`. Повний regression gate не зелений.
Quick wrapper пройшов перші 9 кроків, включно з bootstrap, і зупинився на
formatter check у examples/lib. Кроки 11–18 не виконано. Ці source files не
змінювалися в межах фази 21; причина formatting drift окремо не встановлена.
Лог: `quick-phase21-source/summary.json`. Fresh CLI зберігає source check PASS
та ACTV1098/ACTV1099 без executable. Gofmt власних Go files і diff check PASS.
У checkout збережено сторонні Memory Runtime та morph changes; останній
initial-file audit: 33 Goal files і 13 окремих files. 13 попередніх сторонніх
canonical line-length blockers залишилися незмінними.

Island-view/inout сумісність не виправлено небезпечним обходом consume proof.
Physical ABI вже описує inout metadata, але native entry/return transport і
ownership writeback потребують завершення. Source admission, CFG, reinitialization,
повний actor runtime та distribution залишаються відкритими. Goal активний.

## Фаза 22: optimizer pipeline та захист від обходу cleanup

Ізольований source probe тепер проходить справжній optimizer manager із
memory snapshot та застосуванням optimization delta. Перевірено кожен із
шести зареєстрованих passes окремо та весь pipeline для чотирьох варіантів
cleanup. Після повного pipeline виконано вісім native перевірок у двох
backend режимах. Runtime shutdown підтверджує відсутність live allocations.
Публічний source build досі обмежений ACTV1098/ACTV1099: тестовий probe
знімає aggregate quarantine лише всередині тесту.

Знайдено і виправлено прогалину в остаточному verifier: ранній return міг
обійти cleanup, зберігши всі annotated authority events у недосяжному коді.
Тепер source-bound proof також фіксує labels, jumps та returns і їхні позиції
відносно authority events. Додані негативні тести з раннім return і jump
мають коректну scalar stack structure, але verifier відхиляє обхід cleanup.
Це консервативне збереження структури переходів. Воно не є загальним доказом
CFG equivalence і не дозволяє довільно переписувати lifecycle control flow.

Пройшли 47 focused source tests. Повні lower/opt/validation packages мають
1127 PASS test events. Повний compiler package має 1289 PASS і той самий
island-view aggregate/inout FAIL разом із parent test. Логи:
`.cache/actors-goal-vozbu8x5/phase22-flow-focused.jsonl` та
`.cache/actors-goal-vozbu8x5/phase22-flow-final.jsonl`.

Quick gate із `--keep-going` виконав усі 18 checks: 17 PASS, formatter check
знову FAIL на тих самих семи examples/lib files. Вони не змінювались у цій
фазі. Bootstrap та host smoke пройшли. Summary:
`.cache/actors-goal-vozbu8x5/quick-phase22-flow/summary.json`.
13 попередніх сторонніх canonical line-length blockers залишилися незмінними.
Сторонні зміни physical ABI, memory runtime та semantics tests збережено.

Source admission, incremental reuse з повним source-bound proof, inout
ownership writeback, решта actor runtime та distributed actor contracts
залишаються відкритими. Roadmap не позначено завершеним. Goal активний.

## Фаза 23: source-bound перевірка incremental reuse

Підтверджено помилку повторного використання aggregate IR: усі чотири коректні
source сценарії відхилялися з `owned param count mismatch`. Новий canonical
verifier ще не мав entry locals та cleanup groups, які створює lowering.

Тепер для release-bearing functions incremental path відтворює lowering proof
із поточних source та plan. Після цього він перевіряє cached physical ABI,
authority events, control flow і cleanup groups. Cached IR не є доказом власної
коректності. Функції без release lifecycle зберігають попередній швидкий шлях.
Ціна цього рішення: release-bearing function повторно проходить lowering для
побудови proof, хоча перевірений optimized IR залишається в результаті.

Додано прямі native перевірки cache reuse для чотирьох cleanup bodies до та
після optimizer, у двох backend режимах. Перевірено, що optimizer справді
згортає окремий scalar вираз `3 - 3`, а cache reuse зберігає цю оптимізацію.
Усі native cache probes завершилися без live allocations. Негативні тести
перевіряють точні причини відмови для зміненого guard, раннього return та
невідповідності cached cleanup поточному source.

Пройшли 56 focused source tests і 1136 tests у повних lower/opt/validation
packages. Повний compiler package має 1289 PASS та незмінний island-view/inout
FAIL із parent test. Після уточнення негативних перевірок пройшли всі 9
incremental tests. Логи: `phase23-incremental-focused-final.jsonl`,
`phase23-incremental-final.jsonl`, `phase23-incremental-rejection-final.jsonl`
у `.cache/actors-goal-vozbu8x5/`.

Quick gate виконав усі 18 checks: 17 PASS, той самий formatter FAIL на семи
examples/lib files. Bootstrap і host smoke пройшли. Summary:
`.cache/actors-goal-vozbu8x5/quick-phase23-incremental/summary.json`.
13 попередніх canonical line-length blockers незмінні. Сторонні зміни
збережено; initial-file audit досі має 33 Goal files та 15 окремих files.

Production aggregate admission і решта акторного стека ще не завершені.
ACTV1098/ACTV1099 та semantic quarantine збережено. Наступний обов'язковий
крок — підключити доведений source path до публічного compiler build без
тестового зняття quarantine. Goal і весь actor roadmap залишаються активними.

## Фаза 24: aggregate cleanup через публічний compiler build

Перевірений source path підключено до звичайної збірки:
`tetra build --target=linux-x64 --memory-runtime-v2`. Раніше цей шлях існував
лише в ізольованому тесті. Тепер перевірки використовують реальні
`CheckWorldOpt`, `LowerPlannedProgram` та incremental lowering без ручного
видалення semantic quarantine.

Додано окремий режим semantic admission для canonical memory lowering.
Він зберігає перевірки ownership і допускає підтримані прямолінійні
конструкції named structs, передачу в consume call та cleanup параметрів.
Перевіряється весь ланцюжок локальних callees. Caller не втрачає quarantine,
якщо callee ще не має виконуваного lifecycle. Непідтримані CFG, short-circuit
expressions, local destruction, reinitialization, exceptional exits та інші
відкриті форми не отримують автоматичного дозволу. Legacy ABI зберігає
ACTV1098, а actor types — ACTV1099 навіть у canonical memory mode.

Публічні native tests виявили відсутню прив'язку allocation leaves для inline
nested struct. PLIR тепер спочатку записує точний child constructor origin,
а потім приєднує його до parent constructor. Початкові leaf binding snapshots
збережено. Перевірка provenance охоплює named та inline nested constructors.

Пройшли 22 native виконання через публічний build API: чотири cleanup bodies
та сім додаткових форм, кожна з optimization on/off. Додаткові форми включають
переставлені fields, scalar fields і literals, mutable declaration без rebind,
consume forwarding та named/inline nested structs. Source optimizer/cache
probes також більше не знімають quarantine вручну. Fresh CLI збирає і запускає
попередній aggregate probe з кодом завершення 0. Без memory-v2 flag той самий
source отримує ACTV1098; actor probe із flag отримує ACTV1099. Заборонені
збірки не створюють executable.

Перша широка перевірка дала PASS для всіх семи internal packages; compiler
package мав лише відомий island-view/inout FAIL. Після розширення source cases
повні lower/plir packages мають 678/168 PASS tests, compiler — 1318 PASS та
той самий inout FAIL із parent test. Під час окремих змін raw-memory tests
з'явились додаткові semantics failures. Останній запуск має 429 PASS та
FAIL у `TestMemoryRawV1RejectsBorrowAfterOwnerConsumption` і двох його cases.
Цей файл не змінювався в межах Goal. Raw-memory failures не позначено виправленими.
Логи: `phase24-admission-final.jsonl`, `phase24-admission-final-complete.jsonl`
та `phase24-semantics-current.jsonl` у task cache.

Останній quick gate виконав усі 18 checks: 17 PASS та незмінний formatter FAIL
на семи examples/lib files. Bootstrap і host smoke пройшли. Summary:
`.cache/actors-goal-vozbu8x5/quick-phase24-admission-final/summary.json`.
13 попередніх canonical line-length blockers залишаються незмінними.
Сторонні зміни збережено, включно з новим raw-memory guard у
`compiler/internal/lower/lower_expressions.go`.

Це готовий public build path для описаних aggregate source forms, а не
завершення всіх actors. Local/return/variant lifecycle, reinitialization,
inout metadata writeback, actor runtime та distribution ще потребують роботи.
Повний roadmap і Goal залишаються активними.

## Фаза 25: автоматичне очищення локальних owned aggregates

Canonical memory build тепер очищує локальний named struct, який не передається
далі. Semantic admission записує descriptors лише для коренів із доведеними
owned allocation leaves. Borrowed або змішані корені такого дозволу не отримують.
Descriptor closure створюється навіть без consume parameter у програмі.

Перед return PLIR прив'язує локальні корені до точних початкових allocation
bindings. Він відхиляє відсутній origin, descriptor або materialized cleanup,
а також спільну allocation authority різних коренів. Cleanup planner прибирає
лише передані leaf births, зберігає інші allocations і не змінює frame indexes.
Lowering спочатку передає tokens кореням у порядку construction, потім виконує
cleanup у зворотному порядку. Немає нового дозволу на local partial drop,
reinitialization, CFG або передачу aggregate через return.

Публічні native builds проходять для простого, вкладеного, кількох незалежних
коренів та окремого sibling allocation, з optimization on/off. Окремий harness
зі справжнім Memory Runtime підтверджує нуль live allocations. Перевірено
optimizer pipeline і incremental reuse, включно зі збереженням optimized IR.
Негативні tests відхиляють втрату cleanup authority та потрапляння вже canonical
checked program із local descriptors у legacy lowering.

Широка перевірка: lower 693, plir 172, allocplan 103, memorypipeline 12,
opt 317 та validation 149 test events PASS. Semantics має 434 PASS і FAIL
у сторонньому `TestMemoryRawV1RejectsExtractedRejectedOwnerTransfer`.
Compiler має 1327 PASS та попередній island-view/inout FAIL із parent test.
Лог: `.cache/actors-goal-vozbu8x5/phase25-local-broad.jsonl`.
Focused authority tests пройшли; лог `phase25-local-authority.jsonl`.

Quick gate виконав усі 18 checks: 17 PASS, той самий formatter FAIL на семи
examples/lib files. Bootstrap і host smoke пройшли. Summary:
`.cache/actors-goal-vozbu8x5/quick-phase25-local/summary.json`.
Fresh CLI збирає local probe у memory-v2 mode, executable повертає 0.
Контроль без memory-v2 також збирає цей простий local-only source і повертає 0;
це попередній legacy path, а не доказ canonical cleanup. Не слід приписувати
йому ACTV1098: цей guard перевірено для canonical checked local descriptors,
а також раніше для aggregate consume ABI. Усі 13 сторонніх canonical gate
line-length blockers залишилися незмінними.

Сторонні зміни збережено. Initial-file audit має 35 Goal-related files та
20 інших files; цей поділ не означає виняткового володіння всіма hunks.
Повний actor roadmap не закрито. Наступні вимоги: local partial cleanup,
reinitialization, return/variant lifecycle, inout writeback, actor ABI/runtime
та безпечне розподілене виконання. Goal активний.

## Фаза 26: часткове очищення локальних aggregates

Публічний canonical build тепер підтримує `drop(local.field)` для owned slice
leaf локальної структури. Перед першим drop PLIR передає точні початкові tokens
кореню. Наступні drops і return cleanup використовують цей самий binding.
Cleanup planner прибирає лише leaf births, які вже передані кореню.

Локальні корені отримали окремі mutable drop-state words. Claim ініціалізує всі
їхні bits на основі повністю перевіреного construction. PLIR verifier дозволяє
лише canonical state IDs і layout, прив'язані до цього claim. Lowering виділяє
окремі locals, зберігає точні initialization instructions у source-bound proof
та очищує лише bit знищеного leaf. Return cleanup пропускає вже знищений leaf.
Неповністю ініціалізовані значення не отримали дозволу на escape або reinitialization.

Native tests без витоків охоплюють перший і другий fields, обидва порядки drop,
nested roots, два незалежні корені та структуру з 65 owned leaves. Останній
випадок перевіряє bit 63 і друге state word. Перевірено повний optimizer pipeline
та incremental reuse. Публічні build tests проходять із optimization on/off.
Негативні тести відхиляють змінений initial state, чужий state word, неправильні
bit/word coordinates, missing flags, повторний drop та читання знищеного field
через початковий source alias. Спроба передати partial local у consume call
зберігає semantic quarantine; це не випадковий `unplanned drop` у lowering.

Широкий запуск має 1904 PASS events у семи internal packages, включно з усім
semantics package. Compiler має 1335 PASS та попередній island-view/inout FAIL
із parent test. Сторонні raw-memory зміни тимчасово порушували Go compilation
на початку фази, але їх не редагували тут; у широкому запуску цих failures немає.
Лог: `.cache/actors-goal-vozbu8x5/phase26-local-partial-broad.jsonl`.
Після уточнення escape boundary пройшли 76 focused events; окремо пройшов
native/cache test незалежних коренів. Логи `phase26-local-partial-final.jsonl`
та `phase26-independent-root-state.jsonl` у task cache.

Quick gate: усі 18 checks виконано, 17 PASS та той самий formatter FAIL на
семи examples/lib files. Bootstrap і host smoke пройшли. Fresh CLI збирає
local partial-drop probe, executable повертає 0. Summary:
`.cache/actors-goal-vozbu8x5/quick-phase26-local-partial/summary.json`.
13 сторонніх canonical line-length blockers незмінні; повний release gate
ще не зелений. Сторонні зміни збережено. Goal і весь actor roadmap активні.

Наступні незавершені вимоги: whole local drop, reinitialization, aggregate
return/variant lifecycle, inout metadata writeback та повний actor ABI/runtime
і розподілене виконання. Частковий cleanup не закриває ці вимоги автоматично.

## Фаза 27: явне очищення цілого owned aggregate

Canonical build тепер підтримує `drop(root)` для повністю ініціалізованої
локальної структури та aggregate consume parameter. Раніше semantic checker
відхиляв такий source як не-owned value. Нова перевірка вимагає окремої owned
allocation authority для кожного leaf, перевіряє consumed state через aliases
та вимагає effect `mem`. Whole drop позначає всі leaves і залежні slice views
як consumed. Borrowed, shared та вже частково знищені roots відхиляються.

Важливе уточнення контракту: явний whole drop після partial drop не дозволено.
`memory_language_api_v1.md` вимагає відхиляти partially initialized values без
окремого frozen rule. Наявність guarded cleanup не скасовує це правило.
Implicit cleanup решти initialized leaves після partial drop залишається чинним.

PLIR зберігає доказ єдиного terminal root drop з правильним binding, descriptor,
type та input. Він не відновлює cleanup ownership на return після explicit drop.
Lowering використовує спільну перевірену composite cleanup routine для explicit
drop та scope cleanup. Token claims, drop-state guards, порядок leaves і final
verifier збережені. Legacy build відхиляє whole aggregate drop через ACTV1098.

Native перевірки без витоків охоплюють local root, nested root, 65-leaf root
і consume parameter. Перевірено optimizer pipeline, incremental reuse та
публічний build із optimization on/off. Негативні tests перевіряють повторний
drop, читання через field і source alias, partial root, shared authority,
borrowed parameter, відсутній `mem` та legacy build. Для них executable відсутній.

Широкий запуск: compiler 1353 PASS та попередній island-view/inout FAIL із parent
test. Шість інших internal packages пройшли; lower мав один FAIL у старому
ручному fixture, який не позначав composite binding. Fixture виправлено без
ослаблення production check. Остаточний повний lower package має 725 PASS.
Логи: `phase27-whole-broad.jsonl`, `phase27-whole-lower-complete.jsonl` та
`phase27-whole-boundary-final.jsonl` у `.cache/actors-goal-vozbu8x5/`.

Quick gate виконав усі 18 checks: 17 PASS, той самий formatter FAIL на семи
examples/lib files. Bootstrap і host smoke пройшли. Fresh CLI збирає whole-drop
probe з memory-v2 flag, executable повертає 0. Без flag — ACTV1098, executable
не створено. Summary: `.cache/actors-goal-vozbu8x5/quick-phase27-whole/summary.json`.
13 сторонніх canonical line-length blockers незмінні. Сторонні зміни збережено;
initial-file audit має 36 Goal-related files та 20 інших files.

Reinitialization, nested subtree drop, aggregate return/variant lifecycle,
inout writeback і повний actor runtime/distribution залишаються відкритими.
Goal та всі вимоги actor roadmap активні.

## Фаза 28: повторна ініціалізація локальної owned-структури

Canonical memory-v2 build тепер підтримує присвоєння нової структури цілому
локальному `var`. Попередній стан може бути live, частково очищеним або повністю
очищеним. Компілятор спочатку обчислює заміну, зберігає її headers окремо,
очищує попередні живі allocations і лише потім встановлює нове значення.
Кожне покоління має окремі binding, tokens та initialized bits. Перевірка PLIR
вимагає terminal cleanup усіх попередніх поколінь; retired authority не відновлюється.

Виявлено й усунуто окремий дефект: після overwrite компілятор дозволяв читати
попередній allocation через його вихідний alias. Тепер він позначає старих
owners та залежні views як consumed. Він очищує лише буквальні consumed paths
призначення перед прив'язкою нових aliases. Це не відновлює старих owners і
не переносить consumed state на нові allocations. Перетин authority старого
і нового значення відхиляється.

Неявний cleanup частково очищеного root під час overwrite має окремий доказ:
точний constructor, drop, installation та наступний ownership claim.
Явний `drop(root)` після partial drop залишається забороненим. Final verifier
та перевірка incremental cache захищають також повну послідовність staging,
cleanup і installation; самих token events для цього недостатньо.

Прямі native тести з реальним allocator і перевіркою відсутності витоків
охоплюють три початкові стани, кілька поколінь, вкладені структури, 65 leaves,
partial та whole drop нового значення. Ці сценарії пройшли optimizer pipeline
і повторне використання cache. Публічний build перевірено з optimization on/off.
Mutation tests відхиляють зламані constructor/installation/claim proofs,
повторний claim, змінені headers та видалену або продубльовану installation.
Негативні source tests перевіряють старі aliases обох поколінь, overlapping
authority, повторний drop та partial-whole drop. Rebound root escape поки
відхиляється через підтверджений lifecycle quarantine, executable не створюється.

Широкий запуск `phase28-reinit-broad.jsonl`: lower 765, semantics 438, PLIR 179,
allocplan 103, memorypipeline 12, optimizer 317 та validation 149 test PASS.
Compiler має 1367 PASS і той самий island-view/inout sibling FAIL разом із
parent test. Остаточні boundary tests — 8 PASS у
`phase28-reinit-final-boundary-fixed.jsonl`. Логи збережено в task cache.

Quick gate виконав 18 checks: 17 PASS і попередній formatter FAIL на тих самих
семи files. Bootstrap та host smoke пройшли. Fresh CLI з
`--memory-runtime-v2 --release` збирає partial-overwrite probe; native exit 0.
Legacy build цього probe відхилено, executable відсутній. 13 попередніх
canonical line-length blockers незмінні за initial hashes. `git diff --check`
та форматування змінених Go files пройшли. Initial-file audit залишається
36 Goal-related та 20 сторонніх files; сторонні зміни збережено.

Це завершення обмеженого local whole-reassignment slice. Field reinitialization,
rebound root consume/nesting escape, return/variant lifecycle, inout writeback
та решта actor stack залишаються відкритими. Жодне завдання actor roadmap
не позначено завершеним. Goal активний.

## Фаза 29: consume після повторної ініціалізації

Canonical build тепер передає повторно ініціалізований root у `consume`
parameter. Можна також спожити попереднє значення, присвоїти нове й передати
його далі. PLIR перевіряє окремий terminal drop або consume кожного покоління.
Пошук terminal action враховує точний binding, descriptor, input та operation
kind. Consume останнього покоління не створює повторного scope cleanup.

Admission зберігає release descriptor для roots із попередніми поколіннями,
окремо рахує використання кожного покоління та не дозволяє наступному reinit
скасувати попередній partial escape. Semantic checker тепер перевіряє кожен
allocation leaf named struct перед consume. Повторне споживання або передавання
partial struct відхиляється вже на цьому етапі через consumed alias.

Перший optimizer regression показав, що valid consume → reinit → consume
не проходить final installation proof. Headers і staging тепер мають окреме
IR-позначення `ReleaseInstallSource`, яке входить до lifecycle authority.
Звичайні scalar optimizations не можуть переписувати ці instructions або їх
locals. Exact source-bound installation groups, порядок authority events і
control-flow proof залишаються обов'язковими. Metadata поза перевіреною групою
відхиляється; приховані token parameters для цього не фабрикуються.

Native тести без витоків перевіряють live/partial/dropped/consumed попереднє
значення, три покоління consume та scalar arguments до й після aggregate.
Всі ці форми пройшли optimizer pipeline і incremental cache. Публічний build
перевірено з optimization on/off. Mutation tests відхиляють неправильне
покоління, відсутній або повторний terminal, неправильні input та operation
kind. Прямі semantic tests відхиляють partial або повторний consume кожного
покоління; source negatives не створюють executable.

Широкий запуск `phase29-consume-broad.jsonl`: compiler 1384 test PASS і той самий
island-view/inout sibling FAIL разом із parent test. Сім internal packages
пройшли: lower 787, semantics 443, PLIR 179, allocplan 103, memorypipeline 12,
optimizer 317 та validation 149 test PASS.
Quick gate: 17 із 18 checks PASS; попередній formatter FAIL на тих самих семи
files. Bootstrap і host smoke пройшли. Fresh CLI з canonical memory-v2 та
release flags збирає consume → reinit → consume probe; native exit 0. Legacy
build відхиляє його через ACTV1098. 13 canonical line-length blockers незмінні.
Initial-file audit залишається 36 Goal-related та 20 сторонніх files.

Цей slice закриває rebound whole-root consume, але не nested transfer такого
root. Field reinitialization, nested subtree drop, return/variant lifecycle,
inout writeback, actor ABI/runtime/distribution і повна acceptance залишаються
в роботі. Жодне roadmap task не закрито частковими доказами; Goal активний.

## Фаза 30: вкладене передавання нового покоління

Canonical build тепер підтримує вкладення повторно ініціалізованого root у
батьківську структуру. Нове покоління, яке ще не має окремого ownership claim,
передає точні початкові allocation bindings і tokens у claim батьківського
значення. Попередні покоління root залишаються окремо перевіреними: кожне має
terminal drop або consume. Передавання нового покоління не відновлює старі
bindings і не створює дубльований cleanup root.

Доказ передавання перевіряє повний ланцюг constructors, порядок operations,
кожен leaf path і source token, єдиний prefix піддерева та повне покриття leaves.
Claim має бути після constructor, мати рівно один новий produce binding та
точні source transfers. Розділене між піддеревами, неповне або повторне
передавання не проходить перевірку. Final builder verification також вимагає
відсутності попереднього live binding для нового pending покоління.

Ownership proof для overwrite тепер приймає як прямий claim нового root,
так і повний перевірений claim його вкладеного піддерева. Source-bound native
installation groups, terminal checks, token identity та partial-escape правила
не послаблено. Повторний reinit root після його вкладення все ще потребує
окремого lifecycle planning; цей сценарій не оголошено готовим.

Native тести без витоків охоплюють live/partial/dropped/consumed попереднє
покоління, повторні reinitializations, глибоке вкладення, sibling allocation,
65 leaves, partial/whole drop та consume батьківського значення. Перевірено
optimizer pipeline і cache reuse; публічний build — з optimization on/off.
Mutation tests відхиляють змінені ancestry, leaf/token, subtree prefix,
неповне покриття, неправильні output/kind, старий binding, claim перед
constructor, відсутній transfer і дубльований produce. Source negatives
відхиляють stale aliases, partial child та дубльоване вкладення без executable.

Широкий запуск `phase30-nested-broad.jsonl`: compiler 1397 test PASS і той самий
island-view/inout sibling FAIL разом із parent test. Сім internal packages
пройшли: lower 825, semantics 443, PLIR 179, allocplan 103, memorypipeline 12,
optimizer 317, validation 149 test PASS. Після фінального посилення перевірки
pending/live state повторний focused запуск має 61 test PASS.

Quick gate виконав 18 checks: 17 PASS і попередній formatter FAIL на тих самих
семи files. Bootstrap і host smoke пройшли. Після останнього guard повторно
зібрано CLI: canonical release probe виконується з exit 0. Legacy probe
відхиляється через ACTV1098, executable відсутній. 13 canonical line-length
blockers незмінні. Gofmt та diff check пройшли; initial-file audit залишається
36 Goal-related і 20 сторонніх files.

Field reinitialization, nested subtree drop, return/variant lifecycle, inout
writeback та повний actor API/ABI/runtime/distribution залишаються відкритими.
Goal і всі вимоги actor roadmap активні; частковий slice не закриває roadmap.

## Фаза 31: ownership під час повторного присвоєння поля

Semantic checker тепер завершує попередню ownership generation slice-поля
перед встановленням нового owned slice. Старий allocation owner та його
borrowed views залишаються consumed. Присвоєння переносить новий owned slice
у поле; попередній constructor alias більше не може відновити старого owner.
Незмінені sibling fields зберігають свій стан. Exact self-assignment не
знищує allocation; replacement через sibling allocation відхиляється.

Перевірено повторні й вкладені присвоєння, u8/u16/i32, частково та повністю
звільнений root, відновлення всіх leaves, borrowed views і обов'язковий mem
effect. Clone зберігає вимогу native field writeback. У двох попередніх
quarantine fixtures виправлено читання вже consumed aliases; assertions
про quarantine збережено.

Це semantic prerequisite. Повного native token/state writeback ще немає.
Виявлений legacy bypass тепер відхиляється через ACTV1098; canonical build
зберігає lifecycle quarantine. Public tests вимагають відмову без executable.
Цей тимчасовий бар'єр не замінює реалізацію native field generations.

Focused run: 27 test PASS у двох packages. Після виправлення fixtures повні
internal semantics та PLIR suites мають відповідно 468 і 179 test PASS.
Широкий запуск: compiler 1400 test PASS і відомий inout sibling FAIL з parent;
frontend 287, lower 825, allocplan 103, memorypipeline 12, optimizer 317 та
validation 149 test PASS. Quick gate: 17/18 PASS, ті самі сім formatter files.
Fresh bootstrap та CLI check пройшли; обидва native builds відхилені, outputs
відсутні. Gofmt і diff check пройшли. Жодне actor roadmap task не закрито.

Наступна межа доказу: справжні per-leaf generations, cleanup старого live leaf,
перенесення sibling tokens і точний initialized-state writeback, включно з
частковим root. Mixed owned/borrowed replacement та inout залишаються відкриті.

## Фаза 32: native заміна поля до першого ownership claim

Canonical memory-v2 build тепер виконує заміну owned slice-поля локальної
структури, яка ще не передала cleanup responsibility у composite binding.
Попередній allocation leaf отримує точний terminal drop. Sibling allocations
зберігають свої початкові bindings і tokens. Новий constructor generation
містить replacement token та перевірений ланцюг незмінених sibling fields.
Пізніший composite claim переносить тільки актуальні живі tokens та створює
власний initialized state. Старий leaf не відновлюється.

Native lowering спочатку зберігає replacement headers, звільняє попередній
allocation і встановлює нові headers лише у потрібне поле. Повна послідовність
захищена source-bound installation proof після optimization і cache reuse.
PLIR перевіряє попередній constructor, кожен leaf/token, точний preceding drop,
replacement input, незмінні sibling paths і повне покриття. Whole-root overwrite
може завершитися claim наступного перевіреного field generation; проміжні
знищені leaves мають власні точні terminal drops.

16 native сценаріїв охоплюють повторну заміну, обидва fields, вкладене поле,
65 leaves, u8/u16/i32, порожній old/new allocation, наступні partial/whole drops,
consume та поєднання whole-root і field replacement. Вони пройшли реальний
allocator zero-live proof, optimizer pipeline та incremental cache. Mutation
tests відхиляють змінені ancestry, tokens, drop, source/destination, покриття,
порядок claim, native staging/install та cached writeback. Public build пройшов
з optimization on/off. Fresh CLI canonical release probe виконується з exit 0;
legacy build зберігає ACTV1098 і не створює executable.

Фінальний focused запуск: 165 test PASS у трьох packages. Широкий запуск:
compiler 1405 test PASS і відомий inout sibling FAIL з parent; lower 888,
semantics 468, PLIR 179, allocplan 103, memorypipeline 12, optimizer 317 та
validation 149 test PASS. Quick gate: 17/18 PASS, ті самі сім formatter files.
Canonical Go gate зупиняється на line-length violations у 15 files: попередні
13 плюс два surface examples. Два виявлені Goal-owned довгі рядки виправлено.
Go field `AggregateConstruction` перейменовано на `AggregateConstructor`;
JSON key `aggregate_release_construction` збережено. Gofmt і diff check пройшли.
Initial-file audit залишається 38 Goal-related та 20 сторонніх files.

Це не повна field reinitialization. Заміна після materialized partial/whole
drop або consume, direct allocating RHS, self-alias replacement, mixed borrowed
ownership і передавання нового field generation у parent ще потребують доказів.
Canonical quarantine зберігається для непідтриманих форм; наявні source/native
бар'єри не оголошуються виконаними roadmap вимогами. Actor API/ABI/runtime,
Kernel, distribution та повна acceptance залишаються в роботі. Goal активний.

## Фаза 33: відновлення materialized aggregate після drop одного поля

Canonical build тепер відновлює єдиний звільнений allocation leaf уже
materialized локального aggregate. PLIR створює новий binding із власними
token IDs та initialized-state words. Живі sibling allocations переходять
без зміни authority; replacement allocation займає звільнений leaf. Token
звільненого allocation не переноситься. Попередній root завершує lifecycle
через окремо перевірене internal передавання залишкової ownership.

Цей виняток не дозволяє partial aggregate escape. Доказ вимагає рівно один
попередній leaf drop, точний replacement path, незмінні descriptor і coverage,
два точні source transfers та один fresh produce. Інші retired leaves,
whole terminal, повторне використання tokens, alias allocations або чужі
state words відхиляються. Admission відстежує точний звільнений field path.

Native lowering встановлює нові headers, переносить лише потрібні живі tokens
і створює повний initialized state нового покоління. Source-bound installation
та claim groups перевіряються після optimization і cache reuse. Consume нового
покоління використовує вже виконаний claim; final verifier окремо вимагає,
щоб цей точний claim був до виклику. Навіть структура з одним leaf не читає
звільнений token для завершення старої ownership.

14 native сценаріїв перевіряють repeated restoration, інший sibling, nested
field, 65 leaves, u8/u16/i32, один leaf, scalar sibling, empty replacement,
подальші partial/whole drops і consume. Реальні native runs мають zero-live
allocator proof; optimizer та incremental cache пройшли. Mutation tests
перевіряють PLIR authority, old/new generations, retirement, state, headers,
token moves, transfer events та claim-before-consume. Public canonical build
пройшов з optimization on/off. Fresh CLI probe виконується з exit 0. Legacy
probe відхиляється до field writeback і не створює executable.

Focused запуск: 251 test PASS у чотирьох packages. Широкий запуск: compiler
1408 test PASS і відомий inout sibling FAIL з parent; lower 945, semantics 468,
PLIR 179, allocplan 103, memorypipeline 12, optimizer 317, validation 149 test
PASS. Quick gate: 17/18 PASS, ті самі сім formatter files. Canonical Go gate
зупиняється на тих самих 15 line-length blocker files. Gofmt і diff check
пройшли; initial-file audit залишається 38 Goal-related і 20 сторонніх files.

Декілька одночасно звільнених leaves, whole-drop/consume → field reinit,
live materialized field overwrite, direct allocating RHS, self-alias та
передавання нового composite generation у parent ще не завершені. Вони
потребують власного точного lifecycle proof. Решта actor roadmap, включно
з API/ABI/runtime, Kernel, distribution та повними gates, залишається активною.
Жодне roadmap task не закрито цим частковим prerequisite.

## Фаза 34: послідовне відновлення декількох звільнених полів

Canonical build відновлює декілька попередньо звільнених allocation leaves
локального aggregate. Проміжне присвоєння встановлює headers потрібного поля;
це поле можна читати до завершення решти присвоєнь. Allocation зберігає точний
самостійний binding до фінального claim. Відсутні leaves не отримують фіктивних
tokens або initialized bits. Фінальне присвоєння переносить усі replacement
bindings та живі sibling tokens у повністю ініціалізоване нове покоління.

PLIR перевіряє кожний попередній stage, його позицію, root, path, input binding,
повне покриття звільнених leaves і всі transfer events. Native installation
та token-copy groups захищені після optimization і cache reuse. Виправлено
окремий дефект: порожні inherited allocation refs різних consume parameters
не означають alias. Їхню authority доводять distinct live bindings та точні
token transfers. Повторні allocation intents і token IDs далі відхиляються.

Дев'ять native сценаріїв охоплюють nested fields, 65 leaves, повторні покоління,
змінений порядок відновлення, u8/u16/i32, partial/whole drops та consume.
Вони пройшли zero-live allocator, optimizer pipeline та incremental cache.
Mutation tests відхиляють змінені stage metadata, порядок, coverage, transfers,
source/destination і незахищені native writes. Окремий regression для двох
consume slice parameters спочатку відтворив помилку PLIR; після виправлення
пройшли lowering, final verifier і cache. Це доказ callee ownership, не native
виклику з декількома consume slice arguments.

Фінальний focused запуск: 186 test PASS у трьох packages. Попередній широкий
запуск цієї фази: compiler 1411 test PASS і відомий inout sibling FAIL з parent;
lower 988, semantics 468, PLIR 179, allocplan 103, memorypipeline 12, optimizer
317 та validation 149 test PASS. Quick gate: 17/18 PASS, ті самі сім formatter
files. Canonical Go gate зупиняється на тих самих 15 line-length blocker files.
Fresh CLI canonical probe виконується з exit 0; legacy probe відхиляється на
першому partial drop і не створює executable. Gofmt і diff check пройшли.
Initial-file audit залишається 38 Goal-related та 20 сторонніх files.

Вихід із функції між stages, проміжний drop і whole-root overwrite залишаються
закриті admission fence. Для них потрібен точний reverse-leaf cleanup, а не
випадковий порядок cleanup вихідних slice locals. Наступна межа доказу:
leaf-scoped cleanup частково відновленого root. Live materialized overwrite,
inout, решта actor stack і всі actor roadmap tasks залишаються в роботі.

## Фаза 35: cleanup частково відновленого aggregate

Canonical build тепер допускає normal return, коли відновлено лише частину
попередньо звільнених fields. Cleanup звільняє нові staged allocations та
старі живі sibling leaves у порядку descriptor. Відсутні leaves пропускаються.
Окремий terminal cleanup завершує старий root і очищає його state; звільнені
tokens не повертаються у живий стан. Root зберігає свою lexical cleanup position
відносно інших locals і roots. Вихідні slice bindings не очищаються повторно.

CleanupAction містить точний optional leaf scope та перелік preceding stages
на terminal root action. PLIR перевіряє source bindings, descriptor coverage,
безперервну послідовність leaf actions, retirement і єдиний terminal кожного
stage. Scope проходить через memory facts та allocation plan до native lowering.
Довільний scoped cleanup без цього доказу відхиляється. Function digest охоплює
нові metadata; clone не розділяє mutable stage rows із вихідним plan.

Regression перевірки виявили два дефекти початкової реалізації цієї фази:
token order не є cleanup order, а empty/nil guard slices мають однаково
проходити JSON round trip. Реалізація тепер обходить descriptor children,
які вже задають reverse construction order, і канонізує порожні guards.
Окремий тест перевіряє точний порядок new-last → old-second → new-first,
а також lexical position стороннього allocation. Native mutation test
переставляє цілі коректні drop groups і доводить відхилення зміненого порядку.

Дев'ять native сценаріїв: mixed live/retired/restored leaves, nested fields,
65 leaves, усі старі leaves звільнені, один stage, empty allocation, u16/i32
і два незавершені roots. Zero-live allocator, optimizer pipeline та incremental
cache пройшли. Mutation tests перевіряють missing/duplicate stages, sources,
bindings, paths, descriptors, scope, order, terminal, state bits і token locals.
Public build пройшов з optimization on/off. Fresh CLI canonical probe виконується
з exit 0; legacy probe відхиляється на partial drop і не створює executable.

Focused запуск: 96 test PASS у п'яти packages. Фінальний focused запуск,
включно з digest/clone regression: 49 test PASS у трьох packages. Широкий
запуск: compiler 1413 test PASS і відомий inout sibling FAIL з parent; lower
1036, semantics 468, PLIR 179, allocplan 103, memorypipeline 12, fromplir 11,
optimizer 317 та validation 149 test PASS. Quick gate: 17/18 PASS, ті самі
сім formatter files. Canonical Go gate: ті самі 15 line-length blocker files.
Gofmt і diff check пройшли. Initial-file audit: 39 Goal-related і 20 сторонніх
files; нова зміна початкового набору — memorypipeline/digest.go.

Це підтримка straight-line normal cleanup, не всіх шляхів виходу. Проміжні
explicit field drops та whole-root overwrite незавершеного staged root ще
потребують власних state transitions. Explicit drop partial root та partial
escape залишаються заборонені. Inout, live materialized field replacement,
variants/returns, actor API/ABI/runtime, Kernel і secure distribution не закриті.
Goal активний; жодне actor roadmap task не завершене цією prerequisite фазою.

## Правило продовження

Наступний slice: завершити local/return/variant aggregate lifecycle та
reinitialization, узгодити inout ownership writeback. Далі потрібні повний
cleanup actor results, actor ABI lowering та виконуване надсилання.
Named entry construction, entry-context diagnostics, hidden scope lifetime
та п'ять scoped result enums залишаються в роботі за
`docs/architecture/actor_language_api_v1.md`. ACT-01 потрібно
закрити через типізований адресат і явний send failure з поверненням ownership,
а не замінювати нинішній sentinel на виняток або сфабриковане повідомлення.

Після кожної фази зберігати changed files, прямі тести, відкриті ризики та
наступний bounded slice. Не повторювати незмінні успішні перевірки без причини.
Зберігати сторонні зміни. Не зменшувати обсяг roadmap для отримання зеленого gate.
Goal завершувати лише після виконання всіх in-scope вимог і потрібних доказів.
