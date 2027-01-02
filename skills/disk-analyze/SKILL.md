---
name: disk-analyze
description: Use when disk space is running low or someone asks what is taking up space, what can be deleted, which folders are largest, or wants to reclaim space on a Mac or Linux box. Triggers on "磁碟快滿了", "空間不夠", "什麼可以刪", "清理磁碟", "disk full", "no space left on device", "largest folders", "top 20 biggest", "what is eating my disk".
metadata:
    source: https://github.com/BizShuk/dux
---

# disk-analyze

## Overview

把整台機器的磁碟用量變成一張`可以直接照做的刪除清單`，並透過結構化的**清理確認精靈 (Cleanup Wizard)** 引導使用者安全釋放空間。

兩步驟分析：`dux scan` 產出 CSV snapshot，`dux analyze` 把 CSV 排成 top-N 候選。

核心是 `rollup 語意`：一個資料夾若`整個`都是可重建的產物 (cache, build artifact, 依賴)，
就`只列這個資料夾一行`，它底下的子檔案與子資料夾`完全不再出現`。反過來，不能整個刪的資料夾
`永遠不會被列為候選`，分析器改成`往下鑽`，去找它裡面真正能刪的部分。因此清單上每一個 byte
`只被算一次`，總計數字可以直接相信。

## When to Use

- 磁碟剩餘空間告急，需要知道`刪什麼最划算`
- 想看`最大的 20 個`檔案或資料夾，而且不要被同一棵樹的父子項目洗版
- 準備清理前想先確認`哪些是安全的，哪些要人工判斷`
- 執行清理精靈，以防誤刪個人資料與重要開發模型

`不適用`：找重複檔案 (dux 的 duplicate section 已不在主路徑)，追蹤某路徑的成長趨勢
(那是 `file_watcher` 的職責)。

## Workflow

### 1. 掃描 (Scan)

```bash
dux scan --min-size 50MB
```

掃 `$HOME`、`/tmp`、`/var`、`/usr`，寫入 `~/.config/dux/data/YYYY-MM-DD.csv`。

`門檻決定候選數量`。預設 `200MB` 在一般機器上只會留下約 400 列，top 20 可能`湊不滿`；
要湊滿 20 個候選就把 `--min-size` 降到 `50MB` 或更低。已經有當天的 CSV 就`跳過這步`，
直接分析既有檔案。若需納入應用程式目錄，加上 `--roots $HOME,/Applications`。

### 2. 分析 (Analyze)

```bash
dux analyze --top 20
```

不給參數時自動讀 `~/.config/dux/data/` 裡`最新`的 CSV。輸出分為：

- `候選清單 (Candidates)` — 依大小排序，每行含理由與 mtime，結尾給出`不重複計算`的總可回收量。
- `人工判斷 (Manual Review)` — 很大但`不能自動判定安全`的項目 (個人文件, VM image, Chrome 模型, 沙盒, 大型 `.git`)。
- `保護項目 (Protected)` — 系統核心、共用 `~/.venv` 與本機開發關鍵模型 (如 Hugging Face / MLX 模型權重)，嚴禁列入刪除。

> [!NOTE]
> **歷史紀錄與子目錄檢查**：若本地存在 `references/cleanup-history.md`，分析前先讀取以確認使用者過往保留偏好與突增來源，並可用最近兩份 `~/.config/dux/data/*.csv` 比對異常增長路徑。對於含大量子項的 `whole` 目錄（如 `~/.cache`、`~/Library/Caches`），務必先以 `dux du -d 1 <dir>` 展開確認，避免誤刪受保護或慣常保留的子目錄。

---

### 3. 清理確認精靈 (Cleanup Wizard Protocol)

> [!IMPORTANT]
> **精靈提問原則: 一個類別一題, 每個資料夾一個選項**
>
> 1. **one category, one question**: 先把候選與人工判斷項目依`類別`分組, 每個類別只出`一題`.
> 2. **each folder as an option**: 題目內`每個實際資料夾`就是一個選項 (`multiSelect: true`), label 寫資料夾名稱, description 寫完整路徑, 容量與 mtime. 使用者勾選的資料夾才刪, 沒勾的保留.
> 3. **權衡寫在題目**: 該類別刪除後的影響 (重新下載, 重建, 重置) 寫在 question 文字裡, 選項只描述資料夾本身.
> 4. **protected assets**: 受保護核心資產 (含 `~/.venv`, `~/.local/share/uv`, `~/.cache/huggingface`) 嚴禁出現在任何選項.

#### 類別劃分 (Categories)

