use std::panic::{catch_unwind, AssertUnwindSafe};
use std::sync::atomic::{AtomicBool, AtomicU32, Ordering};
use std::sync::mpsc;
use std::thread;
use std::time::{Duration, Instant};

use tetra_actor_broker::arena;
use tetra_actor_broker::rings::{
    self, BrokerRingsV1, CryptoOwnerV1, CryptoResultV1, CryptoSessionV1, ReactorEventV1, RingError,
};
use tetra_actor_broker::seccomp;
use tetra_actor_broker::workers;
use tetra_actor_broker::{
    substrate_contract_v1, NETWORK_ADMISSION_CLOSED, PRODUCTION_NETWORK_SEMANTICS,
    PRODUCTION_SIGNER, READY,
};

#[test]
fn substrate_image_closure_is_fixed_and_network_closed() {
    let contract = substrate_contract_v1();
    assert_eq!(contract.arena_bytes, 268_435_456);
    assert_eq!(contract.control_ring_cells, 1_024);
    assert_eq!(contract.work_ring_cells, 256);
    assert_eq!(contract.result_ring_cells, 256);
    assert_eq!(contract.worker_maximum, 4);
    assert_eq!(contract.worker_stack_bytes, 2_097_152);
    assert_eq!(contract.worker_shadow_bytes, 2_097_152);
    assert!(NETWORK_ADMISSION_CLOSED);
    assert!(!PRODUCTION_NETWORK_SEMANTICS);
    assert!(!PRODUCTION_SIGNER);
    assert!(!READY);
}

#[test]
fn arena_and_worker_abis_have_exact_sizes() {
    assert!(arena::layout_is_exact());
    assert!(workers::abi_is_exact());
    assert_eq!(workers::worker_count(0, 0), 1);
    assert_eq!(workers::worker_count(32, 32), 4);
    assert_eq!(workers::reservation_bytes(0), None);
    assert!(workers::reservation_bytes(65_536).is_some());
}

#[test]
fn rings_reserve_result_credit_before_work() {
    assert!(rings::RESERVED_RESULT_CREDIT);
    assert!(rings::admission_has_result_credit(0, 0));
    assert!(!rings::admission_has_result_credit(256, 256));
    assert!(!rings::admission_has_result_credit(1, 0));
}

#[test]
fn seccomp_is_consumed_from_the_shared_v2_compiler() {
    assert_eq!(seccomp::OBJECT_BUNDLE_COUNT, 32);
    assert_eq!(seccomp::HISTORICAL_OBJECT_BUNDLE_COUNT, 20);
    assert!(seccomp::accepts_compiler_bundle(
        32,
        seccomp::COMPILER_PROJECTION_SHA256,
    ));
    assert!(!seccomp::accepts_compiler_bundle(
        20,
        seccomp::COMPILER_PROJECTION_SHA256,
    ));
    assert!(!seccomp::BROKER_SPECIFIC_CBPF_ENCODER);
}

#[test]
fn relink_liveness_patch_names_only_the_nonexecuting_note() {
    let patch = include_str!("../native/patches/glibc/0005-relink-liveness-note.patch");
    assert!(patch.contains("csu/tetra-relink-liveness.c"));
    assert!(patch.contains(".note.tetra.relink"));
    assert!(patch.contains("TETRA_RELINK_LIVENESS_V1=0"));
    assert!(!patch.contains("-z shstk"));
}

fn owner(slot: u32, generation: u64) -> CryptoOwnerV1 {
    CryptoOwnerV1 {
        session: CryptoSessionV1::Peer(slot),
        session_generation: generation,
        tls_substate_generation: 2,
        domain_slot: slot + 2,
        domain_generation: generation,
        lease_generation: 3,
        handoff_generation: 4,
    }
}

