FROM mcr.microsoft.com/playwright:v1.66.0-noble@sha256:34fd38488e4367bb217f88795119f8f07eb2822ee8684d7f24d3430945319bbe
WORKDIR /opt/release-ui
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1
RUN npm install --ignore-scripts --no-audit --no-fund --save-exact playwright@1.66.0 mysql2@3.27.0 \
    && npm ls --all \
    && node -e "require('node:fs').accessSync(require('playwright').chromium.executablePath()); require('mysql2/promise')"
ENV NODE_PATH=/opt/release-ui/node_modules
WORKDIR /src
