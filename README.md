# 한국 사회·정치 에이전트

GitHub Copilot CLI(명령줄 도구)에서 한국 사회와 정치에 관해 알고 싶은 것, 만들거나 고칠 것을 말한다. `/team`이 요청에 맞춰 역할을 조합한다. 승인한 지식은 LLM Wiki에, 반복할 절차는 스킬에 남기고 변경 내역은 Git으로 관리한다.

**[처음 실행하기](getting-started.md)** · [누적 요구사항과 완료 기준](문서/에이전트-요구사항.md) · [작업 규칙](AGENTS.md) · [권한과 장애 대응](SECURITY.md)

## 요청 하나를 처리하는 방식

[조정자](orchestrator.go)는 요청한 결과부터 확인한다. 간담회 진행표는 [편집자](editor.go)가 바로 만들 수 있다. 안내문에서 빠진 관점을 찾을 때는 [검토자](reviewer.go)를, 법령의 적용 조건을 설명할 때는 [조사자](researcher.go)와 검토자를 함께 부른다. 조정자는 결과를 보고 부족한 부분만 다시 맡긴다.

- [역할과 메시지](agent.go): 역할별 구조체는 `role` 인터페이스로 자신에게 필요한 입력을 구성한다. 각 작업자는 전용 채널에서 메시지를 순서대로 받아 하나의 세션으로 처리한다.
- [업무 인계](workflow.go): [직접 실행](main.go)과 [선택 연결 서버](civic.go)가 같은 흐름을 쓴다. 병렬 작업에서 한 역할이 실패하면 나머지 작업을 취소하고 모든 응답을 회수해 오류를 함께 반환한다.
- [세션 연결](sessions.go): 작업자는 실패한 세션만 즉시 닫는다. 정상 종료 시 호스트가 채널을 닫고 `sync.WaitGroup`으로 작업자 종료를 기다린다. 그 뒤 Copilot SDK(소프트웨어 개발 도구)의 `Client.Stop`이 남은 세션을 정리한다.
- [지식 관리](wiki.go): 공식 위키 서버에서 관련 페이지를 검색하고 본문을 가져온다. 사용자가 판본을 승인하면 [프로젝트 위키](.wiki/AGENTS.md)에 저장한다.

새 역할은 [역할 지침](.github/agents)과 같은 이름으로 구현하고 [업무 흐름](workflow.go)에 등록한다. 조정자 지침에 선택 기준을 적고 해당 역할을 단독으로 검사한다. [Go의 인터페이스와 합성](https://go.dev/doc/effective_go#interfaces_and_types), [채널과 취소](https://go.dev/blog/pipelines)를 설계 기준으로 삼는다.

## 검사

`go test ./...`와 `go vet ./...`는 기본적으로 모델을 호출하지 않는다. [역할 단독 검사](agent_test.go)는 `go test -run '^TestAgent/' .`로 실행한다. [협업 검사](workflow_test.go)는 선택적 인계·세션 재사용·취소·종료를 검증한다. [자동 검사](.github/workflows/lint.yml)는 경합 검사와 함께 `TEST_WIKI=1`로 [공식 위키 서버](wiki_test.go)를, `TEST_BROWSER=1`로 Chrome을 사용한다.

`TEST_TEAM=1`에서 `go test -run TestLiveTeam -v .`를 실행하면 [통합 검사](main_test.go)가 실제 모델을 호출한다. 같은 연결에서 지방자치법 제28조 질문과 설문 작성을 순서대로 요청한다. 결과는 로컬에 남기고 위키에는 쓰지 않는다.

코드와 자체 문서는 [CC0 1.0](LICENSE)을 적용한다. 외부 자료와 런타임은 각 공급자의 이용 조건을 따른다.
