# DuckyScript 3.0 支持矩阵与解释器设计

> 依据：Hak5 官方 *DuckyScript™ Quick Reference*（documentation.hak5.org）与官方 payload 库。
> 本项目为**独立实现**（不复制 Hak5 代码）；DuckyScript 是 Hak5 LLC 商标。
> 状态图例：✅ 完整实现 ｜ 🟡 映射到本设备硬件（语义等价） ｜ ⚪ 不适用（明确报错） ｜ 🔵 UFIWeb 扩展

---

## 1. 词法与语法

### 1.1 行规则

- 一行一条语句；**首个 token 不区分大小写**，参数（如 STRING 文本）保留原样。
- 空行忽略；`REM` 后整行注释。
- `REM_BLOCK` … `END_REM` 块注释（可跨行）。
- `STRING` / `STRINGLN` 后**整行剩余部分**为文本；行首一个空格被吞掉。
- `STRING` 块：`STRING` 单独一行 → 到 `END_STRING` 为止，逐行去首尾空白后拼接（等价多条 STRING）。
- `STRINGLN` 块：`STRINGLN` 单独一行 → 到 `END_STRINGLN`，保留换行、去掉每行第一个 Tab（等价多条 STRINGLN）。
- 续行：不支持反斜杠续行（与官方一致）。

### 1.2 词法单元

| 类别 | 规则 |
| --- | --- |
| 常量引用 | `#NAME`（由 `DEFINE` 编译期替换，词边界匹配） |
| 变量 | `$NAME`（用户）、`$_NAME`（内置，只读或可写见 §4） |
| 整数 | 十进制；`0x` 十六进制；范围 0–65535（表达式中间值按 32 位算，赋值截 16 位） |
| 布尔 | `TRUE` / `FALSE`（也接受 `FALE` 拼写容错） |
| 字符串 | 仅出现在 `STRING*`、`DEFINE` 的右值中；支持 `$VAR`/`#CONST` 插值 |
| 运算符 | `= + - * / % ^ == != > < >= <= && \|\| & \| >> << ( )` |
| 注释 | `REM ...`、`REM_BLOCK ... END_REM` |

### 1.3 文法（EBNF 摘要）

```ebnf
program     = { statement } ;
statement   = comment | string | block | keycombo | delay | attackmode
            | define | var | assign | if | while | function | call
            | random | hold | payloadctl | button | led | lockwait
            | exfil | mouse | nop ;

if          = "IF" "(" expr ")" ["THEN"] block { "ELSE" "IF" "(" expr ")" ["THEN"] block }
              ["ELSE" block] "END_IF" ;
while       = "WHILE" ["("] expr [")"] block "END_WHILE" ;
function    = "FUNCTION" ident "(" [ ident { "," ident } ] ")" block "END_FUNCTION" ;
call        = ident "(" [ expr { "," expr } ] ")" ;
return      = "RETURN" [ expr ] ;
var         = "VAR" "$" ident "=" expr ;
assign      = "$" ident "=" expr ;
expr        = or_expr ;
or_expr     = and_expr { "||" and_expr } ;
and_expr    = bitor { "&&" bitor } ;
bitor       = bitand { "|" bitand } ;
bitand      = shift { "&" shift } ;
shift       = additive { (">>"|"<<") additive } ;
additive    = term { ("+"|"-") term } ;
term        = factor { ("*"|"/"|"%") factor } ;
factor      = power | unary | primary ;
power       = primary [ "^" factor ] ;
primary     = INT | "$" ident | ident "(" args ")" | "(" expr ")" | "TRUE" | "FALSE" ;
```

> 官方说明「括号用于明确运算优先级」；实现采用 C 风格优先级，因此**比官方更宽松**，不会拒绝合法的官方写法。

---

## 2. 执行语义

