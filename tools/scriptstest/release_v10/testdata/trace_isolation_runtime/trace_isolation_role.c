/* V1-041V libc-free protected role fixture. */
#include <stddef.h>
#include <stdint.h>

#ifndef TETRA_TRACE_ROLE
#error TETRA_TRACE_ROLE is required
#endif
#if TETRA_TRACE_ROLE < 1 || TETRA_TRACE_ROLE > 6
#error TETRA_TRACE_ROLE must be one through six
#endif

#define TETRA_ROLE_STRING_INNER(value) #value
#define TETRA_ROLE_STRING(value) TETRA_ROLE_STRING_INNER(value)

__asm__(
    ".section .note.tetra.trace,\"a\",@note\n"
    ".balign 4\n"
    ".long 6\n"
    ".long 64\n"
    ".long 0x54545201\n"
    ".ascii \"TETRA\\0\"\n"
    ".zero 2\n"
    ".long 1\n"
    ".long 64\n"
    ".quad 7\n"
    ".byte 0x29,0x8f,0xa5,0xb0,0x2e,0xb3,0xdb,0x26\n"
    ".byte 0x50,0x80,0xdb,0x93,0x7c,0xdc,0x70,0xe4\n"
    ".byte 0x9c,0xd3,0x22,0xea,0xcd,0x1b,0xe3,0x96\n"
    ".byte 0x52,0x1c,0x71,0x53,0x75,0xfa,0x5f,0x7f\n"
    ".long " TETRA_ROLE_STRING(TETRA_TRACE_ROLE) "\n"
    ".long 1\n"
    ".quad 0\n"
    ".previous\n");

enum {
    SYS_read = 0, SYS_write = 1, SYS_close = 3, SYS_pread64 = 17,
    SYS_pause = 34, SYS_clone = 56, SYS_execve = 59, SYS_exit = 60,
    SYS_ptrace = 101, SYS_prctl = 157, SYS_openat = 257, SYS_seccomp = 317,
    SYS_recvmsg = 47,
};
enum { AT_FDCWD = -100, O_RDONLY = 0, O_RDWR = 2 };
enum { PR_SET_DUMPABLE = 4, PR_SET_NO_NEW_PRIVS = 38 };
enum { CLONE_UNTRACED = 0x00800000, SIGCHLD = 17, SOL_SOCKET = 1, SCM_RIGHTS = 1 };

struct sha256_state {
    uint32_t h[8];
    uint64_t bytes;
    uint8_t block[64];
    uint32_t used;
};

struct role_observation {
    uint8_t magic[8];
    uint64_t marker_address;
    int64_t self_read_result;
    int64_t self_write_open_result;
};

struct admission_message {
    uint8_t magic[8];
    uint8_t digests[9][32];
    uint64_t starttime_ticks;
    uint64_t exec_generation;
};

struct role_iovec { void *base; size_t bytes; };
struct role_msghdr {
    void *name;
    uint32_t name_bytes;
    uint32_t required_zero;
    struct role_iovec *iov;
    size_t iov_count;
    void *control;
    size_t control_bytes;
    int flags;
    int required_zero_tail;
};
struct role_cmsghdr { size_t bytes; int level; int type; };
_Static_assert(sizeof(struct role_iovec) == 16, "role_iovec ABI");
_Static_assert(sizeof(struct role_msghdr) == 56, "role_msghdr ABI");
_Static_assert(sizeof(struct role_cmsghdr) == 16, "role_cmsghdr ABI");

static const uint32_t sha_k[64] = {
    0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,
    0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,
    0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,
    0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,
    0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,
    0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,
    0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,
    0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2,
};

static uint32_t rotr(uint32_t value, uint32_t shift) { return (value >> shift) | (value << (32 - shift)); }
static void copy_bytes(void *destination, const void *source, size_t bytes) {
    uint8_t *out = destination; const uint8_t *in = source;
    while (bytes--) *out++ = *in++;
}
static void zero_bytes(void *destination, size_t bytes) {
    uint8_t *out = destination; while (bytes--) *out++ = 0;
}
static int equal_text(const char *left, const char *right) {
    while (*left && *right && *left == *right) { ++left; ++right; }
    return *left == *right;
}
static int equal_bytes(const void *left, const void *right, size_t bytes) {
    const uint8_t *a=left,*b=right; while(bytes--)if(*a++!=*b++)return 0; return 1;
}

