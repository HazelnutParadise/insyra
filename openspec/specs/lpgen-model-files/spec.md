# lpgen-model-files Specification

## Purpose
How `lpgen` saves a model to an LP file and reads a LINGO model: saving returns its failure as an error and never leaves a partial file, and the LINGO readers return an error where they used to return `nil`.
## Requirements
### Requirement: Saving a model reports its failure

`(*LPModel).GenerateLPFile(filename string) error` SHALL return an error when the file cannot be created or written and when the model's objective type is not one `WriteLP` accepts, and SHALL NOT log in their place.

#### Scenario: An unknown objective type
- **WHEN** 一個 `ObjectiveType` 為 `"sideways"` 的模型呼叫 `GenerateLPFile(path)`
- **THEN** 回傳錯誤，`path` 不存在，目錄裡也沒有暫存檔

#### Scenario: A directory that does not exist
- **WHEN** 呼叫 `GenerateLPFile` 的路徑位於不存在的目錄
- **THEN** 回傳錯誤，錯誤訊息含該路徑

### Requirement: Saving a model replaces the file only when it is whole

`GenerateLPFile` SHALL write through a temporary file in the directory of the file `filename` names (the target, when `filename` is a symbolic link) that is renamed into place only after the whole model was written, so a failed call SHALL NOT leave a file at `filename` or a temporary file behind, and a file already at `filename` SHALL keep its content. A successful call SHALL save exactly the text `WriteLP` writes.

#### Scenario: An existing file and a failed save
- **WHEN** `path` already holds an LP file, and `GenerateLPFile(path)` is called on a model with an unknown objective type
- **THEN** the call returns an error and the content of `path` is the same as before the call

#### Scenario: A successful save
- **WHEN** a valid model is saved with `GenerateLPFile(path)`
- **THEN** the call returns nil and the file content equals the text `WriteLP` writes

### Requirement: A LINGO model is read by ParseLingo and ParseLingoFile

`ParseLingo(model string) (*LPModel, error)` SHALL read a LINGO model from text and `ParseLingoFile(path string) (*LPModel, error)` SHALL read one from a file, and the two SHALL return equal models for the same text. Everything the old parser read SHALL be read the same way: the objective, constraints, bounds, `@BIN` and `@INT` declarations.

#### Scenario: The same model from text and from a file
- **WHEN** 同一段 LINGO 模型分別以 `ParseLingo` 讀字串、以 `ParseLingoFile` 讀檔
- **THEN** 兩者都回傳 nil 錯誤，模型相同

### Requirement: A LINGO model that cannot be read is an error

A file that cannot be opened, and text that cannot be read, such as a line longer than the reader accepts, SHALL return a nil model and an error; an error from opening a file SHALL still match `fs.ErrNotExist` with `errors.Is` when the file is missing.

#### Scenario: A missing file
- **WHEN** `ParseLingoFile` 讀取不存在的檔案
- **THEN** 回傳 nil 模型與錯誤，`errors.Is(err, fs.ErrNotExist)` 為 true

#### Scenario: A line the reader cannot hold
- **WHEN** `ParseLingo` 讀取的文字有一行超過讀取器的上限
- **THEN** 回傳 nil 模型與錯誤

### Requirement: The LINGO readers read the variable declarations LINGO has

Besides `@BIN` and `@INT`, `ParseLingo` and `ParseLingoFile` SHALL read `@GIN(x)` as a general integer variable, `@FREE(x)` as the bound `x free`, and `@BND(l, x, u)`, with `l` and `u` numbers, as the bound `l <= x <= u`.

#### Scenario: The three declarations
- **WHEN** 模型含 `@GIN(Y);`、`@FREE(X);` 與 `@BND(-5, Z, 2.5);`
- **THEN** `IntegerVars` 含 `Y`，`Bounds` 含 `X free` 與 `-5 <= Z <= 2.5`

#### Scenario: A free variable reaches the solver
- **WHEN** 以 `lp.Solve` 求解 `ParseLingo` 讀出的 `MIN= X; @FREE(X); X + Y >= -3; Y <= 0;`
- **THEN** 目標值為 -3，而不是把 X 當成非負時的 0

### Requirement: A LINGO statement after a comment on its line is read

`ParseLingo` and `ParseLingoFile` SHALL end a comment at the next `;` and SHALL read the statement that follows it on the same line, so a statement written after `! note;` is not dropped.

