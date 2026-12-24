use core::convert::TryInto;

pub const CREDENTIAL_HEADER_BYTES: usize = 320;
pub const MAX_CREDENTIAL_BUNDLE_BYTES: usize = 8_544;
pub const REQUIRED_MEMFD_SEALS: u32 = 0x000f;
pub const HANDOFF_TIMEOUT_NS: u64 = 5_000_000_000;
pub const TLS_CREDENTIAL_VALID: u16 = 128;
pub const PUBLIC_PROJECTION_MAX_BYTES: usize = 16_384;
pub const PUBLIC_PROJECTION_VALIDITY_INSTANT: u64 = 1_767_268_800;
pub const PUBLIC_PROJECTION_MAGIC: &[u8] = b"T4TLSP01";

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Reject {
    Size,
    Header,
    Credential,
    Seal,
    Descriptor,
    Ancillary,
    Generation,
    Deadline,
    Binding,
    CloseOrder,
    Replay,
    State,
    Projection,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CredentialBundleHeaderV1 {
    pub total_bytes: u32,
    pub leaf_der_offset: u32,
    pub leaf_der_bytes: u32,
    pub intermediate_der_offset: u32,
    pub intermediate_der_bytes: u32,
    pub seed_offset: u32,
    pub cluster_uuid: [u8; 16],
    pub node_id: u32,
    pub node_epoch: u64,
    pub authority_epoch: u64,
    pub membership_version: u64,
    pub not_before: u64,
    pub not_after: u64,
    pub bootstrap_digest: [u8; 32],
    pub authority_manifest_digest: [u8; 32],
    pub leaf_cert_digest: [u8; 32],
    pub intermediate_cert_digest: [u8; 32],
    pub leaf_spki_digest: [u8; 32],
    pub credential_profile_digest: [u8; 32],
}

impl CredentialBundleHeaderV1 {
    pub fn parse_public_header(raw: &[u8]) -> Result<Self, Reject> {
        if raw.len() != CREDENTIAL_HEADER_BYTES || &raw[0..8] != b"T4TLSC01" ||
            read_u16(raw, 8)? != 1 || read_u16(raw, 10)? != 320 ||
            read_u32(raw, 12)? != 0 || read_u32(raw, 40)? != 32 ||
            read_u32(raw, 44)? != 0 || raw[304..320].iter().any(|byte| *byte != 0) {
            return Err(Reject::Header);
        }
        let header = Self {
            total_bytes: read_u32(raw, 16)?,
            leaf_der_offset: read_u32(raw, 20)?,
            leaf_der_bytes: read_u32(raw, 24)?,
            intermediate_der_offset: read_u32(raw, 28)?,
            intermediate_der_bytes: read_u32(raw, 32)?,
            seed_offset: read_u32(raw, 36)?,
            cluster_uuid: read_array(raw, 48)?,
            node_id: read_u32(raw, 64)?,
            node_epoch: read_u64(raw, 72)?,
            authority_epoch: read_u64(raw, 80)?,
            membership_version: read_u64(raw, 88)?,
            not_before: read_u64(raw, 96)?,
            not_after: read_u64(raw, 104)?,
            bootstrap_digest: read_array(raw, 112)?,
            authority_manifest_digest: read_array(raw, 144)?,
            leaf_cert_digest: read_array(raw, 176)?,
            intermediate_cert_digest: read_array(raw, 208)?,
            leaf_spki_digest: read_array(raw, 240)?,
            credential_profile_digest: read_array(raw, 272)?,
        };
        header.validate_layout()?;
        Ok(header)
    }

    fn validate_layout(self) -> Result<(), Reject> {
        if self.total_bytes as usize > MAX_CREDENTIAL_BUNDLE_BYTES ||
            self.total_bytes as usize <= CREDENTIAL_HEADER_BYTES ||
            self.leaf_der_bytes == 0 || self.leaf_der_bytes > 4_096 ||
            self.intermediate_der_bytes == 0 || self.intermediate_der_bytes > 4_096 ||
            self.leaf_der_offset != CREDENTIAL_HEADER_BYTES as u32 ||
            self.leaf_der_offset % 8 != 0 || self.intermediate_der_offset % 8 != 0 ||
            self.seed_offset % 8 != 0 {
            return Err(Reject::Size);
        }
        let leaf_end = self
            .leaf_der_offset
            .checked_add(self.leaf_der_bytes)
            .ok_or(Reject::Size)?;
        let intermediate_end = self
            .intermediate_der_offset
            .checked_add(self.intermediate_der_bytes)
            .ok_or(Reject::Size)?;
        let seed_end = self.seed_offset.checked_add(32).ok_or(Reject::Size)?;
        if align8(leaf_end)? != self.intermediate_der_offset ||
            align8(intermediate_end)? != self.seed_offset || seed_end != self.total_bytes {
            return Err(Reject::Size);
        }
        if !valid_uuid_v4(self.cluster_uuid) || self.node_id == 0 || self.node_epoch == 0 ||
            self.authority_epoch == 0 || self.membership_version == 0 ||
            self.not_before >= self.not_after || self.bootstrap_digest == [0; 32] ||
            self.authority_manifest_digest == [0; 32] || self.leaf_cert_digest == [0; 32] ||
            self.intermediate_cert_digest == [0; 32] || self.leaf_spki_digest == [0; 32] ||
            self.credential_profile_digest == [0; 32] {
            return Err(Reject::Credential);
        }
        Ok(())
    }
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CredentialExpectationV1 {
    pub cluster_uuid: [u8; 16],
    pub node_id: u32,
    pub node_epoch: u64,
    pub authority_epoch: u64,
    pub membership_floor: u64,
    pub bootstrap_digest: [u8; 32],
    pub authority_manifest_digest: [u8; 32],
    pub leaf_spki_digest: [u8; 32],
    pub credential_profile_digest: [u8; 32],
    pub public_bundle_digest: [u8; 32],
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CredentialFdObservationV1 {
    pub credentials_cmsg_count: u8,
    pub rights_cmsg_count: u8,
    pub received_fd_count: u8,
    pub msg_trunc: bool,
    pub cmsg_trunc: bool,
    pub fd_handle: u64,
    pub regular_memfd: bool,
    pub seals: u32,
    pub exact_size: u32,
    pub offset: u64,
}

impl CredentialFdObservationV1 {
    pub fn validate(self, expected_size: u32) -> Result<(), Reject> {
        if self.credentials_cmsg_count != 1 || self.rights_cmsg_count != 1 ||
            self.received_fd_count != 1 || self.msg_trunc || self.cmsg_trunc {
            return Err(Reject::Ancillary);
        }
        if self.fd_handle == 0 || !self.regular_memfd ||
            self.seals & REQUIRED_MEMFD_SEALS != REQUIRED_MEMFD_SEALS ||
            self.exact_size != expected_size || self.offset != 0 {
            return Err(Reject::Descriptor);
        }
        Ok(())
    }
}

pub trait CredentialAdopterV1 {
    fn verify_chain_seed_and_lock(
        &self,
        fd_handle: u64,
        header: CredentialBundleHeaderV1,
        expectation: CredentialExpectationV1,
    ) -> Option<CredentialAdoptionReceiptV1>;
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct CredentialAdoptionReceiptV1 {
    pub locked_signer_handle: u64,
    pub public_bundle_digest: [u8; 32],
    pub received_fd_closed: bool,
    pub temporary_bytes_zeroed: bool,
}

pub struct AdoptedCredentialV1 {
    locked_signer_handle: u64,
    total_bytes: u32,
    public_bundle_digest: [u8; 32],
    authority_manifest_digest: [u8; 32],
    leaf_spki_digest: [u8; 32],
    credential_profile_digest: [u8; 32],
}

impl AdoptedCredentialV1 {
    pub fn public_bundle_digest(&self) -> [u8; 32] {
        self.public_bundle_digest
    }

    pub fn leaf_spki_digest(&self) -> [u8; 32] {
        self.leaf_spki_digest
    }

    pub fn total_bytes(&self) -> u32 {
        self.total_bytes
    }

    pub(crate) fn signer_parts(self) -> (u64, [u8; 32], [u8; 32]) {
        (
            self.locked_signer_handle,
            self.leaf_spki_digest,
            self.credential_profile_digest,
        )
    }
}

pub fn adopt_credential_v1<A: CredentialAdopterV1>(
    adopter: &A,
    public_header: &[u8],
    fd: CredentialFdObservationV1,
    expectation: CredentialExpectationV1,
) -> Result<AdoptedCredentialV1, Reject> {
    let header = CredentialBundleHeaderV1::parse_public_header(public_header)?;
    fd.validate(header.total_bytes)?;
    if header.cluster_uuid != expectation.cluster_uuid || header.node_id != expectation.node_id ||
        header.node_epoch != expectation.node_epoch ||
        header.authority_epoch != expectation.authority_epoch ||
        header.membership_version < expectation.membership_floor ||
        header.bootstrap_digest != expectation.bootstrap_digest ||
        header.authority_manifest_digest != expectation.authority_manifest_digest ||
        header.leaf_spki_digest != expectation.leaf_spki_digest ||
        header.credential_profile_digest != expectation.credential_profile_digest {
        return Err(Reject::Binding);
    }
    let receipt = adopter
        .verify_chain_seed_and_lock(fd.fd_handle, header, expectation)
        .ok_or(Reject::Credential)?;
    if receipt.locked_signer_handle == 0 ||
        receipt.public_bundle_digest != expectation.public_bundle_digest ||
        !receipt.received_fd_closed || !receipt.temporary_bytes_zeroed {
        return Err(Reject::CloseOrder);
    }
    Ok(AdoptedCredentialV1 {
        locked_signer_handle: receipt.locked_signer_handle,
        total_bytes: header.total_bytes,
        public_bundle_digest: receipt.public_bundle_digest,
        authority_manifest_digest: header.authority_manifest_digest,
        leaf_spki_digest: header.leaf_spki_digest,
        credential_profile_digest: header.credential_profile_digest,
    })
}

#[repr(u8)]
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum HandoffStateV1 {
    NeedAuthority = 1,
    NeedAdopt = 2,
    AdoptedWaitSenderClose = 3,
    Active = 4,
    Failed = 5,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct HandoffRequestV1 {
    pub operation: u32,
    pub request_generation: u64,
    pub expected_root_generation: u64,
    pub object_bytes: u32,
    pub object_digest: [u8; 32],
    pub handoff_nonce: [u8; 32],
    pub absolute_deadline_ns: u64,
    pub operation_timeout_ns: u64,
    pub has_fd: bool,
    pub credentials_cmsg_count: u8,
    pub rights_cmsg_count: u8,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
struct HandoffBindingV1 {
    root_generation: u64,
    object_bytes: u32,
    object_digest: [u8; 32],
    handoff_nonce: [u8; 32],
    deadline_ns: u64,
}

pub trait LauncherCloseVerifierV1 {
    fn verify_original_closed(&self, binding_digest: [u8; 32]) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct LauncherCloseProofV1 {
    binding_digest: [u8; 32],
}

pub fn verify_launcher_close_v1<V: LauncherCloseVerifierV1>(
    verifier: &V,
    binding_digest: [u8; 32],
) -> Result<LauncherCloseProofV1, Reject> {
    if binding_digest == [0; 32] || !verifier.verify_original_closed(binding_digest) {
        return Err(Reject::CloseOrder);
    }
    Ok(LauncherCloseProofV1 { binding_digest })
}

pub struct CredentialHandoffMachineV1 {
    pub state: HandoffStateV1,
    pub request_generation: u64,
    pub root_generation: u64,
    pub authority_manifest_digest: [u8; 32],
    pub tls_credential_valid: bool,
    binding: Option<HandoffBindingV1>,
    close_binding_digest: [u8; 32],
    adopted: Option<AdoptedCredentialV1>,
}

impl CredentialHandoffMachineV1 {
    pub const fn new(root_generation: u64) -> Self {
        Self {
            state: HandoffStateV1::NeedAuthority,
            request_generation: 0,
            root_generation,
            authority_manifest_digest: [0; 32],
            tls_credential_valid: false,
            binding: None,
            close_binding_digest: [0; 32],
            adopted: None,
        }
    }

    pub fn authority_installed(
        &mut self,
        request_generation: u64,
        authority_manifest_digest: [u8; 32],
    ) -> Result<(), Reject> {
        if self.state != HandoffStateV1::NeedAuthority || request_generation != 1 ||
            authority_manifest_digest == [0; 32] || self.root_generation == 0 {
            return Err(Reject::Generation);
        }
        self.request_generation = 1;
        self.authority_manifest_digest = authority_manifest_digest;
        self.state = HandoffStateV1::NeedAdopt;
        Ok(())
    }

    pub fn adopt(
        &mut self,
        request: HandoffRequestV1,
        now_ns: u64,
        close_binding_digest: [u8; 32],
        adopted: AdoptedCredentialV1,
    ) -> Result<(), Reject> {
        validate_adopt_request(self, request, now_ns)?;
        if close_binding_digest == [0; 32] || adopted.total_bytes() != request.object_bytes ||
            adopted.public_bundle_digest() != request.object_digest ||
            adopted.authority_manifest_digest != self.authority_manifest_digest {
            return Err(Reject::Binding);
        }
        self.binding = Some(HandoffBindingV1 {
            root_generation: request.expected_root_generation,
            object_bytes: request.object_bytes,
            object_digest: request.object_digest,
            handoff_nonce: request.handoff_nonce,
            deadline_ns: request.absolute_deadline_ns,
        });
        self.close_binding_digest = close_binding_digest;
        self.adopted = Some(adopted);
        self.request_generation = 2;
        self.state = HandoffStateV1::AdoptedWaitSenderClose;
        Ok(())
    }

    pub fn confirm_sender_closed(
        &mut self,
        request: HandoffRequestV1,
        now_ns: u64,
        proof: LauncherCloseProofV1,
    ) -> Result<(), Reject> {
        let binding = self.binding.ok_or(Reject::State)?;
        if self.state != HandoffStateV1::AdoptedWaitSenderClose ||
            request.operation != 7 || request.request_generation != 3 ||
            request.expected_root_generation != binding.root_generation ||
            request.object_bytes != binding.object_bytes ||
            request.object_digest != binding.object_digest ||
            request.handoff_nonce != binding.handoff_nonce ||
            request.absolute_deadline_ns != binding.deadline_ns ||
            request.operation_timeout_ns != HANDOFF_TIMEOUT_NS || request.has_fd ||
            request.credentials_cmsg_count != 1 || request.rights_cmsg_count != 0 ||
            now_ns >= binding.deadline_ns || proof.binding_digest != self.close_binding_digest {
            return Err(Reject::Binding);
        }
        self.request_generation = 3;
        self.state = HandoffStateV1::Active;
        self.tls_credential_valid = true;
        self.binding = None;
        Ok(())
    }

    pub fn take_active_credential(&mut self) -> Result<AdoptedCredentialV1, Reject> {
        if self.state != HandoffStateV1::Active || !self.tls_credential_valid {
            return Err(Reject::State);
        }
        self.adopted.take().ok_or(Reject::State)
    }
}

pub trait PublicProjectionParserV1 {
    fn validate_strict_jcs(&self, jcs: &[u8], validity_instant: u64) -> bool;
}

#[derive(Debug, Eq, PartialEq)]
pub struct VerifiedPublicProjectionV1 {
    bytes: usize,
}

impl VerifiedPublicProjectionV1 {
    pub fn bytes(&self) -> usize {
        self.bytes
    }
}

pub fn verify_public_projection_v1<P: PublicProjectionParserV1>(
    parser: &P,
    jcs: &[u8],
) -> Result<VerifiedPublicProjectionV1, Reject> {
    if jcs.is_empty() || jcs.len() > PUBLIC_PROJECTION_MAX_BYTES || jcs[0] != b'{' ||
        jcs.starts_with(b"T4TLSC01") || jcs.iter().any(|byte| *byte == b'\r') ||
        jcs.starts_with(&[0xef, 0xbb, 0xbf]) ||
        !parser.validate_strict_jcs(jcs, PUBLIC_PROJECTION_VALIDITY_INSTANT) {
        return Err(Reject::Projection);
    }
    Ok(VerifiedPublicProjectionV1 { bytes: jcs.len() })
}

fn validate_adopt_request(
    machine: &CredentialHandoffMachineV1,
    request: HandoffRequestV1,
    now_ns: u64,
) -> Result<(), Reject> {
    if machine.state != HandoffStateV1::NeedAdopt || machine.request_generation != 1 ||
        request.operation != 6 || request.request_generation != 2 ||
        request.expected_root_generation != machine.root_generation ||
        request.object_bytes == 0 || request.object_digest == [0; 32] ||
        request.handoff_nonce == [0; 32] || request.operation_timeout_ns != HANDOFF_TIMEOUT_NS ||
        !request.has_fd || request.credentials_cmsg_count != 1 ||
        request.rights_cmsg_count != 1 || now_ns >= request.absolute_deadline_ns {
        return Err(Reject::Binding);
    }
    let maximum = now_ns
        .checked_add(HANDOFF_TIMEOUT_NS)
        .ok_or(Reject::Deadline)?;
    if request.absolute_deadline_ns > maximum {
        return Err(Reject::Deadline);
    }
    Ok(())
}

fn valid_uuid_v4(uuid: [u8; 16]) -> bool {
    uuid != [0; 16] && uuid[6] >> 4 == 4 && uuid[8] & 0xc0 == 0x80
}

fn align8(value: u32) -> Result<u32, Reject> {
    value.checked_add(7).map(|item| item & !7).ok_or(Reject::Size)
}

fn read_u16(raw: &[u8], offset: usize) -> Result<u16, Reject> {
    let bytes: [u8; 2] = raw
        .get(offset..offset + 2)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok(u16::from_be_bytes(bytes))
}

fn read_u32(raw: &[u8], offset: usize) -> Result<u32, Reject> {
    let bytes: [u8; 4] = raw
        .get(offset..offset + 4)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok(u32::from_be_bytes(bytes))
}

fn read_u64(raw: &[u8], offset: usize) -> Result<u64, Reject> {
    let bytes: [u8; 8] = raw
        .get(offset..offset + 8)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)?;
    Ok(u64::from_be_bytes(bytes))
}

fn read_array<const N: usize>(raw: &[u8], offset: usize) -> Result<[u8; N], Reject> {
    raw.get(offset..offset + N)
        .ok_or(Reject::Size)?
        .try_into()
        .map_err(|_| Reject::Size)
}
