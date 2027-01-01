## ADDED Requirements

### Requirement: The LINGO readers read the objective however it is spaced

`ParseLingo`、`ParseLingoFile` 與已棄用的 `ParseLingoModel_str`、`ParseLingoModel_txt` SHALL 把 `MAX` 或 `MIN`（不分大小寫）後接任意空白再接 `=` 的敘述讀成目標函數，與 `MAX=`、`MIN=` 相同；只以 `MAX` 或 `MIN` 開頭的變數名稱（如 `MAXX`）仍是變數。

#### Scenario: Spaces around the equals sign
- **WHEN** `ParseLingo("MAX = 40*x + 50*y; x + 2*y <= 40; 4*x + 3*y <= 120;")`
- **THEN** `ObjectiveType` 為 `Maximize`，`Objective` 為 `40 x + 50 y`，`Constraints` 只有兩條限制式，沒有錯誤

#### Scenario: A variable that starts with MAX
- **WHEN** `ParseLingo("MIN = MAXX + MINIMUM; MAXX = 3; MINIMUM >= 1;")`
- **THEN** 目標函數為 `Minimize`，`MAXX = 3` 讀成限制條件而不是目標函數

### Requirement: The strict LINGO readers refuse a second objective

LINGO 的模型最多只有一個目標函數，`ParseLingo` 與 `ParseLingoFile` SHALL 對第二個目標函數回傳 nil 模型與含行號和敘述的錯誤，而不是以後者取代前者。

#### Scenario: Two objectives
- **WHEN** `ParseLingo("MAX = x; MIN = y; x + y <= 1;")`
- **THEN** 回傳 nil 模型與指出第二個目標函數的錯誤

### Requirement: The strict LINGO readers refuse a stray multiplication sign

`ParseLingo` 與 `ParseLingoFile` SHALL 對不在數字與變數之間的 `*` 回傳 nil 模型與含行號和敘述的錯誤，而不是把它當成空白。

#### Scenario: A typo with an extra star
- **WHEN** `ParseLingo("MAX=40*x+*y;")`
- **THEN** 回傳 nil 模型與錯誤，而不是讀成 `40 x + y`
