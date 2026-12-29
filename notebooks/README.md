# 공유 노트북 조회

[등록 목록](shared-notebooks.json)에서 주제에 맞는 노트북을 찾는다. [도구 설정](../.mcp.json)의 `notebooklm`은 선택 사항이다. 기본 팀 실행과 위키에는 Google 계정이 필요 없다.

계정 사용과 외부 질의에 동의한 경우에만 [NotebookLM 도구](https://github.com/jacob-bd/notebooklm-mcp-cli)로 로그인한다. 브라우저 인증 정보는 저장소에 커밋하지 않는다.

```powershell
uvx --from notebooklm-mcp-cli==0.21.5 nlm login
uvx --from notebooklm-mcp-cli==0.21.5 nlm doctor
uvx --from notebooklm-mcp-cli==0.21.5 nlm notebook list
```

목록 조회가 성공하면 Copilot에서 [조회 스킬](../.agents/skills/setup-notebooklm-mcp/SKILL.md)로 대상 노트북에 접근한다. 인증 만료 시 같은 셸에서 `nlm login --force`로 재인증한 뒤 다시 확인한다. 쿠키 파일이 있다는 사실만으로 접근 가능하다고 판단하지 않는다.
