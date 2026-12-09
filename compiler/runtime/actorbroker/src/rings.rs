use core::cell::UnsafeCell;
use core::sync::atomic::{AtomicBool, AtomicU32, AtomicU64, Ordering};

use crate::arena::{DOMAIN_ROWS, PAYLOAD_BYTES};
use crate::workers::WORKER_MAXIMUM;

pub const CONTROL_RING_CELLS: u32 = 1_024;
pub const WORK_RING_CELLS: u32 = 256;
pub const RESULT_RING_CELLS: u32 = 256;
pub const DATA_COMPLETIONS_PER_CONTROL_QUANTUM: u32 = 8;
pub const RESERVED_RESULT_CREDIT: bool = true;

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum CellState {
    Empty = 0,
    Reserved = 1,
    Published = 2,
    Claimed = 3,
    Completed = 4,
}

#[repr(C)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RingContractV1 {
    pub capacity: u32,
    pub maximum_live: u32,
    pub generation: u64,
    pub fixed_storage: u32,
    pub reserved_result_credit: u32,
}

pub const fn control_contract() -> RingContractV1 {
    RingContractV1 {
        capacity: CONTROL_RING_CELLS,
        maximum_live: CONTROL_RING_CELLS,
        generation: 1,
        fixed_storage: 1,
        reserved_result_credit: 0,
    }
}

pub const fn work_contract() -> RingContractV1 {
    RingContractV1 {
        capacity: WORK_RING_CELLS,
        maximum_live: WORK_RING_CELLS,
        generation: 1,
        fixed_storage: 1,
        reserved_result_credit: 1,
    }
}

pub const fn result_contract() -> RingContractV1 {
    RingContractV1 {
        capacity: RESULT_RING_CELLS,
        maximum_live: RESULT_RING_CELLS,
        generation: 1,
        fixed_storage: 1,
        reserved_result_credit: 1,
    }
}

pub const fn admission_has_result_credit(work_live: u32, result_reserved: u32) -> bool {
    work_live < WORK_RING_CELLS
        && result_reserved < RESULT_RING_CELLS
        && work_live == result_reserved
}

const CONTROL_CELLS: usize = CONTROL_RING_CELLS as usize;
const CRYPTO_CELLS: usize = WORK_RING_CELLS as usize;
const MAX_WORKERS: usize = WORKER_MAXIMUM as usize;
const FIRST_PEER_DOMAIN: u32 = 2;
const PEER_SESSION_COUNT: u32 = 2_048;
const FIRST_LOCAL_DOMAIN: u32 = FIRST_PEER_DOMAIN + PEER_SESSION_COUNT;
const LOCAL_SESSION_COUNT: u32 = DOMAIN_ROWS - FIRST_LOCAL_DOMAIN;
const STATE_BITS: u32 = 3;
const STATE_MASK: u64 = (1 << STATE_BITS) - 1;
const MAX_TICKET: u64 = u64::MAX >> STATE_BITS;

