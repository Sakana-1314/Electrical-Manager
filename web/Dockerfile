# 通用构建：从源码构建网页端静态资源（本地 / docker build 默认目标）。
FROM node:22-alpine AS build

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .

ARG VITE_API_BASE_URL=/api/v1
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}

# 可选：多条后端线路（英文逗号分隔），配置后优先于 VITE_API_BASE_URL
ARG VITE_API_BASE_URLS=
ENV VITE_API_BASE_URLS=${VITE_API_BASE_URLS}

# 可选：账号密码登录的 Cloudflare Turnstile 公开 site key（非机密），对应后端 APP_TURNSTILE_ENABLED
ARG VITE_TURNSTILE_SITE_KEY=
ENV VITE_TURNSTILE_SITE_KEY=${VITE_TURNSTILE_SITE_KEY}
ARG VITE_TURNSTILE_SCRIPT_URL=
ENV VITE_TURNSTILE_SCRIPT_URL=${VITE_TURNSTILE_SCRIPT_URL}

RUN npm run build

# CI 专用：直接复用部署工作流里构建好的 dist（放到构建上下文 web/dist），
# 避免同一份网页端为了 Workers 与镜像两个目标重复 npm build。
FROM nginx:1.27-alpine AS prebuilt

COPY nginx.conf /etc/nginx/conf.d/default.conf
# 安全响应头与 CSP：nginx.conf 在各 location 里 include 这两个文件
# （location 自己声明 add_header 后不再继承 server 级 add_header）。
COPY security-headers.conf csp.conf /etc/nginx/snippets/
COPY dist /usr/share/nginx/html

EXPOSE 80
HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD wget -q --spider http://127.0.0.1/ || exit 1

# 默认（最后阶段）：运行通用构建产物。
FROM nginx:1.27-alpine AS runtime

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY security-headers.conf csp.conf /etc/nginx/snippets/
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80
HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD wget -q --spider http://127.0.0.1/ || exit 1