| 類別 | 範例資料夾 | 題目要說明的權衡 |
| --- | --- | --- |
| 開發套件快取 | `~/.cache/uv`, `pnpm`, `pip`, `npm`, `bun`, `Homebrew` | 下次安裝時重新下載 |
| Go 快取 | `go-build`, `gopls`, `golangci-lint`, `~/.local/go/pkg/mod` | 下次 build 重新編譯 / 拉依賴 |
| Xcode / iOS | `iOS DeviceSupport/<版本>`, Simulator Runtime, dyld cache, `Archives` | 模擬器需從 Xcode Settings -> Platforms 重下 |
| 瀏覽器 | Chrome `Cache`, `OptGuideOnDeviceModel`, `*.code_sign_clone` | 模型在背景重新下載 |
| 應用沙盒與模型 | `claudevm.bundle`, `Application Support/*/venv-*`, `~/.cache/openwhispr` | 下次開啟需重下或重置 |
| OrbStack | `Group Containers/*.dev.orbstack/data` | `orbctl reset -y` 重置 Linux 與 Docker; 禁止 `rm` `data.img.raw` |
| 專案產物 | `~/projects/**/node_modules`, `~/projects/**/.venv` 為高優, 其餘專案 `tmp/` | 高優列在快取之前且不會被 `--top` 截掉; `pnpm install` / `uv sync` 還原 |
| 日誌與系統下載 | `~/Library/Logs`, `com.apple.wallpaper/aerials`, `/Library/Updates/<id>` | 無功能影響; `/Library` 需 sudo |
| 使用者暫存 | `$TMPDIR` (`/var/folders/<xx>/<id>/T`) 底下的子項目 | 執行中的程式可能正在使用: 先用 `lsof +D <path>` 確認無人開啟, 只建議 mtime 超過 3 天的項目; 不刪 `T` 本身, 不碰 `/var/folders/zz` (系統帳號) |
| 大型 `.git` 瘦身 | `<repo>/.git` | 動作是 `git reflog expire --expire=now --all && git gc --prune=now`, `嚴禁 rm -rf .git` |
| 閒置 Application | `Docker.app`, iWork | 需要時重新安裝 |

`whole` 等級項目可預設建議全選; `review` 等級項目不預設建議, 題目說明要完整.

#### 出題規則 (AskUserQuestion Mapping)

- 每題 `multiSelect: true`, `header` 用類別名 (12 字內), 每個選項 = 一個資料夾.
- `AskUserQuestion` 一題最多 `4` 個選項, 一次最多 `4` 題: 類別超過 4 個資料夾時, 依容量排序拆成 `<類別> (1/2)`, `<類別> (2/2)`; 類別超過 4 個就分批呼叫.
- `collapse` 合併列先 `dux analyze --members` 展開, 以實際成員資料夾當選項, 不以錨點目錄當選項.
- `~/.cache`, `~/Library/Caches` 這類父目錄`不可當選項`, 一律展開成子資料夾, 並略過使用者慣常保留的 (`Google`, `Claude`, `Antigravity`, `ms-playwright`) 與 `keep` 子項.
- 範例 (類別 `開發套件快取`):

    ```text
    question: 開發套件快取 (共 ~2.2 GiB), 刪除後下次安裝會重新下載. 要刪哪些?
    header:   套件快取
    options:
      - uv      | ~/.cache/uv, 1.1 GiB, 2026-11-30
      - pnpm    | ~/Library/Caches/pnpm, 620 MiB, 2026-11-28
      - npm     | ~/.npm/_cacache, 310 MiB, 2026-10-02
      - pip     | ~/Library/Caches/pip, 180 MiB, 2026-09-15
    ```

#### 嚴格保護清單 (Protected Items — Never Delete)

以下項目**絕對不提示刪除**，也不得納入精靈選項（包含其父目錄若含下列項目，亦嚴禁直接 `rm -rf` 父目錄）：

- **`~/.venv`**：使用者共用 Python 虛擬環境（含跨專案工具與套件，無單一 lockfile 可重建，在 `rules.json` 中屬於 `keep`）。
- **`~/.local/share/uv`**：`uv` 管理的 Python 直譯器與全域工具（`~/.venv` 的 base Python 常指向此處，誤刪會破壞虛擬環境；可刪的僅是 `~/.cache/uv`）。
- **`~/.cache/huggingface`**：存放本地語音或 AI 模型（如 `pkg/mlx/` 服務所需之 Qwen3-ASR 與 ForcedAligner 權重）。
- **`/Library/Developer/CommandLineTools`**：系統編譯與工具鏈核心。
- **`~/projects/` 原始碼與資料庫**。
- **`~/.gemini` 與 `~/.antigravity`**：當前 Agent 工具鏈與執行環境。
- **通訊軟體本機歷史紀錄** (`LINE`, `WeChat`, `WhatsApp`)。

---

### 4. 執行與成效驗證 (Execute & Verify)

1. 根據精靈確認結果執行指定刪除或瘦身指令。
2. 檢查磁碟剩餘空間前後對照：

    ```bash
    df -h /System/Volumes/Data
    ```

3. 若有需要 `sudo` 權限之項目（如 `/Library/Updates/*` 舊版安裝包 899 MiB），提供單行指令供使用者於終端機貼上執行：

    ```bash
    sudo rm -rf /Library/Updates/<id>
    ```

4. 若本地存在 `references/cleanup-history.md`，補記本次清理前後容量、清理項目與使用者保留項目，供下次執行參考。

## Quick Reference

