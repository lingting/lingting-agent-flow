package apigen

import "errors"

// errLocateSource 表示无法通过编译期源码路径定位仓库根目录。
var errLocateSource = errors.New("无法定位测试源码路径")
