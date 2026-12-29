# Copilot 에이전트 시작하기

GitHub Copilot CLI(명령줄 도구)에서 `/team` 뒤에 원하는 결과를 적는다. 질문에 답하거나, 무언가를 만들거나, 이전 작업을 고쳐 이어갈 수 있다. 에이전트가 역할을 나누고 결과를 점검한다. 사용자는 [완료 기준](문서/에이전트-요구사항.md)에 맞는지 살핀 뒤 위키에 남길 판본과 커밋할 파일을 결정한다.

## 처음 실행하기

Git, [GitHub Copilot CLI](https://docs.github.com/copilot/how-tos/set-up/install-copilot-cli) 이용 권한과 로그인, [Go 1.26 이상](go.mod)이 필요하다. 위키와 Playwright는 Node.js 20 이상, 법령과 NotebookLM은 `uvx`를 사용한다. 저장소에는 Go 코드만 둔다. 외부 도구의 실행 환경은 별도다.

```powershell
git clone https://github.com/luncliff/politics-agents.git
cd politics-agents
$env:COPILOT_HOME = "$PWD\.copilot"
copilot
```

인증을 요구하면 같은 환경에서 `copilot login`을 실행한다. [프로젝트 설정](.github/copilot/settings.json)과 [도구 목록](.mcp.json)을 검토한 뒤 폴더를 신뢰할지 결정한다. 신뢰하기 전에는 프로젝트 서버가 표시되지 않는다. 기본 모델은 **MAI 2 Code Flash**(`mai-code-2-flash`)다. `/skills list`에서 `team`, `/mcp list`에서 `llmwiki`를 확인한다.

## 원하는 결과를 말하기

다음 예시 중 하나를 Copilot 대화창에 입력한다. 지역을 지정하지 않은 지역 조사에는 [기본 지역](location.txt)을 적용한다.

```text
/team 주민 간담회 30분 진행표를 만들어 줘. 주민 발언에 최소 15분을 배정하고 표로 보여 줘.
/team 방금 만든 진행표에서 처음 참석한 사람이 참여하기 어려운 부분만 짚어 줘.
/team 그 부분을 고쳐 줘. 전체 시간과 주민 발언 시간은 유지해 줘.
/team 지방자치법 제28조에서 주민에게 의무를 부과하는 조례의 요건을 한 문장으로 설명해 줘.
```

[/team](.agents/skills/team/SKILL.md)은 요청을 [Go 명령](main.go)으로 실행한다. 승인 전에 명령과 전달할 내용을 확인한다. [Copilot SDK(소프트웨어 개발 도구)](https://github.com/microsoft/copilot-sdk/tree/go/v2.0.16/go)가 런타임을 시작한다. 번들이 없는 복제 직후에는 설치된 Copilot CLI를 사용한다.

결과와 64자리 해시가 돌아온다. 진행표나 안내문은 요청한 형식으로 받는다. 법령처럼 근거를 지정한 요청은 답을 먼저 보여 주고 사실·근거·확인 범위를 뒤에 붙인다. 대화에서 이전 결과를 지목하면 Copilot이 해당 본문을 작업 원문으로 전달한다. 원문은 사실을 입증하는 출처가 아니다.

## 누가 참여하고 언제 끝나는가

| 요청 | 첫 초안까지의 작업 |
| --- | --- |
| 법령이나 검토한 자료 지정 | 조사자와 검토자가 각각 원자료를 읽고 동시에 분석한다. 편집자가 두 결과를 종합한다. |
| 근거 자료 없이 스킬 지정 | 조정자가 요청에 맞는 역할을 고른다. 조사자를 부르지 않으면 편집자가 스킬의 작성 기준을 적용한다. |
| 제작·수정·검토 | 조정자가 편집자에게 바로 맡기거나 필요한 역할만 부른다. 사용자가 준 원문만으로 작업할 때 외부 사실을 덧붙이지 않는다. |

[조정자](.github/agents/orchestrator.agent.md)는 요청한 내용과 형식을 본문과 대조한다. 분석이 부족하면 해당 역할에만 다시 보내고 나머지 분석은 재사용한다. 표현만 고칠 때는 편집자만 다시 호출한다. Go가 자료 번호와 인용 문구를 검증하고 조정자가 완료로 판단해야 파일이 생긴다.

- 초안은 처음 한 번 쓰고 **최대 두 번** 고친다. 조정자는 처음에 한 번 역할을 배정한다. 이후 초안마다 분석 0~2회, 편집 한 번, 완료 판정 한 번씩 모델을 호출한다. 각 호출은 Copilot 사용량에 반영될 수 있다.
- 같은 요청의 보완은 이전 대화를 이어간다. 이전 답을 발전시키려면 작업할 원문이나 위키에서 가져올 내용을 질문에 명시한다.
- Go의 자료 준비와 대기·분석·편집에는 요청당 5분 제한이 있다. 한 역할이 실패하면 진행 중인 동료 작업을 취소한다. 검증 실패나 보완 한도 초과로 중단하면 미완성 판본은 저장하지 않는다. [장애 대응](SECURITY.md)을 참고한다.

## 터미널에서 직접 실행하기

저장소 루트에서 실행한다. `--` 뒤에는 요청을 적는다. 명령마다 새 프로세스가 시작되므로 세션은 한 요청의 보완 작업까지만 유지된다.

```powershell
go run . -- '주민 간담회 30분 진행표를 표로 만들어 줘.'
go run . -input '간담회는 오후 3시부터 30분간 진행합니다.' -- '시간은 그대로 두고 안내문을 더 간결하게 고쳐 줘.'
go run . -law 지방자치법 -article 제28조 -- '법률의 위임이 필요한 경우만 정리해 줘.'
go run . -skill track-transit -source '2026-05 경기도 성남시 버스 노선 관리 권한 구조.md' -- '제10조의 노선 변경 절차를 요약해 줘.'
```

| 입력 | 쓰임 |
| --- | --- |
| `-input` | 고치거나 검토할 원문을 문자열로 전달한다. 비공개 정보는 넣지 않는다. |
| `-law`와 `-article` | Legalize KR의 `laws_article` 응답. [로컬 법령 저장소](보관함/AGENTS.md)가 있으면 우선 사용한다. 한국 기준 오늘 날짜와 파일 시행일을 대조하고 로컬 복제본 사용 여부를 근거에 표시한다. 조문별 시행일과 경과 규정은 별도 확인한다. |
| `-source` | [결과 폴더](보관함/결과) 바로 아래의 검토한 Markdown 파일명. 여러 번 지정할 수 있다. [필수 메타데이터](보관함/AGENTS.md)와 본문 크기(최대 100,000바이트)를 검사한다. |
| `-skill` | [스킬](.agents/skills) 하나의 분석·작성 기준. `-input`과 `-skill neutralize-report-language`를 함께 쓰면 원문을 다듬을 수 있다. 실행 권한은 추가하지 않는다. |
| 근거 없음 | 주어진 조건으로 만들거나 고친다. 새 사실을 확인해야 하면 필요한 자료를 밝힌다. |

런타임을 포함하려면 `go tool bundler`를 실행한 뒤 `go build .`로 빌드한다. 번들러는 최초 빌드와 SDK 변경 때만 필요하다. Windows에서는 위 예시의 `go run .`을 `.\politics-agents.exe`로 바꾼다. 실행 파일도 역할 지침과 설정을 읽으므로 저장소 루트에서 실행한다.

터미널에서 초안을 만들면 표준 출력에는 초안만 나온다. 표준 오류의 `role`로 역할을 구분한다. `opened`는 새 세션, `start`는 모델 호출 시작을 뜻한다. `done` 또는 `failed`에는 소요 시간(`elapsed`)이 표시된다. 저장 경로는 `draft`의 `path`에서 확인한다.

## 여러 요청에서 같은 세션 쓰기

요청마다 Go 프로세스를 시작하지 않으려면 아래처럼 [civic 서버](civic.go)를 한 대화에만 연결한다. 프로젝트 설정은 바뀌지 않는다.

```powershell
copilot --additional-mcp-config '{"mcpServers":{"civic":{"type":"stdio","command":"go","args":["run",".","civic"],"tools":["draft"]}}}'
```

`/mcp get civic`에서 `draft`를 확인한다. 이제 `/team`은 명령 대신 이 도구를 쓴다. 독립 요청은 앞선 작업이 끝날 때까지 기다린다. 역할별 세션은 재사용하되 새 요청을 보내기 전에 이전 대화 이력을 비운다.

## 검토한 답을 지식으로 남기기

1. `.copilot/drafts/<해시>.md`를 연다. [검사 코드](editor.go)는 사실별 출처 번호와 근거 문구가 입력에 있는지 확인한다. 본문 행 번호는 메타데이터를 뺀 **입력 자료** 기준이다. 사실이 실제로 도출되는지, 자료가 최신인지, 개인정보가 없는지는 사람이 판단한다.
2. 검토한 초안의 파일명에서 확장자를 뺀 64자리 해시를 아래 명령에 넣는다. 내용이 바뀌거나 같은 페이지가 이미 있으면 저장을 거부한다. 제목을 생략하면 본문 첫 줄에서 최대 100자를 쓴다. 표처럼 첫 줄에 주제가 없으면 검색할 제목을 함께 지정한다.

   ```powershell
   go run . save '검토한 초안의 64자리 해시' '주민 간담회 진행표'
   ```

3. [LLM Wiki 공식 서버](https://github.com/microsoft/llmwiki/tree/504891fae83f796ecf3ab295413dc125c61d8d02/plugin)가 [프로젝트 위키](.wiki/AGENTS.md)에 한국어 페이지를 추가하고 [색인](.wiki/wiki/index.md)을 갱신한다. 위키가 없으면 첫 저장 때 초기화한다. 공식 서버가 다시 생성하는 색인 항목명은 영어다. 다음 요청에서 `wiki_query`로 검색하고 `wiki_read_page`로 가장 관련 있는 본문을 읽는다. 과거 답변은 새 사실의 근거로 쓰지 않는다.
4. `git status --short`로 변경을 확인한다. 검토한 위키 파일만 `git add`로 선택하고 `git diff --cached`를 읽은 뒤 직접 커밋한다.

VS Code 확장이 없어도 된다. [위키 연결 코드](wiki.go)가 공식 플러그인의 MCP(Model Context Protocol, 모델과 도구의 연결 규약) 서버를 내려받아 실행 전에 SHA-256을 확인한다. 위키 도구 중 검색·열람·점검만 대화 세션에 노출한다.

이전 작업을 찾기만 할 때는 “위키에서 간담회 진행표를 찾아 보여 줘”라고 한다. 새 결과가 필요하면 `/team 위키에서 간담회 진행표를 찾아 45분짜리로 바꿔 줘`처럼 지시한다. 같은 절차를 반복할 때는 재사용할 기준을 [스킬](.agents/skills)에 반영하고 변경 내역을 검토한다.

## 분야별 도구

- [자료원 선택](문서/AGENTS.md) · [조례 수집](.agents/skills/collect-ordinance/SKILL.md) · [예산 추적](.agents/skills/track-budget/SKILL.md) · [NotebookLM](notebooks/README.md)
- [성남시의회 회의록](.agents/skills/scrape-council-minutes/SKILL.md): Chrome이 있는 환경에서 `go run ./cmd/minutes records.jsonl`로 수집한다.
- [합성 시민 패널](문서/nemotron-personas.md): `go run ./cmd/panel -local -size 10 -seed 42`로 같은 표본을 재현한다.
