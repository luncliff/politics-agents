---
name: scrape-council-schedule
description: 지방의회 공식 누리집에서 연도·회기별 의사일정, 본회의·위원회 일정과 주요 의제를 Playwright로 확인한다.
argument-hint: "<의회명> [연도|전체] [연간의사일정|위원회|본회의]"
---

# 지방의회 의사일정

1. 요청한 의회와 연도를 확인한다. 지역을 지정하지 않으면 [기본 지역](../../../location.txt)을 따른다. [성남시의회](https://www.sncouncil.go.kr/kr/news/cmsYear.do), [경기도의회](https://www.ggc.go.kr/site/main/schedule/year/list) 또는 해당 의회 누리집의 연간의사일정을 찾는다.
2. [접근 규칙](../../../AGENTS.md)을 확인한 뒤 [Playwright](../../../.mcp.json)의 `browser_navigate`로 열고 `browser_snapshot`으로 연도 선택란·표 제목·열 이름을 읽는다. 선택란이 있으면 `browser_select_option`이나 `browser_click`을 사용한다.
3. `browser_wait_for`로 해당 연도 표시를 기다린 뒤 다시 읽는다. 여러 표가 있으면 제목으로 연도를 대조한다. 연도를 확인할 수 없거나 빈 표가 계속되면 확인 불가로 기록한다. 표 순서를 연도로 간주하지 않는다.
4. 회기 번호·종류, 집회일과 종료일, 회의일수, 주요 의제, 소관 위원회, 비고와 공식 링크를 날짜순으로 정리한다. 법정 일정은 근거 조항을 붙이고, 미확정 일정은 별도로 표시한다. 변경 공고가 있으면 이전 날짜와 변경일을 남긴다.
5. [출처와 수집 기록](../../../보관함/AGENTS.md)을 남기고 `browser_close`로 닫는다. 의원 이름 등 개인정보를 공개 전에 검토한다. 확정된 회기 번호는 [회의록 수집](../scrape-council-minutes/SKILL.md)에 사용한다.
