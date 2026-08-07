# Native Toolchain V6 symlink-target implementation plan

1. Freeze V6 authority and exact real-archive symlink inventory; preserve V5.
2. Publish Product Orchestration V6 over immutable V5.
3. Relax only the link-target schema arm, advance registry outer authority and
   rows 0/3 receipts to V6; preserve all command rows and profile V2.
4. Implement/test Go row 4 including contextual target validation and real
   extraction with rollback.
5. Implement/test independent Python row 13 and exact full-manifest equality.
6. Resume rows 5/2, remaining command sources, G0 binding and downstream DAG
   while retaining all external waits and nonclaims.