#[test]
fn control_ring_is_bounded_fifo_across_reuse() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    assert!(matches!(rings.bind(5, 1, 1), Err(RingError::Invalid)));
    assert!(matches!(
        rings.bind(1, u64::MAX, 1),
        Err(RingError::Invalid)
    ));
    let budget = 2 * u64::from(rings::CONTROL_RING_CELLS);
    let mut reactor = rings.bind(1, budget, 1).unwrap().reactor;
    assert_eq!(
        reactor.enqueue_control(0, budget + 1),
        Err(RingError::ByteLimit)
    );
    for command in 0..rings::CONTROL_RING_CELLS {
        reactor.enqueue_control(command, 2).unwrap();
    }
    let saturated = reactor.usage();
    assert_eq!(reactor.enqueue_control(0, 0), Err(RingError::Full));
    assert_eq!(reactor.usage(), saturated);
    let halfway = rings::CONTROL_RING_CELLS / 2;
    for command in 0..halfway {
        assert_eq!(
            reactor.next_event().unwrap(),
            Some(ReactorEventV1::Control(command))
        );
        reactor
            .enqueue_control(command + rings::CONTROL_RING_CELLS, 2)
            .unwrap();
    }
    for command in halfway..rings::CONTROL_RING_CELLS + halfway {
        assert_eq!(
            reactor.next_event().unwrap(),
            Some(ReactorEventV1::Control(command))
        );
    }
    assert_eq!(reactor.usage().control_bytes, 0);
    assert_eq!(reactor.next_event(), Ok(None));
    assert!(matches!(
        rings.bind(1, 1, 1),
        Err(RingError::AdmissionClosed)
    ));
}

#[test]
fn all_results_keep_their_credit_until_the_reactor_consumes_them() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings
        .bind(1, 1, 16 * u64::from(rings::RESULT_RING_CELLS))
        .unwrap();
    for slot in 0..rings::WORK_RING_CELLS {
        owners.reactor.submit(owner(slot, 1), slot, 8, 8).unwrap();
    }
    let extra = owner(rings::WORK_RING_CELLS, 1);
    let saturated = owners.reactor.usage();
    assert_eq!(owners.reactor.submit(extra, 0, 0, 0), Err(RingError::Full));
    let worker = owners.workers[0].as_mut().unwrap();
    for _ in 0..rings::WORK_RING_CELLS {
        assert_eq!(
            worker.run_one(|job| CryptoResultV1 {
                payload: job.payload,
                bytes: 8
            }),
            Ok(true)
        );
    }
    assert_eq!(
        worker.run_one(|_| panic!("work ring was not empty")),
        Ok(false)
    );
    assert_eq!(owners.reactor.usage(), saturated);
    assert_eq!(owners.reactor.submit(extra, 0, 0, 0), Err(RingError::Full));
    for slot in 0..rings::RESULT_RING_CELLS {
        let Some(ReactorEventV1::Crypto(completion)) = owners.reactor.next_event().unwrap() else {
            panic!("missing completion for slot {slot}");
        };
        assert_eq!(completion.owner, owner(slot, 1));
        assert_eq!(completion.result.payload, slot);
    }
    let replacement = owners.reactor.submit(owner(0, 2), 100, 1, 1).unwrap();
    worker
        .run_one(|job| CryptoResultV1 {
            payload: job.payload,
            bytes: 1,
        })
        .unwrap();
    let Some(ReactorEventV1::Crypto(event)) = owners.reactor.next_event().unwrap() else {
        panic!("missing completion after ring reuse");
    };
    assert_eq!(event.ticket, replacement);
    assert_eq!(event.owner, owner(0, 2));
    assert_eq!(event.result.payload, 100);
    assert_eq!(owners.reactor.usage().result_reservations, 0);
    assert_eq!(owners.reactor.usage().crypto_bytes, 0);
    assert_eq!(owners.reactor.next_event(), Ok(None));
}