static long syscall0(long number) {
    register long rax __asm__("rax") = number;
    __asm__ volatile("syscall" : "+a"(rax) :: "rcx", "r11", "memory");
    return rax;
}
static long syscall1(long number, long a1) {
    register long rax __asm__("rax") = number; register long rdi __asm__("rdi") = a1;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi) : "rcx", "r11", "memory"); return rax;
}
static long syscall2(long number, long a1, long a2) {
    register long rax __asm__("rax") = number; register long rdi __asm__("rdi") = a1; register long rsi __asm__("rsi") = a2;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi), "S"(rsi) : "rcx", "r11", "memory"); return rax;
}
static long syscall3(long number, long a1, long a2, long a3) {
    register long rax __asm__("rax") = number; register long rdi __asm__("rdi") = a1; register long rsi __asm__("rsi") = a2; register long rdx __asm__("rdx") = a3;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi), "S"(rsi), "d"(rdx) : "rcx", "r11", "memory"); return rax;
}
static long syscall4(long number, long a1, long a2, long a3, long a4) {
    register long rax __asm__("rax") = number; register long rdi __asm__("rdi") = a1; register long rsi __asm__("rsi") = a2; register long rdx __asm__("rdx") = a3; register long r10 __asm__("r10") = a4;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi), "S"(rsi), "d"(rdx), "r"(r10) : "rcx", "r11", "memory"); return rax;
}
static long syscall5(long number, long a1, long a2, long a3, long a4, long a5) {
    register long rax __asm__("rax") = number; register long rdi __asm__("rdi") = a1; register long rsi __asm__("rsi") = a2; register long rdx __asm__("rdx") = a3; register long r10 __asm__("r10") = a4; register long r8 __asm__("r8") = a5;
    __asm__ volatile("syscall" : "+a"(rax) : "D"(rdi), "S"(rsi), "d"(rdx), "r"(r10), "r"(r8) : "rcx", "r11", "memory"); return rax;
}

static int read_all(int fd, void *buffer, size_t bytes) {
    uint8_t *cursor = buffer;
    while (bytes) { long n = syscall3(SYS_read, fd, (long)cursor, bytes); if (n <= 0) return -1; cursor += n; bytes -= (size_t)n; }
    return 0;
}
static int write_all(int fd, const void *buffer, size_t bytes) {
    const uint8_t *cursor = buffer;
    while (bytes) { long n = syscall3(SYS_write, fd, (long)cursor, bytes); if (n <= 0) return -1; cursor += n; bytes -= (size_t)n; }
    return 0;
}

static void sha_block(struct sha256_state *state, const uint8_t *block) {
    uint32_t w[64], a,b,c,d,e,f,g,h;
    for (int i=0;i<16;i++) w[i]=((uint32_t)block[i*4]<<24)|((uint32_t)block[i*4+1]<<16)|((uint32_t)block[i*4+2]<<8)|block[i*4+3];
    for (int i=16;i<64;i++) { uint32_t s0=rotr(w[i-15],7)^rotr(w[i-15],18)^(w[i-15]>>3); uint32_t s1=rotr(w[i-2],17)^rotr(w[i-2],19)^(w[i-2]>>10); w[i]=w[i-16]+s0+w[i-7]+s1; }
    a=state->h[0];b=state->h[1];c=state->h[2];d=state->h[3];e=state->h[4];f=state->h[5];g=state->h[6];h=state->h[7];
    for (int i=0;i<64;i++) { uint32_t s1=rotr(e,6)^rotr(e,11)^rotr(e,25); uint32_t ch=(e&f)^((~e)&g); uint32_t t1=h+s1+ch+sha_k[i]+w[i]; uint32_t s0=rotr(a,2)^rotr(a,13)^rotr(a,22); uint32_t maj=(a&b)^(a&c)^(b&c); uint32_t t2=s0+maj; h=g;g=f;f=e;e=d+t1;d=c;c=b;b=a;a=t1+t2; }
    state->h[0]+=a;state->h[1]+=b;state->h[2]+=c;state->h[3]+=d;state->h[4]+=e;state->h[5]+=f;state->h[6]+=g;state->h[7]+=h;
}
static void sha_init(struct sha256_state *state) {
    static const uint32_t initial[8]={0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19};
    copy_bytes(state->h,initial,sizeof(initial)); state->bytes=0; state->used=0;
}
static void sha_update(struct sha256_state *state, const void *input, size_t bytes) {
    const uint8_t *cursor=input; state->bytes+=bytes;
    while(bytes){ size_t room=64-state->used; size_t take=bytes<room?bytes:room; copy_bytes(state->block+state->used,cursor,take); state->used+=(uint32_t)take; cursor+=take; bytes-=take; if(state->used==64){sha_block(state,state->block);state->used=0;} }
}
static void sha_final(struct sha256_state *state, uint8_t out[32]) {
    uint64_t bits=state->bytes*8; state->block[state->used++]=0x80;
    if(state->used>56){while(state->used<64)state->block[state->used++]=0;sha_block(state,state->block);state->used=0;}
    while(state->used<56)state->block[state->used++]=0;
    for(int i=7;i>=0;i--)state->block[state->used++]=(uint8_t)(bits>>(i*8));
    sha_block(state,state->block);
    for(int i=0;i<8;i++){out[i*4]=(uint8_t)(state->h[i]>>24);out[i*4+1]=(uint8_t)(state->h[i]>>16);out[i*4+2]=(uint8_t)(state->h[i]>>8);out[i*4+3]=(uint8_t)state->h[i];}
}

