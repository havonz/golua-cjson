# golua-cjson

`golua-cjson` 为 [`github.com/arnodel/golua`](https://github.com/arnodel/golua) 提供纯 Go 的 `cjson`、`cjson.safe` 与 `cjson.util` 扩展模块，不依赖 C bridge。

## 使用方式

```go
package main

import (
	"os"

	"github.com/arnodel/golua/lib"
	rt "github.com/arnodel/golua/runtime"
	goluacjson "github.com/havonz/golua-cjson"
)

func main() {
	r := rt.New(os.Stdout)
	defer r.Close(nil)

	stdCleanup := lib.LoadAll(r)
	defer stdCleanup()

	cjsonCleanup := goluacjson.LoadAll(r)
	defer cjsonCleanup()
}
```

加载完成后，Lua 侧可以直接：

```lua
local cjson = require "cjson"
local cjson_safe = require "cjson.safe"
```

## 兼容基线

- `golua` 依赖固定到 commit `1de6171e59db11713ce0e7f9ccbbba95f5ccad15`
- `openresty/lua-cjson` 测试与文档快照固定到 commit `c305d55c7f321c01b4d135ef6d41879fd5f8e9f5`

Vendored 上游文档和测试资产位于 `testdata/lua-cjson/`。

## 验证

```bash
go test ./...
```

当前测试覆盖：

- vendored `tests/test.lua`
- vendored `tests/agentzh.t`
- Go 层的模块/配置/编解码单元测试
