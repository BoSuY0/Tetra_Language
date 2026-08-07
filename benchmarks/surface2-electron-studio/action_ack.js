"use strict";

const fs = require("node:fs");

const schema = "tetra.surface2.performance.target-action-ack.v1";
const identityPattern = /^[a-z0-9][a-z0-9._-]{0,127}$/;
const sha256Pattern = /^[0-9a-f]{64}$/;

function writeTargetReadyAck(environment) {
  const path = environment.TETRA_SURFACE2_ACTION_ACK_PATH || "";
  const traceSHA = environment.TETRA_SURFACE2_ACTION_TRACE_SHA256 || "";
  const workloadID = environment.TETRA_SURFACE2_WORKLOAD_ID || "";
  if (path === "" && traceSHA === "" && workloadID === "") return false;
  if (path === "" || !sha256Pattern.test(traceSHA) || !identityPattern.test(workloadID)) {
    throw new Error("invalid Surface 2 action acknowledgement environment");
  }
  const acknowledgement = {
    schema,
    action_trace_sha256: traceSHA,
    workload_id: workloadID,
    completed_steps: 2,
    driver: "electron-main-renderer-v1",
  };
  fs.writeFileSync(path, `${JSON.stringify(acknowledgement, null, 2)}\n`, {
    encoding: "utf8",
    flag: "wx",
    mode: 0o600,
  });
  return true;
}

module.exports = { writeTargetReadyAck };
