use crate::credential_handoff::AdoptedCredentialV1;

pub const SIGNER_MAPPING_BYTES: usize = 53_248;
pub const SIGNER_INTERIOR_BYTES: usize = 45_056;
pub const SIGNER_LANE_COUNT: usize = 8;
pub const SIGNER_LANE_BYTES: usize = 4_096;
pub const ED25519_SCHEME: u16 = 0x0807;
pub const TLS_AES_128_GCM_SHA256: u16 = 0x1301;
pub const TLS_AES_256_GCM_SHA384: u16 = 0x1302;
pub const TLS_CHACHA20_POLY1305_SHA256: u16 = 0x1303;
pub const SIGNER_DEADLINE_NS: u64 = 5_000_000_000;

const SERVER_CONTEXT: &[u8] = b"TLS 1.3, server CertificateVerify";
const CLIENT_CONTEXT: &[u8] = b"TLS 1.3, client CertificateVerify";

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Custody,
    AdmissionBusy,
    Binding,
    Suite,
    Transcript,
    Deadline,
    State,
    SecondSign,
    Backend,
    Generation,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum CertificateRoleV1 {
    Client = 1,
    Server = 2,
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum SignerLaneStateV1 {
    Free = 0,
    Reserved = 1,
    Signing = 2,
    Complete = 3,
    Releasing = 4,
    Retired = 5,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SignerMappingObservationV1 {
    pub mapping_bytes: usize,
    pub interior_bytes: usize,
    pub guard_page_count: u8,
    pub scratch_lane_count: u8,
    pub every_interior_page_locked: bool,
    pub every_interior_page_dontdump: bool,
    pub every_interior_page_wipeonfork: bool,
    pub dumpable_zero: bool,
    pub core_limit_zero: bool,
    pub adoption_page_zeroed_and_reread: bool,
    pub derived_public_matches_leaf: bool,
}

impl SignerMappingObservationV1 {
    fn validate(self) -> Result<(), Reject> {
        if self.mapping_bytes != SIGNER_MAPPING_BYTES ||
            self.interior_bytes != SIGNER_INTERIOR_BYTES || self.guard_page_count != 2 ||
            self.scratch_lane_count as usize != SIGNER_LANE_COUNT ||
            !self.every_interior_page_locked || !self.every_interior_page_dontdump ||
            !self.every_interior_page_wipeonfork || !self.dumpable_zero ||
            !self.core_limit_zero || !self.adoption_page_zeroed_and_reread ||
            !self.derived_public_matches_leaf {
            return Err(Reject::Custody);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SignerBindingV1 {
    pub role: CertificateRoleV1,
    pub session_handle: u64,
    pub session_generation: u32,
    pub tls_generation: u32,
    pub suite: u16,
    pub absolute_deadline_ns: u64,
}

impl SignerBindingV1 {
    fn validate(self, now_ns: u64) -> Result<(), Reject> {
        if self.session_handle == 0 || self.session_generation == 0 ||
            self.tls_generation == 0 || self.absolute_deadline_ns <= now_ns {
            return Err(Reject::Binding);
        }
        let maximum = now_ns
            .checked_add(SIGNER_DEADLINE_NS)
            .ok_or(Reject::Deadline)?;
        if self.absolute_deadline_ns > maximum {
            return Err(Reject::Deadline);
        }
        transcript_bytes_for_suite(self.suite)?;
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
struct SignerLaneV1 {
    state: SignerLaneStateV1,
    generation: u32,
    binding: Option<SignerBindingV1>,
    signed: bool,
}

impl SignerLaneV1 {
    const FREE: Self = Self {
        state: SignerLaneStateV1::Free,
        generation: 0,
        binding: None,
        signed: false,
    };
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct SignerLaneHandleV1 {
    pub index: u8,
    pub generation: u32,
}

pub struct CertificateVerifyInputV1<'a> {
    pub locked_signer_handle: u64,
    pub scheme: u16,
    pub suite: u16,
    pub role: CertificateRoleV1,
    pub message: &'a [u8],
}

pub trait CertificateVerifyBackendV1 {
    fn sign(&self, input: CertificateVerifyInputV1<'_>) -> Option<[u8; 64]>;
}

pub struct OpaqueLockedEd25519SignerV1 {
    locked_signer_handle: u64,
    leaf_spki_digest: [u8; 32],
    credential_profile_digest: [u8; 32],
    lanes: [SignerLaneV1; SIGNER_LANE_COUNT],
    admission_open: bool,
}

impl OpaqueLockedEd25519SignerV1 {
    pub fn adopt(
        credential: AdoptedCredentialV1,
        observation: SignerMappingObservationV1,
    ) -> Result<Self, Reject> {
        observation.validate()?;
        let (locked_signer_handle, leaf_spki_digest, credential_profile_digest) =
            credential.signer_parts();
        if locked_signer_handle == 0 || leaf_spki_digest == [0; 32] ||
            credential_profile_digest == [0; 32] {
            return Err(Reject::Custody);
        }
        Ok(Self {
            locked_signer_handle,
            leaf_spki_digest,
            credential_profile_digest,
            lanes: [SignerLaneV1::FREE; SIGNER_LANE_COUNT],
            admission_open: true,
        })
    }

    pub fn leaf_spki_digest(&self) -> [u8; 32] {
        self.leaf_spki_digest
    }

    pub fn credential_profile_digest(&self) -> [u8; 32] {
        self.credential_profile_digest
    }

    pub fn reserve_lane(
        &mut self,
        binding: SignerBindingV1,
        now_ns: u64,
    ) -> Result<SignerLaneHandleV1, Reject> {
        if !self.admission_open {
            return Err(Reject::State);
        }
        binding.validate(now_ns)?;
        for index in 0..SIGNER_LANE_COUNT {
            if self.lanes[index].state != SignerLaneStateV1::Free {
                continue;
            }
            let generation = match self.lanes[index].generation.checked_add(1) {
                Some(value) if value != 0 => value,
                _ => {
                    self.lanes[index].state = SignerLaneStateV1::Retired;
                    continue;
                }
            };
            self.lanes[index] = SignerLaneV1 {
                state: SignerLaneStateV1::Reserved,
                generation,
                binding: Some(binding),
                signed: false,
            };
            return Ok(SignerLaneHandleV1 {
                index: index as u8,
                generation,
            });
        }
        Err(Reject::AdmissionBusy)
    }

    pub fn sign_certificate_verify<B: CertificateVerifyBackendV1>(
        &mut self,
        backend: &B,
        lane_handle: SignerLaneHandleV1,
        binding: SignerBindingV1,
        transcript_hash: &[u8],
        now_ns: u64,
    ) -> Result<[u8; 64], Reject> {
        let index = lane_handle.index as usize;
        if index >= SIGNER_LANE_COUNT {
            return Err(Reject::Binding);
        }
        let lane = self.lanes[index];
        if lane.generation != lane_handle.generation || lane.binding != Some(binding) {
            return Err(Reject::Binding);
        }
        if lane.state != SignerLaneStateV1::Reserved {
            return if lane.signed {
                Err(Reject::SecondSign)
            } else {
                Err(Reject::State)
            };
        }
        if now_ns >= binding.absolute_deadline_ns {
            return Err(Reject::Deadline);
        }
        let transcript_bytes = transcript_bytes_for_suite(binding.suite)?;
        if transcript_hash.len() != transcript_bytes {
            return Err(Reject::Transcript);
        }
        let context = match binding.role {
            CertificateRoleV1::Client => CLIENT_CONTEXT,
            CertificateRoleV1::Server => SERVER_CONTEXT,
        };
        let mut message = [0u8; 146];
        message[0..64].fill(0x20);
        message[64..64 + context.len()].copy_from_slice(context);
        let separator = 64 + context.len();
        message[separator] = 0;
        let message_bytes = separator + 1 + transcript_bytes;
        message[separator + 1..message_bytes].copy_from_slice(transcript_hash);

        self.lanes[index].state = SignerLaneStateV1::Signing;
        let signature = backend.sign(CertificateVerifyInputV1 {
            locked_signer_handle: self.locked_signer_handle,
            scheme: ED25519_SCHEME,
            suite: binding.suite,
            role: binding.role,
            message: &message[..message_bytes],
        });
        message.fill(0);
        let signature = match signature {
            Some(value) => value,
            None => {
                self.lanes[index].state = SignerLaneStateV1::Retired;
                return Err(Reject::Backend);
            }
        };
        self.lanes[index].signed = true;
        self.lanes[index].state = SignerLaneStateV1::Complete;
        Ok(signature)
    }

    pub fn release_lane(&mut self, handle: SignerLaneHandleV1) -> Result<(), Reject> {
        let index = handle.index as usize;
        if index >= SIGNER_LANE_COUNT || self.lanes[index].generation != handle.generation ||
            self.lanes[index].state != SignerLaneStateV1::Complete {
            return Err(Reject::Binding);
        }
        self.lanes[index].state = SignerLaneStateV1::Releasing;
        self.lanes[index].binding = None;
        self.lanes[index].signed = false;
        self.lanes[index].state = SignerLaneStateV1::Free;
        Ok(())
    }

    pub fn close_admission(&mut self) {
        self.admission_open = false;
    }

    pub fn lane_state(&self, index: usize) -> Option<SignerLaneStateV1> {
        self.lanes.get(index).map(|lane| lane.state)
    }
}

fn transcript_bytes_for_suite(suite: u16) -> Result<usize, Reject> {
    match suite {
        TLS_AES_128_GCM_SHA256 | TLS_CHACHA20_POLY1305_SHA256 => Ok(32),
        TLS_AES_256_GCM_SHA384 => Ok(48),
        _ => Err(Reject::Suite),
    }
}