#[test]
fn invalid_generations_and_excess_bytes_do_not_publish_work() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings.bind(2, 1, 8).unwrap();
    let mut invalid = owner(0, 1);
    invalid.lease_generation = 0;
    let empty = owners.reactor.usage();
    assert_eq!(
        owners.reactor.submit(invalid, 0, 1, 1),
        Err(RingError::Invalid)
    );
    assert_eq!(
        owners.reactor.submit(owner(0, 1), 0, u64::MAX, 1),
        Err(RingError::ByteLimit)
    );
    assert_eq!(
        owners.reactor.submit(owner(0, 1), 0, 8, 1),
        Err(RingError::ByteLimit)
    );
    assert_eq!(owners.reactor.usage(), empty);
    assert_eq!(
        owners.workers[1]
            .as_mut()
            .unwrap()
            .run_one(|_| panic!("rejected work")),
        Ok(false)
    );

    owners.reactor.submit(owner(0, 1), 14, 4, 4).unwrap();
    let held = owners.reactor.usage();
    assert_eq!(
        owners.reactor.submit(owner(0, 2), 0, 0, 0),
        Err(RingError::OwnerBusy)
    );
    let mut other_session = owner(1, 1);
    other_session.domain_slot = owner(0, 1).domain_slot;
    assert_eq!(
        owners.reactor.submit(other_session, 0, 0, 0),
        Err(RingError::OwnerBusy)
    );
    assert_eq!(owners.reactor.usage(), held);
    assert!(owners.workers[0]
        .as_mut()
        .unwrap()
        .run_one(|job| {
            CryptoResultV1 {
                payload: job.payload,
                bytes: 3,
            }
        })
        .unwrap());
    assert_eq!(
        owners.reactor.submit(owner(0, 2), 0, 0, 0),
        Err(RingError::OwnerBusy)
    );
    let Some(ReactorEventV1::Crypto(completion)) = owners.reactor.next_event().unwrap() else {
        panic!("missing valid result");
    };
    assert_eq!(completion.owner, owner(0, 1));
    assert_eq!(completion.result.bytes, 3);
    assert_eq!(owners.reactor.usage(), empty);
}

#[test]
fn peer_and_local_sessions_use_separate_non_aliasing_slots() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings.bind(1, 1, 4).unwrap();
    let peer = owner(0, 1);
    let local = CryptoOwnerV1 {
        session: CryptoSessionV1::Local(0),
        domain_slot: 2_050,
        ..peer
    };
    let wrong_domain = CryptoOwnerV1 {
        domain_slot: peer.domain_slot,
        ..local
    };
    let out_of_range = CryptoOwnerV1 {
        session: CryptoSessionV1::Peer(2_048),
        ..peer
    };
    assert_eq!(
        owners.reactor.submit(wrong_domain, 0, 0, 0),
        Err(RingError::Invalid)
    );
    assert_eq!(
        owners.reactor.submit(out_of_range, 0, 0, 0),
        Err(RingError::Invalid)
    );
    assert_eq!(owners.reactor.usage().result_reservations, 0);

    owners.reactor.submit(peer, 5, 1, 1).unwrap();
    owners.reactor.submit(local, 6, 1, 1).unwrap();
    for (expected, payload) in [(peer, 5), (local, 6)] {
        owners.workers[0]
            .as_mut()
            .unwrap()
            .run_one(|job| CryptoResultV1 {
                payload: job.payload,
                bytes: 1,
            })
            .unwrap();
        let Some(ReactorEventV1::Crypto(completion)) = owners.reactor.next_event().unwrap() else {
            panic!("missing session result");
        };
        assert_eq!(completion.owner, expected);
        assert_eq!(completion.result.payload, payload);
    }
}