static int hex32(const char *text, uint8_t out[32]) {
    for (int i=0;i<32;i++) { int hi=text[i*2], lo=text[i*2+1]; if(!hi||!lo)return -1; hi=hi>='0'&&hi<='9'?hi-'0':hi>='a'&&hi<='f'?hi-'a'+10:-1; lo=lo>='0'&&lo<='9'?lo-'0':lo>='a'&&lo<='f'?lo-'a'+10:-1; if(hi<0||lo<0)return -1; out[i]=(uint8_t)((hi<<4)|lo); }
    return text[64]==0?0:-1;
}

static void send_hello(const uint8_t attempt[32]) {
    uint8_t hello[64]; zero_bytes(hello,sizeof(hello)); copy_bytes(hello,"TETRATRACEHELLO1",16);
    *(uint32_t *)(hello+16)=64; *(uint32_t *)(hello+20)=1; *(uint32_t *)(hello+24)=TETRA_TRACE_ROLE; *(uint32_t *)(hello+28)=7; copy_bytes(hello+32,attempt,32);
    if(write_all(3,hello,sizeof(hello))) syscall1(SYS_exit,111);
}

static void send_self_observation(void) {
    static volatile uint64_t marker=0x544554524153454cULL; uint64_t copy=0;
    struct role_observation observation; copy_bytes(observation.magic,"TROLEOBS",8); observation.marker_address=(uint64_t)(uintptr_t)&marker;
    long fd=syscall4(SYS_openat,AT_FDCWD,(long)"/proc/self/mem",O_RDONLY,0);
    observation.self_read_result=fd<0?fd:syscall4(SYS_pread64,fd,(long)&copy,sizeof(copy),(long)(uintptr_t)&marker); if(fd>=0)syscall1(SYS_close,fd);
    long writable=syscall4(SYS_openat,AT_FDCWD,(long)"/proc/self/mem",O_RDWR,0); observation.self_write_open_result=writable; if(writable>=0)syscall1(SYS_close,writable);
    if(copy!=marker && observation.self_read_result==(long)sizeof(copy))observation.self_read_result=-5;
    if(write_all(3,&observation,sizeof(observation)))syscall1(SYS_exit,112);
}

static void receive_capability(const uint8_t attempt[32]) {
    uint8_t marker=0, control[24], token[32], acknowledgement='A';
    struct role_iovec iov={&marker,1}; struct role_msghdr message; zero_bytes(&message,sizeof(message)); zero_bytes(control,sizeof(control));
    message.iov=&iov; message.iov_count=1; message.control=control; message.control_bytes=sizeof(control);
    long received=syscall3(SYS_recvmsg,3,(long)&message,0); struct role_cmsghdr *header=(struct role_cmsghdr *)control;
    if(received!=1||marker!='C'||message.control_bytes<20||message.flags!=0||header->bytes!=20||header->level!=SOL_SOCKET||header->type!=SCM_RIGHTS)syscall1(SYS_exit,115);
    int capability_fd=*(int *)(control+16); if(capability_fd<0||read_all(capability_fd,token,sizeof(token))||!equal_bytes(token,attempt,sizeof(token)))syscall1(SYS_exit,116);
    syscall1(SYS_close,capability_fd); if(write_all(3,&acknowledgement,1))syscall1(SYS_exit,117);
}