#### Scenario: A statement after an inline comment
- **WHEN** `ParseLingo("MIN=X; ! note; X >= 5;")` is called
- **THEN** the error is nil and `Bounds` contains `X >= 5`

### Requirement: A LINGO objective or relation side must be a linear expression

`ParseLingo` and `ParseLingoFile` SHALL refuse an objective or relation side that is not a linear expression made of numbers, variable names, `+` and `-`, returning a nil model and an error that names the line.

#### Scenario: An empty objective
- **WHEN** `ParseLingo("MIN= ;")` is called
- **THEN** the model is nil and the error contains `line 1`

#### Scenario: A power in an objective
- **WHEN** `ParseLingo("MIN= X**Y;")` is called
- **THEN** the model is nil and the error contains `line 1`

#### Scenario: A function call in a relation
- **WHEN** `ParseLingo("@UNKNOWN(X)=1;")` is called
- **THEN** the model is nil and the error contains `line 1`

### Requirement: WriteLP refuses an unknown objective type before writing

`(*LPModel).WriteLP` SHALL validate the objective type before it writes any byte to its writer, so a call that returns an error leaves the writer untouched.

#### Scenario: An unknown objective type
- **WHEN** a model with the objective type `upwards` is passed to `WriteLP`
- **THEN** the call returns an error and the writer receives no bytes

### Requirement: The LINGO readers refuse statements they cannot read

`ParseLingo` and `ParseLingoFile` SHALL return a nil model and an error for a statement they do not recognise, for a declaration whose variable they cannot read, and for a last statement left without its closing `;`. The error SHALL name the line the statement starts on and the statement. A statement starting with `!` is a LINGO comment and SHALL be skipped.

#### Scenario: A last statement without its semicolon
- **WHEN** `ParseLingo("MODEL:\nMIN= X1 + X2\nEND")`
- **THEN** 回傳 nil 模型與錯誤，錯誤含行號 2 與 `MIN= X1 + X2`

#### Scenario: A statement nothing reads
- **WHEN** `ParseLingo` 讀到 `hello world;`
- **THEN** 回傳錯誤，錯誤含該敘述與它所在的行號

#### Scenario: A comment
- **WHEN** 模型含 `! the plant has two lines;`
- **THEN** 這一句被略過，其餘照常讀取，沒有錯誤

### Requirement: The LINGO readers read the objective however it is spaced

`ParseLingo` 與 `ParseLingoFile` SHALL 把 `MAX` 或 `MIN`（不分大小寫）後接任意空白再接 `=` 的敘述讀成目標函數，與 `MAX=`、`MIN=` 相同；只以 `MAX` 或 `MIN` 開頭的變數名稱（如 `MAXX`）仍是變數。沒有空格的寫法（`MAX=40*x+50*y;`，含 `1e-5` 這類指數）也 SHALL 讀成線性式。

#### Scenario: Spaces around the equals sign
- **WHEN** `ParseLingo("MAX = 40*x + 50*y; x + 2*y <= 40; 4*x + 3*y <= 120;")`
- **THEN** `ObjectiveType` 為 `Maximize`，`Objective` 為 `40 x + 50 y`，`Constraints` 只有兩條限制式，沒有錯誤

#### Scenario: No spaces at all
- **WHEN** `ParseLingo("MAX=40*x+50*y-2*z; x+2*y-z<=40; 4*x+3*y<=120; z>=-1e-5;")`
- **THEN** 目標函數為 `Maximize`，三條關係式都讀入，沒有錯誤

#### Scenario: A variable that starts with MAX
- **WHEN** `ParseLingo("MIN = MAXX + MINIMUM; MAXX = 3; MINIMUM >= 1;")`
- **THEN** 目標函數為 `Minimize`，`MAXX = 3` 讀成關係式而不是目標函數

### Requirement: The LINGO readers refuse a second objective

LINGO 的模型最多只有一個目標函數，`ParseLingo` 與 `ParseLingoFile` SHALL 對第二個目標函數回傳 nil 模型與含行號和敘述的錯誤，而不是以後者取代前者。

#### Scenario: Two objectives
- **WHEN** `ParseLingo("MAX = x; MIN = y; x + y <= 1;")`
- **THEN** 回傳 nil 模型與指出第二個目標函數的錯誤

