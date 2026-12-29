FROM mcr.microsoft.com/playwright:v1.66.1-noble
WORKDIR /app
COPY package*.json ./
RUN npm ci --ignore-scripts --omit=dev --no-audit --no-fund
COPY *.mjs ./
ENV HOME=/tmp
USER pwuser
CMD ["xvfb-run", "-a", "node", "server.mjs"]