const _: () = assert!(WORK_RING_CELLS == RESULT_RING_CELLS);

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum RingError {
    Invalid,
    Full,
    ByteLimit,
    OwnerBusy,
    AdmissionClosed,
    SequenceExhausted,
    ControlDue,
    Faulted,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum CryptoSessionV1 {
    Peer(u32),
    Local(u32),
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CryptoOwnerV1 {
    pub session: CryptoSessionV1,
    pub session_generation: u64,
    pub tls_substate_generation: u64,
    pub domain_slot: u32,
    pub domain_generation: u64,
    pub lease_generation: u64,
    pub handoff_generation: u64,
}

impl CryptoOwnerV1 {
    fn is_valid(self) -> bool {
        let domain_matches = match self.session {
            CryptoSessionV1::Peer(slot) => {
                slot < PEER_SESSION_COUNT
                    && (FIRST_PEER_DOMAIN..FIRST_LOCAL_DOMAIN).contains(&self.domain_slot)
            }
            CryptoSessionV1::Local(slot) => {
                slot < LOCAL_SESSION_COUNT
                    && (FIRST_LOCAL_DOMAIN..DOMAIN_ROWS).contains(&self.domain_slot)
            }
        };
        domain_matches
            && self.session_generation != 0
            && self.tls_substate_generation != 0
            && self.domain_generation != 0
            && self.lease_generation != 0
            && self.handoff_generation != 0
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct WorkTicketV1(u64);

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CryptoWorkV1<W> {
    pub ticket: WorkTicketV1,
    pub owner: CryptoOwnerV1,
    pub payload: W,
    pub result_bytes_reserved: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CryptoResultV1<R> {
    pub payload: R,
    pub bytes: u64,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CompletionV1<R> {
    pub ticket: WorkTicketV1,
    pub owner: CryptoOwnerV1,
    pub result: CryptoResultV1<R>,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum ReactorEventV1<C, R> {
    Control(C),
    Crypto(CompletionV1<R>),
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct RingUsageV1 {
    pub control_commands: u32,
    pub control_bytes: u64,
    pub result_reservations: u32,
    pub crypto_bytes: u64,
}

#[derive(Clone, Copy)]
struct ControlCell<C> {
    command: C,
    bytes: u64,
}

#[derive(Clone, Copy)]
struct Credit {
    ticket: WorkTicketV1,
    owner: CryptoOwnerV1,
    charged_bytes: u64,
    result_bytes: u64,
}

struct WorkLink {
    sequence: AtomicU64,
    result_slot: AtomicU32,
}

impl WorkLink {
    const fn new() -> Self {
        Self {
            sequence: AtomicU64::new(0),
            result_slot: AtomicU32::new(0),
        }
    }
}

struct ResultSlot<W, R> {
    control: AtomicU64,
    work: UnsafeCell<Option<CryptoWorkV1<W>>>,
    result: UnsafeCell<Option<CryptoResultV1<R>>>,
}

// The reactor owns EMPTY and COMPLETED cells. A worker owns a cell only
// after winning the CAS for its exact reserved ticket. Release/acquire ownership
// transfers protect the two non-atomic fields. No reference to either escapes.
unsafe impl<W: Copy + Send, R: Copy + Send> Sync for ResultSlot<W, R> {}

impl<W, R> ResultSlot<W, R> {
    const fn new() -> Self {
        Self {
            control: AtomicU64::new(0),
            work: UnsafeCell::new(None),
            result: UnsafeCell::new(None),
        }
    }
}

const fn result_control(ticket: WorkTicketV1, state: CellState) -> u64 {
    (ticket.0 << STATE_BITS) | state as u64
}

struct Shared<W, R> {
    head: AtomicU64,
    links: [WorkLink; CRYPTO_CELLS],
    results: [ResultSlot<W, R>; CRYPTO_CELLS],
    faulted: AtomicBool,
}

impl<W, R> Shared<W, R> {
    const fn new() -> Self {
        Self {
            head: AtomicU64::new(0),
            links: [const { WorkLink::new() }; CRYPTO_CELLS],
            results: [const { ResultSlot::new() }; CRYPTO_CELLS],
            faulted: AtomicBool::new(false),
        }
    }

    fn require_healthy(&self) -> Result<(), RingError> {
        if self.faulted.load(Ordering::Acquire) {
            return Err(RingError::Faulted);
        }
        Ok(())
    }

    fn fault<T>(&self) -> Result<T, RingError> {
        self.faulted.store(true, Ordering::Release);
        Err(RingError::Faulted)
    }

    // The reactor releases position+1 only after reserving and writing the result
    // cell. The winning worker reads that link before releasing the next lap.
    fn take_link(&self) -> Option<(WorkTicketV1, usize)> {
        loop {
            let head = self.head.load(Ordering::Relaxed);
            let ticket = WorkTicketV1(head + 1);
            let link = &self.links[(head % WORK_RING_CELLS as u64) as usize];
            let sequence = link.sequence.load(Ordering::Acquire);
            if sequence < ticket.0 {
                return None;
            }
            if sequence > ticket.0 {
                continue;
            }
            if self
                .head
                .compare_exchange(head, ticket.0, Ordering::Relaxed, Ordering::Relaxed)
                .is_err()
            {
                continue;
            }
            let slot = link.result_slot.load(Ordering::Relaxed) as usize;
            link.sequence
                .store(head + WORK_RING_CELLS as u64, Ordering::Release);
            return Some((ticket, slot));
        }
    }
}

struct ReactorState<C> {
    controls: [Option<ControlCell<C>>; CONTROL_CELLS],
    control_read: u64,
    control_write: u64,
    control_bytes: u64,
    work_write: u64,
    credits: [Option<Credit>; CRYPTO_CELLS],
    credits_used: u32,
    crypto_bytes: u64,
    reserve_cursor: usize,
    completion_cursor: usize,
    data_completions: u32,
    draining: bool,
}

/// Fixed storage allocated before broker admission. Keep command and job payloads
/// to immutable descriptors; the byte reservations cover their arena extents.
pub struct BrokerRingsV1<C, W, R> {
    state: ReactorState<C>,
    shared: Shared<W, R>,
    bound: bool,
}

pub struct RingOwnersV1<'a, C, W, R> {
    pub reactor: ReactorRingsV1<'a, C, W, R>,
    pub workers: [Option<CryptoWorkerV1<'a, W, R>>; MAX_WORKERS],
}

impl<C: Copy, W: Copy + Send, R: Copy + Send> BrokerRingsV1<C, W, R> {
    pub const fn new() -> Self {
        Self {
            state: ReactorState {
                controls: [None; CONTROL_CELLS],
                control_read: 0,
                control_write: 0,
                control_bytes: 0,
                work_write: 0,
                credits: [None; CRYPTO_CELLS],
                credits_used: 0,
                crypto_bytes: 0,
                reserve_cursor: 0,
                completion_cursor: 0,
                data_completions: 0,
                draining: false,
            },
            shared: Shared::new(),
            bound: false,
        }
    }

    /// Issue one reactor handle and one handle for each frozen worker ordinal.
    /// Byte budgets must come from the arena extents reserved by broker startup.
    pub fn bind(
        &mut self,
        workers: u32,
        control_byte_budget: u64,
        crypto_byte_budget: u64,
    ) -> Result<RingOwnersV1<'_, C, W, R>, RingError> {
        if self.bound {
            return Err(RingError::AdmissionClosed);
        }
        if !(1..=WORKER_MAXIMUM).contains(&workers)
            || control_byte_budget == 0
            || crypto_byte_budget == 0
            || control_byte_budget
                .checked_add(crypto_byte_budget)
                .is_none_or(|total| total > PAYLOAD_BYTES)
        {
            return Err(RingError::Invalid);
        }
        for (index, link) in self.shared.links.iter_mut().enumerate() {
            *link.sequence.get_mut() = index as u64;
        }
        self.bound = true;
        Ok(RingOwnersV1 {
            reactor: ReactorRingsV1 {
                state: &mut self.state,
                shared: &self.shared,
                control_byte_budget,
                crypto_byte_budget,
            },
            workers: core::array::from_fn(|ordinal| {
                (ordinal < workers as usize).then_some(CryptoWorkerV1 {
                    shared: &self.shared,
                    ordinal: ordinal as u32,
                })
            }),
        })
    }
}

impl<C: Copy, W: Copy + Send, R: Copy + Send> Default for BrokerRingsV1<C, W, R> {
    fn default() -> Self {
        Self::new()
    }
}

pub struct ReactorRingsV1<'a, C, W, R> {
    state: &'a mut ReactorState<C>,
    shared: &'a Shared<W, R>,
    control_byte_budget: u64,
    crypto_byte_budget: u64,
}

impl<C: Copy, W: Copy + Send, R: Copy + Send> ReactorRingsV1<'_, C, W, R> {
    pub fn usage(&self) -> RingUsageV1 {
        RingUsageV1 {
            control_commands: (self.state.control_write - self.state.control_read) as u32,
            control_bytes: self.state.control_bytes,
            result_reservations: self.state.credits_used,
            crypto_bytes: self.state.crypto_bytes,
        }
    }

    /// Called by the reactor after the control path authenticates the command.
    pub fn enqueue_control(&mut self, command: C, bytes: u64) -> Result<(), RingError> {
        self.shared.require_healthy()?;
        let state = &mut self.state;
        let next = state
            .control_write
            .checked_add(1)
            .ok_or(RingError::SequenceExhausted)?;
        if state.control_write - state.control_read == CONTROL_RING_CELLS as u64 {
            return Err(RingError::Full);
        }
        let total = checked_charge(state.control_bytes, bytes, self.control_byte_budget)?;
        let index = (state.control_write % CONTROL_RING_CELLS as u64) as usize;
        if state.controls[index].is_some() {
            return self.shared.fault();
        }
        state.controls[index] = Some(ControlCell { command, bytes });
        state.control_bytes = total;
        state.control_write = next;
        Ok(())
    }

    /// Stop admitting crypto work. The reactor can still send control messages,
    /// let admitted workers finish and consume results during drain.
    pub fn begin_drain(&mut self) {
        self.state.draining = true;
    }

    /// The caller supplies a current session and its prepared domain handoff.
    /// Only a successful admission transfers the work and result byte credits.
    pub fn submit(
        &mut self,
        owner: CryptoOwnerV1,
        payload: W,
        input_bytes: u64,
        result_bytes: u64,
    ) -> Result<WorkTicketV1, RingError> {
        self.shared.require_healthy()?;
        let state = &mut self.state;
        if state.draining {
            return Err(RingError::AdmissionClosed);
        }
        if !owner.is_valid() {
            return Err(RingError::Invalid);
        }
        if state.work_write >= MAX_TICKET {
            return Err(RingError::SequenceExhausted);
        }
        if state.credits_used == RESULT_RING_CELLS {
            return Err(RingError::Full);
        }
        if state.credits.iter().flatten().any(|credit| {
            credit.owner.session == owner.session || credit.owner.domain_slot == owner.domain_slot
        }) {
            return Err(RingError::OwnerBusy);
        }
        let bytes = input_bytes
            .checked_add(result_bytes)
            .ok_or(RingError::ByteLimit)?;
        let total = checked_charge(state.crypto_bytes, bytes, self.crypto_byte_budget)?;
        let Some(index) = (0..CRYPTO_CELLS)
            .map(|offset| (state.reserve_cursor + offset) % CRYPTO_CELLS)
            .find(|&index| state.credits[index].is_none())
        else {
            return self.shared.fault();
        };
        let link = &self.shared.links[(state.work_write % WORK_RING_CELLS as u64) as usize];
        let slot = &self.shared.results[index];
        let link_sequence = link.sequence.load(Ordering::Acquire);
        // A worker can win the head CAS and be delayed before releasing its
        // link. A later worker's result can return a credit in the meantime.
        if link_sequence < state.work_write {
            return Err(RingError::Full);
        }
        if link_sequence != state.work_write || slot.control.load(Ordering::Acquire) != 0 {
            return self.shared.fault();
        }
        let ticket = WorkTicketV1(state.work_write + 1);
        state.credits[index] = Some(Credit {
            ticket,
            owner,
            charged_bytes: bytes,
            result_bytes,
        });
        state.credits_used += 1;
        state.crypto_bytes = total;
        state.reserve_cursor = (index + 1) % CRYPTO_CELLS;
        // SAFETY: The sole reactor owns the empty slot. A worker cannot read it
        // until the link is published and the worker claims the reserved ticket.
        unsafe {
            *slot.work.get() = Some(CryptoWorkV1 {
                ticket,
                owner,
                payload,
                result_bytes_reserved: result_bytes,
            });
        }
        slot.control.store(
            result_control(ticket, CellState::Reserved),
            Ordering::Release,
        );
        link.result_slot.store(index as u32, Ordering::Relaxed);
        state.work_write = ticket.0;
        link.sequence.store(ticket.0, Ordering::Release);
        Ok(ticket)
    }

    /// Reserve one data completion outside these rings. The caller must
    /// service control before taking another data quantum if it is due.
    pub fn reserve_data_quantum(&mut self) -> Result<(), RingError> {
        self.shared.require_healthy()?;
        if self.control_due() {
            return Err(RingError::ControlDue);
        }
        self.count_data_completion();
        Ok(())
    }

    pub fn next_event(&mut self) -> Result<Option<ReactorEventV1<C, R>>, RingError> {
        self.shared.require_healthy()?;
        if self.control_due() {
            return self.pop_control();
        }
        if let Some(completion) = self.take_completion()? {
            self.count_data_completion();
            return Ok(Some(ReactorEventV1::Crypto(completion)));
        }
        self.pop_control()
    }

    fn control_due(&self) -> bool {
        self.state.control_read != self.state.control_write
            && self.state.data_completions == DATA_COMPLETIONS_PER_CONTROL_QUANTUM
    }

    fn count_data_completion(&mut self) {
        if self.state.data_completions < DATA_COMPLETIONS_PER_CONTROL_QUANTUM {
            self.state.data_completions += 1;
        }
    }

    fn pop_control(&mut self) -> Result<Option<ReactorEventV1<C, R>>, RingError> {
        let state = &mut self.state;
        if state.control_read == state.control_write {
            return Ok(None);
        }
        let index = (state.control_read % CONTROL_RING_CELLS as u64) as usize;
        let Some(cell) = state.controls[index].take() else {
            return self.shared.fault();
        };
        let Some(bytes_left) = state.control_bytes.checked_sub(cell.bytes) else {
            return self.shared.fault();
        };
        state.control_read += 1;
        state.control_bytes = bytes_left;
        state.data_completions = 0;
        Ok(Some(ReactorEventV1::Control(cell.command)))
    }

    fn take_completion(&mut self) -> Result<Option<CompletionV1<R>>, RingError> {
        let state = &mut self.state;
        if state.credits_used == 0 {
            return Ok(None);
        }
        // Workers finish independently. A slow session does not block one that
        // has finished. The cursor services ready cells in bounded rotation.
        for offset in 0..CRYPTO_CELLS {
            let index = (state.completion_cursor + offset) % CRYPTO_CELLS;
            let slot = &self.shared.results[index];
            let control = slot.control.load(Ordering::Acquire);
            if control & STATE_MASK != CellState::Completed as u64 {
                continue;
            }
            let Some(credit) = state.credits[index] else {
                return self.shared.fault();
            };
            if control != result_control(credit.ticket, CellState::Completed) {
                return self.shared.fault();
            }
            // SAFETY: The acquire load transferred this completed result to the
            // sole reactor. The worker made its last slot access on release.
            let Some(result) = (unsafe { (*slot.result.get()).take() }) else {
                return self.shared.fault();
            };
            if result.bytes > credit.result_bytes {
                return self.shared.fault();
            }
            let Some(bytes_left) = state.crypto_bytes.checked_sub(credit.charged_bytes) else {
                return self.shared.fault();
            };
            state.credits[index] = None;
            state.credits_used -= 1;
            state.crypto_bytes = bytes_left;
            state.completion_cursor = (index + 1) % CRYPTO_CELLS;
            slot.control.store(0, Ordering::Release);
            return Ok(Some(CompletionV1 {
                ticket: credit.ticket,
                owner: credit.owner,
                result,
            }));
        }
        Ok(None)
    }
}

fn checked_charge(current: u64, bytes: u64, capacity: u64) -> Result<u64, RingError> {
    current
        .checked_add(bytes)
        .filter(|&total| total <= capacity)
        .ok_or(RingError::ByteLimit)
}

pub struct CryptoWorkerV1<'a, W, R> {
    shared: &'a Shared<W, R>,
    ordinal: u32,
}

impl<W: Copy + Send, R: Copy + Send> CryptoWorkerV1<'_, W, R> {
    pub fn ordinal(&self) -> u32 {
        self.ordinal
    }

    /// A worker gets the exact work once and returns one immutable result.
    /// The caller validates the domain lease before any access to TLS state.
    pub fn run_one(
        &mut self,
        execute: impl FnOnce(CryptoWorkV1<W>) -> CryptoResultV1<R>,
    ) -> Result<bool, RingError> {
        self.shared.require_healthy()?;
        let Some((ticket, index)) = self.shared.take_link() else {
            return Ok(false);
        };
        let Some(slot) = self.shared.results.get(index) else {
            return self.shared.fault();
        };
        let claimed = result_control(ticket, CellState::Claimed);
        if slot
            .control
            .compare_exchange(
                result_control(ticket, CellState::Reserved),
                claimed,
                Ordering::AcqRel,
                Ordering::Acquire,
            )
            .is_err()
        {
            return self.shared.fault();
        }
        let mut guard = ClaimGuard {
            faulted: &self.shared.faulted,
            published: false,
        };
        // SAFETY: This worker won the exact reservation. No other handle
        // touches either payload until this worker publishes the result.
        let Some(work) = (unsafe { (*slot.work.get()).take() }) else {
            return self.shared.fault();
        };
        if work.ticket != ticket {
            return self.shared.fault();
        }
        let result = execute(work);
        if result.bytes > work.result_bytes_reserved {
            // An impossible worker result retains the reservation. Reusing it
            // could return another session's lease to the reactor.
            return self.shared.fault();
        }
        self.shared.require_healthy()?;
        // SAFETY: The exact ticket remains CLAIMED by this worker; the reactor
        // can read only after the release below.
        unsafe {
            *slot.result.get() = Some(result);
        }
        slot.control.store(
            result_control(ticket, CellState::Completed),
            Ordering::Release,
        );
        guard.published = true;
        Ok(true)
    }
}

struct ClaimGuard<'a> {
    faulted: &'a AtomicBool,
    published: bool,
}

impl Drop for ClaimGuard<'_> {
    fn drop(&mut self) {
        if !self.published {
            self.faulted.store(true, Ordering::Release);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn owner(slot: u32) -> CryptoOwnerV1 {
        CryptoOwnerV1 {
            session: CryptoSessionV1::Peer(slot),
            session_generation: 1,
            tls_substate_generation: 1,
            domain_slot: slot + 2,
            domain_generation: 1,
            lease_generation: 1,
            handoff_generation: 1,
        }
    }

    #[test]
    fn a_full_work_link_does_not_use_the_credit_returned_by_another_worker() {
        let mut rings = BrokerRingsV1::<u8, u32, u32>::new();
        let mut owners = rings.bind(2, 1, 4_096).unwrap();
        for slot in 0..WORK_RING_CELLS {
            owners.reactor.submit(owner(slot), slot, 1, 1).unwrap();
        }
        let shared = owners.reactor.shared;
        // Pause worker 0 between the head CAS and release of work link 0.
        shared
            .head
            .compare_exchange(0, 1, Ordering::Relaxed, Ordering::Relaxed)
            .unwrap();
        owners.workers[1]
            .as_mut()
            .unwrap()
            .run_one(|job| {
                assert_eq!(job.payload, 1);
                CryptoResultV1 {
                    payload: job.payload,
                    bytes: 1,
                }
            })
            .unwrap();
        assert!(matches!(
            owners.reactor.next_event(),
            Ok(Some(ReactorEventV1::Crypto(_)))
        ));
        let held = owners.reactor.usage();
        let extra = owner(WORK_RING_CELLS);
        assert_eq!(owners.reactor.submit(extra, 0, 1, 1), Err(RingError::Full));
        assert_eq!(owners.reactor.usage(), held);

        // The first worker's reservation stays live when it releases the link.
        shared.links[0]
            .sequence
            .store(u64::from(WORK_RING_CELLS), Ordering::Release);
        assert!(owners.reactor.submit(extra, 0, 1, 1).is_ok());
        assert_eq!(owners.reactor.usage().result_reservations, WORK_RING_CELLS);
    }

    #[test]
    fn exhausting_the_sequence_does_not_alias_or_discard_admitted_work() {
        let mut rings = BrokerRingsV1::<u8, u32, u32>::new();
        let mut owners = rings.bind(1, 1, 2).unwrap();
        let reactor = &mut owners.reactor;
        // Start with an empty pair of rings at the last usable sequence.
        let tail = MAX_TICKET - 1;
        reactor.state.work_write = tail;
        reactor.shared.head.store(tail, Ordering::Relaxed);
        for position in tail..tail + WORK_RING_CELLS as u64 {
            let index = (position % WORK_RING_CELLS as u64) as usize;
            reactor.shared.links[index]
                .sequence
                .store(position, Ordering::Relaxed);
        }
        reactor.state.control_read = u64::MAX - 1;
        reactor.state.control_write = u64::MAX - 1;

        assert_eq!(
            reactor.submit(owner(0), 7, 1, 1),
            Ok(WorkTicketV1(MAX_TICKET))
        );
        reactor.enqueue_control(1, 1).unwrap();
        let outstanding = reactor.usage();
        assert_eq!(
            reactor.submit(owner(1), 8, 0, 0),
            Err(RingError::SequenceExhausted)
        );
        assert_eq!(
            reactor.enqueue_control(2, 0),
            Err(RingError::SequenceExhausted)
        );
        assert_eq!(reactor.usage(), outstanding);

        owners.workers[0]
            .as_mut()
            .unwrap()
            .run_one(|job| CryptoResultV1 {
                payload: job.payload,
                bytes: 1,
            })
            .unwrap();
        let Some(ReactorEventV1::Crypto(result)) = reactor.next_event().unwrap() else {
            panic!("last ticket did not complete");
        };
        assert_eq!(result.ticket, WorkTicketV1(MAX_TICKET));
        assert_eq!(result.result.payload, 7);
        assert_eq!(reactor.next_event(), Ok(Some(ReactorEventV1::Control(1))));
        assert_eq!(reactor.next_event(), Ok(None));
        assert_eq!(
            reactor.submit(owner(1), 8, 0, 0),
            Err(RingError::SequenceExhausted)
        );
        assert_eq!(
            reactor.enqueue_control(2, 0),
            Err(RingError::SequenceExhausted)
        );
    }
}
