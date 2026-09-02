# Shared runtime digest cascade authority successor

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v62.json` with exact SHA-256
`ff6c1c946993efda2b5036e3dc6106613ae6294546aa5715e0323bd414127592`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v63.json`.

## Reproduced defect

V62 selects `V1-042#implementation`, but four active architecture documents
still declare `PENDING_SHARED_DIGEST_CASCADE`. Their canonical blocks mix
superseded Task, Actor, Memory, Kernel, Island, registry, and terminal digest
literals with newer leaves. Current source, TOBJ rows, and all four Linux RTM
declarations retain the mixed values. A restamp or compatibility alias would
not make those bytes canonical.

The affected authored task literals occur in 18 tasks. Their minimal
invalidation is not the descendants of one phase. It is the exact descendant
union of `V1-040#implementation`, `V1-076A#implementation`, and
`V1-032R#implementation`. In canonical
`(execution_epoch, unified_barrier, lane_rank, id)` order, the first ready
phase is `V1-040#implementation`.

## Canonical replacement rule

Read each existing `text` authority block as literal UTF-8. Keep its displayed
field order and one LF after every field, including the last. Replace only an
exact 64-lowercase-hex predecessor token. Hash the full projected block. Feed
each changed producer digest to its declared consumers until the fixed point
does not change. The historical Kernel reactor-layout token
`e42ccc00bace28fe844ccff407c4bf6605845f7e457dc1977e3c4d28636662b2`
denotes the current reactor descriptor contract and therefore projects to
`c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd`.

The direct leaf replacements are the current Task result, Actor entry,
Actor/Task composite, TD-003-O registry, Memory full provider, lifecycle,
domain binding, typed-owner directory, scope-ref, terminal inventory, Island
backing-provider, remote-route, and Kernel reactor values already frozen by
their active producer contracts. Old semantic aliases project to their one
current canonical producer. No source architecture file is text-restamped.

## Exact 24-block fixed point

| Contract | Superseded SHA-256 | Active SHA-256 |
| --- | --- | --- |
| Actor distribution | `45d7d2795cf0d0be67ee86f4852180673fc91f8800e2135be5ad9d3e83cadce0` | `5d8e286ed8f554087e17df0961d736543e05126dda8d370e480b876bb00c7e0f` |
| Actor relations | `f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee` | `2f6799bd477f351a531f97122f9869141313a87db690dd0ed9e73e201cf7aee4` |
| Terminal core | `d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66` | `a2e08ad10360a80e0e8a70a32f5d3a02e32ec577036fd17a13e0d002bc7a80fd` |
| Terminal structured | `0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51` | `799907b9c19a18d5d442f9bbe2702afe2372d55dfe9c98f6a71185a92818cf31` |
| Terminal relations | `ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227` | `2b3b4e11ee3b719c7a039099bdc1018d6a2e29d4ac20e7811aa632d3b48eb852` |
| Terminal Kernel Actor | `8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361` | `8cb9cb7e3db7c95286d85394043827449295ad893c4e0961bf97160ea5c04414` |
| Terminal Kernel scope | `a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce` | `0932b646eb3446b2d0ed257ff6177a000b4ebccb75337f6b1cfd0fea4ae7c8a3` |
| Terminal supervision | `c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84` | `55e6b472fdee3235568d09e4cc49a81e44d65a26fa574a03e0131fcb614d6aa0` |
| Actor integrated | `b6c761cb61a5201f11af220e773386311123b77c2d05512e68e62a6535b85048` | `a49a971e815989f9881f573f6c41d3535bef8ce230cf0a50ce207c51d034ee06` |
| Actor base | `39bb0d75e6a7b5ae7f2df6a373fc0ede999636e15186af2698d55522f15bbc37` | `a41a813644264ad00487c940b8d0cb986c4db6a6cf188de3eefba12745668404` |
| Structured scope | `3a887690bf41c20123d46afec8f1dfdf10dc9885705dbbe63a28d6233d077c7d` | `09bf882f9b35f6001fa138e33b21ab9754c8fd8f11ce827e20e6d47ade253736` |
| Actor program registry | `dd55e740e9109601792e6c3fd7a7d3afb53ed94c484520796b7a4d19b54eb9c3` | `8665d29a0a7028d6b7ac996c17a1ebc78724620019ff191e557515d57592d71e` |
| Actor wire | `445b80b3222433a66280f3a30b8530d9c6209d9dd1e685acd69b891e92c20dd9` | `2884fb9ef341881805f908f955fb5c7107dc6b38d1e9b50ce061591fb65cf9a9` |
| Memory domain owner | `c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d` | `2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8` |
| Memory process root | `c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33` | `e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260` |
| Worker maintenance symbol | `e0dc9d42494c07fa044a3db32c9929dfc2ab3b82266680641b1612b369fe6d9a` | `13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4` |
| Typed-owner bind symbol | `417e431fc4f2f678347339a8240d536fd3e87c689e9e8f60b487f4185f25b320` | `4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415` |
| Memory companion | `b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9` | `b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39` |
| Kernel layout | `1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0` | `6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2` |
| Kernel combined | `377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af` | `605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa` |
| Supervisor factory | `8ff9f22028681c83e0d140c18ad15fa505b896076856b9069c424d55acca64dc` | `b09a3bf59ada83c5637203ffdf2ce57c7a6a7e95720850d156d4269d7541e136` |
| Surface execution | `58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2` | `5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad` |
| Surface dispatch registry | `9927d3dc8ffce6208fb842ffdeedcaa8a9af77008bf31687de89c6761922f974` | `e122a79fab60b8b9da2870a5f4cc98257fa8c43f2c1be9c1ac5272a62ef0c7c2` |
| Surface text editing | `32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c` | `e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0` |

## Product binding

V63 binds every affected task to this exact input and replaces only its stale
authored digest literals. `V1-032R` owns the TOBJ and RTM transaction. It must
update kinds 9, 11, 14 through 18, 22 through 26, and 32 as applicable, update
the direct runtime ABI constants, and regenerate all four Linux RTM
declarations, object-table images, declarations, entries, inventory, and
embedded Go atomically. It must reject any mixed generation before runtime
object selection.

V63 refreshes every dependent selector, task, proof, evidence, registry,
generation, and manifest digest. It preserves all accepted state outside the
exact three-root invalidation union. It adds no compatibility alias, fallback,
mock capability, evidence restamp, or external publication.
