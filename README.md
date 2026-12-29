# 한국 사회·정치 조사팀

GitHub Copilot CLI(명령줄 도구)에서 `/team` 뒤에 질문이나 만들 문서를 적는다. 조사자와 검토자가 서로의 결론을 보지 않고 작업한다. 편집자가 두 결과를 대조해 한국어 초안을 만든다. 검토한 초안만 위키에 넣고 Git으로 관리한다.

## 처음 실행하기

Git, [GitHub Copilot CLI](https://docs.github.com/copilot/how-tos/set-up/install-copilot-cli) 이용 권한과 로그인, [Go 1.26 이상](go.mod)이 필요하다. 위키와 Playwright는 Node.js 20 이상, 법령과 NotebookLM은 `uvx`를 사용한다. 저장소에는 Go 코드만 둔다. 외부 도구의 실행 환경은 별도다.

```powershell
git clone https://github.com/luncliff/politics-agents.git
cd politics-agents
$env:COPILOT_HOME = "$PWD\.copilot"
copilot
```

인증을 요구하면 같은 환경에서 `copilot login`을 실행한다. [프로젝트 설정](.github/copilot/settings.json)과 [도구 목록](.mcp.json)을 검토한 뒤 폴더를 신뢰한다. 기본 모델은 **MAI 2 Code Flash**(`mai-code-2-flash`)다. `/skills list`로 `team`을 확인한다.

```text
/team 지방자치법 제28조를 근거로 조례안 검토표를 만들어 줘.
/team 기존 버스 노선 관리 권한 자료로 성남시와 경기도의 역할을 비교해 줘.
/team 분당구 버스 이용 실태를 조사할 설문 초안을 만들어 줘.
```

[/team](.agents/skills/team/SKILL.md)은 [civic 서버](cmd/civic/main.go)의 `draft` 도구를 호출한다. 첫 실행 때 [Copilot SDK(소프트웨어 개발 도구)](https://github.com/microsoft/copilot-sdk/tree/go/v2.0.16/go)의 번들러로 해당 운영체제용 런타임을 받는다. 이후에는 같은 번들을 재사용한다. 도구 권한을 요청하면 전달할 자료를 확인한다. 팀 한 번에 모델 세션 세 개를 사용한다.

## 터미널에서 직접 실행하기

저장소 루트에서 실행한다. `go tool bundler`는 처음과 SDK 변경 때만 필요하다. `go build .`로 런타임을 포함한 실행 파일도 만들 수 있다. 실행 위치는 역할·설정·자료가 있는 저장소 루트다.

```powershell
go tool bundler
go run . -law 지방자치법 -article 제28조 -- '법률의 위임이 필요한 경우만 정리해 줘.'
go run . -skill track-transit -source '2026-05 경기도 성남시 버스 노선 관리 권한 구조.md' -- '제10조의 노선 변경 절차를 요약해 줘.'
```

| 입력 | 팀이 사용하는 근거 |
| --- | --- |
| `-law`와 `-article` | Legalize KR의 `laws_article` 응답. [로컬 법령 저장소](보관함/AGENTS.md)가 있으면 우선 사용한다. 한국 기준 오늘 날짜와 파일 시행일을 대조하고 로컬 복제본 사용 여부를 근거에 표시한다. 조문별 시행일과 경과 규정은 별도 확인한다. |
| `-source` | [결과 폴더](보관함/결과) 바로 아래의 검토한 Markdown 파일명. 여러 번 지정할 수 있다. [필수 메타데이터](보관함/AGENTS.md)와 본문 크기(최대 100,000바이트)를 검사한다. |
| `-skill` | [분야별 스킬](.agents/skills) 하나의 조사 기준. 조사 세션에 실행 권한을 추가하지 않는다. |
| 근거 없음 | 제안·설문·조사 설계를 작성한다. 확인된 사실을 새로 주장할 수 없다. |

자료 수집은 대화 세션과 Go가 맡는다. [조사자](.github/agents/researcher.agent.md)와 [검토자](.github/agents/reviewer.agent.md)는 독립 세션에서 동시에 작업한다. [Go 조정 코드](team.go)가 채널로 두 결과를 받은 뒤 [편집자](.github/agents/editor.agent.md)를 실행한다. 한 세션이 실패하면 동료 세션을 취소하고 편집을 중단한다. 전체 제한 시간은 5분이다.

## 검토한 답을 지식으로 남기기

1. 터미널에 나타난 `.copilot/drafts/<해시>.md`를 연다. [검사 코드](main.go)는 사실별 출처 번호와 근거 문구가 입력에 있는지 확인한다. 본문 행 번호는 메타데이터를 뺀 **입력 자료** 기준이다. 사실이 실제로 도출되는지, 자료가 최신인지, 개인정보가 없는지는 사람이 판단한다.
2. 검토한 초안의 파일명에서 확장자를 뺀 64자리 해시를 아래 명령에 넣는다. 내용이 바뀌거나 같은 페이지가 이미 있으면 저장을 거부한다.

   ```powershell
   go run . save '검토한 초안의 64자리 해시'
   ```

3. [LLM Wiki 공식 서버](https://github.com/microsoft/llmwiki/tree/504891fae83f796ecf3ab295413dc125c61d8d02/plugin)가 `.wiki/`를 초기화하고 한국어 페이지와 색인을 기록한다. 외부 서버가 생성하는 관리 파일과 색인 항목명은 영어다. 다음 질문부터 `wiki_query`로 검색한 결과를 참고한다. 과거 답변은 새 사실의 근거로 쓰지 않는다.
4. `git status --short`로 변경을 확인한다. 검토한 위키 파일만 `git add`로 선택하고 `git diff --cached`를 읽은 뒤 직접 커밋한다.

VS Code 확장이 없어도 된다. [Go 연결 코드](mcp.go)가 공식 플러그인의 MCP(Model Context Protocol, 모델과 도구의 연결 규약) 서버를 내려받아 실행 전에 SHA-256을 확인한다. 위키 도구 중 검색·열람·점검만 대화 세션에 노출한다.

## 분야별 도구와 점검

- [자료원 선택](문서/AGENTS.md) · [조례 수집](.agents/skills/collect-ordinance/SKILL.md) · [예산 추적](.agents/skills/track-budget/SKILL.md) · [NotebookLM](notebooks/README.md)
- [성남시의회 회의록](.agents/skills/scrape-council-minutes/SKILL.md): Chrome이 있는 환경에서 `go run ./cmd/minutes records.jsonl`로 수집한다.
- [합성 시민 패널](문서/nemotron-personas.md): `go run ./cmd/panel -local -size 10 -seed 42`로 같은 표본을 재현한다.
- `go test ./...`는 기본적으로 모델을 호출하지 않는다. `TEST_WIKI=1`이면 공식 서버, `TEST_BROWSER=1`이면 Chrome으로 임시 자료를 검사한다. [자동 검사](.github/workflows/lint.yml)는 두 검사를 모두 실행한다.
- `TEST_TEAM=1`에서 `go test -run TestLiveTeam -v .`를 실행하면 실제 Copilot 세션 세 개를 사용한다. [통합 검사](team_test.go)는 `civic`으로 지방자치법 제28조를 조사하고, 인용과 초안 해시를 대조한다. 위키에는 저장하지 않는다.
- 인증·호출 제한·근거 오류는 [보안 및 장애 대응](SECURITY.md)을 따른다. 운영 규칙은 [AGENTS.md](AGENTS.md)에 있다.

코드와 자체 문서는 [CC0 1.0](LICENSE)을 적용한다. 외부 자료와 런타임은 각 공급자의 이용 조건을 따른다.
