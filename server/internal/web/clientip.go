package web

// ClientIPKey 是客户端 IP 在 gin 上下文中的键。
// middleware.RealIP 按「EO-Connecting-IP → X-Real-IP → X-Forwarded-For 首段 → RemoteAddr」
// 解析后写入该键；业务处理函数用 c.GetString(web.ClientIPKey) 取值写日志，
// 不要在业务层自己解析转发头。
const ClientIPKey = "client_ip"