| 机制 | 规则 |
| --- | --- |
| 数值 | `uint16` 变量；`+ - * / % ^ & \| >> <<` 先按 int64 计算，再 `& 0xFFFF`；除零 = 运行错误 |
| 真值 | 非 0 为真；`TRUE=1`、`FALSE=0` |
| 比较 | 无符号比较，结果 0/1 |
| 字符串 | 仅 `STRING*` 使用；不支持字符串运算/比较（与官方一致） |
| 作用域 | 全局变量；函数内可读写全局；参数（若声明）为局部副本 |
| 递归 | 允许，默认最大深度 64（可配），超出报错 |
| 循环 | 无 `BREAK/CONTINUE`（官方没有）；提供 `STOP_PAYLOAD` 作为唯一中断 |
| 中断 | 每条语句边界检查 `stop/pause`；`WAIT_*` 可被按钮/急停打断 |
| 时间 | `DELAY` 最小 20ms；`DEFAULT_DELAY` 影响每条按键后间隔；`REPEAT n` 重复上一行 n 次（1.0 兼容） |
| 键注入 | 按下 → 延迟（key_delay，默认 8ms）→ 释放；组合键一次性发全修饰键 |
| 释放 | 停止/异常/断连时写全 0 报告，防「卡键」 |

---

## 3. 命令覆盖矩阵

### 3.1 注释

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `REM text` | 忽略整行 | ✅ |
| `REM_BLOCK` … `END_REM` | 忽略块 | ✅ |

### 3.2 字符串注入

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `STRING text` | 逐字符映射键位（自动处理 Shift） | ✅ |
| `STRINGLN text` | STRING + `ENTER` | ✅ |
| `STRING` 块 / `END_STRING` | 去空白拼接 | ✅ |
| `STRINGLN` 块 / `END_STRINGLN` | 保留换行、去首个 Tab | ✅ |
| 转义 | `\n` `\r` `\t` `\\` 在 STRING 中解释（官方未定义，按常见实现） | 🔵 |
| 尾部空格 | 默认保留（官方会丢；提供 `--trim` 兼容开关） | ✅ |

### 3.3 按键与组合键

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `UP/DOWN/LEFT/RIGHT`（及 `*ARROW`） | HID 键码 | ✅ |
| `PAGEUP/PAGEDOWN/HOME/END/INSERT/DELETE/DEL/BACKSPACE/TAB/SPACE` | HID 键码 | ✅ |
| `ENTER/ESCAPE/PAUSE/BREAK/PRINTSCREEN/MENU/APP` | HID 键码 | ✅ |
| `F1`–`F12` | HID 键码 | ✅ |
| `SHIFT/ALT/CONTROL/CTRL/COMMAND/WINDOWS/GUI` | 修饰键 | ✅ |
| 组合键 `CTRL ALT DELETE`、`GUI r`、`CTRL SHIFT ESC` | 解析任意「修饰键 + 1 主键」 | ✅ |
| `INJECT_MOD <mod>` | 单独按修饰键 | ✅ |
| `CAPSLOCK/NUMLOCK/SCROLLOCK` | 切换锁键（发一次） | ✅ |
| 裸键码（`$_RANDOM_*_KEYCODE` 结果） | 扩展 `KEYCODE <n>` 发送原始 HID 码 | 🔵 |

> 键名别名表来自 USB HID Usage Tables（0x07 Keyboard/Keypad），与官方 `languages/*.json` 对齐；支持 `--layout us|uk|de|fr|es|it|ru|...`（按布局表生成 Shift 组合）。

### 3.4 延时与重复

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `DELAY ms` | 毫秒；支持变量/表达式；最小 20 | ✅ |
| `DEFAULT_DELAY ms` / `DEFAULTDELAY ms` | 设置默认键间延时（1.0 兼容） | ✅ |
| `REPEAT n` | 重复上一行 n 次（1.0 兼容） | ✅ |

### 3.5 按钮（物理/虚拟）

| 命令 | 映射 | 状态 |
| --- | --- | --- |
| `WAIT_FOR_BUTTON_PRESS` | 等待 `/dev/input/event0`（KEY_RESTART）或 Web「虚拟按键」 | 🟡 |
| `BUTTON_DEF` … `END_BUTTON` | 注册回调，语句边界轮询触发 | 🟡 |
| `DISABLE_BUTTON` / `ENABLE_BUTTON` | 置 `$_BUTTON_ENABLED` | 🟡 |
| `$_BUTTON_TIMEOUT` | 去抖毫秒（默认 1000） | 🟡 |

### 3.6 LED

| 命令 | 映射 | 状态 |
| --- | --- | --- |
| `LED_R` | `red:os` 点亮 | 🟡 |
| `LED_G` | `green:internet` 点亮 | 🟡 |
| `LED_OFF` | 两灯熄灭（保留 `blue:wifi`） | 🟡 |
| `$_SYSTEM_LEDS_ENABLED` / `$_STORAGE_LEDS_ENABLED` / `$_INJECTING_LEDS_ENABLED` 等 | 统一映射到三色灯，遵守开关 | 🟡 |

