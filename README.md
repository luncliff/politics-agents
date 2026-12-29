# 한국 사회·정치 조사팀

GitHub Copilot CLI(명령줄 도구)에서 `/team`으로 조사·검토·문서 작성을 요청한다. Go가 역할별 세션을 조정하고 근거를 검사한다. 검토한 초안만 LLM Wiki에 저장한다.

**[처음 실행하기 · 질문 예시 · 위키 반영](getting-started.md)** · [조사 규칙](AGENTS.md) · [권한과 장애 대응](SECURITY.md)

## 요청 하나를 처리하는 방식

[조정자](.github/agents/orchestrator.agent.md)가 질문과 입력 조건으로 [조사자](.github/agents/researcher.agent.md)와 [검토자](.github/agents/reviewer.agent.md)의 참여를 결정한다. 두 역할이 필요하면 독립적으로 동시에 작업한다. [편집자](.github/agents/editor.agent.md)가 최신 분석을 바탕으로 초안을 쓰면 조정자는 완료 여부와 보완할 역할을 결정한다.

- [역할과 메시지](agents.go): 역할별 구조체는 `role` 인터페이스로 자신에게 필요한 입력을 구성한다. 각 작업자는 전용 채널에서 메시지를 순서대로 받아 하나의 세션으로 처리한다.
- [조정과 인계](team.go): 같은 단계의 응답을 모두 받은 뒤 최신 결과만 다음 단계로 넘긴다. 실패하면 동료 작업을 취소하고, 종료할 때는 채널을 닫고 `sync.WaitGroup`으로 작업자 종료를 기다린다.
- [세션 연결](sessions.go): Copilot SDK(소프트웨어 개발 도구) 호출을 `session` 인터페이스 뒤에 둔다. [단위 검사](agents_test.go)는 모델을 호출하지 않고 배정, 인계, 재사용, 취소와 종료를 검증한다.

새 분석 역할은 [역할 지침](.github/agents)에 파일을 추가하고 같은 이름의 `role` 구현을 `newOrchestrator`에 등록한다. 조정자가 선택할 수 있도록 역할 지침에 선택 기준을 적는다. [Go의 인터페이스와 합성](https://go.dev/doc/effective_go#interfaces_and_types), [채널과 취소](https://go.dev/blog/pipelines)를 설계 기준으로 삼는다.

## 검사

`go test ./...`와 `go vet ./...`는 기본적으로 모델을 호출하지 않는다. [자동 검사](.github/workflows/lint.yml)는 경합 검사와 함께 `TEST_WIKI=1`로 공식 위키 서버를, `TEST_BROWSER=1`로 Chrome을 사용한다.

`TEST_TEAM=1`에서 `go test -run TestLiveTeam -v .`를 실행하면 [통합 검사](team_test.go)가 실제 모델을 호출한다. 같은 연결에서 지방자치법 제28조 조사와 설문 작성을 순서대로 요청한다. 초안은 로컬에 남기고 위키에는 쓰지 않는다.

코드와 자체 문서는 [CC0 1.0](LICENSE)을 적용한다. 외부 자료와 런타임은 각 공급자의 이용 조건을 따른다.