#[test]
fn drain_gives_control_its_quantum_and_allows_reserved_work_to_finish() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings.bind(1, 2, 32).unwrap();
    let count = rings::DATA_COMPLETIONS_PER_CONTROL_QUANTUM + 2;
    for slot in 0..count {
        owners.reactor.submit(owner(slot, 1), slot, 1, 1).unwrap();
    }
    owners.reactor.begin_drain();
    assert_eq!(
        owners.reactor.submit(owner(count, 1), 0, 0, 0),
        Err(RingError::AdmissionClosed)
    );
    owners.reactor.enqueue_control(255, 1).unwrap();
    let worker = owners.workers[0].as_mut().unwrap();
    for _ in 0..count {
        worker
            .run_one(|job| CryptoResultV1 {
                payload: job.payload,
                bytes: 1,
            })
            .unwrap();
    }
    owners.reactor.reserve_data_quantum().unwrap();
    for _ in 1..rings::DATA_COMPLETIONS_PER_CONTROL_QUANTUM {
        assert!(matches!(
            owners.reactor.next_event(),
            Ok(Some(ReactorEventV1::Crypto(_)))
        ));
    }
    assert_eq!(
        owners.reactor.reserve_data_quantum(),
        Err(RingError::ControlDue)
    );
    assert_eq!(
        owners.reactor.next_event(),
        Ok(Some(ReactorEventV1::Control(255)))
    );
    for _ in rings::DATA_COMPLETIONS_PER_CONTROL_QUANTUM - 1..count {
        assert!(matches!(
            owners.reactor.next_event(),
            Ok(Some(ReactorEventV1::Crypto(_)))
        ));
    }
    assert_eq!(owners.reactor.next_event(), Ok(None));
    assert_eq!(owners.reactor.usage().result_reservations, 0);
}

#[test]
fn result_exceeding_reserved_bytes_faults_without_releasing_the_lease() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings.bind(2, 4, 16).unwrap();
    owners.reactor.submit(owner(0, 1), 1, 8, 8).unwrap();
    let held = owners.reactor.usage();
    assert_eq!(
        owners.workers[0].as_mut().unwrap().run_one(|job| {
            CryptoResultV1 {
                payload: job.payload,
                bytes: 9,
            }
        }),
        Err(RingError::Faulted)
    );
    assert_eq!(owners.reactor.usage(), held);
    assert_eq!(owners.reactor.next_event(), Err(RingError::Faulted));
    assert_eq!(
        owners.reactor.submit(owner(0, 2), 0, 0, 0),
        Err(RingError::Faulted)
    );
    assert_eq!(
        owners.reactor.enqueue_control(7, 0),
        Err(RingError::Faulted)
    );
    assert_eq!(
        owners.workers[1]
            .as_mut()
            .unwrap()
            .run_one(|_| panic!("faulted work")),
        Err(RingError::Faulted)
    );
}

#[test]
fn unwinding_a_claimed_job_never_releases_its_reservation() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings.bind(1, 1, 2).unwrap();
    owners.reactor.submit(owner(0, 1), 1, 1, 1).unwrap();
    let held = owners.reactor.usage();
    let worker = owners.workers[0].as_mut().unwrap();
    let stopped = catch_unwind(AssertUnwindSafe(|| {
        worker.run_one(|_| panic!("worker stopped while holding its lease"))
    }));
    assert!(stopped.is_err());
    assert_eq!(owners.reactor.usage(), held);
    assert_eq!(owners.reactor.next_event(), Err(RingError::Faulted));
}

#[test]
fn a_later_result_can_return_while_an_earlier_worker_owns_its_lease() {
    let mut rings = BrokerRingsV1::<u32, u32, u32>::new();
    let mut owners = rings.bind(2, 1, 4).unwrap();
    let first = owners.reactor.submit(owner(0, 1), 10, 1, 1).unwrap();
    let second = owners.reactor.submit(owner(1, 1), 20, 1, 1).unwrap();
    let mut slow_worker = owners.workers[0].take().unwrap();
    let worker = owners.workers[1].as_mut().unwrap();
    thread::scope(|scope| {
        let (entered, waiting) = mpsc::channel();
        let (complete, release) = mpsc::channel();
        let task = scope.spawn(move || {
            slow_worker.run_one(|job| {
                assert_eq!(job.ticket, first);
                entered.send(()).unwrap();
                release.recv_timeout(Duration::from_secs(5)).unwrap();
                CryptoResultV1 {
                    payload: job.payload,
                    bytes: 1,
                }
            })
        });
        waiting.recv_timeout(Duration::from_secs(5)).unwrap();
        worker
            .run_one(|job| CryptoResultV1 {
                payload: job.payload,
                bytes: 1,
            })
            .unwrap();
        let Some(ReactorEventV1::Crypto(result)) = owners.reactor.next_event().unwrap() else {
            panic!("second session result was blocked by the first");
        };
        assert_eq!(result.ticket, second);
        assert_eq!(result.owner, owner(1, 1));
        assert_eq!(
            owners.reactor.submit(owner(0, 2), 0, 0, 0),
            Err(RingError::OwnerBusy)
        );
        assert_eq!(owners.reactor.next_event(), Ok(None));
        complete.send(()).unwrap();
        assert_eq!(task.join().unwrap(), Ok(true));
    });
    let Some(ReactorEventV1::Crypto(result)) = owners.reactor.next_event().unwrap() else {
        panic!("missing first session result");
    };
    assert_eq!(result.ticket, first);
    assert_eq!(result.owner, owner(0, 1));
}

