"""Check delivery during receive fragmentation in the local mTLS relay."""

import contextlib
import select
import socket
import ssl
import struct
import subprocess
import sys


MAGIC = 0x52444154
VERSION = 1
FRAME_BYTES = 60
ACK, SEND, UP, DOWN = 2, 5, 10, 11


def expect(peer, kind, source, dest, value, sender_epoch=1):
    record = bytearray()
    while len(record) < FRAME_BYTES:
        part = peer.recv(FRAME_BYTES - len(record))
        if not part:
            raise RuntimeError("relay closed before a complete record arrived")
        record.extend(part)
    actual = struct.unpack_from("<IHHHH", record)
    expected = (MAGIC, VERSION, kind, source, dest)
    if actual != expected or struct.unpack_from("<i", record, 28)[0] != value:
        raise RuntimeError(f"expected relay record {expected} with value {value}; got {actual}")
    if kind == SEND and struct.unpack_from("<H", record, 26)[0] != sender_epoch:
        raise RuntimeError("relay did not bind the sender epoch")


def message(source, dest, value):
    record = bytearray(FRAME_BYTES)
    struct.pack_into("<IHHHHIHHIHHI", record, 0, MAGIC, VERSION, SEND, source, dest,
                     1, 0, 1, 0, 1, 1, value)
    return record


def connect(port, node):
    context = ssl.create_default_context(cafile="ca.pem")
    context.minimum_version = ssl.TLSVersion.TLSv1_3
    context.load_cert_chain(f"node-{node}.pem", f"node-{node}.key")
    with socket.create_connection(("127.0.0.1", port), timeout=3) as tcp:
        return context.wrap_socket(tcp, server_hostname="localhost")


def check(port):
    with contextlib.ExitStack() as stack:
        one = stack.enter_context(connect(port, 1))
        expect(one, ACK, 1, 1, 1)
        two = stack.enter_context(connect(port, 2))
        expect(two, ACK, 2, 2, 1)
        expect(two, UP, 1, 2, 1)
        expect(one, UP, 2, 1, 1)
        three = stack.enter_context(connect(port, 3))
        expect(three, ACK, 3, 3, 1)
        expect(three, UP, 1, 3, 1)
        expect(three, UP, 2, 3, 1)
        expect(one, UP, 3, 1, 1)
        expect(two, UP, 3, 2, 1)

        # The first record marks receipt of the TLS record containing the prefix.
        second = message(2, 1, 22)
        two.sendall(message(2, 1, 21) + second[:17])
        expect(one, SEND, 2, 1, 21)
        one.sendall(message(1, 3, 13))
        expect(three, SEND, 1, 3, 13)
        three.sendall(message(3, 1, 31))
        expect(one, SEND, 3, 1, 31)
        two.sendall(second[17:])
        expect(one, SEND, 2, 1, 22)

        two.sendall(message(2, 1, 23)[:17])
        expect(one, DOWN, 2, 1, 1)
        expect(three, DOWN, 2, 3, 1)
        three.sendall(message(3, 1, 32))
        expect(one, SEND, 3, 1, 32)

        rejoined = stack.enter_context(connect(port, 2))
        expect(rejoined, ACK, 2, 2, 2)
        expect(rejoined, UP, 1, 2, 1)
        expect(rejoined, UP, 3, 2, 1)
        expect(one, UP, 2, 1, 2)
        expect(three, UP, 2, 3, 2)
        rejoined.sendall(message(2, 1, 24))
        expect(one, SEND, 2, 1, 24, sender_epoch=2)


def main(transport):
    with open("fragment-broker.err", "wb") as errors:
        with subprocess.Popen([transport], stdout=subprocess.PIPE, stderr=errors) as broker:
            try:
                if not select.select([broker.stdout], [], [], 5)[0]:
                    raise RuntimeError("fragment test broker did not announce a port")
                port = int(broker.stdout.readline())
                check(port)
            finally:
                broker.terminate()
                try:
                    broker.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    broker.kill()
                    broker.wait()
                    raise
    print("Relay routed healthy peers during a split frame and isolated the expired peer.")


if __name__ == "__main__":
    main(sys.argv[1])
