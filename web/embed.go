package web

import "embed"

// Dist 是构建后的 SPA（web/dist），由 ufiweb 二进制内嵌提供。
//
//go:embed dist
var Dist embed.FS