| 需求                    | 指令                                      |
| ----------------------- | ----------------------------------------- |
| 完整重掃 + 分析         | `dux scan --min-size 50MB && dux analyze` |
| 搜尋/列出特定副檔名     | `dux -l -f <ext> -s size --top 20 <path>` |
| 依副檔名統計容量        | `dux -g <path>`                           |
| 展開單層子目錄容量      | `dux du -d 1 <dir>`                       |
| 只看前 10 名            | `dux analyze --top 10`                    |
| 不看人工判斷段          | `dux analyze --review 0`                  |
| 分析舊 snapshot         | `dux analyze --date 2026-09-13`           |
| 只看 1GB 以上           | `dux analyze --min-size 1GB`              |
| 看判定規則              | `dux analyze --show-rules`                |
| 展開被合併的群組        | `dux analyze --members`                   |
| 連 /Applications 一起掃 | `dux scan --roots $HOME,/Applications`    |

## Deletability Rules

判定表`內嵌在 binary`，用 `dux analyze --show-rules` 查看，原始檔在 `svc/rules.json`（亦備份於 `references/rules.json`）。
三個等級，`優先序 keep > whole > review`，同級內`先命中者勝`：

| 等級     | 意義                                                                                                                                    | 對 rollup 的效果                                                                                   |
| -------- | --------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `keep`   | 絕不可刪 (系統分割區, iCloud, 照片圖庫, keychain, CommandLineTools, 共用 `~/.venv`, `~/.local/share/uv`, 本地 AI 模型, app bundle 內部) | `整棵子樹剪掉`，不列候選也不列 review；含 `keep` 子樹的 `whole` 父目錄也會自動降為往下鑽找安全子項 |
| `whole`  | 整個資料夾都是可重建產物 (快取, 暫存, 舊符號)                                                                                           | `列為候選`，並壓掉所有子項目，依類別出題, 可預設建議勾選                                              |
| `review` | 大但需要人工判斷 (沙盒, 本地模型, 模擬器, 個人文件)                                                                                     | `永不列為候選`，往下鑽找可刪子項目，依類別出題, 不預設建議勾選                                       |

未命中任何規則`預設為 review`，也就是`偏保守`：沒被明確認證安全的東西不會進候選清單。

`collapse`：標了這個旗標的規則，重複命中時會`合併成一行`，錨定在共同上層目錄，
顯示成 `<共同目錄>  [N × <名稱>]`。用在會在同一棵樹裡出現幾十次的 pattern
(每個 Python 版本一份 `__pycache__`，每個 simulator 一份 cache)，否則它們會洗掉整個 top-20。
`合併列不能直接刪錨點目錄`，要 `--members` 展開看實際路徑。

## Common Mistakes

| 錯誤                                                                        | 後果                                                                                  | 正解                                                                                                                                    |
| --------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| 直接把 CSV 依 size 排序取前 20                                              | 前幾名全是 `$HOME` → `Library` → `Application Support` 這種父子鏈，同一份資料被列四次 | 用 `dux analyze`，只列可整個刪的節點                                                                                                    |
| 把大資料夾當成可刪                                                          | 誤刪個人文件或本機 AI 模型權重                                                        | 只有 `whole` 等級進候選，其餘一律人工判斷                                                                                               |
| 每個資料夾各問一題                                                          | 使用者體驗極度破碎                                                                    | 同類別合成一題, 資料夾當選項 |
| 把整個類別或父目錄當成單一選項                                              | 使用者無法只保留其中一個資料夾, 誤刪 VM 沙盒或大模型                                  | 每個資料夾獨立成選項, 父目錄展開成子資料夾 |
| 對合併列的錨點目錄下 `rm -rf`                                               | 刪掉整個 Python 或 Containers 目錄                                                    | 合併列先 `--members` 展開，逐個刪                                                                                                       |
| 對 `~/.venv`、`~/.local/share/uv` 或含 `keep` 子項的 `~/.cache` 下 `rm -rf` | 誤刪共用 Python 環境、uv Python 直譯器或本地 AI 模型權重                              | `~/.venv` 與 `~/.local/share/uv` 列為 `keep` 嚴禁刪除（uv 快取只清 `~/.cache/uv`）；`~/.cache` 須展開子目錄逐一清理，避開 `huggingface` |
| 直接 `rm -rf` 大型 `.git` 目錄                                              | 破壞 repo 版本控制與遠端追蹤                                                          | 改用 `git reflog expire` + `git gc --prune=now`（或 shallow fetch）瘦身                                                                 |
| 直接 `rm` OrbStack 的 `data.img.raw`                                        | sparse 檔看起來很大, 刪了 OrbStack 設定與索引會壞                                    | `dux delete` 或 `orbctl reset -y`, 只清 Linux 與 Docker 資料                                                                            |
| 把 review 段的數字加進可回收總量                                            | 高估數倍                                                                              | 總計`只加候選清單`，review 段不計入                                                                                                     |
| 用舊的 CSV 下結論                                                           | 已經刪過的東西又出現一次                                                              | 先確認輸出第一行的 CSV 日期，必要時重掃                                                                                                 |

## Permissions

macOS 上 `~/Library` 部分子目錄需要 `Full Disk Access` 才讀得到；缺權限的 root 只會記 warning，
其餘 root 照常產出。若結果明顯偏小，先確認執行的 terminal 是否已被授權。