### 3.7 ATTACKMODE（= USB 组合）

| 命令 | 映射 | 状态 |
| --- | --- | --- |
| `ATTACKMODE HID` | 预设 P5（仅 hid） | 🟡 |
| `ATTACKMODE STORAGE` | 预设 P6（仅 msd） | 🟡 |
| `ATTACKMODE HID STORAGE` | 预设 P4（msd+hid） | 🟡 |
| `ATTACKMODE OFF` | 预设 P8（解绑 UDC） | 🟡 |
| `VID_xxxx PID_xxxx` | 写 `idVendor/idProduct` | 🟡 |
| `MAN_xxx PROD_xxx SERIAL_xxx` | 写 strings | 🟡 |
| `VID_RANDOM/PID_RANDOM/MAN_RANDOM/PROD_RANDOM/SERIAL_RANDOM` | 随机生成（seed 持久化） | 🟡 |
| `SAVE_ATTACKMODE` / `RESTORE_ATTACKMODE` | 快照到 `state/attackmode.json` | 🟡 |
| `$_CURRENT_VID/PID` | 读当前值（小端序，与官方一致） | 🟡 |
| `$_CURRENT_ATTACKMODE` | 0/1/2/3 | 🟡 |

> 注意：`ATTACKMODE` 只改**目标面**；管理面的 ADB 由「组合预设」控制，二者解耦（见设计文档 §4.7）。

### 3.8 常量与变量

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `DEFINE #NAME value` | 编译期文本替换（整词、区分大小写） | ✅ |
| `VAR $X = expr` | 声明并赋值 | ✅ |
| `$X = expr` | 赋值（无需 VAR） | ✅ |
| 表达式中引用 `$X` | 读取 | ✅ |
| `TRUE/FALSE` | 1/0 | ✅ |

### 3.9 运算符

| 类别 | 运算符 | 状态 |
| --- | --- | --- |
| 算术 | `= + - * / % ^` | ✅ |
| 比较 | `== != > < >= <=` | ✅ |
| 逻辑 | `&& \|\|` | ✅ |
| 位运算 | `& \| >> <<` | ✅ |
| 括号 | `( )` | ✅ |

### 3.10 控制流

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `IF (expr) THEN` … `END_IF` | 条件块 | ✅ |
| `ELSE IF (expr) THEN` / `ELSE` | 分支 | ✅ |
| `WHILE (expr)` … `END_WHILE` | 循环（含 `WHILE TRUE`） | ✅ |
| `FUNCTION name()` … `END_FUNCTION` | 函数定义 | ✅ |
| `name()` / `CALL name()` | 调用（`CALL` 为别名） | ✅ |
| `RETURN [expr]` | 返回整数/布尔 | ✅ |
| 参数 `FUNCTION f($a)` | 支持（官方示例未用，属宽松超集） | 🔵 |

### 3.11 随机化

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `RANDOM_LOWERCASE_LETTER` | 注入随机小写 | ✅ |
| `RANDOM_UPPERCASE_LETTER` | 随机大写 | ✅ |
| `RANDOM_LETTER` | 随机字母 | ✅ |
| `RANDOM_NUMBER` | 随机数字 | ✅ |
| `RANDOM_SPECIAL` | `!@#$%^&*()` | ✅ |
| `RANDOM_CHAR` | 字母+数字+特殊 | ✅ |
| `$_RANDOM_MIN/$_MAX` | 范围（0–65535，默认 0–9） | ✅ |
| `$_RANDOM_INT` | 范围内随机整数 | ✅ |
| `$_RANDOM_SEED` | `seed.bin` 派生，持久化 | ✅ |
| `$_RANDOM_*_KEYCODE` | 随机键码（只读） | ✅ |

### 3.12 按键保持

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `HOLD key` | 按下不释放 | ✅ |
| `RELEASE key` | 释放 | ✅ |
| 多键同时 HOLD | 支持（修饰键 + 普通键） | ✅ |

### 3.13 载荷控制

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `RESTART_PAYLOAD` | 从第一行重新执行 | ✅ |
| `STOP_PAYLOAD` | 终止 | ✅ |
| `RESET` | 清空按键缓冲 + 释放所有键 | ✅ |

### 3.14 抖动

