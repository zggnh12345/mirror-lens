TEXT github.com/zggnh12345/mirror-lens/internal/metrics.SourceResult(SB) /opt/data/repos/mirror-lens/internal/metrics/metrics.go
  metrics.go:376	0x5dff20		4c8d6424c0		LEAQ -0x40(SP), R12									
  metrics.go:376	0x5dff25		4d3b6610		CMPQ R12, 0x10(R14)									
  metrics.go:376	0x5dff29		0f86ce030000		JBE 0x5e02fd										
  metrics.go:376	0x5dff2f		55			PUSHQ BP										
  metrics.go:376	0x5dff30		4889e5			MOVQ SP, BP										
  metrics.go:376	0x5dff33		4881ecb8000000		SUBQ $0xb8, SP										
  metrics.go:376	0x5dff3a		48898424c8000000	MOVQ AX, 0xc8(SP)									
  metrics.go:376	0x5dff42		4889b424e8000000	MOVQ SI, 0xe8(SP)									
  metrics.go:376	0x5dff4a		66440fd6bc24b0000000	MOVQ X15, 0xb0(SP)									
  metrics.go:376	0x5dff54		c644242f00		MOVB $0x0, 0x2f(SP)									
  metrics.go:377	0x5dff59		90			NOPL											
  type.go:58		0x5dff5a		488b1507b63400		MOVQ github.com/zggnh12345/mirror-lens/internal/metrics.current(SB), DX			
  metrics.go:378	0x5dff61		4885d2			TESTQ DX, DX										
  metrics.go:378	0x5dff64		0f847c030000		JE 0x5e02e6										
  metrics.go:366	0x5dff6a		4885c9			TESTQ CX, CX										
  metrics.go:366	0x5dff6d		7511			JNE 0x5dff80										
  metrics.go:366	0x5dff6f		41ba02000000		MOVL $0x2, R10										
  metrics.go:366	0x5dff75		4c8d1d98600700		LEAQ 0x76098(IP), R11									
  metrics.go:381	0x5dff7c		eb24			JMP 0x5dffa2										
  metrics.go:381	0x5dff7e		6690			NOPW											
  metrics.go:368	0x5dff80		4883f901		CMPQ CX, $0x1										
  metrics.go:368	0x5dff84		750f			JNE 0x5dff95										
  metrics.go:368	0x5dff86		41ba07000000		MOVL $0x7, R10										
  metrics.go:368	0x5dff8c		4c8d1df26b0700		LEAQ 0x76bf2(IP), R11									
  metrics.go:381	0x5dff93		eb0d			JMP 0x5dffa2										
  metrics.go:381	0x5dff95		41ba04000000		MOVL $0x4, R10										
  metrics.go:381	0x5dff9b		4c8d1d36630700		LEAQ 0x76336(IP), R11									
  metrics.go:378	0x5dffa2		48898c24d8000000	MOVQ CX, 0xd8(SP)									
  metrics.go:378	0x5dffaa		4889bc24e0000000	MOVQ DI, 0xe0(SP)									
  metrics.go:378	0x5dffb2		4c898c24f8000000	MOVQ R9, 0xf8(SP)									
  type.go:58		0x5dffba		4889542458		MOVQ DX, 0x58(SP)									
  metrics.go:378	0x5dffbf		4c898424f0000000	MOVQ R8, 0xf0(SP)									
  metrics.go:378	0x5dffc7		4889b424e8000000	MOVQ SI, 0xe8(SP)									
  metrics.go:378	0x5dffcf		48899c24d0000000	MOVQ BX, 0xd0(SP)									
  metrics.go:378	0x5dffd7		48898424c8000000	MOVQ AX, 0xc8(SP)									
  metrics.go:382	0x5dffdf		90			NOPL											
  mutex.go:46		0x5dffe0		90			NOPL											
  metrics.go:378	0x5dffe1		4989c4			MOVQ AX, R12										
  mutex.go:63		0x5dffe4		31c0			XORL AX, AX										
  mutex.go:63		0x5dffe6		41bd01000000		MOVL $0x1, R13										
  mutex.go:63		0x5dffec		f0440fb12a		LOCK CMPXCHGL R13, 0(DX)								
  mutex.go:63		0x5dfff1		410f94c5		SETE R13										
  mutex.go:63		0x5dfff5		4584ed			TESTL R13, R13										
  mutex.go:63		0x5dfff8		7531			JNE 0x5e002b										
  metrics.go:381	0x5dfffa		4c89542430		MOVQ R10, 0x30(SP)									
  metrics.go:381	0x5dffff		4c895c2440		MOVQ R11, 0x40(SP)									
  mutex.go:70		0x5e0004		4889d0			MOVQ DX, AX										
  mutex.go:70		0x5e0007		e81473ebff		CALL internal/sync.(*Mutex).lockSlow(SB)						
  metrics.go:383	0x5e000c		488b542458		MOVQ 0x58(SP), DX									
  metrics.go:384	0x5e0011		488b9c24d0000000	MOVQ 0xd0(SP), BX									
  metrics.go:384	0x5e0019		4c8b542430		MOVQ 0x30(SP), R10									
  metrics.go:384	0x5e001e		4c8b5c2440		MOVQ 0x40(SP), R11									
  metrics.go:384	0x5e0023		4c8ba424c8000000	MOVQ 0xc8(SP), R12									
  metrics.go:383	0x5e002b		488d358eed0100		LEAQ github.com/zggnh12345/mirror-lens/internal/metrics.SourceResult.deferwrap1(SB), SI	
  metrics.go:383	0x5e0032		4889742460		MOVQ SI, 0x60(SP)									
  metrics.go:383	0x5e0037		4889542468		MOVQ DX, 0x68(SP)									
  metrics.go:383	0x5e003c		488d742460		LEAQ 0x60(SP), SI									
  metrics.go:383	0x5e0041		4889b424b0000000	MOVQ SI, 0xb0(SP)									
  metrics.go:383	0x5e0049		c644242f01		MOVB $0x1, 0x2f(SP)									
  metrics.go:384	0x5e004e		4c89a42490000000	MOVQ R12, 0x90(SP)									
  metrics.go:384	0x5e0056		48899c2498000000	MOVQ BX, 0x98(SP)									
  metrics.go:384	0x5e005e		4c899c24a0000000	MOVQ R11, 0xa0(SP)									
  metrics.go:384	0x5e0066		4c899424a8000000	MOVQ R10, 0xa8(SP)									
  metrics.go:384	0x5e006e		488b5a30		MOVQ 0x30(DX), BX									
  metrics.go:384	0x5e0072		488d0527172a00		LEAQ 0x2a1727(IP), AX									
  metrics.go:384	0x5e0079		488d8c2490000000	LEAQ 0x90(SP), CX									
  metrics.go:384	0x5e0081		e8da89e2ff		CALL runtime.mapassign(SB)								
  metrics.go:384	0x5e0086		48ff00			INCQ 0(AX)										
  metrics.go:387	0x5e0089		488b9424e0000000	MOVQ 0xe0(SP), DX									
