# Proposed Surface release counter on Host ABI v2

This fixture is unapproved and intentionally absent from release routing.
Its reference is the `linux-x64-real-window` leaf bound to
`examples/apps/surface/release/surface_release_counter.tetra`, not the README's
older window counter or the production release form.

The fixture submits five frames: initial 320×200, pointer release, key down,
resize to 400×240, then the application-owned reset. A matching Wayland
presentation feedback record for the fourth frame lets the application
advance to the fifth. As in the reference, pointer release increments
the count, key code 82 resets it, and other key-down events increment it.
The internal reset is a state transition, not an input event. The fifth
frame must have scale 1 and stride 1600. Close succeeds with the reference's
exit 1 only after the fifth submission and final reset state; failure exits 31.

The native fixture expects an owned Wayland compositor with
`wp_presentation`, sequential input and exact configurations (320×200,
then 400×240). It isn't designed for launching on a personal desktop.
Any later run must use an isolated display and omit all Studio action-pipe
and receipt variables. It must deliver the input through the compositor,
hold the final frame for an independent readback, then deliver close.

Each successful submission writes the scene packet followed by the exact Host
packet from the presenter to stdout. Both packets are binary and length
prefixed in their own headers. They match window and generation; these
are submission artifacts, not readback, a verified hash chain, a release
report or evidence of input origin. The application checks counts and
dimensions but does not read compositor pixels. It uses full damage for
each frame because Host ABI v2 may return a different buffer with no prior
contents. Labels are shaped by the Surface 2 renderer rather than the
legacy bitmap draw helper.

The control is excluded from ordinary untagged tests. From the repository
root, with task-local `GOCACHE` and `GOTMPDIR`, run it explicitly:

```sh
go test -tags=tetra_swo84_diagnostic -p=1 -count=1 \
  -run '^TestReleaseCounterV2CandidateCompileAndSimulatedState$' ./internal/surface2frame
```

The test builds the native entry without starting it. A separate entry uses
simulated events, renders the final scene in process and checks layout,
selected buffer pixels and packet shape. It does not contact a compositor.