| 变量 | 实现 | 状态 |
| --- | --- | --- |
| `$_JITTER_ENABLED` | 开/关 | ✅ |
| `$_JITTER_MAX` | 0–65535ms，默认 20 | ✅ |

### 3.15 锁键状态（需 HID OUT）

| 命令 | 实现 | 状态 |
| --- | --- | --- |
| `WAIT_FOR_CAPS_ON/OFF/CHANGE` | 读 LED 报告等待 | 🟡 |
| `WAIT_FOR_NUM_ON/OFF/CHANGE` | 同上 | 🟡 |
| `WAIT_FOR_SCROLL_ON/OFF/CHANGE` | 同上 | 🟡 |
| `SAVE_HOST_KEYBOARD_LOCK_STATE` | 存 `$_SAVED_*` | 🟡 |
| `RESTORE_HOST_KEYBOARD_LOCK_STATE` | 恢复 | 🟡 |
| `$_CAPSLOCK_ON/$_NUMLOCK_ON/$_SCROLLLOCK_ON` | 实时状态 | 🟡 |
| `$_RECEIVED_HOST_LOCK_LED_REPLY` | 是否收到过 LED 回包（OS 指纹） | 🟡 |

> 若目标主机不反射 LED（如部分 macOS/BIOS），`WAIT_FOR_*` 在超时（默认 5s，可配）后继续并告警。

### 3.16 载荷隐藏与渗出

| 命令/变量 | 实现 | 状态 |
| --- | --- | --- |
| `HIDE_PAYLOAD` / `RESTORE_PAYLOAD` | payload 不在共享镜像内，语义恒真 | 🟡 |
| `EXFIL $VAR` | 写 `loot/loot.bin` | ✅ |
| `$_EXFIL_MODE_ENABLED` | 监听 LED 翻转，caps=0/num=1 解出二进制 | 🟡 |
| `$_STORAGE_ACTIVITY_TIMEOUT` | 存储活动判定 | 🟡 |

### 3.17 系统变量

| 变量 | 实现 | 状态 |
| --- | --- | --- |
| `$_OS` | 由 `OS_DETECT` 扩展写（可选） | 🟡 |
| `$_HOST_CONFIGURATION_REQUEST_COUNT` | 主机 SET_CONFIGURATION 次数（枚举计数） | 🟡 |

### 3.18 不适用（明确报错）

| 命令 | 原因 |
| --- | --- |
| `MATCH` / `SAVEKEYS` / `KEYSTORE` | Key Croc 专有，本设备无键盘输入捕获 |
| `BUTTON_DEF` 的硬件双击/长按语义 | 只有单键 `KEY_RESTART` |
| `HIDE_PAYLOAD` 的真实文件隐藏 | 无 MicroSD 共享分区（语义已等价） |
| `LED` 多色/亮度 | 只有三色单色 LED |

> 解析到不适用命令时：默认**报错并停止**（安全），可在设置里改为「警告并跳过」。

### 3.19 UFIWeb 扩展（🔵）

| 命令 | 说明 |
| --- | --- |
| `MOUSE_MOVE dx dy` | 相对移动（像素） |
| `MOUSE_CLICK [left\|right\|middle]` | 单击 |
| `MOUSE_DOWN [btn]` / `MOUSE_UP [btn]` | 按下/释放 |
| `MOUSE_SCROLL n` | 滚轮 |
| `MOUSE_ACCEL n` | 每步像素（默认 8） |
| `KEYCODE n` | 发送原始 HID 键码 |
| `WAIT_MS n` | `DELAY` 别名（便于迁移其它脚本） |
| `LOG text` | 写运行日志（调试） |

---

## 4. 内置变量总表

