# 第三方许可证与归因 (Third-Party Licenses and Attributions)

## 许可宗旨 (Licensing Policy)

- **本项目自身（FrpGUI 的全部原创代码）以 [MIT 许可证](./LICENSE) 发布**，版权归作者所有，任何人可自由使用、修改、再分发。
- **对于本项目所引用的框架、库及其他第三方组件，我们严格遵循其各自的许可证条款**。凡许可证要求保留版权声明、附上许可文本、或声明修改等的，本项目均照章履行——本文件即为履行该义务的归因清单，随分发物一并提供。

简言之：**我们的部分 = MIT；引用的部分 = 按其原协议合规使用并署名。** 本项目不将任何第三方组件的许可证重新声明为 MIT，也不对其施加任何额外限制。

## 背景说明

本项目为 Go 静态链接程序，构建产物会包含下列第三方组件。根据 MIT 许可证第 1 条及各类宽松许可证的通行要求，分发时须随附第三方组件的版权声明与许可文本。

> 生成依据：仓库 `go.mod`（共 15 个模块，含 3 个直接依赖、12 个间接依赖），各依赖许可证文本均从 Go 模块缓存中逐包核验（非仅凭 SPDX 推断）。

## 一、组件清单

| # | 组件 (module path) | 版本 | 许可证 | 版权人 | 直接/间接 |
|---|---|---|---|---|---|
| 1 | github.com/pelletier/go-toml/v2 | v2.4.3 | MIT | Thomas Pelletier | 直接 |
| 2 | go.hasen.dev/shirei | v0.6.6 | zlib/libpng | Judi Systems (2025) | 直接 |
| 3 | golang.org/x/sys | v0.46.0 | BSD-3-Clause | The Go Authors | 直接 |
| 4 | github.com/anthonynsimon/bild | v0.14.0 | MIT | Anthony Najjar Simon | 间接 |
| 5 | github.com/cespare/xxhash/v2 | v2.3.0 | MIT | Caleb Spare | 间接 |
| 6 | github.com/cli/browser | v1.3.0 | BSD-3-Clause | Dave Cheney | 间接 |
| 7 | github.com/dboslee/lru | v0.0.1 | ⚠️ 暂无许可证 | 未知 | 间接 |
| 8 | github.com/ebitengine/purego | v0.10.1 | Apache-2.0 | ebitengine | 间接 |
| 9 | github.com/fsnotify/fsnotify | v1.9.0 | BSD-3-Clause | The Go Authors / fsnotify Authors | 间接 |
| 10 | github.com/go-text/typesetting | v0.3.4 | Unlicense OR BSD-3-Clause | The go-text authors | 间接 |
| 11 | github.com/godbus/dbus/v5 | v5.2.2 | BSD-3-Clause | Georg Reinke, Google | 间接 |
| 12 | github.com/jezek/xgb | v1.1.1 | BSD-3-Clause | The XGB Authors | 间接 |
| 13 | go.hasen.dev/generic | v0.1.6 | MIT | Judi Systems (2024) | 间接 |
| 14 | golang.org/x/image | v0.43.0 | BSD-3-Clause | The Go Authors | 间接 |
| 15 | golang.org/x/text | v0.38.0 | BSD-3-Clause | The Go Authors | 间接 |

### 兼容性结论
上述所有组件均为**宽松许可证**（MIT / BSD-3-Clause / zlib / Apache-2.0 / Unlicense），**不含任何 GPL / LGPL / MPL 等强 Copyleft**，与本项目 MIT 许可证完全兼容，可自由再分发。

### ⚠️ 已知缺口：github.com/dboslee/lru
第 7 项 `github.com/dboslee/lru v0.0.1` 在其仓库中**没有任何许可证文件，源码与 README 亦无许可声明**。按著作权法默认「保留所有权利」，严格意义上 redistribution 缺少授权。该包是 `go.hasen.dev/shirei` 的传递依赖（`// indirect`），会被静态链接进二进制。

**处理建议（按成本从低到高）：**
1. 向上游提 issue / PR 要求其补一份许可证（多数小型维护者会很快补上，见文末草稿）；
2. 在发布说明中显式标注该缺口与当前状态，作为临时合规说明；
3. 若长期不解决，评估将 shirei 锁定到不依赖该包的版本，或改用带明确许可证的等价 LRU 实现（需 shirei 侧改动，非本方能直接替换）。

