# Messagio Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/autopus-ai/messagio-go.svg)](https://pkg.go.dev/github.com/autopus-ai/messagio-go)

[한국어](#한국어) · [English](#english)

## 한국어

Go 1.22 이상용 서버 SDK입니다. 표준 라이브러리만 씁니다.

[소스 설치와 배포 현황](https://github.com/autopus-ai/messagio-docs) · [실행 예제](https://github.com/autopus-ai/messagio-examples) · [에이전트 스킬](https://github.com/autopus-ai/messagio-skills)

### 설치

아래 명령은 해당 버전이 레지스트리에 등록된 뒤 사용하세요. 등록 전에는 위 소스 설치 안내를 이용하세요.

```sh
go get github.com/autopus-ai/messagio-go
```

### 첫 SMS 보내기

키는 콘솔 → 개발자 → API 키(`<key_id>.<secret>`, 서버에만 보관)에서 만듭니다.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/autopus-ai/messagio-go"
)

func main() {
	client, err := messagio.New(messagio.Config{
		PublicOrigin: "https://api.messag.io", P5Origin: "https://api.messag.io", APIKey: os.Getenv("MESSAGIO_API_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}
	message, err := client.Send(context.Background(), messagio.Composition{
		SenderID: os.Getenv("MESSAGIO_SENDER_ID"), Recipient: "+821012345678",
		Classification: messagio.Transactional, Mode: messagio.ModeNormal,
		RequestedType: messagio.TypeSMS, Body: "Hello from Messagio",
	}, "order-123-notice") // persist the key: a retry with it never sends twice
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(message.MessageID)
}
```

전체 메서드 목록과 오류·재시도 규칙은 [docs/REFERENCE.md](docs/REFERENCE.md)에 있습니다.

- 문서: https://messag.io/developers
- API: https://api.messag.io
- 버전 정책: 0.x 동안에는 마이너 버전에서 호환되지 않는 변경이 있을 수 있고, CHANGELOG에 적습니다. 1.0.0부터는 SemVer를 따릅니다.
- 보안 문제는 [SECURITY.md](SECURITY.md)의 방법으로 비공개 신고해 주세요.

## English

Server SDK for Go 1.22+, standard library only.

[Build from source and check availability](https://github.com/autopus-ai/messagio-docs) · [Examples](https://github.com/autopus-ai/messagio-examples) · [Agent skills](https://github.com/autopus-ai/messagio-skills)

### Install

Use the following instructions once the version is listed in the registry. Until then, use the source guide above.

```sh
go get github.com/autopus-ai/messagio-go
```

### Send your first SMS

Create the key in the console → Developers → API key (`<key_id>.<secret>`, server side only).

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/autopus-ai/messagio-go"
)

func main() {
	client, err := messagio.New(messagio.Config{
		PublicOrigin: "https://api.messag.io", P5Origin: "https://api.messag.io", APIKey: os.Getenv("MESSAGIO_API_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}
	message, err := client.Send(context.Background(), messagio.Composition{
		SenderID: os.Getenv("MESSAGIO_SENDER_ID"), Recipient: "+821012345678",
		Classification: messagio.Transactional, Mode: messagio.ModeNormal,
		RequestedType: messagio.TypeSMS, Body: "Hello from Messagio",
	}, "order-123-notice") // persist the key: a retry with it never sends twice
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(message.MessageID)
}
```

Every method, error and retry rule is listed in [docs/REFERENCE.md](docs/REFERENCE.md).

- Documentation: https://messag.io/developers
- API: https://api.messag.io
- Versioning: while on 0.x a minor release may break compatibility, always noted in the CHANGELOG. From 1.0.0 on the package follows SemVer.
- Report security issues privately as described in [SECURITY.md](SECURITY.md).

## License

Apache License 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE). Copyright 2026 주식회사 메시지오 (Messagio Inc.).
