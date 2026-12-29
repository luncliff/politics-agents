---
title: Nemotron-Personas-Korea 데이터셋
source_url: https://huggingface.co/datasets/nvidia/Nemotron-Personas-Korea
license: CC BY 4.0
---

# Nemotron-Personas-Korea

대한민국 인구통계·지리·성격 분포에 정렬된 합성 페르소나 데이터셋.
본 저장소는 시민 페르소나 패널 시뮬레이션의 입력 자료로 사용한다.

## [NVIDIA의 데이터셋 설명](https://huggingface.co/datasets/nvidia/Nemotron-Personas-Korea)

- 발행: NVIDIA Corporation, 2026-04-20
- 라이선스: **Creative Commons Attribution 4.0 International (CC BY 4.0)** — 상업·비상업 모두 허용, **저작자표시 의무**
- 규모: 100만 레코드, 700만 페르소나 텍스트, 1.7B 토큰, 약 2.0 GB
- 필드: 26개 (페르소나 7 + 페르소나 속성 6 + 인구통계·지리 컨텍스트 12 + uuid 1)
- 커버리지: 17개 시도 + 252개 시군구
- 대상: **만 19세 이상 성인만** 포함
- 합성 근거: KOSIS, 대법원, 국민건강보험공단(공공누리 0유형), 한국농촌경제연구원(공공누리 4유형), NAVER Cloud
- 생성 방식: NVIDIA NeMo Data Designer + 자체 PGM + google/gemma-4-31B-it (Apache-2.0)

## 활용 (본 저장소 한정)

| 단계 | 산출물 |
| --- | --- |
| 원본 보존 | `보관함/다운로드/huggingface.co/datasets/nvidia/Nemotron-Personas-Korea/data/*.parquet` (Git 제외) |
| 인용 메타 | 같은 경로 `*.parquet.meta.json` (`content_sha256`, `source_url`, `collected_at`) |
| 전국·지역 패널 | 표준 출력에 한 줄당 카드 한 장(JSONL), 표준 오류에 출처·시드 |
| 시민 검토 | `보관함/결과/<YYYY-MM-DD> <slug>.md` |

## 어댑터·도구

대용량 원본을 받을 때만 `go run ./cmd/panel -fetch`를 실행한다. [표본 도구](../cmd/panel/main.go)는 기존 파일을 덮어쓰지 않는다.

```powershell
go run ./cmd/panel -size 10 -seed 42
go run ./cmd/panel -local -size 10 -seed 42
```

첫 명령은 전국, 두 번째는 [기본 지역](../location.txt)에 해당하는 카드만 고른다. 시도·성별·연령대별로 나눈 뒤 각 집단에서 돌아가며 한 장씩 뽑는다. 집단 구성비는 실제 인구 비율과 다르다. 같은 원본과 시드로 표본을 재현할 수 있다. 검토는 [review-persona](../.agents/skills/review-persona/SKILL.md)를 따른다.

카드에는 [공개 명세](https://huggingface.co/datasets/nvidia/Nemotron-Personas-Korea/tree/ada0f5b53a38bb5a30cce09358adde883c1ab63a)의 나이·성별·시도·시군구·직업·가족 유형(`family_type`)·학력·인물 설명(`persona`)만 담는다.

## 정책 (본 저장소)

- **이름 필드 미사용**: 합성이지만 동명이 가능하므로 카드 라이브러리에서 `name`/성씨 필드 제외.
- **PII 추가 금지**: 합성 페르소나에 연락처·주소·실제 SNS 등 추가 PII 결합 금지.
- **출처 표시**: 모든 파생 산출물에 `출처: NVIDIA Nemotron-Personas-Korea (CC BY 4.0)`와
  합성 자료임을 밝히는 문구를 포함한다([조사 규칙](../AGENTS.md)).
- **시뮬레이션 표기**: 페르소나 응답은 여론조사 결과로 일반화하지 않는다.
- **데이터 한계 고지**: 19세 미만, 외국인 거주민, gender(생물학적 sex와 구분) 정보는 데이터셋에 부재 → 누락된 관점으로 명시.

## 인용

```
@software{nvidia/Nemotron-Personas-Korea,
  author = {Kim, Hyunwoo and Ryu, Jihyeon and Lee, Jinho and Ryu, Hyungon and Praveen, Kiran and Prayaga, Shyamala and Thadaka, Kirit and Jennings, Will and Sadeghi, Bardiya and Sharabiani, Ashton and Choi, Yejin and Meyer, Yev},
  title  = {Nemotron-Personas-Korea: Synthetic Personas Aligned to Real-World Distributions for Korea},
  month  = {April},
  year   = {2026},
  url    = {https://huggingface.co/datasets/nvidia/Nemotron-Personas-Korea}
}
```
