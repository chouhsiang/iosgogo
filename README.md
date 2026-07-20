# iosgogo

以 [go-ios](https://github.com/danielpaulus/go-ios) 取代 pymobiledevice3 的 macOS 應用，提供與 `ios-fake-gps` **相同的 GUI 與 HTTP API**，可直接搭配 [皮皮探險器](https://chouhsiang.github.io/pikmin-go/) 前端。

## GUI 功能

- **啟動**：啟動 go-ios tunnel agent 與本機 API
- **停用**：停止 API 與 tunnel
- **開啟手機開發者模式**：執行 `ios devmode enable`
- 啟動成功後自動開啟前端頁面

## 建置 .app

```bash
cd iosgogo
python3 scripts/build_app.py
```

產出：`dist/iosgogo.app`

建置時會：
1. 編譯 `iosgogo` API 二進位
2. 編譯 `go-ios` CLI（`ios`）
3. 編譯 Swift GUI
4. 打包成 `.app` 並 ad-hoc 簽章

**需求**：Go 1.22+、Xcode Command Line Tools

## 開發模式（無 GUI）

```bash
./launcher.sh
```

或手動：

```bash
go install github.com/danielpaulus/go-ios@latest
go run .
```

## API 端點

| 方法 | 路徑 | 說明 |
|------|------|------|
| GET | `/api/health` | 健康檢查 |
| GET | `/api/tunneld` | 裝置列表（pymobiledevice3 相容格式） |
| GET | `/api/location` | 取得目前座標 |
| POST | `/api/location` | 設定模擬座標 |
| POST | `/api/route/start` | 播放 GPX |
| POST | `/api/route/stop` | 停止 GPX |

預設監聽 `http://127.0.0.1:8964`。

## 與 ios-fake-gps 的差異

| 項目 | ios-fake-gps | iosgogo |
|------|-------------|---------|
| 執行環境 | 內嵌 Python ~140MB | Go 二進位 + ios CLI |
| Tunnel | pymobiledevice3 `:49151` | go-ios `:28100` |
| 開發者模式 | `pymobiledevice3 amfi enable-developer-mode` | `ios devmode enable` |
| APP 體積 | 較大 | 較小 |

## 環境變數（API 二進位）

| 變數 | 預設 | 說明 |
|------|------|------|
| `IOSGOGO_LISTEN` | `127.0.0.1:8964` | API 監聽位址 |
| `IOSGOGO_TUNNEL_AGENT` | `http://127.0.0.1:28100` | go-ios tunnel agent |
| `IOSGOGO_IOS_BIN` | `ios` | go-ios CLI 路徑 |

## 記錄檔

GUI 執行時的 log 位於：

- `~/Library/Logs/iosgogo/api.log`