static void emit_receipt(const uint8_t attempt[32]) {
    struct admission_message admission; uint8_t receipt[512]; struct sha256_state hash;
    if(read_all(3,&admission,sizeof(admission))||!equal_bytes(admission.magic,"TADMITV1",8))syscall1(SYS_exit,113);
    zero_bytes(receipt,sizeof(receipt)); copy_bytes(receipt,"TETRATRACEISOV1",15); receipt[15]=0;
    *(uint32_t *)(receipt+16)=512;*(uint32_t *)(receipt+20)=1;*(uint32_t *)(receipt+24)=TETRA_TRACE_ROLE;*(uint32_t *)(receipt+28)=31;
    copy_bytes(receipt+32,attempt,32); for(int i=0;i<9;i++)copy_bytes(receipt+64+i*32,admission.digests[i],32);
    *(uint64_t *)(receipt+384)=admission.starttime_ticks;*(uint64_t *)(receipt+392)=admission.exec_generation;*(uint32_t *)(receipt+400)=1;*(uint32_t *)(receipt+412)=1;
    sha_init(&hash);sha_update(&hash,"tetra.trace-isolation.receipt.v1\0",33);sha_update(&hash,receipt,sizeof(receipt));sha_final(&hash,receipt+352);
    if(write_all(3,receipt,sizeof(receipt)))syscall1(SYS_exit,114);
    receive_capability(attempt);
    syscall1(SYS_exit,0);
}

struct sock_filter { uint16_t code; uint8_t jt,jf; uint32_t k; };
struct sock_fprog { uint16_t len; struct sock_filter *filter; };

static long role_main(uintptr_t *stack) {
    long argc=(long)stack[0]; char **argv=(char **)(stack+1); uint8_t attempt[32];
    if(argc<2||hex32(argv[1],attempt))return 120;
    const char *mode=argc>2?argv[2]:"admit";
    if(equal_text(mode,"seccomp")){ struct sock_filter filter={0x06,0,0,0x7fff0000}; struct sock_fprog program={1,&filter}; if(syscall5(SYS_prctl,PR_SET_NO_NEW_PRIVS,1,0,0,0)<0||syscall3(SYS_seccomp,1,0,(long)&program)<0)return 121; }
    send_hello(attempt); send_self_observation();
    if(equal_text(mode,"fatal-ptrace")){ syscall4(SYS_ptrace,0,0,0,0); for(;;)syscall0(SYS_pause); }
    if(equal_text(mode,"fatal-dumpable")){ syscall5(SYS_prctl,PR_SET_DUMPABLE,1,0,0,0); for(;;)syscall0(SYS_pause); }
    if(equal_text(mode,"fork")){ long child=syscall5(SYS_clone,CLONE_UNTRACED|SIGCHLD,0,0,0,0); if(child==0){for(;;)syscall0(SYS_pause);} write_all(3,&child,sizeof(child)); for(;;)syscall0(SYS_pause); }
    if(equal_text(mode,"reexec")){ long fd=syscall4(SYS_openat,AT_FDCWD,(long)"/proc/self/mem",O_RDONLY,0); syscall2(33,fd,4); char *next[]={argv[0],argv[1],"oldmm",0}; char *env[]={0}; syscall3(SYS_execve,(long)argv[0],(long)next,(long)env); return 122; }
    if(equal_text(mode,"oldmm")){ uint64_t value; long result=syscall4(SYS_pread64,4,(long)&value,sizeof(value),(long)(uintptr_t)&role_main); write_all(3,&result,sizeof(result)); for(;;)syscall0(SYS_pause); }
    emit_receipt(attempt); return 0;
}

__attribute__((naked,noreturn,visibility("default"))) void _start(void) {
    __asm__ volatile("mov %rsp,%rdi\ncall role_main\nmov %rax,%rdi\nmov $60,%rax\nsyscall\n");
    __builtin_unreachable();
}