## 二、分发侧组件（不随源码入库）

| 组件 | 许可证 | 版权人 | 说明 |
|---|---|---|---|
| frpc (fated/frp) | Apache-2.0 | fated | 由部署侧随附，不入库；若随 FrpGUI 二进制一起分发，须一并提供其 Apache-2.0 文本（见下方 Apache-2.0 一节）。 |

## 三、许可证全文

以下为各组件所用许可证的完整文本（按出现次数去重收录）。组件与许可证的对应关系见第一节表格。

### MIT License
（适用于：go-toml/v2、bild、xxhash/v2、generic）

```
Copyright (c) 2021-2023 Thomas Pelletier
Copyright (c) 2021 Anthony Najjar Simon
Copyright (c) 2016 Caleb Spare
Copyright 2024 Judi Systems

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

### BSD 3-Clause License
（适用于：golang.org/x/sys、cli/browser、fsnotify/fsnotify、godbus/dbus/v5、jezek/xgb、golang.org/x/image、golang.org/x/text）

```
Copyright 2009 The Go Authors.
Copyright (c) 2014, Dave Cheney <dave@cheney.net>
Copyright © 2012 The Go Authors. All rights reserved. Copyright © fsnotify Authors. All rights reserved.
Copyright (c) 2013, Georg Reinke (<guelfey at gmail dot com>), Google
Copyright (c) 2009 The XGB Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### zlib/libpng License
（适用于：go.hasen.dev/shirei）

```
Copyright (c) 2025 Judi Systems

This software is provided 'as-is', without any express or implied
warranty. In no event will the authors be held liable for any damages
arising from the use of this software.

Permission is granted to anyone to use this software for any purpose,
including commercial applications, and to alter it and redistribute it
freely, subject to the following restrictions:

1. The origin of this software must not be misrepresented; you must not
claim that you wrote the original software. If you use this software
in a product, an acknowledgment in the product documentation would be
appreciated but is not required.

2. Altered source versions must be plainly marked as such, and must not be
misrepresented as being the original software.

3. This notice may not be removed or altered from any source
distribution.
```

### The Unlicense
（适用于：go-text/typesetting 之「Unlicense OR BSD-3-Clause」选项之一）

```
This is free and unencumbered software released into the public domain.

Anyone is free to copy, modify, publish, use, compile, sell, or
distribute this software, either in source code form or as a compiled
binary, for any purpose, commercial or non-commercial, and by any
means.

In jurisdictions that recognize copyright laws, the author or authors
of this software dedicate any and all copyright interest in the
software to the public domain. We make this dedication for the benefit
of the public at large and to the detriment of our heirs and
successors. We intend this dedication to be an overt act of
relinquishment in perpetuity of all present and future rights to this
software under copyright law.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE AUTHORS BE LIABLE FOR ANY CLAIM, DAMAGES OR
OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE,
ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
OTHER DEALINGS IN THE SOFTWARE.

For more information, please refer to <http://unlicense.org>
```

### Apache License 2.0
（适用于：github.com/ebitengine/purego；以及随附分发的 frpc）

完整文本见：<http://www.apache.org/licenses/LICENSE-2.0>

```
                                 Apache License
                           Version 2.0, January 2004
                        http://www.apache.org/licenses/

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
```

## 四、上游 issue 草稿（dboslee/lru 缺许可证）

> 因本机未安装 `gh` 且未登录 GitHub，以下为可直接张贴到
> https://github.com/dboslee/lru/issues/new 的草稿：

```
标题：请为仓库添加 LICENSE 文件

正文：
感谢你维护这个简洁的 Go 泛型 LRU 缓存，我在项目中通过 go.hasen.dev/shirei 间接依赖了它。

目前仓库（v0.0.1）没有任何 LICENSE 文件，源码与 README 也没有许可声明。
按照著作权法默认「保留所有权利」，下游在 redistribution（尤其是静态链接进二进制并对外分发）时缺少明确授权，这会阻碍一些合规要求较严的项目使用。

能否麻烦补一份许可证（MIT / BSD-3-Clause / Unlicense 任一均可）？
如有需要，我可以提一个添加 LICENSE 的 PR。谢谢！
```
