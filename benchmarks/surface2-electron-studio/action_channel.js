"use strict";

const fs = require("node:fs");

const commandMagic = 0x41325354;
const receiptMagic = 0x52325354;
const version = 1;
const commandHeaderBytes = 28;
const receiptHeaderBytes = 40;
const maxTargetBytes = 160;
const maxValueBytes = 4096;
const maxDriverBytes = 160;
const identityPattern = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,159}$/;
const sha256Pattern = /^[0-9a-f]{64}$/;
const utf8 = new TextDecoder("utf-8", { fatal: true });

const kinds = new Map([
  [1, "focus"],
  [2, "key"],
  [3, "text"],
  [4, "composition"],
  [5, "close"],
]);

const completions = new Map([
  ["ready", 1],
  ["presented", 2],
  ["closed", 3],
]);

function actionCommandFrameBytes(raw) {
  if (!Buffer.isBuffer(raw) || raw.length < commandHeaderBytes) return 0;
  if (raw.readUInt32LE(0) !== commandMagic || raw.readUInt32LE(4) !== version || raw.readUInt32LE(24) !== 0) {
    throw new Error("invalid Surface 2 action command header");
  }
  const sequence = raw.readUInt32LE(8);
  const kind = kinds.get(raw.readUInt32LE(12));
  const targetBytes = raw.readUInt32LE(16);
  const valueBytes = raw.readUInt32LE(20);
  if (sequence < 3 || sequence > 4096 || !kind || targetBytes < 1 || targetBytes > maxTargetBytes || valueBytes > maxValueBytes) {
    throw new Error("invalid Surface 2 action command identity");
  }
  const bytes = commandHeaderBytes + targetBytes + valueBytes;
  return raw.length >= bytes ? bytes : 0;
}

function decodeActionCommand(raw) {
  const bytes = actionCommandFrameBytes(raw);
  if (bytes === 0) throw new Error("truncated Surface 2 action command");
  const targetBytes = raw.readUInt32LE(16);
  const valueBytes = raw.readUInt32LE(20);
  const target = utf8.decode(raw.subarray(commandHeaderBytes, commandHeaderBytes + targetBytes));
  const value = utf8.decode(raw.subarray(commandHeaderBytes + targetBytes, commandHeaderBytes + targetBytes + valueBytes));
  if (!identityPattern.test(target) || value.includes("\0")) throw new Error("invalid Surface 2 action command payload");
  return {
    bytes,
    sequence: raw.readUInt32LE(8),
    kind: kinds.get(raw.readUInt32LE(12)),
    target,
    value,
  };
}

function encodeActionReceipt(receipt) {
  const sequence = Number(receipt.sequence);
  const completion = completions.get(receipt.completion);
  const generation = BigInt(receipt.generation);
  const targetMonotonicMicros = BigInt(receipt.targetMonotonicMicros);
  const driver = receipt.driver || "";
  const driverBytes = Buffer.from(driver, "utf8");
  if (!Number.isInteger(sequence) || sequence < 2 || sequence > 4096 || !completion || generation <= 0n ||
      targetMonotonicMicros <= 0n || driverBytes.length > maxDriverBytes ||
      (sequence === 2 && !identityPattern.test(driver)) || (sequence !== 2 && driver !== "")) {
    throw new Error("invalid Surface 2 action receipt");
  }
  const raw = Buffer.alloc(receiptHeaderBytes + driverBytes.length);
  raw.writeUInt32LE(receiptMagic, 0);
  raw.writeUInt32LE(version, 4);
  raw.writeUInt32LE(sequence, 8);
  raw.writeUInt32LE(completion, 12);
  raw.writeBigUInt64LE(generation, 16);
  raw.writeBigUInt64LE(targetMonotonicMicros, 24);
  raw.writeUInt32LE(driverBytes.length, 32);
  driverBytes.copy(raw, receiptHeaderBytes);
  return raw;
}

function targetMonotonicMicros() {
  return process.hrtime.bigint() / 1000n;
}

function writeAll(fd, raw) {
  let offset = 0;
  while (offset < raw.length) {
    const written = fs.writeSync(fd, raw, offset, raw.length - offset);
    if (written <= 0 || written > raw.length - offset) throw new Error("short Surface 2 action receipt write");
    offset += written;
  }
}

function createInteractiveActionChannel(environment) {
  const commandValue = environment.TETRA_SURFACE2_ACTION_COMMAND_FD || "";
  const receiptValue = environment.TETRA_SURFACE2_ACTION_RECEIPT_FD || "";
  const traceSHA = environment.TETRA_SURFACE2_ACTION_TRACE_SHA256 || "";
  const workloadID = environment.TETRA_SURFACE2_WORKLOAD_ID || "";
  if (commandValue === "" && receiptValue === "") return null;
  const commandFD = Number(commandValue);
  const receiptFD = Number(receiptValue);
  if (!Number.isInteger(commandFD) || commandFD < 3 || commandFD > 1024 ||
      !Number.isInteger(receiptFD) || receiptFD < 3 || receiptFD > 1024 || commandFD === receiptFD ||
      !sha256Pattern.test(traceSHA) || !identityPattern.test(workloadID)) {
    throw new Error("invalid Surface 2 interactive action channel environment");
  }
  let pending = Buffer.alloc(0);
  let processing = false;
  let started = false;
  let stream;

  function writeReceipt(receipt) {
    writeAll(receiptFD, encodeActionReceipt(receipt));
  }

  function sendReady(generation, driver) {
    writeReceipt({
      sequence: 2,
      completion: "ready",
      generation,
      targetMonotonicMicros: targetMonotonicMicros(),
      driver,
    });
  }

  function start(handler, onError) {
    if (started || typeof handler !== "function" || typeof onError !== "function") {
      throw new Error("invalid Surface 2 action channel start");
    }
    started = true;
    stream = fs.createReadStream(null, { fd: commandFD, autoClose: false, highWaterMark: 8192 });
    const fail = (error) => {
      if (stream) stream.destroy();
      onError(error);
    };
    const processPending = async () => {
      if (processing) return;
      processing = true;
      stream.pause();
      try {
        while (pending.length >= commandHeaderBytes) {
          const bytes = actionCommandFrameBytes(pending);
          if (bytes === 0) break;
          const command = decodeActionCommand(pending.subarray(0, bytes));
          pending = pending.subarray(bytes);
          const result = await handler(command);
          writeReceipt({
            sequence: command.sequence,
            completion: result.completion,
            generation: result.generation,
            targetMonotonicMicros: targetMonotonicMicros(),
            driver: "",
          });
        }
        if (pending.length > commandHeaderBytes + maxTargetBytes + maxValueBytes) {
          throw new Error("oversized Surface 2 action command stream");
        }
      } catch (error) {
        fail(error);
      } finally {
        processing = false;
        if (stream && !stream.destroyed) {
          stream.resume();
          if (pending.length >= commandHeaderBytes) queueMicrotask(() => void processPending());
        }
      }
    };
    stream.on("data", (chunk) => {
      pending = Buffer.concat([pending, chunk]);
      void processPending();
    });
    stream.on("end", () => {
      if (pending.length !== 0) fail(new Error("truncated Surface 2 action command stream"));
    });
    stream.on("error", fail);
  }

  return { traceSHA, workloadID, sendReady, start };
}

module.exports = {
  createInteractiveActionChannel,
  decodeActionCommand,
  encodeActionReceipt,
  targetMonotonicMicros,
};
