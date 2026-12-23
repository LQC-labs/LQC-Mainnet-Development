# 환경 및 실제 Chromium 확인

- `/home/user/lqc-work`: `findmnt`는 ext4 `/dev/sdd` 하위 경로로 확인. `df -B1` 가용 491,796,545,536 bytes (약 458 GiB decimal / 458.0 GiB), 목표 100 GB 초과.
- `lsblk`: 현재 보이는 `/dev/sdd` 1 TiB ext4 외에 작은 ext4/swap 장치만 있음. `/mnt/r2-primary`, `/mnt/r2-recovery`는 mount 아님. `/mnt/c`, `/mnt/d`, `/mnt/e`는 9p Windows 드라이브의 read-only 노출이며 이곳에서 R2 물리 장치를 판정할 수 없음.
- Playwright 공식 문서는 설치된 Playwright 버전용 Chromium을 `npx playwright install chromium`으로 받고, Linux 의존성을 확인/설치할 때 `npx playwright install-deps chromium`을 사용하도록 안내한다. 브라우저 다운로드 위치는 `PLAYWRIGHT_BROWSERS_PATH`로 분리할 수 있다. 관리자가 필요한 system dependency 설치는 실행하지 않았다.
- Playwright 1.66.1의 공식 CLI 설치는 `https://cdn.playwright.dev/builds/cft/161.0.8219.4/linux64/chrome-linux64.zip` 요청에서 반복 `getaddrinfo EAI_AGAIN cdn.playwright.dev`로 끝났다. 종료 코드 1, 기록은 `../verification-20261220/playwright-chromium-install.log` 및 `.exit`에 있음.
- 따라서 실제 Chromium 연동시험은 미실행. Windows Chrome을 WSL seccomp 격리 밖에서 실행하지 않았다. CDN 연결이 복구된 뒤, 현재 Playwright lock/version에 맞춰 후보 전용 `PLAYWRIGHT_BROWSERS_PATH` 아래 설치하고 의존성을 변경 없이 확인한 다음, 승인된 격리 runner에서만 브라우저 시험을 이어갈 수 있다.

Playwright 공식 경로 안내: https://playwright.dev/docs/browsers
