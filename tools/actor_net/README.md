# Actor relay

`actor-net` connects the nodes of one actor system over TLS 1.3. The broker routes the messages.
The `node` command starts a compiled actor program and gives it an authenticated session, so the
program itself never sees a key or a socket of the network. The runtime for actors on several nodes
is part of the compiler. Build the relay from the root of the repository:

```sh
./tetra build -I tetra-compiler -I . -l ssl -l crypto -o actor-net tools/actor_net/main.t4
```

Without `-l ssl -l crypto` no session can start.

```sh
./actor-net --addr 127.0.0.1:9443 --tls-cert broker.pem --tls-key broker.key \
  --client-ca client-ca.pem --client-crl client-crl.pem --report report.json
./actor-net node --addr 127.0.0.1:9443 --server-name broker.example \
  --tls-cert node-1.pem --tls-key node-1.key --broker-ca broker-ca.pem \
  --broker-crl broker-crl.pem -- ./program
```

`actor-net --help` and `actor-net node --help` list the options. Wrong options give the exit status
2. The certificate of a node carries its number, and both sides check signed revocation lists.
[Actors](../../docs/spec/runtime/actors.md#authenticated-linux-x64-nodes) describes the rules for
programs, reconnection and delivery.

## Files

| File | Contents |
| --- | --- |
| [main.t4](main.t4) | the commands |
| [broker.t4](broker.t4) | the event loop: membership, routing and the report |
| [node.t4](node.t4) | the program of a node and its reconnection |
| [link.t4](link.t4) | sealed copies of the certificates and the process of a session |
| [session.t4](session.t4) | one TLS session; no key leaves its process |
| [certificates.t4](certificates.t4) | the node number in a certificate and revocation lists |
| [packet.t4](packet.t4) | the packets between nodes, with their codec and identity in parts |

## Compiler modules

- `driver.endpoint`, `flags`, `environment`, `output`, `paths`, `spelling`, `stamp`: addresses,
  options, messages, text and the time in the report.
- `link.image`, `link.json`, `link.tool`: the output buffer and the start of the program.
- `runtime.files`, `host`, `process`, `control`, `clock`, `termination`: files and processes.

It contains neither the parser and checker of the language nor the code generator.

## Tests

```sh
bash scripts/dev/verify run native_actor_net actor_packets usage
```

The [input search](../native_frontend/README.md#broker-certificate-metadata) generates certificates
for the rules in `certificates.t4`.
