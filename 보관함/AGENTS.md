# 원본·결과 보관과 법령 조회

`보관함/`에 적용한다. 공통 규약은 [조사 규칙](../AGENTS.md)을 따른다.

## 구성

- `보관함/다운로드/<host>/` — 외부에서 받은 **원본 (불변)**. 수정·삭제 금지. 시간순서는 `.meta.json`의 `collected_at`으로 추적.
- `보관함/결과/` — 처리·정리된 한국어 산출물(Markdown).
- `보관함/양식/` — 재사용 양식·템플릿·작성 안내.
- `보관함/{legalize,precedent,admrule,ordinance}-kr/` — 법령·판례·행정규칙·조례 로컬 저장소(선택).

## 파일명 규칙

- `보관함/결과/`, `보관함/양식/`, `notebooks/`, `회고/` 등 사용자용 한국어 산출물은 **한글 파일명**.
- 날짜 접두어가 필요한 사용자용 산출물은 `<YYYY-MM-DD> <한글 파일명>.<ext>` 형태를 기본으로 한다.
- `보관함/결과/`는 `<YYYY-MM-DD> <한글 파일명>.md` 형태를 기본으로 한다.
- `보관함/양식/`의 재사용 템플릿·작성 안내는 날짜 접두어 없이 `<대상>-<용도>.md` 형태를 기본으로 한다.
- `보관함/다운로드/` 의 host·머신 식별 경로는 원어 그대로 유지 (예외).
- 코드·메타·로그·도구 설정은 영어 파일명.

## 폴더 구조 규칙

사용자가 명시하거나 별도 규칙이 있는 경우에만 산출물 폴더 아래에 하위 폴더를 둔다.

## 처리된 Markdown 형식

```markdown
---
title: "<title>"
source_url: "<original URL>"
collected_at: "<ISO-8601>"
content_sha256: "<hash>"
license: "KOGL Type 1"
pii_masked: true
---
# <title>

본문 …

---
출처: <original URL> · 수집 <ISO-8601> · sha256:<short hash>
```

## 법령·판례·자치법규 조회 우선순위

법령·판례·행정규칙·조례 검색 시 다음 순서를 따른다. **첫 번째로 충분한 결과를 주는 단계에서 멈춘다.**

| 순위 | 자료원 | 대상 |
| --- | --- | --- |
| 1 — 로컬 복제본 | `보관함/legalize-kr/kr/{법령명}/` | 법률·시행령·시행규칙 |
|  | `보관함/precedent-kr/{사건종류}/{법원등급}/` | 판례 |
|  | `보관함/admrule-kr/{기관경로}/{종류}/` | 행정규칙 (고시·훈령) |
|  | `보관함/ordinance-kr/{광역}/{기초}/{종류}/` | 자치법규 |
| 2 — `legalize-kr` MCP | MCP 도구 (`laws_*`, `precedents_*`, `admrules_*`, `ordinances_*`) | 위와 동일 범위 |
| 3 — 웹 | `law.go.kr`, `elis.go.kr`, 법원 사이트, 웹 검색 | 1·2가 부족할 때 공식 출처 |

### 로컬 저장소가 없을 때

기본은 `legalize-kr` MCP를 사용한다. 로컬에서 개정 이력까지 조회하려면 필요한 저장소의 전체 이력을 받는다. 다음은 [법령 저장소](https://github.com/legalize-kr/legalize-kr) 예시다. `--depth`로 이력을 자르면 과거 판본을 판별할 수 없다.

```powershell
git clone --sparse https://github.com/legalize-kr/legalize-kr.git 보관함\legalize-kr
git -C 보관함\legalize-kr sparse-checkout set kr/지방자치법
$env:LEGALIZE_LOCAL_ROOT = "$PWD\보관함"
```

`--sparse`는 작업 트리만 줄인다. 위 환경 변수는 Copilot을 시작할 셸에서 지정한다. 로컬 판본은 해당 복제본의 최신 커밋까지 반영한다.

### 자치법규 지역 범위

`보관함/ordinance-kr/` 또는 MCP `ordinances_*` 조회 시:

- 먼저 `location.txt`를 읽어 대상 광역·기초를 결정한다.
- `보관함/ordinance-kr/{광역}/{기초}/` 경로로 검색 범위를 제한한다.
- 사용자가 명시적으로 다른 지역을 지정하지 않는 한 다른 지역의 조례를 참조하지 않는다.

## 금지

- `보관함/다운로드/` 파일을 수정·삭제하지 않는다.
- 원본은 개인 검토용이며 외부 공유 금지.
