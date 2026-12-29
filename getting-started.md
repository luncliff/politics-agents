# Copilot 조사팀 시작하기

GitHub Copilot CLI(명령줄 도구)에서 `/team` 뒤에 질문이나 만들 문서를 적는다. 조정자가 필요한 역할을 고르고 초안을 점검한다. 사용자는 근거를 검토한 뒤 위키에 남길 판본과 커밋할 파일을 결정한다.

## 처음 실행하기

Git, [GitHub Copilot CLI](https://docs.github.com/copilot/how-tos/set-up/install-copilot-cli) 이용 권한과 로그인, [Go 1.26 이상](go.mod)이 필요하다. 위키와 Playwright는 Node.js 20 이상, 법령과 NotebookLM은 `uvx`를 사용한다. 저장소에는 Go 코드만 둔다. 외부 도구의 실행 환경은 별도다.

```powershell
git clone https://github.com/luncliff/politics-agents.git
cd politics-agents
$env:COPILOT_HOME = "$PWD\.copilot"
copilot
```

인증을 요구하면 같은 환경에서 `copilot login`을 실행한다. [프로젝트 설정](.github/copilot/settings.json)과 [도구 목록](.mcp.json)을 검토한 뒤 폴더를 신뢰한다. 기본 모델은 **MAI 2 Code Flash**(`mai-code-2-flash`)다. `/skills list`에서 `team`, `/mcp list`에서 `civic`을 확인한다.

## 질문과 자료를 넘기기

다음 예시 중 하나를 Copilot 대화창에 입력한다. 지역을 지정하지 않은 지역 조사에는 [기본 지역](location.txt)을 적용한다.

```text
/team 지방자치법 제28조에서 주민에게 의무를 부과하는 조례의 요건을 한 문장으로 설명해 줘.
/team 기존 버스 노선 관리 권한 자료로 성남시와 경기도의 역할을 비교해 줘.
/team 사실 주장은 넣지 말고 버스 정류장 이용 설문 문항 한 개만 작성해 줘.
```

[/team](.agents/skills/team/SKILL.md)은 [civic 서버](cmd/civic/main.go)의 `draft` 도구를 호출한다. 승인 전에 질문과 전달할 공개 자료를 확인한다. 첫 호출 때 [Copilot SDK(소프트웨어 개발 도구)](https://github.com/microsoft/copilot-sdk/tree/go/v2.0.16/go)의 번들러가 런타임을 준비한다. 다음 호출부터 같은 연결의 Go 프로세스를 사용한다.

성공하면 한국어 초안과 64자리 해시가 돌아온다. 요청한 본문은 **해석**, 출처가 있는 사실은 **사실**, 불확실한 부분은 **확인 범위**에 나온다. 한 문장을 요청해도 근거와 확인 범위는 별도로 남는다.

## 누가 참여하고 언제 끝나는가

| 요청 | 첫 초안까지의 작업 |
| --- | --- |
| 법령이나 검토한 자료 지정 | 조사자와 검토자가 각각 원자료를 읽고 동시에 분석한다. 편집자가 두 결과를 종합한다. |
| 자료 없이 분야별 스킬만 지정 | 조사자가 해당 기준을 적용한다. 조정자가 필요하면 검토자도 배정한다. |
| 자료 없이 설문·서식 등 작성 | 조정자가 분석을 생략하고 편집자에게 바로 맡길 수 있다. 확인된 사실은 추가할 수 없다. |

[조정자](.github/agents/orchestrator.agent.md)는 요청한 내용과 형식을 본문과 대조한다. 분석이 부족하면 해당 역할에만 다시 보내고 나머지 분석은 재사용한다. 표현만 고칠 때는 편집자만 다시 호출한다. Go가 자료 번호와 인용 문구를 검증하고 조정자가 완료로 판단해야 파일이 생긴다.

- 초안은 처음 한 번 쓰고 **최대 두 번** 고친다. 조정자는 처음에 한 번 역할을 배정한다. 이후 초안마다 분석 0~2회, 편집 한 번, 완료 판정 한 번씩 모델을 호출한다. 각 호출은 Copilot 사용량에 반영될 수 있다.
- 같은 요청의 보완은 이전 대화를 이어간다. 새 `draft` 요청은 이전 요청의 분석·편집이 끝날 때까지 기다린다. 역할별 세션은 재사용하지만 새 요청을 보내기 전에 그 역할의 대화 이력을 비운다. 이전 답을 발전시키려면 검토한 자료나 위키에서 가져올 내용을 질문에 명시한다.
- Go의 자료 준비와 대기·분석·편집에는 요청당 5분, 최초 빌드를 포함한 외부 도구 호출에는 10분 제한이 있다. 한 역할이 실패하면 진행 중인 동료 작업을 취소한다. 검증 실패나 보완 한도 초과로 중단하면 미완성 판본은 저장하지 않는다. [장애 대응](SECURITY.md)을 참고한다.

## 터미널에서 직접 실행하기

저장소 루트에서 실행한다. `go tool bundler`는 처음과 SDK 변경 때만 필요하다. `--` 뒤에는 질문을 적는다. 명령마다 새 프로세스가 시작되므로 세션은 한 질문의 보완 작업까지만 유지된다.

```powershell
go tool bundler
go run . -- '버스 정류장 이용 설문 문항 한 개만 작성해 줘.'
go run . -law 지방자치법 -article 제28조 -- '법률의 위임이 필요한 경우만 정리해 줘.'
go run . -skill track-transit -source '2026-05 경기도 성남시 버스 노선 관리 권한 구조.md' -- '제10조의 노선 변경 절차를 요약해 줘.'
```

| 입력 | 팀이 사용하는 근거 |
| --- | --- |
| `-law`와 `-article` | Legalize KR의 `laws_article` 응답. [로컬 법령 저장소](보관함/AGENTS.md)가 있으면 우선 사용한다. 한국 기준 오늘 날짜와 파일 시행일을 대조하고 로컬 복제본 사용 여부를 근거에 표시한다. 조문별 시행일과 경과 규정은 별도 확인한다. |
| `-source` | [결과 폴더](보관함/결과) 바로 아래의 검토한 Markdown 파일명. 여러 번 지정할 수 있다. [필수 메타데이터](보관함/AGENTS.md)와 본문 크기(최대 100,000바이트)를 검사한다. |
| `-skill` | [분야별 스킬](.agents/skills) 하나의 조사 기준. 조사 세션에 실행 권한을 추가하지 않는다. |
| 근거 없음 | 제안·설문·조사 설계를 작성한다. 확인된 사실을 새로 주장할 수 없다. |

런타임을 포함한 실행 파일은 `go build .`로 만든다. Windows에서는 위 예시의 `go run .`을 `.\politics-agents.exe`로 바꾼다. 실행 파일도 역할 지침과 설정을 읽으므로 저장소 루트에서 실행한다.

터미널에서 초안을 만들면 표준 출력에는 초안만 나온다. 표준 오류의 `role`로 역할을 구분한다. `opened`는 새 세션, `start`는 모델 호출 시작을 뜻한다. `done` 또는 `failed`에는 소요 시간(`elapsed`)이 표시된다. 저장 경로는 `draft`의 `path`에서 확인한다.

## 검토한 답을 지식으로 남기기

1. `.copilot/drafts/<해시>.md`를 연다. [검사 코드](main.go)는 사실별 출처 번호와 근거 문구가 입력에 있는지 확인한다. 본문 행 번호는 메타데이터를 뺀 **입력 자료** 기준이다. 사실이 실제로 도출되는지, 자료가 최신인지, 개인정보가 없는지는 사람이 판단한다.
2. 검토한 초안의 파일명에서 확장자를 뺀 64자리 해시를 아래 명령에 넣는다. 내용이 바뀌거나 같은 페이지가 이미 있으면 저장을 거부한다.

   ```powershell
   go run . save '검토한 초안의 64자리 해시'
   ```

3. [LLM Wiki 공식 서버](https://github.com/microsoft/llmwiki/tree/504891fae83f796ecf3ab295413dc125c61d8d02/plugin)가 `.wiki/`를 초기화하고 한국어 페이지와 색인을 기록한다. 외부 서버가 생성하는 관리 파일과 색인 항목명은 영어다. 다음 질문부터 `wiki_query`로 검색한 결과를 참고한다. 과거 답변은 새 사실의 근거로 쓰지 않는다.
4. `git status --short`로 변경을 확인한다. 검토한 위키 파일만 `git add`로 선택하고 `git diff --cached`를 읽은 뒤 직접 커밋한다.

VS Code 확장이 없어도 된다. [Go 연결 코드](mcp.go)가 공식 플러그인의 MCP(Model Context Protocol, 모델과 도구의 연결 규약) 서버를 내려받아 실행 전에 SHA-256을 확인한다. 위키 도구 중 검색·열람·점검만 대화 세션에 노출한다.

## 분야별 도구

- [자료원 선택](문서/AGENTS.md) · [조례 수집](.agents/skills/collect-ordinance/SKILL.md) · [예산 추적](.agents/skills/track-budget/SKILL.md) · [NotebookLM](notebooks/README.md)
- [성남시의회 회의록](.agents/skills/scrape-council-minutes/SKILL.md): Chrome이 있는 환경에서 `go run ./cmd/minutes records.jsonl`로 수집한다.
- [합성 시민 패널](문서/nemotron-personas.md): `go run ./cmd/panel -local -size 10 -seed 42`로 같은 표본을 재현한다.
