FROM node:22.16-alpine AS build

WORKDIR /src

COPY package.json package-lock.json ./
RUN npm ci --ignore-scripts --no-audit --no-fund

COPY . .

ARG NEXT_PUBLIC_AURA_API_BASE_URL
ENV NEXT_PUBLIC_AURA_API_BASE_URL=${NEXT_PUBLIC_AURA_API_BASE_URL}

RUN npm run build

FROM node:22.16-alpine AS runtime

WORKDIR /app

COPY --from=build /src/package.json /src/package-lock.json ./
COPY --from=build /src/node_modules ./node_modules
COPY --from=build /src/dist ./dist

ENV NODE_ENV=production
ENV HOSTNAME=0.0.0.0
ENV PORT=3000

EXPOSE 3000

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
  CMD wget -q -O /dev/null http://127.0.0.1:3000/admin || exit 1

CMD ["./node_modules/.bin/vinext", "start", "--hostname", "0.0.0.0", "--port", "3000"]
