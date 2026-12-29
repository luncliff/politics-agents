---
name: setup-notebooklm-mcp
description: 공유 NotebookLM 노트북의 접근 상태를 확인하고 출처가 있는 답을 찾는다.
---

1. [인증 절차](../../../notebooks/README.md)와 [등록 목록](../../../notebooks/shared-notebooks.json)을 읽는다. 사용자가 승인한 공개 질의만 전송한다.
2. 주제에 맞는 후보를 고른다. 후보가 없을 때만 `notebook_list`를 쓴다.
3. `notebook_get`으로 접근을 확인하고 `notebook_describe`로 관련성을 점검한다. 인증이 만료되면 재인증 뒤 `refresh_auth`를 한 번 실행한다.
4. `notebook_query`로 질의해 근거 링크와 함께 요약한다. 응답과 해석을 분리한다. 접근 실패나 인용 누락은 명시한다. 추측으로 채우지 않는다.
