TEXT github.com/zggnh12345/mirror-lens/internal/metrics.SourceResult(SB) /opt/data/cache/scratch/ml39-base/internal/metrics/metrics.go
  metrics.go:353	0x5e0460		4c8d6424c0		LEAQ -0x40(SP), R12									
  metrics.go:353	0x5e0465		4d3b6610		CMPQ R12, 0x10(R14)									
  metrics.go:353	0x5e0469		0f86ce030000		JBE 0x5e083d										
  metrics.go:353	0x5e046f		55			PUSHQ BP										
  metrics.go:353	0x5e0470		4889e5			MOVQ SP, BP										
  metrics.go:353	0x5e0473		4881ecb8000000		SUBQ $0xb8, SP										
  metrics.go:353	0x5e047a		48898424c8000000	MOVQ AX, 0xc8(SP)									
  metrics.go:353	0x5e0482		4889b424e8000000	MOVQ SI, 0xe8(SP)									
  metrics.go:353	0x5e048a		66440fd6bc24b0000000	MOVQ X15, 0xb0(SP)									
  metrics.go:353	0x5e0494		c644242f00		MOVB $0x0, 0x2f(SP)									
  metrics.go:354	0x5e0499		90			NOPL											
  type.go:58		0x5e049a		488b1547503400		MOVQ github.com/zggnh12345/mirror-lens/internal/metrics.current(SB), DX			
  metrics.go:355	0x5e04a1		4885d2			TESTQ DX, DX										
  metrics.go:355	0x5e04a4		0f847c030000		JE 0x5e0826										
  metrics.go:343	0x5e04aa		4885c9			TESTQ CX, CX										
  metrics.go:343	0x5e04ad		7511			JNE 0x5e04c0										
  metrics.go:343	0x5e04af		41ba02000000		MOVL $0x2, R10										
  metrics.go:343	0x5e04b5		4c8d1d582b0700		LEAQ 0x72b58(IP), R11									
  metrics.go:358	0x5e04bc		eb24			JMP 0x5e04e2										
  metrics.go:358	0x5e04be		6690			NOPW											
  metrics.go:345	0x5e04c0		4883f901		CMPQ CX, $0x1										
  metrics.go:345	0x5e04c4		750f			JNE 0x5e04d5										
  metrics.go:345	0x5e04c6		41ba07000000		MOVL $0x7, R10										
  metrics.go:345	0x5e04cc		4c8d1d8d360700		LEAQ 0x7368d(IP), R11									
  metrics.go:358	0x5e04d3		eb0d			JMP 0x5e04e2										
  metrics.go:358	0x5e04d5		41ba04000000		MOVL $0x4, R10										
  metrics.go:358	0x5e04db		4c8d1df62d0700		LEAQ 0x72df6(IP), R11									
  metrics.go:355	0x5e04e2		48898c24d8000000	MOVQ CX, 0xd8(SP)									
  metrics.go:355	0x5e04ea		4889bc24e0000000	MOVQ DI, 0xe0(SP)									
  metrics.go:355	0x5e04f2		4c898c24f8000000	MOVQ R9, 0xf8(SP)									
  type.go:58		0x5e04fa		4889542458		MOVQ DX, 0x58(SP)									
  metrics.go:355	0x5e04ff		4c898424f0000000	MOVQ R8, 0xf0(SP)									
  metrics.go:355	0x5e0507		4889b424e8000000	MOVQ SI, 0xe8(SP)									
  metrics.go:355	0x5e050f		48899c24d0000000	MOVQ BX, 0xd0(SP)									
  metrics.go:355	0x5e0517		48898424c8000000	MOVQ AX, 0xc8(SP)									
  metrics.go:359	0x5e051f		90			NOPL											
  mutex.go:46		0x5e0520		90			NOPL											
  metrics.go:355	0x5e0521		4989c4			MOVQ AX, R12										
  mutex.go:63		0x5e0524		31c0			XORL AX, AX										
  mutex.go:63		0x5e0526		41bd01000000		MOVL $0x1, R13										
  mutex.go:63		0x5e052c		f0440fb12a		LOCK CMPXCHGL R13, 0(DX)								
  mutex.go:63		0x5e0531		410f94c5		SETE R13										
  mutex.go:63		0x5e0535		4584ed			TESTL R13, R13										
  mutex.go:63		0x5e0538		7531			JNE 0x5e056b										
  metrics.go:358	0x5e053a		4c89542430		MOVQ R10, 0x30(SP)									
  metrics.go:358	0x5e053f		4c895c2440		MOVQ R11, 0x40(SP)									
  mutex.go:70		0x5e0544		4889d0			MOVQ DX, AX										
  mutex.go:70		0x5e0547		e8d46debff		CALL internal/sync.(*Mutex).lockSlow(SB)						
  metrics.go:360	0x5e054c		488b542458		MOVQ 0x58(SP), DX									
  metrics.go:361	0x5e0551		488b9c24d0000000	MOVQ 0xd0(SP), BX									
  metrics.go:361	0x5e0559		4c8b542430		MOVQ 0x30(SP), R10									
  metrics.go:361	0x5e055e		4c8b5c2440		MOVQ 0x40(SP), R11									
  metrics.go:361	0x5e0563		4c8ba424c8000000	MOVQ 0xc8(SP), R12									
  metrics.go:360	0x5e056b		488d35eebd0100		LEAQ github.com/zggnh12345/mirror-lens/internal/metrics.SourceResult.deferwrap1(SB), SI	
  metrics.go:360	0x5e0572		4889742460		MOVQ SI, 0x60(SP)									
  metrics.go:360	0x5e0577		4889542468		MOVQ DX, 0x68(SP)									
  metrics.go:360	0x5e057c		488d742460		LEAQ 0x60(SP), SI									
  metrics.go:360	0x5e0581		4889b424b0000000	MOVQ SI, 0xb0(SP)									
  metrics.go:360	0x5e0589		c644242f01		MOVB $0x1, 0x2f(SP)									
  metrics.go:361	0x5e058e		4c89a42490000000	MOVQ R12, 0x90(SP)									
  metrics.go:361	0x5e0596		48899c2498000000	MOVQ BX, 0x98(SP)									
  metrics.go:361	0x5e059e		4c899c24a0000000	MOVQ R11, 0xa0(SP)									
  metrics.go:361	0x5e05a6		4c899424a8000000	MOVQ R10, 0xa8(SP)									
  metrics.go:361	0x5e05ae		488b5a30		MOVQ 0x30(DX), BX									
  metrics.go:361	0x5e05b2		488d05b7b62900		LEAQ 0x29b6b7(IP), AX									
  metrics.go:361	0x5e05b9		488d8c2490000000	LEAQ 0x90(SP), CX									
  metrics.go:361	0x5e05c1		e89a84e2ff		CALL runtime.mapassign(SB)								
  metrics.go:361	0x5e05c6		48ff00			INCQ 0(AX)										
  metrics.go:364	0x5e05c9		488b9424e0000000	MOVQ 0xe0(SP), DX									
