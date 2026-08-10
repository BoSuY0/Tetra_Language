#include "runtime/kernel/linux_x64/include/tetra_trace_isolation_v1.h"

int main(void)
{
    return sizeof(TetraTraceElfPropertyV1) == TETRA_TRACE_ELF_NOTE_BYTES &&
                   sizeof(TetraTraceIsolationReceiptV1) ==
                       TETRA_TRACE_ISOLATION_RECEIPT_BYTES
               ? 0
               : 1;
}
