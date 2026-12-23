# tetra-auth

Tokens, passwords, sessions, API keys, OpenID Connect logins and permissions for Tetra
services. Every cryptographic primitive comes from OpenSSL 3, and `auth.crypto` is the only
module that calls it. A function returns a checked value or refuses with one `auth.refusal`
reason. A reason never carries a token, key, password or claim.

| Module | Holds |
|---|---|
| `auth.jwt` | JWT signing and checks with EdDSA (Ed25519), ES256 and RS256 |
| `auth.keys` | Up to 32 keys by key ID. Each key is bound to one algorithm |
| `auth.jwks` | JSON Web Key Sets up to 64 KiB, with a cache that follows key rotation |
| `auth.password` | Argon2id in PHC text, cost upgrades, one memory bound for all threads |
| `auth.session` | Sessions in PostgreSQL, secure cookies, CSRF tokens |
| `auth.apikey` | API keys in PostgreSQL with scopes, expiry and rotation |
| `auth.oidc` | OpenID Connect code flow with PKCE, one-time state and nonce |
| `auth.access` | Roles in tenants. Everything not granted is denied |
| `auth.limiter` | A rate limiter with fixed memory, shared by threads |
| `auth.crypto`, `auth.base64url`, `auth.doc` | OpenSSL calls, base64url, strict JSON objects |
| `auth.cookie`, `auth.web`, `auth.store` | Cookies, HTTPS requests, PostgreSQL access |

## Use

Programs in `examples` call every public function and check what they print.

| Example | Shows |
|---|---|
| `tokens.t4` | Issue and check tokens, publish and rotate keys |
| `passwords.t4` | Store, check and upgrade password hashes |
| `accounts.t4` | Sessions, API keys, cookies and password reset links |
| `login.t4` | A complete login at a local HTTPS provider |
| `permissions.t4` | Roles, tenants and the rate limiter |
| `signing.t4` | The primitives: hashes, keys, signatures, JSON |

Build one from the repository root and run it in an empty directory:

```sh
./tetra build -O2 -I . -I packages/tetra-types -I packages/tetra-auth \
  -l ssl -l crypto -l atomic -o tokens packages/tetra-auth/examples/tokens.t4
```

`accounts.t4` and `login.t4` start a private PostgreSQL server in the current directory and
stop it. Their argument is the path of `sql/auth.sql`.

Install the tables with `psql -v ON_ERROR_STOP=1 -f packages/tetra-auth/sql/auth.sql`. The file
may run again. The service needs only `USAGE` on the schema `auth`, `EXECUTE` on its functions
and the table rights those functions use.

## Rules worth knowing

- **Tokens.** The key ID in the token selects a key, and that key fixes the algorithm. `none`,
  another algorithm, a missing key ID and any `crit` header are refused. A JSON name that occurs
  twice is refused as soon as it is read. RSA keys have 2048 to 4096 bits. A token has at most
  8192 bytes.
- **Token types.** Give access tokens their own type, such as `at+jwt`. An ID token then cannot
  pass as an access token.
- **Key sets.** Unusable keys are left out, also those with an ID above 128 bytes. A private key
  or a repeated ID refuses the set. The cache keeps old keys if a fetch fails, but only until
  `stale` seconds have passed.
- **Passwords.** The bytes are hashed as given, so normalize Unicode first. The standard cost
  is 19 MiB and two passes, the OWASP minimum. `password.tune` finds more passes for a machine.
  Share one governor between all threads. It refuses with `busy` once its queue is full.
- **Unknown accounts.** Call `password.decoy` if the account does not exist. The answer then
  takes the same time.
- **Sessions and API keys.** The database holds SHA-256 hashes only. The secrets are random
  256-bit values, so a slow hash would add nothing. Functions take a `pg.Connection`.
- **CSRF.** Call `session.check_csrf` before every change. The cookie is also `SameSite=Lax`.
- **Roles.** A member belongs to the policy that described it. Another policy refuses it.
- **Lost peers.** A request to a provider takes at most five seconds to connect, five to send
  and five to receive. A lost or cancelled database statement gives `unavailable`. Open a new
  connection if the old one is gone. A login can be finished again if the database failed before
  the state was marked as used. After that the user has to start over.
- **Limiter.** If an attacker fills one set of the table with active names, new names of that
  set share a slot. They may be slowed down, but the limit is never exceeded. A burst worth more
  than ten years is refused.
- **Owners.** Close every value once. Do not copy an open one except where a comment allows it.

## OpenID Connect

`oidc.route` names each host the client may contact and its address. The application resolves
the address. An answer of the provider can then lead to no other host, and redirects are not
followed. A build under a capsule policy also refuses connections to resolved names (see
`gaps/connect_scope`), so this is the way that works in both cases.

`oidc.begin` returns the login URL and one cookie. State, nonce and code verifier are
HMAC-SHA256 values over that cookie. `oidc.finish` marks the state as used in PostgreSQL, so
the same answer works once. A user has ten minutes for a login. A second login in the same
browser replaces the first.

## Limits

- The client supports the code flow with `client_secret_basic` or a public client. It needs
  discovery, `S256` and signed ID tokens. Encrypted tokens, the userinfo endpoint, logout and
  dynamic registration are absent.
- Keys come from PEM text without a passphrase or from raw bytes. Hardware keys are absent.
- The language runtime ends the program if its own heap is exhausted. Only small texts of
  `auth.web` come from there. Buffers of the package refuse with `unavailable` instead.
- `auth.crypto` clears its own buffers. OpenSSL, the kernel and a swapped page may keep copies.

## Checks

Build the drivers like the examples, with the listed library, and run each in an empty
directory with mode 0700. The status is the number of failed checks. `records.t4` and
`logins.t4` take the number of rounds and the path of `sql/auth.sql` as arguments.

| Driver | Proves | Link |
|---|---|---|
| `tokens.t4` | Published vectors, forged tokens and key sets, 100000 round trips per codec | |
| `tokens_gnutls.t4` | Signatures agree with GnuTLS, 100000 per algorithm | `-l gnutls` |
| `pem_openssl.t4` | Keys written by the `openssl` command | |
| `passwords.t4` | The RFC 9106 vector, libargon2, PHC texts, memory bound, costs | `-l argon2` |
| `records.t4` | Sessions and API keys on PostgreSQL, races, least rights, lost connections | |
| `guard.t4` | Roles and limiter against plain models, floods, threads | |
| `logins.t4` | Logins, attacks and lost peers at an HTTPS provider, escapes | `-l curl` |
| `traces.t4` | No secret is left in the memory of the process | |
| `faults.t4` | Memory runs out at every step; refusals keep nothing | |
| `fuzz.t4` | 100000 damaged texts for each of 18 parsers, against a guard page | |

`gaps` holds minimal programs for compiler and library limits.

## Sources

- Tokens: RFC 7515 (vectors A.2 and A.3), RFC 7517, RFC 7518, RFC 7519, RFC 8037 (vectors A.2,
  A.4 and A.5), RFC 8725, RFC 4648 (vectors in section 10)
- Passwords: RFC 9106 (vector 5.3), the PHC string format, OWASP Password Storage Cheat Sheet
- Cookies and logins: RFC 6265, RFC 7636 (vector B), RFC 9207, RFC 9700, OpenID Connect Core 1.0
  and Discovery 1.0
