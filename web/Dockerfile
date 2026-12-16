FROM node:22-alpine AS build

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .

# 可选：多条后端线路（英文逗号分隔），默认 /api/v1
ARG VITE_API_BASE_URLS=
ENV VITE_API_BASE_URLS=${VITE_API_BASE_URLS}

RUN npm run build

FROM nginx:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
# 安全响应头与 CSP：nginx.conf 在各 location 里 include 这两个文件
# （location 自己声明 add_header 后不再继承 server 级 add_header）。
COPY security-headers.conf csp.conf /etc/nginx/snippets/
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80
HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD wget -q --spider http://127.0.0.1/ || exit 1