| 变量 | 读写 | 默认 | 说明 |
| --- | --- | --- | --- |
| `$_BUTTON_ENABLED` | r/w | TRUE | 按钮是否可用 |
| `$_BUTTON_USER_DEFINED` | r | FALSE | 是否定义了 `BUTTON_DEF` |
| `$_BUTTON_PUSH_RECEIVED` | r/w | FALSE | 是否按过 |
| `$_BUTTON_TIMEOUT` | r/w | 1000 | 去抖 ms |
| `$_SYSTEM_LEDS_ENABLED` | r/w | TRUE | 系统灯 |
| `$_STORAGE_LEDS_ENABLED` | r/w | TRUE | 存储活动灯 |
| `$_LED_CONTINUOUS_SHOW_STORAGE_ACTIVITY` | r/w | TRUE | 常亮/闪烁策略 |
| `$_INJECTING_LEDS_ENABLED` | r/w | TRUE | 注入时闪灯 |
| `$_EXFIL_LEDS_ENABLED` | r/w | TRUE | 渗出时闪灯 |
| `$_LED_SHOW_CAPS/NUM/SCROLL` | r/w | FALSE | 灯跟随锁键 |
| `$_CURRENT_VID` / `$_CURRENT_PID` | r | — | 当前 VID/PID（小端） |
| `$_CURRENT_ATTACKMODE` | r | 1 | 0/1/2/3 |
| `$_RANDOM_MIN` / `$_RANDOM_MAX` | r/w | 0/9 | 随机范围 |
| `$_RANDOM_INT` | r | — | 随机值 |
| `$_RANDOM_SEED` | r | — | 种子 |
| `$_RANDOM_*_KEYCODE` | r | — | 随机键码 |
| `$_JITTER_ENABLED` / `$_JITTER_MAX` | r/w | FALSE/20 | 抖动 |
| `$_CAPSLOCK_ON` / `$_NUMLOCK_ON` / `$_SCROLLLOCK_ON` | r | FALSE | 实时锁键 |
| `$_SAVED_CAPSLOCK_ON` 等 | r/w | — | 保存的锁键 |
| `$_RECEIVED_HOST_LOCK_LED_REPLY` | r | FALSE | 是否收到 LED 回包 |
| `$_STORAGE_ACTIVITY_TIMEOUT` | r/w | 1000 | 存储活动超时 |
| `$_EXFIL_MODE_ENABLED` | r/w | FALSE | 渗出模式 |
| `$_HOST_CONFIGURATION_REQUEST_COUNT` | r | 0 | 枚举计数 |
| `$_OS` | r/w | — | `WINDOWS/MACOS/LINUX/CHROMEOS/ANDROID/IOS` |

---

## 5. 校验规则（编辑器实时）

| 级别 | 规则 |
| --- | --- |
| 错误 | 未知命令；`IF/WHILE/FUNCTION` 未闭合；`END_*` 多余；括号不匹配；`DELAY` 非数值；未定义 `$VAR`；未定义函数；除零常量；变量越界常量 |
| 警告 | 无限循环（`WHILE TRUE` 且无 `STOP`）；`WAIT_FOR_*` 可能超时；`ATTACKMODE` 会断开 ADB；`HOLD` 未 `RELEASE`；payload 超过 64KB；使用了不适用命令 |
| 提示 | 预计耗时、按键数、随机命令数、会改 USB 组合的位置 |

---

## 6. 干跑与时间预估

- 干跑把 `STRING` 展开成逐键序列（含 Shift 组合），不写 `/dev/hidg0`。
- 预估公式：`Σ(每键 key_delay + 抖动均值) + Σ(DELAY) + 命令开销`。
- `REPEAT`/`WHILE` 按实际迭代展开（上限 10000 次，超出提示可能很久）。
- UI 显示「预计 12.4s / 386 键」，运行中显示进度百分比。

---

## 7. 测试语料

1. 官方 `hak5/usbrubberducky-payloads` 全量 payload：解析成功率目标 100%（不适用命令按 §3.18 归类）。
2. 1.0 兼容性：`duckencoder` 经典示例（Hello World、Reverse Shell 模板）逐键对比。
3. 边界：65535 变量、`^` 幂、移位、负数、嵌套函数、深递归、超长 STRING（64KB）。

---

## 8. 与官方实现的已知差异

| 项 | 官方 | UFIWeb | 影响 |
| --- | --- | --- | --- |
| 编译 vs 解释 | 编译成 `inject.bin` | 直接解释 | 无（语义一致） |
| 括号优先级 | 要求括号 | 接受无括号（C 优先级） | 更宽松 |
| 尾部空格 | STRING 丢弃 | 默认保留，可开关 | 可配 |
| 锁键等待 | 依赖主机反射 | 有超时兜底 | 更稳 |
| `ATTACKMODE` | 改 USB 描述符 | 改 configfs 组合 | 等价 |
| `LED_*` | 板载双色 | 三色 LED 映射 | 视觉不同 |
| 按钮 | 板载按钮 | 物理 Restart 键 + Web 虚拟键 | 等价 |
| 鼠标 | 无 | 扩展命令 | 超集 |
