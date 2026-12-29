#pragma once
// upb's WASM_WAMR branch uses abort() instead of longjmp. Its structs still
// name jmp_buf. Supply just that type for the non-EH WASI target.
typedef unsigned char jmp_buf[1];