struct StopWorkers<'a>(&'a AtomicBool);

impl Drop for StopWorkers<'_> {
    fn drop(&mut self) {
        self.0.store(true, Ordering::Release);
    }
}

#[test]
fn four_native_workers_deliver_each_generation_once_under_pressure() {
    const COUNT: u32 = 4_096;
    const SLOTS: u32 = 32;
    let identity = |job: u32| owner(job % SLOTS, u64::from(job / SLOTS) + 1);
    let mut rings = BrokerRingsV1::<u8, u32, (u32, u32)>::new();
    let mut owners = rings.bind(4, 1, 16 * u64::from(SLOTS)).unwrap();
    for job in 0..4 {
        owners.reactor.submit(identity(job), job, 8, 8).unwrap();
    }
    let deadline = Instant::now() + Duration::from_secs(10);
    let stop = AtomicBool::new(false);
    let entered = AtomicU32::new(0);
    let mut counts = [0; 4];
    let mut seen = [false; COUNT as usize];
    thread::scope(|scope| {
        let _stop_on_exit = StopWorkers(&stop);
        for mut worker in owners.workers.into_iter().flatten() {
            let stop = &stop;
            let entered = &entered;
            scope.spawn(move || {
                let ordinal = worker.ordinal();
                let mut first = true;
                while !stop.load(Ordering::Acquire) {
                    let ran = worker
                        .run_one(|job| {
                            assert_eq!(job.owner, identity(job.payload));
                            if first {
                                entered.fetch_add(1, Ordering::AcqRel);
                                while entered.load(Ordering::Acquire) < 4 {
                                    assert!(Instant::now() < deadline, "all workers did not claim");
                                    thread::yield_now();
                                }
                                first = false;
                            }
                            CryptoResultV1 {
                                payload: (job.payload, ordinal),
                                bytes: 8,
                            }
                        })
                        .unwrap();
                    if !ran {
                        thread::yield_now();
                    }
                }
            });
        }
        let mut sent = 4;
        let mut completed = 0;
        while completed < COUNT {
            assert!(
                Instant::now() < deadline,
                "broker rings did not make progress"
            );
            if sent < COUNT {
                match owners.reactor.submit(identity(sent), sent, 8, 8) {
                    Ok(_) => sent += 1,
                    Err(RingError::OwnerBusy | RingError::Full) => (),
                    Err(error) => panic!("unexpected admission result: {error:?}"),
                }
            }
            match owners.reactor.next_event().unwrap() {
                Some(ReactorEventV1::Crypto(completion)) => {
                    let (job, ordinal) = completion.result.payload;
                    assert_eq!(completion.owner, identity(job));
                    assert!(
                        job < sent && !seen[job as usize],
                        "unexpected or duplicate job"
                    );
                    seen[job as usize] = true;
                    counts[ordinal as usize] += 1;
                    completed += 1;
                }
                None => thread::yield_now(),
                Some(ReactorEventV1::Control(_)) => panic!("unexpected control"),
            }
        }
    });
    assert!(counts.iter().all(|&count| count > 0));
    assert!(seen.iter().all(|&value| value));
    assert_eq!(owners.reactor.usage().result_reservations, 0);
    assert_eq!(owners.reactor.usage().crypto_bytes, 0);
}
